/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	ggcrempty "github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/sigstore/sigstore-go/pkg/root"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/signing"
	sigtest "github.com/trianalab/pacto/v4/pkg/signing/testutil"
	"github.com/trianalab/pacto/v4/pkg/vuln"
)

// attachSigned attaches body to repo@subject as artifactType, signed by s.
// The artifact type is the config media type too, which is what the test
// registry lists.
func (w *watchWorld) attachSigned(repo, subject, artifactType, body string, s signing.Signer) {
	w.t.Helper()
	head, err := w.reg.Head(w.t.Context(), repo+"@"+subject)
	must(w.t, err)
	h, _ := v1.NewHash(subject)
	img, _ := mutate.Append(mutate.ConfigMediaType(mutate.MediaType(ggcrempty.Image, types.OCIManifestSchema1), types.MediaType(artifactType)),
		mutate.Addendum{Layer: static.NewLayer([]byte(body), "application/json")})
	img = mutate.Annotations(img, map[string]string{"org.opencontainers.image.created": "2026-11-20T10:00:00Z"}).(v1.Image)
	img = mutate.Subject(img, v1.Descriptor{MediaType: types.MediaType(head.MediaType), Size: head.Size, Digest: h}).(v1.Image)
	d, err := w.reg.Write(w.t.Context(), repo, img)
	must(w.t, err)
	must(w.t, publish.SignDigest(w.t.Context(), w.reg, s, repo, d))
}

// TestPublishersVulnerabilities: the promoter reads the scan acme's CI
// attached to the image the bundle's signed images record names, judged by
// the installation's rule; a revision whose contract was not read, and a
// root it cannot fetch, read unknown.
func TestPublishersVulnerabilities(t *testing.T) {
	w := newWatch(t, registryAt("-"))
	// A registry that serves the Referrers API, as evidence needs.
	srv := httptest.NewServer(registry.New(registry.WithReferrersSupport(true), registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	w.host = strings.TrimPrefix(srv.URL, "http://")
	w.reg.Registry = publish.NewClient(authn.DefaultKeychain, w.host)
	ci := w.ci(acmeSubject, acmeRepo)
	repo := w.host + "/payments"
	bundle, image := w.push("1.0.0", ""), w.push("image", "")
	w.attachSigned(repo, bundle, publish.ImagesType, `{"images":[{"name":"payments","repository":"`+repo+`","digest":"`+image+`","source":"built"}]}`, ci)
	w.attachSigned(repo, image, publish.ScanType, `{"SchemaVersion":2,"CreatedAt":"2026-11-20T10:00:00Z","Results":[]}`, ci)
	read := w.p.Vulnerabilities(ocireferrer.Options{}, nil)
	ev, ex := read(t.Context(), delivery.StageObject{}, delivery.Revision{ContractRef: "oci://" + repo + "@" + bundle})
	if ev.Err != "" || len(ev.Images) != 1 || len(ev.Images[0].Reports) != 1 || ev.Images[0].Reports[0].Verdict != vuln.Verified || ex != nil {
		t.Fatalf("%+v %+v", ev, ex)
	}
	if ev, _ := read(t.Context(), delivery.StageObject{}, delivery.Revision{Err: "gone"}); !strings.Contains(ev.Err, "gone") {
		t.Fatalf("%+v", ev)
	}
	noRoot := &Publishers{Reg: w.p.Reg, Rule: w.p.Rule, HasRule: true, Now: w.p.Now, Root: func() (root.TrustedMaterial, error) { return nil, errors.New("no root") }}
	if ev, _ := noRoot.Vulnerabilities(ocireferrer.Options{}, nil)(t.Context(), delivery.StageObject{}, delivery.Revision{ContractRef: "oci://" + repo + "@" + bundle}); !strings.Contains(ev.Err, "no images record") {
		t.Fatalf("%+v", ev)
	}
}

// evidenceWorld is a watch over a registry serving the Referrers API, a
// payments bundle and the image its images record, signed by signer, names
// with a scan signer attached.
func evidenceWorld(t *testing.T, signer func(w *watchWorld) signing.Signer) (w *watchWorld, repo, bundle string) {
	t.Helper()
	w = newWatch(t, registryAt("-"))
	srv := httptest.NewServer(registry.New(registry.WithReferrersSupport(true), registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	w.host = strings.TrimPrefix(srv.URL, "http://")
	w.reg.Registry = publish.NewClient(authn.DefaultKeychain, w.host)
	s := signer(w)
	repo = w.host + "/payments"
	bundle, image := w.push("1.0.0", ""), w.push("image", "")
	w.attachSigned(repo, bundle, publish.ImagesType, `{"images":[{"name":"payments","repository":"`+repo+`","digest":"`+image+`","source":"built"}]}`, s)
	w.attachSigned(repo, image, publish.ScanType, `{"SchemaVersion":2,"CreatedAt":"2026-11-20T10:00:00Z","Results":[]}`, s)
	return w, repo, bundle
}

// TestPublishersVulnerabilitiesByServicePin: evidence a signer no rule
// covers verifies through the pin of the Stage's own service, never
// another's; a bundle whose contract declares no image deploys none.
func TestPublishersVulnerabilitiesByServicePin(t *testing.T) {
	w, repo, bundle := evidenceWorld(t, func(w *watchWorld) signing.Signer { return w.ci(otherSub, otherRepo) })
	w.pinned(pinFor(otherID, "sha256:pin", "2026-11-17T00:00:00Z"))
	read := w.p.Vulnerabilities(ocireferrer.Options{}, nil)
	to := delivery.Revision{ContractRef: "oci://" + repo + "@" + bundle}
	stage := func(name string) delivery.StageObject {
		var s delivery.StageObject
		s.Metadata.Namespace, s.Spec.Service = "prod", delivery.ServiceRef{Name: name}
		return s
	}
	if ev, _ := read(t.Context(), stage("payments"), to); ev.Err != "" || len(ev.Images) != 1 || ev.Images[0].Reports[0].Verdict != vuln.Verified {
		t.Fatalf("the service's pin: %+v", ev)
	}
	if ev, _ := read(t.Context(), stage("ledger"), to); !strings.Contains(ev.Err, "no images record") {
		t.Fatalf("another service's pin: %+v", ev)
	}
	to.Bundle = &contract.Bundle{Contract: &contract.Contract{Service: contract.Service{Name: "payments"}}}
	if ev, _ := read(t.Context(), stage("payments"), to); !ev.NoImage || ev.Err != "" {
		t.Fatalf("no image declared: %+v", ev)
	}
}

// TestPublishersExceptions: the promoter counts the exception the service's
// DRI signed on the bundle, as a client plan does (publish.ReadExceptions);
// with no person signers, another person's or an inferred owner's it counts
// none.
func TestPublishersExceptions(t *testing.T) {
	w, repo, bundle := evidenceWorld(t, func(w *watchWorld) signing.Signer { return w.ci(acmeSubject, acmeRepo) })
	sign := func(email string) { signException(t, w, repo, bundle, email) }
	sign("ana@acme.com")
	sign("bob@acme.com")
	c := &contract.Contract{Service: contract.Service{Name: "payments", Version: "1.0.0", Owner: contract.Owner{Team: "payments", DRI: "ana@acme.com"}},
		Publish: &contract.Publish{Artifacts: []contract.PublishArtifact{{Name: "payments", Type: contract.ArtifactImage}}}}
	to := delivery.Revision{ContractRef: "oci://" + repo + "@" + bundle, Bundle: &contract.Bundle{Contract: c}}
	signers := []delivery.PersonSigner{{Issuer: personIssuer, TrustedRoot: string(w.ss.RootJSON)}}
	if _, ex := w.p.Vulnerabilities(ocireferrer.Options{}, signers)(t.Context(), delivery.StageObject{}, to); len(ex) != 1 || ex[0].Signer != "ana@acme.com" {
		t.Fatalf("%+v", ex)
	}
	if _, ex := w.p.Vulnerabilities(ocireferrer.Options{}, nil)(t.Context(), delivery.StageObject{}, to); ex != nil {
		t.Fatalf("no person signers: %+v", ex)
	}
	to.Bundle.FS = fstest.MapFS{contract.InferredRecordFile: {Data: (&contract.InferredRecord{Format: contract.InferredRecordFormat,
		Fields: []contract.Inferred{{Field: "service.owner.team", Value: "payments", Source: "repository:CODEOWNERS:7", Confidence: "likely"}}}).Marshal()}}
	if _, ex := w.p.Vulnerabilities(ocireferrer.Options{}, signers)(t.Context(), delivery.StageObject{}, to); ex != nil {
		t.Fatalf("an inferred owner: %+v", ex)
	}
	to.ContractRef = "oci://bad repo@" + bundle
	if _, ex := w.p.Vulnerabilities(ocireferrer.Options{}, signers)(t.Context(), delivery.StageObject{}, to); ex != nil {
		t.Fatalf("an unopenable repository: %+v", ex)
	}
}

// signException attaches to repo@bundle the vulnerability exception for
// payments 1.0.0 that email signed.
func signException(t *testing.T, w *watchWorld, repo, bundle, email string) {
	t.Helper()
	h, _ := v1.NewHash(bundle)
	st := delivery.AcceptanceStatement{Type: delivery.StatementType, PredicateType: delivery.PredicateAcceptance,
		Subject: []delivery.Subject{{Name: repo, Digest: map[string]string{"sha256": h.Hex}}},
		Predicate: delivery.AcceptanceRecord{Service: string(fleet.NewServiceKeyDomain(contract.OCIDomain(repo), "payments")), Version: "1.0.0",
			Kind: delivery.AcceptKindVulnerability, Vulnerability: &delivery.AcceptedVulnerability{ID: "CVE-2026-0001", Until: time.Now().UTC().AddDate(0, 0, 7).Format(time.DateOnly), Reason: "r"}}}
	payload, _ := json.Marshal(st)
	b, err := w.signer(sigtest.Token(email, personIssuer)).Sign(t.Context(), delivery.PayloadType, payload)
	must(t, err)
	r, err := ocireferrer.Open(repo, ocireferrer.Options{})
	must(t, err)
	subject, err := r.Resolve(t.Context(), bundle)
	must(t, err)
	must(t, ocireferrer.Push(t.Context(), r, ocireferrer.Build(delivery.AcceptanceArtifactType, delivery.AcceptanceArtifactType, b, &subject, nil)))
}

// TestPublishersExceptionsUnderOwnerPolicy: under the mounted owner policy
// the promoter counts the exceptions a client counts
// (internal/app TestExceptionByAttestedOwner): a member of the declared
// team, and when the contract declares no owner, a member of the team its
// record attests from the very commit acme's CI signed the bundle at.
// Without the policy, or with a root it cannot read, neither counts.
func TestPublishersExceptionsUnderOwnerPolicy(t *testing.T) {
	const commit = "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678"
	w, repo, bundle := evidenceWorld(t, func(w *watchWorld) signing.Signer { return w.ci(acmeSubject, acmeRepo) })
	must(t, publish.SignDigest(t.Context(), w.reg, w.signer(sigtest.CITokenAt(acmeSubject, ghIssuer, acmeRepo, "refs/heads/main", commit)), repo, bundle))
	signException(t, w, repo, bundle, "bob@acme.com")
	path := filepath.Join(t.TempDir(), "owner-policy.json")
	must(t, os.WriteFile(path, []byte(`{"teams":{"payments":[{"name":"bob","issuer":"`+personIssuer+`","subject":"^bob@acme\\.com$"}]}}`), 0o600))
	policy, why := delivery.ReadOwnerPolicy(path)
	if policy == nil {
		t.Fatal(why)
	}
	c := &contract.Contract{Service: contract.Service{Name: "payments", Version: "1.0.0", Owner: contract.Owner{Team: "payments", DRI: "ana@acme.com"}}}
	to := delivery.Revision{ContractRef: "oci://" + repo + "@" + bundle, Bundle: &contract.Bundle{Contract: c}}
	signers := []delivery.PersonSigner{{Issuer: personIssuer, TrustedRoot: string(w.ss.RootJSON)}}
	read := func() []vuln.Exception {
		_, ex := w.p.Vulnerabilities(ocireferrer.Options{}, signers)(t.Context(), delivery.StageObject{}, to)
		return ex
	}
	if ex := read(); ex != nil {
		t.Fatalf("no owner policy: only the DRI accepts: %+v", ex)
	}
	w.p.OwnerPolicy = policy
	if ex := read(); len(ex) != 1 || ex[0].Signer != "bob@acme.com" {
		t.Fatalf("a payments member under the policy: %+v", ex)
	}
	c.Service.Owner = contract.Owner{}
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat, Inputs: contract.InferredInputs{Commit: commit},
		Fields: []contract.Inferred{{Field: "service.owner", Source: "repository:CODEOWNERS:7", Class: contract.InferredClassOwnerFile, Confidence: "likely",
			Declare: "service:\n  owner:\n    team: payments\n"}}}
	to.Bundle.FS = fstest.MapFS{contract.InferredRecordFile: {Data: rec.Marshal()}}
	if ex := read(); len(ex) != 1 || ex[0].Signer != "bob@acme.com" {
		t.Fatalf("a member of the attested owner under the policy: %+v", ex)
	}
	w.p.OwnerPolicy = nil
	if ex := read(); ex != nil {
		t.Fatalf("an attested owner with no policy: %+v", ex)
	}
	noRoot := &Publishers{Reg: w.p.Reg, Rule: w.p.Rule, HasRule: true, Now: w.p.Now, OwnerPolicy: policy, Root: func() (root.TrustedMaterial, error) { return nil, errors.New("no root") }}
	if _, ex := noRoot.Vulnerabilities(ocireferrer.Options{}, signers)(t.Context(), delivery.StageObject{}, to); ex != nil {
		t.Fatalf("an unread root attests nobody: %+v", ex)
	}
}

// TestPlanSourcesVulnerabilities: the promoter reads evidence only through
// Cluster.Vulnerabilities; with none it is unread, never clean.
func TestPlanSourcesVulnerabilities(t *testing.T) {
	if ev, _ := (planSources{}).Vulnerabilities(context.Background(), delivery.StageObject{}, delivery.Revision{}); ev.Err != noEvidenceReader {
		t.Fatalf("%+v", ev)
	}
	c := Cluster{Vulnerabilities: func(context.Context, delivery.StageObject, delivery.Revision) (vuln.Evidence, []vuln.Exception) {
		return vuln.Evidence{NoImage: true}, nil
	}}
	if ev, _ := (planSources{c}).Vulnerabilities(context.Background(), delivery.StageObject{}, delivery.Revision{}); !ev.NoImage {
		t.Fatalf("%+v", ev)
	}
}

// TestPromoterPlansVulnerabilityGate: a promote into a Stage that opts into
// pacto.vulnerabilities, of a revision with no SBOM, is held for a person;
// the same promote into an ungated Stage never reads evidence.
func TestPromoterPlansVulnerabilityGate(t *testing.T) {
	e := baseEnv(t, nil)
	reads := 0
	e.op.Cluster.Vulnerabilities = func(context.Context, delivery.StageObject, delivery.Revision) (vuln.Evidence, []vuln.Exception) {
		reads++
		return vuln.Evidence{Images: []vuln.Image{{Digest: "sha256:img"}}}, nil
	}
	s := e.getStage()
	s.Spec.Gates.Vulnerabilities = &delivery.VulnerabilityGate{MinSeverity: "high"}
	must(t, e.c.Update(context.Background(), s))
	op := opObj("p1", delivery.TypePromote, dA, dB, bot)
	op.Spec.IntentDigest = delivery.IntentDigest(op.Spec, s.Spec)
	e.create(op)
	o := e.drive("p1")
	if reads == 0 || o.Status.Applied || o.Status.Phase != delivery.PhaseHeld {
		t.Fatalf("%d %s %v %q", reads, o.Status.Phase, o.Status.Applied, o.Status.Message)
	}
	u := baseEnv(t, opObj("p2", delivery.TypePromote, dA, dB, bot))
	reads = 0
	u.op.Cluster.Vulnerabilities = e.op.Cluster.Vulnerabilities
	u.drive("p2")
	if reads != 0 {
		t.Fatalf("an ungated Stage read evidence %d times", reads)
	}
}

// TestPromoterGateLimitsFromSettings: the promoter plans the installation's
// vulnerability settings from its policy: a Stage whose looser override
// (critical) would admit a high finding is refused at the installation's
// high, as TestGateLimitsParity's clients plan it.
func TestPromoterGateLimitsFromSettings(t *testing.T) {
	now := time.Now()
	ev := vuln.Evidence{Images: []vuln.Image{{Digest: "sha256:img",
		Inventories: []vuln.Item[vuln.Inventory]{{Time: now, Verdict: vuln.Verified, Value: vuln.Inventory{Packages: []vuln.Package{{Name: "openssl", Version: "3.0.7"}}}}},
		Reports: []vuln.Item[vuln.Report]{{Time: now, Verdict: vuln.Verified, Value: vuln.Report{ScannedAt: now, Scanner: "grype",
			Findings: []vuln.Finding{{ID: "CVE-2026-0002", Severity: vuln.SeverityHigh, Package: vuln.Package{Name: "openssl", Version: "3.0.7"}}}}}}}}}
	e := baseEnv(t, nil)
	e.op.Policy.Vulnerabilities = delivery.VulnerabilityDefaults{SeverityThreshold: "high", ScanMaxAge: "72h"}
	e.op.Cluster.Vulnerabilities = func(context.Context, delivery.StageObject, delivery.Revision) (vuln.Evidence, []vuln.Exception) {
		return ev, nil
	}
	s := e.getStage()
	s.Spec.Gates.Vulnerabilities = &delivery.VulnerabilityGate{MinSeverity: "critical"}
	must(t, e.c.Update(context.Background(), s))
	op := opObj("p1", delivery.TypePromote, dA, dB, bot)
	op.Spec.IntentDigest = delivery.IntentDigest(op.Spec, s.Spec)
	e.create(op)
	o := e.drive("p1")
	if v := verdictOf(o.Status.Verdicts, delivery.GateVulnerabilities); v.Result != delivery.Fail || v.Citation["minSeverity"] != "high" || v.Citation["maxScanAge"] != "72h" {
		t.Fatalf("the installation's limits apply: %+v (%s)", v, o.Status.Message)
	}
}

// TestPromoterGateHonoursException: a promote whose signed scan finds a
// critical vulnerability fails pacto.vulnerabilities, and passes when the
// promoter reads a person's exception for it: the verdict a client plan
// reaches from the same reads (TestGateCodesParity's excepted case).
func TestPromoterGateHonoursException(t *testing.T) {
	now := time.Now()
	ev := vuln.Evidence{Images: []vuln.Image{{Repository: "reg.example/payments", Digest: "sha256:img",
		Inventories: []vuln.Item[vuln.Inventory]{{Digest: "sha256:sbom", Time: now, Verdict: vuln.Verified, Value: vuln.Inventory{Packages: []vuln.Package{{Name: "openssl", Version: "3.0.7"}}}}},
		Reports: []vuln.Item[vuln.Report]{{Digest: "sha256:scan", Time: now, Verdict: vuln.Verified, Value: vuln.Report{ScannedAt: now, Scanner: "trivy 0.58.1",
			Findings: []vuln.Finding{{ID: "CVE-2026-0001", Severity: vuln.SeverityCritical, Package: vuln.Package{Name: "openssl", Version: "3.0.7"}}}}}}}}}
	for _, tc := range []struct {
		ex   []vuln.Exception
		want delivery.Result
	}{
		{nil, delivery.Fail},
		{[]vuln.Exception{{ID: "CVE-2026-0001", Until: now.Add(24 * time.Hour), Signer: "ana@acme.com"}}, delivery.Pass},
	} {
		e := baseEnv(t, nil)
		e.op.Cluster.Vulnerabilities = func(context.Context, delivery.StageObject, delivery.Revision) (vuln.Evidence, []vuln.Exception) {
			return ev, tc.ex
		}
		s := e.getStage()
		s.Spec.Gates.Vulnerabilities = &delivery.VulnerabilityGate{MinSeverity: "high"}
		must(t, e.c.Update(context.Background(), s))
		op := opObj("p1", delivery.TypePromote, dA, dB, bot)
		op.Spec.IntentDigest = delivery.IntentDigest(op.Spec, s.Spec)
		e.create(op)
		o := e.drive("p1")
		if v := verdictOf(o.Status.Verdicts, delivery.GateVulnerabilities); v.Result != tc.want {
			t.Fatalf("exceptions %+v: %+v (%s)", tc.ex, v, o.Status.Message)
		}
	}
}
