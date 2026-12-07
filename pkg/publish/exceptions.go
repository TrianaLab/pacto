package publish

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/vuln"
)

// maxExceptionManifest is the largest acceptance manifest ReadExceptions
// fetches.
const maxExceptionManifest = 4 << 10

// ExceptionQuery is what ReadExceptions reads: the acceptance records
// attached to Digest (sha256:<hex>), the bundle of Service (a service key)
// at Version, verified with Verify (the installation's person signers) and
// judged with Rules and Owner at AsOf (delivery.JudgeException).
type ExceptionQuery struct {
	Digest, Service, Version string
	Verify                   func([]byte) (delivery.PublisherIdentity, time.Time, error)
	Rules                    []delivery.SignerClassRule
	Owner                    delivery.AcceptanceOwner
	AsOf                     time.Time
}

// ReadExceptions reads at most delivery.MaxAcceptances acceptance records
// attached to q.Digest in repo, referrers first then write-once tags sorted
// by name, and returns the vulnerability exceptions among them that count:
// each id's newest record, none once it is withdrawn.
// A record that cannot be read, is no acceptance of that subject or does
// not verify covers nothing; only a listing that fails is an error. A
// client plan and the promoter read exceptions through it, so both count
// the same ones.
func ReadExceptions(ctx context.Context, repo *remote.Repository, q ExceptionQuery) ([]vuln.Exception, error) {
	subject, err := repo.Resolve(ctx, q.Digest)
	if err != nil {
		return nil, err
	}
	descs, tags, err := ocireferrer.Attached(ctx, repo, subject, delivery.AcceptanceTagPrefix+subject.Digest.Encoded()+"-")
	if err != nil {
		return nil, err
	}
	var cands []ocispec.Descriptor
	seen := map[digest.Digest]bool{}
	for _, d := range descs {
		// A registry that ignores artifactType lists the empty JSON config type.
		if d.ArtifactType == delivery.AcceptanceArtifactType || d.ArtifactType == ocispec.MediaTypeEmptyJSON {
			cands, seen[d.Digest] = append(cands, d), true
		}
	}
	slices.Sort(tags)
	for _, t := range tags {
		// A tag names its manifest's first 12 hex; a record both a referrer
		// and a tag is read once.
		if d, err := repo.Resolve(ctx, t); err == nil && !seen[d.Digest] && strings.HasPrefix(d.Digest.Encoded(), t[strings.LastIndex(t, "-")+1:]) {
			cands, seen[d.Digest] = append(cands, d), true
		}
	}
	var judged []delivery.JudgedException
	for _, d := range cands[:min(len(cands), delivery.MaxAcceptances)] {
		bundle := exceptionLayer(ctx, repo, d, subject.Digest)
		if x, ok := delivery.JudgeException(bundle, q.Verify, q.Digest, q.Service, q.Version, q.Rules, q.Owner, q.AsOf); ok {
			judged = append(judged, x)
		}
	}
	return delivery.NewestExceptions(judged), nil
}

// exceptionLayer is the record layer of the acceptance manifest d attached
// to subject, nil when it cannot be read or is no such acceptance; sizes are
// checked before anything is fetched.
func exceptionLayer(ctx context.Context, repo *remote.Repository, d ocispec.Descriptor, subject digest.Digest) []byte {
	if d.Size > maxExceptionManifest {
		return nil
	}
	raw, err := content.FetchAll(ctx, repo, d)
	if err != nil {
		return nil
	}
	var m ocispec.Manifest
	if json.Unmarshal(raw, &m) != nil || m.ArtifactType != delivery.AcceptanceArtifactType || len(m.Layers) != 1 ||
		m.Subject == nil || m.Subject.Digest != subject || m.Layers[0].Size > delivery.MaxAcceptanceBytes {
		return nil
	}
	b, err := content.FetchAll(ctx, repo, m.Layers[0])
	if err != nil {
		return nil
	}
	return b
}
