package publish

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// published publishes payments 1.0.0 with one image whose SBOM and scan
// Tools.Scan made at t0, and returns the registry, tools, image ref and
// refresh input.
func published(t *testing.T, scan ScanOutput) (Registry, *fakeTools, string, RefreshInput) {
	t.Helper()
	old := now
	t.Cleanup(func() { now = old })
	now = func() time.Time { return time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC) }
	host, reg := newRegistry(t)
	tools := newTools()
	tools.scanOut = scan
	b := scanBundle(host, `name: api, ref: "oci://HOST/payments"`)
	res, err := Apply(context.Background(), reg, tools, scanInput(b))
	expect(t, err == nil, "publish: %v", err)
	tools.scans = nil
	return reg, tools, host + "/payments@" + res.Digests["api"], RefreshInput{Publish: b.Contract.Publish, Service: "payments", Owners: DeclaredOwners(b.Contract), Versions: []string{"1.0.0"}, MaxScanAge: 24 * time.Hour}
}

func at(day int) { now = func() time.Time { return time.Date(2026, 11, day, 0, 0, 0, 0, time.UTC) } }

// TestRefreshRescansOldScan: a scan older than MaxScanAge is replaced by a
// new signed one made from the signed SBOM.
func TestRefreshRescansOldScan(t *testing.T) {
	reg, tools, img, in := published(t, generated(t))
	at(3)
	out, err := Refresh(context.Background(), reg, tools, in)
	expect(t, err == nil, "refresh: %v", err)
	expect(t, len(tools.scans) == 1 && strings.Contains(string(tools.scans[0]), "SPDX"), "the scanner did not get the signed SBOM: %d", len(tools.scans))
	expect(t, len(out.Actions) == 2 && strings.HasPrefix(out.Actions[0], "attached the scan ") && strings.HasPrefix(out.Actions[1], "signed "+strings.Split(img, "@")[0]), "actions: %v", out.Actions)
}

// TestRefreshSkipsFreshScan: a scan younger than MaxScanAge is kept.
func TestRefreshSkipsFreshScan(t *testing.T) {
	reg, tools, _, in := published(t, generated(t))
	out, err := Refresh(context.Background(), reg, tools, in)
	expect(t, err == nil && len(tools.scans) == 0 && len(out.Actions) == 0, "refresh: %v %v", err, out)
	expect(t, len(out.Notes) == 1 && strings.Contains(out.Notes[0], "within --max-scan-age"), "notes: %v", out.Notes)
}

// TestRefreshAgesByScannerTime: a scan attached just now whose scanner
// dated it a month ago is old, as the gate reads it, and is rescanned.
func TestRefreshAgesByScannerTime(t *testing.T) {
	scan := generated(t)
	scan.Scan = []byte(strings.Replace(string(scan.Scan), "2026-11-20T10:00:00Z", "2026-10-01T10:00:00Z", 1))
	reg, tools, _, in := published(t, scan)
	out, err := Refresh(context.Background(), reg, tools, in)
	expect(t, err == nil && len(tools.scans) == 1 && len(out.Actions) == 2, "refresh: %v %v", err, out)
}

// TestRefreshAttachesMissingVEX: a VEX document the image lacks is attached
// and signed once; the next run finds it.
func TestRefreshAttachesMissingVEX(t *testing.T) {
	reg, tools, _, in := published(t, generated(t))
	in.VEX = []VEXFile{{Name: "vex/a.openvex.json", Type: OpenVEXType, Body: vulnFixture(t, "openvex/payments.openvex.json")}}
	out, err := Refresh(context.Background(), reg, tools, in)
	expect(t, err == nil && len(out.Actions) == 2 && strings.HasPrefix(out.Actions[0], "attached the VEX vex/a.openvex.json"), "refresh: %v %v", err, out)
	out, err = Refresh(context.Background(), reg, tools, in)
	expect(t, err == nil && len(out.Actions) == 0, "second refresh: %v %v", err, out)
}

// TestRefreshReadsOnlySignedSBOM: an image with no SBOM signed by the
// configured identity is a note; nothing is scanned, whether it has none or
// only one someone else signed.
func TestRefreshReadsOnlySignedSBOM(t *testing.T) {
	reg, tools, img, in := published(t, ScanOutput{Notes: []string{"no SBOM generator on PATH"}})
	out, err := Refresh(context.Background(), reg, tools, in)
	expect(t, err == nil && len(tools.scans) == 0, "refresh: %v %v", err, tools.scans)
	expect(t, len(out.Notes) == 1 && strings.HasPrefix(out.Notes[0], img+": no SBOM signed"), "notes: %v", out.Notes)
	reg, tools, img, in = published(t, generated(t))
	at(3)
	for ref := range tools.signed {
		if strings.HasPrefix(ref, strings.Split(img, "@")[0]+"@") && ref != img {
			delete(tools.signed, ref)
		}
	}
	out, err = Refresh(context.Background(), reg, tools, in)
	expect(t, err == nil && len(tools.scans) == 0 && strings.Contains(strings.Join(out.Notes, ""), "no SBOM signed"), "scanned with an unsigned SBOM: %v %v", err, out)
}

// TestRefreshNotes: an unpublished version, a scanner that makes nothing and
// a scan: none artifact are notes, not failures.
func TestRefreshNotes(t *testing.T) {
	reg, tools, _, in := published(t, generated(t))
	at(3)
	tools.scanOut = ScanOutput{Notes: []string{"no scanner on PATH"}}
	in.Versions = []string{"1.0.0", "1.0.0", "2.0.0"}
	out, err := Refresh(context.Background(), reg, tools, in)
	expect(t, err == nil && len(out.Actions) == 0, "refresh: %v %v", err, out)
	got := strings.Join(out.Notes, "|")
	expect(t, strings.Contains(got, "payments 2.0.0: not published") && strings.Contains(got, "no scanner on PATH"), "notes: %s", got)
	in.Versions = []string{"1.0.0"}
	in.Publish.Artifacts[0].Scan = "none"
	tools.scans = nil
	_, err = Refresh(context.Background(), reg, tools, in)
	expect(t, err == nil && len(tools.scans) == 0, "scan none was rescanned: %v", err)
}

// TestRefreshFailures: an unreadable registry, a failing scanner or signer,
// a bad scan and a version with no signed images record.
func TestRefreshFailures(t *testing.T) {
	reg, tools, _, in := published(t, generated(t))
	ctx := context.Background()
	c := reg.(*Client)
	out, err := Refresh(ctx, brokenRegistry{Client: c, fail: "head"}, tools, in)
	expect(t, err == nil && strings.Contains(strings.Join(out.Notes, ""), "injected"), "head: %v %v", err, out)
	out, err = Refresh(ctx, brokenRegistry{Client: c, fail: "referrers"}, tools, in)
	expect(t, err == nil && strings.Contains(strings.Join(out.Notes, ""), "no images record signed"), "referrers: %v %v", err, out)
	at(3)
	tools.scanErr = errTest
	_, err = Refresh(ctx, reg, tools, in)
	expect(t, errors.Is(err, errTest), "scan error: %v", err)
	tools.scanErr, tools.scanOut = nil, ScanOutput{Scan: []byte(`{}`)}
	_, err = Refresh(ctx, reg, tools, in)
	expect(t, err != nil && strings.Contains(err.Error(), "is not a scan result"), "bad scan: %v", err)
	in.VEX = []VEXFile{{Name: "vex/a.openvex.json", Type: OpenVEXType, Body: vulnFixture(t, "openvex/payments.openvex.json")}}
	tools.scanOut = ScanOutput{Notes: []string{"none"}}
	_, err = Refresh(ctx, brokenRegistry{Client: c, fail: "head-sbom"}, tools, in)
	expect(t, err != nil && strings.Contains(err.Error(), "vex/a.openvex.json"), "VEX attach: %v", err)
	tools.failSign = true
	_, err = Refresh(ctx, reg, tools, in)
	expect(t, errors.Is(err, errTest), "sign: %v", err)
}

// TestDeclaredOwnersAnswerTheirServiceOnly: a contract declares the owner of
// its own service, and of no other object.
func TestDeclaredOwnersAnswerTheirServiceOnly(t *testing.T) {
	c := &contract.Contract{Service: contract.Service{Name: "payments", Owner: contract.Owner{Team: "payments"}}}
	owners := DeclaredOwners(c)
	if owners("payments") != "team:payments" || owners("orders") != "" {
		t.Fatalf("owners: %q %q", owners("payments"), owners("orders"))
	}
}
