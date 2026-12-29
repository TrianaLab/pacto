package dashboard

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

func TestPageOf(t *testing.T) {
	all := []int{1, 2, 3, 4, 5}
	items, p := pageOf(all, 0, 0, 2)
	expect(t, fmt.Sprint(items) == "[1 2]" && p.Total == 5 && p.Limit == 2 && *p.NextOffset == 2, "the default page: %v %+v", items, p)
	items, p = pageOf(all, 4, 2, 10)
	expect(t, fmt.Sprint(items) == "[5]" && p.Offset == 4 && p.NextOffset == nil, "the last page: %v %+v", items, p)
	items, p = pageOf(all, 99, 2, 10)
	expect(t, fmt.Sprint(items) == "[5]" && p.Offset == 4, "past the end is the last page, never a dead end: %v %+v", items, p)
	items, p = pageOf([]int{}, 7, 0, 10)
	expect(t, len(items) == 0 && items != nil && p.Total == 0 && p.Offset == 0, "nothing to page: %v %+v", items, p)
	items, p = pageOf(all, 0, 500, 10)
	expect(t, len(items) == 5 && p.Limit == maxPage, "a limit is capped: %+v", p)
}

// Names give a tier label only; with no declared upstream they order by name,
// numbers in number order, never prod after test because of the words (SPEC 21).
func TestEnvironmentsListedNeverOrderByTier(t *testing.T) {
	var stages []delivery.StageObject
	for _, e := range []string{"prod-us", "env-10", "staging", "env-2", "test", "Development", "prod-eu", "preprod", "env-02", "a1b", "a1"} {
		stages = append(stages, stage(e, "x", "x", delivery.StageStatus{}))
	}
	envs, tiers := environmentsListed(stages)
	expect(t, strings.Join(envs, ",") == "Development,a1,a1b,env-02,env-2,env-10,preprod,prod-eu,prod-us,staging,test", "name order: %v", envs)
	expect(t, tiers["preprod"] == "test" && tiers["Development"] == "dev" && tiers["a1"] == "", "inferred tiers: %v", tiers)
	// prod is the one production predicate's (R15-fields): eu-prod is production, preprod and PROD (not canonical) are not
	expect(t, envTier("eu-prod") == "prod" && envTier("preprod") == "test" && envTier("PROD") == "" && envTier("QA") == "test" && envTier("books") == "", "tiers by name")
}

func TestMatches(t *testing.T) {
	expect(t, matches("", "x") && matches("  ", "x"), "no filter keeps everything")
	expect(t, matches("PAY", "ledger", "payments"), "a field contains it, ignoring case")
	expect(t, !matches("orders", "ledger", "payments"), "no field contains it")
}

// The change a rollback undid, ported from the dashboard's own rule.
func TestUndoneBy(t *testing.T) {
	d := func(n string) string { return "sha256:" + strings.Repeat(n, 64) }
	line := func(op, typ, from, to, finished string) delivery.HistoryEntry {
		return delivery.HistoryEntry{Operation: op, Type: "delivery.pacto.trianalab.io/" + typ, From: d(from), Finished: finished,
			Pointer: &delivery.PointerChange{Before: d(from), After: d(to)}}
	}
	rb := line("rb", "rollback", "2", "1", "t2")
	promote := line("op1", "promote", "1", "2", "t1")
	got := func(e *delivery.HistoryEntry) string {
		if e == nil {
			return ""
		}
		return e.Operation
	}
	expect(t, got(undoneBy([]delivery.HistoryEntry{promote, rb}, "op1", d("2"), "t1")) == "rb", "the rollback after it")
	noTime := rb
	noTime.Finished = ""
	expect(t, got(undoneBy([]delivery.HistoryEntry{noTime}, "op1", d("2"), "t1")) == "rb", "a line with no time")
	expect(t, got(undoneBy([]delivery.HistoryEntry{rb}, "op1", d("2"), "")) == "rb", "a change with no time")
	earlier := rb
	earlier.Finished = "t0"
	other := rb
	other.From = d("1")
	nameless := rb
	nameless.Operation = ""
	unmoved := rb
	unmoved.Pointer = nil
	for _, e := range []delivery.HistoryEntry{earlier, other, nameless, unmoved} {
		expect(t, undoneBy([]delivery.HistoryEntry{promote, e}, "op1", d("2"), "t1") == nil, "undid nothing: %+v", e)
	}
	// A moves to 4, B moves on to 5, C rolls B back to 4, D rolls C back to
	// 5: D starts from 4 but undid C, and A was never undone.
	abcd := []delivery.HistoryEntry{line("A", "promote", "3", "4", "t1"), line("B", "promote", "4", "5", "t2"),
		line("C", "rollback", "5", "4", "t3"), line("D", "rollback", "4", "5", "t4")}
	expect(t, undoneBy(abcd, "A", d("4"), "t1") == nil, "A moved on, not undone")
	expect(t, got(undoneBy(abcd, "B", d("5"), "t2")) == "C", "C undid B")
	expect(t, got(undoneBy(abcd, "C", d("4"), "t3")) == "D", "D undid C")
}

func page(v any) map[string]any { return v.(map[string]any) }

// needs is a board answer's failed, frozen and waiting counts.
func needs(envs map[string]any) string {
	c := page(envs["counts"])
	return fmt.Sprint(c["failed"], c["frozen"], c["waiting"])
}

// The environments board pages services on the server, keeps every column on
// every page and filters with q, environment and tier.
func TestDeliveryEnvironmentsPage(t *testing.T) {
	f := sampleCluster("acme:team-checkout")
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)

	_, envs := call(t, http.MethodGet, base+"/api/delivery/environments?limit=1&offset=1", nil)
	p := page(envs["page"])
	expect(t, p["total"] == float64(3) && p["offset"] == float64(1) && p["nextOffset"] == float64(2), "services are paged: %v", p)
	rows := envs["environments"].([]any)
	expect(t, len(rows) == 1 && page(rows[0])["service"] == "orphan", "only the page's Stages: %v", rows)
	expect(t, strings.Join(toStrings(envs["environmentNames"]), ",") == "books,other,prod", "every column on every page, by name when no Stage declares an upstream: %v", envs["environmentNames"])
	expect(t, needs(envs) == "0 3 0", "the counts are over every page, one state per Stage (a frozen Stage with a held change counts frozen, as byEnvironment does): %v", envs["counts"])
	f.stages[1].Status.Pointer = dNext // ledger runs the digest that failed there
	_, envs = call(t, http.MethodGet, base+"/api/delivery/environments?limit=1", nil)
	expect(t, needs(envs) == "1 2 0", "a Stage running a failed digest counts as failed, and only failed: %v", envs["counts"])
	f.stages[1].Status.Pointer = ""
	_, envs = call(t, http.MethodGet, base+"/api/delivery/environments?q=LED", nil)
	expect(t, len(envs["environments"].([]any)) == 1 && strings.Join(toStrings(envs["environmentNames"]), ",") == "books", "q filters services: %v", envs)

	expect(t, fmt.Sprint(envs["environmentTiers"]) == "map[]", "q narrowed to books, which has no tier: %v", envs["environmentTiers"])
	_, envs = call(t, http.MethodGet, base+"/api/delivery/environments?environment=other", nil)
	rows = envs["environments"].([]any)
	expect(t, len(rows) == 1 && page(rows[0])["service"] == "orphan" && page(envs["page"])["total"] == float64(1), "only services with a Stage there: %v", envs)
	expect(t, strings.Join(toStrings(envs["environmentNames"]), ",") == "books,other,prod", "the columns to pick from stay: %v", envs["environmentNames"])
	expect(t, fmt.Sprint(envs["environmentTiers"]) == "map[prod:prod]", "the tiers names say: %v", envs["environmentTiers"])
	_, envs = call(t, http.MethodGet, base+"/api/delivery/environments?tier=prod", nil)
	rows = envs["environments"].([]any)
	expect(t, len(rows) == 1 && page(rows[0])["service"] == "payments", "only services with a prod Stage: %v", rows)
	_, envs = call(t, http.MethodGet, base+"/api/delivery/environments?tier=dev", nil)
	expect(t, len(envs["environments"].([]any)) == 0 && page(envs["page"])["total"] == float64(0), "no dev Stage: %v", envs)
	code, _ := call(t, http.MethodGet, base+"/api/delivery/environments?tier=nope", nil)
	expect(t, code == http.StatusUnprocessableEntity, "an unknown tier is refused: %d", code)

	f.stages[1].Status.Conditions = []delivery.Condition{{Type: "Ready", Status: "False", Reason: "NoCandidateSource", Message: "the Stage names no candidates"}}
	_, envs = call(t, http.MethodGet, base+"/api/delivery/environments?q=ledger", nil)
	led := page(envs["environments"].([]any)[0])
	expect(t, led["ready"] == "False: NoCandidateSource" && led["readyMessage"] == "the Stage names no candidates", "why it cannot promote, in words: %v", led)
}

// Every other long delivery list pages on the server, keeps the newest change
// first and filters with q.
func TestDeliveryListsPage(t *testing.T) {
	f := thawed(sampleCluster("acme:team-checkout"))
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	_, pub := call(t, http.MethodGet, base+"/api/delivery/published?limit=2", nil)
	expect(t, len(pub["services"].([]any)) == 2 && page(pub["page"])["total"] == float64(3), "published services are paged: %v", pub["page"])
	_, pub = call(t, http.MethodGet, base+"/api/delivery/published?q=pay", nil)
	expect(t, len(pub["services"].([]any)) == 1 && page(pub["services"].([]any)[0])["service"] == "payments", "q filters services: %v", pub)

	_, inbox := call(t, http.MethodGet, base+"/api/delivery/inbox?limit=1&held=1", nil)
	expect(t, names(inbox["held"]) == "anyone:accept-unknown" && page(inbox["heldPage"])["total"] == float64(2), "held is paged: %v", inbox)
	expect(t, page(inbox["frozenPage"])["total"] == float64(1) && page(inbox["erroredPage"])["total"] == float64(1), "each section has its page: %v", inbox)
	expect(t, inbox["heldShared"] == float64(0), "no held change names more than one team: %v", inbox["heldShared"])
	_, inbox = call(t, http.MethodGet, base+"/api/delivery/inbox?q=orphan", nil)
	expect(t, len(inbox["held"].([]any)) == 0 && len(inbox["frozen"].([]any)) == 1, "q filters every section: %v", inbox)

	_, au := call(t, http.MethodGet, base+"/api/delivery/autonomy?limit=1&q=pay", nil)
	expect(t, len(au["stages"].([]any)) == 1 && page(au["page"])["total"] == float64(1), "Stages are paged and filtered: %v", au)
	expect(t, page(au["blockersPage"])["total"] == float64(0), "blockers are filtered too: %v", au["blockersPage"])
	_, au = call(t, http.MethodGet, base+"/api/delivery/autonomy?limit=1", nil)
	expect(t, au["canMoveUp"] == float64(0), "counted over every page: %v", au["canMoveUp"])
}

// History across Stages pages the Stages and shows the newest changes of
// each; one Stage pages its changes, newest first.
func TestDeliveryHistoryPages(t *testing.T) {
	f := sampleCluster("acme:team-checkout")
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	var entries []delivery.HistoryEntry
	for i := 1; i <= 12; i++ {
		entries = append(entries, delivery.HistoryEntry{Seq: int64(i), Operation: fmt.Sprintf("op-%d", i), Actor: map[bool]string{true: "carol", false: "bot"}[i%2 == 0]})
	}
	f.history = &delivery.History{Stage: delivery.StageNow{Name: "payments"}, Completeness: "complete", Entries: entries,
		Problems: []string{"seq 3 is missing", "seq 5 is missing"}, Unreadable: []string{"sha256:x: not signed"}}
	_, h := call(t, http.MethodGet, base+"/api/delivery/history?limit=2", nil)
	hs := h["histories"].([]any)
	// The summary carries how many problems a Stage has, never the lists themselves.
	expect(t, page(hs[0])["problems"] == nil && page(hs[0])["unreadable"] == nil &&
		page(hs[0])["problemCount"] == float64(2) && page(hs[0])["unreadableCount"] == float64(1), "summary counts only: %v", hs[0])
	expect(t, len(hs) == 2 && page(h["page"])["total"] == float64(3) && page(hs[0])["namespace"] == "books", "Stages in order, paged: %v", h["page"])
	expect(t, fmt.Sprint(h["counts"]) == "map[frozen:3 waiting:0]", "the counts are over every page: %v", h["counts"])
	_, h = call(t, http.MethodGet, base+"/api/delivery/history?q=PAY", nil)
	expect(t, page(h["page"])["total"] == float64(1), "q filters Stages: %v", h["page"])
	first := page(hs[1])
	got := first["entries"].([]any)
	expect(t, len(got) == historyRecent && page(got[0])["operation"] == "op-12" && page(first["entriesPage"])["total"] == float64(12),
		"the newest changes of each Stage: %v", first["entriesPage"])
	_, h = call(t, http.MethodGet, base+"/api/delivery/history?namespace=prod&stage=payments&limit=4&offset=4&q=carol", nil)
	one := page(h["histories"].([]any)[0])
	got = one["entries"].([]any)
	expect(t, h["counts"] == nil, "one Stage has no counts: %v", h["counts"])
	expect(t, len(one["problems"].([]any)) == 2 && len(one["unreadable"].([]any)) == 1 && one["problemCount"] == float64(2),
		"one Stage keeps its lists: %v", one)
	expect(t, len(got) == 2 && page(got[0])["operation"] == "op-4" && page(one["entriesPage"])["total"] == float64(6),
		"one Stage pages its changes, filtered, newest first: %v", one["entriesPage"])
}

// History paged by change counts changes, not Stages: the rows on a page
// equal the page's range, newest first across every Stage (delivery-09).
func TestDeliveryHistoryPagesByChange(t *testing.T) {
	f := sampleCluster("acme:team-checkout")
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	var entries []delivery.HistoryEntry
	for i := 1; i <= 4; i++ {
		entries = append(entries, delivery.HistoryEntry{Seq: int64(i), Operation: fmt.Sprintf("op-%d", i), Finished: fmt.Sprintf("2026-12-0%dT10:00:00Z", i)})
	}
	entries[0].Outcome, entries[1].Outcome, entries[1].Verification, entries[2].Outcome = delivery.Failed, delivery.Succeeded, delivery.Verified, delivery.Succeeded
	entries = append(entries, delivery.HistoryEntry{Seq: 5, Operation: "op-untimed"})
	f.history = &delivery.History{Stage: delivery.StageNow{Name: "payments"}, Completeness: "complete", Entries: entries}
	rows := func(h map[string]any) (ops []string) {
		for _, sh := range h["histories"].([]any) {
			for _, e := range page(sh)["entries"].([]any) {
				ops = append(ops, page(e)["operation"].(string))
			}
		}
		return ops
	}
	// three Stages share the fake's five changes: fifteen changes in all
	_, h := call(t, http.MethodGet, base+"/api/delivery/history?changes=true&limit=4", nil)
	got := rows(h)
	expect(t, page(h["page"])["total"] == float64(15) && len(got) == 4, "a page holds as many changes as its range: %v %v", h["page"], got)
	slices.Sort(got) // each history holds its own changes; the page as a whole is the newest four
	expect(t, fmt.Sprint(got) == "[op-3 op-4 op-4 op-4]", "newest first across the Stages: %v", got)
	expect(t, fmt.Sprint(h["counts"]) == "map[frozen:3 refused:3 unfinished:6 unverified:3 verified:3 waiting:0]", "outcomes are counted over every page: %v", h["counts"])
	sh := page(h["histories"].([]any)[0])
	expect(t, page(sh["entriesPage"])["total"] == float64(5) && page(sh["entriesPage"])["limit"] == float64(2), "entriesPage says how many of the Stage's changes are here: %v", sh["entriesPage"])
	_, h = call(t, http.MethodGet, base+"/api/delivery/history?changes=true&limit=4&offset=12", nil)
	got = rows(h)
	expect(t, fmt.Sprint(got) == "[op-untimed op-untimed op-untimed]" && len(h["histories"].([]any)) == 3, "an untimed change comes last: %v", got)
	code, _ := call(t, http.MethodGet, base+"/api/delivery/history?changes=true&at=2h", nil)
	expect(t, code == http.StatusBadRequest, "at takes no changes: %d", code)
}

// A concluded change says which rollback undid it, read from its Stage's
// history; a history that cannot be read leaves it out.
func TestOperationUndoneBy(t *testing.T) {
	done := delivery.OperationStatus{Phase: delivery.PhaseConcluded, Outcome: delivery.Failed, Applied: true,
		Pointer: delivery.PointerChange{Before: dRun, After: dNext}}
	f := &fakeDelivery{caller: person(), stages: []delivery.StageObject{stage("prod", "payments", "payments", delivery.StageStatus{})},
		ops: []delivery.OperationObject{operation("prod", "done", "payments", done)},
		history: &delivery.History{Entries: []delivery.HistoryEntry{{Operation: "done", From: dRun, Pointer: &delivery.PointerChange{After: dNext}},
			{Operation: "rb", Type: delivery.TypeRollback, From: dNext, Pointer: &delivery.PointerChange{After: dRun}}}}}
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	_, out := call(t, http.MethodGet, base+"/api/delivery/operations/prod/done", nil)
	expect(t, out["undoneBy"] != nil && page(out["undoneBy"])["operation"] == "rb", "undone by: %v", out["undoneBy"])
	f.historyErr = fmt.Errorf("gone")
	_, out = call(t, http.MethodGet, base+"/api/delivery/operations/prod/done", nil)
	_, has := out["undoneBy"]
	expect(t, !has, "an unreadable history says nothing: %v", out)
}

// A row that offers nothing asks no access review, so a reader's board costs
// none; a namespace RBAC refuses loses its actions.
func TestNarrowRowsAsksOnlyForAnAction(t *testing.T) {
	f := &fakeDelivery{deny: map[string]bool{"create operations team-b": true}}
	promote := []delivery.Offer{{Action: "promote", Available: true, Reason: "promotes 1.1.0"}}
	freeze := []delivery.Offer{{Action: "freeze", Available: true, Reason: "freezes the Stage on 1.0.0"}}
	rows := []EnvironmentRow{{StageRow: delivery.StageRow{Namespace: "team-a", Actions: []string{"promote"}, Offers: promote}},
		{StageRow: delivery.StageRow{Namespace: "team-b", Actions: []string{"unfreeze"}, Offers: freeze}},
		{StageRow: delivery.StageRow{Namespace: "team-c", Actions: []string{}}},
		{StageRow: delivery.StageRow{Namespace: "team-d", Actions: []string{}, Offers: []delivery.Offer{{Action: "promote", Reason: "no"}}}}}
	narrowRows(context.Background(), f, rows, delivery.ClassHuman, delivery.AccessMemo(nil, f.WorkloadAccess))
	if len(rows[0].Actions) != 1 || len(rows[1].Actions) != 0 || f.cans.Load() != 2 || f.accesses.Load() != 0 {
		t.Errorf("rows %v, %d reviews", rows, f.cans.Load())
	}
	if o := rows[1].Offers[0]; o.Available || o.Reason != "your Kubernetes RBAC does not let you create Operations in team-b" {
		t.Errorf("a refused namespace's offers say why: %+v", o)
	}
}

// service is an exact match: one call returns exactly that service's Stages,
// however many services contain the name, and intersects with q.
func TestEnvironmentsServiceFilter(t *testing.T) {
	f := &fakeDelivery{caller: person(), stages: []delivery.StageObject{
		stage("prod", "orders", "orders", delivery.StageStatus{}),
		stage("dev", "orders", "orders", delivery.StageStatus{}),
		stage("prod", "orders-api", "orders-api", delivery.StageStatus{}),
	}}
	for n := range 250 {
		f.stages = append(f.stages, stage("prod", fmt.Sprintf("a-orders-%d", n), fmt.Sprintf("a-orders-%d", n), delivery.StageStatus{}))
	}
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)

	_, envs := call(t, http.MethodGet, base+"/api/delivery/environments?service=orders&limit=1", nil)
	rows := envs["environments"].([]any)
	expect(t, len(rows) == 2 && page(envs["page"])["total"] == float64(1), "only the orders Stages: %v", envs)
	for _, r := range rows {
		expect(t, page(r)["service"] == "orders", "never another service: %v", r)
	}
	_, envs = call(t, http.MethodGet, base+"/api/delivery/environments?service=orders&q=ORD", nil)
	expect(t, len(envs["environments"].([]any)) == 2, "service and a matching q intersect: %v", envs)
	_, envs = call(t, http.MethodGet, base+"/api/delivery/environments?service=orders&q=api", nil)
	expect(t, len(envs["environments"].([]any)) == 0 && page(envs["page"])["total"] == float64(0), "service and q intersect: %v", envs)
}

// TestEnvironmentsServiceDomainFilter: same-named services in two registry
// domains never share Stages; a Stage that names no domain matches either.
func TestEnvironmentsServiceDomainFilter(t *testing.T) {
	inDomain := func(env, domain string) delivery.StageObject {
		st := stage(env, "payments-"+env, "payments", delivery.StageStatus{})
		st.Spec.Service.Domain = domain
		return st
	}
	f := &fakeDelivery{caller: person(), stages: []delivery.StageObject{
		inDomain("a", "ghcr.io/a"), inDomain("b", "ghcr.io/b"), inDomain("any", ""),
	}}
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	for domain, want := range map[string][]string{"ghcr.io/a": {"a", "any"}, "ghcr.io/b": {"any", "b"}, "": {"any"}} {
		_, envs := call(t, http.MethodGet, base+"/api/delivery/environments?service=payments&domain="+url.QueryEscape(domain), nil)
		var got []string
		for _, r := range envs["environments"].([]any) {
			row := page(r)
			expect(t, row["domain"] == nil || row["domain"] == domain, "%q: row of another domain: %v", domain, row)
			got = append(got, row["environment"].(string))
		}
		slices.Sort(got)
		expect(t, slices.Equal(got, want), "%q: environments %v, want %v", domain, got, want)
	}
}

// History takes the same exact service and domain filter as the board: a
// longer name containing the service and another domain's Stage are left out,
// and a Stage that names no domain stays.
func TestDeliveryHistoryServiceFilter(t *testing.T) {
	inDomain := func(env, svc, domain string) delivery.StageObject {
		st := stage(env, svc+"-"+env, svc, delivery.StageStatus{})
		st.Spec.Service.Domain = domain
		return st
	}
	f := &fakeDelivery{caller: person(), stages: []delivery.StageObject{
		inDomain("a", "payments", "ghcr.io/a"), inDomain("b", "payments", "ghcr.io/b"), inDomain("any", "payments", ""),
		inDomain("a", "payments-api", "ghcr.io/a"),
	}}
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	for domain, want := range map[string][]string{"ghcr.io/a": {"a/payments-a", "any/payments-any"}, "": {"any/payments-any"}} {
		_, h := call(t, http.MethodGet, base+"/api/delivery/history?service=payments&domain="+url.QueryEscape(domain), nil)
		var got []string
		for _, x := range h["histories"].([]any) {
			got = append(got, page(page(x)["stage"])["name"].(string))
		}
		expect(t, slices.Equal(got, want) && page(h["page"])["total"] == float64(len(want)), "%q: Stages %v, want %v", domain, got, want)
	}
}

// since and until keep the changes that ran in the window, plus those with no
// time and those still in flight, before paging; a bad time is refused.
func TestDeliveryHistoryWindow(t *testing.T) {
	f := sampleCluster("acme:team-checkout")
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	f.history = &delivery.History{Stage: delivery.StageNow{Name: "payments"}, Completeness: "complete", Entries: []delivery.HistoryEntry{
		{Seq: 1, Operation: "before", Applied: "2026-11-01T08:00:00Z", Finished: "2026-11-01T09:00:00Z"},
		{Seq: 2, Operation: "timeless"},
		{Seq: 3, Operation: "inside", Applied: "2026-11-02T10:00:00Z", Finished: "2026-11-02T11:00:00Z"},
		{Seq: 4, Operation: "flight", Applied: "2026-11-01T08:00:00Z"},
		{Seq: 5, Operation: "after", Applied: "2026-11-04T10:00:00Z", Finished: "2026-11-04T11:00:00Z"},
	}}
	window := "&since=2026-11-02T00:00:00Z&until=2026-11-03T00:00:00Z"
	_, h := call(t, http.MethodGet, base+"/api/delivery/history?namespace=prod&stage=payments"+window, nil)
	one := page(h["histories"].([]any)[0])
	var ops []string
	for _, e := range one["entries"].([]any) {
		ops = append(ops, page(e)["operation"].(string))
	}
	expect(t, strings.Join(ops, ",") == "flight,inside,timeless" && page(one["entriesPage"])["total"] == float64(3),
		"in-window, in-flight and timeless changes, newest first: %v %v", ops, one["entriesPage"])
	expect(t, strings.Contains(one["note"].(string), "only changes between"), "the note says the list is windowed: %v", one["note"])
	// timed keeps what a timeline column counts: only a change timed inside.
	_, h = call(t, http.MethodGet, base+"/api/delivery/history?namespace=prod&stage=payments&timed=true"+window, nil)
	one = page(h["histories"].([]any)[0])
	expect(t, len(one["entries"].([]any)) == 1 && page(one["entries"].([]any)[0])["operation"] == "inside" && page(one["entriesPage"])["total"] == float64(1),
		"a slice holds only the change timed inside: %v", one)
	expect(t, page(one["timeline"])["totals"].(map[string]any)["other"] == float64(1), "its count is its list: %v", one["timeline"])
	_, h = call(t, http.MethodGet, base+"/api/delivery/history?until=2026-11-03T00:00:00Z", nil)
	first := page(h["histories"].([]any)[0])
	expect(t, page(first["entries"].([]any)[0])["operation"] == "flight" && page(first["entriesPage"])["total"] == float64(4),
		"each Stage's newest change is the newest in the window: %v", first)
	code, body := call(t, http.MethodGet, base+"/api/delivery/history?since=yesterday", nil)
	expect(t, code == http.StatusBadRequest && body["code"] == "ArgumentInvalid" && body["path"] == "since", "a bad since is refused: %d %v", code, body)
	code, _ = call(t, http.MethodGet, base+"/api/delivery/history?since=2h", nil)
	expect(t, code == http.StatusOK, "a duration before now is a since, as on the CLI and MCP: %d", code)
	code, body = call(t, http.MethodGet, base+"/api/delivery/history?until=soon", nil)
	expect(t, code == http.StatusBadRequest && strings.Contains(fmt.Sprint(body), "until"), "a bad until is refused: %d %v", code, body)
	code, body = call(t, http.MethodGet, base+"/api/delivery/history?since=2026-11-03T00:00:00Z&until=2026-11-02T00:00:00Z", nil)
	expect(t, code == http.StatusBadRequest && strings.Contains(fmt.Sprint(body), "The since time is after the until time"), "an inverted window is refused: %d %v", code, body)
}

// B7: without a stage, the timeline counts the Operations still in the
// cluster on the Stages that match, never one the caller cannot see; one
// Stage's timeline counts its whole history before q and paging.
func TestDeliveryHistoryTimeline(t *testing.T) {
	f := sampleCluster("acme:team-checkout")
	ago := func(h int) string { return time.Now().Add(-time.Duration(h) * time.Hour).UTC().Format(time.RFC3339) }
	for i := range f.ops {
		f.ops[i].Status.Times.Finished = ago(1)
	}
	f.ops = append(f.ops, operation("hidden", "unseen", "nowhere", delivery.OperationStatus{Phase: delivery.PhaseConcluded, Outcome: delivery.Failed,
		Times: delivery.Times{Finished: ago(1)}}))
	f.history = &delivery.History{Stage: delivery.StageNow{Name: "payments"}, Completeness: "complete", Entries: []delivery.HistoryEntry{
		{Operation: "a", Kind: delivery.RecordGap, Finished: ago(2)}, {Operation: "b", Outcome: delivery.Succeeded, Verification: delivery.Verified, Pointer: &delivery.PointerChange{After: dRun}, Finished: ago(3)}}}
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	_, h := call(t, http.MethodGet, base+"/api/delivery/history", nil)
	tl := page(h["timeline"])
	expect(t, len(tl["buckets"].([]any)) == delivery.TimelineBuckets, "twelve slices: %v", tl)
	tot := page(tl["totals"])
	// 3 held on payments, 2 errored on frozen Stages; the Operations on gone or
	// unseen Stages are not counted.
	expect(t, tot["held"] == float64(3) && tot["failed"] == float64(2) && tot["other"] == float64(0), "the cluster's changes: %v", tot)
	_, h = call(t, http.MethodGet, base+"/api/delivery/history?q=ledger", nil)
	expect(t, page(page(h["timeline"])["totals"])["failed"] == float64(1), "q narrows the timeline: %v", h["timeline"])
	_, h = call(t, http.MethodGet, base+"/api/delivery/history?namespace=prod&stage=payments&q=nothing-matches", nil)
	one := page(h["histories"].([]any)[0])
	tot = page(page(one["timeline"])["totals"])
	expect(t, h["timeline"] == nil && tot["missing"] == float64(1) && tot["released"] == float64(1), "one Stage's timeline is its own, before q: %v", one["timeline"])
}

// Publish: the counts are over every page; signed narrows the list, never
// the counts.
func TestPublishedCountsAndSignedFilter(t *testing.T) {
	f := sampleCluster("acme:team-checkout")
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	_, pub := call(t, http.MethodGet, base+"/api/delivery/published?limit=1", nil)
	want := "map[firstUnsigned:[] running:1 services:2 signed:2 tone:unknown unknown:1 unknownServices:1 unsigned:0 unsignedServices:0 versions:3]"
	expect(t, fmt.Sprint(pub["counts"]) == want, "payments' two published digests are signed; ledger's Stage has no candidate source, so its failed one is unknown: %v", pub["counts"])
	_, pub = call(t, http.MethodGet, base+"/api/delivery/published?signed=unknown", nil)
	svcs := pub["services"].([]any)
	expect(t, len(svcs) == 1 && page(svcs[0])["service"] == "ledger" && fmt.Sprint(pub["counts"]) == want, "only unknown versions: %v", svcs)
	_, pub = call(t, http.MethodGet, base+"/api/delivery/published?signed=no", nil)
	expect(t, len(pub["services"].([]any)) == 0, "no version is known unsigned: %v", pub["services"])
	_, pub = call(t, http.MethodGet, base+"/api/delivery/published?signed=yes", nil)
	svcs = pub["services"].([]any)
	expect(t, len(svcs) == 1 && len(page(svcs[0])["versions"].([]any)) == 2 && page(pub["page"])["total"] == float64(1), "only services whose every version is signed: %v", svcs)
}

// A version is unsigned only where an entry Stage can say Flux never
// verified it; a downstream Stage, one fed by records or a published list at
// its cap leaves it unknown, and status.offered makes it signed.
func TestPublishedSignatureNeverGuessesUnsigned(t *testing.T) {
	full := make([]string, delivery.MaxPublished)
	for i := range full {
		full[i] = fmt.Sprintf("sha256:%064d", i)
	}
	st := func(svc string, c delivery.Candidates, s delivery.StageStatus) delivery.StageObject {
		o := stage("prod", svc, svc, s)
		o.Spec.Candidates = c
		return o
	}
	oci := delivery.Candidates{OCIRepositoryRef: &delivery.LocalRef{Name: "oci"}}
	stages := []delivery.StageObject{
		st("entry", oci, delivery.StageStatus{Pointer: dRun, Published: []string{dNext}}),
		st("capped", oci, delivery.StageStatus{Pointer: dRun, Published: full}),
		st("downstream", delivery.Candidates{UpstreamStage: &delivery.StageRef{Name: "staging"}}, delivery.StageStatus{Pointer: dRun, Verified: []string{dNext}, Offered: []string{dNext}}),
		st("records", delivery.Candidates{UpstreamRecords: &delivery.RemoteStage{}}, delivery.StageStatus{Pointer: dRun}),
	}
	by, _ := publishedDigests(stages, "", "", "")
	got := map[string]string{}
	for svc, vs := range by {
		got[svc.Service+"/run"] = vs[dRun].Signature
		if v := vs[dNext]; v != nil {
			got[svc.Service+"/next"] = v.Signature
		}
	}
	want := map[string]string{"entry/run": "unsigned", "entry/next": "signed", "capped/run": "unknown",
		"downstream/run": "unknown", "downstream/next": "signed", "records/run": "unknown"}
	expect(t, maps.Equal(got, want), "%v", got)
	c := countPublished(by)
	expect(t, c.UnsignedServices == 1 && c.UnknownServices == 3 && c.Unsigned == 1 && c.Unknown == 3 && fmt.Sprint(c.FirstUnsigned) == "[entry]", "%+v", c)
	// every Stage here runs dRun, so every service counts as running, the way Delivery's map draws it
	expect(t, c.Running == 4, "running %d, want 4", c.Running)
}

// A service whose Stages name two domains is listed once per domain, so the
// lifecycle of each version asks the domain its Stages name.
func TestPublishedServicePerDomain(t *testing.T) {
	plain, scoped := stage("prod", "payments", "payments", delivery.StageStatus{Pointer: dRun}), stage("test", "payments", "payments", delivery.StageStatus{Pointer: dNext})
	scoped.Spec.Service.Domain = "acme"
	by, _ := publishedDigests([]delivery.StageObject{plain, scoped}, "", "", "")
	expect(t, len(by) == 2 && by[publishedKey{"payments", ""}][dRun] != nil && by[publishedKey{"payments", "acme"}][dNext] != nil, "%v", by)
	f := sampleCluster("acme:team-checkout")
	f.stages = []delivery.StageObject{plain, scoped}
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	_, pub := call(t, http.MethodGet, base+"/api/delivery/published", nil)
	svcs := pub["services"].([]any)
	expect(t, len(svcs) == 2 && svcs[0].(map[string]any)["domain"] == nil && svcs[1].(map[string]any)["domain"] == "acme", "%v", svcs)
}

// Autonomy: Stages per level over every page, every level present, a level
// the ladder does not know counted as none reported.
func TestAutonomyCountsByLevel(t *testing.T) {
	rows := []AutonomyStage{{Level: "advise"}, {Level: "advise"}, {Level: "autonomous"}, {Level: "warp"}, {}}
	expect(t, fmt.Sprint(countByLevel(rows)) == "[{observe 0} {advise 2} {auto-nonbreaking 0} {autonomous 1} { 2}]", "%v", countByLevel(rows))
	f := sampleCluster("acme:team-checkout")
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	_, au := call(t, http.MethodGet, base+"/api/delivery/autonomy?limit=1", nil)
	expect(t, len(au["byLevel"].([]any)) == 5, "every level: %v", au["byLevel"])
	// level opens exactly the Stages a card counts, and never narrows the tally.
	for _, l := range au["byLevel"].([]any) {
		lv := cmp.Or(page(l)["level"].(string), "none")
		_, got := call(t, http.MethodGet, base+"/api/delivery/autonomy?level="+lv, nil)
		expect(t, page(got["page"])["total"] == page(l)["stages"] && fmt.Sprint(got["byLevel"]) == fmt.Sprint(au["byLevel"]),
			"%s: %v of %v", lv, got["page"], l)
	}
	code, _ := call(t, http.MethodGet, base+"/api/delivery/autonomy?level=warp", nil)
	expect(t, code == http.StatusUnprocessableEntity, "an unknown level is refused: %d", code)
}

// service narrows the Stages and byLevel; level still does not narrow byLevel.
func TestAutonomyServiceFilter(t *testing.T) {
	f := sampleCluster("acme:team-checkout")
	base := startDelivery(t, f, (&authed{state: AuthState{SignedIn: true}}).auth(false, true), true, nil)
	want := "[map[level:observe stages:0] map[level:advise stages:1] map[level:auto-nonbreaking stages:0] map[level:autonomous stages:0] map[level: stages:0]]"
	_, au := call(t, http.MethodGet, base+"/api/delivery/autonomy?service=payments", nil)
	expect(t, fmt.Sprint(au["byLevel"]) == want && page(au["page"])["total"] == float64(1), "only payments: %v %v", au["byLevel"], au["page"])
	_, au = call(t, http.MethodGet, base+"/api/delivery/autonomy?service=payments&level=observe", nil)
	expect(t, fmt.Sprint(au["byLevel"]) == want && page(au["page"])["total"] == float64(0), "level narrows the Stages only: %v", au)
}

// A service's publisher line comes from the Stage of that service and
// domain that watches the registry: only the watch writes status.publisher.
func TestPublishedPublisherFromRegistryStage(t *testing.T) {
	ps := &delivery.PublisherStatus{Source: "rule", Verdicts: []delivery.PublisherVerdict{{Digest: dNext, Verdict: "accepted", Source: "rule"}}}
	flux := stage("prod", "flux", "payments", delivery.StageStatus{Publisher: &delivery.PublisherStatus{Source: "policy"}})
	flux.Spec.Candidates = delivery.Candidates{OCIRepositoryRef: &delivery.LocalRef{Name: "oci"}}
	watch := stage("test", "watch", "payments", delivery.StageStatus{Publisher: ps})
	watch.Spec.Candidates = delivery.Candidates{Registry: &delivery.RegistryCandidates{}}
	other := watch
	other.Spec.Service.Domain = "acme"
	stages := []delivery.StageObject{flux, watch}
	expect(t, publisherOf(stages, publishedKey{"payments", ""}) == ps, "the registry Stage's status, never a Flux-fed one")
	expect(t, publisherOf([]delivery.StageObject{flux, other}, publishedKey{"payments", ""}) == nil, "another domain's watch is not this service's")
	op := operation("prod", "t", "watch", held())
	op.Spec.Type, op.Spec.Params.Publisher = delivery.TypeTrust, &delivery.PublisherIdentity{Subject: "s", Issuer: "i"}
	expect(t, inboxItem(op).Publisher == op.Spec.Params.Publisher, "a trust item names the signer it asks about")
	// cold test 13 C8: an item names who proposed it and since when it waits, so a list orders by both
	op.Spec.Actor.User, op.Metadata.CreationTimestamp, op.Status.Times.Held = "alice", "2026-12-01T10:00:00Z", ""
	it := inboxItem(op)
	expect(t, it.Actor == "alice" && it.Since == cmp.Or(op.Status.Times.Admitted, "2026-12-01T10:00:00Z"), "item = %+v", it)
	op.Status.Times.Held = "2026-12-02T10:00:00Z"
	expect(t, inboxItem(op).Since == "2026-12-02T10:00:00Z", "a held item waits since it was held")
}
