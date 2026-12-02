package app

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/types"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/ociindex"
	ociregistry "github.com/trianalab/pacto/v4/pkg/ociindex/registry"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/vuln"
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
	e.c = &contract.Contract{Service: contract.Service{Name: "reports", Version: "1.6.0", Owner: contract.Owner{Team: "reporting", DRI: "ana@acme.com"}}}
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
		Vulnerability: &delivery.AcceptedVulnerability{ID: "CVE-2026-0001", Until: "2026-12-31", Reason: "r"}}, token: personTok("ana@acme.com")})
	q, _ := vuln.ParseQuery("CVE-2026-0001")
	fleetEv, fleetEx := e.pc.Evidence(t.Context(), "oci", e.bundle, e.c)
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
	if ev, _ := e.pc.Evidence(t.Context(), "oci", contract.OCIScheme+other, e.c); !strings.Contains(ev.Err, "no images record signed") {
		t.Fatalf("%+v", ev)
	}
	if ev, ex := e.pc.RevisionEvidence(t.Context(), delivery.Revision{Err: "gone"}); !strings.Contains(ev.Err, "gone") || ex != nil {
		t.Fatalf("%+v %+v", ev, ex)
	}
	if ex := e.pc.exceptions(t.Context(), e.bundle, nil); ex != nil {
		t.Fatalf("%+v", ex)
	}
	if ex := e.pc.exceptions(t.Context(), e.bundle, e.c); ex != nil {
		t.Fatalf("a ranges record is no exception: %+v", ex)
	}
	if ex := e.pc.exceptions(t.Context(), "oci://127.0.0.1:1/acme/reports@sha256:"+strings.Repeat("0", 64), e.c); ex != nil {
		t.Fatalf("%+v", ex)
	}
	e.failWhen(func(r *http.Request) bool { return strings.Contains(r.URL.Path, "/referrers/") })
	if _, err := e.pc.imagesOf(t.Context(), e.bundle); err == nil {
		t.Fatal("a failed listing read images")
	}
}

// TestCheckerReaderDefaults: a checker with no evidence registry reads over
// the CLI's credentials, building its reader once.
func TestCheckerReaderDefaults(t *testing.T) {
	pc := newProvenanceChecker(nil)
	if r := pc.reader(); r.Index == nil || r.Direct == nil || r.Index != pc.reader().Index {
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
	d.checkOfferings(newProvenanceChecker(nil))
	if ev, _ := (planSources{d: d}).Vulnerabilities(t.Context(), delivery.StageObject{}, delivery.Revision{Err: "gone"}); !strings.Contains(ev.Err, "gone") {
		t.Fatalf("%+v", ev)
	}
}

// TestEvidenceVerdictOnlyForEvidence: the index's walk judges evidence
// documents only; an image or a signature costs no signature check.
func TestEvidenceVerdictOnlyForEvidence(t *testing.T) {
	pc := newProvenanceChecker(nil)
	for _, at := range []string{"application/vnd.oci.image.manifest.v1+json", "application/vnd.dev.sigstore.bundle.v0.3+json", publish.ImagesType} {
		if v := pc.evidenceVerdict(t.Context(), "r.example/acme/x", ociindex.Descriptor{ArtifactType: at}); v != "" {
			t.Errorf("%s: %q", at, v)
		}
	}
}
