package delivery

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/lock"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// Registry is the read-only registry access delivery needs. *oci.Client
// implements it.
type Registry interface {
	Annotations(ctx context.Context, ref string) (map[string]string, error)
	Pull(ctx context.Context, ref string) (*contract.Bundle, error)
	// Layer returns the media type and the still-compressed bytes of the
	// single layer of ref, refusing a manifest with more than one layer and
	// a layer over limit bytes.
	Layer(ctx context.Context, ref string, limit int64) (string, []byte, error)
}

// RepoFromURL turns a Flux OCIRepository spec.url ("oci://host/path") into a
// repository reference.
func RepoFromURL(url string) string { return strings.TrimPrefix(url, "oci://") }

// registryTimeout bounds one registry lookup made while planning. A registry
// that answers takes milliseconds; one that is down otherwise holds a plan (and
// a propose, and a dashboard request) for as long as the transport retries.
var registryTimeout = 10 * time.Second

// WithRegistryTimeout bounds a registry lookup made while planning.
func WithRegistryTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, registryTimeout)
}

// SourceRevisionAnnotation is the source revision pacto publish stamps on
// every manifest it pushes. An annotation, not signed.
const SourceRevisionAnnotation = "org.opencontainers.image.revision"

// ResolveRevision reads the contract the artifact repo@digest names. Failures
// are carried in Revision.Err rather than returned: plan() turns an unreadable
// contract into an Unknown verdict, which holds the change for a person.
//
// The lookup is bounded: a registry that does not answer within the bound
// gives an unreadable contract that says so, never a plan that waits on it.
func ResolveRevision(ctx context.Context, reg Registry, repo, digest string) Revision {
	r := Revision{Digest: digest}
	if digest == "" {
		return r
	}
	r.Repository = repo
	bounded, cancel := WithRegistryTimeout(ctx)
	defer cancel()
	timedOut := func(err error) string { return registryErr(ctx, err) }
	ann, err := reg.Annotations(bounded, repo+"@"+digest)
	if err != nil {
		r.Err = timedOut(err)
		return r
	}
	r.SourceRevision = ann[SourceRevisionAnnotation]
	ref := ann[ContractAnnotation]
	if ContractDigest(ref) == "" {
		r.Err = "the artifact has no digest-pinned " + ContractAnnotation + " annotation"
		r.NoContract = true
		return r
	}
	r.ContractRef = ref
	pullContract(bounded, reg, &r, timedOut)
	return r
}

// pullContract reads the contract r.ContractRef names into r, with its
// configuration references resolved, or says why in r.Err.
func pullContract(ctx context.Context, reg Registry, r *Revision, timedOut func(error) string) {
	b, err := reg.Pull(ctx, contract.TrimOCIScheme(r.ContractRef))
	if err != nil {
		r.Err = timedOut(err)
		return
	}
	r.Bundle, r.resolver = b, registryResolver{reg}
	r.ConfigRefs, _ = validation.ResolveConfigRefs(ctx, lockPinned(b), b.FS, validation.ConfigRefOptions{Resolver: r.resolver})
}

// lockPinned is b's contract with each configuration reference its own
// pacto.lock pins moved to the locked digest, so a reference by tag resolves
// to the content the consumer locked, never to whatever the tag names now.
// Only a root entry of the lock that records this very reference pins it; a
// lock Pacto cannot read pins nothing.
func lockPinned(b *contract.Bundle) *contract.Contract {
	l, _ := lock.ReadFS(b.FS) //nolint:errcheck // an unreadable lockfile is no lock
	if l == nil {
		return b.Contract
	}
	c := *b.Contract
	c.Configurations = slices.Clone(c.Configurations)
	for i, cfg := range c.Configurations {
		e, ok := l.RootReference("config", cfg.Name)
		repo, _, digest := contract.SplitOCIRef(cfg.Ref)
		if ok && e.Ref == cfg.Ref && e.Digest != "" && digest == "" {
			c.Configurations[i].Ref = repo + "@" + e.Digest
		}
	}
	return &c
}

// ResolveContract reads the contract a digest-pinned contract reference
// names, bounded like ResolveRevision: Digest is the contract digest, and a
// reference that pins none, or a registry that does not answer, gives a
// revision whose Err says why.
func ResolveContract(ctx context.Context, reg Registry, ref string) Revision {
	r := Revision{ContractRef: ref, Digest: ContractDigest(ref)}
	if r.Digest == "" {
		r.Err = "the contract reference " + ref + " pins no digest"
		return r
	}
	bounded, cancel := WithRegistryTimeout(ctx)
	defer cancel()
	pullContract(bounded, reg, &r, func(err error) string { return registryErr(ctx, err) })
	return r
}

// registryErr says why a registry read bounded under ctx failed: the bound
// when it ran out and ctx itself did not end.
func registryErr(ctx context.Context, err error) string {
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		return "the registry did not answer within " + registryTimeout.String()
	}
	return refusal.Cause(ctx, err)
}

// registryResolver resolves a published contract's configuration refs from the
// registry. A published contract cannot name a local directory, so it resolves
// oci:// refs only.
type registryResolver struct{ reg Registry }

func (r registryResolver) ResolveBundle(ctx context.Context, ref string) (*contract.Bundle, error) {
	if !strings.HasPrefix(ref, "oci://") {
		return nil, errors.New("a published contract resolves oci:// refs only")
	}
	return r.reg.Pull(ctx, contract.TrimOCIScheme(ref))
}
