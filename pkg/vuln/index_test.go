package vuln

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/ociindex"
)

// imgRepo is the image repository the reader tests attach evidence to.
const imgRepo = "ghcr.io/acme/payments"

var imgDigest = "sha256:" + strings.Repeat("1", 64)

// evidenceRegistry is an in-memory registry: one image, tagged, and the
// referrers attached to it, each with its document.
type evidenceRegistry struct {
	referrers []ociindex.Descriptor
	bodies    map[string][]byte
	listErr   error
	fetchErr  error
	verdicts  map[string]string
}

func (f *evidenceRegistry) attach(kind, digest, file, created string) {
	body, err := os.ReadFile(file)
	if err != nil {
		body = []byte(file) // an inline document
	}
	f.bodies[digest] = body
	f.referrers = append(f.referrers, ociindex.Descriptor{Digest: digest, ArtifactType: kind, Subject: imgDigest,
		Annotations: map[string]string{ociindex.AnnCreated: created}})
}

func newEvidenceRegistry() *evidenceRegistry {
	f := &evidenceRegistry{bodies: map[string][]byte{}, verdicts: map[string]string{}}
	f.attach("application/spdx+json", "sha256:sbom", "testdata/spdx/payments.spdx.json", "2026-11-20T09:00:00Z")
	f.attach("application/vnd.pacto.scan.v1+json", "sha256:scan", "testdata/trivy/report.json", "2026-11-20T10:00:00Z")
	f.attach("application/vnd.openvex+json", "sha256:vex", "testdata/openvex/payments.openvex.json", "2026-11-20T11:00:00Z")
	f.referrers = append(f.referrers, ociindex.Descriptor{Digest: "sha256:sig", ArtifactType: "application/vnd.dev.sigstore.bundle.v0.3+json", Subject: imgDigest},
		ociindex.Descriptor{Digest: "sha256:legacy", MediaType: "application/vnd.oci.image.manifest.v1+json", Subject: imgDigest})
	return f
}

func (f *evidenceRegistry) Tags(_ context.Context, path string, fn func([]string) error) error {
	return fn([]string{"1.0.0"})
}

func (f *evidenceRegistry) Manifest(_ context.Context, path, ref string) (ociindex.Descriptor, error) {
	if ref == "1.0.0" || ref == imgDigest {
		return ociindex.Descriptor{Digest: imgDigest, ArtifactType: "application/vnd.oci.image.config.v1+json"}, nil
	}
	if ref == "sha256:other" { // a second image, pushed by digest, with nothing attached
		return ociindex.Descriptor{Digest: ref, ArtifactType: "application/vnd.oci.image.config.v1+json"}, nil
	}
	for _, d := range f.referrers {
		if d.Digest == ref {
			return d, nil
		}
	}
	return ociindex.Descriptor{}, errors.New("not found")
}

func (f *evidenceRegistry) Referrers(_ context.Context, path, subject string, fn func([]ociindex.Descriptor) error) error {
	if f.listErr != nil {
		return f.listErr
	}
	if subject != imgDigest {
		return fn(nil)
	}
	return fn(f.referrers)
}

func (f *evidenceRegistry) fetch(_ context.Context, path, digest string, max int64) ([]byte, error) {
	if f.fetchErr != nil {
		return nil, f.fetchErr
	}
	return f.bodies[digest], nil
}

func (f *evidenceRegistry) verdict(_ context.Context, _ string, d ociindex.Descriptor) string {
	if v, ok := f.verdicts[d.Digest]; ok {
		return v
	}
	return Verified
}

func (f *evidenceRegistry) reader(now time.Time) Reader {
	return Reader{
		Index:  ociindex.New(f, ociindex.Options{Verdict: f.verdict, Now: func() time.Time { return now }}),
		Direct: f, Fetch: f.fetch, Verdict: f.verdict,
		ImagesOf: func(context.Context, string) ([]ImageRef, error) {
			return []ImageRef{{Repository: imgRepo, Digest: imgDigest}}, nil
		},
	}
}

func pkgQuery(t *testing.T) Query {
	q, err := ParseQuery("openssl@>=0")
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func cveQuery(t *testing.T) Query {
	q, err := ParseQuery("CVE-2026-0001")
	if err != nil {
		t.Fatal(err)
	}
	return q
}

var readerNow = time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)

// checkPayments: the payments image carries its SBOM, its Trivy scan and
// its OpenVEX, each with its verdict and time; the signature is skipped.
func checkPayments(t *testing.T, e Evidence) {
	t.Helper()
	if e.Err != "" || len(e.Images) != 1 {
		t.Fatalf("%+v", e)
	}
	img := e.Images[0]
	if img.Repository != imgRepo || img.Digest != imgDigest || len(img.Inventories) != 1 || len(img.Reports) != 1 || len(img.VEX) != 1 {
		t.Fatalf("%+v", img)
	}
	if r := img.Reports[0]; r.Verdict != Verified || r.Digest != "sha256:scan" || !r.Time.Equal(time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)) || len(r.Value.Findings) == 0 {
		t.Fatalf("%+v", r)
	}
	if v := Evaluate(e, cveQuery(t), Options{Now: readerNow}, nil); v.Status != StatusNotAffected {
		t.Fatalf("%+v", v)
	}
}

// TestReaderRevision: the gate's read lists the image's referrers straight
// from the registry and parses each document by its content.
func TestReaderRevision(t *testing.T) {
	f := newEvidenceRegistry()
	checkPayments(t, f.reader(readerNow).Revision(t.Context(), "oci://ghcr.io/acme/payments-bundle@sha256:b"))
}

// TestReaderIndexed: the fleet's read finds the same evidence through the
// registry index, with the index's coverage.
func TestReaderIndexed(t *testing.T) {
	f := newEvidenceRegistry()
	e, cov := f.reader(readerNow).Indexed(t.Context(), "oci://ghcr.io/acme/payments-bundle@sha256:b")
	checkPayments(t, e)
	if !cov.Complete || cov.AsOf.IsZero() {
		t.Fatalf("%+v", cov)
	}
	r := f.reader(readerNow)
	r.ImagesOf = func(context.Context, string) ([]ImageRef, error) {
		return []ImageRef{{Repository: imgRepo, Digest: imgDigest}, {Repository: imgRepo, Digest: "sha256:other"}}, nil
	}
	if e, cov := r.Indexed(t.Context(), "b"); len(e.Images) != 2 || !cov.Complete {
		t.Fatalf("%+v %+v", e, cov)
	}
}

// TestReaderKeepsVerdict: an unsigned scan keeps its verdict on both reads,
// so it can neither clear nor mark the revision.
func TestReaderKeepsVerdict(t *testing.T) {
	f := newEvidenceRegistry()
	f.verdicts["sha256:scan"] = "unsigned"
	r := f.reader(readerNow)
	ix, _ := r.Indexed(t.Context(), "b")
	for _, e := range []Evidence{r.Revision(t.Context(), "b"), ix} {
		if got := e.Images[0].Reports[0].Verdict; got != "unsigned" {
			t.Fatalf("verdict %q", got)
		}
		if v := Evaluate(e, cveQuery(t), Options{Now: readerNow}, nil); v.Status != StatusUnknown || v.Reason != ReasonEvidenceUnsigned {
			t.Fatalf("%+v", v)
		}
	}
}

// TestReaderBounds: past MaxImages images or MaxDocuments documents on one
// image the revision is unknown; an SBOM over its size bound is
// sbomTooLarge; an unreadable document is kept with its error.
func TestReaderBounds(t *testing.T) {
	f := newEvidenceRegistry()
	r := f.reader(readerNow)
	r.ImagesOf = func(context.Context, string) ([]ImageRef, error) { return make([]ImageRef, MaxImages+1), nil }
	if e := r.Revision(t.Context(), "b"); !strings.Contains(e.Err, "more than 8") {
		t.Fatalf("%+v", e)
	}
	for i := range MaxDocuments {
		f.attach("application/vnd.openvex+json", fmt.Sprintf("sha256:v%d", i), "{}", "")
	}
	r = f.reader(readerNow)
	if e := r.Revision(t.Context(), "b"); !strings.Contains(e.Err, "more than 16") {
		t.Fatalf("%+v", e)
	}
	if e, _ := r.Indexed(t.Context(), "b"); !strings.Contains(e.Err, "more than 16") {
		t.Fatalf("%+v", e)
	}
	f = newEvidenceRegistry()
	f.fetchErr = fmt.Errorf("layer: %w", ociindex.ErrTooLarge)
	e := f.reader(readerNow).Revision(t.Context(), "b")
	if v := Evaluate(e, pkgQuery(t), Options{Now: readerNow}, nil); v.Reason != ReasonSbomTooLarge {
		t.Fatalf("%+v %+v", v, e)
	}
	f.fetchErr = errors.New("gone")
	e = f.reader(readerNow).Revision(t.Context(), "b")
	if img := e.Images[0]; img.Inventories[0].Err != "gone" || img.Reports[0].Err != "gone" || img.VEX[0].Err != "gone" {
		t.Fatalf("%+v", img)
	}
	f.fetchErr, f.bodies["sha256:scan"] = nil, []byte(`{"neither":"format"}`)
	if img := f.reader(readerNow).Revision(t.Context(), "b").Images[0]; img.Reports[0].Err == "" {
		t.Fatalf("%+v", img)
	}
}

// TestReaderUnreadRevisions: images that cannot be named, a revision that
// deploys none and a referrers listing that fails each read as such.
func TestReaderUnreadRevisions(t *testing.T) {
	f := newEvidenceRegistry()
	r := f.reader(readerNow)
	r.ImagesOf = func(context.Context, string) ([]ImageRef, error) { return nil, errors.New("no record") }
	if e := r.Revision(t.Context(), "b"); !strings.Contains(e.Err, "no record") {
		t.Fatalf("%+v", e)
	}
	r.ImagesOf = func(context.Context, string) ([]ImageRef, error) { return nil, nil }
	if e, cov := r.Indexed(t.Context(), "b"); !e.NoImage || !cov.Complete {
		t.Fatalf("%+v", e)
	}
	f.listErr = errors.New("down")
	if e := f.reader(readerNow).Revision(t.Context(), "b"); !strings.Contains(e.Err, "down") {
		t.Fatalf("%+v", e)
	}
}

// TestReaderIndexIncompleteIsUnknown: an image repository the index could
// not read leaves the revision unknown (indexIncomplete), never clean.
func TestReaderIndexIncompleteIsUnknown(t *testing.T) {
	f := newEvidenceRegistry()
	f.listErr = errors.New("down")
	e, cov := f.reader(readerNow).Indexed(t.Context(), "b")
	if cov.Complete || len(cov.Unknown) == 0 || !e.Incomplete {
		t.Fatalf("%+v %+v", e, cov)
	}
	if v := Evaluate(e, pkgQuery(t), Options{Now: readerNow}, nil); v.Status != StatusUnknown || v.Reason != ReasonIndexIncomplete {
		t.Fatalf("%+v", v)
	}
	if s := Summarize(e, Options{Now: readerNow}, nil); s.Reason != ReasonIndexIncomplete {
		t.Fatalf("%+v", s)
	}
	if d := Decide(e, SeverityHigh, Options{Now: readerNow}, nil); d.Code != CodeVulnerabilityUnknown || d.Reason != ReasonIndexIncomplete {
		t.Fatalf("%+v", d)
	}
}

// TestHistoryForFoldedSBOM: evidence older than the index window is read
// back with History, so an old SBOM never reads noSbom.
func TestHistoryForFoldedSBOM(t *testing.T) {
	f := newEvidenceRegistry()
	later := readerNow.Add(200 * 24 * time.Hour) // every document is past the 90-day window
	e, _ := f.reader(later).Indexed(t.Context(), "b")
	checkPayments(t, e)
	synced := f.reader(later)
	synced.Indexed(t.Context(), "b")
	f.listErr = errors.New("down") // the history read back fails
	if _, err := synced.indexed(t.Context(), ImageRef{Repository: imgRepo, Digest: imgDigest}, "ghcr.io", "acme/payments", nil); err == nil {
		t.Fatal("a failed history read")
	}
	f.listErr = nil
	r := f.reader(later)
	if docs, err := r.indexed(t.Context(), ImageRef{Repository: imgRepo, Digest: "sha256:other"}, "ghcr.io", "acme/payments", nil); err != nil || docs != nil {
		t.Fatalf("%v %v", docs, err)
	}
}

// TestSummaryCountsSharedPackagesOnce: two images that read the bundle's
// one SBOM count its packages once.
func TestSummaryCountsSharedPackagesOnce(t *testing.T) {
	inv := Item[Inventory]{Verdict: Verified, Value: Inventory{Packages: []Package{{Name: "openssl", Version: "3.0.7", PURL: "pkg:deb/debian/openssl@3.0.7"}, {Name: "zlib", Version: "1.3"}}}}
	e := Evidence{Images: []Image{{Digest: "sha256:a"}, {Digest: "sha256:b"}}, Bundle: []Item[Inventory]{inv}}
	if s := Summarize(e, Options{Now: readerNow}, nil); s.Packages != 2 {
		t.Fatalf("%+v", s)
	}
}

func TestIsEvidence(t *testing.T) {
	if !IsEvidence("application/vnd.pacto.scan.v1+json") || IsEvidence("application/vnd.pacto.images.v1+json") {
		t.Fatal("IsEvidence")
	}
}

// TestReaderIndexedJudgesForTheRevision: an index that judges nothing
// (it does not know whose revision an image serves) leaves every verdict to
// Reader.Verdict, which does; with no Verdict the index's own stands.
func TestReaderIndexedJudgesForTheRevision(t *testing.T) {
	f := newEvidenceRegistry()
	r := f.reader(readerNow)
	r.Index = ociindex.New(f, ociindex.Options{Now: func() time.Time { return readerNow }})
	f.verdicts["sha256:scan"] = "unsigned"
	if e, _ := r.Indexed(t.Context(), "b"); e.Images[0].Reports[0].Verdict != "unsigned" || e.Images[0].Inventories[0].Verdict != Verified {
		t.Fatalf("%+v", e.Images[0])
	}
	r.Verdict = nil
	if e, _ := r.Indexed(t.Context(), "b"); e.Images[0].Reports[0].Verdict != "" {
		t.Fatalf("%+v", e.Images[0])
	}
}
