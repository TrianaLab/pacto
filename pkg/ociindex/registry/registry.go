// Package registry reaches an OCI registry for pkg/ociindex through Pacto's
// referrer client (pkg/ocireferrer): the shared keychain, the insecure-host
// list, oras-go's paged tag and Referrers listings, and its retry transport,
// which backs off on 429 and 5xx answers and honours Retry-After. The core
// package stays free of oras-go; only this adapter links it.
//
// A registry without the Referrers API answers [ociindex.ErrReferrersUnsupported]
// here and the index reads the tag schema instead: the adapter never asks
// oras-go to fall back to the shared referrers tag on its own.
//
// Experimental: not covered by semantic versioning.
package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/errdef"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// tagPageSize is the tag listing page size asked for.
const tagPageSize = 100

// Registry is an [ociindex.Registry] over pkg/ocireferrer.
type Registry struct {
	opts  ocireferrer.Options
	mu    sync.Mutex
	repos map[string]*remote.Repository
}

// New returns a Registry that opens every repository with opts.
func New(opts ocireferrer.Options) *Registry {
	return &Registry{opts: opts, repos: map[string]*remote.Repository{}}
}

// repo opens path once, so its token cache serves every later call.
func (r *Registry) repo(path string) (*remote.Repository, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if repo := r.repos[path]; repo != nil {
		return repo, nil
	}
	repo, err := ocireferrer.Open(path, r.opts)
	if err != nil {
		return nil, err
	}
	repo.TagListPageSize = tagPageSize
	r.repos[path] = repo
	return repo, nil
}

// Tags lists every tag of path from the start, one page per call of fn.
func (r *Registry) Tags(ctx context.Context, path string, fn func([]string) error) error {
	repo, err := r.repo(path)
	if err != nil {
		return err
	}
	return repo.Tags(ctx, "", fn)
}

// manifest is the part of an image manifest or index the index reads.
type manifest struct {
	ArtifactType string `json:"artifactType"`
	Config       struct{ MediaType string }
	Annotations  map[string]string `json:"annotations"`
	Subject      *struct{ Digest string }
	Manifests    []ocispec.Descriptor `json:"manifests"`
}

// Manifest resolves reference in path and reads its manifest.
func (r *Registry) Manifest(ctx context.Context, path, reference string) (ociindex.Descriptor, error) {
	repo, err := r.repo(path)
	if err != nil {
		return ociindex.Descriptor{}, err
	}
	desc, rc, err := repo.FetchReference(ctx, reference)
	if err != nil {
		return ociindex.Descriptor{}, err
	}
	defer func() { _ = rc.Close() }() // a read-only body
	// oras-go refuses a manifest past MaxMetadataBytes (4 MiB) before the
	// body is read; a fetch by tag is not verified, so it is checked here.
	//
	// ponytail: sha256 only, which is every digest Pacto and the registries it
	// reads write; verify through the digest's own algorithm if one serves
	// another.
	body, err := io.ReadAll(rc)
	switch {
	case err != nil:
		return ociindex.Descriptor{}, err
	case digest.FromBytes(body) != desc.Digest:
		return ociindex.Descriptor{}, fmt.Errorf("the manifest of %s:%s does not match its digest %s", path, reference, desc.Digest)
	}
	var m manifest
	if err := json.Unmarshal(body, &m); err != nil {
		return ociindex.Descriptor{}, fmt.Errorf("the manifest of %s:%s: %w", path, reference, err)
	}
	out := ociindex.Descriptor{
		Digest: desc.Digest.String(), MediaType: desc.MediaType, Annotations: m.Annotations,
		ArtifactType: m.ArtifactType,
	}
	if out.ArtifactType == "" { // the distribution spec's own fallback
		out.ArtifactType = m.Config.MediaType
	}
	if m.Subject != nil {
		out.Subject = m.Subject.Digest
	}
	for _, d := range m.Manifests {
		out.Manifests = append(out.Manifests, convert(d))
	}
	return out, nil
}

// Referrers lists the referrers of subject in path, one page per call of fn.
func (r *Registry) Referrers(ctx context.Context, path, subject string, fn func([]ociindex.Descriptor) error) error {
	repo, err := r.repo(path)
	if err != nil {
		return err
	}
	err = repo.Referrers(ctx, ocispec.Descriptor{Digest: digest.Digest(subject)}, "", func(page []ocispec.Descriptor) error {
		out := make([]ociindex.Descriptor, len(page))
		for i, d := range page {
			out[i] = convert(d)
		}
		return fn(out)
	})
	if errors.Is(err, errdef.ErrUnsupported) {
		return fmt.Errorf("%s: %w", path, ociindex.ErrReferrersUnsupported)
	}
	return err
}

func convert(d ocispec.Descriptor) ociindex.Descriptor {
	return ociindex.Descriptor{Digest: d.Digest.String(), MediaType: d.MediaType, ArtifactType: d.ArtifactType, Annotations: d.Annotations}
}

// Payload reads the one layer of the manifest digest in path, at most max
// bytes, verified against its descriptor. A manifest with any other number
// of layers, or a layer over max, is an error: evidence is one document.
func (r *Registry) Payload(ctx context.Context, path, digest string, max int64) ([]byte, error) {
	repo, err := r.repo(path)
	if err != nil {
		return nil, err
	}
	desc, rc, err := repo.FetchReference(ctx, digest)
	if err != nil {
		return nil, err
	}
	raw, err := content.ReadAll(rc, desc)
	_ = rc.Close() // a read-only body
	if err != nil {
		return nil, err
	}
	var m ocispec.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("the manifest of %s@%s: %w", path, digest, err)
	}
	switch {
	case len(m.Layers) != 1:
		return nil, fmt.Errorf("%s@%s has %s, not the one document evidence is", path, digest, words.Count(len(m.Layers), "layer", "layers"))
	case m.Layers[0].Size > max:
		return nil, fmt.Errorf("%s@%s: its layer is %s, over the %d-byte bound: %w", path, digest, words.Count(m.Layers[0].Size, "byte", "bytes"), max, ociindex.ErrTooLarge)
	}
	return content.FetchAll(ctx, repo.Blobs(), m.Layers[0])
}
