package fleet

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

var (
	vOpenSSL  = vuln.Package{Name: "openssl", Version: "3.0.7", PURL: "pkg:deb/debian/openssl@3.0.7"}
	vOpenSSLF = vuln.Package{Name: "openssl", Version: "3.0.8", PURL: "pkg:deb/debian/openssl@3.0.8"}
	vLodash   = vuln.Package{Name: "lodash", Version: "4.17.20", PURL: "pkg:npm/lodash@4.17.20"}
	vCVE1     = vuln.Finding{ID: "CVE-2026-0001", Package: vOpenSSL, Severity: vuln.SeverityHigh, FixedIn: "3.0.8"}
	vCVE2     = vuln.Finding{ID: "CVE-2026-0002", Aliases: []string{"GHSA-xxxx-yyyy-zzzz"}, Package: vLodash, Severity: vuln.SeverityCritical}
)

func secScanned() time.Time { return fixedNow().Add(-time.Hour) }

// image is a verified SBOM and a fresh verified scan of digest, plus statements.
func secImage(digest string, pkgs []vuln.Package, findings []vuln.Finding, st ...vuln.Statement) vuln.Image {
	img := vuln.Image{
		Repository: "ghcr.io/acme/app", Digest: digest,
		Inventories: []vuln.Item[vuln.Inventory]{{Digest: digest + "-sbom", Verdict: vuln.Verified, Value: vuln.Inventory{Format: vuln.FormatSPDX, Packages: pkgs}}},
		Reports:     []vuln.Item[vuln.Report]{{Digest: digest + "-scan", Verdict: vuln.Verified, Value: vuln.Report{Format: vuln.FormatGrype, Scanner: "grype 0.84.0", ScannedAt: secScanned(), Findings: findings}}},
	}
	if len(st) > 0 {
		img.VEX = []vuln.Item[vuln.VEX]{{Digest: digest + "-vex", Verdict: vuln.Verified, Value: vuln.VEX{Format: vuln.FormatOpenVEX, Statements: st}}}
	}
	return img
}

func secEvidence(r RawRevision, imgs ...vuln.Image) RawRevision {
	r.Evidence = &vuln.Evidence{Images: imgs}
	return r
}

func secTarget(name, env, service, version string) RawTarget {
	return RawTarget{Scope: env, Kind: SourceKindKubernetes, Name: name, Service: service, Domain: "ghcr.io/acme",
		Labels: map[string]string{TargetEnvironmentLabel: env}, Digest: testDigest("ghcr.io/acme", service, version)}
}

// securityCollection is the story's fixture: payments 1.0.0 (openssl 3.0.7,
// CVE-2026-0001, running in prod) and 1.1.0 (fixed, in staging), checkout
// (lodash, VEX not_affected for CVE-2026-0002), ledger (no SBOM, in prod),
// and web and reports, which depend on payments.
func securityCollection() *Collection {
	owned := func(name, version, team string, deps ...string) *contract.Contract {
		c := svc24(name, version, "")
		c.Service.Owner = contract.Owner{Team: team}
		for _, d := range deps {
			c.Dependencies = append(c.Dependencies, contract.Dependency{Name: d, Required: true})
		}
		return c
	}
	rev := func(c *contract.Contract) RawRevision { return ociRev("ghcr.io/acme", c, nil) }
	return &Collection{
		Revisions: []RawRevision{
			secEvidence(rev(owned("payments", "1.0.0", "payments")), secImage("sha256:pay100", []vuln.Package{vOpenSSL}, []vuln.Finding{vCVE1})),
			secEvidence(rev(owned("payments", "1.1.0", "payments")), secImage("sha256:pay110", []vuln.Package{vOpenSSLF}, nil)),
			secEvidence(rev(owned("checkout", "2.0.0", "shop")), secImage("sha256:chk200", []vuln.Package{vLodash}, []vuln.Finding{vCVE2},
				vuln.Statement{Vulnerability: "CVE-2026-0002", Status: vuln.VEXNotAffected, Justification: "vulnerable_code_not_in_execute_path"})),
			rev(owned("ledger", "1.0.0", "finance")),
			rev(owned("web", "1.0.0", "frontend", "payments")),
			rev(owned("reports", "1.0.0", "finance", "payments")),
		},
		Targets: []RawTarget{
			secTarget("payments", "prod", "payments", "1.0.0"),
			secTarget("payments-stg", "staging", "payments", "1.1.0"),
			secTarget("ledger", "prod", "ledger", "1.0.0"),
			secTarget("checkout", "prod", "checkout", "2.0.0"),
		},
	}
}

func securityFleet(t *testing.T) *Query {
	t.Helper()
	return buildDomainSnap(t, "oci", securityCollection())
}

func secAffected(t *testing.T, q *Query, aq AffectedQuery) AffectedAnswer {
	t.Helper()
	a, err := q.Affected(aq)
	if err != nil {
		t.Fatalf("Affected(%+v): %v", aq, err)
	}
	return a
}

// line renders an item as service@version:status[:reason].
func secLine(it AffectedItem) string {
	return strings.TrimSuffix(fmt.Sprintf("%s@%s:%s:%s", it.Service, it.Revision.Version, it.Status, it.Reason), ":")
}

func secLines(a AffectedAnswer) []string {
	out := make([]string, 0, len(a.Items))
	for _, it := range a.Items {
		out = append(out, secLine(it))
	}
	return out
}

func secItem(t *testing.T, a AffectedAnswer, service, version string) AffectedItem {
	t.Helper()
	for _, it := range a.Items {
		if it.Service == service && it.Revision.Version == version {
			return it
		}
	}
	t.Fatalf("no item %s@%s in %v", service, version, secLines(a))
	return AffectedItem{}
}

func TestAffectedVulnerabilityQuery(t *testing.T) {
	q := securityFleet(t)
	a := secAffected(t, q, AffectedQuery{Query: " CVE-2026-0001 "})
	header := AffectedAnswer{Query: a.Query, Kind: a.Kind, AsOf: a.AsOf, Completeness: a.Completeness}
	if want := (AffectedAnswer{Query: "CVE-2026-0001", Kind: vuln.KindVulnerability, AsOf: fixedNow(), Completeness: CompletenessComplete}); !reflect.DeepEqual(header, want) {
		t.Errorf("answer header = %+v", header)
	}
	checkAffectedPayments(t, secItem(t, a, "payments", "1.0.0"))
	for _, want := range []string{"payments@1.1.0:notFound", "ledger@1.0.0:unknown:noSbom"} {
		name, rest, _ := strings.Cut(want, "@")
		if got := secLine(secItem(t, a, name, rest[:5])); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
	wantSummary := AffectedSummary{Affected: 1, NotFound: 2, Unknown: 3, UnknownByReason: map[string]int{vuln.ReasonNoSbom: 3}, Services: 1, Owners: 1, Consumers: 2,
		Dependents:  []AffectedConsumer{{Service: "ghcr.io%2Facme/reports", Owner: "team:finance", Via: "payments"}, {Service: "ghcr.io%2Facme/web", Owner: "team:frontend", Via: "payments"}},
		MissingSBOM: 3}
	if !reflect.DeepEqual(a.Summary, wantSummary) {
		t.Errorf("summary = %+v", a.Summary)
	}
	chk := secItem(t, secAffected(t, q, AffectedQuery{Query: "GHSA-xxxx-yyyy-zzzz"}), "checkout", "2.0.0")
	wantVEX := &AffectedVEX{Status: vuln.VEXNotAffected, Justification: "vulnerable_code_not_in_execute_path"}
	if chk.Status != vuln.StatusNotAffected || chk.CoveredBy != vuln.CoveredByVEX || !reflect.DeepEqual(chk.VEX, wantVEX) {
		t.Errorf("checkout = %+v", chk)
	}
}

// checkAffectedPayments checks payments 1.0.0: affected in prod, with its
// owner and its two consumers.
func checkAffectedPayments(t *testing.T, pay AffectedItem) {
	t.Helper()
	pay.rev, pay.consumers, pay.Revision = nil, nil, AffectedRevision{}
	want := AffectedItem{
		Service: "payments", ServiceKey: NewServiceKeyDomain("ghcr.io/acme", "payments"), Status: vuln.StatusAffected,
		Packages: []vuln.Package{vOpenSSL}, Severity: vuln.SeverityHigh, FixedIn: "3.0.8", Owner: "team:payments",
		RunsIn:      []AffectedTarget{{Target: "prod/kubernetes/payments", Environment: "prod"}},
		RunsInTotal: 1, LastScan: secScanned(), Scanner: "grype 0.84.0",
		Consumers: AffectedConsumers{Total: 2, Items: []AffectedConsumer{
			{Service: NewServiceKeyDomain("ghcr.io/acme", "reports"), Owner: "team:finance"},
			{Service: NewServiceKeyDomain("ghcr.io/acme", "web"), Owner: "team:frontend"},
		}},
	}
	if !reflect.DeepEqual(pay, want) {
		t.Errorf("payments 1.0.0 =\n%+v\nwant\n%+v", pay, want)
	}
}

func TestAffectedPackageQuery(t *testing.T) {
	q := securityFleet(t)
	a := secAffected(t, q, AffectedQuery{Query: "openssl@<3.0.8"})
	if a.Kind != vuln.KindPackage {
		t.Errorf("kind = %q", a.Kind)
	}
	for svc, want := range map[string]string{
		"payments@1.0.0": "affected", "payments@1.1.0": "notFound", "checkout@2.0.0": "notFound", "ledger@1.0.0": "unknown",
	} {
		name, version, _ := strings.Cut(svc, "@")
		if got := secItem(t, a, name, version).Status; got != want {
			t.Errorf("%s = %s, want %s", svc, got, want)
		}
	}
	if got := secItem(t, secAffected(t, q, AffectedQuery{Query: "pkg:npm/lodash@<4.17.21"}), "checkout", "2.0.0").Status; got != vuln.StatusAffected {
		t.Errorf("purl query = %s", got)
	}
}

func TestAffectedOrder(t *testing.T) {
	a := secAffected(t, securityFleet(t), AffectedQuery{Query: "CVE-2026-0001"})
	want := []string{
		"payments@1.0.0:affected",
		"ledger@1.0.0:unknown:noSbom",  // running first
		"reports@1.0.0:unknown:noSbom", // then by service
		"web@1.0.0:unknown:noSbom",
		"checkout@2.0.0:notFound", // running first
		"payments@1.1.0:notFound",
	}
	if got := secLines(a); !slices.Equal(got, want) {
		t.Errorf("order =\n%v\nwant\n%v", got, want)
	}
}

func TestAffectedOrderSeverityAndNewest(t *testing.T) {
	col := securityCollection()
	high := secEvidence(ociRev("ghcr.io/acme", svc24("ledger", "1.1.0", ""), nil), secImage("sha256:l110", []vuln.Package{vOpenSSL}, []vuln.Finding{vCVE1}))
	crit := vCVE1
	crit.Severity = vuln.SeverityCritical
	critical := secEvidence(ociRev("ghcr.io/acme", svc24("ledger", "1.2.0", ""), nil), secImage("sha256:l120", []vuln.Package{vOpenSSL}, []vuln.Finding{crit}))
	newer := secEvidence(ociRev("ghcr.io/acme", svc24("ledger", "1.3.0", ""), nil), secImage("sha256:l130", []vuln.Package{vOpenSSL}, []vuln.Finding{vCVE1}))
	col.Revisions = append(col.Revisions, high, critical, newer)
	a := secAffected(t, buildDomainSnap(t, "oci", col), AffectedQuery{Query: "CVE-2026-0001", Status: []string{vuln.StatusAffected}})
	want := []string{"payments@1.0.0:affected", "ledger@1.2.0:affected", "ledger@1.3.0:affected", "ledger@1.1.0:affected"}
	if got := secLines(a); !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestAffectedRunningFilter(t *testing.T) {
	a := secAffected(t, securityFleet(t), AffectedQuery{Query: "CVE-2026-0001", Running: true})
	want := []string{"payments@1.0.0:affected", "ledger@1.0.0:unknown:noSbom", "checkout@2.0.0:notFound", "payments@1.1.0:notFound"}
	if got := secLines(a); !slices.Equal(got, want) {
		t.Errorf("running = %v", got)
	}
	if a.Summary.Unknown != 1 || a.Summary.NotFound != 2 {
		t.Errorf("summary counts the running scope: %+v", a.Summary)
	}
}

func TestAffectedStatusFilter(t *testing.T) {
	a := secAffected(t, securityFleet(t), AffectedQuery{Query: "CVE-2026-0001", Status: []string{vuln.StatusUnknown, vuln.StatusAffected}})
	if got := secLines(a); len(got) != 4 || got[0] != "payments@1.0.0:affected" {
		t.Errorf("filtered = %v", got)
	}
	none := secAffected(t, securityFleet(t), AffectedQuery{Query: "CVE-2026-0001", Status: []string{vuln.StatusNotAffected}})
	if len(none.Items) != 0 || none.Items == nil {
		t.Errorf("an empty answer is an empty list: %#v", none.Items)
	}
	if none.Summary.Unknown != 3 || none.Summary.UnknownByReason[vuln.ReasonNoSbom] != 3 {
		t.Errorf("the summary still says what reads unknown: %+v", none.Summary)
	}
}

// Nothing reads clear while a revision reads unknown: an answer with no
// affected item still counts and lists every unknown one.
func TestAffectedNeverClearWithUnknown(t *testing.T) {
	a := secAffected(t, securityFleet(t), AffectedQuery{Query: "CVE-2099-9999"})
	if a.Summary.Affected != 0 || a.Summary.Unknown == 0 {
		t.Fatalf("summary = %+v", a.Summary)
	}
	n := 0
	for _, it := range a.Items {
		if it.Status == vuln.StatusUnknown {
			n++
			if it.Reason == "" {
				t.Errorf("unknown without a reason: %+v", it)
			}
		}
	}
	if n != a.Summary.Unknown {
		t.Errorf("%d unknown rows, summary says %d", n, a.Summary.Unknown)
	}
}

func TestAffectedRestrictHidesAndCounts(t *testing.T) {
	q := securityFleet(t).Restrict(anyCluster(func(ns string) bool { return ns != "prod" }), nil)
	a := secAffected(t, q, AffectedQuery{Query: "CVE-2026-0001"})
	want := []string{"payments@1.0.0:affected", "reports@1.0.0:unknown:noSbom", "web@1.0.0:unknown:noSbom", "payments@1.1.0:notFound"}
	if got := secLines(a); !slices.Equal(got, want) {
		t.Errorf("restricted = %v, want %v", got, want)
	}
	total := a.Summary.Affected + a.Summary.NotAffected + a.Summary.UnderInvestigation + a.Summary.NotFound + a.Summary.Unknown
	if total != len(a.Items) {
		t.Errorf("summary counts %d, answer shows %d", total, len(a.Items))
	}
	for _, it := range a.Items {
		for _, r := range it.RunsIn {
			if r.Environment == "prod" {
				t.Errorf("a hidden target is shown: %+v", it)
			}
		}
		if it.Service == "ledger" {
			t.Errorf("a hidden service is shown: %+v", it)
		}
	}
}

func TestAffectedPartialWhenSnapshotPartial(t *testing.T) {
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow},
		NewMemorySource("src", "oci", securityCollection()), NewFailingSource("down", "oci", errors.New("unreachable")))
	if err != nil {
		t.Fatal(err)
	}
	if a := secAffected(t, NewQuery(snap), AffectedQuery{Query: "CVE-2026-0001"}); a.Completeness != CompletenessPartial {
		t.Errorf("completeness = %q", a.Completeness)
	}
}

func TestAffectedBadQueryIsArgumentInvalid(t *testing.T) {
	q := securityFleet(t)
	for field, aq := range map[string]AffectedQuery{
		"query":      {Query: "openssl@not a range"},
		"maxScanAge": {Query: "CVE-2026-0001", MaxScanAge: -time.Hour},
		"status":     {Query: "CVE-2026-0001", Status: []string{"safe"}},
		"offset":     {Query: "CVE-2026-0001", Offset: -1},
	} {
		_, err := q.Affected(aq)
		var bad *InvalidQueryError
		if !errors.As(err, &bad) || bad.Field != field {
			t.Errorf("%s: err = %v", field, err)
		}
	}
}

// A shorter scan age turns the same scan unknown.
func TestAffectedMaxScanAge(t *testing.T) {
	a := secAffected(t, securityFleet(t), AffectedQuery{Query: "CVE-2026-0001", MaxScanAge: time.Minute})
	if got := secLine(secItem(t, a, "payments", "1.0.0")); got != "payments@1.0.0:unknown:scanTooOld" {
		t.Errorf("payments = %s", got)
	}
	if a.MaxScanAge != "1m" {
		t.Errorf("the answer names scan age %q, want the query's 1m", a.MaxScanAge)
	}
	if a := secAffected(t, securityFleet(t), AffectedQuery{Query: "CVE-2026-0001"}); a.MaxScanAge != "168h" {
		t.Errorf("the answer names scan age %q, want the default 168h", a.MaxScanAge)
	}
}

// InstallationScanMaxAge is the advertised scan age, zero with no reader
// or none declared.
func TestInstallationScanMaxAge(t *testing.T) {
	read := func(d *InstallationDeclared) func(context.Context) (*InstallationDeclared, SourceState) {
		return func(context.Context) (*InstallationDeclared, SourceState) { return d, SourceState{} }
	}
	for want, cfg := range map[time.Duration]func(context.Context) (*InstallationDeclared, SourceState){
		0: nil, 72 * time.Hour: read(&InstallationDeclared{ScanMaxAge: 72 * time.Hour}),
	} {
		if got := InstallationScanMaxAge(t.Context(), cfg); got != want {
			t.Errorf("got %v, want %v", got, want)
		}
	}
	if got := InstallationScanMaxAge(t.Context(), read(nil)); got != 0 {
		t.Errorf("an unread detection gives %v", got)
	}
}

// A VEX under_investigation keeps the revision in the blast radius, and a
// revision that runs in many places lists the first MaxAffectedRunsIn.
func TestAffectedUnderInvestigationAndRunsInBound(t *testing.T) {
	col := securityCollection()
	col.Revisions[0] = secEvidence(ociRev("ghcr.io/acme", col.Revisions[0].Bundle.Contract, nil),
		secImage("sha256:pay100", []vuln.Package{vOpenSSL}, []vuln.Finding{vCVE1}, vuln.Statement{Vulnerability: "CVE-2026-0001", Status: vuln.VEXUnderInvestigation}))
	for i := range MaxAffectedRunsIn + 1 {
		col.Targets = append(col.Targets, secTarget(fmt.Sprintf("pay-%02d", i), "dev", "payments", "1.0.0"))
	}
	a := secAffected(t, buildDomainSnap(t, "oci", col), AffectedQuery{Query: "CVE-2026-0001"})
	pay := secItem(t, a, "payments", "1.0.0")
	if pay.Status != vuln.StatusUnderInvestigation || a.Summary.UnderInvestigation != 1 || a.Summary.Services != 1 || a.Summary.Consumers != 2 {
		t.Errorf("payments = %s, summary %+v", secLine(pay), a.Summary)
	}
	// the dependents are the very services Summary.Consumers counts, each once, with its owner
	if d := a.Summary.Dependents; len(d) != a.Summary.Consumers || d[0].Service >= d[1].Service || d[0].Owner == "" {
		t.Errorf("dependents = %+v, want the %d consumers the summary counts", d, a.Summary.Consumers)
	}
	if pay.RunsInTotal != MaxAffectedRunsIn+2 || len(pay.RunsIn) != MaxAffectedRunsIn || pay.RunsIn[0].Target != "dev/kubernetes/pay-00" {
		t.Errorf("runsIn = %d of %d, first %+v", len(pay.RunsIn), pay.RunsInTotal, pay.RunsIn[0])
	}
}

func TestServiceOwnerOfUnknownService(t *testing.T) {
	if got := securityFleet(t).serviceOwner("nowhere"); got != "" {
		t.Errorf("owner = %q", got)
	}
}

// A page keeps the order and the summary of the whole answer; the last page
// has no next offset, and an offset past the end is an empty page.
func TestAffectedPaged(t *testing.T) {
	q := securityFleet(t)
	whole := secAffected(t, q, AffectedQuery{Query: "CVE-2026-0001"})
	first := secAffected(t, q, AffectedQuery{Query: "CVE-2026-0001", Limit: 2})
	if first.Total != len(whole.Items) || first.NextOffset == nil || *first.NextOffset != 2 || !slices.Equal(secLines(first), secLines(whole)[:2]) || first.Summary.Unknown != whole.Summary.Unknown {
		t.Fatalf("first page = %v total %d next %v", secLines(first), first.Total, first.NextOffset)
	}
	rest := secAffected(t, q, AffectedQuery{Query: "CVE-2026-0001", Offset: 2})
	if rest.NextOffset != nil || !slices.Equal(secLines(rest), secLines(whole)[2:]) {
		t.Errorf("rest = %v", secLines(rest))
	}
	if past := secAffected(t, q, AffectedQuery{Query: "CVE-2026-0001", Offset: 99}); len(past.Items) != 0 || past.Items == nil {
		t.Errorf("past the end = %#v", past.Items)
	}
}

// TestAffectedPagesOneJudgment: the pages of one question read the items it
// judged once, and the same answer as one large page; another question is
// judged anew.
func TestAffectedPagesOneJudgment(t *testing.T) {
	q := securityFleet(t)
	all := secAffected(t, q, AffectedQuery{Query: "CVE-2026-0001"})
	first := q.affected.Load()
	page := secAffected(t, q, AffectedQuery{Query: "CVE-2026-0001", Offset: 1, Limit: 2})
	if q.affected.Load() != first || page.Total != all.Total || !reflect.DeepEqual(page.Items, all.Items[1:3]) {
		t.Fatalf("page %+v of %+v", page.Items, all.Items)
	}
	if secAffected(t, q, AffectedQuery{Query: "openssl@<3.0.8"}); q.affected.Load() == first {
		t.Error("another question read the last one's items")
	}
}

// TestAffectedItemNamesItsException: an item an exception covers names its
// last day, signer and reason.
func TestAffectedItemNamesItsException(t *testing.T) {
	c := securityCollection()
	for i := range c.Revisions {
		if s := c.Revisions[i].Bundle.Contract.Service; s.Name == "payments" && s.Version == "1.0.0" {
			c.Revisions[i].Exceptions = []vuln.Exception{{ID: "CVE-2026-0001", Until: fixedNow().Add(48 * time.Hour).Truncate(24 * time.Hour), Signer: "ana@acme.com", Reason: "not reachable"}}
		}
	}
	pay := secItem(t, secAffected(t, buildDomainSnap(t, "oci", c), AffectedQuery{Query: "CVE-2026-0001"}), "payments", "1.0.0")
	want := &AffectedException{ID: "CVE-2026-0001", Until: fixedNow().Add(24 * time.Hour).Format(time.DateOnly), Signer: "ana@acme.com", Reason: "not reachable"}
	if pay.CoveredBy != vuln.CoveredByException || !reflect.DeepEqual(pay.Exception, want) {
		t.Fatalf("payments = %+v %+v", pay.CoveredBy, pay.Exception)
	}
}

// newerRevisionFirst puts the newer of two revisions first whichever way they
// are passed, so the coverage of either branch never rests on the order a
// sort happens to compare them in.
func TestNewerRevisionFirstEitherWay(t *testing.T) {
	old, cur := &ContractRevision{Version: "1.0.0", Key: "a"}, &ContractRevision{Version: "2.0.0", Key: "b"}
	if newerRevisionFirst(cur, old) != -1 || newerRevisionFirst(old, cur) != 1 {
		t.Fatalf("newer first: got %d and %d", newerRevisionFirst(cur, old), newerRevisionFirst(old, cur))
	}
}

// TestAffectedGateIsTheServersVerdict (RC06 debt 2): asked for a gate, every
// item carries the promotion gate's own verdict for the finding at the
// gate's floor (vuln.DecideFor), the one the advisory page reads: a carrier at
// the floor fails, one whose evidence cannot tell is unknown, and a floor the
// caller does not hold never passes a carrier. Without the ask no item does.
func TestAffectedGateIsTheServersVerdict(t *testing.T) {
	q := securityFleet(t)
	if it := secItem(t, secAffected(t, q, AffectedQuery{Query: "CVE-2026-0001"}), "payments", "1.0.0"); it.Gate != nil {
		t.Fatalf("a read that asks for no gate judges one: %+v", it.Gate)
	}
	a := secAffected(t, q, AffectedQuery{Query: "CVE-2026-0001", Gate: true, GateSeverity: vuln.SeverityLow})
	if g := secItem(t, a, "payments", "1.0.0").Gate; g == nil || g.Result != vuln.ResultFail || g.Code != vuln.CodeVulnerabilityBlocksPromotion {
		t.Errorf("a carrier at the floor: %+v", g)
	}
	if g := secItem(t, a, "ledger", "1.0.0").Gate; g == nil || g.Result != vuln.ResultUnknown {
		t.Errorf("a revision with no SBOM: %+v", g)
	}
	inst := secAffected(t, q, AffectedQuery{Query: "CVE-2026-0001", Gate: true})
	if g := secItem(t, inst, "payments", "1.0.0").Gate; g == nil || g.Result != vuln.ResultUnknown || g.Code != vuln.CodeVulnerabilityUnknown {
		t.Errorf("a carrier at the installation's floor: %+v", g)
	}
}
