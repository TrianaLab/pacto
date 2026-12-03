package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/publish"
)

// scannedService publishes payments 1.0.0 with syft and grype on PATH and
// returns the service, wired to the same stubs, and its folder. grype dates
// its scan now, so it is fresh.
func scannedService(t *testing.T) (*Service, string, publish.Registry) {
	t.Helper()
	host, reg := publishRegistry(t)
	dir := writePublishBundle(t, host, "")
	signingKey(t, dir)
	svc := publishService(&fakeRun{}, reg)
	svc.sys.scanPath = stubTools(t, map[string]string{"syft": `cat $TESTDATA/spdx/payments.spdx.json`, "grype": `sed "s/2026-11-20T10:00:00Z/$(date -u +%Y-%m-%dT%H:%M:%SZ)/" $TESTDATA/grype/report.json`})
	if _, err := svc.Publish(context.Background(), PublishOptions{Path: dir, Revision: "r1"}); err != nil {
		t.Fatal(err)
	}
	return svc, dir, reg
}

func countActions(r *CIScanResult, prefix string) int {
	n := 0
	for _, s := range r.Services {
		for _, a := range s.Actions {
			if strings.HasPrefix(a, prefix) {
				n++
			}
		}
	}
	return n
}

// TestCIScanRefreshesOldScan: each image whose newest signed scan is older
// than --max-scan-age is scanned again from its signed SBOM.
func TestCIScanRefreshesOldScan(t *testing.T) {
	t.Parallel()
	svc, dir, _ := scannedService(t)
	time.Sleep(time.Second) // the scans' second-precision time must age past MaxScanAge
	res, err := svc.CIScan(context.Background(), CIScanOptions{Root: dir, MaxScanAge: time.Nanosecond})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Services) != 1 || res.Services[0].Service != "payments" || res.Services[0].Dir != "." || countActions(res, "attached the scan ") != 2 {
		t.Fatalf("result: %+v", res)
	}
}

// TestCIScanSkipsFreshScan: a scan younger than --max-scan-age is kept.
func TestCIScanSkipsFreshScan(t *testing.T) {
	t.Parallel()
	svc, dir, _ := scannedService(t)
	res, err := svc.CIScan(context.Background(), CIScanOptions{Root: dir, MaxScanAge: DefaultMaxScanAge})
	if err != nil || len(res.Services[0].Actions) != 0 || !strings.Contains(strings.Join(res.Services[0].Notes, ""), "within --max-scan-age") {
		t.Fatalf("result: %v %+v", err, res)
	}
}

// TestCIScanAttachesMissingVEX: a VEX document written after the release is
// attached to every image the version deploys.
func TestCIScanAttachesMissingVEX(t *testing.T) {
	t.Parallel()
	svc, dir, _ := scannedService(t)
	writeVEX(t, dir, "late.openvex.json", "openvex/payments.openvex.json")
	res, err := svc.CIScan(context.Background(), CIScanOptions{Root: dir, MaxScanAge: DefaultMaxScanAge})
	if err != nil || countActions(res, "attached the VEX vex/late.openvex.json") != 2 {
		t.Fatalf("result: %v %+v", err, res)
	}
}

// TestCIScanReadsOnlySignedSBOM: an image with no signed SBOM (published
// with no generator on PATH) is a note and never scanned; the worker's
// declared, signed SBOM is.
func TestCIScanReadsOnlySignedSBOM(t *testing.T) {
	t.Parallel()
	host, reg := publishRegistry(t)
	dir := writePublishBundle(t, host, "")
	signingKey(t, dir)
	svc := publishService(&fakeRun{}, reg)
	res, err := svc.Publish(context.Background(), PublishOptions{Path: dir, Revision: "r1"})
	if err != nil {
		t.Fatal(err)
	}
	svc.sys.scanPath = stubTools(t, map[string]string{"grype": `cat $TESTDATA/grype/report.json`})
	out, err := svc.CIScan(context.Background(), CIScanOptions{Root: dir, MaxScanAge: time.Nanosecond})
	notes := strings.Join(out.Services[0].Notes, "\n")
	if err != nil || countActions(out, "attached the scan "+host+"/worker@") != 1 || countActions(out, "attached the scan ") != 1 ||
		!strings.Contains(notes, host+"/payments@"+res.Digests["api"]+": no SBOM signed") {
		t.Fatalf("result: %v %+v", err, out)
	}
}

// TestCIScanScannerError: a scanner that cannot be handed the SBOM fails the
// run.
func TestCIScanScannerError(t *testing.T) {
	svc, dir, _ := scannedService(t)
	t.Setenv("TMPDIR", filepath.Join(dir, "missing"))
	if _, err := svc.CIScan(context.Background(), CIScanOptions{Root: dir, MaxScanAge: time.Nanosecond}); err == nil || !strings.Contains(err.Error(), "payments: ") {
		t.Fatalf("scanner: %v", err)
	}
}

// TestCIScanRunningFrom: the versions a dashboard's snapshot shows running
// join the newest; one not published is a note.
func TestCIScanRunningFrom(t *testing.T) {
	t.Parallel()
	svc, dir, _ := scannedService(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/fleet/snapshot" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"revisions":{"r1":{"service":"payments","version":"0.9.0"},"r2":{"service":"payments","version":"1.0.0"},"r3":{"service":"other","version":"2.0.0"}},
			"targets":{"t1":{"contractRevision":"r1"},"t2":{"contractRevision":"r2"},"t3":{"contractRevision":"r1"},"t4":{}}}`))
	}))
	t.Cleanup(srv.Close)
	res, err := svc.CIScan(context.Background(), CIScanOptions{Root: dir, RunningFrom: srv.URL + "/", MaxScanAge: DefaultMaxScanAge})
	if err != nil || strings.Join(res.Services[0].Versions, ",") != "1.0.0,0.9.0" || !strings.Contains(strings.Join(res.Services[0].Notes, ""), "payments 0.9.0: not published") {
		t.Fatalf("result: %v %+v", err, res)
	}
}

// TestRunningVersionsFailures: a bad URL, an unreachable or failing
// dashboard and a body that is not a snapshot are errors, with credentials
// dropped from the URL.
func TestRunningVersionsFailures(t *testing.T) {
	t.Parallel()
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail/api/fleet/snapshot" {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte("not json"))
	}))
	t.Cleanup(bad.Close)
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	for base, want := range map[string]string{
		"http://u:secret@[::1":                              "--running-from http://",
		strings.Replace(closed.URL, "//", "//u:secret@", 1): "--running-from: ",
		bad.URL + "/fail":                                   "answered 403",
		bad.URL:                                             "reading the fleet snapshot",
	} {
		_, err := runningVersions(context.Background(), http.DefaultClient, base)
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "secret") {
			t.Fatalf("%s: %v", base, err)
		}
	}
}

// TestCIScanSkipsAndFails: a folder with no publish section is skipped, an
// unreadable contract and an unpublished service are notes, and a missing
// root, a dashboard error, a registry error, bad VEX and a signer that fails
// are errors.
func TestCIScanSkipsAndFails(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write := func(rel, y string) string {
		d := filepath.Join(root, rel)
		_ = os.MkdirAll(d, 0o755)
		_ = os.WriteFile(filepath.Join(d, "pacto.yaml"), []byte(y), 0o644)
		return d
	}
	write("plain", "pactoVersion: \"2.1\"\nservice: {name: plain, version: 1.0.0}\n")
	write("broken", "service: [")
	locked := filepath.Join(root, "locked")
	_ = os.MkdirAll(locked, 0o000)
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	host, reg := publishRegistry(t)
	unpublished := writePublishBundle(t, host, "")
	_ = os.Rename(unpublished, filepath.Join(root, "unpublished"))
	svc := publishService(&fakeRun{}, reg)
	res, err := svc.CIScan(context.Background(), CIScanOptions{Root: root, MaxScanAge: time.Hour})
	if err != nil || len(res.Notes) != 1 || !strings.HasPrefix(res.Notes[0], "unreadable, skipped: ") || len(res.Services) != 2 || res.Services[0].Dir != "broken" || !strings.HasPrefix(res.Services[0].Notes[0], "cannot read the contract") ||
		res.Services[1].Notes[0] != "no version published to "+host+"/pacto/payments" {
		t.Fatalf("result: %v %+v", err, res)
	}
	if _, err := svc.CIScan(context.Background(), CIScanOptions{Root: filepath.Join(root, "missing")}); err == nil {
		t.Fatal("missing root")
	}
	if _, err := svc.CIScan(context.Background(), CIScanOptions{Root: root, RunningFrom: "http://[::1"}); err == nil {
		t.Fatal("bad dashboard")
	}
	broken := publishService(&fakeRun{}, brokenTags{reg})
	if _, err := broken.CIScan(context.Background(), CIScanOptions{Root: root}); err == nil || !strings.Contains(err.Error(), "listing") {
		t.Fatalf("tags: %v", err)
	}
	svc2, dir, _ := scannedService(t)
	writeVEX(t, dir, "bad.openvex.json", "grype/report.json")
	if _, err := svc2.CIScan(context.Background(), CIScanOptions{Root: dir, MaxScanAge: time.Hour}); err == nil || !strings.Contains(err.Error(), "is not an OpenVEX") {
		t.Fatalf("bad VEX: %v", err)
	}
}
