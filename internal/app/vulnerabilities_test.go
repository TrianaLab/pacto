package app

import (
	"context"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/types"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	ociregistry "github.com/trianalab/pacto/v5/pkg/ociindex/registry"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// evidenceEnv is the accept fixture's reports 1.6.0 bundle, an image it
// deploys named by an images record acme's CI signed, and a checker that
// trusts acme's CI and lets people of personIssuer sign exceptions.
type evidenceEnv struct {
	*acceptEnv
	pc     *ProvenanceChecker
	image  string // repo@digest
	bundle string // oci://repo@digest
	c      *contract.Contract
}

// b is e's bundle: its contract, and fsys when it holds files.
func (e *evidenceEnv) b(fsys fs.FS) *contract.Bundle {
	return &contract.Bundle{Contract: e.c, FS: fsys}
}

func newEvidenceEnv(t *testing.T) *evidenceEnv {
	t.Helper()
	e := &evidenceEnv{acceptEnv: newAcceptEnv(t, true)}
	e.bundle = contract.OCIScheme + e.subject
	e.image = pushImage(t, e.reg, e.host+"/acme/reports-image")
	repo, digest, _ := strings.Cut(e.image, "@")
	e.attachSigned(t, e.subject, publish.ImagesType, `{"images":[{"name":"reports","repository":"`+repo+`","digest":"`+digest+`","source":"built"}]}`)
	e.pc = newProvenanceChecker(e.prov.client)
	e.pc.TrustedRoot, e.pc.sys = e.root, e.svc.sys
	e.pc.evidence.reg = ociregistry.New(ocireferrer.Options{Keychain: anonymous})
	in := Installation{Config: delivery.PublisherConfig{Registry: "ghcr.io/acme"}, Signers: []delivery.PersonSigner{{Issuer: personIssuer, Subjects: ".*", TrustedRoot: string(e.ss.RootJSON)}}}
	e.pc.Trust = func(context.Context) (Installation, error) { return in, nil }
	e.c = &contract.Contract{Service: contract.Service{Name: "reports", Version: "1.6.0", Owner: contract.Owner{Team: "reporting", DRI: "ana@acme.com"}},
		Publish: &contract.Publish{Artifacts: []contract.PublishArtifact{{Name: "reports", Type: contract.ArtifactImage}}}}
	return e
}

// attachSigned attaches body to subject (repo@digest) as artifactType and
// signs the referrer as acme's CI. The artifact type is the config media
// type too, which is what the test registry lists.
func (e *evidenceEnv) attachSigned(t *testing.T, subject, artifactType, body string) {
	t.Helper()
	repo, digest, _ := strings.Cut(subject, "@")
	head, err := e.reg.Head(t.Context(), subject)
	if err != nil {
		t.Fatal(err)
	}
	h, _ := v1.NewHash(digest)
	img, _ := mutate.Append(mutate.ConfigMediaType(mutate.MediaType(empty.Image, types.OCIManifestSchema1), types.MediaType(artifactType)),
		mutate.Addendum{Layer: static.NewLayer([]byte(body), "application/json")})
	img = mutate.Annotations(img, map[string]string{"org.opencontainers.image.created": "2026-11-20T10:00:00Z"}).(v1.Image)
	img = mutate.Subject(img, v1.Descriptor{MediaType: types.MediaType(head.MediaType), Size: head.Size, Digest: h}).(v1.Image)
	d, err := e.reg.Write(t.Context(), repo, img)
	if err != nil {
		t.Fatal(err)
	}
	if err := publish.SignDigest(t.Context(), e.reg, e.signer(t, acmeCIToken()), repo, d); err != nil {
		t.Fatal(err)
	}
}

// TestProvenanceEvidence: the fleet's read (through the index) and the
// gate's (straight from the registry) both find the image the signed images
// record names and its signed Trivy scan, and the exception the service's
// owner signed on the bundle.
func TestProvenanceEvidence(t *testing.T) {
	e := newEvidenceEnv(t)
	trivy, err := os.ReadFile("../../pkg/vuln/testdata/trivy/report.json")
	if err != nil {
		t.Fatal(err)
	}
	e.attachSigned(t, e.image, publish.ScanType, string(trivy))
	e.attach(t, attachment{record: delivery.AcceptanceRecord{Service: e.key("reports"), Version: "1.6.0", Kind: delivery.AcceptKindVulnerability,
		Vulnerability: &delivery.AcceptedVulnerability{ID: "CVE-2026-0001", Until: exceptionUntil(), Reason: "r"}}, token: personTok("ana@acme.com")})
	q, _ := vuln.ParseQuery("CVE-2026-0001")
	fleetEv, fleetEx := e.pc.evidenceOf(nil)(t.Context(), "oci", e.bundle, e.b(nil))
	gateEv, gateEx := e.pc.RevisionEvidence(t.Context(), delivery.Revision{ContractRef: e.bundle, Bundle: &contract.Bundle{Contract: e.c}})
	for _, got := range []struct {
		ev vuln.Evidence
		ex []vuln.Exception
	}{{*fleetEv, fleetEx}, {gateEv, gateEx}} {
		if len(got.ev.Images) != 1 || len(got.ev.Images[0].Reports) != 1 || got.ev.Images[0].Reports[0].Verdict != vuln.Verified {
			t.Fatalf("%+v", got.ev)
		}
		if len(got.ex) != 1 || got.ex[0].ID != "CVE-2026-0001" || got.ex[0].Signer != "ana@acme.com" {
			t.Fatalf("%+v", got.ex)
		}
		if v := vuln.Evaluate(got.ev, q, vuln.Options{Now: acceptNow}, got.ex); v.Status != vuln.StatusAffected || v.CoveredBy != vuln.CoveredByException {
			t.Fatalf("%+v", v)
		}
	}
}

// TestProvenanceEvidenceUnknown: an images record nobody trusted signed, a
// revision whose contract was not read and a bundle no exceptions can be
// read for all read unknown or cover nothing, never clean.
func TestProvenanceEvidenceUnknown(t *testing.T) {
	e := newEvidenceEnv(t)
	other := pushImage(t, e.reg, e.host+"/acme/other")
	e.attach(t, attachment{record: delivery.AcceptanceRecord{Service: e.key("reports"), Version: "1.6.0", Kind: delivery.AcceptKindRanges}, token: personTok("ana@acme.com")})
	if ev, _ := e.pc.evidenceOf(nil)(t.Context(), "oci", contract.OCIScheme+other, e.b(nil)); !strings.Contains(ev.Err, "no images record signed") {
		t.Fatalf("%+v", ev)
	}
	if ev, ex := e.pc.RevisionEvidence(t.Context(), delivery.Revision{Err: "gone"}); !strings.Contains(ev.Err, "gone") || ex != nil {
		t.Fatalf("%+v %+v", ev, ex)
	}
	if ex := e.pc.exceptions(t.Context(), e.bundle, nil, nil); ex != nil {
		t.Fatalf("%+v", ex)
	}
	if ex := e.pc.exceptions(t.Context(), e.bundle, e.b(nil), nil); ex != nil {
		t.Fatalf("a ranges record is no exception: %+v", ex)
	}
	if ex := e.pc.exceptions(t.Context(), "oci://127.0.0.1:1/acme/reports@sha256:"+strings.Repeat("0", 64), e.b(nil), nil); ex != nil {
		t.Fatalf("%+v", ex)
	}
	e.failWhen(func(r *http.Request) bool { return strings.Contains(r.URL.Path, "/referrers/") })
	if _, err := e.pc.imagesOf(t.Context(), e.bundle, e.c, delivery.ServiceRef{}); err == nil {
		t.Fatal("a failed listing read images")
	}
}

// TestCheckerReaderDefaults: a checker with no evidence registry reads over
// the CLI's credentials, building its reader once.
func TestCheckerReaderDefaults(t *testing.T) {
	pc := newProvenanceChecker(nil)
	if r := pc.reader("", nil); r.Index == nil || r.Direct == nil || r.Index != pc.reader("", nil).Index {
		t.Fatalf("%+v", r)
	}
}

// TestDeliveryVulnerabilities: a client plan reads evidence only once
// CheckOfferings set a reader; without one it is unread, never clean.
func TestDeliveryVulnerabilities(t *testing.T) {
	d := &Delivery{}
	if ev, _ := (planSources{d: d}).Vulnerabilities(t.Context(), delivery.StageObject{}, delivery.Revision{}); ev.Err != noEvidenceReader {
		t.Fatalf("%+v", ev)
	}
	d.checkOfferings(newProvenanceChecker(nil), nil)
	if ev, _ := (planSources{d: d}).Vulnerabilities(t.Context(), delivery.StageObject{}, delivery.Revision{Err: "gone"}); !strings.Contains(ev.Err, "gone") {
		t.Fatalf("%+v", ev)
	}
}

// TestEvidenceVerdictOnlyForEvidence: the index's walk judges evidence
// documents only; an image or a signature costs no signature check.
func TestEvidenceVerdictOnlyForEvidence(t *testing.T) {
	pc := newProvenanceChecker(nil)
	for _, at := range []string{"application/vnd.oci.image.manifest.v1+json", "application/vnd.dev.sigstore.bundle.v0.3+json", publish.ImagesType} {
		if v := pc.evidenceVerdict(t.Context(), "r.example/acme/x", ociindex.Descriptor{ArtifactType: at}, delivery.ServiceRef{}); v != "" {
			t.Errorf("%s: %q", at, v)
		}
	}
}

// TestEvidenceNoImageDeclared: a bundle whose contract declares no image
// artifact deploys none on both reads (noImage, never evidenceUnreadable);
// one that declares an image with no images record attached stays unknown.
func TestEvidenceNoImageDeclared(t *testing.T) {
	e := newEvidenceEnv(t)
	other := contract.OCIScheme + pushImage(t, e.reg, e.host+"/acme/other")
	e.c.Publish = nil
	fleetEv, _ := e.pc.evidenceOf(nil)(t.Context(), "oci", other, e.b(nil))
	gateEv, _ := e.pc.RevisionEvidence(t.Context(), delivery.Revision{ContractRef: other, Bundle: e.b(nil)})
	for _, ev := range []vuln.Evidence{*fleetEv, gateEv} {
		if !ev.NoImage || ev.Err != "" {
			t.Fatalf("%+v", ev)
		}
	}
	e.c.Publish = &contract.Publish{Artifacts: []contract.PublishArtifact{{Name: "reports", Type: contract.ArtifactImage}}}
	if ev, _ := e.pc.RevisionEvidence(t.Context(), delivery.Revision{ContractRef: other, Bundle: e.b(nil)}); ev.NoImage || ev.Err == "" {
		t.Fatalf("%+v", ev)
	}
}

// TestExceptionByAttestedOwner: a bundle that declares no owner and whose
// record attests team billing counts an exception a billing member signed
// only under an owner policy naming billing's members, as the fleet's
// acceptances do; an owner the record says was inferred never accepts.
func TestExceptionByAttestedOwner(t *testing.T) {
	e := newEvidenceEnv(t)
	e.c.Service.Owner = contract.Owner{}
	e.attach(t, attachment{record: delivery.AcceptanceRecord{Service: e.key("reports"), Version: "1.6.0", Kind: delivery.AcceptKindVulnerability,
		Vulnerability: &delivery.AcceptedVulnerability{ID: "CVE-2026-0001", Until: exceptionUntil(), Reason: "r"}}, token: personTok("ana@acme.com")})
	e.pc.remember(contract.OCIScheme+e.subject, attestedProvenance())
	rec := attestedRecord("billing")
	rec.Format, rec.Fields[0].Confidence = contract.InferredRecordFormat, "likely"
	fsys := fstest.MapFS{contract.InferredRecordFile: {Data: rec.Marshal()}}
	path := filepath.Join(t.TempDir(), "policy.json")
	body := `{"teams":{"billing":[{"name":"ana","issuer":"` + personIssuer + `","subject":"^ana@acme\\.com$"}]}}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	policy := func(context.Context, string) (*delivery.OwnerPolicy, string) { return delivery.ReadOwnerPolicy(path) }
	if ex := e.pc.exceptions(t.Context(), e.bundle, e.b(fsys), nil); ex != nil {
		t.Fatalf("no owner policy: %+v", ex)
	}
	if ex := e.pc.exceptions(t.Context(), e.bundle, e.b(fsys), policy); len(ex) != 1 || ex[0].Signer != "ana@acme.com" {
		t.Fatalf("a billing member under the policy: %+v", ex)
	}
	e.c.Service.Owner = contract.Owner{Team: "billing", DRI: "ana@acme.com"}
	inferred := fstest.MapFS{contract.InferredRecordFile: {Data: (&contract.InferredRecord{Format: contract.InferredRecordFormat,
		Fields: []contract.Inferred{{Field: "service.owner.team", Value: "billing", Source: "repository:CODEOWNERS:7", Confidence: "likely"}}}).Marshal()}}
	if r, err := contract.ReadInferredRecord(inferred); r == nil || err != nil {
		t.Fatalf("the inferred record does not read: %v", err)
	}
	if ex := e.pc.exceptions(t.Context(), e.bundle, e.b(inferred), nil); ex != nil {
		t.Fatalf("an inferred owner accepted: %+v", ex)
	}
}

// TestEvidenceVerifiedByServicePin: with no publisher rule, a scan acme's CI
// signed verifies only through the pin a person wrote for the service whose
// revision deploys the image, named in the bundle's domain; the pin is
// asked for that service, on both reads.
func TestEvidenceVerifiedByServicePin(t *testing.T) {
	e := newEvidenceEnv(t)
	trivy, err := os.ReadFile("../../pkg/vuln/testdata/trivy/report.json")
	if err != nil {
		t.Fatal(err)
	}
	e.attachSigned(t, e.image, publish.ScanType, string(trivy))
	want := delivery.ServiceRef{Name: "reports", Domain: contract.OCIDomain(e.host + "/acme/reports")}
	pins := func(_ context.Context, svc delivery.ServiceRef) ([]delivery.IdentityPin, string, string, error) {
		if svc != want {
			return nil, "", "", nil
		}
		return []delivery.IdentityPin{{Service: svc, Namespace: "prod", Issuer: "https://token.actions.githubusercontent.com",
			Subject: "https://github.com/acme/invoices/.github/workflows/release.yml@refs/heads/main", Repository: "https://github.com/acme/invoices",
			Approver: "alice", At: "2026-11-17T00:00:00Z"}}, "", "", nil
	}
	in := Installation{Pins: pins}
	e.pc.Trust = func(context.Context) (Installation, error) { return in, nil }
	fleetEv, _ := e.pc.evidenceOf(nil)(t.Context(), "oci", e.bundle, e.b(nil))
	gateEv, _ := e.pc.RevisionEvidence(t.Context(), delivery.Revision{ContractRef: e.bundle, Bundle: e.b(nil)})
	for _, ev := range []vuln.Evidence{*fleetEv, gateEv} {
		if len(ev.Images) != 1 || len(ev.Images[0].Reports) != 1 || ev.Images[0].Reports[0].Verdict != vuln.Verified {
			t.Fatalf("%+v", ev)
		}
	}
	other := newEvidenceEnv(t)
	other.attachSigned(t, other.image, publish.ScanType, string(trivy))
	other.pc.Trust = e.pc.Trust
	other.c.Service.Name = "ledger"
	if ev := other.pc.reader(other.bundle, other.c).Revision(t.Context(), other.bundle); ev.Err == "" {
		t.Fatalf("another service's pin read its images record: %+v", ev)
	}
}

// TestExceptionsNeedInstallationSigners: with no person signers of the
// installation read, no exception counts, as the promoter counts none; a
// repository that cannot be opened covers nothing.
func TestExceptionsNeedInstallationSigners(t *testing.T) {
	e := newEvidenceEnv(t)
	e.attach(t, attachment{record: delivery.AcceptanceRecord{Service: e.key("reports"), Version: "1.6.0", Kind: delivery.AcceptKindVulnerability,
		Vulnerability: &delivery.AcceptedVulnerability{ID: "CVE-2026-0001", Until: exceptionUntil(), Reason: "r"}}, token: personTok("ana@acme.com")})
	if ex := e.pc.exceptions(t.Context(), "oci://bad repo@sha256:"+strings.Repeat("0", 64), e.b(nil), nil); ex != nil {
		t.Fatalf("an unopenable repository: %+v", ex)
	}
	e.pc.Trust = nil
	if ex := e.pc.exceptions(t.Context(), e.bundle, e.b(nil), nil); ex != nil {
		t.Fatalf("%+v", ex)
	}
}

// exceptionUntil is an exception's until date two weeks after today: these
// records are signed and read on the real clock, and an exception counts only
// while it is at most 30 days after the day it was signed.
func exceptionUntil() string { return time.Now().UTC().AddDate(0, 0, 14).Format(time.DateOnly) }
