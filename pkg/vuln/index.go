package vuln

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// Bounds on the evidence a Reader reads for one revision: images past
// MaxImages, or documents past MaxDocuments on one image, leave the revision
// unknown (evidenceUnreadable), never cut silently.
const (
	MaxImages    = 8
	MaxDocuments = 16
)

// evidenceKinds are the artifact types a Reader reads as evidence. The
// document's format is detected from its content (Parse); the type only
// says it is evidence. Signatures and every other referrer are skipped.
var evidenceKinds = map[string]bool{
	"application/spdx+json":              true,
	"application/vnd.cyclonedx+json":     true,
	"application/vnd.pacto.scan.v1+json": true,
	"application/sarif+json":             true,
	"application/vnd.osv+json":           true,
	"application/vnd.openvex+json":       true,
}

// IsEvidence reports whether artifactType is one a Reader reads as
// evidence.
func IsEvidence(artifactType string) bool { return evidenceKinds[artifactType] }

// ImageRef is one image a revision deploys, by repository and digest.
type ImageRef struct{ Repository, Digest string }

// Fetch reads the one document of the referrer digest in path, at most max
// bytes (pkg/ociindex/registry's Registry.Payload).
type Fetch func(ctx context.Context, path, digest string, max int64) ([]byte, error)

// Reader reads the vulnerability evidence attached to the images of a
// revision. ImagesOf names the images a bundle deploys (its images record;
// nil images and no error is a revision that deploys none). Revision lists
// each image's referrers straight from Direct, Indexed reads them from
// Index; both judge each document with Verdict, which knows whose revision
// it reads (a per-service pin counts). Indexed keeps the verdict the
// index's own verifier gave an entry when Verdict is nil. Fetch reads each
// document, bounded.
type Reader struct {
	Index    *ociindex.Index
	Direct   ociindex.Registry
	Fetch    Fetch
	Verdict  func(ctx context.Context, path string, d ociindex.Descriptor) string
	ImagesOf func(ctx context.Context, bundleRef string) ([]ImageRef, error)
}

// doc is one evidence referrer of an image, before it is read.
type doc struct {
	kind    string
	digest  string
	time    time.Time
	verdict string
}

// errOverBound stops a listing past MaxDocuments evidence documents.
var errOverBound = fmt.Errorf("more than %d evidence documents are attached to one image", MaxDocuments)

// Revision reads the evidence of bundleRef's images through the registry's
// referrers listing: the gate's read of one revision.
func (r Reader) Revision(ctx context.Context, bundleRef string) Evidence {
	imgs, e, ok := r.images(ctx, bundleRef)
	if !ok {
		return e
	}
	for _, img := range imgs {
		var docs []doc
		err := r.Direct.Referrers(ctx, img.Repository, img.Digest, func(page []ociindex.Descriptor) error {
			for _, d := range page {
				if !evidenceKinds[cmp.Or(d.ArtifactType, d.MediaType)] {
					continue
				}
				if len(docs) == MaxDocuments {
					return errOverBound
				}
				t, _ := time.Parse(time.RFC3339, d.Annotations[ociindex.AnnCreated])
				docs = append(docs, doc{kind: cmp.Or(d.ArtifactType, d.MediaType), digest: d.Digest, time: t, verdict: r.Verdict(ctx, img.Repository, d)})
			}
			return nil
		})
		if err != nil {
			return Evidence{Err: fmt.Sprintf("the referrers of %s@%s: %v", img.Repository, img.Digest, err)}
		}
		e.Images = append(e.Images, r.read(ctx, img, docs))
	}
	return e
}

// Indexed reads the evidence of bundleRef's images through the registry
// index, synced first: the fleet's read. An image repository the index does
// not cover leaves the revision unknown (indexIncomplete), never clean.
// Evidence folded past the index window is read back with Index.History
// when the image has no evidence inside it.
//
// ponytail: every call syncs each image repository (a delta after the first
// walk); sync once per refresh when many revisions share repositories.
func (r Reader) Indexed(ctx context.Context, bundleRef string) (Evidence, ociindex.Coverage) {
	imgs, e, ok := r.images(ctx, bundleRef)
	cov := ociindex.Coverage{Complete: true}
	if !ok {
		return e, cov
	}
	for _, img := range imgs {
		host, repo, _ := strings.Cut(img.Repository, "/")
		_ = r.Index.Notify(img.Repository, img.Digest) // an image pushed by digest has no tag to walk from
		_ = r.Index.Sync(ctx, img.Repository)          // a failed sync reads as Unknown in the coverage
		page, err := r.Index.Query(ociindex.Query{Registry: host, Repository: repo, Subject: img.Digest, Limit: ociindex.MaxLimit})
		if err == nil && !page.Complete {
			err = errors.New(strings.Join(page.Unknown, "; "))
		}
		if err != nil {
			cov.Complete, cov.Unknown = false, append(cov.Unknown, err.Error())
			return Evidence{Err: "the registry index does not cover " + img.Repository + ": " + err.Error(), Incomplete: true}, cov
		}
		cov.AsOf = oldest(cov.AsOf, page.AsOf)
		docs, err := r.indexed(ctx, img, host, repo, page.Entries)
		if err != nil {
			return Evidence{Err: fmt.Sprintf("the evidence of %s@%s: %v", img.Repository, img.Digest, err)}, cov
		}
		e.Images = append(e.Images, r.read(ctx, img, docs))
	}
	return e, cov
}

// indexed is the evidence among an image's indexed entries, or read back
// with History when the index holds none inside its window and its
// summaries show some folded past it.
func (r Reader) indexed(ctx context.Context, img ImageRef, host, repo string, entries []ociindex.Entry) ([]doc, error) {
	docs, err := r.evidenceDocs(ctx, img, entries)
	if err != nil || len(docs) > 0 || !r.folded(host, repo, img.Digest) {
		return docs, err
	}
	page, err := r.Index.History(ctx, img.Repository, img.Digest, ociindex.Query{Limit: MaxDocuments})
	if err != nil {
		return nil, err
	}
	return r.evidenceDocs(ctx, img, page.Entries)
}

// folded reports whether the index's summaries name evidence attached to
// digest that fell out of the window.
//
// ponytail: a summary keeps the subject of its newest folded entry only, so
// an image whose evidence folded before a sibling's reads noSbom (unknown,
// never clean); read every subject back if that shows.
func (r Reader) folded(host, repo, digest string) bool {
	page, _ := r.Index.Summaries(ociindex.Query{Registry: host, Repository: repo, Limit: ociindex.MaxLimit}) // no cursor, so no error
	for _, s := range page.Summaries {
		if s.Subject == digest && evidenceKinds[s.Kind] {
			return true
		}
	}
	return false
}

// evidenceDocs keeps img's evidence entries, each judged by Verdict (else
// with the verdict the index gave it); past MaxDocuments it is
// errOverBound.
func (r Reader) evidenceDocs(ctx context.Context, img ImageRef, entries []ociindex.Entry) ([]doc, error) {
	var docs []doc
	for _, en := range entries {
		if !evidenceKinds[en.Kind] {
			continue
		}
		if len(docs) == MaxDocuments {
			return nil, errOverBound
		}
		verdict := en.Verdict
		if r.Verdict != nil {
			verdict = r.Verdict(ctx, img.Repository, ociindex.Descriptor{Digest: en.Digest, ArtifactType: en.Kind})
		}
		docs = append(docs, doc{kind: en.Kind, digest: en.Digest, time: en.Time, verdict: verdict})
	}
	return docs, nil
}

// images is what bundleRef deploys, within MaxImages. ok is false when the
// answer is already e: a revision that deploys no image, or one whose
// images are unknown.
func (r Reader) images(ctx context.Context, bundleRef string) ([]ImageRef, Evidence, bool) {
	imgs, err := r.ImagesOf(ctx, bundleRef)
	switch {
	case err != nil:
		return nil, Evidence{Err: "the images record of " + bundleRef + ": " + err.Error()}, false
	case len(imgs) == 0:
		return nil, Evidence{NoImage: true}, false
	case len(imgs) > MaxImages:
		return nil, Evidence{Err: fmt.Sprintf("%s deploys %s, more than %d", bundleRef, words.Count(len(imgs), "image", "images"), MaxImages)}, false
	}
	return imgs, Evidence{}, true
}

// read fetches and parses each document of img, keeping its digest, time and
// verdict. A document that cannot be read or parsed is kept with its error,
// filed by its artifact type: listed, never used. One over its size bound
// reads ErrTooLarge, so an SBOM past it is sbomTooLarge.
func (r Reader) read(ctx context.Context, img ImageRef, docs []doc) Image {
	out := Image{Repository: img.Repository, Digest: img.Digest}
	for _, d := range docs {
		body, err := r.Fetch(ctx, img.Repository, d.digest, MaxBodyBytes)
		var v any
		if err == nil {
			v, _, err = Parse(body)
		}
		var errText string
		switch {
		case errors.Is(err, ErrTooLarge) || errors.Is(err, ociindex.ErrTooLarge):
			errText = ErrTooLarge.Error()
		case err != nil:
			errText = err.Error()
		}
		switch v := v.(type) {
		case *Inventory:
			out.Inventories = append(out.Inventories, Item[Inventory]{Digest: d.digest, Time: d.time, Verdict: d.verdict, Value: *v})
		case *Report:
			out.Reports = append(out.Reports, Item[Report]{Digest: d.digest, Time: d.time, Verdict: d.verdict, Value: *v})
		case *VEX:
			out.VEX = append(out.VEX, Item[VEX]{Digest: d.digest, Time: d.time, Verdict: d.verdict, Value: *v})
		default:
			file(&out, d, errText)
		}
	}
	return out
}

// file keeps an unread document of d's kind with why it was not read.
func file(img *Image, d doc, why string) {
	switch d.kind {
	case "application/spdx+json", "application/vnd.cyclonedx+json":
		img.Inventories = append(img.Inventories, Item[Inventory]{Digest: d.digest, Time: d.time, Verdict: d.verdict, Err: why})
	case "application/vnd.openvex+json":
		img.VEX = append(img.VEX, Item[VEX]{Digest: d.digest, Time: d.time, Verdict: d.verdict, Err: why})
	default:
		img.Reports = append(img.Reports, Item[Report]{Digest: d.digest, Time: d.time, Verdict: d.verdict, Err: why})
	}
}

func oldest(a, b time.Time) time.Time {
	if a.IsZero() || b.Before(a) {
		return b
	}
	return a
}
