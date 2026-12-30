package publish

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

func vulnFixture(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile("../vuln/testdata/" + path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// scanBundle is a contract publishing the images arts declares (YAML flow
// mappings, each with name, ref and build filled in) and the deploy
// manifests, to host.
func scanBundle(host string, arts ...string) *contract.Bundle {
	y := `pactoVersion: "2.6"
service: {name: payments, version: 1.0.0}
publish:
  bundle: oci://` + host + `/pacto/payments
  deploy: manifests
  artifacts:
`
	for _, a := range arts {
		y += "    - {type: image, build: {command: [x]}, " + strings.ReplaceAll(a, "HOST", host) + "}\n"
	}
	y += `    - {name: manifests, type: manifests, ref: "oci://` + host + `/deploy/payments", build: {command: [x]}}
  sign: {key: cosign.key}
`
	c, err := contract.Parse(strings.NewReader(y))
	if err != nil {
		panic(err)
	}
	return &contract.Bundle{Contract: c, RawYAML: []byte(y), FS: fstest.MapFS{"pacto.yaml": {Data: []byte(y)}}}
}

func scanInput(b *contract.Bundle) Input {
	return Input{Bundle: b, Revision: "abc123", Checks: []Check{{Name: "validation", Passed: true}}}
}

// generated is what Tools.Scan returns with syft and grype on PATH.
func generated(t *testing.T) ScanOutput {
	return ScanOutput{SBOM: vulnFixture(t, "spdx/payments.spdx.json"), SBOMType: SPDXType, Scan: vulnFixture(t, "grype/report.json"), Tool: "syft 1.0.0, grype 0.80.0"}
}

func referrerAnn(t *testing.T, reg Registry, repo, digest string) map[string]string {
	t.Helper()
	_, ann, err := reg.Layer(context.Background(), repo, digest)
	expect(t, err == nil, "reading %s@%s: %v", repo, digest, err)
	return ann
}

// TestPublishGeneratesSBOMWithSyft: with no SBOM declared, the SBOM and scan
// Tools.Scan made are attached to the built image and signed.
func TestPublishGeneratesSBOMWithSyft(t *testing.T) {
	host, reg := newRegistry(t)
	tools := newTools()
	tools.scanOut = generated(t)
	res, err := Apply(context.Background(), reg, tools, scanInput(scanBundle(host, `name: api, ref: "oci://HOST/payments"`)))
	expect(t, err == nil, "publish: %v", err)
	expect(t, len(tools.scans) == 1 && tools.scans[0] == nil, "Scan was not asked for an SBOM: %v", tools.scans)
	expect(t, res.SBOMs["api"] != "" && res.Scans["api"] != "", "attached: %v %v", res.SBOMs, res.Scans)
	ann := referrerAnn(t, reg, host+"/payments", res.SBOMs["api"])
	expect(t, ann[AnnotationTool] == "syft 1.0.0, grype 0.80.0" && ann[ociindex.AnnAction] == ActionSBOMAttached, "SBOM annotations: %v", ann)
}

// TestPublishFallsBackToTrivy: a CycloneDX SBOM (trivy's) is attached under
// its own type.
func TestPublishFallsBackToTrivy(t *testing.T) {
	host, reg := newRegistry(t)
	tools := newTools()
	tools.scanOut = ScanOutput{SBOM: vulnFixture(t, "cdx/payments.cdx.json"), SBOMType: CycloneDXType, Scan: vulnFixture(t, "trivy/report.json"), Tool: "trivy 0.50.1, trivy 0.50.1"}
	res, err := Apply(context.Background(), reg, tools, scanInput(scanBundle(host, `name: api, ref: "oci://HOST/payments"`)))
	expect(t, err == nil, "publish: %v", err)
	have, _ := reg.Referrers(context.Background(), host+"/payments", res.Digests["api"], CycloneDXType)
	expect(t, len(have) == 1 && have[0] == res.SBOMs["api"], "CycloneDX SBOM: %v %v", have, res.SBOMs)
}

// TestNoToolAttachesNothingAndSaysSo: with no tool on PATH the publish
// succeeds, attaches no evidence and carries the note that names the image.
func TestNoToolAttachesNothingAndSaysSo(t *testing.T) {
	host, reg := newRegistry(t)
	tools := newTools()
	tools.scanOut = ScanOutput{Notes: []string{"no SBOM generator on PATH: x reads Unknown"}}
	res, err := Apply(context.Background(), reg, tools, scanInput(scanBundle(host, `name: api, ref: "oci://HOST/payments"`)))
	expect(t, err == nil, "publish: %v", err)
	expect(t, len(res.SBOMs)+len(res.Scans)+len(res.VEX) == 0, "attached evidence: %+v", res)
	expect(t, len(res.Notes) == 1 && strings.Contains(res.Notes[0], "reads Unknown"), "notes: %v", res.Notes)
}

// TestDeclaredSBOMIsScanned: a declared SBOM is attached and handed to the
// scanner; no SBOM is made.
func TestDeclaredSBOMIsScanned(t *testing.T) {
	host, reg := newRegistry(t)
	tools := newTools()
	tools.sbom = vulnFixture(t, "spdx/payments.spdx.json")
	tools.scanOut = ScanOutput{Scan: vulnFixture(t, "grype/report.json"), Tool: "grype 0.80.0"}
	res, err := Apply(context.Background(), reg, tools, scanInput(scanBundle(host, `name: api, ref: "oci://HOST/payments", sbom: sbom/api.spdx.json`)))
	expect(t, err == nil, "publish: %v", err)
	expect(t, len(tools.scans) == 1 && string(tools.scans[0]) == string(tools.sbom), "the scanner did not get the declared SBOM")
	expect(t, res.Scans["api"] != "" && res.SBOMs["api"] != "", "attached: %v %v", res.SBOMs, res.Scans)
}

// TestDeclaredScanAttached: a declared SBOM and scan are attached as they
// are; no tool runs.
func TestDeclaredScanAttached(t *testing.T) {
	host, reg := newRegistry(t)
	tools := newTools()
	tools.files = map[string][]byte{"scan/api.sarif": vulnFixture(t, "sarif/trivy.sarif")}
	res, err := Apply(context.Background(), reg, tools, scanInput(scanBundle(host, `name: api, ref: "oci://HOST/payments", sbom: sbom/api.spdx.json, scan: scan/api.sarif`)))
	expect(t, err == nil, "publish: %v", err)
	expect(t, len(tools.scans) == 0 && res.Scans["api"] != "", "scans %v attached %v", tools.scans, res.Scans)
	body, ann, _ := reg.Layer(context.Background(), host+"/payments", res.Scans["api"])
	expect(t, string(body) == string(tools.files["scan/api.sarif"]) && ann[AnnotationTool] == "", "scan body or tool: %v", ann)
}

// TestDeclaredScanWithoutSBOMGenerates: a declared scan with no declared
// SBOM still gets an SBOM made; the declared scan wins over the scanner's.
func TestDeclaredScanWithoutSBOMGenerates(t *testing.T) {
	host, reg := newRegistry(t)
	tools := newTools()
	tools.scanOut = generated(t)
	tools.files = map[string][]byte{"scan/api.json": vulnFixture(t, "trivy/report.json")}
	res, err := Apply(context.Background(), reg, tools, scanInput(scanBundle(host, `name: api, ref: "oci://HOST/payments", scan: scan/api.json`)))
	expect(t, err == nil, "publish: %v", err)
	body, _, _ := reg.Layer(context.Background(), host+"/payments", res.Scans["api"])
	expect(t, res.SBOMs["api"] != "" && string(body) == string(tools.files["scan/api.json"]), "attached %v", res)
}

// TestStaleScanFileRefused: a declared scan written before the build is
// refused with ScanTooOld; a file that is not a scan is refused too.
func TestStaleScanFileRefused(t *testing.T) {
	host, reg := newRegistry(t)
	tools := newTools()
	tools.files = map[string][]byte{"scan/api.json": nil}
	b := scanBundle(host, `name: api, ref: "oci://HOST/payments", sbom: sbom/api.spdx.json, scan: scan/api.json`)
	_, err := Apply(context.Background(), reg, tools, scanInput(b))
	r, ok := refusal.As(err)
	expect(t, ok && r.Code == refusal.ScanTooOld, "stale scan: %v", err)
	tools.files["scan/api.json"] = vulnFixture(t, "openvex/payments.openvex.json")
	_, err = Apply(context.Background(), reg, tools, scanInput(b))
	expect(t, err != nil && strings.Contains(err.Error(), "is not a scan result"), "a VEX as a scan: %v", err)
	tools.files["scan/api.json"] = []byte("{")
	tools.failSBOM = true
	b = scanBundle(host, `name: api, ref: "oci://HOST/payments2", scan: scan/api.json`)
	tools.files = map[string][]byte{}
	_, err = Apply(context.Background(), reg, tools, scanInput(b))
	expect(t, errors.Is(err, errTest), "an unreadable scan: %v", err)
}

// TestScanNoneOptsOut: scan: none makes and scans nothing.
func TestScanNoneOptsOut(t *testing.T) {
	host, reg := newRegistry(t)
	tools := newTools()
	tools.scanOut = generated(t)
	res, err := Apply(context.Background(), reg, tools, scanInput(scanBundle(host, `name: api, ref: "oci://HOST/payments", scan: none`)))
	expect(t, err == nil && len(tools.scans) == 0 && len(res.SBOMs)+len(res.Scans) == 0, "scan none: %v %v %+v", err, tools.scans, res)
}

// TestScanNoneKeepsDeclaredSBOM: scan: none still attaches a declared SBOM.
func TestScanNoneKeepsDeclaredSBOM(t *testing.T) {
	host, reg := newRegistry(t)
	tools := newTools()
	res, err := Apply(context.Background(), reg, tools, scanInput(scanBundle(host, `name: api, ref: "oci://HOST/payments", sbom: sbom/api.spdx.json, scan: none`)))
	expect(t, err == nil && len(tools.scans) == 0 && res.SBOMs["api"] != "" && len(res.Scans) == 0, "scan none with sbom: %v %+v", err, res)
}

// TestEvidenceAnnotations: every evidence referrer says its action, its
// signer, its service and when it was attached.
func TestEvidenceAnnotations(t *testing.T) {
	defer func(f func() time.Time) { now = f }(now)
	now = func() time.Time { return time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC) }
	host, reg := newRegistry(t)
	tools := newTools()
	tools.scanOut = generated(t)
	in := scanInput(scanBundle(host, `name: api, ref: "oci://HOST/payments"`))
	in.VEX = []VEXFile{{Name: "vex/a.openvex.json", Type: OpenVEXType, Body: vulnFixture(t, "openvex/payments.openvex.json")}}
	res, err := Apply(context.Background(), reg, tools, in)
	expect(t, err == nil, "publish: %v", err)
	for action, d := range map[string]string{ActionSBOMAttached: res.SBOMs["api"], ActionScanAttached: res.Scans["api"], ActionVEXAttached: res.VEX["api"][0]} {
		ann := referrerAnn(t, reg, host+"/payments", d)
		got := line(ann[ociindex.AnnAction], ann[AnnotationActor], ann[ociindex.AnnObject], ann[AnnotationCreated])
		expect(t, got == action+" key cosign.key payments 2026-11-29T10:00:00Z", "%s annotations: %s", action, got)
	}
}

// TestActorOf names each kind of signer.
func TestActorOf(t *testing.T) {
	got := line(actorOf(contract.PublishSign{KMS: "awskms:///a"}), actorOf(contract.PublishSign{Identity: "ci@acme"}), actorOf(contract.PublishSign{}))
	expect(t, got == "kms awskms:///a ci@acme keyless", "actors: %s", got)
}

// TestEvidenceSigned: the SBOM, scan and VEX are signed with everything else.
func TestEvidenceSigned(t *testing.T) {
	host, reg := newRegistry(t)
	tools := newTools()
	tools.scanOut = generated(t)
	in := scanInput(scanBundle(host, `name: api, ref: "oci://HOST/payments"`))
	in.VEX = []VEXFile{{Name: "vex/a.openvex.json", Type: OpenVEXType, Body: vulnFixture(t, "openvex/payments.openvex.json")}}
	res, err := Apply(context.Background(), reg, tools, in)
	expect(t, err == nil, "publish: %v", err)
	for _, d := range []string{res.SBOMs["api"], res.Scans["api"], res.VEX["api"][0]} {
		expect(t, tools.signed[host+"/payments@"+d], "%s is not signed: %v", d, tools.signed)
	}
}

// TestVEXAttachedToEveryImage: each VEX document goes to every built image,
// and a CycloneDX VEX beside a CycloneDX SBOM is attached as its own
// referrer.
func TestVEXAttachedToEveryImage(t *testing.T) {
	host, reg := newRegistry(t)
	tools := newTools()
	tools.scanOut = ScanOutput{SBOM: vulnFixture(t, "cdx/payments.cdx.json"), SBOMType: CycloneDXType, Tool: "trivy"}
	in := scanInput(scanBundle(host, `name: api, ref: "oci://HOST/payments"`, `name: worker, ref: "oci://HOST/worker", scan: none`))
	in.VEX = []VEXFile{
		{Name: "vex/a.openvex.json", Type: OpenVEXType, Body: vulnFixture(t, "openvex/payments.openvex.json")},
		{Name: "vex/b.vex.cdx.json", Type: CycloneDXType, Body: vulnFixture(t, "cdx-vex/payments.vex.cdx.json")},
	}
	res, err := Apply(context.Background(), reg, tools, in)
	expect(t, err == nil, "publish: %v", err)
	expect(t, len(res.VEX["api"]) == 2 && len(res.VEX["worker"]) == 2, "VEX: %v", res.VEX)
	expect(t, res.VEX["api"][1] != res.SBOMs["api"], "the CycloneDX VEX reused the SBOM referrer")
}

// TestEvidenceFailures: a scanner error, an SBOM the tool made that is not
// one, and a registry that cannot list referrers each fail the publish.
func TestEvidenceFailures(t *testing.T) {
	host, reg := newRegistry(t)
	ctx := context.Background()
	tools := newTools()
	tools.scanErr = errTest
	_, err := Apply(ctx, reg, tools, scanInput(scanBundle(host, `name: api, ref: "oci://HOST/a"`)))
	expect(t, errors.Is(err, errTest), "scan error: %v", err)
	tools = newTools()
	tools.scanOut = ScanOutput{SBOM: []byte(`{}`), SBOMType: SPDXType, Tool: "syft"}
	_, err = Apply(ctx, reg, tools, scanInput(scanBundle(host, `name: api, ref: "oci://HOST/b"`)))
	expect(t, err != nil && strings.Contains(err.Error(), "is not an SBOM"), "bad SBOM: %v", err)
	tools = newTools()
	tools.scanOut = ScanOutput{Scan: []byte(`{}`), Tool: "grype"}
	_, err = Apply(ctx, reg, tools, scanInput(scanBundle(host, `name: api, ref: "oci://HOST/c"`)))
	expect(t, err != nil && strings.Contains(err.Error(), "is not a scan result"), "bad scan: %v", err)
	in := scanInput(scanBundle(host, `name: api, ref: "oci://HOST/d", scan: none`))
	in.VEX = []VEXFile{{Name: "vex/a.openvex.json", Type: OpenVEXType, Body: []byte("x")}}
	_, err = Apply(ctx, brokenRegistry{Client: reg, fail: "referrers"}, newTools(), in)
	expect(t, err != nil && strings.Contains(err.Error(), "vex/a.openvex.json"), "VEX attach: %v", err)
}

// TestCheckVEX: OpenVEX and CycloneDX VEX are VEX; a scan or an SBOM is not.
func TestCheckVEX(t *testing.T) {
	mt, err := CheckVEX("a", vulnFixture(t, "openvex/payments.openvex.json"))
	expect(t, err == nil && mt == OpenVEXType, "openvex: %s %v", mt, err)
	mt, err = CheckVEX("b", vulnFixture(t, "cdx-vex/payments.vex.cdx.json"))
	expect(t, err == nil && mt == CycloneDXType, "cdx vex: %s %v", mt, err)
	_, err = CheckVEX("c", vulnFixture(t, "cdx/payments.cdx.json"))
	expect(t, err != nil && strings.Contains(err.Error(), "c is not an OpenVEX"), "an SBOM as VEX: %v", err)
}
