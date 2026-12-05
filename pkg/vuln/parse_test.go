package vuln

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/sbom"
)

func fixture(t testing.TB, rel string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", rel))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustReport(t *testing.T, rel string, want Format) *Report {
	t.Helper()
	v, f, err := Parse(fixture(t, rel))
	if err != nil || f != want {
		t.Fatalf("Parse(%s) = %v, %v", rel, f, err)
	}
	return v.(*Report)
}

func mustVEX(t *testing.T, rel string, want Format) *VEX {
	t.Helper()
	v, f, err := Parse(fixture(t, rel))
	if err != nil || f != want {
		t.Fatalf("Parse(%s) = %v, %v", rel, f, err)
	}
	return v.(*VEX)
}

func ts(s string) time.Time { return parseTime(s) }

func TestParseDetectsEveryFormat(t *testing.T) {
	for rel, want := range map[string]Format{
		"osv/GHSA-xxxx-yyyy-zzzz.json":      FormatOSV,
		"osv-scanner/results.json":          FormatOSVScanner,
		"trivy/report.json":                 FormatTrivy,
		"grype/report.json":                 FormatGrype,
		"sarif/trivy.sarif":                 FormatSARIF,
		"openvex/payments.openvex.json":     FormatOpenVEX,
		"cdx-vex/payments.vex.cdx.json":     FormatCycloneDXVEX,
		"spdx/payments.spdx.json":           FormatSPDX,
		"cdx/payments.cdx.json":             FormatCycloneDX,
		"hostile/cdx-sbom-empty-vulns.json": FormatCycloneDX,
	} {
		v, f, err := Parse(fixture(t, rel))
		if err != nil || f != want || v == nil {
			t.Errorf("Parse(%s) = %T, %q, %v; want %q", rel, v, f, err, want)
		}
	}
}

func TestParseRefusesUnknownDocuments(t *testing.T) {
	for _, body := range []string{`not json`, `[1]`, `{"foo":1}`, `{"descriptor":{"name":"other"},"matches":[]}`} {
		if _, _, err := Parse([]byte(body)); !errors.Is(err, ErrUnknownFormat) {
			t.Errorf("Parse(%q) err = %v, want ErrUnknownFormat", body, err)
		}
	}
	if _, _, err := Parse(fixture(t, "hostile/deep.json")); !errors.Is(err, ErrUnknownFormat) {
		t.Errorf("deep nesting err = %v", err)
	}
}

func TestTrivyFindings(t *testing.T) {
	r := mustReport(t, "trivy/report.json", FormatTrivy)
	want := &Report{Format: FormatTrivy, Scanner: "trivy 0.58.1", ScannedAt: ts("2026-11-20T10:00:00.123456Z"), Findings: []Finding{
		{ID: "CVE-2026-0001", Package: Package{Name: "openssl", Version: "3.0.7", PURL: "pkg:deb/debian/openssl@3.0.7?distro=debian-12.8", Ecosystem: "debian"}, Severity: SeverityHigh, FixedIn: "3.0.8"},
		{ID: "DLA-0000-1", Package: Package{Name: "zlib", Version: "1.2.13", Ecosystem: "debian"}, Severity: SeverityUnknown},
		{ID: "CVE-2026-0002", Aliases: []string{"GHSA-xxxx-yyyy-zzzz"}, Package: Package{Name: "lodash", Version: "4.17.20", PURL: "pkg:npm/lodash@4.17.20", Ecosystem: "npm"}, Severity: SeverityCritical, FixedIn: "4.17.21"},
	}}
	if !reflect.DeepEqual(r, want) {
		t.Errorf("got  %+v\nwant %+v", r, want)
	}
}

func TestGrypeFindings(t *testing.T) {
	r := mustReport(t, "grype/report.json", FormatGrype)
	want := &Report{Format: FormatGrype, Scanner: "grype 0.84.0", ScannedAt: ts("2026-11-20T10:00:00Z"), Findings: []Finding{
		{ID: "CVE-2026-0001", Package: Package{Name: "openssl", Version: "3.0.7", PURL: "pkg:deb/debian/openssl@3.0.7", Ecosystem: "deb"}, Severity: SeverityHigh, FixedIn: "3.0.8"},
		{ID: "CVE-2026-0002", Aliases: []string{"GHSA-xxxx-yyyy-zzzz"}, Package: Package{Name: "lodash", Version: "4.17.20", PURL: "pkg:npm/lodash@4.17.20", Ecosystem: "npm"}, Severity: SeverityCritical, FixedIn: "4.17.21"},
		{ID: "CVE-2026-0003", Package: Package{Name: "zlib", Version: "1.2.13", Ecosystem: "deb"}, Severity: SeverityLow},
	}}
	if !reflect.DeepEqual(r, want) {
		t.Errorf("got  %+v\nwant %+v", r, want)
	}
}

func TestSARIFSecuritySeverityBands(t *testing.T) {
	r := mustReport(t, "sarif/trivy.sarif", FormatSARIF)
	if r.Scanner != "Trivy 0.58.1" || !r.ScannedAt.Equal(ts("2026-11-20T10:00:00Z")) {
		t.Errorf("scanner/time: %q %v", r.Scanner, r.ScannedAt)
	}
	want := []Finding{
		{ID: "CVE-2026-0001", Package: Package{Name: "openssl", Version: "3.0.7"}, Severity: SeverityHigh, FixedIn: "3.0.8"},
		{ID: "GHSA-xxxx-yyyy-zzzz", Package: Package{Name: "lodash", Version: "4.17.20"}, Severity: SeverityCritical, FixedIn: "4.17.21"},
		{ID: "CVE-2026-0004", Package: Package{Name: "zlib", Version: "1.2.13"}, Severity: SeverityMedium},
		{ID: "CVE-2026-0005", Package: Package{Name: "busybox", Version: "1.36.1"}, Severity: SeverityUnknown},
	}
	if !reflect.DeepEqual(r.Findings, want) {
		t.Errorf("got  %+v\nwant %+v", r.Findings, want)
	}
	for score, sev := range map[string]Severity{`9`: SeverityCritical, `"7.0"`: SeverityHigh, `4`: SeverityMedium, `0.1`: SeverityLow, `0`: SeverityUnknown} {
		if got := sarifSeverity(sarifProps{SecuritySeverity: []byte(score)}, sarifProps{}, "error"); got != sev {
			t.Errorf("security-severity %s = %s, want %s", score, got, sev)
		}
	}
}

func TestSARIFLevelFallback(t *testing.T) {
	for level, sev := range map[string]Severity{"error": SeverityHigh, "warning": SeverityMedium, "note": SeverityLow, "none": SeverityUnknown, "": SeverityUnknown} {
		if got := sarifSeverity(sarifProps{}, sarifProps{SecuritySeverity: []byte(`"n/a"`)}, level); got != sev {
			t.Errorf("level %q = %s, want %s", level, got, sev)
		}
	}
	// Two runs: the first tool and the first timestamp win.
	body := `{"version":"2.1.0","runs":[
		{"tool":{"driver":{"name":"a"}},"invocations":[{"endTimeUtc":"bad"},{"endTimeUtc":"2026-01-01T00:00:00Z"}],"results":[{"ruleId":"X","message":{"text":"no colon here"}}]},
		{"tool":{"driver":{"name":"b"}},"invocations":[{"endTimeUtc":"2026-02-01T00:00:00Z"}]}]}`
	v, _, err := Parse([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	r := v.(*Report)
	if r.Scanner != "a" || !r.ScannedAt.Equal(ts("2026-01-01T00:00:00Z")) || r.Findings[0].Package.Name != "" {
		t.Errorf("got %+v", r)
	}
}

func TestOSVRecord(t *testing.T) {
	r := mustReport(t, "osv/GHSA-xxxx-yyyy-zzzz.json", FormatOSV)
	want := &Report{Format: FormatOSV, Scanner: "osv", Findings: []Finding{
		{ID: "CVE-2026-0002", Aliases: []string{"GHSA-xxxx-yyyy-zzzz"}, Package: Package{Name: "lodash", PURL: "pkg:npm/lodash", Ecosystem: "npm"}, Severity: SeverityCritical, FixedIn: "4.17.21"},
	}}
	if !reflect.DeepEqual(r, want) {
		t.Errorf("got  %+v\nwant %+v", r, want)
	}
	if r.ScannedAt.IsZero() != true {
		t.Error("an advisory has no scan time")
	}
}

func TestOSVScannerMaxSeverity(t *testing.T) {
	r := mustReport(t, "osv-scanner/results.json", FormatOSVScanner)
	want := []Finding{
		{ID: "CVE-2026-0002", Aliases: []string{"GHSA-xxxx-yyyy-zzzz"}, Package: Package{Name: "lodash", Version: "4.17.20", Ecosystem: "npm"}, Severity: SeverityCritical, FixedIn: "4.17.21"},
		{ID: "GHSA-aaaa-bbbb-cccc", Package: Package{Name: "lodash", Version: "4.17.20", Ecosystem: "npm"}, Severity: SeverityUnknown},
	}
	if r.Scanner != "osv-scanner" || !reflect.DeepEqual(r.Findings, want) {
		t.Errorf("got  %+v\nwant %+v", r.Findings, want)
	}
	// A group with no readable max_severity is unknown; an affected range
	// with no fixed event leaves FixedIn empty.
	body := `{"results":[{"packages":[{"package":{"name":"p"},"vulnerabilities":[{"id":"OSV-1","affected":[{"ranges":[{"events":[{"introduced":"0"}]}]}]}],"groups":[{"ids":["OSV-1"]}]}]}]}`
	v, _, err := Parse([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if f := v.(*Report).Findings[0]; f.Severity != SeverityUnknown || f.FixedIn != "" {
		t.Errorf("got %+v", f)
	}
}

func TestOpenVEXStatements(t *testing.T) {
	v := mustVEX(t, "openvex/payments.openvex.json", FormatOpenVEX)
	product := "pkg:oci/payments@sha256%3A1111111111111111111111111111111111111111111111111111111111111111"
	want := &VEX{Format: FormatOpenVEX, Statements: []Statement{
		{Vulnerability: "CVE-2026-0001", Aliases: []string{"DSA-0000-1"}, Products: []string{product}, Status: VEXNotAffected, Justification: "vulnerable_code_not_in_execute_path", Timestamp: ts("2026-11-21T09:00:00Z")},
		{Vulnerability: "CVE-2026-0002", Products: []string{product}, Status: VEXUnderInvestigation, Timestamp: ts("2026-11-22T09:00:00Z")},
	}}
	if !reflect.DeepEqual(v, want) {
		t.Errorf("got  %+v\nwant %+v", v, want)
	}
	// A vulnerability named by @id only; a product object with no @id is dropped.
	body := `{"@context":"https://openvex.dev/ns","statements":[{"vulnerability":{"@id":"CVE-2026-0007"},"products":[{"name":"x"}],"status":"fixed"}]}`
	got, _, err := Parse([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if s := got.(*VEX).Statements[0]; s.Vulnerability != "CVE-2026-0007" || s.Products != nil || s.Status != VEXFixed {
		t.Errorf("got %+v", s)
	}
	if _, _, err := Parse(fixture(t, "hostile/openvex-no-vuln.json")); !errors.Is(err, errNoVulnerability) {
		t.Errorf("no vulnerability err = %v", err)
	}
}

func TestCycloneDXVEXAnalysis(t *testing.T) {
	v := mustVEX(t, "cdx-vex/payments.vex.cdx.json", FormatCycloneDXVEX)
	want := &VEX{Format: FormatCycloneDXVEX, Statements: []Statement{
		{Vulnerability: "CVE-2026-0001", Aliases: []string{"DSA-0000-1"}, Products: []string{"urn:cdx:payments/1#pkg:deb/debian/openssl@3.0.7"}, Status: VEXNotAffected, Justification: "code_not_reachable", Timestamp: ts("2026-11-21T09:00:00Z")},
		{Vulnerability: "CVE-2026-0002", Products: []string{"pkg:npm/lodash@4.17.20"}, Status: VEXFixed, Timestamp: ts("2026-11-22T09:00:00Z")},
		{Vulnerability: "CVE-2026-0003", Status: VEXUnderInvestigation, Timestamp: ts("2026-11-21T09:00:00Z")},
		{Vulnerability: "CVE-2026-0004", Status: VEXAffected, Timestamp: ts("2026-11-21T09:00:00Z")},
	}}
	if !reflect.DeepEqual(v, want) {
		t.Errorf("got  %+v\nwant %+v", v, want)
	}
	body := `{"bomFormat":"CycloneDX","vulnerabilities":[{"analysis":{"state":"not_affected"}}]}`
	if _, _, err := Parse([]byte(body)); !errors.Is(err, errNoVulnerability) {
		t.Errorf("no id err = %v", err)
	}
}

// TestCycloneDXSBOMIsNotVEX pins that a CycloneDX SBOM carrying
// vulnerabilities with no analysis never reads as VEX: it states nothing.
func TestCycloneDXSBOMIsNotVEX(t *testing.T) {
	v, f, err := Parse(fixture(t, "hostile/cdx-sbom-empty-vulns.json"))
	if err != nil || f != FormatCycloneDX {
		t.Fatalf("got %q %v", f, err)
	}
	if _, ok := v.(*Inventory); !ok {
		t.Errorf("got %T, want *Inventory", v)
	}
}

func TestSBOMInventories(t *testing.T) {
	// each inventory carries the specification version its document declares
	for rel, fv := range map[string][2]string{"spdx/payments.spdx.json": {string(FormatSPDX), "2.3"}, "cdx/payments.cdx.json": {string(FormatCycloneDX), "1.5"}} {
		v, _, err := Parse(fixture(t, rel))
		if err != nil {
			t.Fatal(err)
		}
		want := &Inventory{Format: Format(fv[0]), Version: fv[1], Packages: []Package{
			{Name: "openssl", Version: "3.0.7", PURL: "pkg:deb/debian/openssl@3.0.7", Ecosystem: "deb"},
			{Name: "lodash", Version: "4.17.20", PURL: "pkg:npm/lodash@4.17.20", Ecosystem: "npm"},
		}}
		if !reflect.DeepEqual(v, want) {
			t.Errorf("%s: got %+v", rel, v)
		}
	}
	inv, err := InventoryOf(&sbom.Document{Format: "spdx", Packages: []sbom.Package{{Name: "x", PURL: "npm/x"}}})
	if err != nil || inv.Packages[0].Ecosystem != "" {
		t.Errorf("a locator without pkg: has no ecosystem: %+v %v", inv, err)
	}
}

func TestCVEPickedFromAliases(t *testing.T) {
	for _, tc := range []struct {
		id      string
		aliases []string
		wantID  string
		want    []string
	}{
		{"GHSA-1", []string{"cve-2026-1", "GHSA-1", ""}, "cve-2026-1", []string{"GHSA-1"}},
		{"CVE-2026-1", []string{"CVE-2026-2"}, "CVE-2026-1", []string{"CVE-2026-2"}},
		{"DLA-1", nil, "DLA-1", nil},
	} {
		id, rest := pickID(tc.id, tc.aliases)
		if id != tc.wantID || !reflect.DeepEqual(rest, tc.want) {
			t.Errorf("pickID(%q, %v) = %q, %v", tc.id, tc.aliases, id, rest)
		}
	}
}

func TestUnknownSeverity(t *testing.T) {
	for name, want := range map[string]Severity{"CRITICAL": SeverityCritical, "High": SeverityHigh, "moderate": SeverityMedium, "MEDIUM": SeverityMedium, "low": SeverityLow, "Negligible": SeverityLow, "UNKNOWN": SeverityUnknown, "": SeverityUnknown, "urgent": SeverityUnknown} {
		if got := severityByName(name); got != want {
			t.Errorf("severityByName(%q) = %s, want %s", name, got, want)
		}
	}
	if _, ok := score([]byte(`null`)); ok {
		t.Error("null is no score")
	}
}

// docFor writes a document of one format carrying n findings, statements or
// packages, so every bound is tested against its own format.
func docFor(format Format, n int) string {
	var b strings.Builder
	item := map[Format]string{
		FormatTrivy:        `{"VulnerabilityID":"CVE-%d"}`,
		FormatGrype:        `{"vulnerability":{"id":"CVE-%d"}}`,
		FormatSARIF:        `{"ruleId":"CVE-%d"}`,
		FormatOSV:          `{"package":{"name":"p%d"}}`,
		FormatOSVScanner:   `{"id":"CVE-%d"}`,
		FormatOpenVEX:      `{"vulnerability":"CVE-%d","status":"fixed"}`,
		FormatCycloneDXVEX: `{"id":"CVE-%d","analysis":{"state":"resolved"}}`,
		FormatSPDX:         `{"name":"p%d"}`,
	}[format]
	for i := range n {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, item, i)
	}
	list := b.String()
	return map[Format]string{
		FormatTrivy:        `{"SchemaVersion":2,"Results":[{"Vulnerabilities":[` + list + `]}]}`,
		FormatGrype:        `{"descriptor":{"name":"grype"},"matches":[` + list + `]}`,
		FormatSARIF:        `{"version":"2.1.0","runs":[{"results":[` + list + `]}]}`,
		FormatOSV:          `{"id":"GHSA-1","affected":[` + list + `]}`,
		FormatOSVScanner:   `{"results":[{"packages":[{"vulnerabilities":[` + list + `]}]}]}`,
		FormatOpenVEX:      `{"@context":"https://openvex.dev/ns/v0.2.0","statements":[` + list + `]}`,
		FormatCycloneDXVEX: `{"bomFormat":"CycloneDX","vulnerabilities":[` + list + `]}`,
		FormatSPDX:         `{"spdxVersion":"SPDX-2.3","packages":[` + list + `]}`,
	}[format]
}

func TestParserBounds(t *testing.T) {
	for format, bound := range map[Format]int{
		FormatTrivy: MaxFindings, FormatGrype: MaxFindings, FormatSARIF: MaxFindings, FormatOSV: MaxFindings, FormatOSVScanner: MaxFindings,
		FormatOpenVEX: MaxStatements, FormatCycloneDXVEX: MaxStatements, FormatSPDX: MaxPackages,
	} {
		if _, f, err := Parse([]byte(docFor(format, bound))); err != nil || f != format {
			t.Errorf("%s at its bound: %q %v", format, f, err)
		}
		v, f, err := Parse([]byte(docFor(format, bound+1)))
		if !errors.Is(err, ErrTooLarge) || v != nil || f != format {
			t.Errorf("%s over its bound: %T %q %v", format, v, f, err)
		}
	}
	big := make([]byte, MaxBodyBytes+1)
	if _, _, err := Parse(big); !errors.Is(err, ErrTooLarge) {
		t.Errorf("body over bound: %v", err)
	}
}

// TestParserWrongTypes pins that every parser refuses a document whose
// fields have the wrong JSON types, rather than reading part of it.
func TestParserWrongTypes(t *testing.T) {
	for _, body := range []string{
		`{"@context":"https://openvex.dev/ns","statements":"x"}`,
		`{"bomFormat":"CycloneDX","vulnerabilities":[{"id":1,"analysis":{}}]}`,
		`{"bomFormat":"CycloneDX","components":"x"}`,
		`{"spdxVersion":"SPDX-2.3","packages":"x"}`,
		`{"version":"2.1.0","runs":"x"}`,
		string(fixture(t, "hostile/wrong-types.json")),
		`{"descriptor":{"name":"grype"},"matches":"x"}`,
		`{"results":"x"}`,
		`{"id":"X","affected":"x"}`,
	} {
		if v, f, err := Parse([]byte(body)); err == nil || v != nil || f == "" {
			t.Errorf("Parse(%s) = %T %q %v", body, v, f, err)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, dir := range []string{"osv", "osv-scanner", "trivy", "grype", "sarif", "openvex", "cdx-vex", "spdx", "cdx", "hostile"} {
		entries, err := os.ReadDir(filepath.Join("testdata", dir))
		if err != nil {
			f.Fatal(err)
		}
		for _, e := range entries {
			f.Add(fixture(f, filepath.Join(dir, e.Name())))
		}
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		v, _, err := Parse(body)
		if (err == nil) == (v == nil) {
			t.Fatalf("value %T and error %v disagree", v, err)
		}
	})
}
