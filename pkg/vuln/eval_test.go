package vuln

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Masterminds/semver/v3"
)

var (
	now  = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	opts = Options{Now: now}

	openssl  = Package{Name: "openssl", Version: "3.0.7", PURL: "pkg:deb/debian/openssl@3.0.7", Ecosystem: "deb"}
	opensslF = Package{Name: "openssl", Version: "3.0.8", PURL: "pkg:deb/debian/openssl@3.0.8", Ecosystem: "deb"}
	lodash   = Package{Name: "lodash", Version: "4.17.20", PURL: "pkg:npm/lodash@4.17.20", Ecosystem: "npm"}

	cve1 = Finding{ID: "CVE-2026-0001", Package: openssl, Severity: SeverityHigh, FixedIn: "3.0.8"}
	cve2 = Finding{ID: "CVE-2026-0002", Aliases: []string{"GHSA-xxxx-yyyy-zzzz"}, Package: lodash, Severity: SeverityCritical, FixedIn: "4.17.21"}
)

const digA, digB = "sha256:aaaa", "sha256:bbbb"

func inv(pkgs ...Package) Item[Inventory] {
	return Item[Inventory]{Digest: "sha256:sbom", Verdict: Verified, Value: Inventory{Format: FormatSPDX, Packages: pkgs}}
}

func rep(at time.Time, fs ...Finding) Item[Report] {
	return Item[Report]{Digest: "sha256:scan", Verdict: Verified, Value: Report{Format: FormatGrype, Scanner: "grype 0.84.0", ScannedAt: at, Findings: fs}}
}

func vexItem(st ...Statement) Item[VEX] {
	return Item[VEX]{Digest: "sha256:vex", Verdict: Verified, Value: VEX{Format: FormatOpenVEX, Statements: st}}
}

func unsigned[T any](it Item[T]) Item[T] {
	it.Verdict = "unsigned"
	return it
}

func fresh() time.Time { return now.Add(-time.Hour) }

func one(img Image) Evidence {
	if img.Digest == "" {
		img.Digest = digA
	}
	return Evidence{Images: []Image{img}}
}

func vid(id string) Query { return Query{Kind: KindVulnerability, ID: id} }

func pkgQ(name, rng string) Query {
	c, err := semver.NewConstraint(rng)
	if err != nil {
		panic(err)
	}
	if strings.HasPrefix(name, "pkg:") {
		return Query{Kind: KindPackage, PURL: name, Range: c}
	}
	return Query{Kind: KindPackage, Name: name, Range: c}
}

func eval(e Evidence, q Query, ex ...Exception) Verdict {
	return Evaluate(e, q, opts, ex)
}

func wantStatus(t *testing.T, v Verdict, status, reason string) {
	t.Helper()
	if v.Status != status || v.Reason != reason {
		t.Errorf("verdict = %s/%s, want %s/%s (%+v)", v.Status, v.Reason, status, reason, v)
	}
}

func TestEvaluateAffected(t *testing.T) {
	scan := mustReport(t, "grype/report.json", FormatGrype)
	parsed, _, err := Parse(fixture(t, "spdx/payments.spdx.json"))
	if err != nil {
		t.Fatal(err)
	}
	e := one(Image{
		Inventories: []Item[Inventory]{{Verdict: Verified, Value: *parsed.(*Inventory)}},
		Reports:     []Item[Report]{{Verdict: Verified, Time: fresh(), Value: *scan}},
	})
	o := Options{Now: scan.ScannedAt.Add(time.Hour)}
	v := Evaluate(e, vid("cve-2026-0001"), o, nil)
	want := Verdict{Status: StatusAffected, Packages: []Package{openssl}, Severity: SeverityHigh, FixedIn: "3.0.8", LastScan: scan.ScannedAt, Scanner: "grype 0.84.0"}
	if !reflect.DeepEqual(v, want) {
		t.Errorf("got  %+v\nwant %+v", v, want)
	}
	if v := Evaluate(e, vid("GHSA-xxxx-yyyy-zzzz"), o, nil); v.Status != StatusAffected || v.Severity != SeverityCritical {
		t.Errorf("alias query = %+v", v)
	}
	wantStatus(t, Evaluate(e, pkgQ("openssl", "<3.0.8"), o, nil), StatusAffected, "")
	wantStatus(t, Evaluate(e, pkgQ("pkg:npm/lodash", "<4.17.21"), o, nil), StatusAffected, "")
	if got := purlBase("pkg:npm/x@1?a=b#c"); got != "pkg:npm/x" {
		t.Errorf("purlBase = %q", got)
	}
}

func TestEvaluateFoldsImages(t *testing.T) {
	affected := Image{Digest: digA, Inventories: []Item[Inventory]{inv(openssl)}, Reports: []Item[Report]{rep(fresh(), cve1)}}
	clean := Image{Digest: digB, Inventories: []Item[Inventory]{inv(opensslF)}, Reports: []Item[Report]{rep(fresh())}}
	wantStatus(t, eval(Evidence{Images: []Image{affected, clean}}, vid("CVE-2026-0001")), StatusAffected, "")
	wantStatus(t, eval(Evidence{Images: []Image{clean, affected}}, vid("CVE-2026-0001")), StatusAffected, "")

	var many []Finding
	for i := range 12 {
		many = append(many, Finding{ID: "CVE-2026-0001", Package: Package{Name: fmt.Sprint("p", i)}, Severity: SeverityLow})
	}
	other := Image{Digest: digB, Inventories: []Item[Inventory]{inv(lodash)}, Reports: []Item[Report]{rep(fresh(), many...)}}
	both := Evidence{Images: []Image{affected, other}}
	v := eval(both, vid("CVE-2026-0001"))
	if len(v.Packages) != maxPackages || v.Severity != SeverityHigh || v.FixedIn != "3.0.8" {
		t.Errorf("pooled verdict = %+v", v)
	}
	if got := addPackage([]Package{openssl}, openssl); len(got) != 1 {
		t.Errorf("duplicate package kept: %v", got)
	}
}

func TestEvaluateFixedRevisionNotFound(t *testing.T) {
	v := eval(one(Image{Inventories: []Item[Inventory]{inv(opensslF)}, Reports: []Item[Report]{rep(fresh())}}), vid("CVE-2026-0001"))
	wantStatus(t, v, StatusNotFound, "")
	if !v.LastScan.Equal(fresh()) || v.Scanner == "" {
		t.Errorf("notFound must say which scan: %+v", v)
	}
	wantStatus(t, eval(one(Image{Inventories: []Item[Inventory]{inv(opensslF)}}), pkgQ("openssl", "<3.0.8")), StatusNotFound, "")
	wantStatus(t, eval(one(Image{Inventories: []Item[Inventory]{inv(lodash)}}), pkgQ("openssl", "<3.0.8")), StatusNotFound, "")
}

func vexed(sts ...Statement) Evidence {
	return one(Image{Inventories: []Item[Inventory]{inv(lodash)}, Reports: []Item[Report]{rep(fresh(), cve2)}, VEX: []Item[VEX]{vexItem(sts...)}})
}

func TestVEXNotAffected(t *testing.T) {
	st := Statement{Vulnerability: "CVE-2026-0002", Products: []string{"pkg:oci/checkout@sha256%3Aaaaa"}, Status: VEXNotAffected, Justification: "vulnerable_code_not_in_execute_path"}
	v := eval(vexed(st), vid("GHSA-xxxx-yyyy-zzzz"))
	wantStatus(t, v, StatusNotAffected, "")
	if v.CoveredBy != CoveredByVEX || v.VEX == nil || v.VEX.Justification == "" {
		t.Errorf("VEX not cited: %+v", v)
	}
	// A statement naming the vulnerability by its alias covers the CVE query too.
	st.Vulnerability, st.Aliases = "GHSA-xxxx-yyyy-zzzz", nil
	wantStatus(t, eval(vexed(st), vid("CVE-2026-0002")), StatusNotAffected, "")
	// VEX applies to vulnerability queries only.
	wantStatus(t, eval(vexed(st), pkgQ("lodash", "<4.17.21")), StatusAffected, "")
}

func TestVEXFixedIsNotAffected(t *testing.T) {
	wantStatus(t, eval(vexed(Statement{Vulnerability: "CVE-2026-0002", Status: VEXFixed}), vid("CVE-2026-0002")), StatusNotAffected, "")
}

func TestUnderInvestigation(t *testing.T) {
	old := Statement{Vulnerability: "CVE-2026-0002", Status: VEXNotAffected, Timestamp: now.Add(-48 * time.Hour)}
	newer := Statement{Vulnerability: "CVE-2026-0002", Status: VEXUnderInvestigation, Timestamp: now.Add(-time.Hour)}
	wantStatus(t, eval(vexed(newer, old), vid("CVE-2026-0002")), StatusUnderInvestigation, "")
	wantStatus(t, eval(vexed(old, newer), vid("CVE-2026-0002")), StatusUnderInvestigation, "")
	v := eval(vexed(Statement{Vulnerability: "CVE-2026-0002", Status: VEXAffected}), vid("CVE-2026-0002"))
	wantStatus(t, v, StatusAffected, "")
	if v.VEX == nil || v.CoveredBy != "" {
		t.Errorf("affected VEX: %+v", v)
	}
	// A statement with no timestamp takes its document's time.
	e := vexed()
	e.Images[0].VEX = []Item[VEX]{
		{Verdict: Verified, Time: now.Add(-time.Hour), Value: VEX{Statements: []Statement{{Vulnerability: "CVE-2026-0002", Status: VEXFixed}}}},
		vexItem(old),
	}
	wantStatus(t, eval(e, vid("CVE-2026-0002")), StatusNotAffected, "")
}

func TestUntrustedVEXIgnored(t *testing.T) {
	e := vexed()
	e.Images[0].VEX = []Item[VEX]{unsigned(vexItem(Statement{Vulnerability: "CVE-2026-0002", Status: VEXNotAffected})),
		{Verdict: Verified, Err: "bad json"}}
	wantStatus(t, eval(e, vid("CVE-2026-0002")), StatusAffected, "")
}

func TestVEXForOtherDigestIgnored(t *testing.T) {
	for _, products := range [][]string{{"pkg:oci/checkout@sha256%3Abbbb"}, {"sha512:cccc", "pkg:npm/lodash"}} {
		wantStatus(t, eval(vexed(Statement{Vulnerability: "CVE-2026-0002", Products: products, Status: VEXNotAffected}), vid("CVE-2026-0002")), StatusAffected, "")
	}
	// An image whose digest is unknown is never named by a digest-scoped statement.
	if appliesTo(Statement{Products: []string{digA}}, "") {
		t.Error("digest-scoped statement applied to an unknown digest")
	}
}

func TestNoSbomIsUnknown(t *testing.T) {
	for _, e := range []Evidence{{}, one(Image{})} {
		wantStatus(t, eval(e, vid("CVE-2026-0001")), StatusUnknown, ReasonNoSbom)
		wantStatus(t, eval(e, pkgQ("openssl", "<3.0.8")), StatusUnknown, ReasonNoSbom)
	}
}

func TestSBOMWithoutScanIsNotScanned(t *testing.T) {
	wantStatus(t, eval(one(Image{Inventories: []Item[Inventory]{inv(openssl)}}), vid("CVE-2026-0001")), StatusUnknown, ReasonNotScanned)
}

func TestScanTooOld(t *testing.T) {
	e := one(Image{Inventories: []Item[Inventory]{inv(openssl)}, Reports: []Item[Report]{rep(now.Add(-200*time.Hour), cve1)}})
	v := eval(e, vid("CVE-2026-0001"))
	wantStatus(t, v, StatusUnknown, ReasonScanTooOld)
	if v.LastScan.IsZero() {
		t.Error("a stale scan keeps its time")
	}
	wantStatus(t, Evaluate(e, vid("CVE-2026-0001"), Options{Now: now, MaxScanAge: 300 * time.Hour}, nil), StatusAffected, "")
	// Newest trusted scan wins.
	e.Images[0].Reports = append(e.Images[0].Reports, rep(fresh()))
	wantStatus(t, eval(e, vid("CVE-2026-0001")), StatusNotFound, "")
}

func TestScanWithoutTimeIsTooOld(t *testing.T) {
	e := one(Image{Inventories: []Item[Inventory]{inv(openssl)}, Reports: []Item[Report]{rep(time.Time{})}})
	wantStatus(t, eval(e, vid("CVE-2026-0001")), StatusUnknown, ReasonScanTooOld)
	e.Images[0].Reports[0].Time = fresh()
	wantStatus(t, eval(e, vid("CVE-2026-0001")), StatusNotFound, "")
}

func TestUnsignedEvidenceNeverClears(t *testing.T) {
	cases := map[string]struct {
		img    Image
		e      *Evidence
		query  Query
		reason string
	}{
		"unsigned clean scan":   {img: Image{Inventories: []Item[Inventory]{inv(opensslF)}, Reports: []Item[Report]{unsigned(rep(fresh()))}}, query: vid("CVE-2026-0001"), reason: ReasonEvidenceUnsigned},
		"unsigned sbom":         {img: Image{Inventories: []Item[Inventory]{unsigned(inv(opensslF))}}, query: pkgQ("openssl", "<3.0.8"), reason: ReasonEvidenceUnsigned},
		"unsigned sbom no scan": {img: Image{Inventories: []Item[Inventory]{unsigned(inv(opensslF))}}, query: vid("CVE-2026-0001"), reason: ReasonEvidenceUnsigned},
		"unreadable scan":       {img: Image{Inventories: []Item[Inventory]{inv(opensslF)}, Reports: []Item[Report]{{Verdict: Verified, Err: "eof"}, unsigned(rep(fresh()))}}, query: vid("CVE-2026-0001"), reason: ReasonEvidenceUnreadable},
		"oversized scan":        {img: Image{Inventories: []Item[Inventory]{inv(opensslF)}, Reports: []Item[Report]{{Verdict: Verified, Err: ErrTooLarge.Error()}}}, query: vid("CVE-2026-0001"), reason: ReasonEvidenceUnreadable},
		"read error":            {e: &Evidence{Err: "registry: 503"}, query: pkgQ("openssl", "<3.0.8"), reason: ReasonEvidenceUnreadable},
	}
	for name, c := range cases {
		e := one(c.img)
		if c.e != nil {
			e = *c.e
		}
		if v := eval(e, c.query); v.Status != StatusUnknown || v.Reason != c.reason {
			t.Errorf("%s: %s/%s, want unknown/%s", name, v.Status, v.Reason, c.reason)
		}
	}
}

func TestBundleSBOMFallback(t *testing.T) {
	e := one(Image{Inventories: []Item[Inventory]{unsigned(inv(lodash))}})
	e.Bundle = []Item[Inventory]{inv(openssl)}
	wantStatus(t, eval(e, pkgQ("openssl", "<3.0.8")), StatusAffected, "")
	e.Bundle = []Item[Inventory]{unsigned(inv(openssl))}
	wantStatus(t, eval(e, pkgQ("openssl", "<3.0.8")), StatusUnknown, ReasonEvidenceUnsigned)
	wantStatus(t, eval(Evidence{Bundle: []Item[Inventory]{inv(openssl)}}, pkgQ("openssl", "<3.0.8")), StatusAffected, "")
}

func TestNoImageIsNotFound(t *testing.T) {
	wantStatus(t, eval(Evidence{NoImage: true}, vid("CVE-2026-0001")), StatusNotFound, "")
	wantStatus(t, eval(Evidence{NoImage: true}, pkgQ("openssl", "<3.0.8")), StatusNotFound, "")
}

func TestVersionUnreadable(t *testing.T) {
	deb := Package{Name: "libssl", Version: "1.1.1n-0+deb11u4", PURL: "pkg:deb/debian/libssl@1.1.1n-0+deb11u4"}
	e := one(Image{Inventories: []Item[Inventory]{inv(deb)}})
	wantStatus(t, eval(e, pkgQ("libssl", "<2")), StatusUnknown, ReasonVersionUnreadable)
	wantStatus(t, eval(e, Query{Kind: KindPackage, Name: "libssl", Exact: "1.1.1n-0+deb11u4"}), StatusAffected, "")
	wantStatus(t, eval(e, Query{Kind: KindPackage, PURL: "pkg:deb/debian/libssl", Exact: "1.1.1n-0+deb11u4"}), StatusAffected, "")
	wantStatus(t, eval(e, Query{Kind: KindPackage, Name: "libssl", Exact: "1.1.1n-0+deb11u5"}), StatusNotFound, "")
	// An exact range semver can read still matches by range.
	wantStatus(t, eval(one(Image{Inventories: []Item[Inventory]{inv(openssl)}}), pkgQ("openssl", "=v3.0.7")), StatusAffected, "")
}

func TestSbomTooLarge(t *testing.T) {
	e := one(Image{Inventories: []Item[Inventory]{{Verdict: Verified, Err: ErrTooLarge.Error()}, unsigned(inv(openssl))}})
	wantStatus(t, eval(e, pkgQ("openssl", "<3.0.8")), StatusUnknown, ReasonSbomTooLarge)
}

func TestSummaryCounts(t *testing.T) {
	findings := []Finding{
		cve1, cve2,
		{ID: "CVE-2026-0003", Severity: SeverityMedium},
		{ID: "CVE-2026-0004", Severity: SeverityLow},
		{ID: "CVE-2026-0005", Severity: SeverityUnknown},
		{ID: "CVE-2026-0006", Severity: SeverityHigh}, // cleared by VEX
		{ID: "CVE-2026-0007", Severity: SeverityHigh}, // accepted
		{ID: "CVE-2026-0003", Package: lodash, Severity: SeverityMedium},
	}
	a := Image{Digest: digA, Inventories: []Item[Inventory]{inv(openssl, lodash)}, Reports: []Item[Report]{rep(fresh(), findings...)},
		VEX: []Item[VEX]{vexItem(
			Statement{Vulnerability: "CVE-2026-0006", Status: VEXNotAffected},
			Statement{Vulnerability: "CVE-2026-0008", Status: VEXUnderInvestigation},
			Statement{Vulnerability: "CVE-2026-0009", Status: VEXAffected},
			Statement{Vulnerability: "CVE-2026-0010", Status: VEXFixed},
		), unsigned(vexItem())}}
	b := Image{Digest: digB, Inventories: []Item[Inventory]{inv(opensslF)}, Reports: []Item[Report]{rep(now.Add(-2*time.Hour), cve1, Finding{ID: "CVE-2026-0006", Severity: SeverityHigh})}}
	ex := []Exception{{ID: "CVE-2026-0007", Until: now.Add(time.Hour), Signer: "alice"}}
	got := Summarize(Evidence{Images: []Image{a, b}, Bundle: []Item[Inventory]{unsigned(inv())}}, opts, ex)
	want := Summary{
		Packages: 3, SBOMFormat: FormatSPDX,
		Open:       Counts{Critical: 1, High: 2, Medium: 1, Low: 1, Unknown: 1},
		VEX:        VEXCounts{NotAffected: 1, UnderInvestigation: 1, Affected: 1, Fixed: 1},
		Exceptions: 1, LastScan: now.Add(-2 * time.Hour), Scanner: "grype 0.84.0",
		Status: SecurityScanned, Untrusted: 2,
		// the open ones, most severe first (unknown just below critical), as the first image that reports each names it
		Findings: []OpenFinding{{ID: "CVE-2026-0002", Package: "lodash", Version: "4.17.20", Severity: SeverityCritical, FixedIn: "4.17.21"}, {ID: "CVE-2026-0005", Severity: SeverityUnknown},
			{ID: "CVE-2026-0001", Package: "openssl", Version: "3.0.7", Severity: SeverityHigh, FixedIn: "3.0.8"}, {ID: "CVE-2026-0006", Severity: SeverityHigh}, {ID: "CVE-2026-0003", Severity: SeverityMedium}, {ID: "CVE-2026-0004", Severity: SeverityLow}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	// an SBOM attached to the image names where it is; the bundle's own sbom/ file names nothing
	attached := inv(openssl)
	attached.Digest = "sha256:5b0m"
	if s := Summarize(one(Image{Repository: "ghcr.io/acme/pay", Inventories: []Item[Inventory]{attached}}), opts, nil); s.SBOMRef != "oci://ghcr.io/acme/pay@sha256:5b0m" {
		t.Errorf("attached SBOM ref = %q", s.SBOMRef)
	}
	if s := Summarize(one(Image{Inventories: []Item[Inventory]{inv(openssl)}}), opts, nil); s.Status != SecurityUnknown || s.Reason != ReasonNotScanned || s.Packages != 1 {
		t.Errorf("unscanned summary = %+v", s)
	}
	if s := Summarize(Evidence{NoImage: true}, opts, nil); s.Status != SecurityScanned {
		t.Errorf("no image summary = %+v", s)
	}
	if s := Summarize(Evidence{Err: "eof"}, opts, nil); s.Status != SecurityUnknown || s.Reason != ReasonEvidenceUnreadable {
		t.Errorf("unreadable summary = %+v", s)
	}
	// OpenFindings names what Summarize counts open, each once.
	open := OpenFindings(Evidence{Images: []Image{a, b}}, opts, ex)
	if len(open) != len(want.Findings) {
		t.Errorf("open findings = %+v", open)
	}
	if OpenFindings(Evidence{NoImage: true}, opts, nil) != nil || OpenFindings(one(Image{Inventories: []Item[Inventory]{inv(openssl)}}), opts, nil) != nil {
		t.Error("no image or no scan has open findings")
	}
	// Findings are bounded; every one still counts.
	var many []Finding
	for i := range MaxSummaryFindings + 1 {
		many = append(many, Finding{ID: fmt.Sprintf("CVE-2026-%04d", i), Severity: SeverityLow})
	}
	if s := Summarize(one(gateImage(many...)), opts, nil); len(s.Findings) != MaxSummaryFindings || s.Open.Low != MaxSummaryFindings+1 {
		t.Errorf("bounded summary: %d findings, %d low", len(s.Findings), s.Open.Low)
	}
}

func gateImage(fs ...Finding) Image {
	return Image{Digest: digA, Inventories: []Item[Inventory]{inv(openssl)}, Reports: []Item[Report]{rep(fresh(), fs...)}}
}

func TestDecidePass(t *testing.T) {
	d := Decide(one(gateImage(Finding{ID: "CVE-2026-0004", Severity: SeverityLow})), SeverityHigh, opts, nil)
	if d.Result != ResultPass || d.Code != "" || !strings.Contains(d.Message, "high") || !d.ScannedAt.Equal(fresh()) {
		t.Errorf("decision = %+v", d)
	}
	// A pass rests on its oldest scan.
	older := gateImage()
	older.Digest, older.Reports = digB, []Item[Report]{rep(fresh().Add(-time.Hour))}
	if d := Decide(Evidence{Images: []Image{gateImage(), older, gateImage()}}, SeverityHigh, opts, nil); !d.ScannedAt.Equal(fresh().Add(-time.Hour)) {
		t.Errorf("oldest scan = %+v", d)
	}
	if d := Decide(Evidence{NoImage: true}, SeverityLow, opts, nil); d.Result != ResultPass {
		t.Errorf("no image = %+v", d)
	}
}

func TestDecideFailNamesIDs(t *testing.T) {
	var fs []Finding
	for i := range 20 {
		fs = append(fs, Finding{ID: fmt.Sprintf("CVE-2026-%04d", 100-i), Severity: SeverityCritical})
	}
	fs = append(fs, fs[0])
	d := Decide(one(gateImage(fs...)), SeverityHigh, opts, nil)
	if d.Result != ResultFail || d.Code != CodeVulnerabilityBlocksPromotion || len(d.IDs) != MaxGateIDs || d.IDs[0] != "CVE-2026-0081" || !strings.HasPrefix(d.Message, "20 ") {
		t.Errorf("decision = %+v", d)
	}
	// A VEX clearing it lets it through.
	e := one(gateImage(cve2))
	e.Images[0].VEX = []Item[VEX]{vexItem(Statement{Vulnerability: "GHSA-xxxx-yyyy-zzzz", Status: VEXNotAffected})}
	if d := Decide(e, SeverityLow, opts, nil); d.Result != ResultPass {
		t.Errorf("VEX-cleared = %+v", d)
	}
}

func TestDecideExceptionCovers(t *testing.T) {
	e := one(gateImage(cve1))
	if d := Decide(e, SeverityHigh, opts, []Exception{{ID: "CVE-2026-0001", Until: now.Add(24 * time.Hour), Signer: "alice"}}); d.Result != ResultPass || !strings.HasPrefix(d.Message, "passes by exception: ") || !strings.Contains(d.Message, "CVE-2026-0001") {
		t.Errorf("signed exception = %+v", d)
	}
	if d := Decide(e, SeverityHigh, opts, []Exception{{ID: "CVE-2026-0001", Until: now.Add(24 * time.Hour)}}); d.Result != ResultFail {
		t.Errorf("draft exception covered: %+v", d)
	}
	v := eval(e, vid("CVE-2026-0001"), Exception{ID: "cve-2026-0001", Until: now.Add(time.Hour), Signer: "alice", Reason: "r"})
	if v.Status != StatusAffected || v.CoveredBy != CoveredByException || v.Exception == nil || v.Exception.Signer != "alice" || v.Exception.Reason != "r" {
		t.Errorf("excepted verdict = %+v", v)
	}
}

func TestExpiredExceptionCoversNothing(t *testing.T) {
	e := one(gateImage(cve1))
	ex := []Exception{{ID: "CVE-2026-0001", Until: now, Signer: "alice"}}
	if d := Decide(e, SeverityHigh, opts, ex); d.Result != ResultFail {
		t.Errorf("expired exception covered: %+v", d)
	}
	if v := Evaluate(e, vid("CVE-2026-0001"), opts, ex); v.CoveredBy != "" {
		t.Errorf("expired exception cited: %+v", v)
	}
}

func TestUnknownSeverityMeetsEveryThreshold(t *testing.T) {
	for _, min := range []Severity{SeverityCritical, SeverityHigh, SeverityMedium, SeverityLow} {
		if !SeverityUnknown.AtLeast(min) {
			t.Errorf("unknown below %s", min)
		}
		if d := Decide(one(gateImage(Finding{ID: "CVE-2026-0005", Severity: SeverityUnknown})), min, opts, nil); d.Result != ResultFail {
			t.Errorf("unknown severity passed %s: %+v", min, d)
		}
	}
	if SeverityLow.AtLeast(SeverityMedium) || !SeverityCritical.AtLeast(SeverityHigh) {
		t.Error("band order")
	}
	if maxSeverity(SeverityCritical, SeverityUnknown) != SeverityCritical || maxSeverity(SeverityHigh, SeverityUnknown) != SeverityUnknown {
		t.Error("display order")
	}
}

func TestGateFailBeatsUnknown(t *testing.T) {
	noSbom := Image{Digest: digB}
	if d := Decide(Evidence{Images: []Image{noSbom, gateImage(cve1)}}, SeverityHigh, opts, nil); d.Result != ResultFail {
		t.Errorf("fail lost to unknown: %+v", d)
	}
	stale := gateImage(cve1)
	stale.Reports = []Item[Report]{rep(now.Add(-1000*time.Hour), cve1)}
	if d := Decide(one(stale), SeverityHigh, opts, nil); d.Result != ResultFail {
		t.Errorf("a stale trusted finding still fails: %+v", d)
	}
	e := one(gateImage(cve1))
	e.Err = "partial read"
	if d := Decide(e, SeverityHigh, opts, nil); d.Result != ResultFail {
		t.Errorf("fail lost to a read error: %+v", d)
	}
}

func TestDecideEachUnknownReason(t *testing.T) {
	freshScan := []Item[Report]{rep(fresh())}
	cases := map[string]struct {
		e      Evidence
		code   string
		reason string
	}{
		"no sbom":         {one(Image{}), CodeVulnerabilityUnknown, ReasonNoSbom},
		"no images":       {Evidence{}, CodeVulnerabilityUnknown, ReasonNoSbom},
		"not scanned":     {one(Image{Inventories: []Item[Inventory]{inv(openssl)}}), CodeVulnerabilityUnknown, ReasonNotScanned},
		"scan, no sbom":   {one(Image{Reports: freshScan}), CodeVulnerabilityUnknown, ReasonNoSbom},
		"stale":           {one(Image{Inventories: []Item[Inventory]{inv(openssl)}, Reports: []Item[Report]{rep(now.Add(-169 * time.Hour))}}), CodeScanTooOld, ReasonScanTooOld},
		"unsigned scan":   {one(Image{Inventories: []Item[Inventory]{inv(openssl)}, Reports: []Item[Report]{unsigned(rep(fresh()))}}), CodeEvidenceUnsigned, ReasonEvidenceUnsigned},
		"unsigned sbom":   {one(Image{Inventories: []Item[Inventory]{unsigned(inv(openssl))}, Reports: freshScan}), CodeEvidenceUnsigned, ReasonEvidenceUnsigned},
		"read error":      {Evidence{Err: "503"}, CodeVulnerabilityUnknown, ReasonEvidenceUnreadable},
		"unreadable scan": {one(Image{Inventories: []Item[Inventory]{inv(openssl)}, Reports: []Item[Report]{{Err: "eof"}}}), CodeVulnerabilityUnknown, ReasonEvidenceUnreadable},
	}
	for name, c := range cases {
		d := Decide(c.e, SeverityHigh, opts, nil)
		if d.Result != ResultUnknown || d.Code != c.code || d.Reason != c.reason || d.Message == "" {
			t.Errorf("%s: %+v, want %s/%s", name, d, c.code, c.reason)
		}
	}
}

func TestDurationText(t *testing.T) {
	for d, want := range map[time.Duration]string{168 * time.Hour: "168h", 90 * time.Minute: "1h30m", 45 * time.Second: "45s", 5 * time.Minute: "5m"} {
		if got := DurationText(d); got != want {
			t.Errorf("%v: %q, want %q", d, got, want)
		}
	}
}
