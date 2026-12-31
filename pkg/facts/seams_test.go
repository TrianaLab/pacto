package facts

import (
	"context"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/catalog/starter"
	"github.com/trianalab/pacto/v5/pkg/contract"

	"github.com/trianalab/pacto/v5/internal/fleetgen"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

// TestEveryFleetReadFails makes the n-th fleet read a key makes fail, for
// every n a key reaches, over every scope form: the key answers that error,
// never a figure counted from the reads before it.
func TestEveryFleetReadFails(t *testing.T) {
	now := time.Date(2026, 11, 20, 9, 40, 0, 0, time.UTC)
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, fleetgen.Collection(30, 1, now)))
	if err != nil {
		t.Fatal(err)
	}
	q0 := fleet.NewQuery(snap)
	team, domain, svc, cluster := scopeNames(snap, q0)
	scopes := []Scope{{}, {Team: team}, {Domain: domain}, {Env: "dev"}, {Cluster: cluster}, {Team: team, Env: "dev"}, {Service: svc}, {Team: team, Window: "7d"},
		{Object: svc}, {Object: svc + "/dev"}, {Object: team}, {Object: domain}, {Object: cluster}, {Object: "dev"}, {Object: "offering"}, {Object: "|"}}
	boom := errors.New("the fleet read failed")
	ek, ai, fm := entityKeys, attentionItems, fleetMap
	defer func() { entityKeys, attentionItems, fleetMap = ek, ai, fm }()
	calls, failAt := 0, 0
	fail := func() bool { calls++; return calls == failAt }
	entityKeys = func(q *fleet.Query, f fleet.EntityFilter) ([]string, error) {
		if fail() {
			return nil, boom
		}
		return ek(q, f)
	}
	attentionItems = func(q *fleet.Query, f fleet.AttentionFilter) ([]fleet.AttentionItem, error) {
		if fail() {
			return nil, boom
		}
		return ai(q, f)
	}
	fleetMap = func(q *fleet.Query, mq fleet.MapQuery) (*fleet.FleetMap, error) {
		if fail() {
			return nil, boom
		}
		return fm(q, mq)
	}
	live := &Live{Stages: func() ([]Stage, error) { return []Stage{{Service: svc, Environment: "dev"}}, nil },
		Decisions: func() ([]Decision, error) { return []Decision{{Service: svc, Environment: "dev"}}, nil },
		Moving:    func() ([]Decision, error) { return []Decision{{Service: svc, Environment: "dev"}}, nil },
		Drafts:    func() ([]Draft, error) { return nil, nil }, Caller: &Caller{Mode: "shared", User: "u", Teams: []string{team}},
		Waiting: func() ([]Stopped, error) { return []Stopped{{Key: "k", Service: svc, Environment: "dev"}}, nil },
		Blocks: func(string) ([]Block, error) {
			return []Block{{Name: "platform-map", Values: map[string]any{"ladders": []any{map[string]any{"name": "main", "path": []any{"dev"}}}}}}, nil
		}}
	failed := 0
	for failAt = 1; failAt <= 6; failAt++ {
		for _, k := range Keys() {
			q := fleet.NewQuery(snap) // nothing memoized from another run
			in := Input{Q: q, Live: live, Records: &Records{Set: stats.RecordSet{}, Scope: stats.Scope{Place: stats.FleetPlacement(q0, nil)}, Now: now}}
			for _, s := range scopes {
				calls = 0
				if _, err := Compute(in, k, s); errors.Is(err, boom) {
					failed++
				}
			}
		}
	}
	if failed == 0 {
		t.Fatal("no fleet read failed: the seams are not read")
	}
	// Many stops at a key's error
	if _, err := Many(Input{Q: q0}, []string{"services", "nope"}, Scope{}, 0, 1); err == nil {
		t.Error("Many answered an unknown key")
	}
	// a metric stats does not know is refused in words
	var fe *Error
	if _, _, _, err := metric("nope")(Input{Q: q0, Records: &Records{Now: now, Scope: stats.Scope{Place: stats.FleetPlacement(q0, nil)}}}, Scope{Window: "30d"}); !errors.As(err, &fe) {
		t.Errorf("an unknown metric: %v", err)
	}
}

// scopeNames is a team, a domain, a service and a cluster of snap, to scope keys by.
func scopeNames(snap *fleet.FleetSnapshot, q0 *fleet.Query) (team, domain, svc, cluster string) {
	if ks, _ := q0.EntityKeys(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOwner}}); len(ks) > 0 {
		team = ks[0]
	}
	if ks, _ := q0.EntityKeys(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindDomain}}); len(ks) > 0 {
		domain = ks[0]
	}
	for _, sv := range snap.Services {
		if !sv.Template && !sv.Inferred() && svc == "" {
			svc = sv.Name
		}
	}
	for _, c := range q0.ClusterSummaries() {
		cluster = c.Name
	}
	return team, domain, svc, cluster
}

// TestDataShapes runs the branches a generated fleet does not reach, on its
// snapshot reshaped the way real sources answer: a gateway with a route behind
// it, an SBOM's licences, a target with no environment and a revision with no
// version, a Stage that applied the version beside a decision waiting on it, an
// entity finding with no service, a starter offering no group names, a ladder
// block that is no platform map, and a window and a lead time.
func TestDataShapes(t *testing.T) {
	now := time.Date(2026, 11, 20, 9, 40, 0, 0, time.UTC)
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, fleetgen.Collection(30, 1, now)))
	if err != nil {
		t.Fatal(err)
	}
	a, b := gatewayPair(snap)
	newest := func(sv *fleet.ServiceRecord) *fleet.ContractRevision {
		return fleet.NewestRevision(snap, sv, func(r *fleet.ContractRevision) bool { return r.Contract != nil })
	}
	ra, rb := newest(a), newest(b)
	ra.Contract.Configurations = append(ra.Contract.Configurations, contract.Configuration{Name: "gw", Values: map[string]any{"listeners": []any{"http"}}})
	rb.Contract.Configurations = append(rb.Contract.Configurations, contract.Configuration{Name: "route-1", Values: map[string]any{"gateway": a.Name}})
	// the route's use of the gateway, as the fleet reads a use (a service reference at the slot it sets)
	snap.Relationships = append(snap.Relationships, fleet.Relationship{Type: fleet.RelationshipServiceRef, FromService: b.Key, FromRevision: rb.Key, ToService: a.Key, Via: "route-1.gateway"})
	q := fleet.NewQuery(snap)
	if r := q.ProviderCurrentRevision(a.Key); r != nil {
		r.SBOM = &fleet.SBOMSummary{Licenses: []fleet.LicenseCount{{License: "MIT", Count: 2}}}
	}
	ta, tb := snap.Targets[a.Targets[0]], snap.Targets[a.Targets[1]]
	env := tb.Environment
	ta.Environment = ""
	// a target whose revision Pacto never read
	snap.Targets[a.Targets[len(a.Targets)-1]].ContractRevision = "never-read"
	ver := ""
	if rv := snap.Revisions[tb.ContractRevision]; rv != nil {
		ver = rv.Version
	}
	live := &Live{
		Offers: func(string) ([]Stage, error) {
			return []Stage{{Service: a.Name, Environment: env, Version: ver}, {Service: a.Name, Environment: "other", Version: "0.0.1"}}, nil
		},
		Decisions: func() ([]Decision, error) {
			return []Decision{{Service: a.Name, Environment: "other", Version: ver}, {Service: a.Name, Environment: env, Version: ver}}, nil
		},
		Blocks: func(string) ([]Block, error) {
			return []Block{{Name: "platform-map", Values: map[string]any{"ladders": 3}}}, nil
		},
	}
	in := Input{Q: q, Live: live}
	// a caller routed through the gateway keeps its route, however else the fleet sees it calling (an observed edge too)
	if rows, err := serviceCallers(q, Scope{Object: a.Name}); err != nil || !slices.ContainsFunc(rows, func(r string) bool {
		v, _ := url.ParseQuery(r)
		return v.Get("name") == b.Name && v.Get("route") == "route-1"
	}) {
		t.Errorf("service.callers of the gateway = %v %v, want %s route route-1", rows, err, b.Name)
	}
	for _, c := range []struct{ key, object string }{{"service.callers", a.Name}, {"sbom.licences", a.Name}, {"status.perEnv", a.Name}, {"service.versionStates", a.Name}} {
		if f, err := Compute(in, c.key, Scope{Object: c.object}); err != nil || f.Total == 0 {
			t.Errorf("%s %s: %+v %v", c.key, c.object, f, err)
		}
	}
	if _, err := Compute(in, "service.versionStates", Scope{Object: "nope"}); err == nil {
		t.Error("the versions of no service")
	}
	// a ladder block that does not decode as a platform map is an error, never an empty map
	if _, err := Compute(in, "platform.environments", Scope{}); err == nil {
		t.Error("an undecodable platform map read as none")
	}
	// a window no metric reads is refused in words
	var fe *Error
	if _, err := Compute(Input{Q: q, Records: &Records{Now: now}}, "metric.promotions", Scope{Window: "not-a-window"}); !errors.As(err, &fe) {
		t.Errorf("a window: %v", err)
	}
	checkLeadRowsAndStrs(t)
	checkEntityFindingAndStarter(t, snap, q)
}

// checkEntityFindingAndStarter holds an entity finding that names no service
// fixed by its entity's drill key, and a starter offering no group names
// listed under Other.
func checkEntityFindingAndStarter(t *testing.T, snap *fleet.FleetSnapshot, q *fleet.Query) {
	t.Helper()
	// an entity finding that names no service is fixed by its entity's drill key
	ai := attentionItems
	defer func() { attentionItems = ai }()
	attentionItems = func(*fleet.Query, fleet.AttentionFilter) ([]fleet.AttentionItem, error) {
		return []fleet.AttentionItem{{Severity: "error", Category: "unowned", Entity: fleet.EntityRef{Kind: fleet.KindExternal, Key: "api.stripe.com"}, FixKey: "ent:external:api.stripe.com"}}, nil
	}
	if f, err := Compute(Input{Q: fleet.NewQuery(snap), Live: &Live{Caller: &Caller{Mode: "local"}}}, "todo.fix", Scope{}); err != nil || len(f.Rows) != 1 || !strings.HasPrefix(f.Rows[0], "ent:external:") {
		t.Errorf("todo.fix of an entity finding = %+v %v", f, err)
	}
	// a starter offering no group names is listed under Other
	was := starter.Groups
	defer func() { starter.Groups = was }()
	starter.Groups = was[1:]
	if f, err := Compute(Input{Q: q}, "starter.offerings", Scope{Object: "other"}); err != nil || f.Total == 0 {
		t.Errorf("starter offerings of no group: %+v %v", f, err)
	}
}

// gatewayPair is two services of snap with two targets or more: a gateway (a) and one that is no dependent of it (b).
func gatewayPair(snap *fleet.FleetSnapshot) (a, b *fleet.ServiceRecord) {
	q0 := fleet.NewQuery(snap)
	for _, k := range slices.Sorted(maps.Keys(snap.Services)) {
		sv := snap.Services[k]
		if sv.Template || sv.Inferred() || len(sv.Targets) < 2 {
			continue
		}
		if a == nil {
			a = sv
			continue
		}
		// a route behind the gateway from a service that is no dependent of it
		if v, err := q0.GetService(a.Name); b == nil && err == nil && !slices.Contains(v.Dependents, sv.Key) {
			b = sv
		}
	}
	return a, b
}

// checkLeadRowsAndStrs: a lead time is only the promotions that joined a publish, their p50 in hours; strs lists keys.
func checkLeadRowsAndStrs(t *testing.T) {
	t.Helper()
	if rows, v := leadRows([]string{"a", "b"}, map[string]int64{"a": 7200}); len(rows) != 1 || v == nil || *v != 2 {
		t.Errorf("leadRows = %v %v", rows, v)
	}
	if rows, v := leadRows([]string{"a"}, map[string]int64{}); len(rows) != 0 || v != nil {
		t.Errorf("leadRows over no lead = %v %v", rows, v)
	}
	if got := strs([]fleet.ServiceKey{"x"}); len(got) != 1 || got[0] != "x" {
		t.Errorf("strs = %v", got)
	}
}

// TestSummaryOfUnknownOnAFailedRead: the overview's summary answers every key,
// and a key whose fleet read fails is unknown (known false), never 0.
func TestSummaryOfUnknownOnAFailedRead(t *testing.T) {
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	ek := entityKeys
	defer func() { entityKeys = ek }()
	entityKeys = func(*fleet.Query, fleet.EntityFilter) ([]string, error) {
		return nil, errors.New("the fleet read failed")
	}
	sum := SummaryOf(fleet.NewQuery(snap))
	if len(sum) != len(Summary) {
		t.Fatalf("summary = %+v", sum)
	}
	for i, f := range sum {
		if f.Key != Summary[i] || f.Unit == "" || (f.Known && slices.Contains([]string{"services", "services.declared", "services.inferred", "services.external"}, f.Key)) {
			t.Errorf("%s = %+v, want unknown with its unit", Summary[i], f)
		}
	}
}
