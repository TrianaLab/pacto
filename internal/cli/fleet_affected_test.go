package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/detect"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/vuln"
)

var affectedNow = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

// affectedFleet: pay 1.0.0 carries openssl 3.0.7 (CVE-2026-0001, high,
// fixed in 3.0.8) and runs in prod and prod-eu; pay 1.1.0 is scanned clean
// and runs in staging; ledger has no SBOM; web depends on pay.
func affectedFleet(t *testing.T) *fleet.Query {
	t.Helper()
	ssl := vuln.Package{Name: "openssl", Version: "3.0.7", PURL: "pkg:deb/debian/openssl@3.0.7"}
	image := func(digest string, findings ...vuln.Finding) *vuln.Evidence {
		return &vuln.Evidence{Images: []vuln.Image{{
			Repository: "ghcr.io/acme/pay", Digest: digest,
			Inventories: []vuln.Item[vuln.Inventory]{{Digest: digest + "-sbom", Verdict: vuln.Verified, Value: vuln.Inventory{Format: vuln.FormatSPDX, Packages: []vuln.Package{ssl}}}},
			Reports:     []vuln.Item[vuln.Report]{{Digest: digest + "-scan", Verdict: vuln.Verified, Value: vuln.Report{Format: vuln.FormatGrype, Scanner: "grype 0.84.0", ScannedAt: affectedNow.Add(-time.Hour), Findings: findings}}},
		}}}
	}
	rev := func(name, version, team, digest string, deps ...string) fleet.RawRevision {
		c := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: name, Version: version, Owner: contract.Owner{Team: team}}}
		for _, d := range deps {
			c.Dependencies = append(c.Dependencies, contract.Dependency{Name: d, Required: true})
		}
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Domain: "ghcr.io/acme", RequestedRef: "oci://ghcr.io/acme/" + name + ":" + version, Digest: digest}
	}
	pay100 := rev("pay", "1.0.0", "payments", "sha256:pay100")
	pay100.Evidence = image("sha256:img100", vuln.Finding{ID: "CVE-2026-0001", Package: ssl, Severity: vuln.SeverityHigh, FixedIn: "3.0.8"})
	pay110 := rev("pay", "1.1.0", "payments", "sha256:pay110")
	pay110.Evidence = image("sha256:img110")
	target := func(name, env, service, digest string) fleet.RawTarget {
		return fleet.RawTarget{Scope: env, Kind: fleet.SourceKindKubernetes, Name: name, Service: service, Domain: "ghcr.io/acme",
			Labels: map[string]string{fleet.TargetEnvironmentLabel: env}, Digest: digest}
	}
	src := fleet.NewMemorySource("oci", "oci", &fleet.Collection{
		Revisions: []fleet.RawRevision{pay100, pay110, rev("ledger", "1.0.0", "finance", "sha256:led100"), rev("web", "1.0.0", "frontend", "sha256:web100", "pay")},
		Targets: []fleet.RawTarget{
			target("pay", "prod", "pay", "sha256:pay100"), target("pay-eu", "prod-eu", "pay", "sha256:pay100"),
			target("pay-stg", "staging", "pay", "sha256:pay110"), target("ledger", "prod", "ledger", "sha256:led100"),
		},
	})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return affectedNow }}, src)
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

func TestFleetAffectedText(t *testing.T) {
	out, err := runFleet(t, affectedFleet(t), "affected", "CVE-2026-0001")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"1 affected · 2 unknown (noSbom: 2) · 1 with no match in their evidence · as of 2026-11-30T12:00:00Z · complete",
		"SERVICE", "affected high, fixed in 3.0.8", "+1", "team:payments",
		"unknown (noSbom)", "no match in the scan of 2026-11-30T11:00:00Z",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

// TestAffectedTextNeverSaysSafeWithUnknown: an answer with no affected
// revision still leads with what reads unknown and never says safe.
func TestAffectedTextNeverSaysSafeWithUnknown(t *testing.T) {
	out, err := runFleet(t, affectedFleet(t), "affected", "CVE-2099-9999", "--status", "notFound")
	if err != nil {
		t.Fatal(err)
	}
	first := strings.SplitN(out, "\n", 2)[0]
	if !strings.HasPrefix(first, "2 unknown (noSbom: 2)") || strings.Contains(strings.ToLower(out), "safe") || strings.Contains(out, "not affected") {
		t.Errorf("headline = %q\n%s", first, out)
	}
	out, err = runFleet(t, affectedFleet(t), "affected", "CVE-2099-9999", "--status", "affected")
	if err != nil || !strings.HasPrefix(out, "2 unknown") || strings.Contains(out, "SERVICE") {
		t.Errorf("an empty page prints the summary alone: %v\n%s", err, out)
	}
}

// TestFleetAffectedReadsInstallationScanMaxAge: with no --max-scan-age,
// fleet affected applies the vulnerabilities.scanMaxAge the --detected
// installation advertises, so pay 1.0.0's hour-old scan reads scanTooOld
// under a 30m limit; a --max-scan-age the query names wins.
func TestFleetAffectedReadsInstallationScanMaxAge(t *testing.T) {
	b, _ := json.Marshal(detect.Result{SchemaVersion: detect.SchemaVersion, AsOf: affectedNow, Cluster: "c1",
		Installation: &detect.Installation{Registry: "ghcr.io/acme", ScanMaxAge: "30m"}})
	file := writeFile(t, "detected.json", string(b))
	out, err := runFleet(t, affectedFleet(t), "affected", "CVE-2026-0001", "--detected", file)
	if err != nil || !strings.Contains(out, "unknown (scanTooOld)") || strings.Contains(out, "1 affected") {
		t.Fatalf("the installation's 30m limit applies: %v\n%s", err, out)
	}
	out, err = runFleet(t, affectedFleet(t), "affected", "CVE-2026-0001", "--detected", file, "--max-scan-age", "72h")
	if err != nil || !strings.Contains(out, "1 affected") || strings.Contains(out, "scanTooOld") {
		t.Fatalf("the query's limit wins: %v\n%s", err, out)
	}
}

func TestFleetAffectedJSON(t *testing.T) {
	out, err := runFleet(t, affectedFleet(t), "affected", "openssl@<3.0.8", "--running", "--max-scan-age", "72h", "--output-format", "json")
	if err != nil {
		t.Fatal(err)
	}
	var a fleet.AffectedAnswer
	if err := json.Unmarshal([]byte(out), &a); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if a.Kind != "package" || a.Total != 3 || a.Summary.Affected != 2 || strings.Contains(out, "nextCursor") {
		t.Errorf("answer = %+v", a)
	}
}

// TestFleetAffectedPaged: 60 revisions page as 50 and a cursor; the cursor
// over another snapshot is CursorExpired.
func TestFleetAffectedPaged(t *testing.T) {
	q := mapFleet(t, 60)
	out, err := runFleet(t, q, "affected", "openssl@*", "--output-format", "json")
	if err != nil {
		t.Fatal(err)
	}
	var page struct {
		Items      []fleet.AffectedItem `json:"items"`
		Total      int                  `json:"total"`
		NextCursor string               `json:"nextCursor"`
	}
	if err := json.Unmarshal([]byte(out), &page); err != nil || len(page.Items) != 50 || page.Total < 60 || page.NextCursor == "" {
		t.Fatalf("first page: %v %d items of %d, cursor %q", err, len(page.Items), page.Total, page.NextCursor)
	}
	rest, err := runFleet(t, q, "affected", "openssl@*", "--output-format", "json", "--cursor", page.NextCursor)
	var second struct {
		Items []fleet.AffectedItem `json:"items"`
	}
	if err != nil || json.Unmarshal([]byte(rest), &second) != nil || len(second.Items) == 0 || second.Items[0].Revision.Key == page.Items[0].Revision.Key {
		t.Errorf("second page: %v\n%.300s", err, rest)
	}
	if _, err := runFleet(t, affectedFleet(t), "affected", "openssl@*", "--cursor", page.NextCursor); err == nil || !strings.Contains(err.Error(), "snapshot this cursor reads is gone") {
		t.Errorf("a cursor over another snapshot: %v", err)
	}
	if _, err := runFleet(t, q, "affected", "openssl@not a range"); err == nil {
		t.Error("a malformed query must be refused")
	}
	short, err := runFleet(t, q, "affected", "openssl@*", "--page-size", "2")
	if err != nil || !strings.Contains(short, "2 of ") {
		t.Errorf("text page: %v\n%s", err, short)
	}
}

func TestFleetAffectedNoFleet(t *testing.T) {
	orig := buildQuery
	t.Cleanup(func() { buildQuery = orig })
	buildQuery = func(*cobra.Command, *app.Service) (*fleet.Query, error) { return nil, errors.New("no source") }
	root := NewRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"})
	root.SetArgs([]string{"fleet", "affected", "openssl@*"})
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	if err := root.Execute(); err == nil || !strings.Contains(err.Error(), "no source") {
		t.Errorf("err = %v", err)
	}
}

func TestAffectedStatusTextCovered(t *testing.T) {
	it := fleet.AffectedItem{Status: vuln.StatusAffected, CoveredBy: "exception"}
	if got := affectedStatusText(it); got != "affected, covered by exception" {
		t.Errorf("got %q", got)
	}
}
