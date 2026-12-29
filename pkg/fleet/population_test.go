package fleet

import (
	"maps"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// TestPopulations: the unpaged populations the served facts (pkg/facts) count
// are the rows the paged lists hold, and a filter a list refuses is refused.
func TestPopulations(t *testing.T) {
	q := securityFleet(t)
	keys, err := q.EntityKeys(EntityFilter{Kinds: []EntityKind{KindService}})
	if err != nil || len(keys) == 0 {
		t.Fatalf("EntityKeys = %v, %v", keys, err)
	}
	if _, err := q.EntityKeys(EntityFilter{Kinds: []EntityKind{KindRepository}, BusinessDomain: "x"}); err == nil {
		t.Error("a filter the kind does not take is refused")
	}
	items, err := q.AttentionItems(AttentionFilter{Limit: 1})
	if err != nil || len(items) != len(q.collectAttention()) {
		t.Fatalf("AttentionItems = %d items, %v; the fleet holds %d", len(items), err, len(q.collectAttention()))
	}
	if _, err := q.AttentionItems(AttentionFilter{Severity: "bogus"}); err == nil {
		t.Error("a severity no item has is refused")
	}
	n := 0
	compute := func() any { n++; return n }
	first, again := q.Memo("k", compute), q.Memo("k", compute)
	if first != 1 || again != 1 || (&Query{}).Memo("k", compute) != 2 {
		t.Error("Memo computes once per query, and every time on a bare query")
	}
	q.repos = func() map[string]*repositoryEntry {
		return map[string]*repositoryEntry{"r": {key: "github.com/acme/r", services: map[ServiceKey]bool{"svc": true}}}
	}
	if got := q.RepositoryOf(); len(got) != 1 || !slices.Equal(got["svc"], []string{"github.com/acme/r"}) {
		t.Errorf("RepositoryOf = %v", got)
	}
}

func TestWorstSeverity(t *testing.T) {
	got := WorstSeverity([]AttentionItem{{Service: "a", Severity: severityWarning}, {Service: "a", Severity: severityError}, {Service: "a", Severity: severityWarning},
		{Service: "b", Severity: severityWarning}, {Service: "c", Severity: severityInfo}, {Severity: severityError}})
	if want := map[string]string{"a": severityError, "b": severityWarning}; len(got) != len(want) || got["a"] != want["a"] || got["b"] != want["b"] {
		t.Errorf("WorstSeverity = %v, want %v", got, want)
	}
}

func TestInferredAccepted(t *testing.T) {
	src := xbucket(2)
	q := offFleet(t, []RawRevision{offAccepted("xbucket", "1.0.0", offRoot+"/a", fromOf(src))}, []RawRevision{src}, []OfferingObservation{freshObs("xbucket")})
	accepted := q.InferredAccepted()
	if !accepted(string(xbucketKey)) || accepted("nope") {
		t.Errorf("accepted(xbucket) = %v, accepted(nope) = %v", accepted(string(xbucketKey)), accepted("nope"))
	}
	q = offFleet(t, nil, []RawRevision{xbucket(2)}, []OfferingObservation{freshObs("xbucket")})
	if q.InferredAccepted()(string(xbucketKey)) {
		t.Error("an offering nobody accepted reads accepted")
	}
}

func TestSecurityRowsExpiringSoon(t *testing.T) {
	q := securityFleet(t)
	now := fixedNow()
	for _, tg := range q.snap.Targets {
		if r := q.snap.Revisions[tg.ContractRevision]; r != nil && r.evidence != nil {
			r.exceptions = []vuln.Exception{{ID: "CVE-2026-0009", Until: now.Add(30 * 24 * time.Hour), Signer: "ana"}, {ID: "CVE-2026-0008", Until: now.Add(24 * time.Hour), Signer: "ana"}}
		}
	}
	adv, car, exc, soon, judged := q.SecurityRows(now, nil)
	if !judged || len(adv) == 0 || len(car) == 0 || len(exc) < 2 || len(soon) == 0 || len(soon) >= len(exc) {
		t.Fatalf("SecurityRows = %v %v %v %v %v", adv, car, exc, soon, judged)
	}
	for _, k := range soon {
		if !slices.Contains(exc, k) {
			t.Errorf("expiring %v is no exception in force", k)
		}
	}
	checkSecurityRowsInLensOrder(t, q, now, adv, exc)
}

// checkSecurityRowsInLensOrder holds the security rows in the lens's order,
// so its list pages them: the advisories worst first and the exceptions the
// soonest to expire first, as the overview's bounded lists hold them, each
// row with every field the lens draws of it.
func checkSecurityRowsInLensOrder(t *testing.T, q *Query, now time.Time, adv []OverviewAdvisory, exc []OverviewException) {
	t.Helper()
	o := q.overviewSecurity(now)
	for i, a := range o.Advisories {
		if adv[i] != a {
			t.Errorf("advisory row %d is %+v, the lens lists %+v there", i, adv[i], a)
		}
	}
	for i, e := range o.Exceptions {
		if exc[i] != e {
			t.Errorf("exception row %d is %+v, the lens lists %+v there", i, exc[i], e)
		}
	}
}

func TestAffectedDependents(t *testing.T) {
	q := securityFleet(t)
	deps, err := q.AffectedDependents(AffectedQuery{Query: "CVE-2026-0001"})
	if err != nil || len(deps) != 2 {
		t.Fatalf("AffectedDependents = %v, %v (the summary counts 2 consumers)", deps, err)
	}
	if _, err := q.AffectedDependents(AffectedQuery{Query: "openssl@not a range"}); err == nil {
		t.Error("a bad query is refused")
	}
}

// TestQueryRoutesBehind: a gateway's routes are the uses that name it
// (routesBehind over the service references), read by key.
// TestWorstSeverityIsMarkOfEachService: WorstSeverity, folding each
// service's worst item by index, is MarkOf over each service's items, on
// generated items of every severity, category and unknown severity alike.
func TestWorstSeverityIsMarkOfEachService(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	sevs := []string{severityError, severityWarning, severityInfo, "odd", ""}
	cats := append(AttentionCategoriesList(), "odd")
	for range 200 {
		items := make([]AttentionItem, r.IntN(40))
		per := map[string][]AttentionItem{}
		for i := range items {
			items[i] = AttentionItem{Service: string(rune('a' + r.IntN(4))), Severity: sevs[r.IntN(len(sevs))], Category: cats[r.IntN(len(cats))]}
			if r.IntN(6) == 0 {
				items[i].Service = ""
			}
			if items[i].Service != "" {
				per[items[i].Service] = append(per[items[i].Service], items[i])
			}
		}
		want := map[string]string{}
		for svc, its := range per {
			if w := MarkOf(its); w != "" {
				want[svc] = w
			}
		}
		if got := WorstSeverity(items); !maps.Equal(got, want) {
			t.Fatalf("WorstSeverity(%+v) = %v, want %v", items, got, want)
		}
	}
}

// TestRoutesBehindReadsTheMemo: a caller list reads a service's routes per
// change consumer (pkg/facts Callers), so once the query has read the
// service references, asking a service nothing sends to allocates nothing:
// never every relationship and every service's newest revision again.
func TestRoutesBehindReadsTheMemo(t *testing.T) {
	q := NewQuery(routesFleet(t, `{"properties":{"gateway":{"type":"string","x-pacto-service":"gateway"}}}`))
	shop := NewServiceKeyDomain("reg.io/acme", "shop")
	q.RoutesBehind(shop)
	if n := testing.AllocsPerRun(10, func() { q.RoutesBehind(shop) }); n != 0 {
		t.Errorf("RoutesBehind of a service nothing sends to allocated %v times per call", n)
	}
}

func TestQueryRoutesBehind(t *testing.T) {
	q := NewQuery(routesFleet(t, `{"properties":{"gateway":{"type":"string","x-pacto-service":"gateway"}}}`))
	if got := q.RoutesBehind(NewServiceKeyDomain("reg.io/acme", "edge-gw")); len(got) != 2 || got[0].Service != "shop" {
		t.Errorf("RoutesBehind(gw) = %+v", got)
	}
	if got := q.RoutesBehind("nope"); got != nil {
		t.Errorf("an unknown service routes %+v", got)
	}
}

// TestOneMarkRule: a map node's mark, its group's error and warning counts and
// WorstSeverity over the fleet's items are one rule (worstItem through
// MarkOf): every service node of every group is marked as WorstSeverity marks
// it, and a group counts exactly the nodes so marked.
func TestOneMarkRule(t *testing.T) {
	for name, q := range map[string]*Query{"map": defaultMapFleet(t), "security": securityFleet(t)} {
		marks := WorstSeverity(q.collectAttention())
		m := mustMap(t, q, MapQuery{})
		if len(marks) == 0 {
			t.Fatalf("%s: the fixture marks no service", name)
		}
		for _, g := range m.Groups {
			page := mustNodes(t, q, MapNodesQuery{Group: g.Key, Limit: 5000})
			errs, warns := 0, 0
			for _, n := range page.Nodes {
				want := marks[n.Key]
				if got := MarkOf([]AttentionItem{{Severity: n.Severity}}); got != want {
					t.Errorf("%s %s: node mark %q, WorstSeverity %q", name, n.Key, got, want)
				}
				errs += map[bool]int{true: 1}[want == severityError]
				warns += map[bool]int{true: 1}[want == severityWarning]
			}
			if !page.Truncated && (g.Attention.Errors != errs || g.Attention.Warnings != warns) {
				t.Errorf("%s group %s: counts %d/%d, its nodes' marks %d/%d", name, g.Key, g.Attention.Errors, g.Attention.Warnings, errs, warns)
			}
		}
	}
	if MarkOf(nil) != "" || MarkOf([]AttentionItem{{Severity: severityInfo}}) != "" {
		t.Error("an info item or none marks nothing")
	}
}
