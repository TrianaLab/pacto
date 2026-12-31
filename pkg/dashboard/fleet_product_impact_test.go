package dashboard

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// richFleetQuery builds a fleet exercising every product-detail surface: two
// services (app depends on lib and on a non-existent "ghost", with an observed
// app->lib edge), and one app deployment carrying findings, coverage, observed
// runtime, evidence and a limitation. It is the substrate for the transport
// (href) and immutability tests.
func richFleetQuery(t *testing.T) *fleet.Query {
	t.Helper()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	ev := now.Add(-time.Hour)
	appBundle := &contract.Bundle{Contract: &contract.Contract{
		PactoVersion:   "2.0",
		Service:        contract.Service{Name: "app", Version: "1.0.0", Owner: contract.Owner{Team: "team-a"}},
		Interfaces:     []contract.Interface{{Name: "api", Type: contract.InterfaceTypeOpenAPI}},
		Configurations: []contract.Configuration{{Name: "cfg"}},
		Policies:       []contract.Policy{{Name: "pol"}},
		Capabilities:   []contract.Capability{{Type: "health"}},
		Dependencies:   []contract.Dependency{{Name: "lib", Ref: "oci://x/lib"}, {Name: "ghost", Ref: "oci://x/ghost"}},
	}, RawYAML: []byte("app"), FS: fstest.MapFS{}}
	libBundle := &contract.Bundle{Contract: &contract.Contract{
		PactoVersion: "2.0",
		Service:      contract.Service{Name: "lib", Version: "1.0.0", Owner: contract.Owner{Team: "team-b"}},
	}, RawYAML: []byte("lib"), FS: fstest.MapFS{}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("local", "local", &fleet.Collection{
			Revisions: []fleet.RawRevision{
				{Bundle: appBundle, ResolvedRef: "oci://x/app@sha256:app", Digest: "sha256:app"},
				{Bundle: libBundle, ResolvedRef: "oci://x/lib@sha256:lib", Digest: "sha256:lib"},
			},
			Targets: []fleet.RawTarget{{
				Scope: "prod", Kind: "k8s", Name: "app-1", Service: "app",
				ResolvedRef: "oci://x/app@sha256:app", Digest: "sha256:app",
				Compliance:      fleet.StatusNonCompliant,
				Findings:        []finding.Finding{{Message: "boom"}},
				Coverage:        &fleet.Coverage{Evaluated: 1, Required: 2},
				ObservedRuntime: map[string]any{"k": "v"},
				EvidenceAt:      &ev,
				Limitations:     []fleet.Limitation{{Code: "X", Message: "m"}},
			}},
			Observed: []fleet.ObservedEdge{{From: "app", To: "lib", Count: 5, FirstSeen: ev, LastSeen: ev}},
		}))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

func appRevKey(t *testing.T, q *fleet.Query) string {
	t.Helper()
	v, err := q.GetService("app")
	if err != nil {
		t.Fatal(err)
	}
	return string(v.Revisions[0].Key)
}

// impactWithRes builds a ProductImpact for the app service from a crafted result.
func impactWithRes(t *testing.T, q *fleet.Query, res *impact.Result, limit, offset int) *ProductImpact {
	t.Helper()
	snap := q.Snapshot()
	v, err := q.GetService("app")
	if err != nil {
		t.Fatal(err)
	}
	rev := v.Revisions[0]
	return toProductImpact(impact.BuildProductOutcome(q.ProductMeta(), snap, rev.ServiceKey, rev, rev, res, limit, offset, ""))
}

// adversarialImpactResult builds an impact result whose every list is above its
// bound, for the bound/paging tests. It returns the result, the consumer count
// and the (over-cap) path length.
func adversarialImpactResult() (*impact.Result, int, int) {
	const nConsumers = 250
	longPath := make([]string, impact.MaxProductPath+10)
	for i := range longPath {
		longPath[i] = fmt.Sprintf("svc-%03d", i)
	}
	consumers := make([]impact.AffectedConsumer, nConsumers)
	for i := range consumers {
		consumers[i] = impact.AffectedConsumer{Service: fmt.Sprintf("consumer-%03d", i), Path: longPath}
	}
	owners := make([]string, impact.MaxProductOwners+7)
	for i := range owners {
		owners[i] = fmt.Sprintf("owner-%03d", i)
	}
	targets := make([]string, impact.MaxProductActiveTargets+9)
	for i := range targets {
		targets[i] = fmt.Sprintf("prod/k8s/t-%03d", i)
	}
	// Analyze already capped the limitations; the product carries that truncation.
	lims := make([]fleet.Limitation, fleet.MaxMetaLimitations)
	for i := range lims {
		lims[i] = fleet.Limitation{Code: fmt.Sprintf("L%03d", i)}
	}
	return &impact.Result{Consumers: consumers, Owners: owners, ActiveTargets: targets, Limitations: lims, LimitationsTruncated: true}, nConsumers, len(longPath)
}

// TestProductImpact_ListsBounded proves owners, active targets, limitations and
// per-consumer path are all bounded above their maxima with honest metadata.
func TestProductImpact_ListsBounded(t *testing.T) {
	q := richFleetQuery(t)
	res, _, pathLen := adversarialImpactResult()
	p := impactWithRes(t, q, res, 20, 0)
	if p.Owners.Count != impact.MaxProductOwners || !p.Owners.Truncated || p.Owners.Total != len(res.Owners) {
		t.Errorf("owners not bounded: %+v", p.Owners)
	}
	if p.ActiveTargets.Count != impact.MaxProductActiveTargets || !p.ActiveTargets.Truncated {
		t.Errorf("active targets not bounded: %+v", p.ActiveTargets)
	}
	if p.Limitations.Count != fleet.MaxMetaLimitations || !p.Limitations.Truncated {
		t.Errorf("limitations not bounded: %+v", p.Limitations)
	}
	c0 := p.Consumers.Items[0]
	if !c0.PathTruncated || c0.PathTotal != pathLen || len(c0.Path) != impact.MaxProductPath {
		t.Errorf("consumer path not bounded: %+v", c0)
	}
}

// walkImpactConsumers walks every consumer page and returns the set of distinct
// consumer keys seen (asserting no page overlaps or fails to terminate).
func walkImpactConsumers(t *testing.T, q *fleet.Query, res *impact.Result, limit, total int) map[string]bool {
	t.Helper()
	seen := map[string]bool{}
	offset, guard := 0, 0
	for {
		page := impactWithRes(t, q, res, limit, offset)
		for _, c := range page.Consumers.Items {
			if seen[c.Service.Key] {
				t.Errorf("consumer %q seen twice across pages", c.Service.Key)
			}
			seen[c.Service.Key] = true
		}
		if page.Consumers.NextOffset == nil {
			return seen
		}
		offset = *page.Consumers.NextOffset
		if guard++; guard > total {
			t.Fatal("consumer paging did not terminate")
		}
	}
}

// TestProductImpact_ConsumerPaging proves consumers are stably offset-pageable
// (page 1 truncated, a full walk reconstructs every consumer once), the limit is
// capped and defaulted, and an offset beyond total is an empty final page.
func TestProductImpact_ConsumerPaging(t *testing.T) {
	q := richFleetQuery(t)
	res, n, _ := adversarialImpactResult()
	limit := 20
	p1 := impactWithRes(t, q, res, limit, 0)
	if p1.Consumers.Total != n || p1.Consumers.Count != limit || !p1.Consumers.Truncated || p1.Consumers.NextOffset == nil {
		t.Fatalf("consumer page 1 wrong: %+v", p1.Consumers)
	}
	if seen := walkImpactConsumers(t, q, res, limit, n); len(seen) != n {
		t.Errorf("paged walk saw %d consumers, want %d", len(seen), n)
	}
	if big := impactWithRes(t, q, res, impact.MaxProductConsumers+100, 0); big.Consumers.Limit != impact.MaxProductConsumers {
		t.Errorf("excessive consumer limit not capped: %d", big.Consumers.Limit)
	}
	zero := impactWithRes(t, q, &impact.Result{Consumers: res.Consumers[:5]}, 0, 0)
	if zero.Consumers.Limit != impact.DefaultProductConsumers || zero.Consumers.Truncated {
		t.Errorf("default limit / small result wrong: %+v", zero.Consumers)
	}
	if beyond := impactWithRes(t, q, res, limit, 100000); beyond.Consumers.Count != 0 || beyond.Consumers.NextOffset != nil {
		t.Errorf("offset beyond total must be an empty final page: %+v", beyond.Consumers)
	}
}

// TestProductImpact_Immutable proves a ProductImpact is fully detached from the
// raw impact result and the snapshot: deep mutation of the answer leaves a second
// identical build unchanged (item 7).
func TestProductImpact_Immutable(t *testing.T) {
	q := richFleetQuery(t)
	targetKey := string(fleet.NewTargetKey("prod", "k8s", "app-1"))
	res := &impact.Result{
		Service: "app", Classification: "BREAKING",
		Consumers: []impact.AffectedConsumer{{
			Service: "lib", Depth: 1, Direct: true, Path: []string{"app", "lib"},
			Owner: "team-b", Confidence: impact.ConfidenceContractual, CompatibilityVerdict: "incompatible",
		}},
		Owners: []string{"team-a"}, ActiveTargets: []string{targetKey},
		Limitations: []fleet.Limitation{{Code: "L1", Message: "m"}},
	}
	first := impactWithRes(t, q, res, 0, 0)
	want := mustJSONStr(t, first)
	snapBefore := mustJSONStr(t, q.Snapshot())

	// Deep-mutate every reachable field of the answer.
	first.SnapshotID = "hacked"
	first.Classification = "hacked"
	first.Service.Label = "hacked"
	first.Service.Href = "hacked"
	first.OldRevision.Key = "hacked"
	first.NewRevision.Secondary = "hacked"
	for i := range first.Consumers.Items {
		first.Consumers.Items[i].Service.Key = "hacked"
		first.Consumers.Items[i].Owner = "hacked"
		for j := range first.Consumers.Items[i].Path {
			first.Consumers.Items[i].Path[j].Href = "hacked"
		}
	}
	for i := range first.Owners.Items {
		first.Owners.Items[i].Label = "hacked"
	}
	for i := range first.ActiveTargets.Items {
		first.ActiveTargets.Items[i].Key = "hacked"
	}
	for i := range first.Limitations.Items {
		first.Limitations.Items[i].Code = "hacked"
		first.Limitations.Items[i].Message = "hacked"
	}

	if after := mustJSONStr(t, q.Snapshot()); after != snapBefore {
		t.Error("mutating a ProductImpact changed the snapshot")
	}
	second := impactWithRes(t, q, res, 0, 0)
	if got := mustJSONStr(t, second); got != want {
		t.Error("a second identical ProductImpact differs from the first (shared state leaked)")
	}
}

func mustJSONStr(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestStubProvidersForSchemaExport covers the no-op providers ExportOpenAPI wires
// for schema generation: they are registered but never invoked during export, so
// this exercises their (unreachable-in-export) error paths directly.
func TestStubProvidersForSchemaExport(t *testing.T) {
	s := &Server{}
	s.stubProvidersForSchemaExport()
	if _, err := s.opts.Fleet(context.Background()); err == nil {
		t.Error("stub fleetQuery must error")
	}
	if _, err := s.opts.Impact(context.Background(), nil, "old", "new", false); err == nil {
		t.Error("stub impactProvider must error")
	}
	if _, err := s.opts.Delivery(nil); err == nil {
		t.Error("stub delivery must error")
	}
	if _, err := s.opts.AcceptPlan(context.Background(), "", nil, ""); err == nil {
		t.Error("stub accept plan must error")
	}
	if _, err := s.opts.ClusterJoins(context.Background()); err == nil {
		t.Error("stub cluster joins must error")
	}
	if _, err := s.opts.ClusterInstall(context.Background(), "flux"); err == nil {
		t.Error("stub cluster install must error")
	}
	if _, err := s.opts.AgentPrompt("p", nil); err == nil {
		t.Error("stub agent prompt must error")
	}
	if _, err := s.opts.Recipes(context.Background()); err == nil {
		t.Error("stub recipes must error")
	}
}

// TestProductImpact_RejectsNegativePaging covers the paging-validation branch of
// the POST-impact handler.
func TestProductImpact_RejectsNegativePaging(t *testing.T) {
	q := richFleetQuery(t)
	from := appRevKey(t, q)
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil },
		staticImpact(&impact.Result{SnapshotID: q.SnapshotID()}))
	defer cancel()
	postJSON(t, base+"/api/fleet/impact", impactRequest{SnapshotID: q.SnapshotID(), FromRevisionKey: from, ToRevisionKey: from, Limit: -1}, http.StatusUnprocessableEntity, nil)
}

// TestProductOwnership_AbsentStaysAbsent covers the absent-ownership branch: a
// target whose logical service record is missing carries no owner block, and the
// transport must pass that absence through rather than emit an empty owner, which
// would read as "nobody owns this" instead of "we do not know".

// TestProductImpact_OutcomeFilter: a lane's "List all N" lands on a page of that
// outcome whose matching count is N, while the figure's tallies stay whole; an
// outcome the engine does not know is rejected.
func TestProductImpact_OutcomeFilter(t *testing.T) {
	q := twoDomainDashboardQuery(t)
	from := revKeyForDomain(t, q, "domain-a")
	res := &impact.Result{SnapshotID: q.SnapshotID(), Consumers: []impact.AffectedConsumer{
		{Service: "a", CompatibilityVerdict: impact.CompatibilityCompatible},
		{Service: "b", CompatibilityVerdict: impact.CompatibilityIncompatible},
		{Service: "c", CompatibilityVerdict: impact.CompatibilityUnknown},
	}}
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil }, staticImpact(res))
	defer cancel()
	var out ProductImpact
	postJSON(t, base+"/api/fleet/impact", impactRequest{SnapshotID: q.SnapshotID(), FromRevisionKey: from, ToRevisionKey: from, Outcome: impact.OutcomeUnknown}, http.StatusOK, &out)
	if c := out.Consumers; c.Matching != 1 || c.Total != 3 || len(c.Items) != 1 || c.Items[0].CompatibilityVerdict != impact.CompatibilityUnknown || c.Outcome != impact.OutcomeUnknown {
		t.Errorf("unknown page = matching %d, total %d, items %+v", c.Matching, c.Total, c.Items)
	}
	postJSON(t, base+"/api/fleet/impact", impactRequest{SnapshotID: q.SnapshotID(), FromRevisionKey: from, ToRevisionKey: from, Outcome: "refused"}, http.StatusUnprocessableEntity, nil)
}

// TestImpactAnswerCarriesRefusals: a blocked change answer carries impact's
// refusals, each with the command that compares the two revisions again,
// bounded with their total; an answer that is not blocked carries none.
func TestImpactAnswerCarriesRefusals(t *testing.T) {
	q := twoDomainDashboardQuery(t)
	from := revKeyForDomain(t, q, "domain-a")
	consumers := make([]impact.AffectedConsumer, maxImpactRefusals+10)
	for i := range consumers {
		consumers[i] = impact.AffectedConsumer{Service: fmt.Sprintf("c%02d", i), Compatibility: "^1.0.0", CompatibilityVerdict: impact.CompatibilityIncompatible, Targets: []string{"prod/k8s/c"}}
	}
	res := &impact.Result{SnapshotID: q.SnapshotID(), Service: "a", NewVersion: "2.0.0", Classification: "BREAKING", Gate: impact.GateBlocked, Consumers: consumers}
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil }, staticImpact(res))
	defer cancel()
	var out ProductImpact
	postJSON(t, base+"/api/fleet/impact", impactRequest{SnapshotID: q.SnapshotID(), FromRevisionKey: from, ToRevisionKey: from}, http.StatusOK, &out)
	if len(out.Refusals) != maxImpactRefusals || out.RefusalsTotal != len(consumers) {
		t.Fatalf("refusals = %d of %d", len(out.Refusals), out.RefusalsTotal)
	}
	r := out.Refusals[0]
	if r.Code != refusal.DependencyRangeBroken || r.Subject != "c00" || r.Message != "The consumer c00 runs, and its range ^1.0.0 rejects a 2.0.0." || !strings.HasPrefix(r.CLI, "pacto impact oci://") {
		t.Fatalf("refusal = %+v", r)
	}
	res.Gate = impact.GateUnverified
	out = ProductImpact{}
	postJSON(t, base+"/api/fleet/impact", impactRequest{SnapshotID: q.SnapshotID(), FromRevisionKey: from, ToRevisionKey: from}, http.StatusOK, &out)
	if out.Refusals != nil || out.RefusalsTotal != 0 {
		t.Fatalf("an unverified answer refuses: %+v", out.Refusals)
	}
}
