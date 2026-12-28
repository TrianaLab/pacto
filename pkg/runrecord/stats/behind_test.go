package stats

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
)

func behind(t *testing.T, s RecordSet, sc Scope, metric, env string) []runrecord.Record {
	t.Helper()
	recs, err := Behind(s, Query{Window: aggWindow}, sc, aggNow, metric, env)
	if err != nil {
		t.Fatal(err)
	}
	return recs
}

func ids(recs []runrecord.Record) []string {
	var out []string
	for _, r := range recs {
		out = append(out, r.ID)
	}
	return out
}

func held(r runrecord.Record) runrecord.Record {
	r.HeldFor = "10m"
	return r
}

// behindFixture holds every metric's records: two blocked changes (one also
// breaking), a clear and an unverified change, operations in production and
// staging, a joined promotion and two coverage records.
func behindFixture() RecordSet {
	staging := held(promote(delivery.Failed, delivery.Unverified, hoursAgo(4)))
	staging.Environment = "staging"
	rolled := op(opRollback, delivery.Succeeded, "", hoursAgo(3))
	return set(
		breaking(gated(rec(runrecord.KindImpact, "sha256:a", hoursAgo(9)), runrecord.VerdictBlocked, 3, 1)),
		breaking(rec(runrecord.KindDiff, "sha256:a", hoursAgo(10))),
		gated(rec(runrecord.KindImpact, "sha256:b", hoursAgo(8)), runrecord.VerdictBlocked, 2, 0),
		gated(rec(runrecord.KindImpact, "sha256:c", hoursAgo(7)), runrecord.VerdictClear, 0, 0),
		gated(rec(runrecord.KindImpact, "sha256:d", hoursAgo(6)), runrecord.VerdictUnverified, 0, 0),
		published("orders", digest('d'), "", hoursAgo(5)),
		verifiedTo(digest('d'), hoursAgo(2)),
		verifiedTo(digest('e'), hoursAgo(1)),
		held(promote(delivery.Errored, delivery.Verified, hoursAgo(1))),
		promote(delivery.Succeeded, delivery.Unverified, hoursAgo(2)),
		staging, rolled,
		coverageAt(3, hoursAgo(12)), coverageAt(4, hoursAgo(11)),
	)
}

func TestBehindMatchesAggregateCounts(t *testing.T) {
	s := behindFixture()
	tot := agg(s).Totals
	env := func(name string) EnvironmentMetrics {
		for _, e := range tot.Environments {
			if e.Environment == name {
				return e
			}
		}
		t.Fatalf("no environment %s in %+v", name, tot.Environments)
		return EnvironmentMetrics{}
	}
	prod := env("production")
	for metric, want := range map[string]int{
		"breaking":           tot.BreakingCaught.Distinct,
		"blocked":            tot.Gates.Blocked,
		"clear":              tot.Gates.Clear,
		"unverified":         tot.Gates.Unverified,
		"protected":          tot.Gates.Blocked,
		"held":               prod.Held.Count,
		"failed":             prod.Failed.Count,
		"rolledBack":         prod.RolledBack.Count,
		"verificationFailed": prod.VerificationFailed.Count,
	} {
		e := ""
		if !slices.Contains([]string{"breaking", "blocked", "clear", "unverified", "protected"}, metric) {
			e = "production"
		}
		if got := len(behind(t, s, Scope{}, metric, e)); got != want || want == 0 {
			t.Errorf("%s: %d records, aggregate says %d", metric, got, want)
		}
	}
	consumers := 0
	for _, r := range behind(t, s, Scope{}, "protected", "") {
		consumers += r.Consumers.Blocking
	}
	if consumers != tot.ConsumersProtected.Count {
		t.Errorf("protected consumers %d, aggregate %d", consumers, tot.ConsumersProtected.Count)
	}
	var promotes int
	for _, r := range behind(t, s, Scope{}, "leadTime", "production") {
		if r.Kind == runrecord.KindOperation {
			promotes++
		}
	}
	if promotes != prod.LeadTime.Joined || promotes != 1 {
		t.Errorf("leadTime promotes %d, aggregate joined %d", promotes, prod.LeadTime.Joined)
	}
	if got := behind(t, s, Scope{}, "coverage", ""); len(got) != 2 {
		t.Errorf("coverage records = %d", len(got))
	}
	if got := behind(t, s, Scope{}, "held", "staging"); len(got) != env("staging").Held.Count {
		t.Errorf("staging held = %d", len(got))
	}
}

func TestBehindOperationsOfEveryEnvironment(t *testing.T) {
	if got := behind(t, behindFixture(), Scope{}, "failed", ""); len(got) != 2 {
		t.Fatalf("failed in every environment = %v", ids(got))
	}
}

func TestBehindDedupesByIDLikeAggregate(t *testing.T) {
	r := gated(rec(runrecord.KindImpact, "sha256:new", hoursAgo(1)), runrecord.VerdictBlocked, 1, 0)
	if got := behind(t, set(r, r, r), Scope{}, "blocked", ""); len(got) != 1 {
		t.Fatalf("records = %v", ids(got))
	}
}

func TestBehindBlockedUsesNewestPerChange(t *testing.T) {
	blocked := gated(rec(runrecord.KindDiff, "sha256:new", hoursAgo(3)), runrecord.VerdictBlocked, 1, 0)
	clear := gated(rec(runrecord.KindImpact, "sha256:new", hoursAgo(2)), runrecord.VerdictClear, 0, 0)
	s := set(blocked, clear)
	if got := behind(t, s, Scope{}, "blocked", ""); len(got) != 0 {
		t.Fatalf("blocked = %v", ids(got))
	}
	if got := behind(t, s, Scope{}, "clear", ""); len(got) != 1 || got[0].ID != clear.ID {
		t.Fatalf("clear = %v", ids(got))
	}
}

func TestBehindEnvironmentFilter(t *testing.T) {
	s := behindFixture()
	for _, r := range behind(t, s, Scope{}, "held", "staging") {
		if r.Environment != "staging" {
			t.Fatalf("staging held = %+v", r)
		}
	}
	if got := behind(t, s, Scope{}, "breaking", "production"); len(got) != 0 {
		t.Fatalf("breaking in production = %v", ids(got))
	}
	if got := behind(t, s, Scope{}, "coverage", "production"); len(got) != 2 {
		t.Fatalf("coverage ignores the environment: %v", ids(got))
	}
}

func TestBehindRestrictedNeverReturnsHidden(t *testing.T) {
	hidden := gated(of("billing", rec(runrecord.KindImpact, "sha256:new", hoursAgo(2))), runrecord.VerdictBlocked, 3, 0)
	visible := gated(of("shop/orders", rec(runrecord.KindImpact, "sha256:new", hoursAgo(2))), runrecord.VerdictBlocked, 1, 0)
	hiddenOp := of("billing", held(promote(delivery.Failed, delivery.Verified, hoursAgo(1))))
	s := set(hidden, visible, hiddenOp, coverageAt(3, hoursAgo(1)))
	sc := restrictedScope(t)
	for _, m := range MetricNames {
		for _, r := range behind(t, s, sc, m, "") {
			if r.Service != "shop/orders" {
				t.Fatalf("%s returned %s", m, r.Service)
			}
		}
	}
	if got := behind(t, s, sc, "blocked", ""); len(got) != 1 {
		t.Fatalf("blocked = %v", ids(got))
	}
}

func TestBehindLeadTimeNeverReturnsHiddenPublish(t *testing.T) {
	promo := of("shop/orders", verifiedTo(digest('d'), hoursAgo(1)))
	s := set(published("billing", digest('d'), "", hoursAgo(5)), promo)
	sc := restrictedScope(t)
	if got := behind(t, s, sc, "leadTime", ""); len(got) != 0 {
		t.Fatalf("lead time records = %+v", got)
	}
	if lt := aggBy(s, "", sc).Totals.Environments[0].LeadTime; lt.Joined != 0 || lt.Unjoined != 1 {
		t.Fatalf("lead time = %+v", lt)
	}
}

func TestLeadTimeJoinIsPerService(t *testing.T) {
	ordersPub := published("orders", digest('d'), "", hoursAgo(5))
	catalogPub := published("catalog", digest('d'), "", hoursAgo(3))
	catalogPromo := of("catalog", verifiedTo(digest('d'), hoursAgo(1)))
	catalogPromo.Stage = &runrecord.StageRef{Namespace: "shop", Name: "prod", Cluster: "c2"}
	s := set(ordersPub, catalogPub, verifiedTo(digest('d'), hoursAgo(2)), catalogPromo)
	got := behind(t, s, Scope{}, "leadTime", "")
	if len(got) != 4 {
		t.Fatalf("records = %v", ids(got))
	}
	pairs := map[string]string{}
	for _, r := range got {
		if r.Kind == runrecord.KindPublish {
			pairs[r.Service] += "publish"
		} else {
			pairs[r.Service] += "promote"
		}
	}
	if pairs["orders"] != "promotepublish" && pairs["orders"] != "publishpromote" || len(pairs["catalog"]) != len("promotepublish") {
		t.Fatalf("pairs = %v", pairs)
	}
	if lt := agg(s).Totals.Environments[0].LeadTime; lt.Joined != 2 || *lt.P50Seconds != 7200 || *lt.P90Seconds != 10800 {
		t.Fatalf("lead time = %+v", lt)
	}
}

func TestBehindUnknownMetricErrors(t *testing.T) {
	_, err := Behind(set(), Query{Window: aggWindow}, Scope{}, aggNow, "usage", "")
	if err == nil || !strings.Contains(err.Error(), `"usage"`) || !strings.Contains(err.Error(), strings.Join(MetricNames, ", ")) {
		t.Fatalf("err = %v", err)
	}
}

func TestBehindSortedNewestFirst(t *testing.T) {
	a := gated(rec(runrecord.KindImpact, "sha256:a", hoursAgo(3)), runrecord.VerdictClear, 0, 0)
	b := gated(rec(runrecord.KindImpact, "sha256:b", hoursAgo(1)), runrecord.VerdictClear, 0, 0)
	c := gated(rec(runrecord.KindImpact, "sha256:c", hoursAgo(1)), runrecord.VerdictClear, 0, 0)
	got := ids(behind(t, set(a, b, c), Scope{}, "clear", ""))
	tied := []string{b.ID, c.ID}
	slices.Sort(tied)
	if want := append(tied, a.ID); !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}

func TestBehindIgnoresFutureAndOutOfWindow(t *testing.T) {
	future := gated(rec(runrecord.KindImpact, "sha256:f", aggNow.Add(time.Hour)), runrecord.VerdictClear, 0, 0)
	old := gated(rec(runrecord.KindImpact, "sha256:o", aggWindow.Since.Add(-time.Hour)), runrecord.VerdictClear, 0, 0)
	if got := behind(t, set(future, old), Scope{}, "clear", ""); len(got) != 0 {
		t.Fatalf("records = %v", ids(got))
	}
}

func TestMetricNamesHaveOneDefinitionEach(t *testing.T) {
	if len(behindMetrics) != len(MetricNames) {
		t.Fatalf("%d definitions for %d names", len(behindMetrics), len(MetricNames))
	}
	for _, m := range MetricNames {
		if behindMetrics[m] == nil {
			t.Fatalf("no definition for %s", m)
		}
	}
}

// TestBehindChangesIsEveryVerdict: changes lists the newest gate record of
// each change, clear, blocked and unverified alike: the bars of the verdict
// figure added up, and exactly what the three verdict metrics list together.
func TestBehindChangesIsEveryVerdict(t *testing.T) {
	a := gated(rec(runrecord.KindImpact, "sha256:a", hoursAgo(3)), runrecord.VerdictClear, 0, 0)
	b := gated(rec(runrecord.KindImpact, "sha256:b", hoursAgo(2)), runrecord.VerdictBlocked, 1, 0)
	c := gated(rec(runrecord.KindImpact, "sha256:c", hoursAgo(1)), runrecord.VerdictUnverified, 0, 0)
	s := set(a, b, c)
	got := ids(behind(t, s, Scope{}, "changes", ""))
	var each []string
	for _, m := range []string{"clear", "blocked", "unverified"} {
		each = append(each, ids(behind(t, s, Scope{}, m, ""))...)
	}
	slices.Sort(each)
	sorted := slices.Clone(got)
	slices.Sort(sorted)
	if len(got) != 3 || !slices.Equal(sorted, each) {
		t.Fatalf("changes = %v, verdicts = %v", got, each)
	}
}

// Round 3 W09 (RC13): the Promotions figure, the change failure rate and their
// drills count one set: Behind lists exactly the records Aggregate counts.
func TestBehindDeliveryFiguresCountTheAggregateSet(t *testing.T) {
	s := behindFixture()
	promotes, bad := 0, 0
	for _, e := range aggBy(s, "", Scope{}).Totals.Environments {
		promotes += e.Failed.Of
		bad += e.Failed.Count + e.RolledBack.Count
	}
	if got := behind(t, s, Scope{}, "promotions", ""); len(got) != promotes || promotes == 0 {
		t.Fatalf("promotions drill = %d records, the figure counts %d", len(got), promotes)
	}
	if got := behind(t, s, Scope{}, "changeFailures", ""); len(got) != bad || bad < 2 {
		t.Fatalf("change failures drill = %d records, the rate counts %d", len(got), bad)
	}
}

// TestChangeFailureCountsEachChangeOnce (R7-03, RC13): a promote that
// failed and the rollback that undid it (its from is the promote's to, on
// the same Stage) are one change failure, in the rate and in its drill; a
// rollback that undoes a promote that succeeded still counts.
func TestChangeFailureCountsEachChangeOnce(t *testing.T) {
	failed := promote(delivery.Failed, delivery.Unverified, hoursAgo(5))
	failed.To = digest('f')
	undo := op(opRollback, delivery.Succeeded, "", hoursAgo(4))
	undo.From = digest('f')
	ok := verifiedTo(digest('g'), hoursAgo(3))
	undoOK := op(opRollback, delivery.Succeeded, "", hoursAgo(2))
	undoOK.From = digest('g')
	s := set(failed, undo, ok, undoOK)
	prod := agg(s).Totals.Environments[0]
	recs, err := Behind(s, Query{Window: Window{Since: aggNow.Add(-DefaultWindow), Until: aggNow}}, Scope{}, aggNow, "changeFailures", "")
	if err != nil || prod.ChangeFailures.Count != 2 || prod.ChangeFailures.Of != 2 || len(recs) != 2 {
		t.Fatalf("change failures %+v, drill %d (%v): want 2 of 2 promotions", prod.ChangeFailures, len(recs), err)
	}
	if slices.ContainsFunc(recs, func(r runrecord.Record) bool { return r.ID == undo.ID }) {
		t.Fatal("the rollback of a failed promote counts the failure twice")
	}
}

// TestBackupsAreADataStoreFigure (R7-03): the backups figure counts the
// backup operations its drill lists, and how many succeeded.
func TestBackupsAreADataStoreFigure(t *testing.T) {
	s := set(op(opBackup, delivery.Succeeded, "", hoursAgo(3)), op(opBackup, delivery.Failed, "", hoursAgo(2)), promote(delivery.Succeeded, delivery.Verified, hoursAgo(1)))
	prod := agg(s).Totals.Environments[0]
	if got := len(behind(t, s, Scope{}, "backups", "production")); got != 2 || prod.Backups.Of != 2 || prod.Backups.Count != 1 {
		t.Fatalf("backups %+v, drill %d", prod.Backups, got)
	}
}

// TestLeadSecondsAreTheRowsOfTheLeadTimeFigure (R7-03, RC13): each joined
// promotion's own lead, the same join the figure counts, narrowed by
// environment; LeadTimeOf ranks them as the aggregate does.
func TestLeadSecondsAreTheRowsOfTheLeadTimeFigure(t *testing.T) {
	promo := verifiedTo(digest('d'), hoursAgo(2))
	s := set(published("orders", digest('d'), "", hoursAgo(5)), promo)
	q := Query{Window: Window{Since: aggNow.Add(-DefaultWindow), Until: aggNow}}
	p := Prepare(s, Scope{}, aggNow)
	if got := p.LeadSeconds(q, ""); len(got) != 1 || got[promo.ID] != 3*3600 {
		t.Fatalf("leads = %v", got)
	}
	if got := p.LeadSeconds(q, "nowhere"); len(got) != 0 {
		t.Fatalf("another environment's leads = %v", got)
	}
	if lt := LeadTimeOf([]int64{7200, 10800}, 1); *lt.P50Seconds != 7200 || *lt.P90Seconds != 10800 || lt.Unjoined != 1 {
		t.Fatalf("lead time = %+v", lt)
	}
}

// TestChangeFailureWithoutAStageIsOneFailure: a failed promote known only by
// its environment (no Stage) still counts once.
func TestChangeFailureWithoutAStageIsOneFailure(t *testing.T) {
	r := promote(delivery.Failed, delivery.Unverified, hoursAgo(1))
	r.Stage, r.Environment, r.To = nil, "production", digest('f')
	if got := changeFailureRecords([]*Entry{{Record: r}}); len(got) != 1 {
		t.Fatalf("change failures = %d", len(got))
	}
}

// TestBehindEnvironmentUnknownKeepsGateRecordsNamingNone: a gate record that
// names no environment is never dropped silently: the all-environments view
// counts it, the EnvironmentUnknown bucket holds it, and no named environment
// (prod) counts it.
func TestBehindEnvironmentUnknownKeepsGateRecordsNamingNone(t *testing.T) {
	named := gated(rec(runrecord.KindImpact, "sha256:a", hoursAgo(2)), runrecord.VerdictClear, 0, 0)
	named.Environment = "prod"
	none := gated(rec(runrecord.KindImpact, "sha256:b", hoursAgo(3)), runrecord.VerdictBlocked, 1, 0)
	s := set(named, none)
	for env, want := range map[string]int{"": 2, "prod": 1, EnvironmentUnknown: 1, "dev": 0} {
		if got := behind(t, s, Scope{}, "changes", env); len(got) != want {
			t.Errorf("changes in %q = %v, want %d", env, ids(got), want)
		}
	}
	if got := behind(t, s, Scope{}, "changes", EnvironmentUnknown); got[0].ID != none.ID {
		t.Errorf("the unknown bucket holds %v, not the record naming no environment", ids(got))
	}
	g := aggBy(s, "environment", Scope{}).Groups
	if len(g) != 2 || g[0].Key != "prod" || g[1].Key != EnvironmentUnknown || g[1].Label != "environment unknown" {
		t.Errorf("groups by environment = %+v", g)
	}
}
