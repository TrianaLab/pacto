package fleet

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
)

// readyContract returns a readiness assessment that passes, so a revision built
// from it never trips the MISSING_READINESS attention item (used to keep the
// product fixture's attention set predictable).
func readyContract() *contract.Readiness {
	return &contract.Readiness{
		Expires: "2099-12-31",
		Claims:  []contract.ReadinessClaim{{ID: "dash", Type: "url", Status: contract.StatusDone, Evidence: "https://x", Weight: 10}},
	}
}

// productFleet builds one rich snapshot that exercises every product-layer branch:
// exact/inferred/ambiguous/unresolved target links; compliant/non-compliant/
// unknown/stale targets; fresh/stale/absent/ancient evidence; declared, observed
// (matched) and observed-only (shadow) relationships; an unresolved declared
// dependency; an invalid revision; and available/stale/partial/unavailable sources.
func productFleet(t *testing.T) *Query {
	t.Helper()
	fresh := ptrTime(fixedNow().Add(-1 * time.Minute))
	old := ptrTime(fixedNow().Add(-2 * time.Hour))
	ancient := ptrTime(fixedNow().Add(-48 * time.Hour))

	alpha := &contract.Contract{
		PactoVersion: "2.0",
		Service:      contract.Service{Name: "alpha", Version: "1.0.0", Owner: contract.Owner{Team: "team-a", DRI: "alice"}},
		Workload:     contract.WorkloadService,
		Dependencies: []contract.Dependency{
			{Name: "leaf-svc", Ref: "oci://x/leaf", Required: true, Compatibility: "^1.0.0"},
			{Name: "ghost", Ref: "oci://x/ghost", Required: false, Compatibility: "^1.0.0"},
		},
		// A configuration reference to leaf-svc creates a config-reference edge,
		// which the dependency neighborhood must skip (it is not a dependency).
		Configurations: []contract.Configuration{{Name: "leaf-svc", Ref: "oci://x/leaf-config"}},
		Readiness:      readyContract(),
	}
	leaf := &contract.Contract{
		PactoVersion: "2.0",
		Service:      contract.Service{Name: "leaf-svc", Version: "1.0.0", Owner: contract.Owner{Team: "leaf-team"}},
		Interfaces:   []contract.Interface{{Name: "http", Type: contract.InterfaceTypeOpenAPI, Ref: "interfaces/openapi.json"}},
		Readiness:    readyContract(),
	}
	leafFS := fstest.MapFS{"interfaces/openapi.json": {Data: []byte(smallOpenAPI)}}
	// Two same-version "beta" revisions with different content (distinct
	// content-derived keys but a colliding version) make a version-only target
	// reference ambiguous.
	beta1 := &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "beta", Version: "2.0.0", Owner: contract.Owner{Team: "team-b"}}, Readiness: readyContract(), Capabilities: []contract.Capability{{Type: contract.CapabilityHealth}}}
	beta2 := &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "beta", Version: "2.0.0", Owner: contract.Owner{Team: "team-b"}}, Readiness: readyContract()}
	solo := &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "solo", Version: "1.0.0", Owner: contract.Owner{Team: "solo-team"}}, Readiness: readyContract()}

	local := NewMemorySource("local", "local", &Collection{
		Revisions: []RawRevision{
			{Bundle: &contract.Bundle{Contract: alpha, FS: fstest.MapFS{}}, Digest: "sha256:alpha"},
			{Bundle: &contract.Bundle{Contract: leaf, FS: leafFS}, Digest: "sha256:leaf", ResolvedRef: "oci://x/leaf:1.0.0"},
			{Bundle: &contract.Bundle{Contract: beta1, FS: fstest.MapFS{"a.txt": {Data: []byte("A")}}}, Domain: "", Digest: "sha256:beta1"},
			{Bundle: &contract.Bundle{Contract: beta2, FS: fstest.MapFS{"b.txt": {Data: []byte("B")}}}, Domain: "", Digest: "sha256:beta2"},
			{Bundle: &contract.Bundle{Contract: solo, FS: fstest.MapFS{}}, Digest: "sha256:solo"},
			{Bundle: &contract.Bundle{Contract: mustParse(t, invalidYAML), RawYAML: []byte(invalidYAML), FS: fstest.MapFS{}}},
		},
		Targets: []RawTarget{
			{Scope: "prod", Kind: "k8s", Name: "alpha-app", Service: "alpha", Digest: "sha256:alpha", Compliance: StatusCompliant, EvidenceAt: fresh, Labels: map[string]string{"tier": "gold"},
				Coverage: &Coverage{Evaluated: 3, Required: 5}, ObservedRuntime: map[string]any{"replicas": 3}},
			{Scope: "prod", Kind: "k8s", Name: "leaf-app", Service: "leaf-svc", ResolvedRef: "oci://x/leaf:1.0.0", Compliance: StatusCompliant, EvidenceAt: fresh},
			{Scope: "prod", Kind: "k8s", Name: "beta-app", Service: "beta", ResolvedRef: "reg/beta:2.0.0", Compliance: StatusNonCompliant, EvidenceAt: old,
				Findings: []finding.Finding{{Code: "DRIFT", Severity: finding.SeverityError, Subject: finding.SubjectRef{Kind: "interface", Name: "http"}, Message: "runtime drift"}}},
			{Scope: "prod", Kind: "k8s", Name: "solo-app", Service: "solo", Digest: "sha256:nomatch", Compliance: StatusUnknown},
			{Scope: "prod", Kind: "k8s", Name: "alpha-ancient", Service: "alpha", Digest: "sha256:alpha", Compliance: StatusCompliant, EvidenceAt: ancient},
		},
		Observed: []ObservedEdge{
			{From: "alpha", To: "leaf-svc", Count: 5, FirstSeen: fixedNow().Add(-2 * time.Hour), LastSeen: fixedNow().Add(-30 * time.Minute)},
			{From: "beta", To: "alpha", Count: 3, FirstSeen: fixedNow().Add(-90 * time.Minute), LastSeen: fixedNow().Add(-45 * time.Minute)},
		},
	})
	staleSrc := NewMemorySource("stale-oci", "oci", &Collection{State: &SourceState{Status: SourceStale}})
	partialSrc := NewMemorySource("partial-oci", "oci", &Collection{State: &SourceState{Status: SourcePartial}})
	downSrc := NewFailingSource("down", "oci", errors.New("registry unreachable"))

	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow, FreshnessWindow: time.Hour}, local, staleSrc, partialSrc, downSrc)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return NewQuery(snap)
}

// declaredCount and inferredCount are the populations the facts
// services.declared and services.inferred count over the fleet (pkg/facts).
func declaredCount(q *Query) int {
	keys, _ := q.EntityKeys(ServicesFilter(EntityFilter{}, DeclarationDeclared))
	return len(keys)
}

func inferredCount(q *Query) int {
	keys, _ := q.EntityKeys(ServicesFilter(EntityFilter{}, DeclarationInferred))
	return len(keys)
}

func TestOverview_Counts(t *testing.T) {
	q := productFleet(t)
	ov := q.Overview()

	if ov.Meta.SchemaVersion != ProductSchemaVersion {
		t.Errorf("schema version = %q", ov.Meta.SchemaVersion)
	}
	if q.ProductMeta().SchemaVersion != ProductSchemaVersion || q.ProductMeta().SnapshotID != ov.Meta.SnapshotID {
		t.Errorf("ProductMeta accessor disagrees with the overview meta")
	}
	if ov.Meta.Completeness != CompletenessPartial {
		t.Errorf("a failing source must make the snapshot partial, got %q", ov.Meta.Completeness)
	}
	s := ov.Summary
	checks := map[string]struct{ got, want int }{
		"services":                  {declaredCount(q), 5},
		"servicesNeedingAttention":  {s.ServicesNeedingAttention, 5},
		"invalidRevisions":          {s.InvalidRevisions, 1},
		"exactTargetLinks":          {s.ExactTargetLinks, 2},
		"inferredTargetLinks":       {s.InferredTargetLinks, 1},
		"ambiguousTargetLinks":      {s.AmbiguousTargetLinks, 1},
		"unresolvedTargetLinks":     {s.UnresolvedTargetLinks, 1},
		"nonCompliantTargets":       {s.NonCompliantTargets, 1},
		"unknownTargets":            {s.UnknownTargets, 1},
		"staleTargets":              {s.StaleTargets, 2},
		"unresolvedRelationships":   {s.UnresolvedRelationships, 1},
		"observedOnlyRelationships": {s.ObservedOnlyRelationships, 1},
		"degradedSources":           {s.DegradedSources, 1},
		"staleSources":              {s.StaleSources, 1},
		"unavailableSources":        {s.UnavailableSources, 1},
		"recentEvidence":            {s.RecentEvidence, 3},
	}
	for name, c := range checks {
		if c.got != c.want {
			t.Errorf("summary.%s = %d, want %d", name, c.got, c.want)
		}
	}
}

// Freshness is only a proportion once "never observed at all" is its own bucket, so
// the overview carries the whole evidence partition and not just the stale count.
// The flat StaleTargets field stays the same number by construction; if the two ever
// diverge, one of the two entry points is lying about the same population.
func TestOverview_EvidenceWindowPartitionsTheTargetPopulation(t *testing.T) {
	q := productFleet(t)
	s := q.Overview().Summary
	ev := s.Evidence
	if ev.WithEvidence != 4 || ev.WithoutEvidence != 1 {
		t.Errorf("evidence split = %d observed / %d never observed, want 4/1", ev.WithEvidence, ev.WithoutEvidence)
	}
	if ev.WithEvidence+ev.WithoutEvidence != s.Targets {
		t.Errorf("the buckets must cover all %d targets, got %d", s.Targets, ev.WithEvidence+ev.WithoutEvidence)
	}
	if ev.Stale != s.StaleTargets {
		t.Errorf("evidence.stale = %d but staleTargets = %d: the same population under two numbers", ev.Stale, s.StaleTargets)
	}
	if ev.Oldest == nil || ev.Newest == nil || !ev.Oldest.Before(*ev.Newest) {
		t.Errorf("evidence span = %v..%v, want a real oldest-before-newest window", ev.Oldest, ev.Newest)
	}
}

// assertEvidenceNewestFirst fails if the evidence items are not in newest-first order.
func assertEvidenceNewestFirst(t *testing.T, items []EvidenceItem) {
	t.Helper()
	for i := 1; i < len(items); i++ {
		a, b := items[i-1].At, items[i].At
		if a != nil && b != nil && a.Before(*b) {
			t.Error("recent evidence not sorted newest-first")
		}
	}
}

func TestOverview_EntryPointsAndEvidence(t *testing.T) {
	q := productFleet(t)
	ov := q.Overview()

	// Every entry point has a non-empty route and a positive count.
	if len(ov.EntryPoints) == 0 {
		t.Fatal("expected entry points for a fleet needing attention")
	}
	for _, ep := range ov.EntryPoints {
		if ep.View == "" || ep.Count <= 0 {
			t.Errorf("entry point %q: view=%q count=%d", ep.Label, ep.View, ep.Count)
		}
	}
	// Recent evidence is an explicit preview: newest-first, bounded, each item
	// navigable, with a true total and count.
	re := ov.RecentEvidence
	if re.Total != 3 || re.Count != 3 || len(re.Items) != 3 || re.Truncated {
		t.Fatalf("recent evidence preview = {total:%d count:%d items:%d trunc:%v}, want 3/3/3/false", re.Total, re.Count, len(re.Items), re.Truncated)
	}
	assertEvidenceNewestFirst(t, re.Items)
	if re.Items[0].Target.Key == "" {
		t.Error("evidence target must carry a canonical key")
	}
	// Attention on the overview is an explicit preview bounded to the top items.
	if ov.Attention.Count > overviewAttentionLimit || len(ov.Attention.Items) > overviewAttentionLimit {
		t.Errorf("overview attention not bounded: %d", ov.Attention.Count)
	}
}

// An entry point is a doorway into a filtered attention list, so it must be graded the
// same way the items behind that door are graded. When the tile carried no severity the
// UI painted every one of them the same, so the overview said a confirmed drift and a
// missing readiness gate were equally urgent and the list one click later disagreed.
func TestOverview_EntryPointSeverityMatchesItsItems(t *testing.T) {
	q := productFleet(t)
	for _, ep := range q.Overview().EntryPoints {
		if ep.Severity == "" {
			t.Errorf("entry point %q carries no severity", ep.Label)
			continue
		}
		if ep.Category == "" || ep.View != EntryPointAttention {
			continue // uncategorised doorways span every grade; sources carry no items
		}
		page, err := q.Attention(AttentionFilter{Category: ep.Category, Limit: 1000})
		if err != nil {
			t.Fatalf("attention for category %q: %v", ep.Category, err)
		}
		if len(page.Items) == 0 {
			t.Errorf("entry point %q has count %d but its category is empty", ep.Label, ep.Count)
			continue
		}
		for _, it := range page.Items {
			if it.Severity != ep.Severity {
				t.Errorf("category %q: tile graded %q, item %q graded %q", ep.Category, ep.Severity, it.Code, it.Severity)
			}
		}
	}
}

func TestOverview_EmptyFleetHasNoEntryPoints(t *testing.T) {
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	eq := NewQuery(snap)
	ov := eq.Overview()
	if len(ov.EntryPoints) != 0 {
		t.Errorf("empty fleet must have no entry points, got %+v", ov.EntryPoints)
	}
	if n := declaredCount(eq); n != 0 {
		t.Errorf("empty fleet services = %d", n)
	}
}

func TestAttention_AllAndOrdering(t *testing.T) {
	q := productFleet(t)
	list, err := q.Attention(AttentionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if list.Meta.SchemaVersion != ProductSchemaVersion {
		t.Errorf("schema version = %q", list.Meta.SchemaVersion)
	}
	// 8 plus 9 knowledge items: no summary and no domain on each of the four
	// readable services, and the service whose only contract is invalid.
	if list.Total != 17 {
		t.Fatalf("total attention = %d, want 17 (items: %+v)", list.Total, codesOf(list.Items))
	}
	// Errors lead, info trails.
	if list.Items[0].Severity != severityError {
		t.Errorf("first item severity = %q, want error", list.Items[0].Severity)
	}
	if last := list.Items[len(list.Items)-1]; last.Severity != severityInfo {
		t.Errorf("last item severity = %q, want info", last.Severity)
	}
	// Every item references a real entity by canonical key and recommends a step.
	for _, it := range list.Items {
		if it.Entity.Key == "" || it.NextStep == "" {
			t.Errorf("attention item %q not fully navigable: %+v", it.Code, it)
		}
	}
}

func TestAttention_Filters(t *testing.T) {
	q := productFleet(t)
	cases := []struct {
		name   string
		filter AttentionFilter
		want   int
	}{
		{"category non-compliant", AttentionFilter{Category: categoryNonCompliant}, 1},
		{"category stale", AttentionFilter{Category: categoryStale}, 2},
		{"kind revision", AttentionFilter{Kind: string(KindRevision)}, 2}, // invalid + missing readiness
		{"kind target", AttentionFilter{Kind: string(KindTarget)}, 4},
		{"severity error", AttentionFilter{Severity: severityError}, 2},
		{"severity info", AttentionFilter{Severity: severityInfo}, 10}, // missing readiness + 9 knowledge items
		{"category knowledge", AttentionFilter{Category: categoryKnowledge}, 9},
		{"service beta", AttentionFilter{Service: "beta"}, 5}, // beta-app twice + beta calls alpha undeclared + no summary + no domain
		{"stale only", AttentionFilter{StaleOnly: true}, 2},
		{"owner team-a", AttentionFilter{Owner: "team-a"}, 4},                   // alpha: unresolved dep + stale alpha-ancient + no summary + no domain
		{"status NonCompliant", AttentionFilter{Status: StatusNonCompliant}, 5}, // beta-app is non-compliant AND stale; beta (non-compliant) calls alpha undeclared; beta's two knowledge items
		{"key miss", AttentionFilter{Key: "does-not-exist"}, 0},
		{"source local", AttentionFilter{Source: "local"}, 6}, // all but the unresolved-dep item (no source)
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			list, err := q.Attention(c.filter)
			if err != nil {
				t.Fatal(err)
			}
			if got := list.Total; got != c.want {
				t.Errorf("filter %+v: total = %d, want %d", c.filter, got, c.want)
			}
		})
	}
}

func TestAttention_LimitBounds(t *testing.T) {
	q := productFleet(t)
	list, err := q.Attention(AttentionFilter{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if list.Count != 2 || len(list.Items) != 2 {
		t.Errorf("limit not applied: count=%d", list.Count)
	}
	if !list.Truncated {
		t.Error("a limited attention page over its total must report truncation")
	}
	if list.Total != 17 {
		t.Errorf("total must reflect pre-limit size, got %d", list.Total)
	}
}

func TestOverview_EvidenceTruncation(t *testing.T) {
	fresh := ptrTime(fixedNow().Add(-time.Minute))
	var revs []RawRevision
	var tgts []RawTarget
	for i := 0; i < 12; i++ {
		name := fmt.Sprintf("svc%02d", i)
		revs = append(revs, RawRevision{Bundle: &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: name, Version: "1.0.0", Owner: contract.Owner{Team: "t"}}, Readiness: readyContract()}, FS: fstest.MapFS{}}, Digest: "sha256:" + name})
		tgts = append(tgts, RawTarget{Scope: "prod", Kind: "k8s", Name: name + "-app", Service: name, Digest: "sha256:" + name, Compliance: StatusCompliant, EvidenceAt: fresh})
	}
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow, FreshnessWindow: time.Hour}, NewMemorySource("local", "local", &Collection{Revisions: revs, Targets: tgts}))
	if err != nil {
		t.Fatal(err)
	}
	ov := NewQuery(snap).Overview()
	if ov.Summary.RecentEvidence != 12 {
		t.Errorf("recent-evidence count = %d, want 12 (count is not truncated)", ov.Summary.RecentEvidence)
	}
	// The recent-evidence preview reports the TRUE total (12) while carrying only the
	// bounded top items and reporting truncation, so a consumer can tell 10-of-12
	// from 10-of-10.
	re := ov.RecentEvidence
	if re.Total != 12 || re.Count != overviewEvidenceLimit || len(re.Items) != overviewEvidenceLimit || !re.Truncated {
		t.Errorf("recent-evidence preview = {total:%d count:%d items:%d trunc:%v}, want total=12 count=%d truncated", re.Total, re.Count, len(re.Items), re.Truncated, overviewEvidenceLimit)
	}
}

func codesOf(items []AttentionItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Code
	}
	return out
}

// The overview's compliance counters are a DISTRIBUTION, and a distribution needs an
// exhaustive partition of its population: ComplianceTally guarantees that over all
// seven canonical statuses plus a catch-all, and the overview used to copy out only
// five of those eight buckets. Warning, Reference and NotEvaluated targets — all
// reachable, all forwarded verbatim by the k8s, target-state and evidence sources —
// left the API entirely, so the fleet landing page drew them as an unnamed grey
// remainder while the targets list named them correctly. Two Pacto surfaces
// classifying the same targets differently is the defect; the shortfall is not the
// UI's to invent a meaning for.
func TestOverview_ComplianceBucketsPartitionTheTargetPopulation(t *testing.T) {
	c := func(name string) *contract.Contract {
		return &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: name, Version: "1.0.0", Owner: contract.Owner{Team: "t"}}, Workload: contract.WorkloadService, Readiness: readyContract()}
	}
	statuses := []string{StatusCompliant, StatusNonCompliant, StatusUnknown, StatusWarning, StatusInvalid, StatusReference, StatusNotEvaluated}
	col := &Collection{}
	for i, st := range statuses {
		name := "svc" + strconv.Itoa(i)
		col.Revisions = append(col.Revisions, RawRevision{Bundle: &contract.Bundle{Contract: c(name), FS: fstest.MapFS{}}, Digest: "sha256:" + name})
		col.Targets = append(col.Targets, RawTarget{Scope: "prod", Kind: "k8s", Name: name + "-app", Service: name, Digest: "sha256:" + name, Compliance: st})
	}
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow}, NewMemorySource("local", "local", col))
	if err != nil {
		t.Fatal(err)
	}
	s := NewQuery(snap).Overview().Summary
	buckets := map[string]int{
		StatusCompliant: s.CompliantTargets, StatusNonCompliant: s.NonCompliantTargets,
		StatusUnknown: s.UnknownTargets, StatusWarning: s.WarningTargets,
		StatusInvalid: s.InvalidTargets, StatusReference: s.ReferenceTargets,
		StatusNotEvaluated: s.NotEvaluatedTargets, "other": s.OtherComplianceTargets,
	}
	sum := 0
	for _, n := range buckets {
		sum += n
	}
	if sum != s.Targets {
		t.Errorf("compliance buckets sum to %d, want %d (the target population): %v", sum, s.Targets, buckets)
	}
	for _, st := range statuses {
		if buckets[st] != 1 {
			t.Errorf("%s targets = %d, want 1: every canonical status is its own named bucket", st, buckets[st])
		}
	}
}

// Where the targets are: one tally per scope covering every target, worst first.
func TestOverview_ByScopeCoversEveryTarget(t *testing.T) {
	s := productFleet(t).Overview().Summary
	if s.Scopes != 1 || len(s.ByScope) != 1 {
		t.Fatalf("scopes = %d (%d shown), want 1", s.Scopes, len(s.ByScope))
	}
	got := s.ByScope[0]
	want := ScopeTally{Scope: "prod", Targets: s.Targets, NonCompliant: s.NonCompliantTargets, Unknown: s.UnknownTargets, Stale: s.StaleTargets}
	if got != want {
		t.Errorf("byScope[0] = %+v, want %+v", got, want)
	}
}

// Scopes sort worst first, and a stale target counts against its scope.
func TestTallyScopes_WorstScopeFirst(t *testing.T) {
	q := NewQuery(&FleetSnapshot{Targets: map[TargetKey]*TargetRecord{
		"a": {Scope: "dev", Stale: true},
		"b": {Scope: "prod", Compliance: StatusNonCompliant},
		"c": {Scope: "prod"},
	}})
	var sum OverviewSummary
	q.tallyScopes(&sum)
	want := []ScopeTally{
		{Scope: "prod", Targets: 2, NonCompliant: 1},
		{Scope: "dev", Targets: 1, Stale: 1},
	}
	if !slices.Equal(sum.ByScope, want) {
		t.Errorf("byScope = %+v, want %+v", sum.ByScope, want)
	}
}

// TestEntityKindsAreValidAndProductKindsASubset pins the shared kind lists the
// MCP enums and the CLI --kind checks read: every listed kind is one the query
// accepts, and the default listing kinds are among them.
func TestEntityKindsAreValidAndProductKindsASubset(t *testing.T) {
	all := EntityKinds()
	if len(all) != 12 {
		t.Fatalf("EntityKinds = %v, want all twelve kinds", all)
	}
	for _, k := range all {
		if !validEntityKind(EntityKind(k)) {
			t.Errorf("EntityKinds lists %q, which validEntityKind rejects", k)
		}
	}
	want := []string{"service", "owner", "domain", "offering"}
	if got := ProductKinds(); !slices.Equal(got, want) {
		t.Fatalf("ProductKinds = %v, want %v", got, want)
	}
	for _, k := range want {
		if !slices.Contains(all, k) {
			t.Errorf("ProductKinds lists %q, missing from EntityKinds", k)
		}
	}
}

// ListKinds picks the one kind a filter applies to, so a source, revision or
// target filter is never refused for the default product kinds.
func TestListKinds(t *testing.T) {
	cases := []struct {
		kind string
		f    EntityFilter
		want []EntityKind
	}{
		{"target", EntityFilter{Readiness: "passing"}, []EntityKind{KindTarget}},
		{"", EntityFilter{Template: TemplateOnly}, []EntityKind{KindService}},
		{"", EntityFilter{Readiness: "passing"}, []EntityKind{KindRevision}},
		{"", EntityFilter{Scope: "prod"}, []EntityKind{KindTarget}},
		{"", EntityFilter{SourceKind: "oci"}, []EntityKind{KindSource}},
		{"", EntityFilter{SourceHealth: "stale"}, []EntityKind{KindSource}},
		{"", EntityFilter{Class: "vendor-api"}, []EntityKind{KindExternal}},
		{"", EntityFilter{Caller: CallerNone}, []EntityKind{KindRepository}},
		{"", EntityFilter{Plan: PlanBlocked}, []EntityKind{KindRepository}},
		{"", EntityFilter{NoCI: true}, []EntityKind{KindRepository}},
		{"", EntityFilter{Template: TemplateExclude}, []EntityKind{KindService, KindOwner, KindDomain, KindOffering}},
		{"", EntityFilter{Service: "app"}, nil},
		{"", EntityFilter{Domain: "shop"}, nil},
		{"", EntityFilter{Source: "oci"}, nil},
	}
	for _, c := range cases {
		if got := ListKinds(c.kind, c.f); !slices.Equal(got, c.want) {
			t.Errorf("ListKinds(%q, %+v) = %v, want %v", c.kind, c.f, got, c.want)
		}
	}
}

// ServiceRef and OwnerRef are the exported forms of the package's own refs.
func TestExportedRefs(t *testing.T) {
	s := &ServiceRecord{Key: "shop/api", Name: "api", Domain: "shop", BusinessDomain: "payments"}
	if !reflect.DeepEqual(ServiceRef(s), serviceEntityRef(s)) {
		t.Errorf("ServiceRef = %+v", ServiceRef(s))
	}
	if got := OwnerRef("team:shop"); !reflect.DeepEqual(got, EntityRef{Kind: KindOwner, Key: "team:shop", Label: "shop", Secondary: "Team"}) {
		t.Errorf("OwnerRef = %+v", got)
	}
}

// UsesOf lists every declared use of a provider, whether or not it provides
// an offering, with provisioning; offering uses leave the plain one out.
func TestUsesOfAnyProvider(t *testing.T) {
	plain := svc24("plain", "16.1.0", "")
	plain.Configurations = []contract.Configuration{{Name: "db", Schema: "s.json"}}
	snap := provisioningSnap(t, 0, &Collection{Revisions: []RawRevision{ociRev(acme, plain, nil), consumer("orders", "1.3.0", "plain")}})
	q := NewQuery(snap)
	uses, _ := q.UsesOf(NewServiceKeyDomain(acme, "plain"))
	if len(uses) != 1 || uses[0].Consumer.Label != "orders" || uses[0].Via != RelationshipConfigRef || len(uses[0].Provisioning) != 1 {
		t.Fatalf("uses = %+v", uses)
	}
	if off, _ := q.offeringUses(func(*ServiceRecord) bool { return true }, ""); len(off) != 0 {
		t.Errorf("offering uses = %+v", off)
	}
}

// TemplatesReferencing lists each visible golden path once that references
// the provider through a resolved policy reference.
func TestTemplatesReferencing(t *testing.T) {
	p := ServiceKey("policy")
	edge := func(from ServiceKey, mut func(*Relationship)) Relationship {
		r := Relationship{FromService: from, ToService: p, Type: RelationshipPolicyRef, Resolved: true}
		if mut != nil {
			mut(&r)
		}
		return r
	}
	snap := &FleetSnapshot{Services: map[ServiceKey]*ServiceRecord{"b-path": {}, "a-path": {}}, templateEdges: []Relationship{
		edge("b-path", nil), edge("a-path", nil), edge("b-path", nil),
		edge("a-path", func(r *Relationship) { r.Type = RelationshipConfigRef }),
		edge("gone", nil),
		edge("a-path", func(r *Relationship) { r.Resolved = false; r.ToService = "else" }),
		edge("b-path", func(r *Relationship) { r.Hidden = true; r.ToService = "else" }),
	}}
	if got := NewQuery(snap).TemplatesReferencing(p); !slices.Equal(got, []ServiceKey{"a-path", "b-path"}) {
		t.Errorf("templates = %v", got)
	}
}

func TestParseLabels(t *testing.T) {
	if got, err := ParseLabels(nil); got != nil || err != nil {
		t.Error("no pairs is no label filter")
	}
	got, err := ParseLabels([]string{"env=prod", "team=a=b", "env=prod"})
	if err != nil || len(got) != 2 || got["env"] != "prod" || got["team"] != "a=b" {
		t.Errorf("ParseLabels = %v, %v", got, err)
	}
	// A pair the filter cannot read is refused, never dropped: dropping it
	// widens the answer past what the caller asked for.
	for _, pairs := range [][]string{{"bare"}, {"env:prod"}, {"=prod"}, {"tier=prod", "tier=pci"}} {
		var iq *InvalidQueryError
		if got, err := ParseLabels(pairs); got != nil || !errors.As(err, &iq) || iq.Field != "label" {
			t.Errorf("ParseLabels(%q) = %v, %v; want InvalidQueryError", pairs, got, err)
		}
	}
}

// TestSourceLabelNamesItsCluster: a per-cluster source reads with its cluster's
// display name, never the kube-system UID; the key stays the id.
func TestSourceLabelNamesItsCluster(t *testing.T) {
	uid := "9f1c4e2a-3b7d-4e19-a2c5-6d8f0b1e7a34"
	ref := sourceEntityRef(SourceState{ID: "targets-" + uid, Cluster: &Cluster{ID: uid, Name: "eu-prod"}})
	if ref.Key != "targets-"+uid || ref.Label != "targets-eu-prod" {
		t.Fatalf("got key %q label %q", ref.Key, ref.Label)
	}
	if l := sourceLabel(SourceState{ID: "k8s", Cluster: &Cluster{ID: uid}}); l != "k8s" {
		t.Fatalf("an unnamed cluster keeps the id, got %q", l)
	}
}
