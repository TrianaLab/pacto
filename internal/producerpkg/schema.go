// Package producerpkg reads a producer's schema at the exact version in
// use: the definitions installed on the member a target names, else the
// package's own (a Crossplane package's base layer) or a chart's
// values.schema.json, pulled by digest and cached by digest. It is the
// one place the CLI reads producer packages from a registry or a cluster.
package producerpkg

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/producer"
)

// MaxEntry is the most bytes one schema source (a package stream, a values
// schema, a cache entry) is read up to.
const MaxEntry = 16 << 20

// Reader reads producer schemas. Config is the config of a kubeconfig
// context; Keychain and Insecure (registry hosts spoken to over plain
// HTTP) are how packages are pulled; CacheDir keeps schemas read from
// packages by digest ("" keeps none).
type Reader struct {
	Config   func(context string) (*rest.Config, error)
	Keychain authn.Keychain
	Insecure []string
	CacheDir string
}

// Schema is the schema of the producer d declares, in this order: the
// definitions installed on the member t.Cluster names (as a kubeconfig
// context) that the revision of d's package digest owns; else the
// package's definitions or the chart's values schema, pulled by digest.
// When the member answered, Stored holds what it stores (empty when it
// holds none of them); a member that does not answer leaves Stored nil,
// so whether a change strands a version stays unknown. A package that
// cannot be pulled is an error: the schema is unknown, never guessed.
func (r *Reader) Schema(ctx context.Context, d producer.Doc, t block.Target) (producer.Schema, error) {
	digest := digestOf(d.Spec.Package)
	var stored map[string][]string
	if t.Cluster != "" {
		defs, st, err := r.cluster(ctx, t.Cluster, digest)
		if err == nil && len(defs) > 0 {
			s, err := producer.FromDefinitions(defs, d.Version)
			s.Source, s.Stored = producer.ReadCluster, st
			return s, err
		}
		if err == nil {
			stored = st
		}
	}
	s, err := r.packaged(ctx, d, digest)
	s.Stored = stored
	return s, err
}

// hexDigest is a sha256 digest's hex.
var hexDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

// digestOf is the sha256 hex ref pins, "" when it pins none.
func digestOf(ref string) string {
	_, d, _ := strings.Cut(ref, "@sha256:")
	if !hexDigest.MatchString(d) {
		return ""
	}
	return d
}

// packaged is d's schema from its package, from the cache when an entry
// for its digest is kept.
func (r *Reader) packaged(ctx context.Context, d producer.Doc, digest string) (producer.Schema, error) {
	if s, ok := r.cached(digest); ok {
		return s, nil
	}
	ref, err := r.reference(d.Spec.Package)
	if err != nil {
		return producer.Schema{}, err
	}
	read := r.packageSchema
	if d.Spec.Type == producer.TypeChart {
		read = r.chartSchema
	}
	s, err := read(ctx, ref, d.Version)
	if err != nil {
		return producer.Schema{}, err
	}
	r.keep(digest, s)
	return s, nil
}

// reference is the digest reference of pkg (oci:// allowed), spoken to
// over plain HTTP when its host is in Insecure.
func (r *Reader) reference(pkg string) (name.Digest, error) {
	pkg = strings.TrimPrefix(pkg, "oci://")
	host, _, _ := strings.Cut(pkg, "/")
	var opts []name.Option
	if slices.Contains(r.Insecure, host) {
		opts = append(opts, name.Insecure)
	}
	return name.NewDigest(pkg, opts...)
}

// remote is the pull options of ctx.
func (r *Reader) remote(ctx context.Context) []remote.Option {
	return []remote.Option{remote.WithContext(ctx), remote.WithAuthFromKeychain(r.Keychain)}
}
