package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/publish"
)

const vulnTestdata = "../../pkg/vuln/testdata/"

// stubTools writes a shell script per tool into a fresh directory and
// returns a lookup that finds only those. Each script answers --version
// with "<name> 1.2.3" and otherwise runs body, where $TESTDATA is the vuln
// fixtures directory.
func stubTools(t *testing.T, bodies map[string]string) func(string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	data, _ := filepath.Abs(vulnTestdata)
	for name, body := range bodies {
		script := "#!/bin/sh\nTESTDATA=" + data + "\nif [ \"$1\" = --version ]; then echo \"" + name + " 1.2.3\"; exit 0; fi\n" + body + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return func(name string) (string, error) {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err != nil {
			return "", exec.ErrNotFound
		}
		return p, nil
	}
}

func scanWith(t *testing.T, look func(string) (string, error), sbom []byte) publish.ScanOutput {
	t.Helper()
	tools := newExecTools(t.TempDir(), nil, nil)
	tools.scanPath = look
	out, err := tools.Scan(context.Background(), "ghcr.io/acme/payments@sha256:abc", sbom)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestScanRunsSyftThenGrype: syft makes the SBOM from the pushed image and
// grype scans it; each runs with the arguments Pacto documents.
func TestScanRunsSyftThenGrype(t *testing.T) {
	t.Parallel()
	args := filepath.Join(t.TempDir(), "args")
	look := stubTools(t, map[string]string{
		"syft":  `echo "syft $*" >> ` + args + `; cat $TESTDATA/spdx/payments.spdx.json`,
		"grype": `echo "grype $1" | sed 's/sbom:.*/sbom:FILE/' >> ` + args + `; cat $TESTDATA/grype/report.json`,
		"trivy": `exit 9`,
	})
	out := scanWith(t, look, nil)
	got, _ := os.ReadFile(args)
	if out.SBOMType != publish.SPDXType || out.Tool != "syft 1.2.3, grype 1.2.3" || len(out.Scan) == 0 || len(out.Notes) != 0 ||
		string(got) != "syft scan registry:ghcr.io/acme/payments@sha256:abc -o spdx-json\ngrype sbom:FILE\n" {
		t.Fatalf("scan: %+v %q", out, got)
	}
}

// TestPublishFallsBackToTrivyOnPath: with only trivy on PATH, it makes a
// CycloneDX SBOM and scans it; osv-scanner's exit 1 (vulnerabilities found)
// still counts as a scan.
func TestPublishFallsBackToTrivyOnPath(t *testing.T) {
	t.Parallel()
	out := scanWith(t, stubTools(t, map[string]string{"trivy": `if [ "$1" = image ]; then cat $TESTDATA/cdx/payments.cdx.json; else cat $TESTDATA/trivy/report.json; fi`}), nil)
	if out.SBOMType != publish.CycloneDXType || out.Tool != "trivy 1.2.3, trivy 1.2.3" || len(out.Scan) == 0 {
		t.Fatalf("trivy: %+v", out)
	}
	out = scanWith(t, stubTools(t, map[string]string{"osv-scanner": `cat $TESTDATA/osv-scanner/results.json; exit 1`}), []byte(`{"spdxVersion":"SPDX-2.3"}`))
	if out.Tool != "osv-scanner 1.2.3" || len(out.Scan) == 0 || out.SBOM != nil {
		t.Fatalf("osv-scanner: %+v", out)
	}
}

// TestNoToolSaysSo: with no generator the image reads Unknown and nothing is
// scanned; with no scanner the SBOM is still returned.
func TestNoToolSaysSo(t *testing.T) {
	t.Parallel()
	out := scanWith(t, nil, nil)
	if out.SBOM != nil || out.Scan != nil || len(out.Notes) != 1 || out.Notes[0] != "no SBOM generator on PATH: ghcr.io/acme/payments@sha256:abc reads Unknown" {
		t.Fatalf("no tools: %+v", out)
	}
	out = scanWith(t, stubTools(t, map[string]string{"syft": `cat $TESTDATA/spdx/payments.spdx.json`}), nil)
	if out.SBOM == nil || out.Scan != nil || out.Tool != "syft 1.2.3" || out.Notes[0] != "no scanner on PATH: ghcr.io/acme/payments@sha256:abc reads Unknown" {
		t.Fatalf("no scanner: %+v", out)
	}
}

// TestScanToolStderrRedacted: a failing tool is a note carrying its error
// output with credentials in URLs dropped.
func TestScanToolStderrRedacted(t *testing.T) {
	t.Parallel()
	out := scanWith(t, stubTools(t, map[string]string{"grype": `echo "GET https://bob:hunter2@registry.acme/v2/?token=abc failed" >&2; exit 2`}), []byte(`{}`))
	if len(out.Notes) != 1 || strings.Contains(out.Notes[0], "hunter2") || strings.Contains(out.Notes[0], "token=abc") ||
		!strings.HasPrefix(out.Notes[0], "grype failed: exit status 2: GET https://registry.acme/v2/") || out.Scan != nil {
		t.Fatalf("notes: %v", out.Notes)
	}
}

// TestScanTempFileFails: an SBOM that cannot be written for the scanner is
// an error.
func TestScanTempFileFails(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	tools := newExecTools("", nil, nil)
	if _, err := tools.Scan(context.Background(), "r@sha256:abc", []byte(`{}`)); err == nil {
		t.Fatal("no error")
	}
}

// TestToolVersionAndOutputBound: a tool that prints no version is named
// alone, and output over the bound is refused.
func TestToolVersionAndOutputBound(t *testing.T) {
	t.Parallel()
	// GNU true answers --version, so the silent tool is a script of our own.
	silent := filepath.Join(t.TempDir(), "silent")
	if err := os.WriteFile(silent, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if v := toolVersion(context.Background(), silent); v != "" {
		t.Fatalf("version: %q", v)
	}
	var b cappedBuffer
	if _, err := b.Write(make([]byte, maxScanOutput+1)); err != errScanOutputTooLarge {
		t.Fatalf("bound: %v", err)
	}
	if _, err := runTool(context.Background(), 0, "/bin/sh", "-c", "head -c 67108865 /dev/zero"); err == nil {
		t.Fatal("output over the bound was read")
	}
}

func writeVEX(t *testing.T, dir, name, fixture string) {
	t.Helper()
	b, err := os.ReadFile(vulnTestdata + fixture)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll(filepath.Join(dir, "vex"), 0o755)
	if err := os.WriteFile(filepath.Join(dir, "vex", name), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestReadVEX reads both VEX formats in name order and nothing else.
func TestReadVEX(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if got, err := readVEX(dir); err != nil || got != nil {
		t.Fatalf("no vex/: %v %v", got, err)
	}
	writeVEX(t, dir, "b.openvex.json", "openvex/payments.openvex.json")
	writeVEX(t, dir, "a.vex.cdx.json", "cdx-vex/payments.vex.cdx.json")
	writeVEX(t, dir, "notes.json", "grype/report.json")
	got, err := readVEX(dir)
	if err != nil || len(got) != 2 || got[0].Name != "vex/a.vex.cdx.json" || got[0].Type != publish.CycloneDXType || got[1].Type != publish.OpenVEXType {
		t.Fatalf("vex: %+v %v", got, err)
	}
}

// TestBadVEXRefused: a document that is not VEX, one over the size bound,
// an unreadable one and too many are refused, and so is the publish.
func TestBadVEXRefused(t *testing.T) {
	t.Parallel()
	refused := func(setup func(dir string), want string) {
		t.Helper()
		dir := t.TempDir()
		_ = os.MkdirAll(filepath.Join(dir, "vex"), 0o755)
		setup(dir)
		if _, err := readVEX(dir); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("want %q, got %v", want, err)
		}
	}
	refused(func(dir string) { writeVEX(t, dir, "a.openvex.json", "grype/report.json") }, "vex/a.openvex.json is not an OpenVEX")
	refused(func(dir string) {
		f, _ := os.Create(filepath.Join(dir, "vex", "a.openvex.json"))
		_ = f.Truncate(maxVEXBytes + 1)
		_ = f.Close()
	}, "over 4 MiB")
	refused(func(dir string) { _ = os.Symlink("missing", filepath.Join(dir, "vex", "a.openvex.json")) }, "unreadable")
	refused(func(dir string) {
		p := filepath.Join(dir, "vex", "a.openvex.json")
		_ = os.WriteFile(p, []byte("{}"), 0o000)
	}, "permission denied")
	refused(func(dir string) {
		for i := range maxVEXFiles + 1 {
			_ = os.WriteFile(filepath.Join(dir, "vex", strings.Repeat("a", i+1)+".openvex.json"), nil, 0o644)
		}
	}, "over the 32")
	host, reg := publishRegistry(t)
	dir := writePublishBundle(t, host, "")
	writeVEX(t, dir, "a.openvex.json", "grype/report.json")
	if _, err := publishService(&fakeRun{}, reg).Publish(context.Background(), PublishOptions{Path: dir, Plan: true}); err == nil || !strings.Contains(err.Error(), "is not an OpenVEX") {
		t.Fatalf("publish: %v", err)
	}
}

// TestPublishAttachesEvidence: a publish with syft and grype on PATH and a
// VEX document attaches and signs the SBOM, the scan and the VEX of the
// image it builds from a Dockerfile, and scans the worker's declared SBOM.
// With no tool on PATH it succeeds and names each Unknown image.
func TestPublishAttachesEvidence(t *testing.T) {
	t.Parallel()
	host, reg := publishRegistry(t)
	dir := writePublishBundle(t, host, "")
	signingKey(t, dir)
	writeVEX(t, dir, "a.openvex.json", "openvex/payments.openvex.json")
	svc := publishService(&fakeRun{}, reg)
	svc.sys.scanPath = stubTools(t, map[string]string{"syft": `cat $TESTDATA/spdx/payments.spdx.json`, "grype": `cat $TESTDATA/grype/report.json`})
	res, err := svc.Publish(context.Background(), PublishOptions{Path: dir, Revision: "r1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.SBOMs["api"] == "" || res.Scans["api"] == "" || res.Scans["worker"] == "" || len(res.VEX["api"]) != 1 || len(res.VEX["worker"]) != 1 {
		t.Fatalf("evidence: %+v", res)
	}
	host, reg = publishRegistry(t)
	dir = writePublishBundle(t, host, "")
	signingKey(t, dir)
	res, err = publishService(&fakeRun{}, reg).Publish(context.Background(), PublishOptions{Path: dir, Revision: "r1"})
	if err != nil || len(res.Scans) != 0 || len(res.SBOMs) != 1 { // the worker's declared SBOM only
		t.Fatalf("no tools: %v %+v", err, res)
	}
	notes := strings.Join(res.Notes, "\n")
	if !strings.Contains(notes, "no SBOM generator on PATH: "+host+"/payments@"+res.Digests["api"]+" reads Unknown") ||
		!strings.Contains(notes, "no scanner on PATH: "+host+"/worker@"+res.Digests["worker"]+" reads Unknown") {
		t.Fatalf("notes: %s", notes)
	}
}

// TestStaleScanFileRefusedOnDisk: a declared scan file older than the build
// is refused with ScanTooOld.
func TestStaleScanFileRefusedOnDisk(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	tools := newExecTools(dir, nil, nil)
	_ = os.WriteFile(filepath.Join(dir, "scan.json"), []byte("{}"), 0o644)
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	_ = os.Chtimes(filepath.Join(dir, "scan.json"), old, old)
	tools.built[tools.abs("scan.json")] = old.Add(time.Second)
	if _, err := tools.SBOM("scan.json"); err == nil || !strings.Contains(err.Error(), publish.ErrWrittenBeforeBuild.Error()) {
		t.Fatalf("stale: %v", err)
	}
}

// TestScannerReadsNoCredentialOfPacto: a scanner found on PATH runs without
// the registry password, signing key password and tokens Pacto runs with;
// its own settings and the rest of the environment stay (SEC-C-076).
func TestScannerReadsNoCredentialOfPacto(t *testing.T) {
	t.Setenv("PACTO_REGISTRY_PASSWORD", "reg-canary")
	t.Setenv("COSIGN_PASSWORD", "cosign-canary")
	t.Setenv("GH_TOKEN", "gh-canary")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "aws-canary")
	t.Setenv("GRYPE_DB_AUTO_UPDATE", "kept-grype")
	t.Setenv("SYFT_REGISTRY_AUTH_PASSWORD", "kept-syft")
	out, err := runTool(context.Background(), 0, "/usr/bin/env")
	if err != nil {
		t.Fatal(err)
	}
	for _, leaked := range []string{"reg-canary", "cosign-canary", "gh-canary", "aws-canary"} {
		if strings.Contains(string(out), leaked) {
			t.Errorf("the scanner read %s", leaked)
		}
	}
	if !strings.Contains(string(out), "kept-grype") || !strings.Contains(string(out), "kept-syft") || !strings.Contains(string(out), "PATH=") {
		t.Errorf("the scanner's own settings and PATH stay: %s", out)
	}
}
