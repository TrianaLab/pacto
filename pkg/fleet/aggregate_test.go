package fleet

import (
	"context"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/readiness"
)

// The tallies exist so a product surface can draw a proportion without counting a
// bounded preview. That only holds if their buckets are EXHAUSTIVE: every member of
// the population lands in exactly one bucket, and Total() is the population. These
// tests pin that property per tally, including the catch-all buckets that only a
// value outside the known set reaches.

func TestComplianceTally_BucketsArePartitionOfThePopulation(t *testing.T) {
	var c ComplianceTally
	for _, s := range []string{
		StatusCompliant, StatusNonCompliant, StatusNonCompliant, StatusUnknown,
		StatusWarning, StatusInvalid, StatusReference, StatusNotEvaluated,
		"SomethingElse", "",
	} {
		c.add(s)
	}
	// Every CANONICAL status has its own bucket. Other is reserved for a value this
	// build does not know -- a service with nothing running is NotEvaluated, which is
	// the ordinary case and must never be drawn as an unnamed remainder.
	want := ComplianceTally{
		Compliant: 1, NonCompliant: 2, Unknown: 1, Warning: 1,
		Invalid: 1, Reference: 1, NotEvaluated: 1, Other: 2,
	}
	if c != want {
		t.Errorf("tally = %+v, want %+v", c, want)
	}
	if c.Total() != 10 {
		t.Errorf("Total() = %d, want 10 (the whole population, so a distribution has a denominator)", c.Total())
	}
}

// The population is read from CanonicalStatuses rather than listed here, so the
// two cannot drift: adding a status to the vocabulary without giving it a bucket
// would leave part of a real population in the catch-all, and a hand-kept list
// here would simply not mention the new status.
func TestComplianceTally_EveryCanonicalStatusHasItsOwnBucket(t *testing.T) {
	for _, s := range CanonicalStatuses() {
		var c ComplianceTally
		c.add(s)
		if c.Other != 0 {
			t.Errorf("canonical status %q fell through to Other", s)
		}
	}
}

func TestLinkTally_BucketsArePartitionOfThePopulation(t *testing.T) {
	var l LinkTally
	l.add(&TargetRecord{RevisionMatch: revisionMatchExact})
	l.add(&TargetRecord{RevisionMatch: revisionMatchInferred})
	l.add(&TargetRecord{Limitations: []Limitation{{Code: LimitationRevisionAmbiguous}}})
	l.add(&TargetRecord{})
	want := LinkTally{Exact: 1, Inferred: 1, Ambiguous: 1, Unresolved: 1}
	if l != want {
		t.Errorf("tally = %+v, want %+v", l, want)
	}
	if l.Total() != 4 {
		t.Errorf("Total() = %d, want 4", l.Total())
	}
}

func TestSeverityTally_BucketsArePartitionOfThePopulation(t *testing.T) {
	var s SeverityTally
	for _, sev := range []finding.Severity{
		finding.SeverityError, finding.SeverityWarning, finding.SeverityWarning,
		finding.SeverityInfo, finding.Severity("whatever"),
	} {
		s.add(sev)
	}
	want := SeverityTally{Errors: 1, Warnings: 2, Infos: 1, Unknown: 1}
	if s != want {
		t.Errorf("tally = %+v, want %+v", s, want)
	}
	if s.Total() != 5 {
		t.Errorf("Total() = %d, want 5", s.Total())
	}
}

// Fresh / stale / no-evidence must partition the population: a target nobody has
// observed is NOT stale evidence, it is no evidence, and folding the two together
// would report an observation that was never made.
func TestEvidenceWindow_NoEvidenceIsNotStaleEvidence(t *testing.T) {
	oldest := fixedNow().Add(-48 * time.Hour)
	newest := fixedNow().Add(-1 * time.Minute)
	mid := fixedNow().Add(-2 * time.Hour)

	var w EvidenceWindow
	w.add(&TargetRecord{EvidenceAt: &mid})
	w.add(&TargetRecord{EvidenceAt: &oldest, Stale: true})
	w.add(&TargetRecord{EvidenceAt: &newest, Quarantined: true})
	w.add(&TargetRecord{}) // never observed

	if w.WithEvidence != 3 || w.WithoutEvidence != 1 {
		t.Errorf("evidence split = %d with / %d without, want 3/1", w.WithEvidence, w.WithoutEvidence)
	}
	if w.Stale != 1 || w.Quarantined != 1 {
		t.Errorf("stale/quarantined = %d/%d, want 1/1", w.Stale, w.Quarantined)
	}
	if w.WithEvidence+w.WithoutEvidence != 4 {
		t.Errorf("the buckets must cover the population, got %d of 4", w.WithEvidence+w.WithoutEvidence)
	}
	if w.Oldest == nil || !w.Oldest.Equal(oldest) {
		t.Errorf("oldest = %v, want %v", w.Oldest, oldest)
	}
	if w.Newest == nil || !w.Newest.Equal(newest) {
		t.Errorf("newest = %v, want %v", w.Newest, newest)
	}
}

// A service whose only revision is invalid and whose revisions are unused is the
// case where "how much of what we know is actually running" answers zero. The
// summary must say so from the COMPLETE populations, not from a preview.
func TestServiceSummary_CountsInvalidAndUnusedRevisions(t *testing.T) {
	q := productFleet(t)
	d, err := q.EntityDetail(KindService, "bad-svc")
	if err != nil {
		t.Fatal(err)
	}
	sum := d.Service.Summary
	if sum.Revisions != 1 || sum.InvalidRevisions != 1 {
		t.Errorf("revisions = %d (%d invalid), want 1 (1 invalid)", sum.Revisions, sum.InvalidRevisions)
	}
	if sum.RevisionsInUse != 0 {
		t.Errorf("no target runs this service, so RevisionsInUse = %d, want 0", sum.RevisionsInUse)
	}
	if sum.Targets != 0 || sum.Compliance.Total() != 0 || sum.Links.Total() != 0 {
		t.Errorf("a service with no targets must tally an empty population: %+v", sum)
	}
}

// An owner page draws its posture from OwnerSummary, so the summary has to cover
// the owner's WHOLE estate over the same populations its previews list. team-a owns
// one service with two targets, one of them observed 48h ago.
func TestOwnerSummary_CoversTheOwnersCompleteEstate(t *testing.T) {
	q := productFleet(t)
	d, err := q.EntityDetail(KindOwner, "team:team-a")
	if err != nil {
		t.Fatal(err)
	}
	sum := d.Owner.Summary
	if sum.Services != 1 || sum.Revisions != 1 || sum.Targets != 2 {
		t.Errorf("estate = %d services / %d revisions / %d targets, want 1/1/2", sum.Services, sum.Revisions, sum.Targets)
	}
	// The previews and the summary must describe ONE population, or the page draws a
	// proportion of "the first 200" and calls it the owner's estate.
	if d.Owner.Services.Total != sum.Services || d.Owner.Revisions.Total != sum.Revisions || d.Owner.Deployments.Total != sum.Targets {
		t.Errorf("summary and previews disagree: %+v vs services=%d revisions=%d deployments=%d",
			sum, d.Owner.Services.Total, d.Owner.Revisions.Total, d.Owner.Deployments.Total)
	}
	if sum.Compliance.Compliant != 2 || sum.Compliance.Total() != 2 {
		t.Errorf("compliance = %+v, want both targets compliant", sum.Compliance)
	}
	if sum.Links.Exact != 2 || sum.Links.Total() != 2 {
		t.Errorf("links = %+v, want both targets matched by digest", sum.Links)
	}
	if sum.Evidence.WithEvidence != 2 || sum.Evidence.Stale != 1 {
		t.Errorf("evidence = %+v, want 2 observed of which 1 stale", sum.Evidence)
	}
}

// Findings are tallied per owner from the owner's own targets: team-b's single
// non-compliant target carries one error, and an owner page that could not say so
// would send its reader to the fleet backlog to find their own drift.
func TestOwnerSummary_TalliesFindingsAndInvalidRevisions(t *testing.T) {
	q := productFleet(t)
	d, err := q.EntityDetail(KindOwner, "team:team-b")
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Owner.Summary.Findings; got.Errors != 1 || got.Total() != 1 {
		t.Errorf("team-b findings = %+v, want exactly 1 error", got)
	}
	// platform owns only the invalid revision and nothing running: the estate is real
	// but every target-scoped population is empty, and "no evidence" is the answer.
	p, err := q.EntityDetail(KindOwner, "team:platform")
	if err != nil {
		t.Fatal(err)
	}
	sum := p.Owner.Summary
	if sum.InvalidRevisions != 1 {
		t.Errorf("invalid revisions = %d, want 1", sum.InvalidRevisions)
	}
	if sum.Targets != 0 || sum.Compliance.Total() != 0 || sum.Links.Total() != 0 || sum.Evidence.WithEvidence != 0 || sum.Findings.Total() != 0 {
		t.Errorf("an owner with nothing running must tally an empty population: %+v", sum)
	}
}

// A target has no owner of its own; it borrows its logical service's. When the
// service record is missing there is nobody to page, and the block must be absent
// rather than an empty owner that reads as "unowned".
func TestTargetOwnership_AbsentWithoutAServiceRecord(t *testing.T) {
	if got := targetOwnership(nil); got != nil {
		t.Errorf("targetOwnership(nil) = %+v, want nil", got)
	}
}

// Owners and sources have no parent service, so a service filter can never match
// one -- it must exclude them rather than fall through to a key comparison.
func TestEntityInService_KindsWithoutAParentServiceNeverMatch(t *testing.T) {
	for _, kind := range []EntityKind{KindOwner, KindSource} {
		r := EntityRef{Kind: kind, Key: "alpha", ParentService: "alpha"}
		if entityInService(r, "alpha") {
			t.Errorf("%s must not match a service filter", kind)
		}
	}
	if !entityInService(EntityRef{Kind: KindTarget, ParentService: "alpha"}, "alpha") {
		t.Error("a target of the service must match")
	}
}

// guardedRevisionDetail builds the one revision both declared-content tests read: two
// policies (one inline schema, one remote ref) and two capabilities (one bound over an
// interface, one unbound). Shared so each test asserts one thing.
func guardedRevisionDetail(t *testing.T) *RevisionDetailData {
	t.Helper()
	c := &contract.Contract{
		PactoVersion: "2.0",
		Service:      contract.Service{Name: "guarded", Version: "1.0.0", Owner: contract.Owner{Team: "sec"}},
		Interfaces:   []contract.Interface{{Name: "http", Type: contract.InterfaceTypeOpenAPI, Ref: "interfaces/openapi.json"}},
		Policies: []contract.Policy{
			{Name: "pii", Schema: "policy/schema.json", Target: "data"},
			{Name: "retention", Ref: "oci://x/retention"},
		},
		Capabilities: []contract.Capability{
			{Type: contract.CapabilityHealth, Binding: &contract.CapabilityBinding{
				Type: contract.CapabilityBindingHTTP, Interface: "http", Path: "/healthz",
			}},
			{Type: contract.CapabilityMetrics},
		},
		Publish:    &contract.Publish{Bundle: "oci://ghcr.io/acme/guarded", Sign: &contract.PublishSign{Keyless: true, Identity: "ci@acme", Issuer: "https://token.actions.githubusercontent.com"}},
		Checks:     []contract.Check{{Name: "smoke", File: "checks/smoke.yaml"}},
		Extensions: map[string]any{"acme": map[string]any{"tier": "gold"}},
	}
	src := NewMemorySource("local", "local", &Collection{Revisions: []RawRevision{{
		Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{"interfaces/openapi.json": {Data: []byte(smallOpenAPI)}}},
		Digest: "sha256:guarded",
	}}})
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow}, src)
	if err != nil {
		t.Fatal(err)
	}
	q := NewQuery(snap)
	d, err := q.EntityDetail(KindRevision, revKeyOf(t, q, "guarded"))
	if err != nil {
		t.Fatal(err)
	}
	return d.Revision
}

// The declared content of a revision has to reach the product detail: "2 policies" with
// no way to see which two is the information loss the contract inspector exists to undo.
func TestRevisionDetail_ProjectsDeclaredPolicies(t *testing.T) {
	pol := guardedRevisionDetail(t).Policies
	if pol.Total != 2 || pol.Count != 2 || pol.Truncated {
		t.Fatalf("policies preview = %+v, want 2 of 2 untruncated", pol)
	}
	if pol.Items[0].Name != "pii" || pol.Items[0].Schema != "policy/schema.json" || pol.Items[0].Target != "data" {
		t.Errorf("declared policy lost its content: %+v", pol.Items[0])
	}
	if pol.Items[1].Ref != "oci://x/retention" {
		t.Errorf("a referenced policy must keep its ref: %+v", pol.Items[1])
	}
}

// The contract page shows every declared section (#600 P20): what the revision
// publishes and how it signs, the suites it ships and its extensions.
func TestRevisionDetail_ProjectsPublishChecksAndExtensions(t *testing.T) {
	d := guardedRevisionDetail(t)
	if d.Publish == nil || d.Publish.Bundle != "oci://ghcr.io/acme/guarded" || d.Publish.Sign == nil || d.Publish.Sign.Identity != "ci@acme" {
		t.Errorf("publish = %+v", d.Publish)
	}
	if len(d.Checks) != 1 || d.Checks[0].File != "checks/smoke.yaml" {
		t.Errorf("checks = %+v", d.Checks)
	}
	if d.Extensions.Count != 1 || d.Extensions.Items[0].Key != "acme.tier" || d.Extensions.Items[0].Value != "gold" {
		t.Errorf("extensions = %+v", d.Extensions)
	}
}

// A capability is only actionable with its binding: "health" tells you nothing, "health
// over the http interface at /healthz" tells you where to look.
func TestRevisionDetail_ProjectsDeclaredCapabilitiesWithTheirBindings(t *testing.T) {
	caps := guardedRevisionDetail(t).Capabilities
	if caps.Total != 2 || caps.Count != 2 {
		t.Fatalf("capabilities preview = %+v, want 2 of 2", caps)
	}
	b := caps.Items[0].Binding
	if b == nil || b.Type != contract.CapabilityBindingHTTP || b.Interface != "http" || b.Path != "/healthz" {
		t.Errorf("capability binding lost: %+v", caps.Items[0])
	}
	if caps.Items[1].Binding != nil {
		t.Errorf("an unbound capability must not gain a binding: %+v", caps.Items[1])
	}
}

// The attention tallies are what a triage chart is drawn from, so they must cover the
// FILTERED POPULATION (not the page) and they must keep a canonical, stable order. A
// chart that reorders itself between two loads of the same list teaches nothing.
func TestAttentionCategories_CanonicalOrderWithZerosAndUnknowns(t *testing.T) {
	items := []AttentionItem{
		{Category: "readiness"}, {Category: "readiness"}, {Category: "non-compliant"},
		// A category a newer engine emits must appear as itself, after the known ones,
		// rather than silently vanishing from a chart that claims to cover everything.
		{Category: "a-future-category"}, {Category: "zzz-another"},
	}
	got := attentionCategories(items)
	var order []string
	sum := 0
	for _, b := range got {
		order = append(order, b.Category)
		sum += b.Count
	}
	wantOrder := append(AttentionCategoriesList(), "a-future-category", "zzz-another")
	if len(order) != len(wantOrder) {
		t.Fatalf("categories = %v, want %v", order, wantOrder)
	}
	for i := range wantOrder {
		if order[i] != wantOrder[i] {
			t.Fatalf("categories = %v, want %v", order, wantOrder)
		}
	}
	if sum != len(items) {
		t.Errorf("buckets sum to %d, want %d (the buckets must partition the population)", sum, len(items))
	}
	cats := AttentionCategoriesList()
	// cluster, adoption then vulnerability came last, after the order was
	// settled: a new category is appended so no chart reshuffles.
	if !slices.Equal(cats[len(cats)-4:], []string{"unowned", "cluster", "adoption", "vulnerability"}) {
		t.Errorf("categories end with %q, want unowned, cluster, adoption then vulnerability", cats[len(cats)-4:])
	}
	if got[0].Count != 1 || got[slices.Index(cats, "readiness")].Count != 2 {
		t.Errorf("counts landed in the wrong buckets: %+v", got)
	}
}

// The severity tally is over the same filtered population, and an attention severity
// outside error/warning/info lands in the explicit unknown bucket rather than being
// dropped.
func TestAttentionSeverities_CoverEveryMatchedItem(t *testing.T) {
	items := []AttentionItem{{Severity: "error"}, {Severity: "warning"}, {Severity: "info"}, {Severity: "info"}, {Severity: "novel"}}
	got := attentionSeverities(items)
	if got.Total() != len(items) {
		t.Errorf("Total() = %d, want %d", got.Total(), len(items))
	}
	if got != (SeverityTally{Errors: 1, Warnings: 1, Infos: 2, Unknown: 1}) {
		t.Errorf("tally = %+v", got)
	}
}

// The list-level tallies must agree with Total on a real snapshot: if they disagree,
// a chart and the count beside it tell the user two different things.
func TestAttention_TalliesAgreeWithTotalOverTheWholeFilteredPopulation(t *testing.T) {
	q := productFleet(t)
	// A page far smaller than the population: the tallies must still cover all of it.
	list, err := q.Attention(AttentionFilter{Limit: 1})
	if err != nil {
		t.Fatalf("Attention: %v", err)
	}
	if list.Count >= list.Total {
		t.Fatalf("fixture does not exercise paging: count %d, total %d", list.Count, list.Total)
	}
	if list.Severities.Total() != list.Total {
		t.Errorf("severity buckets cover %d items, want the full %d matched", list.Severities.Total(), list.Total)
	}
	sum := 0
	for _, b := range list.Categories {
		sum += b.Count
	}
	if sum != list.Total {
		t.Errorf("category buckets cover %d items, want the full %d matched", sum, list.Total)
	}
}

// A declared dependency edge is per-REVISION, so a service with five revisions of the
// same three dependencies used to report thirteen "declared dependencies" beside its
// own three-item Expected dependencies list — a count that grew with release history
// instead of with the dependency set. Every drift counter is over distinct
// dependencies; an unresolved dependency keys off its raw ref, since it has no
// resolved service to key off.
func TestServiceEdgeTally_CountsDistinctDependenciesNotDeclarationRecords(t *testing.T) {
	const from = ServiceKey("shop/orders")
	decl := func(rev, to, ref string, resolved bool, rec string) Relationship {
		return Relationship{
			FromService: from, FromRevision: RevisionKey(rev), To: ref, ToService: ServiceKey(to),
			Type: RelationshipDependency, Provenance: ProvenanceDeclared,
			Resolved: resolved, Reconciliation: rec,
		}
	}
	snap := &FleetSnapshot{Relationships: []Relationship{
		// Three revisions declare the same two dependencies: two dependencies, not six.
		decl("r1", "shop/postgres", "postgres", true, ReconciliationMatched),
		decl("r1", "shop/stripe", "stripe", true, ReconciliationDeclaredNotObserved),
		decl("r2", "shop/postgres", "postgres", true, ReconciliationMatched),
		decl("r2", "shop/stripe", "stripe", true, ReconciliationDeclaredNotObserved),
		decl("r3", "shop/postgres", "postgres", true, ReconciliationMatched),
		decl("r3", "shop/stripe", "stripe", true, ReconciliationDeclaredNotObserved),
		// One unresolvable dependency, declared twice: no ToService to collapse on.
		decl("r2", "", "oci://nowhere/thing", false, ""),
		decl("r3", "", "oci://nowhere/thing", false, ""),
		// A second unresolvable one, so the ref keying is doing real work.
		decl("r3", "", "oci://nowhere/other", false, ""),
		// Observed traffic nobody declared, plus observed traffic that was declared.
		{FromService: from, ToService: "shop/audit", Type: RelationshipDependency, Provenance: ProvenanceObserved},
		{FromService: from, ToService: "shop/postgres", Type: RelationshipDependency, Provenance: ProvenanceObserved},
		// Another service's edges must not leak into this service's tally.
		{FromService: "shop/other", ToService: "shop/redis", Type: RelationshipDependency, Provenance: ProvenanceDeclared, Resolved: true},
	}}

	var sum ServiceSummary
	NewQuery(snap).tallyServiceEdges(&sum, from)

	want := ServiceSummary{
		DeclaredDependencies: 4, // postgres, stripe and the two distinct dead refs
		UnresolvedDeclared:   2, // the two dead refs, each declared by more than one revision
		ReconciledMatched:    1,
		DeclaredNotObserved:  1,
		ObservedNotDeclared:  1,
	}
	got := ServiceSummary{
		DeclaredDependencies: sum.DeclaredDependencies,
		UnresolvedDeclared:   sum.UnresolvedDeclared,
		ReconciledMatched:    sum.ReconciledMatched,
		DeclaredNotObserved:  sum.DeclaredNotObserved,
		ObservedNotDeclared:  sum.ObservedNotDeclared,
	}
	if got != want {
		t.Errorf("edge tally = %+v, want %+v", got, want)
	}
}

// TestAttentionCategoriesList_IsACopy: the canonical order cannot be changed
// through the list a caller holds.
func TestAttentionCategoriesList_IsACopy(t *testing.T) {
	got := AttentionCategoriesList()
	got[0] = "mutated"
	if AttentionCategoriesList()[0] != "non-compliant" {
		t.Fatal("the canonical order changed through a returned copy")
	}
	if c := attentionCategories(nil); c[0].Category != "non-compliant" {
		t.Errorf("counts read a mutated order: %+v", c)
	}
}

func TestPaginate(t *testing.T) {
	all := []int{0, 1, 2, 3, 4}
	for _, c := range []struct {
		limit, offset    int
		items            []int
		effLimit, effOff int
		next             int // -1 = last page
	}{
		{0, 0, []int{0, 1}, 2, 0, 2},     // default limit
		{10, 0, []int{0, 1, 2}, 3, 0, 3}, // capped
		{3, 3, []int{3, 4}, 3, 3, -1},    // last page
		{2, 9, []int{}, 2, 5, -1},        // offset past the end
	} {
		p := Paginate(all, c.limit, c.offset, 2, 3)
		if !slices.Equal(p.Items, c.items) || p.Limit != c.effLimit || p.Offset != c.effOff ||
			p.Truncated != (c.next >= 0) || (c.next >= 0 && *p.NextOffset != c.next) || (c.next < 0 && p.NextOffset != nil) {
			t.Errorf("Paginate(limit=%d, offset=%d) = %+v", c.limit, c.offset, p)
		}
	}
	p := Paginate(all, 2, 0, 2, 3)
	p.Items[0] = 99
	if all[0] != 0 {
		t.Error("Items must be a copy")
	}
}

// A dependency whose provider version falls outside the declared range, and one
// nobody can observe, are counted once per distinct dependency, like every other
// edge counter: a second declaring revision does not double count.
func TestServiceSummaryRangesAndInsufficient(t *testing.T) {
	const from = ServiceKey("shop/orders")
	decl := func(rev, to, rng, rec string) Relationship {
		return Relationship{
			FromService: from, FromRevision: RevisionKey(rev), To: to, ToService: ServiceKey(to),
			Type: RelationshipDependency, Provenance: ProvenanceDeclared,
			Resolved: true, RangeStatus: rng, Reconciliation: rec,
		}
	}
	snap := &FleetSnapshot{Relationships: []Relationship{
		decl("r1", "shop/b", RangeUnsatisfied, ReconciliationMatched),
		decl("r2", "shop/b", RangeSatisfied, ReconciliationMatched),
		decl("r1", "shop/c", "", ReconciliationInsufficient),
		decl("r2", "shop/c", "", ReconciliationInsufficient),
	}}
	var sum ServiceSummary
	NewQuery(snap).tallyServiceEdges(&sum, from)
	if sum.UnsatisfiedRanges != 1 || sum.InsufficientEvidence != 1 || sum.DeclaredDependencies != 2 {
		t.Errorf("unsatisfied = %d, insufficient = %d, declared = %d, want 1/1/2",
			sum.UnsatisfiedRanges, sum.InsufficientEvidence, sum.DeclaredDependencies)
	}
}

// Readiness is tallied over every known revision of the service, read from the
// exported field that survives the view's clone.
func TestServiceSummaryReadiness(t *testing.T) {
	view := &ServiceView{
		Service: &ServiceRecord{Key: "shop/orders"},
		Revisions: []*ContractRevision{
			{Key: "r1", Readiness: &readiness.Result{Passing: true}},
			{Key: "r2", Readiness: &readiness.Result{Expired: true}},
			{Key: "r3"},
		},
	}
	sum, _ := NewQuery(&FleetSnapshot{}).serviceSummary(view)
	if want := (ReadinessTally{Passing: 1, Expired: 1, NotDeclared: 1}); sum.Readiness != want {
		t.Errorf("readiness = %+v, want %+v", sum.Readiness, want)
	}
}

// TestServiceSeveritiesCountsEachServiceAtItsWorst: a service with an error
// and a warning counts once, as an error; info counts for neither.
func TestServiceSeveritiesCountsEachServiceAtItsWorst(t *testing.T) {
	q := &Query{snap: &FleetSnapshot{Services: map[ServiceKey]*ServiceRecord{}}}
	got := q.serviceSeverities([]AttentionItem{
		{Service: "b", Severity: severityWarning}, {Service: "b", Severity: severityError},
		{Service: "a", Severity: severityError}, {Service: "c", Severity: severityWarning},
		{Service: "d", Severity: severityInfo}, {Severity: severityError},
	})
	if got.Errors != 2 || got.Warnings != 1 || !slices.Equal(got.Erring, []string{"a", "b"}) {
		t.Fatalf("got %+v", got)
	}
}
