package oci

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/trianalab/pacto/v5/pkg/boundio"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/logging"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// BundleStore handles push and pull of contract bundles to/from OCI registries.
type BundleStore interface {
	Push(ctx context.Context, ref string, bundle *contract.Bundle) (string, error)
	Pull(ctx context.Context, ref string) (*contract.Bundle, error)
	Resolve(ctx context.Context, ref string) (string, error)
	ListTags(ctx context.Context, repo string) ([]string, error)
}

// A [BundleStore] that keeps a disk cache answers three further questions, each
// declared here as its own interface so a caller asks for exactly the one it
// needs.
//
// They are named rather than asserted inline at the call site because they are
// a real part of the contract between Pacto and its store: undeclared, they are
// side agreements discoverable only by grep, and a fake satisfying
// [BundleStore] alone silently disables the behaviour the caller was written
// for. [CachedStore] implements all three.
type (
	// CacheLocator reports where on disk the store keeps its cache, so a caller
	// that reads those entries directly looks at the directory the store writes.
	CacheLocator interface{ CacheDir() string }
	// CacheDisabler turns off disk READS. Writes continue, so bundles fetched
	// during the session are still cached for the rest of it.
	CacheDisabler interface{ DisableCache() }
	// CacheObserver reports whether THIS process has written cache entries -- the
	// fact a pod starting with an empty cache cannot learn from inspecting disk
	// once at startup.
	CacheObserver interface{ Materialized() bool }
)

var (
	_ CacheLocator  = (*CachedStore)(nil)
	_ CacheDisabler = (*CachedStore)(nil)
	_ CacheObserver = (*CachedStore)(nil)
)

// ClientOption configures the OCI Client.
type ClientOption func(*Client)

// WithInsecureRegistries marks specific registry hosts as plain-HTTP, so refs to
// them are pulled/resolved over http instead of https. It is scoped per host (not
// global), so production https registries are unaffected. Intended for a
// controlled in-cluster registry (e.g. the evidence-server E2E), never the public
// internet.
func WithInsecureRegistries(hosts ...string) ClientOption {
	return func(c *Client) {
		if c.insecure == nil {
			c.insecure = map[string]bool{}
		}
		for _, h := range hosts {
			if h != "" {
				c.insecure[h] = true
			}
		}
	}
}

// WithTransport sends every registry request, token exchanges and redirects included, through rt.
func WithTransport(rt http.RoundTripper) ClientOption {
	return func(c *Client) { c.transport = rt }
}

// Client implements BundleStore using go-containerregistry.
type Client struct {
	keychain  authn.Keychain
	transport http.RoundTripper // nil is remote.DefaultTransport
	insecure  map[string]bool   // registry hosts to reach over plain HTTP
	// listTags lists a repository's tags; nil is remote.List. A test sets it to
	// observe the repository asked about, including the scheme it would be
	// reached over, which no loopback test registry can exercise
	// (go-containerregistry treats loopback as plain HTTP either way).
	listTags func(name.Repository, ...remote.Option) ([]string, error)
	// imageDigest reads a pushed image's digest; nil is v1.Image.Digest.
	imageDigest func(v1.Image) (v1.Hash, error)
}

// NewClient creates a new OCI client with the given keychain.
func NewClient(keychain authn.Keychain, opts ...ClientOption) *Client {
	c := &Client{keychain: keychain}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// remoteOptions builds the remote.Option slice for all OCI operations.
func (c *Client) remoteOptions(ctx context.Context) []remote.Option {
	return c.withTransport(ctx, remote.WithAuthFromKeychain(c.keychain), remote.WithContext(ctx))
}

// withTransport appends the client's Transport for ctx, when it has one,
// and the User-Agent ctx names, when it names one, to opts.
func (c *Client) withTransport(ctx context.Context, opts ...remote.Option) []remote.Option {
	if t := c.Transport(ctx); t != nil {
		opts = append(opts, remote.WithTransport(t))
	}
	if ua := UserAgentFrom(ctx); ua != "" {
		opts = append(opts, remote.WithUserAgent(ua))
	}
	return opts
}

type userAgentKey struct{}

// WithUserAgent returns ctx asking every registry request made with it to
// start its User-Agent with ua, such as agent-<tool> for a run an agent drives.
func WithUserAgent(ctx context.Context, ua string) context.Context {
	return context.WithValue(ctx, userAgentKey{}, ua)
}

// UserAgentFrom is the User-Agent WithUserAgent stored, empty when none.
func UserAgentFrom(ctx context.Context) string {
	ua, _ := ctx.Value(userAgentKey{}).(string)
	return ua
}

// candidateProvider is implemented by keychains that can enumerate all
// credential sources for a registry so the Client can fall through on rejection.
type candidateProvider interface {
	Candidates(authn.Resource) ([]CredSource, error)
}

// wrapIfErr wraps a non-nil remote error into a domain error, passing nil through.
func wrapIfErr(ref string, err error) error {
	if err == nil {
		return nil
	}
	return wrapRemoteError(ref, err)
}

// doWithAuth runs op against each credential source in priority order, falling
// through to the next source when the registry returns 401/403. The first source
// that succeeds wins. Non-auth errors are returned immediately (wrapped). If all
// sources are rejected, a source-named AuthenticationError is returned.
func (c *Client) doWithAuth(ctx context.Context, res authn.Resource, ref string, op func(opts []remote.Option) error) error {
	cp, ok := c.keychain.(candidateProvider)
	if !ok {
		return wrapIfErr(ref, op(c.remoteOptions(ctx)))
	}

	cands, err := cp.Candidates(res)
	if err != nil {
		return wrapIfErr(ref, op(c.remoteOptions(ctx)))
	}
	if len(cands) == 0 {
		cands = []CredSource{{Name: "anonymous", Authenticator: authn.Anonymous}}
	}

	var tried, rejected []string
	var lastErr error
	for _, cand := range cands {
		tried = append(tried, cand.Name)
		err := op(c.withTransport(ctx, remote.WithAuth(cand.Authenticator), remote.WithContext(ctx)))
		switch {
		case err == nil:
			return nil
		case isAuthError(err):
			rejected = append(rejected, cand.Name)
			lastErr = err
		default:
			return wrapRemoteError(ref, err)
		}
	}
	return &AuthenticationError{Ref: ref, Err: lastErr, Tried: tried, Rejected: rejected}
}

// parseRef parses an OCI reference string. When
// the ref's registry host is marked insecure, name.Insecure is applied for that
// parse only, so that host is reached over plain HTTP without affecting others.
//
// A reference that names no registry host is refused: go-containerregistry
// would read it from Docker Hub, so a repository path built from an empty
// registry (".", "pacto-sources") reached a registry no caller named, and
// with no route out every such read hung until its retries ran out.
func (c *Client) parseRef(ref string) (name.Reference, error) {
	if !namesRegistry(ref) {
		return nil, &InvalidRefError{Ref: ref, Err: errNoRegistry}
	}
	r, err := name.ParseReference(ref)
	if err != nil {
		return nil, &InvalidRefError{Ref: ref, Err: err}
	}
	if c.insecure[r.Context().RegistryStr()] {
		if ir, ierr := name.ParseReference(ref, name.Insecure); ierr == nil {
			return ir, nil
		}
	}
	return r, nil
}

// errNoRegistry is why a reference that names no registry host is refused.
var errNoRegistry = errors.New("the reference names no registry host (such as registry.example.com/team/service)")

// namesRegistry says ref's first path segment is a registry host, by
// go-containerregistry's own rule: it holds a "." or a ":", or is localhost.
func namesRegistry(ref string) bool {
	host, _, found := strings.Cut(ref, "/")
	return found && (strings.ContainsAny(host, ".:") || host == "localhost")
}

// Do parses ref with the client's plain-HTTP hosts and runs op against it under
// each of the client's credentials in turn, exactly as Push and Pull do, so a
// caller that needs a registry operation this client has no method for still
// gets the same credential fall-through and typed errors.
func (c *Client) Do(ctx context.Context, ref string, op func(r name.Reference, opts []remote.Option) error) error {
	r, err := c.parseRef(ref)
	if err != nil {
		return err
	}
	return c.doWithAuth(ctx, r.Context(), ref, func(opts []remote.Option) error { return op(r, opts) })
}

// Push converts a Bundle to an OCI image and pushes it to the given reference.
// Returns the digest of the pushed image.
func (c *Client) Push(ctx context.Context, ref string, bundle *contract.Bundle) (string, error) {
	r, err := c.parseRef(ref)
	if err != nil {
		return "", err
	}

	logging.LoggerFromContext(ctx).Debug("building OCI image from bundle", "ref", ref)
	img, err := bundleToImage(bundle)
	if err != nil {
		return "", fmt.Errorf("failed to build OCI image: %w", err)
	}

	logging.LoggerFromContext(ctx).Debug("writing image to registry", "ref", ref)
	if err := c.doWithAuth(ctx, r.Context(), ref, func(opts []remote.Option) error {
		return remote.Write(r, img, opts...)
	}); err != nil {
		return "", err
	}

	digestOf := c.imageDigest
	if digestOf == nil {
		digestOf = v1.Image.Digest
	}
	digest, err := digestOf(img)
	if err != nil {
		return "", fmt.Errorf("failed to compute digest: %w", err)
	}

	logging.LoggerFromContext(ctx).Debug("image pushed successfully", "ref", ref, "digest", digest.String())
	return digest.String(), nil
}

// Pull fetches an OCI image from the given reference and converts it to a Bundle.
func (c *Client) Pull(ctx context.Context, ref string) (*contract.Bundle, error) {
	r, err := c.parseRef(ref)
	if err != nil {
		return nil, err
	}

	logging.LoggerFromContext(ctx).Debug("fetching image from registry", "ref", ref)
	var img v1.Image
	if err := c.doWithAuth(ctx, r.Context(), ref, func(opts []remote.Option) error {
		var opErr error
		img, opErr = remote.Image(r, opts...)
		return opErr
	}); err != nil {
		return nil, err
	}

	logging.LoggerFromContext(ctx).Debug("extracting bundle from image", "ref", ref)
	bundle, err := imageToBundle(img)
	if err != nil {
		return nil, &InvalidBundleError{Ref: ref, Err: err}
	}

	return bundle, nil
}

// Resolve resolves a reference to its digest.
func (c *Client) Resolve(ctx context.Context, ref string) (string, error) {
	r, err := c.parseRef(ref)
	if err != nil {
		return "", err
	}

	logging.LoggerFromContext(ctx).Debug("resolving digest", "ref", ref)
	var desc *v1.Descriptor
	if err := c.doWithAuth(ctx, r.Context(), ref, func(opts []remote.Option) error {
		var opErr error
		desc, opErr = remote.Head(r, opts...)
		return opErr
	}); err != nil {
		return "", err
	}

	logging.LoggerFromContext(ctx).Debug("resolved digest", "ref", ref, "digest", desc.Digest.String())
	return desc.Digest.String(), nil
}

// ListTags returns all tags available for the given repository.
//
// The repository is parsed through parseRef, so the per-host plain-HTTP
// allowance decides how this host is reached exactly as it does for a pull. A
// separate name.NewRepository parse silently skipped it, and only for
// REPOSITORY questions: an in-cluster registry named by a service FQDN (not
// localhost, so https by default) could be pulled from by digest yet never
// asked which versions it holds — so resolving a semver constraint and
// discovering the newest published revision failed on a registry the client was
// explicitly told to reach over HTTP. A reference carries a tag or digest the
// repository does not; only its Context() (the repository) is used here.
func (c *Client) ListTags(ctx context.Context, repo string) ([]string, error) {
	ref, err := c.parseRef(repo)
	if err != nil {
		return nil, err
	}
	r := ref.Context()

	logging.LoggerFromContext(ctx).Debug("listing tags", "repo", repo)
	var tags []string
	if err := c.doWithAuth(ctx, r, repo, func(opts []remote.Option) error {
		list := c.listTags
		if list == nil {
			list = remote.List
		}
		var opErr error
		tags, opErr = list(r, opts...)
		return opErr
	}); err != nil {
		return nil, err
	}

	logging.LoggerFromContext(ctx).Debug("tags listed", "repo", repo, "count", len(tags))
	return tags, nil
}

// Layer returns the media type and the compressed bytes of the single layer
// of ref. A manifest with more than one layer, and a layer over limit bytes, is
// refused before its bytes are read.
func (c *Client) Layer(ctx context.Context, ref string, limit int64) (string, []byte, error) {
	var mediaType string
	var data []byte
	err := c.Do(ctx, ref, func(r name.Reference, opts []remote.Option) error {
		desc, err := remote.Get(r, opts...)
		if err != nil {
			return err
		}
		var m struct {
			Layers []v1.Descriptor `json:"layers"`
		}
		if err := json.Unmarshal(desc.Manifest, &m); err != nil {
			return &InvalidBundleError{Ref: ref, Err: err}
		}
		switch l := m.Layers; {
		case len(l) != 1:
			return fmt.Errorf("%s holds %s; a deploy artifact holds one", ref, words.Count(len(l), "layer", "layers"))
		case l[0].Size > limit:
			return fmt.Errorf("the layer of %s is %s, over the %d Pacto reads", ref, words.Count(l[0].Size, "byte", "bytes"), limit)
		}
		layer, err := remote.Layer(r.Context().Digest(m.Layers[0].Digest.String()), opts...)
		var rc io.ReadCloser
		if err == nil {
			rc, err = layer.Compressed()
		}
		if err != nil {
			return err
		}
		defer func() { _ = rc.Close() }()
		if data, err = boundio.ReadAll(rc, limit); errors.Is(err, boundio.ErrTooLarge) {
			err = fmt.Errorf("the layer of %s is over the %s Pacto reads", ref, words.Count(limit, "byte", "bytes"))
		}
		mediaType = string(m.Layers[0].MediaType)
		return err
	})
	return mediaType, data, err
}

// Annotations returns the manifest annotations of ref (a tag or digest
// reference). Delivery reads an artifact's delivery.pacto.trianalab.io/contract annotation through
// it, so a deployable artifact can name the contract it was built from.
func (c *Client) Annotations(ctx context.Context, ref string) (map[string]string, error) {
	r, err := c.parseRef(ref)
	if err != nil {
		return nil, err
	}
	var desc *remote.Descriptor
	if err := c.doWithAuth(ctx, r.Context(), ref, func(opts []remote.Option) error {
		var opErr error
		desc, opErr = remote.Get(r, opts...)
		return opErr
	}); err != nil {
		return nil, err
	}
	var m struct {
		Annotations map[string]string `json:"annotations"`
	}
	if err := json.Unmarshal(desc.Manifest, &m); err != nil {
		return nil, &InvalidBundleError{Ref: ref, Err: err}
	}
	return m.Annotations, nil
}
