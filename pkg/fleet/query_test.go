package fleet

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
)

// -------------------- shared fixtures --------------------

// queryFleet builds a rich snapshot exercised by Search/GetService/GetTarget/
// Status/Explain tests. FreshnessWindow is 1h so old evidence is stale.
func queryFleet(t *testing.T) *Query {
	t.Helper()
	fresh := ptrTime(fixedNow().Add(-1 * time.Minute))
	old := ptrTime(fixedNow().Add(-2 * time.Hour))

	alpha := &contract.Contract{
		PactoVersion: "2.0",
		Service:      contract.Service{Name: "alpha", Version: "1.0.0", Owner: contract.Owner{Team: "team-a", DRI: "alice"}},
		Workload:     contract.WorkloadService,
		Capabilities: []contract.Capability{{Type: contract.CapabilityHealth}},
		Dependencies: []contract.Dependency{
			{Name: "leaf-svc", Ref: "oci://x/leaf", Required: true, Compatibility: "^1.0.0"},
			{Name: "ghost", Ref: "oci://x/ghost", Required: false, Compatibility: "^1.0.0"},
		},
		Readiness: &contract.Readiness{
			Expires: "2099-12-31",
			Claims:  []contract.ReadinessClaim{{ID: "dash", Type: "url", Status: contract.StatusDone, Evidence: "https://x", Weight: 10}},
		},
	}
	leaf := &contract.Contract{
		PactoVersion: "2.0",
		Service:      contract.Service{Name: "leaf-svc", Version: "1.0.0", Owner: contract.Owner{Team: "leaf-team"}},
		Interfaces:   []contract.Interface{{Name: "http", Type: contract.InterfaceTypeOpenAPI, Ref: "interfaces/openapi.json"}},
	}
	leafFS := fstest.MapFS{
		"interfaces/openapi.json": {Data: []byte(smallOpenAPI)},
		"skills/deploy.md":        {Data: []byte("# deploy")},
	}
	beta := &contract.Contract{
		PactoVersion: "2.0",
		Service:      contract.Service{Name: "beta", Version: "1.0.0", Owner: contract.Owner{Team: "team-b"}},
	}

	local := NewMemorySource("local", "local", &Collection{
		Revisions: []RawRevision{
			{Bundle: &contract.Bundle{Contract: alpha, FS: fstest.MapFS{}}, Digest: "sha256:alpha"},
			{Bundle: &contract.Bundle{Contract: leaf, FS: leafFS}, Digest: "sha256:leaf"},
			{Bundle: &contract.Bundle{Contract: mustParse(t, invalidYAML), RawYAML: []byte(invalidYAML), FS: fstest.MapFS{}}},
		},
		Targets: []RawTarget{
			{Scope: "prod", Kind: "k8s", Name: "alpha-app", Service: "alpha", Digest: "sha256:alpha", Compliance: StatusCompliant, EvidenceAt: fresh, Labels: map[string]string{"tier": "gold"}},
			{Scope: "prod", Kind: "k8s", Name: "dup", Service: "dup-svc"},
			{Scope: "staging", Kind: "k8s", Name: "dup", Service: "dup-svc"},
			{Scope: "prod", Kind: "k8s", Name: "unk-app", Service: "unk-svc", Compliance: StatusUnknown},
			{Scope: "prod", Kind: "k8s", Name: "orphan-app", Service: "no-rev-svc", Digest: "sha256:none", Compliance: StatusCompliant, EvidenceAt: fresh},
		},
	})
	oci := NewMemorySource("oci", "oci", &Collection{
		Revisions: []RawRevision{{Bundle: &contract.Bundle{Contract: beta, FS: fstest.MapFS{}}, Digest: "sha256:beta"}},
		Targets: []RawTarget{
			{Scope: "prod", Kind: "k8s", Name: "beta-app", Service: "beta", Digest: "sha256:beta", Compliance: StatusNonCompliant, EvidenceAt: old,
				Findings: []finding.Finding{
					// Two findings share a Code so sortReasons falls back to the message tiebreak.
					{Code: "DRIFT", Severity: finding.SeverityError, Subject: finding.SubjectRef{Kind: "interface", Name: "http"}, Message: "runtime drift B"},
					{Code: "DRIFT", Severity: finding.SeverityError, Subject: finding.SubjectRef{Kind: "interface", Name: "http"}, Message: "runtime drift A"},
				}},
		},
	})

	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow, FreshnessWindow: time.Hour}, local, oci)
	if err != nil {
		t.Fatal(err)
	}
	return NewQuery(snap)
}

// twoDomainSnap builds a fleet with the SAME service name "shared" in two
// domains plus a domain-unique "eastonly", to exercise domain-qualified identity
// and Query.resolveService.
func twoDomainSnap(t *testing.T) *FleetSnapshot {
	t.Helper()
	east := NewMemorySource("east", "oci", &Collection{Revisions: []RawRevision{
		{Bundle: bundleFor(t, "shared"), Domain: "east", Digest: "sha256:east-shared"},
		{Bundle: bundleFor(t, "eastonly"), Domain: "east", Digest: "sha256:east-only"},
	}})
	west := NewMemorySource("west", "oci", &Collection{Revisions: []RawRevision{
		{Bundle: bundleFor(t, "shared"), Domain: "west", Digest: "sha256:west-shared"},
	}})
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow}, east, west)
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// -------------------- domain-qualified resolveService --------------------

func TestDomainResolveService_GetService(t *testing.T) {
	q := NewQuery(twoDomainSnap(t))
	// A qualified "domain/name" key resolves the exact domained service.
	east, err := q.GetService("east/shared")
	if err != nil {
		t.Fatalf("qualified: %v", err)
	}
	if east.Service.Domain != "east" || east.Service.Key != NewServiceKeyDomain("east", "shared") {
		t.Errorf("qualified resolved wrong service: %+v", east.Service)
	}
	// A bare name unique across domains resolves (non-default key, matched by name).
	if only, err := q.GetService("eastonly"); err != nil || only.Service.Domain != "east" {
		t.Errorf("bare-unique resolve: svc=%+v err=%v", only, err)
	}
	// An absent name is a NotFoundError.
	if _, err := q.GetService("ghost"); err == nil {
		t.Fatal("expected NotFoundError")
	} else if _, ok := err.(*NotFoundError); !ok {
		t.Errorf("want NotFoundError, got %T", err)
	}
}

func TestDomainResolveService_Ambiguous(t *testing.T) {
	q := NewQuery(twoDomainSnap(t))
	assertAmbiguous := func(who string, err error) {
		t.Helper()
		if err == nil {
			t.Fatalf("%s: expected AmbiguousError", who)
		}
		ae, ok := err.(*AmbiguousError)
		if !ok {
			t.Fatalf("%s: want AmbiguousError, got %T", who, err)
		}
		// Matches are the sorted qualified keys of every domain the name lives in.
		if len(ae.Matches) != 2 || ae.Matches[0] != "east/shared" || ae.Matches[1] != "west/shared" {
			t.Errorf("%s: matches = %v, want [east/shared west/shared]", who, ae.Matches)
		}
	}
	_, gsErr := q.GetService("shared")
	assertAmbiguous("GetService", gsErr)
	_, gErr := q.Graph(GraphQuery{Service: "shared"})
	assertAmbiguous("Graph", gErr)
	_, eErr := q.Explain("shared")
	assertAmbiguous("Explain", eErr)
}

func TestDomainSearch_SameNameAcrossDomains(t *testing.T) {
	q := NewQuery(twoDomainSnap(t))
	res, err := q.Search(SearchFilter{Text: "shared"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 2 {
		t.Fatalf("Total = %d, want 2 (both domains appear)", res.Total)
	}
	// Deterministic order by service key: east/shared before west/shared.
	if len(res.Services) != 2 ||
		!slices.Contains(res.Services[0].Sources, "east") ||
		!slices.Contains(res.Services[1].Sources, "west") {
		t.Errorf("results not deterministically ordered by key: %+v", res.Services)
	}
}

// -------------------- NewQuery / meta / Snapshot --------------------

func TestQueryMetaAndSnapshot(t *testing.T) {
	q := queryFleet(t)
	if q.Snapshot() == nil {
		t.Fatal("Snapshot() nil")
	}
	m := q.meta()
	if !m.AsOf.Equal(fixedNow()) {
		t.Errorf("meta AsOf = %v", m.AsOf)
	}
	if m.Completeness != CompletenessComplete {
		t.Errorf("expected complete, got %q", m.Completeness)
	}
}

// -------------------- Search --------------------

func TestSearch_Filters(t *testing.T) {
	q := queryFleet(t)
	tests := []struct {
		name   string
		filter SearchFilter
		want   string // a service name that MUST appear
		absent string // a service name that must NOT appear ("" to skip)
	}{
		{"text name", SearchFilter{Text: "alpha"}, "alpha", "beta"},
		{"text owner dri", SearchFilter{Text: "alice"}, "alpha", ""},
		{"owner", SearchFilter{Owner: "team-a"}, "alpha", "beta"},
		{"labels", SearchFilter{Labels: map[string]string{"tier": "gold"}}, "alpha", "beta"},
		{"status", SearchFilter{Status: StatusNonCompliant}, "beta", "alpha"},
		{"compliance", SearchFilter{Compliance: StatusNonCompliant}, "beta", "alpha"},
		{"source oci", SearchFilter{Source: "oci"}, "beta", "alpha"},
		{"source local", SearchFilter{Source: "local"}, "alpha", "beta"},
		{"workload", SearchFilter{Workload: contract.WorkloadService}, "alpha", "beta"},
		{"has capability", SearchFilter{HasCapability: true}, "alpha", "beta"},
		{"has dependency", SearchFilter{HasDependency: true}, "alpha", "beta"},
		{"ready only", SearchFilter{ReadyOnly: true}, "alpha", "beta"},
		{"not ready", SearchFilter{NotReady: true}, "beta", "alpha"},
		// Correlated: a prod target on an UNLINKED revision is not-ready (nil
		// revision), so no-rev-svc matches; alpha's prod target links a ready
		// revision so alpha is excluded.
		{"scope+notready", SearchFilter{Scope: "prod", NotReady: true}, "no-rev-svc", "alpha"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := q.Search(tt.filter)
			if err != nil {
				t.Fatal(err)
			}
			if !hasService(res.Services, tt.want) {
				t.Errorf("want %q present in %v", tt.want, names(res.Services))
			}
			if tt.absent != "" && hasService(res.Services, tt.absent) {
				t.Errorf("%q should be absent from %v", tt.absent, names(res.Services))
			}
		})
	}
}

// TestSearch_CorrelatedTargetsNegative is the section 7.1 negative case: a service with a
// PRODUCTION target on a READY revision and a STAGING target on a NOT-READY
// revision must NOT match "production AND not-ready" — the two conditions come from
// different targets and are never satisfied by correlating across them.
func TestSearch_CorrelatedTargetsNegative(t *testing.T) {
	q := correlationFleet(t)

	// Negative: production + not-ready must not match (prod target is ready).
	for _, f := range []SearchFilter{
		{Scope: "production", NotReady: true},
		{Labels: map[string]string{"env": "production"}, NotReady: true},
	} {
		res, err := q.Search(f)
		if err != nil {
			t.Fatal(err)
		}
		if hasService(res.Services, "corr") {
			t.Errorf("filter %+v must NOT match corr (conditions span two different targets)", f)
		}
	}

	// Positive controls: each condition holds for its OWN target.
	positives := []struct {
		name string
		f    SearchFilter
	}{
		{"prod+ready", SearchFilter{Scope: "production", ReadyOnly: true}},
		{"staging+notready", SearchFilter{Scope: "staging", NotReady: true}},
		{"prod label+ready", SearchFilter{Labels: map[string]string{"env": "production"}, ReadyOnly: true}},
	}
	for _, tt := range positives {
		t.Run(tt.name, func(t *testing.T) {
			res, err := q.Search(tt.f)
			if err != nil {
				t.Fatal(err)
			}
			if !hasService(res.Services, "corr") {
				t.Errorf("filter %+v should match corr", tt.f)
			}
		})
	}
}

// correlationFleet builds a single service "corr" with two revisions (one ready,
// one not) each linked to a target in a different scope/label.
func correlationFleet(t *testing.T) *Query {
	t.Helper()
	ready := &contract.Contract{
		PactoVersion: "2.0",
		Service:      contract.Service{Name: "corr", Version: "1.0.0"},
		Readiness: &contract.Readiness{
			Expires: "2099-12-31",
			Claims:  []contract.ReadinessClaim{{ID: "d", Type: "url", Status: contract.StatusDone, Evidence: "https://x", Weight: 10}},
		},
	}
	notReady := &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "corr", Version: "2.0.0"}}
	col := &Collection{
		Revisions: []RawRevision{
			{Bundle: &contract.Bundle{Contract: ready, FS: fstest.MapFS{}}, Digest: "sha256:ready"},
			{Bundle: &contract.Bundle{Contract: notReady, FS: fstest.MapFS{}}, Digest: "sha256:notready"},
		},
		Targets: []RawTarget{
			{Scope: "production", Kind: "k8s", Name: "corr-prod", Service: "corr", Digest: "sha256:ready", Labels: map[string]string{"env": "production"}, Compliance: StatusCompliant, EvidenceAt: ptrTime(fixedNow())},
			{Scope: "staging", Kind: "k8s", Name: "corr-stg", Service: "corr", Digest: "sha256:notready", Labels: map[string]string{"env": "staging"}, Compliance: StatusCompliant, EvidenceAt: ptrTime(fixedNow())},
		},
	}
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow}, NewMemorySource("local", "local", col))
	if err != nil {
		t.Fatal(err)
	}
	return NewQuery(snap)
}

// TestSearch_ValidationErrors asserts a malformed filter returns a typed
// *InvalidQueryError rather than silently defaulting.
func TestSearch_ValidationErrors(t *testing.T) {
	q := queryFleet(t)
	for _, f := range []SearchFilter{
		{Offset: -1},
		{Limit: -1},
		{Status: "Bogus"},
		{Compliance: "Bogus"},
	} {
		_, err := q.Search(f)
		var iqe *InvalidQueryError
		if !errors.As(err, &iqe) {
			t.Errorf("filter %+v: want *InvalidQueryError, got %v", f, err)
		}
	}
	// A well-formed filter validates.
	if _, err := q.Search(SearchFilter{Status: StatusCompliant, Compliance: StatusNonCompliant}); err != nil {
		t.Fatalf("valid filter should not error: %v", err)
	}
}

func TestSearch_LimitOffsetAndCap(t *testing.T) {
	q := queryFleet(t)
	all, err := q.Search(SearchFilter{})
	if err != nil {
		t.Fatal(err)
	}
	total := all.Total
	if all.Count != total {
		t.Fatalf("default search should return all %d, got %d", total, all.Count)
	}

	// Limit above MaxSearchLimit is capped but still returns everything here.
	capped, err := q.Search(SearchFilter{Limit: MaxSearchLimit + 1000})
	if err != nil {
		t.Fatal(err)
	}
	if capped.Count != total {
		t.Errorf("capped search count = %d, want %d", capped.Count, total)
	}

	// Offset paging: skip first, take one.
	page, err := q.Search(SearchFilter{Offset: 1, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if page.Count != 1 {
		t.Errorf("paged count = %d, want 1", page.Count)
	}
	if page.Total != total {
		t.Errorf("paged total = %d, want %d", page.Total, total)
	}
	// The paged service is the second in sorted order.
	sortedNames := names(all.Services)
	sort.Strings(sortedNames)
	if page.Services[0].Name != sortedNames[1] {
		t.Errorf("paged first = %q, want %q", page.Services[0].Name, sortedNames[1])
	}
	// Hit-projection carries counts.
	for _, h := range all.Services {
		if h.Name == "alpha" && h.TargetCount != 1 {
			t.Errorf("alpha target count = %d", h.TargetCount)
		}
	}
}

func hasService(hits []ServiceHit, name string) bool {
	for _, h := range hits {
		if h.Name == name {
			return true
		}
	}
	return false
}

func names(hits []ServiceHit) []string {
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.Name
	}
	return out
}

// -------------------- GetService --------------------

func TestGetService(t *testing.T) {
	q := queryFleet(t)

	leaf, err := q.GetService("leaf-svc")
	if err != nil {
		t.Fatal(err)
	}
	// Capabilities are attributed PER REVISION (never flattened to one
	// "representative"): leaf-svc has one revision carrying tools + skills.
	if len(leaf.Capabilities) != 1 {
		t.Fatalf("leaf-svc should expose one revision's capabilities, got %d", len(leaf.Capabilities))
	}
	capA := leaf.Capabilities[0]
	if capA.Revision != leaf.Revisions[0].Key {
		t.Errorf("capability must reference its exact revision, got %q vs %q", capA.Revision, leaf.Revisions[0].Key)
	}
	if capA.Version != "1.0.0" {
		t.Errorf("capability version = %q, want 1.0.0", capA.Version)
	}
	if len(capA.Tools) == 0 {
		t.Error("leaf-svc revision should expose tools")
	}
	if len(capA.Skills) == 0 {
		t.Error("leaf-svc revision should expose skills")
	}
	if !slices.Contains(leaf.Dependents, "alpha") {
		t.Errorf("leaf-svc dependents should include alpha, got %v", leaf.Dependents)
	}
	if len(leaf.Revisions) != 1 {
		t.Errorf("leaf-svc revisions = %d", len(leaf.Revisions))
	}

	alpha, err := q.GetService("alpha")
	if err != nil {
		t.Fatal(err)
	}
	if len(alpha.Dependencies) != 2 {
		t.Errorf("alpha should declare 2 dependency edges, got %d", len(alpha.Dependencies))
	}
	// alpha's revision carries no tools/skills (empty FS) → no capabilities entry.
	if len(alpha.Capabilities) != 0 {
		t.Errorf("alpha should expose no capabilities, got %+v", alpha.Capabilities)
	}

	if _, err := q.GetService("does-not-exist"); err == nil {
		t.Fatal("missing service should error")
	} else if _, ok := err.(*NotFoundError); !ok {
		t.Errorf("want NotFoundError, got %T", err)
	}
}

// -------------------- GetTarget --------------------

func TestGetTarget(t *testing.T) {
	q := queryFleet(t)

	// exact key + linked revision.
	byKey, err := q.GetTarget(string(NewTargetKey("prod", "k8s", "alpha-app")))
	if err != nil {
		t.Fatal(err)
	}
	if byKey.Revision == nil {
		t.Error("alpha-app should link to a revision")
	}

	// unique name.
	byName, err := q.GetTarget("beta-app")
	if err != nil {
		t.Fatal(err)
	}
	if byName.Target.Name != "beta-app" {
		t.Errorf("got %q", byName.Target.Name)
	}

	// unmatched revision → nil Revision.
	orphan, err := q.GetTarget("orphan-app")
	if err != nil {
		t.Fatal(err)
	}
	if orphan.Revision != nil {
		t.Error("orphan-app should not link to any revision")
	}

	// ambiguous name.
	if _, err := q.GetTarget("dup"); err == nil {
		t.Fatal("dup should be ambiguous")
	} else if ae, ok := err.(*AmbiguousError); !ok {
		t.Errorf("want AmbiguousError, got %T", err)
	} else if len(ae.Matches) != 2 {
		t.Errorf("ambiguous matches = %v", ae.Matches)
	}

	// not found.
	if _, err := q.GetTarget("nope"); err == nil {
		t.Fatal("missing target should error")
	} else if _, ok := err.(*NotFoundError); !ok {
		t.Errorf("want NotFoundError, got %T", err)
	}
}

// -------------------- Graph --------------------

// graphFleet builds a snapshot with a chain, a cycle, a diamond, and an
// unresolved dependency for graph-traversal tests.
func graphFleet(t *testing.T) *Query {
	t.Helper()
	dep := func(name string, deps ...string) RawRevision {
		c := &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: name, Version: "1.0.0"}}
		for _, d := range deps {
			c.Dependencies = append(c.Dependencies, contract.Dependency{Name: d, Ref: "oci://x/" + d, Required: true, Compatibility: "^1.0.0"})
		}
		return RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Digest: "sha256:" + name}
	}
	col := &Collection{Revisions: []RawRevision{
		dep("g-a", "g-b", "g-missing"),
		dep("g-b", "g-c"),
		dep("g-c"),
		dep("g-x", "g-y"),
		dep("g-y", "g-x"),
		dep("d-a", "d-b", "d-c"),
		dep("d-b", "d-e"),
		dep("d-c", "d-e"),
		dep("d-e"),
		// m participates in two distinct cycles (m↔n and m↔p) so the cycle sort
		// comparator is exercised.
		dep("m", "n", "p"),
		dep("n", "m"),
		dep("p", "m"),
	}}
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow}, NewMemorySource("local", "local", col))
	if err != nil {
		t.Fatal(err)
	}
	return NewQuery(snap)
}

func TestGraph_Dependencies(t *testing.T) {
	q := graphFleet(t)
	// transitive dependencies from g-a.
	res, err := q.Graph(GraphQuery{Service: "g-a", Transitive: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Direction != DirectionDependencies {
		t.Errorf("default direction = %q", res.Direction)
	}
	got := nodeDepths(res)
	if got["g-b"] != 1 || got["g-c"] != 2 {
		t.Errorf("transitive depths = %v", got)
	}
	if !hasUnresolvedTo(res.Unresolved, "g-missing") {
		t.Errorf("unresolved should list a g-missing edge, got %v", res.Unresolved)
	}
	if len(res.Edges) == 0 {
		t.Error("dependency edges should be populated")
	}
}

// hasUnresolvedTo reports whether an unresolved relationship edge points at to.
func hasUnresolvedTo(rels []Relationship, to string) bool {
	for _, r := range rels {
		if r.To == to && !r.Resolved {
			return true
		}
	}
	return false
}

func TestGraph_Direct(t *testing.T) {
	q := graphFleet(t)
	res, err := q.Graph(GraphQuery{Service: "g-a", Transitive: false})
	if err != nil {
		t.Fatal(err)
	}
	got := nodeDepths(res)
	if _, ok := got["g-b"]; !ok {
		t.Error("direct neighbor g-b missing")
	}
	if _, ok := got["g-c"]; ok {
		t.Error("direct-only traversal must not reach g-c")
	}
}

func TestGraph_MaxDepth(t *testing.T) {
	q := graphFleet(t)
	res, err := q.Graph(GraphQuery{Service: "g-a", Transitive: true, MaxDepth: 1})
	if err != nil {
		t.Fatal(err)
	}
	got := nodeDepths(res)
	if _, ok := got["g-c"]; ok {
		t.Errorf("MaxDepth 1 must not reach g-c: %v", got)
	}
}

func TestGraph_Dependents(t *testing.T) {
	q := graphFleet(t)
	res, err := q.Graph(GraphQuery{Service: "g-c", Direction: DirectionDependents, Transitive: true})
	if err != nil {
		t.Fatal(err)
	}
	got := nodeDepths(res)
	if got["g-b"] != 1 || got["g-a"] != 2 {
		t.Errorf("dependents depths = %v", got)
	}
	// dependents edges: the g-b→g-c edge resolves to g-c.
	found := false
	for _, e := range res.Edges {
		if e.FromService == "g-b" && e.ToService == "g-c" {
			found = true
		}
	}
	if !found {
		t.Errorf("dependents edges should include g-b→g-c, got %v", res.Edges)
	}
}

func TestGraph_Cycle(t *testing.T) {
	q := graphFleet(t)
	res, err := q.Graph(GraphQuery{Service: "g-x", Transitive: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Cycles) == 0 {
		t.Fatal("cycle g-x↔g-y should be recorded")
	}
	last := res.Cycles[0][len(res.Cycles[0])-1]
	if last != "g-x" {
		t.Errorf("cycle should close on g-x, got %v", res.Cycles[0])
	}
}

func TestGraph_Diamond(t *testing.T) {
	q := graphFleet(t)
	// d-e is reachable via both d-b and d-c; it must appear exactly once.
	res, err := q.Graph(GraphQuery{Service: "d-a", Transitive: true})
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, n := range res.Nodes {
		if n.Name == "d-e" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("d-e should be visited once, got %d", count)
	}
}

func TestGraph_MultipleCycles(t *testing.T) {
	q := graphFleet(t)
	res, err := q.Graph(GraphQuery{Service: "m", Transitive: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Cycles) < 2 {
		t.Fatalf("expected >=2 cycles from m, got %d: %v", len(res.Cycles), res.Cycles)
	}
	// Deterministically ordered.
	for i := 1; i < len(res.Cycles); i++ {
		if joinCycle(res.Cycles[i-1]) > joinCycle(res.Cycles[i]) {
			t.Errorf("cycles not sorted: %v", res.Cycles)
		}
	}
}

func joinCycle(c []ServiceKey) string {
	out := ""
	for _, s := range c {
		out += string(s) + "\x00"
	}
	return out
}

func TestGraph_NotFound(t *testing.T) {
	q := graphFleet(t)
	if _, err := q.Graph(GraphQuery{Service: "nope"}); err == nil {
		t.Fatal("unknown root should error")
	}
}

func TestGraph_RevisionScope(t *testing.T) {
	q := NewQuery(twoRevSnapshot(t))
	rev1 := NewRevisionKey(NewServiceKey("svc"), "sha256:1")
	rev2 := NewRevisionKey(NewServiceKey("svc"), "sha256:2")

	// A revision-scoped graph uses THAT revision's exact dependencies only.
	r1, err := q.Graph(GraphQuery{Revision: rev1, Transitive: true})
	if err != nil {
		t.Fatal(err)
	}
	if r1.Root != "svc" || r1.Revision != rev1 || r1.Aggregated {
		t.Errorf("rev1 scope: root/revision/aggregated wrong: %+v", r1)
	}
	d1 := nodeDepths(r1)
	if _, ok := d1["old-dep"]; !ok {
		t.Errorf("rev1 graph should reach old-dep: %v", d1)
	}
	if _, ok := d1["new-dep"]; ok {
		t.Errorf("rev1 graph must NOT reach rev2's new-dep: %v", d1)
	}
	// Root edges are scoped to rev1 only.
	for _, e := range r1.Edges {
		if e.FromService == "svc" && e.FromRevision != rev1 {
			t.Errorf("rev1 graph leaked a non-rev1 root edge: %+v", e)
		}
	}

	r2, err := q.Graph(GraphQuery{Revision: rev2, Transitive: true})
	if err != nil {
		t.Fatal(err)
	}
	d2 := nodeDepths(r2)
	if _, ok := d2["new-dep"]; !ok {
		t.Errorf("rev2 graph should reach new-dep: %v", d2)
	}
	if _, ok := d2["old-dep"]; ok {
		t.Errorf("rev2 graph must NOT reach old-dep: %v", d2)
	}
}

func TestGraph_TargetScope(t *testing.T) {
	// A target-scoped graph uses the target's LINKED revision (svc-app pins rev1).
	q := NewQuery(twoRevSnapshot(t))
	res, err := q.Graph(GraphQuery{Target: "svc-app", Transitive: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Aggregated {
		t.Error("a target-scoped graph is exact, not aggregated")
	}
	got := nodeDepths(res)
	if _, ok := got["old-dep"]; !ok {
		t.Errorf("target graph should follow the linked (rev1) deps: %v", got)
	}
	if _, ok := got["new-dep"]; ok {
		t.Errorf("target graph must not follow rev2's deps: %v", got)
	}
}

func TestGraph_ServiceAggregated(t *testing.T) {
	// A bare service query over a multi-revision service aggregates every revision's
	// deps and flags Aggregated.
	q := NewQuery(twoRevSnapshot(t))
	res, err := q.Graph(GraphQuery{Service: "svc", Transitive: true})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Aggregated {
		t.Error("multi-revision service graph should be Aggregated")
	}
	if res.Revision != "" {
		t.Errorf("aggregated graph carries no single revision, got %q", res.Revision)
	}
	got := nodeDepths(res)
	if _, ok := got["old-dep"]; !ok {
		t.Errorf("aggregated graph should reach old-dep: %v", got)
	}
	if _, ok := got["new-dep"]; !ok {
		t.Errorf("aggregated graph should reach new-dep: %v", got)
	}
}

func TestGraph_UnknownRevision(t *testing.T) {
	q := NewQuery(twoRevSnapshot(t))
	_, err := q.Graph(GraphQuery{Revision: "svc@bogus"})
	var nf *NotFoundError
	if !errors.As(err, &nf) || nf.Kind != "revision" {
		t.Errorf("unknown revision should yield a revision NotFoundError, got %v", err)
	}
}

func TestGraph_TargetNotFound(t *testing.T) {
	q := NewQuery(twoRevSnapshot(t))
	if _, err := q.Graph(GraphQuery{Target: "no-such-target"}); err == nil {
		t.Fatal("unknown target should error (propagated from GetTarget)")
	}
}

// TestGraph_SkipsReferenceEdges asserts the graph traversal only follows and
// collects dependency edges — config/policy reference edges are skipped by
// graphEdges even when the declaring service is the root.
func TestGraph_SkipsReferenceEdges(t *testing.T) {
	gc := &contract.Contract{
		PactoVersion:   "2.0",
		Service:        contract.Service{Name: "gc", Version: "1.0.0"},
		Dependencies:   []contract.Dependency{{Name: "gd", Ref: "oci://x/gd", Required: true, Compatibility: "^1.0.0"}},
		Configurations: []contract.Configuration{{Name: "gcfg", Ref: "oci://x/gcfg"}},
	}
	col := &Collection{Revisions: []RawRevision{
		{Bundle: &contract.Bundle{Contract: gc, FS: fstest.MapFS{}}, Digest: "sha256:gc"},
		{Bundle: bundleFor(t, "gd"), Digest: "sha256:gd"},
		{Bundle: bundleFor(t, "gcfg"), Digest: "sha256:gcfg"},
	}}
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow}, NewMemorySource("local", "local", col))
	if err != nil {
		t.Fatal(err)
	}
	res, err := NewQuery(snap).Graph(GraphQuery{Service: "gc", Transitive: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := nodeDepths(res)["gcfg"]; ok {
		t.Error("graph must not traverse a configuration reference edge")
	}
	for _, e := range res.Edges {
		if e.Type != RelationshipDependency {
			t.Errorf("graph edges must be dependency-only, got %+v", e)
		}
	}
}

func TestGraph_InvalidDirection(t *testing.T) {
	q := graphFleet(t)
	_, err := q.Graph(GraphQuery{Service: "g-a", Direction: Direction("sideways")})
	var iqe *InvalidQueryError
	if !errors.As(err, &iqe) || iqe.Field != "direction" {
		t.Errorf("bad direction should yield a direction InvalidQueryError, got %v", err)
	}
}

func TestGraph_NegativeMaxDepth(t *testing.T) {
	q := graphFleet(t)
	_, err := q.Graph(GraphQuery{Service: "g-a", MaxDepth: -1})
	var iqe *InvalidQueryError
	if !errors.As(err, &iqe) || iqe.Field != "maxDepth" {
		t.Errorf("negative MaxDepth should yield a maxDepth InvalidQueryError, got %v", err)
	}
}

func nodeDepths(res *GraphResult) map[string]int {
	out := map[string]int{}
	for _, n := range res.Nodes {
		out[n.Name] = n.Depth
	}
	return out
}

// -------------------- Status --------------------

func TestStatus_Categories(t *testing.T) {
	q := queryFleet(t)
	tests := []struct {
		name  string
		query StatusQuery
		code  string
	}{
		{"noncompliant", StatusQuery{NonCompliant: true}, "NON_COMPLIANT"},
		{"unknown", StatusQuery{Unknown: true}, "EVIDENCE_MISSING"},
		{"stale", StatusQuery{StaleEvidence: true}, "STALE_EVIDENCE"},
		{"invalid", StatusQuery{Invalid: true}, "INVALID_CONTRACT"},
		{"missing readiness", StatusQuery{MissingReadiness: true}, "MISSING_READINESS"},
		{"unresolved deps", StatusQuery{UnresolvedDeps: true}, "UNRESOLVED_DEPENDENCY"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := q.Status(tt.query)
			if !hasCode(res.Items, tt.code) {
				t.Errorf("expected code %q in %+v", tt.code, res.Items)
			}
		})
	}
}

func TestStatus_NeedsAttentionAndOrderAndLimit(t *testing.T) {
	q := queryFleet(t)
	all := q.Status(StatusQuery{NeedsAttention: true})
	if len(all.Items) < 5 {
		t.Errorf("NeedsAttention should aggregate every category, got %d", len(all.Items))
	}
	// Deterministic order: most severe first, then by Code, then Name, so a
	// truncated list keeps its errors.
	sev := map[string]int{}
	for _, it := range q.collectAttention() {
		sev[it.Entity.Key+" "+it.Code] = severityOrder[it.Severity]
	}
	for i := 1; i < len(all.Items); i++ {
		a, b := all.Items[i-1], all.Items[i]
		sa, sb := sev[a.Name+" "+a.Code], sev[b.Name+" "+b.Code]
		if sa > sb || (sa == sb && (a.Code > b.Code || (a.Code == b.Code && a.Name > b.Name))) {
			t.Errorf("items not sorted at %d: %+v then %+v", i, a, b)
		}
	}
	// Limit cap.
	limited := q.Status(StatusQuery{NeedsAttention: true, Limit: 1})
	if len(limited.Items) != 1 {
		t.Errorf("limit 1 should truncate, got %d", len(limited.Items))
	}
}

// Status is a projection of the product attention backlog, so every item it emits
// must exist in that backlog with the same entity, code and reason. The two used to
// be derived separately and had drifted: Status called an unresolved dependency a
// "relationship" named by an arrow-joined pseudo-edge (an entity no other endpoint
// resolves) and counted observed edges the backlog excludes.
//
// Two unresolved dependencies of ONE service also share a Kind, a Name and a Code,
// so this is what pins the reason tiebreak that keeps a truncated list stable. The
// two are declared by DIFFERENT revisions on purpose: snapshot relationships are
// sorted by revision and then by dependency name, so declaring both in one revision
// would hand Status a list already in reason order and the tiebreak could be deleted
// with the assertion still passing. Declaring the alphabetically later dependency on
// the lower-keyed revision feeds Status the reverse order, so only the comparator can
// produce the expected one.
func TestStatus_ProjectsTheAttentionBacklog(t *testing.T) {
	alpha := func(version, dep string) *contract.Contract {
		return &contract.Contract{
			PactoVersion: "2.0",
			Service:      contract.Service{Name: "alpha", Version: version},
			Dependencies: []contract.Dependency{{Name: dep, Ref: "oci://x/" + dep, Required: true, Compatibility: "^1.0.0"}},
		}
	}
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow},
		NewMemorySource("local", "local", &Collection{Revisions: []RawRevision{
			{Bundle: &contract.Bundle{Contract: alpha("1.0.0", "zeta"), FS: fstest.MapFS{}}, Digest: "sha256:alpha-1"},
			{Bundle: &contract.Bundle{Contract: alpha("2.0.0", "aleph"), FS: fstest.MapFS{}}, Digest: "sha256:alpha-2"},
		}}))
	if err != nil {
		t.Fatal(err)
	}
	q := NewQuery(snap)

	backlog := map[StatusItem]bool{}
	for _, it := range q.collectAttention() {
		backlog[StatusItem{Kind: string(it.Entity.Kind), Name: it.Entity.Key, Code: it.Code, Reason: it.Reason}] = true
	}
	items := q.Status(StatusQuery{NeedsAttention: true}).Items
	for _, it := range items {
		if !backlog[it] {
			t.Errorf("status item is absent from the attention backlog: %+v", it)
		}
	}

	var unresolved []StatusItem
	for _, it := range items {
		if it.Code == "UNRESOLVED_DEPENDENCY" {
			unresolved = append(unresolved, it)
		}
	}
	if len(unresolved) != 2 {
		t.Fatalf("both unresolved dependencies must be reported, got %+v", items)
	}
	if unresolved[0].Kind != string(KindService) || unresolved[0].Name != "alpha" {
		t.Errorf("an unresolved dependency belongs to the declaring service, got %+v", unresolved[0])
	}
	// Same kind, same name, same code: the reason is the only remaining order.
	if unresolved[0].Reason >= unresolved[1].Reason {
		t.Errorf("ties must order by reason, got %q then %q", unresolved[0].Reason, unresolved[1].Reason)
	}
}

func hasCode(items []StatusItem, code string) bool {
	for _, it := range items {
		if it.Code == code {
			return true
		}
	}
	return false
}

// -------------------- Explain --------------------

func TestExplain_Service(t *testing.T) {
	q := queryFleet(t)
	res, err := q.Explain("alpha")
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != "service" || res.Subject != "alpha" {
		t.Errorf("unexpected subject: %+v", res)
	}
	if !hasReason(res.Reasons, LimitationUnresolvedDep) {
		t.Errorf("alpha explain should cite the unresolved ghost dependency: %+v", res.Reasons)
	}
}

func TestExplain_TargetFindingsAndStale(t *testing.T) {
	q := queryFleet(t)
	res, err := q.Explain("beta-app")
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != "target" {
		t.Errorf("kind = %q", res.Kind)
	}
	if !hasReason(res.Reasons, "DRIFT") {
		t.Error("target findings should surface as reasons")
	}
	if !hasReason(res.Reasons, LimitationSourceStale) {
		t.Error("stale evidence should surface as a reason")
	}
}

func TestExplain_TargetMissingEvidence(t *testing.T) {
	q := queryFleet(t)
	res, err := q.Explain("unk-app")
	if err != nil {
		t.Fatal(err)
	}
	if !hasReason(res.Reasons, LimitationEvidenceMissing) {
		t.Errorf("missing-evidence reason expected: %+v", res.Reasons)
	}
}

func TestExplain_NotFound(t *testing.T) {
	q := queryFleet(t)
	if _, err := q.Explain("nothing-here"); err == nil {
		t.Fatal("unknown subject should error")
	} else if nf, ok := err.(*NotFoundError); !ok || nf.Kind != "subject" {
		t.Errorf("want subject NotFoundError, got %T %v", err, err)
	}
}

func TestExplain_AmbiguousPropagates(t *testing.T) {
	q := queryFleet(t)
	if _, err := q.Explain("dup"); err == nil {
		t.Fatal("ambiguous subject should error")
	} else if _, ok := err.(*AmbiguousError); !ok {
		t.Errorf("ambiguous error should propagate, got %T", err)
	}
}

func hasReason(rs []Reason, code string) bool {
	for _, r := range rs {
		if r.Code == code {
			return true
		}
	}
	return false
}

// -------------------- error types --------------------

func TestErrorMessages(t *testing.T) {
	nf := &NotFoundError{Kind: "service", ID: "x"}
	if nf.Error() == "" {
		t.Error("NotFoundError message empty")
	}
	ae := &AmbiguousError{Kind: "target", ID: "dup", Matches: []string{"a", "b"}}
	if ae.Error() == "" {
		t.Error("AmbiguousError message empty")
	}
	iqe := &InvalidQueryError{Field: "direction", Value: "sideways", Reason: "must be dependencies or dependents"}
	if iqe.Error() == "" {
		t.Error("InvalidQueryError message empty")
	}
}

// An explanation names the subject it explains. explainTarget already answers with
// the canonical TargetKey; explainService answered with the bare service NAME, which
// in a multi-domain fleet names a different service with a different status than the
// one that was asked about — and the payload carries no domain field to recover it.
// Identity is domain-qualified end to end; an answer is never less specific than the
// question.
func TestExplain_ServiceSubjectStaysDomainQualified(t *testing.T) {
	q := NewQuery(twoDomainSnap(t))
	for _, key := range []string{"east/shared", "west/shared", "east/eastonly"} {
		res, err := q.Explain(key)
		if err != nil {
			t.Fatalf("Explain(%q): %v", key, err)
		}
		if res.Subject != key {
			t.Errorf("Explain(%q).Subject = %q, want %q", key, res.Subject, key)
		}
	}
}

// shortestFleet builds the shapes where a depth-first walk misreports depth: a
// consumer reached both directly and through a sibling that sorts before it.
func shortestFleet(t *testing.T) *Query {
	t.Helper()
	dep := func(name string, deps ...string) RawRevision {
		c := &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: name, Version: "1.0.0"}}
		for _, d := range deps {
			c.Dependencies = append(c.Dependencies, contract.Dependency{Name: d, Ref: "oci://x/" + d, Required: true, Compatibility: "^1.0.0"})
		}
		return RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Digest: "sha256:" + name}
	}
	col := &Collection{Revisions: []RawRevision{
		// Shortcut diamonds over provider "p": z-web and a-web each depend on p
		// directly and through a sibling that sorts on the other side of them.
		dep("p"),
		dep("a-mid", "p"),
		dep("z-web", "a-mid", "p"),
		dep("z-mid", "p"),
		dep("a-web", "z-mid", "p"),
		// Deeper chain: r reaches t at depth 4 through a, and at depth 2 through z.
		dep("r", "a", "z"),
		dep("a", "b"),
		dep("b", "c"),
		dep("c", "t"),
		dep("z", "t"),
		dep("t"),
		// MaxDepth: k reaches w only through y, which it also reaches via x.
		dep("k", "x", "y"),
		dep("x", "y"),
		dep("y", "w"),
		dep("w"),
		// A cycle between two siblings of the root: no edge returns to a BFS
		// ancestor, so detection must not depend on the BFS tree.
		dep("q", "q-b", "q-c"),
		dep("q-b", "q-c"),
		dep("q-c", "q-b"),
	}}
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow}, NewMemorySource("local", "local", col))
	if err != nil {
		t.Fatal(err)
	}
	return NewQuery(snap)
}

func TestGraph_DirectDependentWinsOverIndirect(t *testing.T) {
	q := shortestFleet(t)
	res, err := q.Graph(GraphQuery{Service: "p", Direction: DirectionDependents, Transitive: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range res.Nodes {
		if n.Depth != 1 {
			t.Errorf("%s depends on p directly, got depth %d path %v", n.Name, n.Depth, n.Path)
		}
		if len(n.Path) != 2 {
			t.Errorf("%s path must be the direct edge, got %v", n.Name, n.Path)
		}
	}
	if len(res.Nodes) != 4 {
		t.Errorf("want 4 dependents of p, got %v", res.Nodes)
	}
}

func TestGraph_ShortestDepthOnDeeperChain(t *testing.T) {
	q := shortestFleet(t)
	res, err := q.Graph(GraphQuery{Service: "r", Transitive: true})
	if err != nil {
		t.Fatal(err)
	}
	got := nodeDepths(res)
	want := map[string]int{"a": 1, "z": 1, "b": 2, "t": 2, "c": 3}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("depth(%s) = %d, want %d (all: %v)", k, got[k], v, got)
		}
	}
	// Ordering rule: ascending depth, then discovery order (parent order, then key).
	var order []string
	for _, n := range res.Nodes {
		order = append(order, n.Name)
	}
	if strings.Join(order, ",") != "a,z,b,t,c" {
		t.Errorf("node order = %v, want a,z,b,t,c", order)
	}
	for _, n := range res.Nodes {
		if n.Name == "t" && strings.Join(keysToStrings(n.Path), ",") != "r,z,t" {
			t.Errorf("t path = %v, want the shortest one through z", n.Path)
		}
	}
}

func TestGraph_MaxDepthUsesShortestDepth(t *testing.T) {
	q := shortestFleet(t)
	res, err := q.Graph(GraphQuery{Service: "k", Transitive: true, MaxDepth: 2})
	if err != nil {
		t.Fatal(err)
	}
	got := nodeDepths(res)
	if got["y"] != 1 || got["w"] != 2 {
		t.Errorf("y is direct and w is two hops from k, got %v", got)
	}
}

func TestGraph_CycleBetweenSiblingsIsReported(t *testing.T) {
	q := shortestFleet(t)
	res, err := q.Graph(GraphQuery{Service: "q", Transitive: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Cycles) == 0 {
		t.Fatalf("q-b <-> q-c is a cycle, got none (nodes %v)", res.Nodes)
	}
}

func TestGraph_TruncationKeepsNearestNodes(t *testing.T) {
	q := shortestFleet(t)
	res, err := q.Graph(GraphQuery{Service: "r", Transitive: true, MaxNodes: 2})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Truncated || len(res.Nodes) != 2 {
		t.Fatalf("want 2 nodes and truncated, got %v truncated=%v", res.Nodes, res.Truncated)
	}
	for _, n := range res.Nodes {
		if n.Depth != 1 {
			t.Errorf("a capped answer keeps the nearest nodes first, got %s at depth %d", n.Name, n.Depth)
		}
	}
}

func keysToStrings(ks []ServiceKey) []string {
	out := make([]string, len(ks))
	for i, k := range ks {
		out[i] = string(k)
	}
	return out
}

func TestGraphIncludesConfigRefConsumers(t *testing.T) {
	q := configRefFleet(t)
	dependents, err := q.Graph(GraphQuery{Service: "postgresql", Direction: DirectionDependents})
	if err != nil {
		t.Fatal(err)
	}
	var reached []string
	for _, n := range dependents.Nodes {
		reached = append(reached, string(n.Key))
	}
	if strings.Join(reached, ",") != "billing,orders" {
		t.Errorf("dependents = %v", reached)
	}
	types := map[string]bool{}
	for _, e := range dependents.Edges {
		if e.FromService == "orders" {
			types[e.Type] = true
		}
	}
	if !types[RelationshipConfigRef] || len(types) != 1 {
		t.Errorf("orders edges = %v, want one configuration reference", types)
	}
	deps, err := q.Graph(GraphQuery{Service: "orders", Direction: DirectionDependencies})
	if err != nil {
		t.Fatal(err)
	}
	if len(deps.Nodes) != 1 || deps.Nodes[0].Key != "postgresql" {
		t.Errorf("orders dependencies = %+v; a policy reference and an unresolved reference stay out", deps.Nodes)
	}
	if len(deps.Unresolved) != 0 {
		t.Errorf("unresolved = %+v; an unresolved configuration reference is no unresolved dependency", deps.Unresolved)
	}
}

func TestGraphConfigRefDependents(t *testing.T) {
	q := configRefFleet(t)
	if view, _ := q.GetService("postgresql"); len(view.Dependents) != 2 {
		t.Errorf("Dependents = %v", view.Dependents)
	}
	if view, _ := q.GetService("policies"); len(view.Dependents) != 1 || view.Dependents[0] != "postgresql" {
		t.Errorf("a policy reference is no dependent: %v", view.Dependents)
	}
	if got := q.snap.reverseDeps[NewServiceKey("cache")]; len(got) != 0 {
		t.Errorf("an unresolved reference reached reverseDeps: %v", got)
	}
}

// twoClusterPayments runs payments in clusters A and B; orders only in A.
func twoClusterPayments(t *testing.T, extra ...Source) *Query {
	t.Helper()
	return NewQuery(buildClusterSnap(t, append([]Source{
		NewMemorySource("eu", SourceKindKubernetes, &Collection{Cluster: clusterOf(clusterA, "eu-prod", ClusterNameFromContext), Targets: []RawTarget{workload("payments", "payments"), workload("orders", "orders")}}),
		NewMemorySource("us", SourceKindKubernetes, &Collection{Cluster: clusterOf(clusterB, "us-prod", ClusterNameFromContext), Targets: []RawTarget{workload("payments", "payments")}}),
	}, extra...)...))
}

func TestGetTargetLegacyKeyResolvesWhenUnique(t *testing.T) {
	v, err := twoClusterPayments(t).GetTarget(string(NewTargetKey("orders", "kubernetes", "orders")))
	if err != nil {
		t.Fatal(err)
	}
	if want := NewClusterTargetKey(clusterA, "orders", "kubernetes", "orders"); v.Target.Key != want {
		t.Errorf("key = %q, want the canonical %q", v.Target.Key, want)
	}
}

func TestGetTargetLegacyKeyAmbiguousListsCandidates(t *testing.T) {
	legacy := string(NewTargetKey("payments", "kubernetes", "payments"))
	_, err := twoClusterPayments(t).GetTarget(legacy)
	var amb *TargetKeyAmbiguousError
	if !errors.As(err, &amb) {
		t.Fatalf("want TargetKeyAmbiguousError, got %v", err)
	}
	if amb.Key != legacy || len(amb.Candidates) != 2 {
		t.Fatalf("ambiguity = %+v", amb)
	}
	b, a := amb.Candidates[0], amb.Candidates[1]
	if b.Key != string(NewClusterTargetKey(clusterB, "payments", "kubernetes", "payments")) || b.Label != "us-prod / payments / payments" ||
		a.Key != string(NewClusterTargetKey(clusterA, "payments", "kubernetes", "payments")) || a.Label != "eu-prod / payments / payments" || a.Kind != KindTarget {
		t.Errorf("candidates sorted by key with display labels: %+v", amb.Candidates)
	}
	if !strings.Contains(err.Error(), "ambiguous target key: this target key names targets in more than one cluster; choose one; candidates:\n  us-prod / payments / payments   "+b.Key) {
		t.Errorf("Error() = %q", err.Error())
	}
}

func TestGetTargetFourPartKeyInSingleClusterSnapshot(t *testing.T) {
	q := NewQuery(buildClusterSnap(t, NewMemorySource("eu", SourceKindKubernetes, &Collection{
		Cluster: clusterOf(clusterA, "eu-prod", ClusterNameFromContext), Targets: []RawTarget{workload("payments", "payments")},
	})))
	v, err := q.GetTarget(string(NewClusterTargetKey(clusterA, "payments", "kubernetes", "payments")))
	if err != nil {
		t.Fatal(err)
	}
	if v.Target.Key != NewTargetKey("payments", "kubernetes", "payments") {
		t.Errorf("a 4-part bookmark resolves to the canonical 3-part key: %q", v.Target.Key)
	}
}

func TestGetTargetFourPartKeyOtherClusterNotFound(t *testing.T) {
	q := NewQuery(buildClusterSnap(t, NewMemorySource("eu", SourceKindKubernetes, &Collection{
		Cluster: clusterOf(clusterA, "eu-prod", ClusterNameFromContext), Targets: []RawTarget{workload("payments", "payments")},
	})))
	_, err := q.GetTarget(string(NewClusterTargetKey(clusterB, "payments", "kubernetes", "payments")))
	var nf *NotFoundError
	if !errors.As(err, &nf) {
		t.Errorf("a key naming another cluster is not found, got %v", err)
	}
}

func TestGetTargetClusterlessKeyDoesNotShadowClusteredTargets(t *testing.T) {
	q := twoClusterPayments(t, NewMemorySource("inventory", "inventory", &Collection{Targets: []RawTarget{workload("payments", "payments")}}))
	legacy := string(NewTargetKey("payments", "kubernetes", "payments"))
	_, err := q.GetTarget(legacy)
	var amb *TargetKeyAmbiguousError
	if !errors.As(err, &amb) || len(amb.Candidates) != 3 {
		t.Fatalf("want three candidates, got %v", err)
	}
	var labels []string
	for _, c := range amb.Candidates {
		labels = append(labels, c.Label)
	}
	if !slices.Contains(labels, "payments/kubernetes/payments (cluster unknown)") {
		t.Errorf("the clusterless candidate says its cluster is unknown: %v", labels)
	}
}

// Every candidate a chooser offers must open its own target, the clusterless
// one included: a candidate that leads back to the chooser is a dead end.
func TestGetTargetEveryAmbiguityCandidateResolves(t *testing.T) {
	q := twoClusterPayments(t, NewMemorySource("inventory", "inventory", &Collection{Targets: []RawTarget{workload("payments", "payments")}}))
	_, err := q.GetTarget(string(NewTargetKey("payments", "kubernetes", "payments")))
	var amb *TargetKeyAmbiguousError
	if !errors.As(err, &amb) {
		t.Fatalf("want TargetKeyAmbiguousError, got %v", err)
	}
	for _, c := range amb.Candidates {
		v, err := q.GetTarget(c.Key)
		if err != nil {
			t.Fatalf("candidate %q does not resolve: %v", c.Key, err)
		}
		if string(v.Target.Key) != c.Key {
			t.Errorf("candidate %q opened %q", c.Key, v.Target.Key)
		}
	}
	if want := string(NewClusterTargetKey(UnknownClusterKeyPart, "payments", "kubernetes", "payments")); !slices.ContainsFunc(amb.Candidates, func(c EntityRef) bool { return c.Key == want }) {
		t.Errorf("the clusterless candidate is keyed %q: %+v", want, amb.Candidates)
	}
}

// A 3-part key that matches one target while another source failed is not
// proof that only one cluster holds it: the reader chooses, nothing is guessed.
func TestGetTargetLegacyKeyUnderIncompleteSourcesDoesNotResolve(t *testing.T) {
	q := twoClusterPayments(t, NewFailingSource("ap", SourceKindKubernetes, errors.New("cluster down")))
	_, err := q.GetTarget(string(NewTargetKey("orders", "kubernetes", "orders")))
	var amb *TargetKeyAmbiguousError
	if !errors.As(err, &amb) || len(amb.Candidates) != 1 || !strings.Contains(amb.Message(), "a source is incomplete") {
		t.Fatalf("want one candidate with the incomplete reason, got %v", err)
	}
	if amb.Candidates[0].Key != string(NewClusterTargetKey(clusterA, "orders", "kubernetes", "orders")) {
		t.Errorf("candidate = %+v", amb.Candidates[0])
	}
}

// A registry or telemetry source that is down holds no target, so a published
// 3-part href that matches one target still resolves while it is.
func TestGetTargetLegacyKeyIgnoresIncompleteNonTargetSources(t *testing.T) {
	q := twoClusterPayments(t,
		NewFailingSource("edge", "observation", errors.New("edge down")),
		NewMemorySource("mirror", "oci", &Collection{State: &SourceState{Status: SourcePartial}}))
	v, err := q.GetTarget(string(NewTargetKey("orders", "kubernetes", "orders")))
	if err != nil {
		t.Fatal(err)
	}
	if want := NewClusterTargetKey(clusterA, "orders", "kubernetes", "orders"); v.Target.Key != want {
		t.Errorf("key = %q, want %q", v.Target.Key, want)
	}
}

// A stored 4-part key whose target is still there with no known cluster is not
// reported as absent: the target is offered, with why it may not be the one.
func TestGetTargetFourPartKeyClusterUnknownOffersTarget(t *testing.T) {
	q := NewQuery(buildClusterSnap(t, NewMemorySource("inv", "inventory", &Collection{Targets: []RawTarget{workload("payments", "payments")}})))
	_, err := q.GetTarget(string(NewClusterTargetKey(clusterA, "payments", "kubernetes", "payments")))
	var amb *TargetKeyAmbiguousError
	if !errors.As(err, &amb) || len(amb.Candidates) != 1 || !strings.Contains(amb.Message(), "no known cluster") {
		t.Fatalf("want the clusterless target as the one candidate, got %v", err)
	}
	if amb.Candidates[0].Key != string(NewTargetKey("payments", "kubernetes", "payments")) {
		t.Errorf("candidate = %+v", amb.Candidates[0])
	}
	// The unknown-cluster key a multi-cluster answer gave it still opens it.
	v, err := q.GetTarget(string(NewClusterTargetKey(UnknownClusterKeyPart, "payments", "kubernetes", "payments")))
	if err != nil || v.Target.Key != NewTargetKey("payments", "kubernetes", "payments") {
		t.Errorf("unknown-cluster key = %v, %v", v, err)
	}
}

func TestGetTargetAmbiguityOnlyListsVisibleTargets(t *testing.T) {
	ext := func(service string) RawTarget {
		return RawTarget{Scope: "payments", Kind: "external", Name: "payments", Service: service, Compliance: StatusCompliant}
	}
	q := NewQuery(buildClusterSnap(t,
		NewMemorySource("eu", SourceKindKubernetes, &Collection{Cluster: clusterOf(clusterA, "eu-prod", ClusterNameFromContext), Targets: []RawTarget{workload("shop", "payments"), ext("payments")}}),
		NewMemorySource("us", SourceKindKubernetes, &Collection{Cluster: clusterOf(clusterB, "us-prod", ClusterNameFromContext), Targets: []RawTarget{workload("vault", "ledger"), ext("ledger")}}),
	))
	legacy := string(NewTargetKey("payments", "external", "payments"))
	var amb *TargetKeyAmbiguousError
	if _, err := q.GetTarget(legacy); !errors.As(err, &amb) {
		t.Fatalf("unrestricted, the key names two clusters: %v", err)
	}
	v, err := q.Restrict(anyCluster(func(ns string) bool { return ns != "vault" }), anyClusterKind(nil)).GetTarget(legacy)
	if err != nil {
		t.Fatalf("the only visible candidate resolves: %v", err)
	}
	if v.Target.Key != NewClusterTargetKey(clusterA, "payments", "external", "payments") {
		t.Errorf("key = %q", v.Target.Key)
	}
}

func TestEntityDetailTargetResolvesLegacyKey(t *testing.T) {
	d, err := twoClusterPayments(t).EntityDetail(KindTarget, string(NewTargetKey("orders", "kubernetes", "orders")))
	if err != nil {
		t.Fatal(err)
	}
	if want := string(NewClusterTargetKey(clusterA, "orders", "kubernetes", "orders")); d.Entity.Key != want {
		t.Errorf("entity key = %q, want the canonical %q", d.Entity.Key, want)
	}
}

func TestTargetDetailDataCarriesCluster(t *testing.T) {
	d, err := twoClusterPayments(t).EntityDetail(KindTarget, string(NewTargetKey("orders", "kubernetes", "orders")))
	if err != nil {
		t.Fatal(err)
	}
	want := Cluster{ID: clusterA, Name: "eu-prod", NameSource: ClusterNameFromContext}
	if d.Target.Cluster == nil || *d.Target.Cluster != want || d.Target.ClusterRelation != ClusterRelationRunsIn {
		t.Errorf("cluster = %+v relation = %q", d.Target.Cluster, d.Target.ClusterRelation)
	}
	if d.Entity.Key != string(NewClusterTargetKey(clusterA, "orders", "kubernetes", "orders")) {
		t.Errorf("a legacy key answers with the canonical key: %q", d.Entity.Key)
	}
}

func TestGetTargetOtherFormKeyWithNoMatchNotFound(t *testing.T) {
	single := NewQuery(buildClusterSnap(t, NewMemorySource("eu", SourceKindKubernetes, &Collection{
		Cluster: clusterOf(clusterA, "eu-prod", ClusterNameFromContext), Targets: []RawTarget{workload("payments", "payments")},
	})))
	for name, c := range map[string]struct {
		q   *Query
		key TargetKey
	}{
		"3-part in a multi-cluster snapshot":  {twoClusterPayments(t), NewTargetKey("billing", "kubernetes", "billing")},
		"4-part in a single-cluster snapshot": {single, NewClusterTargetKey(clusterA, "billing", "kubernetes", "billing")},
	} {
		var nf *NotFoundError
		if _, err := c.q.GetTarget(string(c.key)); !errors.As(err, &nf) {
			t.Errorf("%s: want NotFoundError, got %v", name, err)
		}
	}
}

func TestStatusIncludesCrossEnvironment(t *testing.T) {
	q := envFleet(t, []RawTarget{envTarget("shop", "orders", "prod"), envTarget("shop", "payments", "staging")},
		seen(wid("", "shop", "orders", "prod"), wid("", "shop", "payments", "staging"), time.Minute))
	st := q.Status(StatusQuery{Limit: 1000})
	if !slices.ContainsFunc(st.Items, func(it StatusItem) bool { return it.Code == codeCrossEnvironmentCall }) {
		t.Fatalf("status misses the cross-environment item: %+v", st.Items)
	}
}

func TestQueryBundleRepos(t *testing.T) {
	q := NewQuery(&FleetSnapshot{Revisions: map[RevisionKey]*ContractRevision{
		"a@x": {ResolvedRef: "oci://reg.io/acme/a@sha256:d"},
		"b@x": {RequestedRef: "reg.io/acme/b:1.0.0"},
		"c@x": {},
	}})
	got := q.BundleRepos()
	if len(got) != 2 || !got["reg.io/acme/a"] || !got["reg.io/acme/b"] {
		t.Fatalf("BundleRepos = %v", got)
	}
}

// TestGetServicePublishedOutranksLocal (cold test r14 C19): a checkout's
// bare key never hides the one published service of the same name, and a
// checkout alone still answers.
func TestGetServicePublishedOutranksLocal(t *testing.T) {
	snap := &FleetSnapshot{
		Services: map[ServiceKey]*ServiceRecord{
			"pw":         {Key: "pw", Name: "pw", Revisions: []RevisionKey{"pw@local"}},
			"reg%2Fo/pw": {Key: "reg%2Fo/pw", Name: "pw", Revisions: []RevisionKey{"pw@oci"}},
			"only":       {Key: "only", Name: "only", Revisions: []RevisionKey{"only@local"}},
		},
		Revisions: map[RevisionKey]*ContractRevision{
			"pw@local":   {Key: "pw@local", RequestedRef: "file://services/pw"},
			"pw@oci":     {Key: "pw@oci", RequestedRef: "oci://reg/o/pw:1.0.0"},
			"only@local": {Key: "only@local", RequestedRef: "file://only"},
		},
	}
	q := NewQuery(snap)
	if s, err := q.resolveService("pw"); err != nil || s.Key != "reg%2Fo/pw" {
		t.Errorf("pw = %v, %v; want the published one", s, err)
	}
	if s, err := q.resolveService("only"); err != nil || s.Key != "only" {
		t.Errorf("only = %v, %v; want the checkout", s, err)
	}
	// two published services of the checkout's name: neither outranks it
	snap.Services["reg2%2Fo/pw"] = &ServiceRecord{Key: "reg2%2Fo/pw", Name: "pw", Revisions: []RevisionKey{"pw@oci"}}
	if s, err := NewQuery(snap).resolveService("pw"); err != nil || s.Key != "pw" {
		t.Errorf("pw with two published = %v, %v; want the checkout", s, err)
	}
	if !NewQuery(&FleetSnapshot{Sources: []SourceState{{Kind: "local"}}}).ReadsOnlyFolders() || NewQuery(&FleetSnapshot{Sources: []SourceState{{Kind: "local"}, {Kind: "index"}}}).ReadsOnlyFolders() {
		t.Error("ReadsOnlyFolders")
	}
}

// TestDeclaredCompatibilitiesMatchTheView holds the one-pass index to
// GetService: for every service and each dependent, the range the index
// gives is the dependent's first declared dependency on it that names one.
func TestDeclaredCompatibilitiesMatchTheView(t *testing.T) {
	q := queryFleet(t)
	seen := 0
	for k := range q.Snapshot().Services {
		to, err := q.GetService(string(k))
		if err != nil {
			t.Fatal(err)
		}
		idx := q.DeclaredCompatibilities(k)
		for _, d := range to.Dependents {
			dv, err := q.GetService(string(d))
			if err != nil {
				t.Fatal(err)
			}
			want := ""
			for _, r := range dv.Dependencies {
				if r.ToService == k && want == "" {
					want = r.Compatibility
				}
			}
			if idx[d] != want {
				t.Errorf("%s -> %s: index %q, view %q", d, k, idx[d], want)
			}
			seen++
		}
	}
	if seen == 0 {
		t.Fatal("the fixture has no dependent: the check holds nothing")
	}
}
