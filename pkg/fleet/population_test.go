package fleet

import (
	"slices"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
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
	if q.Memo("k", compute) != 1 || q.Memo("k", compute) != 1 || (&Query{}).Memo("k", compute) != 2 {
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
			t.Errorf("expiring %s is no exception in force", k)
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

func TestQueryRoutesBehind(t *testing.T) {
	gw, api := NewServiceKey("gw"), NewServiceKey("api")
	snap := &FleetSnapshot{
		Services: map[ServiceKey]*ServiceRecord{gw: {Key: gw, Name: "gw", Revisions: []RevisionKey{"g"}}, api: {Key: api, Name: "api", Revisions: []RevisionKey{"a"}}},
		Revisions: map[RevisionKey]*ContractRevision{
			"g": {Key: "g", ServiceKey: gw, Version: "1.0.0", Contract: &contract.Contract{Configurations: []contract.Configuration{{Name: "gateway", Values: map[string]any{"listeners": []any{}}}}}},
			"a": {Key: "a", ServiceKey: api, Version: "1.0.0", Contract: &contract.Contract{Configurations: []contract.Configuration{{Name: "http-route-gw-api", Values: map[string]any{"gateway": "gw"}}}}},
		}}
	q := NewQuery(snap)
	if got := q.RoutesBehind(gw); len(got) != 1 || got[0].Service != "api" {
		t.Errorf("RoutesBehind(gw) = %+v", got)
	}
	if got := q.RoutesBehind("nope"); got != nil {
		t.Errorf("an unknown service routes %+v", got)
	}
}
