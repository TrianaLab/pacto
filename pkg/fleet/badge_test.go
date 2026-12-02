package fleet

import (
	"context"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// anyOptIn opts every service in.
func anyOptIn(string, string) bool { return true }

// optIn opts in the owner keys and service keys it lists.
func optIn(entries ...string) func(string, string) bool {
	return func(owner, service string) bool {
		for _, e := range entries {
			if owner != "" && e == owner || e == "service:"+service {
				return true
			}
		}
		return false
	}
}

func badgeOf(t *testing.T, q *Query, name, metric string) BadgeValue {
	t.Helper()
	v, ok := q.Badge(name, metric, anyOptIn)
	if !ok {
		t.Fatalf("%s %s: no badge", name, metric)
	}
	return v
}

func TestBadgeCIPlanFromAttestedRepository(t *testing.T) {
	q := invoicesFleet(t)
	for state, want := range map[string]BadgeValue{
		PlanClear:      {Word: "checked", Tone: BadgeToneOK, Text: "ci plan"},
		PlanBlocked:    {Word: "blocked", Tone: BadgeToneErr, Text: "ci plan"},
		PlanUnverified: {Word: "unknown", Tone: BadgeToneUnknown, Text: "ci plan"},
	} {
		v := badgeOf(t, q.WithCIRuns(runsOf(ciRun("invoices", "acme/x", state, 1))), "invoices", BadgeCIPlan)
		if v.Word != want.Word || v.Tone != want.Tone || v.Text != want.Text || !strings.Contains(v.Reason, "refs/heads/main") || !strings.Contains(v.Reason, "unsigned CI run records") {
			t.Errorf("%s: %+v", state, v)
		}
	}
	if v := badgeOf(t, q, "invoices", BadgeCIPlan); v.Word != "unknown" || !strings.Contains(v.Reason, "no stats repository") {
		t.Errorf("no runs read: %+v", v)
	}
	if v := badgeOf(t, q.WithCIRuns(runsOf()), "invoices", BadgeCIPlan); v.Word != "unknown" {
		t.Errorf("no run: %+v", v)
	}
	inferred := ciRepoFleet(t, ciRepoSvc{name: "invoices", ns: "shop", prov: unsignedProv(), repo: named(invoiceURL, contract.RepositoryRungGiven)})
	if v := badgeOf(t, inferred.WithCIRuns(runsOf(ciRun("invoices", "acme/invoices", PlanClear, 1))), "invoices", BadgeCIPlan); v.Word != "unknown" || v.Tone == BadgeToneOK {
		t.Errorf("a run on an inferred repository: %+v", v)
	}
}

func TestBadgeIgnoresPullRequestRuns(t *testing.T) {
	main := ciRun("invoices", "acme/x", PlanBlocked, 3)
	pr := ciRun("invoices", "acme/x", PlanClear, 1)
	pr.Ref = "refs/pull/88"
	mr := ciRun("invoices", "acme/x", PlanClear, 2)
	mr.Ref = "refs/merge-requests/7"
	noRef := ciRun("invoices", "acme/x", PlanClear, 0)
	noRef.Ref = ""
	if v := badgeOf(t, invoicesFleet(t).WithCIRuns(runsOf(pr, mr, noRef, main)), "invoices", BadgeCIPlan); v.Word != "blocked" {
		t.Fatalf("a pull request flipped the badge: %+v", v)
	}
	if v := badgeOf(t, invoicesFleet(t).WithCIRuns(runsOf(pr)), "invoices", BadgeCIPlan); v.Word != "unknown" {
		t.Fatalf("only a pull request run: %+v", v)
	}
}

func TestBadgeServiceOnlyJoinIsUnknown(t *testing.T) {
	run := ciRun("invoices", "", PlanClear, 1)
	q := invoicesFleet(t).WithCIRuns(runsOf(run))
	if p := oneRepo(t, q).RepositoryFacts.Plan; p.JoinedBy != JoinedByService {
		t.Fatalf("the fixture joined by %s", p.JoinedBy)
	}
	if v := badgeOf(t, q, "invoices", BadgeCIPlan); v.Word != "unknown" || v.Tone != BadgeToneUnknown {
		t.Fatalf("a service-only join: %+v", v)
	}
}

// TestBadgeCIPlanNewestOverRepositories: a service two repositories attest
// shows its newest branch run of either.
func TestBadgeCIPlanNewestOverRepositories(t *testing.T) {
	q := ciRepoFleet(t,
		ciRepoSvc{name: "invoices", version: "1.0.0", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)},
		ciRepoSvc{name: "invoices", version: "1.1.0", prov: ciRepoSigned("https://github.com/acme/y", v2Signer)})
	runs := runsOf(ciRun("invoices", "acme/x", PlanBlocked, 5), ciRun("invoices", "acme/y", PlanClear, 1), ciRun("invoices", "acme/x", PlanBlocked, 9))
	if v := badgeOf(t, q.WithCIRuns(runs), "invoices", BadgeCIPlan); v.Word != "checked" {
		t.Fatalf("badge = %+v", v)
	}
	runs = runsOf(ciRun("invoices", "acme/y", PlanClear, 6), ciRun("invoices", "acme/x", PlanBlocked, 1))
	if v := badgeOf(t, q.WithCIRuns(runs), "invoices", BadgeCIPlan); v.Word != "blocked" {
		t.Fatalf("badge = %+v", v)
	}
}

// TestBadgeEveryStateOfEveryMetric: every metric maps each state to its
// word and tone, and no unknown is ever the ok tone.
func TestBadgeEveryStateOfEveryMetric(t *testing.T) {
	at := fixedNow()
	pct := func(n int) *int { return &n }
	cases := []struct {
		name       string
		v          BadgeValue
		word, tone string
	}{
		{"ci-plan clear", planBadgeOf(CIPlan{State: PlanClear, Ref: "refs/heads/main", At: &at}), "checked", BadgeToneOK},
		{"ci-plan blocked", planBadgeOf(CIPlan{State: PlanBlocked, Ref: "refs/heads/main", At: &at}), "blocked", BadgeToneErr},
		{"ci-plan unverified", planBadgeOf(CIPlan{State: PlanUnverified, Ref: "refs/heads/main", At: &at}), "unknown", BadgeToneUnknown},
		{"completeness full", completenessBadgeOf("a", &ServiceCompleteness{Percent: pct(100), Completeness: CompletenessComplete}), "checked", BadgeToneOK},
		{"completeness part", completenessBadgeOf("a", &ServiceCompleteness{Percent: pct(82), Completeness: CompletenessComplete}), "82%", BadgeToneNeutral},
		{"completeness unjudged", completenessBadgeOf("a", &ServiceCompleteness{Completeness: CompletenessComplete}), "unknown", BadgeToneUnknown},
		{"completeness partial", completenessBadgeOf("a", &ServiceCompleteness{Percent: pct(100), Completeness: CompletenessPartial}), "unknown", BadgeToneUnknown},
		{"match all", matchBadgeOf("a", MatchTally{Services: MatchCounts{Matched: 1}, Dependencies: MatchCounts{Matched: 2}, Completeness: CompletenessComplete}), "checked", BadgeToneOK},
		{"match expected-only", matchBadgeOf("a", MatchTally{Services: MatchCounts{ExpectedOnly: 1}, Completeness: CompletenessComplete}), "blocked", BadgeToneErr},
		{"match observed-only edge", matchBadgeOf("a", MatchTally{Services: MatchCounts{Matched: 1}, Dependencies: MatchCounts{ObservedOnly: 1}, Completeness: CompletenessComplete}), "blocked", BadgeToneErr},
		{"match insufficient", matchBadgeOf("a", MatchTally{Services: MatchCounts{Matched: 1}, Dependencies: MatchCounts{Insufficient: 1}, Completeness: CompletenessComplete}), "unknown", BadgeToneUnknown},
		{"match partial", matchBadgeOf("a", MatchTally{Services: MatchCounts{Matched: 1}, Completeness: CompletenessPartial}), "unknown", BadgeToneUnknown},
	}
	for _, c := range cases {
		if c.v.Word != c.word || c.v.Tone != c.tone || c.v.Reason == "" {
			t.Errorf("%s: %+v, want %s %s", c.name, c.v, c.word, c.tone)
		}
		if c.v.Word == "unknown" && c.v.Tone == BadgeToneOK {
			t.Errorf("%s: unknown is green", c.name)
		}
	}
	if !strings.Contains(cases[8].v.Reason, "declared and observed differ") {
		t.Errorf("a difference says %q", cases[8].v.Reason)
	}
	// Through the query: invoices runs in shop, partly complete.
	q := invoicesFleet(t)
	if v := badgeOf(t, q, "invoices", BadgeMatch); v.Word != "checked" || v.Text != "match" {
		t.Errorf("match: %+v", v)
	}
	if v := badgeOf(t, q, "invoices", BadgeCompleteness); v.Tone != BadgeToneNeutral || !strings.HasSuffix(v.Word, "%") || v.Text != "completeness" {
		t.Errorf("completeness: %+v", v)
	}
}

func TestBadgeInferredOwnerNeverOptsIn(t *testing.T) {
	q := invoicesFleet(t)
	if _, ok := q.Badge("invoices", BadgeMatch, optIn("team:billing")); !ok {
		t.Fatal("a declared owner's entry did not opt in")
	}
	for _, prov := range []string{OwnerProvenanceInferred, OwnerProvenanceDeclaredViaTarget} {
		q.snap.Services["invoices"].OwnerProvenance = prov
		if _, ok := q.Badge("invoices", BadgeMatch, optIn("team:billing")); ok {
			t.Errorf("an owner read as %s opted the service in", prov)
		}
		if _, ok := q.Badge("invoices", BadgeMatch, optIn("service:invoices")); !ok {
			t.Errorf("%s: the service entry did not opt in", prov)
		}
	}
}

func TestBadgeConflictingOwnersNeedServiceEntry(t *testing.T) {
	q := ciRepoFleet(t,
		ciRepoSvc{name: "invoices", version: "1.0.0", team: "billing", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)},
		ciRepoSvc{name: "invoices", version: "1.1.0", team: "payments", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)})
	if claims := q.ownerClaimsOf(q.snap.Services["invoices"]); claims.len() != 2 {
		t.Fatalf("the fixture has %d owners", claims.len())
	}
	if _, ok := q.Badge("invoices", BadgeMatch, optIn("team:billing", "team:payments")); ok {
		t.Error("one of two conflicting owners opted the service in")
	}
	if _, ok := q.Badge("invoices", BadgeMatch, optIn("service:invoices")); !ok {
		t.Error("the service entry did not opt in")
	}
}

func TestBadgeAmbiguousNameIsFalse(t *testing.T) {
	col := &Collection{}
	for _, domain := range []string{"ghcr.io/a", "ghcr.io/b"} {
		c := &contract.Contract{PactoVersion: "2.5", Service: contract.Service{Name: "invoices", Version: "1.0.0", Owner: contract.Owner{Team: "billing"}}}
		col.Revisions = append(col.Revisions, RawRevision{Bundle: &contract.Bundle{Contract: c}, Domain: domain, Digest: "sha256:" + domain})
	}
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow}, NewMemorySource("oci", "oci", col))
	if err != nil {
		t.Fatal(err)
	}
	q := NewQuery(snap)
	if _, ok := q.Badge("invoices", BadgeMatch, anyOptIn); ok {
		t.Fatal("an ambiguous name answered")
	}
	if len(q.snap.Services) != 2 {
		t.Fatalf("services = %v", q.snap.Services)
	}
	for k := range q.snap.Services {
		if _, ok := q.Badge(string(k), BadgeMatch, anyOptIn); !ok {
			t.Errorf("the qualified key %s did not answer", k)
		}
	}
}

func TestBadgeUnknownMetricIsFalse(t *testing.T) {
	for _, m := range []string{"", "ci-plan.svg", "coverage", "CI-PLAN"} {
		if _, ok := invoicesFleet(t).Badge("invoices", m, anyOptIn); ok {
			t.Errorf("metric %q answered", m)
		}
	}
}

func TestBadgeHiddenServiceIsFalse(t *testing.T) {
	q := ciRepoFleet(t,
		ciRepoSvc{name: "web", ns: "shop", prov: ciRepoSigned(acmeX, v2Signer)},
		ciRepoSvc{name: "vault", ns: "secret", prov: ciRepoSigned(acmeX, v2Signer)})
	if _, ok := q.Badge("vault", BadgeMatch, anyOptIn); !ok {
		t.Fatal("the fixture hides nothing unrestricted")
	}
	if _, ok := shopViewer(q).Badge("vault", BadgeMatch, anyOptIn); ok {
		t.Fatal("a hidden service answered")
	}
	for _, name := range []string{"missing", "vault"} {
		if _, ok := shopViewer(q).Badge(name, BadgeCIPlan, anyOptIn); ok {
			t.Errorf("%s answered", name)
		}
	}
}

func TestBadgeNotOptedInIsFalse(t *testing.T) {
	if _, ok := invoicesFleet(t).Badge("invoices", BadgeMatch, optIn("team:other", "service:web")); ok {
		t.Fatal("a service no entry names answered")
	}
}

func TestBadgeInferredAndGoldenPathAreFalse(t *testing.T) {
	q := invoicesFleet(t)
	s := q.snap.Services["invoices"]
	s.Template = true
	if _, ok := q.Badge("invoices", BadgeMatch, anyOptIn); ok {
		t.Error("a golden path answered")
	}
	s.Template, s.Declaration = false, DeclarationInferred
	if _, ok := q.Badge("invoices", BadgeMatch, anyOptIn); ok {
		t.Error("an inferred service answered")
	}
}
