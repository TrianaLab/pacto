package fleet

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// rowFleet is three offerings: postgresql (pg deprecated, team a; pg-ha
// supported, team b), cache (redis past sunset, team a) and queue (mq
// supported, team a, observed only besides). app consumes both postgresql
// providers, web consumes pg and redis.
func rowFleet(t *testing.T) *Query {
	t.Helper()
	pg := svc24("pg", "16.1.0", "postgresql")
	pg.Service.Owner, pg.Service.Lifecycle = contract.Owner{Team: "a"}, &contract.InterfaceLifecycle{Deprecated: "2026-01-01", Sunset: "2099-01-01"}
	ha := svc24("pg-ha", "1.0.0", "postgresql")
	ha.Service.Owner = contract.Owner{Team: "b"}
	redis := svc24("redis", "7.0.0", "cache")
	redis.Service.Owner, redis.Service.Lifecycle = contract.Owner{Team: "a"}, &contract.InterfaceLifecycle{Deprecated: "2025-01-01", Sunset: "2026-01-01"}
	mq := svc24("mq", "1.0.0", "queue")
	mq.Service.Owner = contract.Owner{Team: "a"}
	dep := func(name, rng string) contract.Dependency {
		return contract.Dependency{Name: name, Ref: "oci://" + acme + "/" + name, Required: true, Compatibility: rng}
	}
	app := svc24("app", "1.0.0", "")
	app.Dependencies = []contract.Dependency{dep("pg", "^16.0.0"), dep("pg-ha", "^1.0.0")}
	web := svc24("web", "1.0.0", "")
	web.Dependencies = []contract.Dependency{dep("pg", "^16.0.0"), dep("redis", "^7.0.0")}
	return buildDomainSnap(t, "oci", &Collection{
		Revisions: []RawRevision{ociRev(acme, pg, nil), ociRev(acme, ha, nil), ociRev(acme, redis, nil), ociRev(acme, mq, nil), ociRev(acme, app, nil), ociRev(acme, web, nil)},
	})
}

func offeringRows(t *testing.T, q *Query, f EntityFilter) map[string]EntityRef {
	t.Helper()
	f.Kinds = []EntityKind{KindOffering}
	l, err := q.Entities(f)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]EntityRef{}
	for _, r := range l.Entities {
		out[r.Key] = r
	}
	return out
}

func TestOfferingRowOwners(t *testing.T) {
	rows := offeringRows(t, rowFleet(t), EntityFilter{})
	if got := rows["postgresql"].Owner; got != "2 owners claim it" || got != ownersClaimLabel(2) {
		t.Errorf("postgresql owner = %q", got)
	}
	if got := rows["cache"].Owner; got != "a" {
		t.Errorf("cache owner = %q", got)
	}
	if got := rows["postgresql"].OwnerClaims; !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("postgresql owner claims = %v", got)
	}
	if got := rows["cache"].OwnerClaims; got != nil {
		t.Errorf("cache owner claims = %v, want none when one owner claims it", got)
	}
	// Providers that agree on an owner claim it once.
	var c ownerClaimSet
	c.merge(ownerClaimSet{keys: []string{"team:a"}, keyless: []contract.Owner{{Contacts: []contract.OwnerContact{{Type: "email", Value: "x@y"}}}}})
	c.merge(ownerClaimSet{keys: []string{"team:a"}})
	if c.len() != 2 {
		t.Errorf("merged = %+v", c)
	}
}

func TestOfferingRowLifecycleWorst(t *testing.T) {
	rows := offeringRows(t, rowFleet(t), EntityFilter{})
	for key, want := range map[string]string{"postgresql": LifecycleDeprecated, "cache": LifecycleSunset, "queue": LifecycleSupported} {
		if got := rows[key].Lifecycle; got != want {
			t.Errorf("%s lifecycle = %q, want %q", key, got, want)
		}
	}
	for _, tt := range []struct{ a, b, want string }{
		{LifecycleSupported, LifecycleUnknown, LifecycleUnknown},
		{LifecycleUnknown, LifecycleDeprecated, LifecycleDeprecated},
		{LifecycleSunset, LifecycleDeprecated, LifecycleSunset},
		{LifecycleDeprecated, LifecycleSupported, LifecycleDeprecated},
	} {
		if got := worstLifecycle(tt.a, tt.b); got != tt.want {
			t.Errorf("worst(%s, %s) = %s", tt.a, tt.b, got)
		}
	}
	if got := revisionLifecycle(&ContractRevision{}, availNow); got != LifecycleUnknown {
		t.Errorf("no contract = %s", got)
	}
}

func TestOfferingRowLifecycleUnknownObservedOnly(t *testing.T) {
	a := newAvailSnap()
	a.svc("pg", "postgresql")
	a.target("pg", "pg-0", "db", "prod", time.Hour)
	rows := offeringRows(t, a.query(), EntityFilter{})
	if got := rows["postgresql"].Lifecycle; got != LifecycleUnknown {
		t.Errorf("observed-only lifecycle = %q", got)
	}
}

func TestOfferingRowConsumersDistinct(t *testing.T) {
	rows := offeringRows(t, rowFleet(t), EntityFilter{})
	if rows["postgresql"].Consumers != 2 || rows["cache"].Consumers != 1 || rows["queue"].Consumers != 0 {
		t.Errorf("consumers = %d %d %d", rows["postgresql"].Consumers, rows["cache"].Consumers, rows["queue"].Consumers)
	}
}

// failedFleet is ordersFleet with a Failed report for orders 1.3.0's db.
func failedFleet(t *testing.T) *Query {
	t.Helper()
	return NewQuery(provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report(func(r *RawProvisioning) { r.Phase = "Failed" })}))
}

func TestOfferingRowFailedRequests(t *testing.T) {
	rows := offeringRows(t, failedFleet(t), EntityFilter{})
	if r := rows["postgresql"]; r.FailedRequests != 1 || r.Consumers != 1 {
		t.Errorf("row = %+v", r)
	}
	rows = offeringRows(t, NewQuery(provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report()})), EntityFilter{})
	if r := rows["postgresql"]; r.FailedRequests != 0 {
		t.Errorf("ready row = %+v", r)
	}
}

func TestOfferingRowAvailability(t *testing.T) {
	a := newAvailSnap()
	a.svc("pg", "postgresql")
	consumersOf(a, "prod", 2, 2)
	a.svc("redis", "cache")
	a.target("redis", "r-0", "db", "prod", time.Hour)
	rows := offeringRows(t, a.query(), EntityFilter{})
	if r := rows["postgresql"]; r.Availability != AvailabilityUnavailable || r.AvailabilityProvenance != ProvenanceInferred {
		t.Errorf("postgresql = %s (%s)", r.Availability, r.AvailabilityProvenance)
	}
	if r := rows["cache"]; r.Availability != AvailabilityAvailable || r.AvailabilityProvenance != ProvenanceObserved {
		t.Errorf("cache = %s (%s)", r.Availability, r.AvailabilityProvenance)
	}
	// The worst environment says how Pacto knows: staging unavailable here.
	envs := []EnvironmentAvailability{{State: AvailabilityAvailable, Provenance: ProvenanceObserved}, {State: AvailabilityUnavailable, Provenance: ProvenanceInferred}, {State: AvailabilityDegraded, Provenance: ProvenanceObserved}}
	if got := rowProvenance(Availability{State: AvailabilityDegraded, ByEnvironment: envs}); got != ProvenanceInferred {
		t.Errorf("worst provenance = %s", got)
	}
}

func TestOfferingRowTargetsUnknownWhenHidden(t *testing.T) {
	a := newAvailSnap()
	a.svc("pg", "postgresql")
	a.target("pg", "pg-0", "db", "prod", time.Hour)
	a.target("pg", "pg-1", "secret", "prod", time.Hour)
	if r := offeringRows(t, a.query(), EntityFilter{})["postgresql"]; r.Targets != 2 || r.TargetsUnknown {
		t.Errorf("full view row = %+v", r)
	}
	r := offeringRows(t, a.query().Restrict(anyCluster(func(ns string) bool { return ns != "secret" }), anyClusterKind(nil)), EntityFilter{})["postgresql"]
	if r.Targets != 0 || !r.TargetsUnknown {
		t.Errorf("restricted row = %+v", r)
	}
	if blob, _ := json.Marshal(r); !strings.Contains(string(blob), `"targetsUnknown":true`) {
		t.Errorf("row JSON = %s", blob)
	}
}

func TestOfferingRowTargetsUnknownWhenPartial(t *testing.T) {
	a := newAvailSnap()
	a.svc("pg", "postgresql")
	a.target("pg", "pg-0", "db", "prod", time.Hour)
	a.Sources = []SourceState{{ID: "cluster", Kind: SourceKindKubernetes, Status: SourceStale}}
	if r := offeringRows(t, a.query(), EntityFilter{})["postgresql"]; r.Targets != 0 || !r.TargetsUnknown {
		t.Errorf("partial row = %+v", r)
	}
}

func TestOfferingRowRestricted(t *testing.T) {
	a := newAvailSnap()
	a.svc("pg", "postgresql")
	a.target("pg", "pg-0", "db", "prod", time.Hour)
	a.dep("app", "pg", "db")
	a.target("app", "a-0", "apps", "prod", time.Hour)
	a.dep("secret-app", "pg", "db")
	a.dep("secret-job", "pg", "db")
	a.target("secret-app", "s-0", "secret", "prod", time.Hour)
	a.target("secret-job", "j-0", "secret", "prod", time.Hour)
	r := a.query().Restrict(anyCluster(func(ns string) bool { return ns != "secret" }), anyClusterKind(nil))
	row := offeringRows(t, r, EntityFilter{})["postgresql"]
	if row.Consumers != 1 || row.HiddenConsumers == nil || *row.HiddenConsumers != 2 {
		t.Errorf("row = %+v", row)
	}
	if blob, _ := json.Marshal(row); strings.Contains(string(blob), "secret") {
		t.Errorf("a hidden consumer leaks: %s", blob)
	}
}

func TestEntityFilterLifecycleOffering(t *testing.T) {
	q := rowFleet(t)
	if rows := offeringRows(t, q, EntityFilter{Lifecycle: LifecycleDeprecated}); len(rows) != 1 || rows["postgresql"].Key == "" {
		t.Errorf("deprecated = %v", slices.Collect(maps.Keys(rows)))
	}
	if rows := offeringRows(t, q, EntityFilter{Lifecycle: LifecycleSunset}); len(rows) != 1 || rows["cache"].Key == "" {
		t.Errorf("sunset = %v", slices.Collect(maps.Keys(rows)))
	}
}

func TestEntityFilterLifecycleService(t *testing.T) {
	q := rowFleet(t)
	l, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindService, KindOwner}, Lifecycle: LifecycleDeprecated})
	if err != nil {
		t.Fatal(err)
	}
	if l.Total != 1 || l.Entities[0].Key != string(NewServiceKeyDomain(acme, "pg")) {
		t.Errorf("deprecated services = %+v", l.Entities)
	}
}

func TestEntityFilterLifecycleInvalid(t *testing.T) {
	q := rowFleet(t)
	for _, f := range []EntityFilter{
		{Kinds: []EntityKind{KindOffering}, Lifecycle: "supported"},
		{Kinds: []EntityKind{KindTarget}, Lifecycle: LifecycleDeprecated},
	} {
		var iq *InvalidQueryError
		if _, err := q.Entities(f); !errors.As(err, &iq) || iq.Field != "lifecycle" {
			t.Errorf("%+v: err = %v", f, err)
		}
	}
}

func TestEntityFilterFailed(t *testing.T) {
	q := failedFleet(t)
	if rows := offeringRows(t, q, EntityFilter{Failed: true}); len(rows) != 1 || rows["postgresql"].FailedRequests != 1 {
		t.Errorf("failed = %+v", rows)
	}
	if rows := offeringRows(t, rowFleet(t), EntityFilter{Failed: true}); len(rows) != 0 {
		t.Errorf("no failure = %+v", rows)
	}
	// A service never matches failed, even on a mixed query.
	l, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindService, KindOffering}, Failed: true})
	if err != nil || l.Total != 1 || l.Entities[0].Kind != KindOffering {
		t.Errorf("mixed = %+v, %v", l, err)
	}
}

func TestEntityFilterFailedNeedsOffering(t *testing.T) {
	q := rowFleet(t)
	for _, kinds := range [][]EntityKind{nil, {KindService}} {
		var iq *InvalidQueryError
		if _, err := q.Entities(EntityFilter{Kinds: kinds, Failed: true}); !errors.As(err, &iq) || iq.Field != "failed" || iq.Reason != "failed keeps offerings; ask kind offering" {
			t.Errorf("%v: err = %v", kinds, err)
		}
	}
}

func sortedKeys(t *testing.T, q *Query, sort string) []string {
	t.Helper()
	l, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindOffering}, Sort: sort})
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, r := range l.Entities {
		keys = append(keys, r.Key)
	}
	return keys
}

func TestEntitiesSortFailed(t *testing.T) {
	refs := []EntityRef{{Label: "b"}, {Label: "c", FailedRequests: 2}, {Label: "a"}, {Label: "d", FailedRequests: 1}}
	sortEntityList(refs, SortFailed)
	if got := fmt.Sprint(labels(refs)); got != "[c d a b]" {
		t.Errorf("order = %s", got)
	}
	if got := sortedKeys(t, failedFleet(t), SortFailed); len(got) != 1 {
		t.Errorf("served = %v", got)
	}
}

func TestEntitiesSortConsumers(t *testing.T) {
	if got := fmt.Sprint(sortedKeys(t, rowFleet(t), SortConsumers)); got != "[postgresql cache queue]" {
		t.Errorf("order = %s", got)
	}
}

func labels(refs []EntityRef) []string {
	out := make([]string, len(refs))
	for i, r := range refs {
		out[i] = r.Label
	}
	return out
}

// TestOfferingListOneUsesPass: an offering list over 10,000 relationships
// across 50 offerings reads the uses once, aggregate included.
func TestOfferingListOneUsesPass(t *testing.T) {
	a := newAvailSnap()
	for i := range 50 {
		a.svc(fmt.Sprintf("p%d", i), fmt.Sprintf("o%d", i))
	}
	for i := range 10000 {
		a.dep(fmt.Sprintf("c%d", i%400), fmt.Sprintf("p%d", i%50), fmt.Sprintf("d%d", i))
	}
	q := a.query()
	before := offeringUsesInCalls.Load()
	l, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindOffering}, Limit: MaxEntityLimit})
	if err != nil {
		t.Fatal(err)
	}
	if n := offeringUsesInCalls.Load() - before; n != 1 || l.Total != 50 || l.Aggregate.OfferingCount != 50 {
		t.Errorf("uses passes = %d, total %d", n, l.Total)
	}
}

// TestOfferingListBuiltOncePerQuery: the catalog asks the offering list and
// the consumable list on one page; the query builds the rows once, and a
// caller that reorders its answer leaves the next answer as it was.
func TestOfferingListBuiltOncePerQuery(t *testing.T) {
	a := newAvailSnap()
	for i := range 5 {
		a.svc(fmt.Sprintf("p%d", i), fmt.Sprintf("o%d", i))
	}
	q := a.query()
	first, _ := q.Entities(EntityFilter{Kinds: []EntityKind{KindOffering}})
	before := offeringUsesInCalls.Load()
	slices.Reverse(first.Entities)
	again, _ := q.Entities(EntityFilter{Kinds: []EntityKind{KindOffering}})
	_, _ = q.Entities(EntityFilter{Kinds: []EntityKind{KindOffering}, Consumable: true})
	if n := offeringUsesInCalls.Load() - before; n != 0 || again.Total != 5 || again.Entities[0].Key != "o0" {
		t.Errorf("uses passes after the first = %d, total %d, first %s", n, again.Total, again.Entities[0].Key)
	}
}

// offeringAggregate is the aggregate of an offering list over q.
func offeringAggregate(t *testing.T, q *Query, f EntityFilter) EntityAggregate {
	t.Helper()
	f.Kinds = []EntityKind{KindOffering}
	l, err := q.Entities(f)
	if err != nil {
		t.Fatal(err)
	}
	return l.Aggregate
}

// plusTally is a + b, field by field.
func plusTally(a, b PhaseTally) PhaseTally {
	return PhaseTally{a.Requested + b.Requested, a.Provisioning + b.Provisioning, a.Ready + b.Ready, a.Failed + b.Failed, a.Deleting + b.Deleting, a.Unknown + b.Unknown, a.ReadyUnsigned + b.ReadyUnsigned}
}

// assertOfferingTallyMatchesDetail pins B3: the fleet tally is the sum of the
// per-offering detail tallies over the same snapshot.
func assertOfferingTallyMatchesDetail(t *testing.T, q *Query) EntityAggregate {
	t.Helper()
	agg := offeringAggregate(t, q, EntityFilter{Limit: MaxEntityLimit})
	var phases, consumers PhaseTally
	failed := 0
	for key := range offeringRows(t, q, EntityFilter{Limit: MaxEntityLimit}) {
		d, err := q.EntityDetail(KindOffering, key)
		if err != nil {
			t.Fatal(err)
		}
		phases, consumers = plusTally(phases, d.Offering.Consumers.Phases), plusTally(consumers, d.Offering.Consumers.PhaseConsumers)
		failed += d.Offering.Consumers.Failed.Total
	}
	named := agg.FailedOfferingsBeyond
	for _, c := range agg.FailedByOffering {
		named += c.Services
	}
	if agg.OfferingPhases != phases || agg.OfferingPhaseConsumers != consumers || (agg.FailedOfferingsBeyond == 0 && named != failed) {
		t.Errorf("aggregate %+v / %+v / %+v, detail %+v / %+v / %d", agg.OfferingPhases, agg.OfferingPhaseConsumers, agg.FailedByOffering, phases, consumers, failed)
	}
	return agg
}

func TestAggregateOfferingPhases(t *testing.T) {
	agg := assertOfferingTallyMatchesDetail(t, failedFleet(t))
	if agg.OfferingPhases.Failed != 1 || agg.OfferingPhaseConsumers.Failed != 1 || len(agg.FailedByOffering) != 1 || agg.FailedByOffering[0] != (TypeCount{Type: "postgresql", Services: 1}) {
		t.Errorf("aggregate = %+v", agg)
	}
	q := NewQuery(provisioningSnap(t, 0, ordersFleet(), []RawProvisioning{report(), report(func(r *RawProvisioning) { r.Environment = "staging"; r.ExternalRef = "orders-db-staging" })}))
	if agg := assertOfferingTallyMatchesDetail(t, q); agg.OfferingPhases.Ready == 0 || len(agg.FailedByOffering) != 0 {
		t.Errorf("ready aggregate = %+v", agg)
	}
	// No provisioning at all: every tally is zero.
	if agg := assertOfferingTallyMatchesDetail(t, rowFleet(t)); agg.OfferingPhases.Failed != 0 || len(agg.FailedByOffering) != 0 {
		t.Errorf("row fleet aggregate = %+v", agg)
	}
}

func TestAggregateOfferingPhasesFollowFilter(t *testing.T) {
	q := failedFleet(t)
	if agg := offeringAggregate(t, q, EntityFilter{Text: "postgres"}); agg.OfferingPhases.Failed != 1 {
		t.Errorf("matched = %+v", agg.OfferingPhases)
	}
	if agg := offeringAggregate(t, q, EntityFilter{Text: "nothing-matches"}); agg.OfferingPhases != (PhaseTally{}) || len(agg.FailedByOffering) != 0 {
		t.Errorf("narrowed = %+v", agg)
	}
	// A service list tallies no offering phases.
	l, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindService}})
	if err != nil || l.Aggregate.OfferingPhases != (PhaseTally{}) {
		t.Errorf("service list = %+v, %v", l.Aggregate.OfferingPhases, err)
	}
}

func TestAggregateFailedByOfferingTop3(t *testing.T) {
	failedUse := func(consumer string) OfferingUse {
		return OfferingUse{Consumer: EntityRef{Key: consumer}, Provisioning: []ProvisioningStatus{{Phase: "Failed"}}}
	}
	facts := map[string]*offeringFacts{}
	for name, n := range map[string]int{"a": 1, "b": 3, "c": 1, "d": 2, "e": 1, "quiet": 0} {
		f := &offeringFacts{}
		for i := range n {
			f.uses = append(f.uses, failedUse(fmt.Sprint(i)))
		}
		facts[name] = f
	}
	var agg EntityAggregate
	tallyOfferingPhases(&agg, []string{"a", "b", "c", "d", "e", "quiet"}, facts)
	if got := fmt.Sprint(agg.FailedByOffering); got != "[{b 3} {d 2} {a 1}]" || agg.FailedOfferingsBeyond != 2 || agg.OfferingPhases.Failed != 8 {
		t.Errorf("ranking = %s, beyond %d, failed %d", got, agg.FailedOfferingsBeyond, agg.OfferingPhases.Failed)
	}
}

func TestAggregateOfferingPhasesRestricted(t *testing.T) {
	billing := func(r *RawProvisioning) {
		r.Service, r.Digest, r.ExternalRef, r.Phase = "billing", testDigest(acme, "billing", "1.0.0"), "billing-db", "Failed"
	}
	base := ordersFleet()
	base.Revisions = append(base.Revisions, consumer("billing", "1.0.0", "postgresql"))
	base.Targets = []RawTarget{
		{Scope: "open", Kind: SourceKindKubernetes, Name: "orders", Service: "orders", Domain: acme, Digest: testDigest(acme, "orders", "1.3.0")},
		{Scope: "secret", Kind: SourceKindKubernetes, Name: "billing", Service: "billing", Domain: acme, Digest: testDigest(acme, "billing", "1.0.0")},
	}
	q := NewQuery(provisioningSnap(t, 0, base, []RawProvisioning{report(), report(billing)}))
	if agg := assertOfferingTallyMatchesDetail(t, q); agg.OfferingPhases.Failed != 1 {
		t.Fatalf("unrestricted = %+v", agg.OfferingPhases)
	}
	r := q.Restrict(anyCluster(func(ns string) bool { return ns != "secret" }), anyClusterKind(nil))
	agg := assertOfferingTallyMatchesDetail(t, r)
	if agg.OfferingPhases.Failed != 0 || agg.OfferingPhases.Ready != 1 || len(agg.FailedByOffering) != 0 {
		t.Errorf("restricted = %+v", agg)
	}
}

// TestOfferingRowLifecycleInUse: a successor shipped under the same service
// never hides the deprecation of the version a target still runs; with no
// target, the newest readable revision speaks, whatever range consumers take.
func TestOfferingRowLifecycleInUse(t *testing.T) {
	build := func(running string) map[string]EntityRef {
		old := svc24("pg", "16.1.0", "postgresql")
		old.Service.Lifecycle = &contract.InterfaceLifecycle{Deprecated: "2026-01-01", Successor: "oci://" + acme + "/pg:17.0.0"}
		next := svc24("pg", "17.0.0", "postgresql")
		app := svc24("app", "1.0.0", "")
		app.Dependencies = []contract.Dependency{{Name: "pg", Ref: "oci://" + acme + "/pg", Required: true, Compatibility: "^16.0.0"}}
		col := &Collection{Revisions: []RawRevision{ociRev(acme, old, nil), ociRev(acme, next, nil), ociRev(acme, app, nil)}}
		if running != "" {
			col.Targets = []RawTarget{{Scope: "prod", Kind: SourceKindKubernetes, Name: "pg", Service: "pg", Domain: acme, Digest: testDigest(acme, "pg", running)}}
		}
		return offeringRows(t, buildDomainSnap(t, "oci", col), EntityFilter{})
	}
	if got := build("16.1.0")["postgresql"].Lifecycle; got != LifecycleDeprecated {
		t.Errorf("runs 16.1.0: lifecycle = %q", got)
	}
	if got := build("17.0.0")["postgresql"].Lifecycle; got != LifecycleSupported {
		t.Errorf("runs 17.0.0: lifecycle = %q", got)
	}
	if got := build("")["postgresql"].Lifecycle; got != LifecycleSupported {
		t.Errorf("runs nowhere: lifecycle = %q", got)
	}
}

// TestProviderCurrentRevision: the newest revision a target runs, else the
// newest readable one.
func TestProviderCurrentRevision(t *testing.T) {
	a := newAvailSnap()
	old := a.declares("pg")
	old.Contract.Service.Lifecycle = &contract.InterfaceLifecycle{Deprecated: "2026-01-01"}
	q := a.query()
	pg := q.snap.Services["pg"]
	lifecycle := func() string { return revisionLifecycle(q.providerCurrentRevision(pg), q.snap.GeneratedAt) }
	if got := lifecycle(); got != LifecycleDeprecated {
		t.Errorf("newest = %q", got)
	}
	a.Revisions["pg@2.0.0"] = &ContractRevision{Key: "pg@2.0.0", ServiceKey: "pg", Version: "2.0.0", Contract: &contract.Contract{}}
	a.Revisions["pg@3.0.0"] = &ContractRevision{Key: "pg@3.0.0", ServiceKey: "pg", Version: "3.0.0"}
	pg.Revisions = append(pg.Revisions, "pg@2.0.0", "pg@3.0.0")
	if got := q.providerCurrentRevision(pg); got == nil || got.Key != "pg@2.0.0" {
		t.Errorf("nothing in use: current = %+v, want the newest readable", got)
	}
	a.target("pg", "pg-0", "db", "prod", time.Hour).ContractRevision = old.Key
	if got := lifecycle(); got != LifecycleDeprecated {
		t.Errorf("target runs 1.0.0 = %q", got)
	}
	if got := q.providerCurrentRevision(&ServiceRecord{Key: "none"}); got != nil {
		t.Errorf("no revision: current = %+v", got)
	}
}

// TestServiceLifecycleUnreadableNewestUnknown: an older readable revision
// never speaks for an unreadable newest one.
func TestServiceLifecycleUnreadableNewestUnknown(t *testing.T) {
	a := newAvailSnap()
	a.declares("pg")
	a.Revisions["pg@2.0.0"] = &ContractRevision{Key: "pg@2.0.0", ServiceKey: "pg", Version: "2.0.0", Contract: &contract.Contract{}, validated: true}
	pg := a.svc("pg", "")
	pg.Revisions = append(pg.Revisions, "pg@2.0.0")
	if got := a.query().serviceLifecycleState(pg); got != LifecycleUnknown {
		t.Errorf("lifecycle = %q", got)
	}
	a.Revisions["pg@2.0.0"].Valid = true
	if got := a.query().serviceLifecycleState(pg); got != LifecycleSupported {
		t.Errorf("readable newest = %q", got)
	}
}

// TestOfferingRowHiddenProviders: a row counts the providers the viewer may
// not see, and its lifecycle cannot read supported past them.
func TestOfferingRowHiddenProviders(t *testing.T) {
	row := offeringRows(t, restrictedOffering(), EntityFilter{})["postgresql"]
	if row.HiddenProviders == nil || *row.HiddenProviders != 1 || row.Lifecycle != LifecycleUnknown || row.Services != 1 {
		t.Errorf("row = %+v", row)
	}
	if blob, _ := json.Marshal(row); strings.Contains(string(blob), "pg-ha") {
		t.Errorf("the hidden provider leaks: %s", blob)
	}
}

// TestOwnerLabelContactsOnly: one owner that names only contacts is declared,
// so the row never reads as unowned.
func TestOwnerLabelContactsOnly(t *testing.T) {
	for _, c := range []struct {
		n          int
		sole, want string
	}{{0, "", ""}, {1, "team:a", "a"}, {1, "", ownerByContactsLabel}, {3, "", "3 owners claim it"}} {
		if got := ownerLabel(c.n, c.sole); got != c.want {
			t.Errorf("ownerLabel(%d, %q) = %q, want %q", c.n, c.sole, got, c.want)
		}
	}
	pg := svc24("pg", "1.0.0", "postgresql")
	pg.Service.Owner = contract.Owner{Contacts: []contract.OwnerContact{{Type: "email", Value: "dba@acme"}}}
	q := buildDomainSnap(t, "oci", &Collection{Revisions: []RawRevision{ociRev(acme, pg, nil)}})
	if got := offeringRows(t, q, EntityFilter{})["postgresql"].Owner; got != ownerByContactsLabel {
		t.Errorf("row owner = %q", got)
	}
}

// TestInvalidOfferingIsNamed: a service that declares an offering only in a
// revision that does not validate has no offering row, so the offering
// list names it OFFERING_INVALID and reads partial instead of silently
// leaving it out; an inferred offering list does not.
func TestInvalidOfferingIsNamed(t *testing.T) {
	q := rowFleet(t)
	mq := q.snap.Services[NewServiceKeyDomain(acme, "mq")]
	mq.Offering = ""
	for _, r := range q.revisionsOf(mq) {
		r.validated, r.Valid = true, false
	}
	l, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindOffering}})
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(l.Meta.Limitations, func(x Limitation) bool { return x.Code == LimitationOfferingInvalid })
	want := "mq declares the offering queue only in revisions that do not validate"
	if i < 0 || l.Meta.Completeness != CompletenessPartial || !strings.HasPrefix(l.Meta.Limitations[i].Message, want) {
		t.Fatalf("%s %+v", l.Meta.Completeness, l.Meta.Limitations)
	}
	if _, listed := offeringRows(t, q, EntityFilter{})["queue"]; listed {
		t.Error("an offering read from an invalid revision is a row")
	}
	inf, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindOffering}, Declaration: DeclarationInferred})
	if err != nil || hasLimitation(inf.Meta.Limitations, LimitationOfferingInvalid) {
		t.Fatalf("an inferred list: %v %+v", err, inf.Meta.Limitations)
	}
}

// Minor 1: an offering's page counts the services that use it once, by
// the rule its catalog card counts them, however many rows each service's
// uses take (a dependency and a configuration of one service are one).
func TestOfferingUsedByMatchesTheCard(t *testing.T) {
	q := rowFleet(t)
	for name, row := range offeringRows(t, q, EntityFilter{}) {
		d, err := q.EntityDetail(KindOffering, name)
		if err != nil {
			t.Fatal(err)
		}
		if d.Offering.UsedBy != row.Consumers {
			t.Errorf("%s: the page says used by %d, the card %d", name, d.Offering.UsedBy, row.Consumers)
		}
		if name == "postgresql" && d.Offering.Consumers.Total == d.Offering.UsedBy {
			t.Error("the fixture holds no service with two uses of postgresql, so the rows and the count never differ")
		}
	}
}

// TestOfferingRowSummary: an offering row reads its first declaring
// provider's one-line summary, so a catalog card says what it is in words
// (cold test 2, M1).
func TestOfferingRowSummary(t *testing.T) {
	pg := svc24("pg", "16.1.0", "postgresql")
	pg.Service.Summary = "PostgreSQL databases with point-in-time recovery"
	mq := svc24("mq", "1.0.0", "queue")
	q := buildDomainSnap(t, "oci", &Collection{Revisions: []RawRevision{ociRev(acme, pg, nil), ociRev(acme, mq, nil)}})
	rows := offeringRows(t, q, EntityFilter{})
	if rows["postgresql"].Summary != pg.Service.Summary || rows["queue"].Summary != "" {
		t.Errorf("summaries = %q / %q", rows["postgresql"].Summary, rows["queue"].Summary)
	}
}

// C5 (cold test 3): two providers of one offering with different summaries
// give the offering row the same summary on every read, the first provider's
// by service key, never whichever the snapshot's map yields first.
func TestOfferingRowSummaryStable(t *testing.T) {
	for range 30 {
		pg := svc24("pg", "16.1.0", "postgresql")
		pg.Service.Summary = "Primary relational database"
		ha := svc24("pg-ha", "1.0.0", "postgresql")
		ha.Service.Summary = "Highly available PostgreSQL"
		q := buildDomainSnap(t, "oci", &Collection{Revisions: []RawRevision{ociRev(acme, ha, nil), ociRev(acme, pg, nil)}})
		if got := offeringRows(t, q, EntityFilter{})["postgresql"].Summary; got != "Primary relational database" {
			t.Fatalf("postgresql summary = %q, want the first provider's by key", got)
		}
	}
}
