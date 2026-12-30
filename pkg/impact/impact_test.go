package impact

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/lock"
)

// fresh is an evidence time within the recent window of a snapshot built now.
func fresh() *time.Time {
	t := time.Now()
	return &t
}

// mkBundle wraps a contract in an in-memory bundle with an (empty) MapFS. RawYAML
// is left nil so Build skips validation — the fleet topology, not validity, is
// what these tests exercise.
func mkBundle(c *contract.Contract) *contract.Bundle {
	return &contract.Bundle{Contract: c, FS: fstest.MapFS{}}
}

func svcContract(name, version string, owner contract.Owner, deps ...contract.Dependency) *contract.Contract {
	return &contract.Contract{
		PactoVersion: "1.0",
		Service:      contract.Service{Name: name, Version: version, Owner: owner},
		Dependencies: deps,
	}
}

// buildChain assembles frontend → api-gateway → auth-service so auth-service has a
// direct dependent (api-gateway) and a transitive one (frontend). api-gateway and
// auth-service carry a target; frontend has no owner and no target.
func buildChain(t *testing.T) *fleet.FleetSnapshot {
	t.Helper()
	auth := svcContract("auth-service", "1.0.0", contract.Owner{Team: "platform"})
	gateway := svcContract("api-gateway", "1.0.0", contract.Owner{Team: "gateway-team"},
		contract.Dependency{Name: "auth-service", Ref: "ghcr.io/x/auth-service:1.0.0", Required: true, Compatibility: "^1.0.0"})
	frontend := svcContract("frontend", "1.0.0", contract.Owner{},
		contract.Dependency{Name: "api-gateway", Ref: "ghcr.io/x/api-gateway:1.0.0", Compatibility: "^1.0.0"})

	col := &fleet.Collection{
		Revisions: []fleet.RawRevision{{Bundle: mkBundle(auth)}, {Bundle: mkBundle(gateway)}, {Bundle: mkBundle(frontend)}},
		Targets: []fleet.RawTarget{
			{Scope: "prod", Kind: "deployment", Name: "auth", Service: "auth-service", Compliance: fleet.StatusCompliant, EvidenceAt: fresh()},
			{Scope: "prod", Kind: "deployment", Name: "gw", Service: "api-gateway", Compliance: fleet.StatusCompliant, EvidenceAt: fresh()},
		},
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("test", "memory", col))
	if err != nil {
		t.Fatalf("fleet.Build: %v", err)
	}
	return snap
}

func TestAnalyze(t *testing.T) {
	snap := buildChain(t)
	// An observed edge for the direct dependent, so declared+observed corroborate.
	// Resolved mirrors what Build sets on every observed relationship it folds in;
	// an unresolved one deliberately corroborates nothing.
	snap.Relationships = append(snap.Relationships, fleet.Relationship{
		FromService: "api-gateway", To: "auth-service", ToService: "auth-service",
		Type: fleet.RelationshipDependency, Provenance: fleet.ProvenanceObserved, Resolved: true,
	})

	old := svcContract("auth-service", "1.0.0", contract.Owner{Team: "platform"})
	old.Interfaces = []contract.Interface{{Name: "auth-api", Type: contract.InterfaceTypeGRPC, Ref: "auth.proto"}}
	newC := svcContract("auth-service", "2.0.0", contract.Owner{Team: "platform"}) // interface removed → Breaking

	res := Analyze(context.Background(), old, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{IncludeObserved: true})

	gotMeta := [6]string{res.SchemaVersion, res.Service, res.OldVersion, res.NewVersion, res.Classification, res.SnapshotID}
	wantMeta := [6]string{SchemaVersion, "auth-service", "1.0.0", "2.0.0", "BREAKING", snap.SnapshotID}
	if gotMeta != wantMeta {
		t.Errorf("meta = %v, want %v", gotMeta, wantMeta)
	}
	if !res.AsOf.Equal(snap.GeneratedAt) {
		t.Errorf("asOf = %v, want %v", res.AsOf, snap.GeneratedAt)
	}
	// service.version (NonBreaking) is filtered out; interface removal (Breaking) is kept.
	if len(res.BreakingChanges) != 1 || res.BreakingChanges[0].Path != "interfaces" || res.BreakingChanges[0].Classification != diff.Breaking {
		t.Errorf("breakingChanges = %+v", res.BreakingChanges)
	}

	wantConsumers := []AffectedConsumer{
		{
			Service: "api-gateway", Depth: 1, Direct: true, Path: []string{"api-gateway", "auth-service"},
			Owner: "gateway-team", OwnerKey: "team:gateway-team", Required: true, Compatibility: "^1.0.0",
			CompatibilityVerdict: CompatibilityIncompatible, Provenance: "declared+observed",
			Confidence: ConfidenceCorroborated, Status: fleet.StatusCompliant, Targets: []string{"prod/deployment/gw"},
			Via: []string{fleet.RelationshipDependency, fleet.ProvenanceObserved},
		},
		{
			Service: "frontend", Depth: 2, Direct: false, Path: []string{"frontend", "api-gateway", "auth-service"},
			CompatibilityVerdict: CompatibilityUnknown, Provenance: fleet.ProvenanceInferred,
			Confidence: ConfidenceInferred, Status: fleet.StatusNotEvaluated,
		},
	}
	// The direct consumer cites its fresh target and the observed call.
	if ev := res.Consumers[0].Evidence; len(ev) != 2 || ev[0].Kind != EvidenceTarget || ev[0].Stale || ev[1].Kind != EvidenceObservedCall ||
		ev[1].Message != "calls seen, no observation window" {
		t.Errorf("evidence = %+v", ev)
	}
	res.Consumers[0].Evidence = nil
	if !reflect.DeepEqual(res.Consumers, wantConsumers) {
		t.Errorf("consumers = %+v, want %+v", res.Consumers, wantConsumers)
	}
	if !reflect.DeepEqual(res.Owners, []string{"team:gateway-team"}) {
		t.Errorf("owners = %v", res.Owners)
	}
	if !reflect.DeepEqual(res.ActiveTargets, []string{"prod/deployment/auth", "prod/deployment/gw"}) {
		t.Errorf("activeTargets = %v", res.ActiveTargets)
	}
}

func TestAnalyze_ObservedEdgesSurfaceShadowAndCorroborate(t *testing.T) {
	// shadow-svc is a REGISTERED fleet service that calls auth-service without
	// declaring the dependency — a domain-qualified observed-only (shadow) consumer.
	// Only registered services can be resolved to a unique domain-qualified key;
	// an unknown OTel name is preserved as an unresolved limitation instead.
	auth := svcContract("auth-service", "1.0.0", contract.Owner{Team: "platform"})
	auth.Interfaces = []contract.Interface{{Name: "auth-api", Type: contract.InterfaceTypeGRPC, Ref: "auth.proto"}}
	gateway := svcContract("api-gateway", "1.0.0", contract.Owner{Team: "gateway-team"},
		contract.Dependency{Name: "auth-service", Ref: "ghcr.io/x/auth-service:1.0.0", Required: true, Compatibility: "^1.0.0"})
	shadow := svcContract("shadow-svc", "1.0.0", contract.Owner{Team: "ops"})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("test", "memory",
		&fleet.Collection{Revisions: []fleet.RawRevision{{Bundle: mkBundle(auth)}, {Bundle: mkBundle(gateway)}, {Bundle: mkBundle(shadow)}}}))
	if err != nil {
		t.Fatalf("fleet.Build: %v", err)
	}
	newC := svcContract("auth-service", "2.0.0", contract.Owner{Team: "platform"})

	res := Analyze(context.Background(), auth, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{
		IncludeObserved: true,
		ObservedEdges: []ObservedEdge{
			{Consumer: "api-gateway", Provider: "auth-service"}, // corroborates declared direct consumer
			{Consumer: "shadow-svc", Provider: "auth-service"},  // observed-only (shadow) consumer
			{Consumer: "api-gateway", Provider: "shadow-svc"},   // resolved, but provider != changed -> skipped
			{Consumer: "billing", Provider: "other-service"},    // unknown endpoints -> unresolved, dropped
		},
	})

	got := map[string]AffectedConsumer{}
	for _, c := range res.Consumers {
		got[c.Service] = c
	}
	if len(res.Consumers) != 2 {
		t.Fatalf("expected 2 consumers (api-gateway, shadow-svc), got %+v", res.Consumers)
	}
	if got["api-gateway"].Confidence != ConfidenceCorroborated || got["api-gateway"].Provenance != "declared+observed" {
		t.Errorf("api-gateway not corroborated: %+v", got["api-gateway"])
	}
	sh := got["shadow-svc"]
	if sh.Provenance != fleet.ProvenanceObserved || sh.Confidence != ConfidenceObserved || !sh.Direct || sh.Depth != 1 || sh.Owner != "ops" {
		t.Errorf("shadow consumer not surfaced as domain-qualified observed-only: %+v", sh)
	}
	if _, ok := got["billing"]; ok {
		t.Error("billing (unknown endpoint) must not become a phantom default-domain consumer")
	}
	// billing and other-service are unknown → structured unresolved limitations.
	unresolved := 0
	for _, l := range res.Limitations {
		if l.Code == ObservedIdentityUnresolved {
			unresolved++
		}
	}
	if unresolved != 2 {
		t.Errorf("expected 2 OBSERVED_IDENTITY_UNRESOLVED limitations (billing, other-service), got %d: %+v", unresolved, res.Limitations)
	}
}

// TestAnalyze_ObservedEdgesCrossDomainIsolation proves observed evidence never
// corroborates or affects a same-named service in a DIFFERENT domain: an
// ambiguous OTel name (two "payments" services) resolves to neither, and is
// preserved as an unresolved limitation instead of defaulting a domain.
func TestAnalyze_ObservedEdgesCrossDomainIsolation(t *testing.T) {
	payEU := svcContract("payments", "1.0.0", contract.Owner{Team: "eu"})
	payUS := svcContract("payments", "1.0.0", contract.Owner{Team: "us"})
	checkout := svcContract("checkout", "1.0.0", contract.Owner{Team: "eu"},
		contract.Dependency{Name: "payments", Ref: "ghcr.io/x/payments:1.0.0", Required: true, Compatibility: "^1.0.0"})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("test", "memory",
		&fleet.Collection{Revisions: []fleet.RawRevision{
			{Domain: "eu", Bundle: mkBundle(payEU)},
			{Domain: "us", Bundle: mkBundle(payUS)},
			{Domain: "eu", Bundle: mkBundle(checkout)},
		}}))
	if err != nil {
		t.Fatalf("fleet.Build: %v", err)
	}
	old := svcContract("payments", "1.0.0", contract.Owner{Team: "eu"})
	newC := svcContract("payments", "2.0.0", contract.Owner{Team: "eu"})

	res := Analyze(context.Background(), old, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{
		Domain:          "eu",
		IncludeObserved: true,
		// "payments" is ambiguous across eu/us; "checkout" is unique. The ambiguous
		// endpoint must not corroborate the eu/payments declared edge.
		ObservedEdges: []ObservedEdge{{Consumer: "checkout", Provider: "payments"}},
	})

	for _, c := range res.Consumers {
		if c.Service == "checkout" && c.Provenance == "declared+observed" {
			t.Errorf("ambiguous observed edge wrongly corroborated cross-domain: %+v", c)
		}
	}
	found := false
	for _, l := range res.Limitations {
		if l.Code == ObservedIdentityUnresolved {
			found = true
		}
	}
	if !found {
		t.Errorf("expected OBSERVED_IDENTITY_UNRESOLVED for ambiguous 'payments', got %+v", res.Limitations)
	}
}

// TestAnalyze_ObservedEdgesFromSnapshot proves the real pipeline: an observed
// relationship folded into the snapshot by Build surfaces the observed consumer
// with no ad-hoc --traces input, and only when observed evidence is opted in.
func TestAnalyze_ObservedEdgesFromSnapshot(t *testing.T) {
	auth := svcContract("auth-service", "1.0.0", contract.Owner{Team: "platform"})
	caller := svcContract("caller", "1.0.0", contract.Owner{Team: "team-c"})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("obs", "observation",
		&fleet.Collection{
			Revisions: []fleet.RawRevision{{Bundle: mkBundle(auth)}, {Bundle: mkBundle(caller)}},
			Observed:  []fleet.ObservedEdge{{From: "caller", To: "auth-service", Count: 7}},
		}))
	if err != nil {
		t.Fatal(err)
	}
	newC := svcContract("auth-service", "2.0.0", contract.Owner{Team: "platform"})

	res := Analyze(context.Background(), auth, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{IncludeObserved: true})
	found := false
	for _, c := range res.Consumers {
		if c.Service == "caller" && c.Provenance == fleet.ProvenanceObserved {
			found = true
		}
	}
	if !found {
		t.Errorf("expected observed consumer 'caller' from the snapshot pipeline, got %+v", res.Consumers)
	}

	res2 := Analyze(context.Background(), auth, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{})
	for _, c := range res2.Consumers {
		if c.Service == "caller" {
			t.Error("a snapshot observed edge must not surface a consumer without IncludeObserved")
		}
	}
}

func TestResolveObservedEdges(t *testing.T) {
	snap := buildChain(t)
	// unique endpoints resolve; unknown/ambiguous do not.
	edges := []ObservedEdge{
		{Consumer: "api-gateway", Provider: "auth-service"}, // both unique -> resolved
		{Consumer: "ghost", Provider: "auth-service"},       // ghost unknown -> dropped + limitation
	}
	resolved, lims := resolveObservedEdges(snap, edges, true)
	if len(resolved) != 1 || resolved[0].consumer != fleet.NewServiceKey("api-gateway") || resolved[0].provider != fleet.NewServiceKey("auth-service") {
		t.Fatalf("resolved = %+v", resolved)
	}
	if len(lims) != 1 || lims[0].Code != ObservedIdentityUnresolved {
		t.Fatalf("lims = %+v", lims)
	}
	// not opted in -> nothing.
	if r, l := resolveObservedEdges(snap, edges, false); r != nil || l != nil {
		t.Errorf("expected nil when not included, got %+v / %+v", r, l)
	}
	// no edges -> nothing.
	if r, l := resolveObservedEdges(snap, nil, true); r != nil || l != nil {
		t.Errorf("expected nil for no edges, got %+v / %+v", r, l)
	}
}

func TestAnalyze_ObservedEdgesIgnoredWhenNotIncluded(t *testing.T) {
	snap := buildChain(t)
	old := svcContract("auth-service", "1.0.0", contract.Owner{Team: "platform"})
	newC := svcContract("auth-service", "1.0.0", contract.Owner{Team: "platform"})
	res := Analyze(context.Background(), old, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{
		ObservedEdges: []ObservedEdge{{Consumer: "shadow-svc", Provider: "auth-service"}},
	})
	for _, c := range res.Consumers {
		if c.Service == "shadow-svc" {
			t.Error("shadow-svc should not appear without IncludeObserved")
		}
	}
}

func TestAnalyzeServiceNotInFleet(t *testing.T) {
	snap := buildChain(t)
	old := svcContract("orphan", "1.0.0", contract.Owner{})
	newC := svcContract("orphan", "2.0.0", contract.Owner{})

	res := Analyze(context.Background(), old, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{})

	if len(res.Consumers) != 0 {
		t.Errorf("expected no consumers, got %+v", res.Consumers)
	}
	if res.Owners != nil || res.ActiveTargets != nil {
		t.Errorf("expected nil owners/targets, got %v / %v", res.Owners, res.ActiveTargets)
	}
	found := false
	for _, l := range res.Limitations {
		if l.Code == "SERVICE_NOT_IN_FLEET" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected SERVICE_NOT_IN_FLEET limitation, got %+v", res.Limitations)
	}
	if res.Completeness != fleet.CompletenessPartial {
		t.Errorf("Completeness = %q, want %q — an answer that could not find the "+
			"changed service is not complete", res.Completeness, fleet.CompletenessPartial)
	}
}

// TestAnalyzeDependentsTruncated drives the dependents traversal past
// fleet.MaxGraphNodes. The consumer list is then a deterministic prefix, so an
// answer calling itself complete lets ReleaseBlocking() clear a release on the
// strength of whichever consumers happened to sort first.
func TestAnalyzeDependentsTruncated(t *testing.T) {
	revs := []fleet.RawRevision{{Bundle: mkBundle(svcContract("auth-service", "1.0.0", contract.Owner{}))}}
	for i := 0; i <= fleet.MaxGraphNodes; i++ {
		revs = append(revs, fleet.RawRevision{Bundle: mkBundle(svcContract(
			fmt.Sprintf("consumer-%04d", i), "1.0.0", contract.Owner{},
			contract.Dependency{Name: "auth-service", Ref: "ghcr.io/x/auth-service:1.0.0", Compatibility: "^1.0.0"}))})
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("test", "memory",
		&fleet.Collection{Revisions: revs}))
	if err != nil {
		t.Fatalf("fleet.Build: %v", err)
	}

	old := svcContract("auth-service", "1.0.0", contract.Owner{})
	old.Interfaces = []contract.Interface{{Name: "auth-api", Type: contract.InterfaceTypeGRPC, Ref: "auth.proto"}}
	newC := svcContract("auth-service", "2.0.0", contract.Owner{}) // interface removed -> BREAKING
	res := Analyze(context.Background(), old, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{})

	if len(res.Consumers) != fleet.MaxGraphNodes {
		t.Fatalf("expected the traversal to stop at the %d-node cap, got %d consumers", fleet.MaxGraphNodes, len(res.Consumers))
	}
	if res.Completeness != fleet.CompletenessPartial {
		t.Errorf("Completeness = %q, want %q — a capped blast radius is a prefix, not the whole of it",
			res.Completeness, fleet.CompletenessPartial)
	}
	// The snapshot alone carries one limitation per revision, well past the
	// envelope cap, so the analysis's own entry survives only because it is kept
	// ahead of the snapshot's. Without that it is the first thing discarded on
	// exactly the fleets big enough to truncate a graph.
	if !res.LimitationsTruncated {
		t.Fatalf("expected the envelope to be capped, got %d limitations", len(res.Limitations))
	}
	found := false
	for _, l := range res.Limitations {
		if l.Code == "GRAPH_TRUNCATED" {
			found = true
			if !strings.Contains(l.Message, strconv.Itoa(fleet.MaxGraphNodes)) {
				t.Errorf("limitation must name the cap that was hit: %q", l.Message)
			}
		}
	}
	if !found {
		t.Errorf("expected a GRAPH_TRUNCATED limitation to survive the envelope cap, got %+v", res.Limitations)
	}
}

func TestConsumerImpactServiceAbsent(t *testing.T) {
	snap := &fleet.FleetSnapshot{Services: map[fleet.ServiceKey]*fleet.ServiceRecord{}}
	node := consumerNode{key: fleet.NewServiceKey("ghost"), name: "ghost", depth: 2, path: []fleet.ServiceKey{"auth-service", "ghost"}}
	got := consumerImpact(snap, fleet.NewServiceKey("auth-service"), node, mkBundle(svcContract("auth-service", "2.0.0", contract.Owner{})), nil)
	want := AffectedConsumer{
		Service: "ghost", Depth: 2, Path: []string{"ghost", "auth-service"},
		CompatibilityVerdict: CompatibilityUnknown, Provenance: fleet.ProvenanceInferred, Confidence: ConfidenceInferred,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("consumer = %+v, want %+v", got, want)
	}
}

func TestEdgeEvidence(t *testing.T) {
	snap := &fleet.FleetSnapshot{Relationships: []fleet.Relationship{
		{Type: fleet.RelationshipConfigRef, FromService: "a", ToService: "b"},                                                                                                 // wrong type
		{Type: fleet.RelationshipDependency, FromService: "x", ToService: "b"},                                                                                                // wrong from
		{Type: fleet.RelationshipDependency, FromService: "a", ToService: "y"},                                                                                                // wrong to
		{Type: fleet.RelationshipDependency, FromService: "a", ToService: "b", Provenance: fleet.ProvenanceObserved},                                                          // observed
		{Type: fleet.RelationshipDependency, FromService: "a", ToService: "b", Provenance: fleet.ProvenanceDeclared, Resolved: true, Required: true, Compatibility: "^1.0.0"}, // declared
	}}
	// The observed relationship is SKIPPED, not counted: corroboration reaches
	// edgeEvidence only through observedEdges, which the caller gates on
	// IncludeObserved. Skipping it must still not let it be mistaken for the
	// declared edge, so the declared claim below is what comes back.
	rel, declared, observed, _, _ := edgeEvidence(snap, "a", "b", "1.2.0", nil)
	if !declared || observed || !rel.Required || rel.Compatibility != "^1.0.0" {
		t.Errorf("edgeEvidence = rel:%+v declared:%v observed:%v", rel, declared, observed)
	}

	// An observed edge supplied via telemetry (not in the graph) also counts.
	relT, declaredT, observedT, _, _ := edgeEvidence(
		&fleet.FleetSnapshot{Relationships: []fleet.Relationship{
			{Type: fleet.RelationshipDependency, FromService: "a", ToService: "b", Provenance: fleet.ProvenanceDeclared, Resolved: true, Required: true},
		}},
		"a", "b", "1.2.0", []resolvedObservedEdge{{consumer: "a", provider: "b"}, {consumer: "other", provider: "b"}})
	if !declaredT || !observedT || !relT.Required {
		t.Errorf("telemetry edge not counted: rel:%+v declared:%v observed:%v", relT, declaredT, observedT)
	}
}

// One edge per running revision: the revision that accepts the new version
// least speaks for the consumer, in either order.
func TestEdgeEvidenceWorstRevisionSpeaks(t *testing.T) {
	dep := func(rng string) fleet.Relationship {
		return fleet.Relationship{Type: fleet.RelationshipDependency, FromService: "a", ToService: "b", Provenance: fleet.ProvenanceDeclared, Resolved: true, Compatibility: rng}
	}
	for _, rels := range [][]fleet.Relationship{
		{dep("^3.0.0"), dep("not a range"), dep("^2.0.0"), dep("^3.0.0")},
		{dep("^2.0.0"), dep("^3.0.0"), dep("not a range")},
	} {
		if rel, _, _, _, _ := edgeEvidence(&fleet.FleetSnapshot{Relationships: rels}, "a", "b", "3.0.0", nil); rel.Compatibility != "^2.0.0" {
			t.Errorf("edges %v: the consumer speaks through %q, want ^2.0.0", rels, rel.Compatibility)
		}
	}
	rels := []fleet.Relationship{dep("^3.0.0"), dep("not a range")}
	if rel, _, _, _, _ := edgeEvidence(&fleet.FleetSnapshot{Relationships: rels}, "a", "b", "3.0.0", nil); rel.Compatibility != "not a range" {
		t.Errorf("an unreadable range outranks one that accepts, got %q", rel.Compatibility)
	}
}

func TestProvenance(t *testing.T) {
	tests := []struct {
		declared, observed bool
		want               string
	}{
		{true, true, "declared+observed"},
		{false, true, fleet.ProvenanceObserved},
		{true, false, fleet.ProvenanceDeclared},
		{false, false, fleet.ProvenanceInferred}, // no counted evidence → inferred
	}
	for _, tc := range tests {
		if got := provenance(tc.declared, tc.observed); got != tc.want {
			t.Errorf("provenance(%v,%v) = %q, want %q", tc.declared, tc.observed, got, tc.want)
		}
	}
}

func TestConfidence(t *testing.T) {
	tests := []struct {
		depth                        int
		declared, hasRange, observed bool
		want                         Confidence
	}{
		{2, false, false, false, ConfidenceInferred},
		{1, true, true, true, ConfidenceCorroborated},
		{1, false, false, true, ConfidenceObserved},
		{1, true, true, false, ConfidenceContractual}, // declared WITH range
		{1, true, false, false, ConfidenceDeclared},   // declared WITHOUT range
		{1, false, false, false, ConfidenceUnknown},
	}
	for _, tc := range tests {
		if got := confidence(tc.depth, tc.declared, tc.hasRange, tc.observed); got != tc.want {
			t.Errorf("confidence(%d,%v,%v,%v) = %q, want %q", tc.depth, tc.declared, tc.hasRange, tc.observed, got, tc.want)
		}
	}
}

// A raised compatibilityEpoch is a semantic break with every spec unchanged.
// It alone makes the change BREAKING, and the consumers are named.
func TestAnalyze_CompatibilityEpochNamesConsumers(t *testing.T) {
	snap := buildChain(t)
	iface := func(epoch int) []contract.Interface {
		return []contract.Interface{{Name: "auth-api", Type: contract.InterfaceTypeGRPC, Ref: "auth.proto", CompatibilityEpoch: epoch}}
	}
	old := svcContract("auth-service", "1.0.0", contract.Owner{Team: "platform"})
	old.Interfaces = iface(1)
	newC := svcContract("auth-service", "2.0.0", contract.Owner{Team: "platform"})
	newC.Interfaces = iface(2)

	res := Analyze(context.Background(), old, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{})
	if res.Classification != "BREAKING" || len(res.BreakingChanges) != 1 || res.BreakingChanges[0].Path != "interfaces.compatibilityEpoch" {
		t.Fatalf("classification %s, breakingChanges %+v", res.Classification, res.BreakingChanges)
	}
	if len(res.Consumers) != 2 || res.Consumers[0].Service != "api-gateway" {
		t.Errorf("consumers = %+v", res.Consumers)
	}
}

func TestAnalyze_PotentialBreakingSeparated(t *testing.T) {
	dep := func(comp string) contract.Dependency {
		return contract.Dependency{Name: "redis", Ref: "oci://x/redis", Required: true, Compatibility: comp}
	}
	old := svcContract("svc", "1.0.0", contract.Owner{}, dep("^1.0.0"))
	newC := svcContract("svc", "1.0.0", contract.Owner{}, dep("^2.0.0")) // compatibility modified -> PotentialBreaking
	snap := &fleet.FleetSnapshot{Services: map[fleet.ServiceKey]*fleet.ServiceRecord{}}

	res := Analyze(context.Background(), old, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{})

	// A potentially-breaking change lands in its own bucket, never counted as a
	// confirmed break.
	if len(res.PotentiallyBreakingChanges) == 0 {
		t.Fatalf("dependency compatibility change should be potentially-breaking; breaking=%+v potential=%+v", res.BreakingChanges, res.PotentiallyBreakingChanges)
	}
	for _, ch := range res.PotentiallyBreakingChanges {
		if ch.Classification != diff.PotentialBreaking {
			t.Errorf("wrong class in PotentiallyBreakingChanges: %+v", ch)
		}
	}
	for _, ch := range res.BreakingChanges {
		if ch.Classification == diff.PotentialBreaking {
			t.Errorf("POTENTIAL_BREAKING leaked into BreakingChanges: %+v", ch)
		}
	}
}

func TestCompatibilityVerdict(t *testing.T) {
	tests := []struct {
		constraint, version string
		declared            bool
		want                string
	}{
		{"^1.0.0", "2.0.0", false, CompatibilityUnknown}, // not declared
		{"", "2.0.0", true, CompatibilityUnknown},        // empty constraint
		{"^1.0.0", "", true, CompatibilityUnknown},       // empty version
		{"abc", "2.0.0", true, CompatibilityUnknown},     // unparseable constraint
		{"^1.0.0", "abc", true, CompatibilityUnknown},    // unparseable version
		{"^1.0.0", "2.0.0", true, CompatibilityIncompatible},
		{"^2.0.0", "2.0.0", true, CompatibilityCompatible},
	}
	for _, tc := range tests {
		if got := compatibilityVerdict(tc.constraint, tc.version, tc.declared); got != tc.want {
			t.Errorf("compatibilityVerdict(%q,%q,%v) = %q, want %q", tc.constraint, tc.version, tc.declared, got, tc.want)
		}
	}
}

func TestServiceTargets(t *testing.T) {
	snap := &fleet.FleetSnapshot{Services: map[fleet.ServiceKey]*fleet.ServiceRecord{
		fleet.NewServiceKey("svc"): {Name: "svc", Targets: []fleet.TargetKey{"b", "a"}},
	}}
	if got := serviceTargets(snap, "svc"); !reflect.DeepEqual(got, []string{"b", "a"}) {
		t.Errorf("serviceTargets(svc) = %v", got)
	}
	if got := serviceTargets(snap, "absent"); got != nil {
		t.Errorf("serviceTargets(absent) = %v, want nil", got)
	}
}

func TestSortedKeys(t *testing.T) {
	if got := slices.Sorted(maps.Keys(map[string]bool{})); got != nil {
		t.Errorf("slices.Sorted(maps.Keys(empty)) = %v, want nil", got)
	}
	if got := slices.Sorted(maps.Keys(map[string]bool{"b": true, "a": true})); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("sortedKeys = %v", got)
	}
}

// TestAnalyze_SnapshotObservedDoesNotCorroborateWithoutOptIn is the opt-in gate
// applied to the OTHER kind of observed edge. Shadow consumers were already gated
// (TestAnalyze_ObservedEdgesFromSnapshot), but a consumer that DECLARED the
// dependency was read straight off the snapshot's observed relationships, so a
// declared-only analysis over a snapshot built with observation sources — every
// dashboard and MCP impact call — graded it corroborated and printed
// "declared+observed". Documented rule: observed evidence only raises confidence
// when the caller opts in.
func TestAnalyze_SnapshotObservedDoesNotCorroborateWithoutOptIn(t *testing.T) {
	auth := svcContract("auth-service", "1.0.0", contract.Owner{Team: "platform"})
	caller := svcContract("caller", "1.0.0", contract.Owner{Team: "team-c"},
		contract.Dependency{Name: "auth-service", Ref: "ghcr.io/x/auth-service:1.0.0", Compatibility: "^1.0.0"})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("obs", "observation",
		&fleet.Collection{
			Revisions: []fleet.RawRevision{{Bundle: mkBundle(auth)}, {Bundle: mkBundle(caller)}},
			Observed:  []fleet.ObservedEdge{{From: "caller", To: "auth-service", Count: 7}},
		}))
	if err != nil {
		t.Fatal(err)
	}
	newC := svcContract("auth-service", "2.0.0", contract.Owner{Team: "platform"})

	find := func(res *Result) AffectedConsumer {
		t.Helper()
		for _, c := range res.Consumers {
			if c.Service == "caller" {
				return c
			}
		}
		t.Fatalf("declared consumer 'caller' missing from %+v", res.Consumers)
		return AffectedConsumer{}
	}
	off := find(Analyze(context.Background(), auth, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{}))
	if off.Provenance != fleet.ProvenanceDeclared || off.Confidence != ConfidenceContractual {
		t.Errorf("declared-only analysis graded the consumer %s/%s, want declared/contractual",
			off.Provenance, off.Confidence)
	}
	// Opting in is what promotes it — the gate withholds evidence, it does not lose it.
	on := find(Analyze(context.Background(), auth, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{IncludeObserved: true}))
	if on.Confidence != ConfidenceCorroborated {
		t.Errorf("opted-in analysis graded the consumer %s, want corroborated", on.Confidence)
	}
}

func TestAnalyze_BoundsTheLimitationsEnvelope(t *testing.T) {
	// The impact answer carries the snapshot's own limitation slice, so on a fleet
	// with a pathological number of them it would otherwise ship an unbounded copy
	// -- and disagree with every fleet product answer, which caps at the same
	// number. Both exits are checked: the ordinary one and the early
	// "not in the fleet" one.
	snap := buildChain(t)
	for i := 0; i < fleet.MaxMetaLimitations+25; i++ {
		snap.Limitations = append(snap.Limitations, fleet.Limitation{Code: "L", Source: "test"})
	}

	for _, svc := range []string{"auth-service", "orphan"} {
		old := svcContract(svc, "1.0.0", contract.Owner{})
		newC := svcContract(svc, "2.0.0", contract.Owner{})
		res := Analyze(context.Background(), old, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{})
		if len(res.Limitations) != fleet.MaxMetaLimitations {
			t.Errorf("%s: limitations not bounded: %d", svc, len(res.Limitations))
		}
		if !res.LimitationsTruncated {
			t.Errorf("%s: a bounded envelope must report that it was truncated", svc)
		}
	}
}

func TestReleaseBlocking(t *testing.T) {
	tests := []struct {
		name string
		r    *Result
		want bool
	}{
		{
			name: "not breaking",
			r: &Result{
				Classification: "NON_BREAKING",
				Consumers: []AffectedConsumer{
					{CompatibilityVerdict: CompatibilityIncompatible, Targets: []string{"prod/Deployment/svc"}},
				},
			},
			want: false,
		},
		{
			name: "breaking but no incompatible consumers",
			r: &Result{
				Classification: "BREAKING",
				Consumers: []AffectedConsumer{
					{CompatibilityVerdict: CompatibilityCompatible, Targets: []string{"prod/Deployment/svc"}},
				},
			},
			want: false,
		},
		{
			name: "breaking with incompatible but targetless consumer",
			r: &Result{
				Classification: "BREAKING",
				Consumers: []AffectedConsumer{
					{CompatibilityVerdict: CompatibilityIncompatible, Targets: []string{}},
				},
			},
			want: false,
		},
		{
			name: "breaking with incompatible active consumer",
			r: &Result{
				Classification: "BREAKING",
				Consumers: []AffectedConsumer{
					{CompatibilityVerdict: CompatibilityIncompatible, Targets: []string{"prod/Deployment/svc"}},
				},
			},
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.r.ReleaseBlocking(); got != tt.want {
				t.Errorf("ReleaseBlocking() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestAnalyze_UncontractedCallers surfaces a caller with no contract as a
// direct observed consumer with no range, only when observed evidence is in.
func TestAnalyze_UncontractedCallers(t *testing.T) {
	auth := svcContract("auth-service", "1.0.0", contract.Owner{Team: "platform"})
	other := svcContract("other", "1.0.0", contract.Owner{})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("delivery", "kubernetes",
		&fleet.Collection{
			Revisions: []fleet.RawRevision{{Bundle: mkBundle(auth)}, {Bundle: mkBundle(other)}},
			Observed: []fleet.ObservedEdge{
				{From: "k8s:pay/Deployment/legacy", To: "auth-service", Count: 1},
				{From: "k8s:pay/Deployment/elsewhere", To: "other", Count: 1},
			},
		}))
	if err != nil {
		t.Fatal(err)
	}
	newC := svcContract("auth-service", "2.0.0", contract.Owner{Team: "platform"})
	res := Analyze(context.Background(), auth, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{IncludeObserved: true})
	want := []AffectedConsumer{{Service: "k8s:pay/Deployment/legacy", Depth: 1, Direct: true,
		Path: []string{"k8s:pay/Deployment/legacy", "auth-service"}, CompatibilityVerdict: CompatibilityUnknown,
		Provenance: fleet.ProvenanceObserved, Confidence: ConfidenceObserved, Uncontracted: true, Via: []string{fleet.ProvenanceObserved},
		Evidence: []Evidence{{Kind: EvidenceObservedCall, Source: "delivery", Provenance: fleet.ProvenanceObserved, Message: "calls seen, no observation window"}}}}
	if !reflect.DeepEqual(res.Consumers, want) {
		t.Fatalf("consumers = %+v\nwant %+v", res.Consumers, want)
	}
	if res := Analyze(context.Background(), auth, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{}); len(res.Consumers) != 0 {
		t.Fatalf("declared-only analysis surfaced %+v", res.Consumers)
	}
}

// gateCase is one release-gate row: the answer, the gate and reason gate()
// returns for it and the code GateCode() returns.
type gateCase struct {
	name, gate, reason, code string
	r                        Result
}

// gateCases are the release-gate rows TestGate and TestGateCodeAgreesWithGate share.
func gateCases() []gateCase {
	active := AffectedConsumer{Service: "web", CompatibilityVerdict: CompatibilityIncompatible, Targets: []string{"prod/k8s/web"}}
	paper := AffectedConsumer{Service: "web", CompatibilityVerdict: CompatibilityIncompatible}
	refused := AffectedConsumer{Service: "web", CompatibilityVerdict: CompatibilityCompatible, Unmet: []contract.Mismatch{{Consumer: "web"}}}
	recordOnly := AffectedConsumer{Service: "news", Provenance: fleet.ProvenanceInferred, Via: []string{fleet.ProvenanceInferred}}
	failingRunning := AffectedConsumer{Service: "ref", CompatibilityVerdict: CompatibilityIncompatible, policyVerdict: CompatibilityIncompatible, Targets: []string{"prod/k8s/ref"}}
	failingUnplaced := AffectedConsumer{Service: "ref", CompatibilityVerdict: CompatibilityIncompatible, policyVerdict: CompatibilityIncompatible}
	unchecked := AffectedConsumer{Service: "ref", CompatibilityVerdict: CompatibilityUnknown, policyVerdict: CompatibilityUnknown}
	accepted := active
	accepted.Break = &BreakState{State: BreakAccepted, By: "ana@acme.com"}
	caller := AffectedConsumer{Service: "batch", Uncontracted: true, Evidence: []Evidence{{Kind: EvidenceObservedCall}}}
	guessed := AffectedConsumer{Service: "web", CompatibilityVerdict: CompatibilityCompatible, Targets: []string{"prod/kubernetes/Deployment/web"}, versionGuessed: true}
	guessedBreaks := active
	guessedBreaks.versionGuessed = true
	return []gateCase{
		// A consumer whose running version is a guess never clears; one shown to break still blocks.
		{name: "version guessed", gate: GateUnverified, reason: "Pacto cannot tell which version of web runs", code: GateCodeConsumersUnchecked,
			r: Result{Classification: "NON_BREAKING", Service: "api", Completeness: fleet.CompletenessComplete, Consumers: []AffectedConsumer{guessed}}},
		{name: "version guessed, first version", gate: GateUnverified, reason: "LINK_VERSION_AMBIGUOUS", code: GateCodeConsumersUnchecked,
			r: Result{Classification: "NON_BREAKING", Service: "api", Completeness: fleet.CompletenessComplete, firstVersion: true, Consumers: []AffectedConsumer{guessed}}},
		{name: "version guessed, blocked", gate: GateBlocked, reason: "do not accept api 2.0.0: web", code: GateCodeConsumersIncompatible,
			r: Result{Classification: "BREAKING", Service: "api", NewVersion: "2.0.0", Consumers: []AffectedConsumer{guessedBreaks}}},
		{name: "policy unknown range", gate: GateBlocked, reason: "api -> web range unknown, 1 consumer FAIL (policy unknown-range=fail)", code: GateCodePolicyUnknownRange,
			r: Result{Classification: "BREAKING", Service: "api", Completeness: fleet.CompletenessComplete, Consumers: []AffectedConsumer{paper},
				unknownRanges: []string{"web"}, Policy: &Policy{UnknownRange: PolicyFail}}},
		{name: "policy uncontracted", gate: GateBlocked, reason: "1 caller no contract describes calls api: batch FAIL (policy uncontracted=fail:24h0m0s)", code: GateCodePolicyUncontracted,
			r: Result{Classification: "BREAKING", Service: "api", Completeness: fleet.CompletenessPartial, Consumers: []AffectedConsumer{caller},
				Policy: &Policy{Uncontracted: PolicyFail, UncontractedWindow: "24h0m0s"}}},
		{name: "policy over unplaced referrers", gate: GateBlocked, reason: "FAIL (policy unknown-range=fail)", code: GateCodePolicyUnknownRange,
			r: Result{Classification: "BREAKING", Service: "api", Consumers: []AffectedConsumer{paper, failingUnplaced},
				unknownRanges: []string{"web"}, Policy: &Policy{UnknownRange: PolicyFail}}},
		{name: "non breaking", gate: GateClear, reason: "the change is NON_BREAKING", code: GateCodeNotBreaking, r: Result{Classification: "NON_BREAKING"}},
		{name: "inferred possible break", gate: GateUnverified, reason: "a possible break on inferred interface api (openapi/v1.yaml:4): declare the interface to classify the change",
			code: GateCodeInferredPossibleBreak, r: Result{Classification: "NON_BREAKING", Advisories: []InferredAdvisory{{Advisory: diff.Advisory{Interface: "api", Source: "openapi/v1.yaml:4"}}}}},
		{name: "potential", gate: GateClear, reason: "review the potentially breaking changes by hand", code: GateCodePotentialBreaking, r: Result{Classification: "POTENTIAL_BREAKING"}},
		{name: "blocked", gate: GateBlocked, reason: "do not accept api 2.0.0: web", code: GateCodeConsumersIncompatible,
			r: Result{Classification: "BREAKING", Service: "api", NewVersion: "2.0.0", Consumers: []AffectedConsumer{active, paper}}},
		{name: "not in fleet", gate: GateUnverified, reason: "api is not in the fleet snapshot", code: GateCodeServiceNotInFleet, r: Result{Classification: "BREAKING", Service: "api", Completeness: fleet.CompletenessPartial,
			Limitations: []fleet.Limitation{{Code: "SOURCE_STALE"}, {Code: "SERVICE_NOT_IN_FLEET"}}}},
		{name: "partial", gate: GateUnverified, reason: "the answer is partial", code: GateCodeAnswerPartial, r: Result{Classification: "BREAKING", Completeness: fleet.CompletenessPartial}},
		// Unread clusters hold a BREAKING change on a complete answer, ahead of its consumers.
		{name: "clusters unread", gate: GateUnverified, reason: "the change is BREAKING and 2 clusters publish to this hub and are not members", code: GateCodeClustersUnread,
			r: Result{Classification: "BREAKING", Service: "api", Completeness: fleet.CompletenessComplete, UnreadClusters: 2, Consumers: []AffectedConsumer{paper}}},
		{name: "one consumer", gate: GateUnverified, reason: "1 consumer depends on api", code: GateCodeConsumersUnchecked,
			r: Result{Classification: "BREAKING", Service: "api", Completeness: fleet.CompletenessComplete, Consumers: []AffectedConsumer{paper}}},
		{name: "two consumers", gate: GateUnverified, reason: "2 consumers depend on api", code: GateCodeConsumersUnchecked,
			r: Result{Classification: "BREAKING", Service: "api", Completeness: fleet.CompletenessComplete, Consumers: []AffectedConsumer{paper, paper}}},
		{name: "a consumer and inferred ones", gate: GateUnverified, code: GateCodeConsumersUnchecked,
			reason: "1 consumer depends on api, but none is shown to be both incompatible and running. Review each consumer, and add a source that knows where services run " +
				"(for example --target-state) to tell deployed impact apart. 2 services may depend on it, named only by their inferred records",
			r: Result{Classification: "BREAKING", Service: "api", Completeness: fleet.CompletenessComplete,
				Consumers: []AffectedConsumer{paper, recordOnly, recordOnly}}},
		// A transitive consumer is inferred too, but no record names it.
		{name: "a transitive consumer", gate: GateUnverified, reason: "1 consumer depends on api, but none", code: GateCodeConsumersUnchecked,
			r: Result{Classification: "BREAKING", Service: "api", Completeness: fleet.CompletenessComplete,
				Consumers: []AffectedConsumer{{Provenance: fleet.ProvenanceInferred, Via: []string{"dependency"}}}}},
		{name: "refused guarantee", gate: GateUnverified, reason: "on api, but none is shown to be both incompatible and running. api 2.0.0 does not meet a guarantee required by web. Review each consumer",
			code: GateCodeConsumersUnchecked, r: Result{Classification: "BREAKING", Service: "api", NewVersion: "2.0.0", Completeness: fleet.CompletenessComplete, Consumers: []AffectedConsumer{refused}}},
		{name: "refused guarantee, partial", gate: GateUnverified, reason: "may break. api 2.0.0 does not meet a guarantee required by web. Fix the sources",
			code: GateCodeAnswerPartial, r: Result{Classification: "BREAKING", Service: "api", NewVersion: "2.0.0", Completeness: fleet.CompletenessPartial, Consumers: []AffectedConsumer{refused}}},
		{name: "name inferred", gate: GateUnverified, reason: "the change is BREAKING, but service.name is inferred from chart/Chart.yaml:2; declare it", code: GateCodeServiceNameInferred,
			r: Result{Classification: "BREAKING", Service: "api", Completeness: fleet.CompletenessComplete,
				Limitations: []fleet.Limitation{{Code: LimitationServiceNameInferred, Message: "service.name is inferred from chart/Chart.yaml:2; declare it so Pacto can find its consumers"}}}},
		{name: "nobody depends", gate: GateClear, reason: "no service in the complete fleet snapshot depends on api", code: GateCodeNoConsumers,
			r: Result{Classification: "BREAKING", Service: "api", Completeness: fleet.CompletenessComplete}},
		{name: "policy running", gate: GateBlocked, reason: "on known targets: ref", code: GateCodePolicyReferrersFailRunning,
			r: Result{Classification: "NON_BREAKING", Service: "api", Consumers: []AffectedConsumer{failingRunning}}},
		{name: "policy unplaced", gate: GateUnverified, reason: "ref. Review each", code: GateCodePolicyReferrersFailUnplaced,
			r: Result{Classification: "NON_BREAKING", Service: "api", Consumers: []AffectedConsumer{failingUnplaced}}},
		{name: "policy unknown", gate: GateUnverified, reason: "could not be checked against its new policy", code: GateCodePolicyUnchecked,
			r: Result{Classification: "NON_BREAKING", Service: "api", Consumers: []AffectedConsumer{unchecked}}},
		{name: "hidden referrers", gate: GateUnverified, reason: "2 services you may not see may reference api", code: GateCodePolicyUnchecked,
			r: Result{Classification: "NON_BREAKING", Service: "api", hiddenReferrers: 2}},
		{name: "every consumer accepted", gate: GateClear, reason: "the change is BREAKING and every consumer accepted it: web (signed by ana@acme.com)", code: GateCodeBreakingAccepted,
			r: Result{Classification: "BREAKING", Service: "api", NewVersion: "2.0.0", Completeness: fleet.CompletenessComplete, Consumers: []AffectedConsumer{accepted}}},
		{name: "one consumer accepted", gate: GateUnverified, reason: "1 consumer depends on api", code: GateCodeConsumersUnchecked,
			r: Result{Classification: "BREAKING", Service: "api", NewVersion: "2.0.0", Completeness: fleet.CompletenessComplete, Consumers: []AffectedConsumer{accepted, paper}}},
		// An inferred contract never clears and never blocks, whatever else holds.
		{name: "inferred provider", gate: GateUnverified, reason: "stripe 0.0.2 is an inferred contract, so no range against it can be verified: 0 of 1 consumer pins a range on it. Declare a contract for it with pacto block plan service --start workload:<name>", code: GateCodeInferredProvider,
			r: Result{Classification: "BREAKING", Service: "stripe", NewVersion: "0.0.2", Consumers: []AffectedConsumer{active},
				Limitations: []fleet.Limitation{{Code: LimitationInferredProvider}}}},
		{name: "inferred provider, not breaking", gate: GateUnverified, reason: "0 of 0 consumers pin", code: GateCodeInferredProvider,
			r: Result{Classification: "NON_BREAKING", Service: "stripe", Completeness: fleet.CompletenessComplete, Limitations: []fleet.Limitation{{Code: LimitationInferredProvider}}}},
		// --running: an unread running revision never clears; a first version clears only when every running consumer accepts it.
		{name: "running unread", gate: GateUnverified, reason: "could not read every revision of api that runs", code: GateCodeRunningUnread,
			r: Result{Classification: "NON_BREAKING", Service: "api", unreadBaselines: []string{"prod/k8s/api runs a revision Pacto could not link"}}},
		{name: "first version unchecked", gate: GateUnverified, reason: "first version of api on a known target, but the answer is partial", code: GateCodeFirstVersionUnchecked,
			r: Result{Classification: "NON_BREAKING", Service: "api", Completeness: fleet.CompletenessPartial, firstVersion: true}},
		{name: "first version accepted", gate: GateClear, reason: "first version of api on a known target: no consumer runs", code: GateCodeFirstVersionAccepted,
			r: Result{Classification: "NON_BREAKING", Service: "api", Completeness: fleet.CompletenessComplete, firstVersion: true, Consumers: []AffectedConsumer{paper}}},
		{name: "both", gate: GateBlocked, reason: "do not accept api 2.0.0: web", code: GateCodeConsumersIncompatible,
			r: Result{Classification: "BREAKING", Service: "api", NewVersion: "2.0.0", Consumers: []AffectedConsumer{active, failingRunning}}},
	}
}

// TestGate pins the release gate for every outcome: only a BREAKING change can
// be held, and a BREAKING change is clear only on a complete answer that no
// service depends on.
func TestGate(t *testing.T) {
	for _, tt := range gateCases() {
		t.Run(tt.name, func(t *testing.T) {
			gate, reason := tt.r.gate()
			if gate != tt.gate || !strings.Contains(reason, tt.reason) {
				t.Errorf("gate() = %q, %q; want %q containing %q", gate, reason, tt.gate, tt.reason)
			}
		})
	}
}

// TestAnalyze_NotesRangeOnlyMatches proves a compatible verdict on a BREAKING
// change says what it does not show, and names an open range as open.
func TestAnalyze_NotesRangeOnlyMatches(t *testing.T) {
	auth := svcContract("auth-service", "1.0.0", contract.Owner{})
	open := svcContract("open", "1.0.0", contract.Owner{}, contract.Dependency{Name: "auth-service", Compatibility: ">=1.0.0"})
	bounded := svcContract("bounded", "1.0.0", contract.Owner{}, contract.Dependency{Name: "auth-service", Compatibility: ">=1.0.0 <3.0.0"})
	pinned := svcContract("pinned", "1.0.0", contract.Owner{}, contract.Dependency{Name: "auth-service", Compatibility: "^1.0.0"})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("test", "memory", &fleet.Collection{
		Revisions: []fleet.RawRevision{{Bundle: mkBundle(auth)}, {Bundle: mkBundle(open)}, {Bundle: mkBundle(bounded)}, {Bundle: mkBundle(pinned)}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	old := svcContract("auth-service", "1.0.0", contract.Owner{})
	old.Interfaces = []contract.Interface{{Name: "auth-api", Type: contract.InterfaceTypeGRPC, Ref: "auth.proto"}}
	newC := svcContract("auth-service", "2.0.0", contract.Owner{})

	res := Analyze(context.Background(), old, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{})
	notes := map[string]string{}
	for _, c := range res.Consumers {
		notes[c.Service] = c.Note
	}
	if !strings.HasPrefix(notes["open"], "the range >=1.0.0 has no upper bound, so compatible only means") {
		t.Errorf("open note = %q", notes["open"])
	}
	if !strings.HasPrefix(notes["bounded"], "compatible only means the range >=1.0.0 <3.0.0 accepts 2.0.0") {
		t.Errorf("bounded note = %q", notes["bounded"])
	}
	if notes["pinned"] != "" {
		t.Errorf("an incompatible consumer needs no note, got %q", notes["pinned"])
	}
	// D1: the pinned consumer declares a range 2.0.0 is outside of.
	if res.Gate != GateBlocked || res.GateCode() != GateCodeConsumersDeclaredIncompatible {
		t.Errorf("gate = %q (%s), want blocked by a declared consumer", res.Gate, res.GateCode())
	}

	// The same consumers on a change that breaks nothing carry no note.
	same := Analyze(context.Background(), newC, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{})
	for _, c := range same.Consumers {
		if c.Note != "" {
			t.Errorf("%s: a non-breaking change must not be noted: %q", c.Service, c.Note)
		}
	}
}

func TestResultCarriesSources(t *testing.T) {
	snap := buildChain(t)
	old := svcContract("auth-service", "1.0.0", contract.Owner{})
	newC := svcContract("auth-service", "2.0.0", contract.Owner{})
	res := Analyze(context.Background(), old, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{})
	got, _ := json.Marshal(res.Sources)
	want, _ := json.Marshal(snap.Sources)
	if string(got) != string(want) || res.SourcesTruncated {
		t.Fatalf("sources = %+v (truncated %v), want %+v", res.Sources, res.SourcesTruncated, snap.Sources)
	}
	res.Sources[0].ID = "mutated"
	if snap.Sources[0].ID == "mutated" {
		t.Error("the result aliases the snapshot's sources")
	}
	for i := range fleet.MaxMetaSources {
		snap.Sources = append(snap.Sources, fleet.SourceState{ID: fmt.Sprintf("extra-%d", i), Status: fleet.SourceAvailable})
	}
	res = Analyze(context.Background(), old, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{})
	if len(res.Sources) != fleet.MaxMetaSources || !res.SourcesTruncated {
		t.Errorf("sources = %d, truncated %v", len(res.Sources), res.SourcesTruncated)
	}
}

// pgSchema is a provider configuration schema whose size takes one of sizes.
func pgSchema(sizes ...string) fstest.MapFS {
	enum, _ := json.Marshal(sizes)
	return fstest.MapFS{"schema.json": {Data: []byte(`{"type":"object","properties":{"size":{"enum":` + string(enum) + `}},"additionalProperties":false}`)}}
}

// pgContract is postgresql at version with one configuration named cfgName.
func pgContract(version, cfgName string, iface bool) *contract.Contract {
	c := svcContract("postgresql", version, contract.Owner{Team: "platform"})
	c.PactoVersion = "2.4"
	c.Configurations = []contract.Configuration{{Name: cfgName, Schema: "schema.json"}}
	if iface {
		c.Interfaces = []contract.Interface{{Name: "sql", Type: contract.InterfaceTypeGRPC, Ref: "sql.proto"}}
	}
	return c
}

// configRefSnap holds postgresql 16.1.0 and the given consumers, each taking
// its db configuration from postgresql. A consumer whose lock is nil names the
// provider by tag only, so the reference stays unresolved.
func configRefSnap(t *testing.T, running bool, consumers ...fleet.RawRevision) *fleet.FleetSnapshot {
	t.Helper()
	col := &fleet.Collection{Revisions: append([]fleet.RawRevision{{
		Bundle: &contract.Bundle{Contract: pgContract("16.1.0", "provisioning", true), FS: pgSchema("small", "medium", "large")},
		Digest: "sha256:pg", RequestedRef: "oci://x/postgresql:16.1.0",
	}}, consumers...)}
	if running {
		col.Targets = []fleet.RawTarget{{Scope: "prod", Kind: "deployment", Name: "orders", Service: "orders", Compliance: fleet.StatusCompliant, EvidenceAt: fresh()}}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("test", "memory", col))
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// refConsumer is a 2.4 consumer whose db configuration references postgresql
// with values, optionally selecting a provider configuration and depending on
// it too. Locked pins the reference to the 16.1.0 revision.
func refConsumer(name, selector string, values map[string]any, locked bool, deps ...contract.Dependency) fleet.RawRevision {
	c := svcContract(name, "1.0.0", contract.Owner{Team: name + "-team"}, deps...)
	c.PactoVersion = "2.4"
	ref := "oci://x/postgresql"
	if !locked {
		ref += ":16"
	}
	c.Configurations = []contract.Configuration{{Name: "db", Ref: ref, ProviderConfiguration: selector, Values: values}}
	rev := fleet.RawRevision{Bundle: mkBundle(c), Digest: "sha256:" + name}
	if locked {
		rev.Lock = &lock.Lock{LockVersion: lock.CurrentLockVersion, References: []lock.Reference{{
			Kind: contract.ReferenceKindConfig, Name: "db", Source: "oci", Ref: ref, Digest: "sha256:pg",
		}}}
	}
	return rev
}

func TestImpactConfigRefConsumer(t *testing.T) {
	medium := map[string]any{"size": "medium"}
	// withEnv gives orders a prod environment asking for size medium, and
	// values for a local configuration the check leaves alone.
	withEnv := refConsumer("orders", "", nil, true)
	withEnv.Bundle.Contract.Configurations = append(withEnv.Bundle.Contract.Configurations, contract.Configuration{Name: "local", Schema: "local.json"})
	withEnv.Bundle.Contract.Environments = []contract.Environment{{Name: "prod", File: "prod.yaml"}}
	withEnv.Bundle.FS = fstest.MapFS{"prod.yaml": {Data: []byte("db:\n  size: medium\nlocal:\n  x: 1\n")}}
	old := pgContract("16.1.0", "provisioning", true)
	twoConfigs := pgContract("16.2.0", "provisioning", true)
	twoConfigs.Configurations = append(twoConfigs.Configurations, contract.Configuration{Name: "replica", Schema: "schema.json"})
	tests := []struct {
		name       string
		snap       *fleet.FleetSnapshot
		newC       *contract.Contract
		newFS      fstest.MapFS
		verdict    string
		note       string
		gate       string
		limitation bool
	}{
		{"values satisfy the new schema", configRefSnap(t, false, refConsumer("orders", "", medium, true)),
			pgContract("16.2.0", "provisioning", false), pgSchema("small", "medium", "large"),
			CompatibilityCompatible, "satisfy the schema of postgresql@16.2.0", GateUnverified, false},
		{"values the new schema rejects", configRefSnap(t, false, refConsumer("orders", "", medium, true)),
			pgContract("16.2.0", "provisioning", false), pgSchema("small", "large"),
			CompatibilityIncompatible, "configuration db at /size", GateBlocked, false},
		{"environment values the new schema rejects", configRefSnap(t, false, withEnv),
			pgContract("16.2.0", "provisioning", false), pgSchema("small", "large"),
			CompatibilityIncompatible, "environment prod: configuration db at /db/size", GateBlocked, false},
		{"rejected and running", configRefSnap(t, true, refConsumer("orders", "", medium, true)),
			pgContract("16.2.0", "provisioning", false), pgSchema("small", "large"),
			CompatibilityIncompatible, "against postgresql@16.2.0", GateBlocked, false},
		{"selected configuration gone", configRefSnap(t, false, refConsumer("orders", "provisioning", medium, true)),
			pgContract("16.2.0", "other", false), pgSchema("small", "medium", "large"),
			CompatibilityIncompatible, `declares no configuration "provisioning"`, GateBlocked, false},
		{"a second configuration leaves a selector-less reference ambiguous", configRefSnap(t, true, refConsumer("orders", "", medium, true)),
			twoConfigs, pgSchema("small", "medium", "large"),
			CompatibilityIncompatible, "set configuration: <name> to pick one", GateBlocked, false},
		{"a selector keeps the reference unambiguous", configRefSnap(t, false, refConsumer("orders", "provisioning", medium, true)),
			twoConfigs, pgSchema("small", "medium", "large"),
			CompatibilityCompatible, "satisfy the schema of postgresql@16.2.0", GateUnverified, false},
		{"rejected values beat a matching dependency range", configRefSnap(t, false, refConsumer("orders", "", map[string]any{"size": "huge"}, true,
			contract.Dependency{Name: "postgresql", Ref: "oci://x/postgresql", Compatibility: "^16.0.0"})),
			pgContract("16.2.0", "provisioning", false), pgSchema("small", "medium", "large"),
			CompatibilityIncompatible, "configuration db at /size", GateBlocked, false},
		{"rejected values beat a matching dependency range when running", configRefSnap(t, true, refConsumer("orders", "", map[string]any{"size": "huge"}, true,
			contract.Dependency{Name: "postgresql", Ref: "oci://x/postgresql", Compatibility: "^16.0.0"})),
			pgContract("16.2.0", "provisioning", false), pgSchema("small", "medium", "large"),
			CompatibilityIncompatible, "configuration db at /size", GateBlocked, false},
		{"accepted values and a matching range keep both notes", configRefSnap(t, false, refConsumer("orders", "", medium, true,
			contract.Dependency{Name: "postgresql", Ref: "oci://x/postgresql", Compatibility: "^16.0.0"})),
			pgContract("16.2.0", "provisioning", false), pgSchema("small", "medium", "large"),
			CompatibilityCompatible, "satisfy the schema of postgresql@16.2.0; compatible only means the range ^16.0.0 accepts 16.2.0", GateUnverified, false},
		{"unpinned reference", configRefSnap(t, false, refConsumer("orders", "", medium, false)),
			pgContract("16.2.0", "provisioning", false), pgSchema("small", "medium", "large"),
			"", "", GateUnverified, true},
		{"no consumers", configRefSnap(t, false),
			pgContract("16.2.0", "provisioning", false), pgSchema("small", "medium", "large"),
			"", "", GateClear, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := Analyze(context.Background(), old, tt.newC, pgSchema("small", "medium", "large"), tt.newFS, tt.snap, Options{})
			if res.Classification != "BREAKING" || res.Gate != tt.gate {
				t.Fatalf("classification %s, gate %s (%s); want BREAKING, %s", res.Classification, res.Gate, res.GateReason, tt.gate)
			}
			if tt.verdict == "" {
				if len(res.Consumers) != 0 {
					t.Errorf("consumers = %+v", res.Consumers)
				}
			} else if len(res.Consumers) != 1 || res.Consumers[0].CompatibilityVerdict != tt.verdict || !strings.Contains(res.Consumers[0].Note, tt.note) ||
				res.Consumers[0].Provenance != fleet.ProvenanceDeclared {
				t.Errorf("consumers = %+v, want %s noting %q", res.Consumers, tt.verdict, tt.note)
			}
			if got := hasCode(res.Limitations, "CONFIG_REF_CONSUMERS_UNRESOLVED"); got != tt.limitation || tt.limitation && res.Completeness != fleet.CompletenessPartial {
				t.Errorf("CONFIG_REF_CONSUMERS_UNRESOLVED = %v (completeness %s), want %v", got, res.Completeness, tt.limitation)
			}
		})
	}
}

// A dependency named only by a ref that did not resolve may consume the changed
// service: a BREAKING change on it never clears, it stays unverified.
func TestUnresolvedDerivedNameDependencyKeepsGateUnverified(t *testing.T) {
	for _, ref := range []string{"file://../payments", "oci://ghcr.io/acme/payments"} {
		old := svcContract("payments", "1.0.0", contract.Owner{Team: "pay"})
		old.Interfaces = []contract.Interface{{Name: "api", Type: contract.InterfaceTypeGRPC, Ref: "api.proto"}}
		orders := svcContract("orders", "1.0.0", contract.Owner{Team: "ord"},
			contract.Dependency{Name: "payments", Ref: ref, Compatibility: "^1.0.0", Required: true, NameFromRef: true})
		orders.PactoVersion = "2.5"
		col := &fleet.Collection{Revisions: []fleet.RawRevision{
			{Bundle: mkBundle(old), RequestedRef: "file:///r/payments"},
			{Bundle: mkBundle(orders), RequestedRef: "file:///r/orders"},
		}}
		snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("local", "local", col))
		if err != nil {
			t.Fatal(err)
		}
		res := Analyze(context.Background(), old, svcContract("payments", "2.0.0", contract.Owner{Team: "pay"}), nil, nil, snap, Options{})
		if res.Classification != "BREAKING" || res.Gate != GateUnverified || res.Completeness != fleet.CompletenessPartial ||
			!hasCode(res.Limitations, "DERIVED_NAME_CONSUMERS_UNRESOLVED") {
			t.Errorf("%s: %s gate %s (%s), limitations %+v", ref, res.Classification, res.Gate, res.GateReason, res.Limitations)
		}
	}
}

// An unresolved configuration reference names the changed service by its last
// path segment when the provider came from a directory or the ref is relative,
// so the gate never clears with that consumer unseen.
func TestUnresolvedConfigRefConsumersByName(t *testing.T) {
	for _, ref := range []string{"oci://x/postgresql:16", "../postgresql", "oci://x/postgresql-pacto:16"} {
		consumer := refConsumer("orders", "", map[string]any{"size": "medium"}, false)
		consumer.Bundle.Contract.Configurations[0].Ref = ref
		col := &fleet.Collection{Revisions: []fleet.RawRevision{{
			Bundle: &contract.Bundle{Contract: pgContract("16.1.0", "provisioning", true), FS: pgSchema("small", "medium", "large")},
			Digest: "sha256:pg", RequestedRef: "file:///tmp/fleet/postgresql",
		}, consumer}}
		snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("local", "local", col))
		if err != nil {
			t.Fatal(err)
		}
		res := Analyze(context.Background(), pgContract("16.1.0", "provisioning", true), pgContract("16.2.0", "provisioning", false),
			pgSchema("small", "medium", "large"), pgSchema("small", "large"), snap, Options{})
		if res.Gate != GateUnverified || !hasCode(res.Limitations, "CONFIG_REF_CONSUMERS_UNRESOLVED") {
			t.Errorf("%s: gate %s (%s), limitations %+v", ref, res.Gate, res.GateReason, res.Limitations)
		}
	}
}

// A restricted snapshot still counts the unresolved reference of a referrer
// the view hides, and the answer never names it.
func TestUnresolvedRefsCountHiddenReferrers(t *testing.T) {
	consumer := refConsumer("secret-orders", "", map[string]any{"size": "medium"}, false)
	col := &fleet.Collection{Revisions: []fleet.RawRevision{{
		Bundle: &contract.Bundle{Contract: pgContract("16.1.0", "provisioning", true), FS: pgSchema("small", "medium", "large")},
		Digest: "sha256:pg", RequestedRef: "oci://x/postgresql:16.1.0",
	}, consumer}, Targets: []fleet.RawTarget{
		{Scope: "shop", Kind: fleet.SourceKindKubernetes, Name: "postgresql", Service: "postgresql", Digest: "sha256:pg"},
		{Scope: "hush", Kind: fleet.SourceKindKubernetes, Name: "secret-orders", Service: "secret-orders", Digest: "sha256:secret-orders"},
	}}
	full, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("k8s", fleet.SourceKindKubernetes, col))
	if err != nil {
		t.Fatal(err)
	}
	snap := fleet.NewQuery(full).Restrict(func(_, ns string) bool { return ns == "shop" }, nil).SnapshotForSerialization()
	res := Analyze(context.Background(), pgContract("16.1.0", "provisioning", true), pgContract("16.2.0", "provisioning", false),
		pgSchema("small", "medium", "large"), pgSchema("small", "large"), snap, Options{})
	l := limitation(res, "CONFIG_REF_CONSUMERS_UNRESOLVED")
	if l == nil || !strings.HasPrefix(l.Message, "1 configuration references") || res.Completeness != fleet.CompletenessPartial {
		t.Errorf("limitations %+v, completeness %s", res.Limitations, res.Completeness)
	}
	if b, _ := json.Marshal(res); strings.Contains(string(b), "secret-orders") {
		t.Errorf("the hidden referrer leaks: %s", b)
	}
}

// Each referencing revision is judged and the one that accepts least speaks;
// what Pacto cannot read is unknown with the reason.
func TestConfigRefVerdict(t *testing.T) {
	provider := &contract.Bundle{Contract: pgContract("16.2.0", "provisioning", false), FS: pgSchema("small", "large")}
	rev := func(values map[string]any, envs ...contract.Environment) *fleet.ContractRevision {
		c := svcContract("orders", "1.0.0", contract.Owner{})
		c.PactoVersion = "2.4"
		c.Configurations = []contract.Configuration{{Name: "db", Ref: "oci://x/postgresql", Values: values}, {Name: "local", Schema: "local.json"}}
		c.Environments = envs
		return &fleet.ContractRevision{Contract: c}
	}
	snap := &fleet.FleetSnapshot{Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{
		"a": rev(map[string]any{"size": "small"}), "b": rev(map[string]any{"size": "medium"}),
	}}
	edge := func(rk fleet.RevisionKey) fleet.Relationship { return fleet.Relationship{FromRevision: rk, To: "db"} }
	if v, note := worstPerRevision(snap, []fleet.Relationship{edge("a"), edge("b")}, provider, revisionConfigRefVerdict); v != CompatibilityIncompatible || !strings.Contains(note, "/size") {
		t.Errorf("worst revision: %s %q", v, note)
	}
	if v, _ := worstPerRevision(snap, []fleet.Relationship{edge("a"), edge("a")}, provider, revisionConfigRefVerdict); v != CompatibilityCompatible {
		t.Errorf("one revision with two edges: %s", v)
	}

	envFS := fstest.MapFS{"prod.yaml": {Data: []byte("db:\n  size: medium\nlocal:\n  x: 1\n")}}
	chained := &contract.Bundle{Contract: pgContract("16.2.0", "provisioning", false), FS: pgSchema("small")}
	chained.Contract.Configurations[0] = contract.Configuration{Name: "provisioning", Ref: "oci://y/base"}
	for _, tt := range []struct {
		name     string
		rev      *fleet.ContractRevision
		provider *contract.Bundle
		verdict  string
		note     string
	}{
		{"no contract", nil, provider, CompatibilityUnknown, "cannot be read"},
		{"no environment files", rev(nil, contract.Environment{Name: "prod", File: "prod.yaml"}), provider, CompatibilityUnknown, "environment files are not in this snapshot"},
		{"chained provider configuration", rev(nil), chained, CompatibilityUnknown, "does not follow oci://y/base"},
	} {
		if v, note := revisionConfigRefVerdict(tt.rev, []string{"db"}, tt.provider); v != tt.verdict || !strings.Contains(note, tt.note) {
			t.Errorf("%s: %s %q, want %s %q", tt.name, v, note, tt.verdict, tt.note)
		}
	}
	// An environment's values are checked too; values for a configuration this
	// check leaves out are no business of it.
	if why := unreadableEnvironments(rev(nil, contract.Environment{Name: "prod", File: "prod.yaml"}).Contract, envFS); why != "" {
		t.Errorf("readable environments: %q", why)
	}
	if why := unreadableEnvironments(rev(nil, contract.Environment{Name: "dev", File: "dev.yaml"}).Contract, envFS); !strings.Contains(why, "cannot read dev.yaml") {
		t.Errorf("missing file: %q", why)
	}
}

// A golden path that consumes postgresql is never one of its consumers; a
// service that declares service.template while it runs, or while the fleet
// cannot tell whether it runs, stays one.
func TestImpactLeavesGoldenPathsOut(t *testing.T) {
	medium := map[string]any{"size": "medium"}
	dep := contract.Dependency{Name: "postgresql", Ref: "oci://x/postgresql", Compatibility: "^16.0.0"}
	path := refConsumer("http-service", "", medium, true, dep)
	path.Bundle.Contract.PactoVersion = "2.4"
	path.Bundle.Contract.Service.Template = &contract.Template{}
	pg := fleet.RawRevision{
		Bundle: &contract.Bundle{Contract: pgContract("16.1.0", "provisioning", true), FS: pgSchema("small", "medium", "large")},
		Digest: "sha256:pg", RequestedRef: "oci://x/postgresql:16.1.0",
	}
	revs := &fleet.Collection{Revisions: []fleet.RawRevision{pg, path, refConsumer("orders", "", medium, true, dep)}}
	running := fleet.NewMemorySource("k8s", fleet.SourceKindKubernetes, &fleet.Collection{Targets: []fleet.RawTarget{
		{Scope: "prod", Kind: fleet.SourceKindKubernetes, Name: "http", Service: "http-service", Compliance: fleet.StatusCompliant, EvidenceAt: fresh()},
	}})
	for _, tt := range []struct {
		name string
		kube fleet.Source
		want []string
	}{
		{"golden path", fleet.NewMemorySource("k8s", fleet.SourceKindKubernetes, &fleet.Collection{}), []string{"orders"}},
		{"deployed", running, []string{"http-service", "orders"}},
		{"placement unknown", fleet.NewFailingSource("k8s", fleet.SourceKindKubernetes, fmt.Errorf("down")), []string{"http-service", "orders"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("test", "memory", revs), tt.kube)
			if err != nil {
				t.Fatal(err)
			}
			res := Analyze(context.Background(), pgContract("16.1.0", "provisioning", true), pgContract("16.2.0", "provisioning", false),
				pgSchema("small", "medium", "large"), pgSchema("small", "medium", "large"), snap, Options{})
			var got []string
			for _, c := range res.Consumers {
				got = append(got, c.Service)
			}
			if res.Classification != "BREAKING" || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("classification %s, consumers %v, want %v", res.Classification, got, tt.want)
			}
		})
	}
}

// TestDerivedDependencyNameNeverContractual: a consumer whose dependency name is
// derived from a ref at another repository shares the provider's name but never
// becomes a contractual consumer of it.
func TestDerivedDependencyNameNeverContractual(t *testing.T) {
	auth := svcContract("auth-service", "1.0.0", contract.Owner{Team: "platform"})
	caller := svcContract("caller", "1.0.0", contract.Owner{Team: "team-c"},
		contract.Dependency{Name: "auth-service", NameFromRef: true, Ref: "oci://ghcr.io/other-org/auth-service", Compatibility: "^1.0.0", Required: true})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("oci", "oci", &fleet.Collection{
		Revisions: []fleet.RawRevision{
			{Bundle: mkBundle(auth), Domain: "ghcr.io/acme", RequestedRef: "oci://ghcr.io/acme/auth-service:1.0.0"},
			{Bundle: mkBundle(caller), Domain: "ghcr.io/acme", RequestedRef: "oci://ghcr.io/acme/caller:1.0.0"},
		}}))
	if err != nil {
		t.Fatal(err)
	}
	res := Analyze(context.Background(), auth, svcContract("auth-service", "2.0.0", contract.Owner{Team: "platform"}), fstest.MapFS{}, fstest.MapFS{}, snap, Options{})
	for _, c := range res.Consumers {
		if c.Service == "caller" && c.Confidence == ConfidenceContractual {
			t.Fatalf("caller graded contractual over a name derived from a foreign ref: %+v", c)
		}
	}
}

// unknownRangeSnap is auth-service with one direct consumer, api-gateway,
// whose range on it is compatibility: unknown and which runs on a fresh target.
func unknownRangeSnap(t *testing.T) *fleet.FleetSnapshot {
	t.Helper()
	auth := svcContract("auth-service", "1.0.0", contract.Owner{Team: "platform"})
	gateway := svcContract("api-gateway", "1.0.0", contract.Owner{Team: "gateway-team"},
		contract.Dependency{Name: "auth-service", Ref: "ghcr.io/x/auth-service:1.0.0", Required: true, Compatibility: contract.CompatibilityUnknown})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("test", "memory", &fleet.Collection{
		Revisions: []fleet.RawRevision{{Bundle: mkBundle(auth)}, {Bundle: mkBundle(gateway)}},
		Targets: []fleet.RawTarget{
			{Scope: "prod", Kind: "deployment", Name: "gw", Service: "api-gateway", Compliance: fleet.StatusCompliant, EvidenceAt: fresh()},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// analyzeUnknownRange removes auth-service's interface (BREAKING) over
// unknownRangeSnap.
func analyzeUnknownRange(t *testing.T) *Result {
	t.Helper()
	old := svcContract("auth-service", "1.0.0", contract.Owner{Team: "platform"})
	old.Interfaces = []contract.Interface{{Name: "auth-api", Type: contract.InterfaceTypeGRPC, Ref: "auth.proto"}}
	newC := svcContract("auth-service", "2.0.0", contract.Owner{Team: "platform"})
	return Analyze(context.Background(), old, newC, fstest.MapFS{}, fstest.MapFS{}, unknownRangeSnap(t), Options{})
}

func TestImpactUnknownRangeNeverClears(t *testing.T) {
	res := analyzeUnknownRange(t)
	if res.Classification != "BREAKING" || res.Completeness != fleet.CompletenessComplete {
		t.Fatalf("classification %s, completeness %s", res.Classification, res.Completeness)
	}
	if res.Gate != GateUnverified {
		t.Fatalf("gate = %s (%s), want unverified: an unknown range is never shown safe nor incompatible", res.Gate, res.GateReason)
	}
}

func TestImpactUnknownRangeVerdictUnknown(t *testing.T) {
	res := analyzeUnknownRange(t)
	if len(res.Consumers) != 1 || res.Consumers[0].CompatibilityVerdict != CompatibilityUnknown {
		t.Fatalf("consumers = %+v, want one with an unknown verdict", res.Consumers)
	}
}

func TestImpactUnknownRangeConfidenceDeclared(t *testing.T) {
	res := analyzeUnknownRange(t)
	if len(res.Consumers) != 1 || res.Consumers[0].Confidence != ConfidenceDeclared {
		t.Fatalf("consumers = %+v, want declared confidence, never contractual", res.Consumers)
	}
}

func TestImpactInferredNameNeverClears(t *testing.T) {
	snap := unknownRangeSnap(t)
	old := svcContract("auth-service", "1.0.0", contract.Owner{})
	old.Interfaces = []contract.Interface{{Name: "auth-api", Type: contract.InterfaceTypeGRPC, Ref: "auth.proto"}}
	newC := svcContract("auth-service", "2.0.0", contract.Owner{})
	// Nobody depends on api-gateway: the gate would clear on a declared name.
	old.Service.Name, newC.Service.Name = "api-gateway", "api-gateway"
	res := Analyze(context.Background(), old, newC, fstest.MapFS{}, fstest.MapFS{}, snap, Options{NameInferredFrom: "directory api-gateway"})
	if res.Gate != GateUnverified || res.GateCode() != GateCodeServiceNameInferred || !strings.Contains(res.GateReason, "inferred from directory api-gateway") {
		t.Fatalf("gate = %s %s (%s), want unverified SERVICE_NAME_INFERRED", res.Gate, res.GateCode(), res.GateReason)
	}
	if !hasCode(res.Limitations, LimitationServiceNameInferred) {
		t.Fatalf("limitations = %+v", res.Limitations)
	}
}

func TestAffectedConsumerNameInferred(t *testing.T) {
	auth := svcContract("auth-service", "1.0.0", contract.Owner{Team: "platform"})
	gateway := svcContract("api-gateway", "1.0.0", contract.Owner{},
		contract.Dependency{Name: "auth-service", Ref: "ghcr.io/x/auth-service:1.0.0", Required: true, Compatibility: "^1.0.0"})
	gwBundle := mkBundle(gateway)
	gwBundle.Inferred = []contract.Inferred{{Field: "service.name", Value: "api-gateway", Source: "chart/Chart.yaml:2"}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("test", "memory", &fleet.Collection{
		Revisions: []fleet.RawRevision{{Bundle: mkBundle(auth)}, {Bundle: gwBundle}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	res := Analyze(context.Background(), auth, svcContract("auth-service", "1.1.0", contract.Owner{Team: "platform"}), fstest.MapFS{}, fstest.MapFS{}, snap, Options{})
	if len(res.Consumers) != 1 || res.Consumers[0].NameInferred == nil || res.Consumers[0].NameInferred.Source != "chart/Chart.yaml:2" {
		t.Fatalf("consumers = %+v", res.Consumers)
	}
	for _, s := range snap.Services {
		if s.Name == "api-gateway" && s.NameInferred == res.Consumers[0].NameInferred {
			t.Fatal("the consumer aliases the snapshot")
		}
	}
}

// A trace callee the catalog names is an external system: it is never a
// consumer of a service, so it is skipped without an unresolved limitation.
// An unknown caller of it still is one.
func TestImpactTracesExternalCalleeNotUnresolved(t *testing.T) {
	snap := buildChain(t)
	edges := []ObservedEdge{
		{Consumer: "api-gateway", Provider: "api.stripe.com"},
		{Consumer: "ghost", Provider: "api.stripe.com"},
	}
	resolved, lims := resolveObservedEdges(snap, edges, true)
	if len(resolved) != 0 {
		t.Fatalf("resolved = %+v", resolved)
	}
	if len(lims) != 1 || !strings.Contains(lims[0].Message, "observed service ghost ") {
		t.Fatalf("lims = %+v", lims)
	}
	snap.Relationships = append(snap.Relationships, fleet.Relationship{FromService: fleet.NewServiceKey("api-gateway"), ToExternal: "stripe",
		Type: fleet.RelationshipDependency, Provenance: fleet.ProvenanceObserved, Resolved: true})
	if got := snapshotObservedEdges(snap); len(got) != 0 {
		t.Errorf("snapshot edges = %+v", got)
	}
}

// TestImpactIgnoresInferredExternalEdges: inferred and observed edges to an
// external system change no impact answer: an external is never a consumer.
func TestImpactIgnoresInferredExternalEdges(t *testing.T) {
	at := time.Now()
	analyzeWith := func(uses []fleet.RawExternalUse, observed []fleet.ObservedEdge) *Result {
		auth := svcContract("auth-service", "1.0.0", contract.Owner{Team: "platform"})
		gateway := svcContract("api-gateway", "1.0.0", contract.Owner{Team: "gateway-team"},
			contract.Dependency{Name: "auth-service", Ref: "ghcr.io/x/auth-service:1.0.0", Required: true, Compatibility: "^1.0.0"})
		col := &fleet.Collection{
			Revisions: []fleet.RawRevision{{Bundle: mkBundle(auth)}, {Bundle: mkBundle(gateway)}},
			Targets: []fleet.RawTarget{
				{Scope: "prod", Kind: "deployment", Name: "auth", Service: "auth-service", Compliance: fleet.StatusCompliant, EvidenceAt: &at},
				{Scope: "prod", Kind: "deployment", Name: "gw", Service: "api-gateway", Compliance: fleet.StatusCompliant, EvidenceAt: &at},
			},
			ExternalUses: uses, Observed: observed,
		}
		snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return at }}, fleet.NewMemorySource("test", "memory", col))
		if err != nil {
			t.Fatal(err)
		}
		old := svcContract("auth-service", "1.0.0", contract.Owner{Team: "platform"})
		old.Interfaces = []contract.Interface{{Name: "auth-api", Type: contract.InterfaceTypeGRPC, Ref: "auth.proto"}}
		res := Analyze(context.Background(), old, svcContract("auth-service", "2.0.0", contract.Owner{Team: "platform"}), fstest.MapFS{}, fstest.MapFS{}, snap,
			Options{IncludeObserved: true})
		res.SnapshotID = ""
		return res
	}
	uses := []fleet.RawExternalUse{
		{Service: "api-gateway", Namespace: "prod", Identity: "stripe", Kind: "env", Confidence: "likely", Host: "api.stripe.com", Where: "deployment/gw env STRIPE"},
		{Service: "auth-service", Namespace: "prod", Identity: "stripe", Kind: "secretKeyRef", Confidence: "possible", Where: "deployment/auth secretKeyRef s/STRIPE_KEY"},
	}
	observed := []fleet.ObservedEdge{{From: "auth-service", To: "api.stripe.com", Count: 2}}
	without, with := analyzeWith(nil, nil), analyzeWith(uses, observed)
	a, _ := json.Marshal(without)
	b, _ := json.Marshal(with)
	if string(a) != string(b) {
		t.Errorf("impact changed:\nwithout %s\nwith    %s", a, b)
	}
	if strings.Contains(string(b), "stripe") {
		t.Errorf("impact names the external: %s", b)
	}
}

// TestImpactVersionAmbiguousConsumerIsUnverified: a consumer that runs on a
// target linked by a digest other release versions record too is unverified,
// never clear, and the answer names those versions.
func TestImpactVersionAmbiguousConsumerIsUnverified(t *testing.T) {
	auth := svcContract("auth-service", "1.0.0", contract.Owner{})
	web := svcContract("web", "1.4.0", contract.Owner{}, contract.Dependency{Name: "auth-service", Ref: "ghcr.io/x/auth-service:1.0.0", Required: true, Compatibility: "^1.0.0"})
	build := func(others ...string) *fleet.FleetSnapshot {
		since := time.Now().Add(-time.Hour)
		col := &fleet.Collection{
			Revisions: []fleet.RawRevision{{Bundle: mkBundle(auth)}, {Bundle: mkBundle(web)}},
			Targets: []fleet.RawTarget{{Scope: "prod", Kind: fleet.SourceKindKubernetes, Name: "Deployment/web", Service: "web", Compliance: fleet.StatusCompliant,
				EvidenceAt: fresh(), Workload: &fleet.WorkloadRef{Kind: "Deployment", Name: "web"},
				Link: &fleet.ObservedLink{Signal: fleet.LinkSignalImageDigest, Value: "sha256:" + strings.Repeat("a", 64), Since: &since, OtherVersions: others}}},
		}
		snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("linked", fleet.SourceKindLinked, col))
		if err != nil {
			t.Fatal(err)
		}
		return snap
	}
	newC := svcContract("auth-service", "1.1.0", contract.Owner{})
	res := Analyze(context.Background(), auth, newC, fstest.MapFS{}, fstest.MapFS{}, build("1.3.0", "1.2.0"), Options{})
	if res.Gate != GateUnverified || res.GateCode() != GateCodeConsumersUnchecked || !hasCode(res.Limitations, fleet.LimitationLinkVersionAmbiguous) {
		t.Fatalf("gate %s (%s) code %s limitations %+v", res.Gate, res.GateReason, res.GateCode(), res.Limitations)
	}
	if i := slices.IndexFunc(res.Limitations, func(l fleet.Limitation) bool { return l.Code == fleet.LimitationLinkVersionAmbiguous }); !strings.Contains(res.Limitations[i].Message, "1.3.0, 1.2.0") {
		t.Errorf("limitation %+v names no versions", res.Limitations[i])
	}
	// The same link with one version recording the digest clears.
	if res := Analyze(context.Background(), auth, newC, fstest.MapFS{}, fstest.MapFS{}, build(), Options{}); res.Gate != GateClear {
		t.Errorf("unambiguous link: gate %s (%s)", res.Gate, res.GateReason)
	}
	// A consumer absent from the snapshot guesses nothing.
	if versionGuessed(build(), "nobody") {
		t.Error("an absent consumer read as guessed")
	}
}

// TestImpactFilelessEnvironmentIsReadable: an environment with no values
// file has nothing to read, with or without the consumer's files, so its
// values are checked on the defaults and never read as unknown.
func TestImpactFilelessEnvironmentIsReadable(t *testing.T) {
	c := svcContract("orders", "1.0.0", contract.Owner{})
	c.Environments = []contract.Environment{{Name: "pr-412"}}
	if why := unreadableEnvironments(c, nil); why != "" {
		t.Errorf("no files: %q", why)
	}
	if why := unreadableEnvironments(c, fstest.MapFS{}); why != "" {
		t.Errorf("empty files: %q", why)
	}
	provider := &contract.Bundle{Contract: pgContract("16.2.0", "provisioning", false), FS: pgSchema("small", "large")}
	c.PactoVersion = "2.6"
	c.Configurations = []contract.Configuration{{Name: "db", Ref: "oci://x/postgresql", Values: map[string]any{"size": "small"}}}
	if v, note := revisionConfigRefVerdict(&fleet.ContractRevision{Contract: c}, []string{"db"}, provider); v != CompatibilityCompatible {
		t.Errorf("file-less consumer: %s %q", v, note)
	}
}

// tieredPG is postgresql at version as the tiered offering postgresql, whose
// configuration provisioning has replicas tunable when replicasTunable and
// storageGB contract.
func tieredPG(version string, replicasTunable bool) (*contract.Contract, fstest.MapFS) {
	c := pgContract(version, "provisioning", version == "16.1.0")
	c.PactoVersion, c.Service.Offering = "2.5", "postgresql"
	tier := ""
	if replicasTunable {
		tier = `,"x-pacto-tier":"tunable"`
	}
	return c, fstest.MapFS{"schema.json": {Data: []byte(`{"type":"object","additionalProperties":false,"properties":{
"class":{"enum":["small","large"],"x-pacto-tier":"tunable"},"storageGB":{"type":"integer"},"replicas":{"type":"integer"` + tier + `}}}`)}}
}

// tieredImpact analyzes postgresql 16.1.0 (replicas tunable) changing to
// 16.2.0 (replicas tunable when stillTunable) for orders, whose prod
// environment sets prod.
func tieredImpact(t *testing.T, prod string, stillTunable bool) AffectedConsumer {
	t.Helper()
	old, oldFS := tieredPG("16.1.0", true)
	orders := refConsumer("orders", "", map[string]any{"class": "small"}, true)
	orders.Bundle.Contract.Environments = []contract.Environment{{Name: "prod", File: "prod.yaml"}}
	orders.Bundle.FS = fstest.MapFS{"prod.yaml": {Data: []byte(prod)}}
	// The raw document lets the fleet build record orders' own run.
	orders.Bundle.RawYAML = []byte("pactoVersion: \"2.4\"\nservice:\n  name: orders\n  version: 1.0.0\n  owner:\n    team: orders-team\n" +
		"configurations:\n  - name: db\n    ref: oci://x/postgresql\n    required: false\n    values:\n      class: small\nenvironments:\n  - name: prod\n    file: prod.yaml\n")
	col := &fleet.Collection{Revisions: []fleet.RawRevision{
		{Bundle: &contract.Bundle{Contract: old, FS: oldFS}, Digest: "sha256:pg", RequestedRef: "oci://x/postgresql:16.1.0"}, orders}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("test", "memory", col))
	if err != nil {
		t.Fatal(err)
	}
	nu, nuFS := tieredPG("16.2.0", stillTunable)
	res := Analyze(context.Background(), old, nu, oldFS, nuFS, snap, Options{})
	if len(res.Consumers) != 1 {
		t.Fatalf("consumers = %+v", res.Consumers)
	}
	return res.Consumers[0]
}

// TestImpactOfferingUnchangedTierKeepsConsumerCompatible: a consumer that
// already sets a contract-tier field is not broken by an offering change that
// leaves its tiers alone: the violation is its own, recorded before.
func TestImpactOfferingUnchangedTierKeepsConsumerCompatible(t *testing.T) {
	if c := tieredImpact(t, "db:\n  storageGB: 100\n  replicas: 2\n", true); c.CompatibilityVerdict != CompatibilityCompatible {
		t.Fatalf("consumer = %+v", c)
	}
}

// TestImpactTierMovedToContractBreaksConsumer: a field the consumer's
// environment sets that moves from tunable to contract breaks it, and the
// note names the field and the revision with no next step.
func TestImpactTierMovedToContractBreaksConsumer(t *testing.T) {
	c := tieredImpact(t, "db:\n  storageGB: 100\n  replicas: 2\n", false)
	if c.CompatibilityVerdict != CompatibilityIncompatible || !strings.Contains(c.Note, "db.replicas is contract-tier") ||
		strings.Contains(c.Note, "storageGB") || strings.Contains(c.Note, "Next:") || !strings.HasSuffix(c.Note, "against postgresql@16.2.0") {
		t.Fatalf("consumer = %+v", c)
	}
}

// TestConfigRefVerdictInferredOfferingIsUnknown: environment values for an
// inferred offering are left unchecked, so impact reads them as unknown,
// never as compatible.
func TestConfigRefVerdictInferredOfferingIsUnknown(t *testing.T) {
	c := svcContract("orders", "1.0.0", contract.Owner{})
	c.PactoVersion = "2.6"
	c.Configurations = []contract.Configuration{{Name: "db", Ref: "oci://x/postgresql", Required: true, Values: map[string]any{"size": "small"}}}
	c.Environments = []contract.Environment{{Name: "prod"}}
	rev := &fleet.ContractRevision{Contract: c}
	pc := pgContract("16.2.0", "provisioning", false)
	pc.Service.Offering = "postgresql"
	fsys := pgSchema("small", "large")
	fsys[contract.InferredRecordFile] = &fstest.MapFile{Data: (&contract.InferredRecord{Format: contract.InferredRecordFormat,
		Fields: []contract.Inferred{{Field: "service.offering", Value: "postgresql", Source: "xrd.yaml", Confidence: contract.ConfidenceLikely}}}).Marshal()}
	v, note := revisionConfigRefVerdict(rev, []string{"db"}, &contract.Bundle{Contract: pc, FS: fsys})
	if v != CompatibilityUnknown || !strings.Contains(note, "inferred") {
		t.Fatalf("got %s %q", v, note)
	}
}

// useSnap holds an interface serving served, an offering whose slot uses
// it, provider (one configuration of the interface, named cfg), consumer
// (a configuration of the offering whose slot is value) and the
// consumer's target in cluster uid-b, beside another in uid-a.
func useSnap(t *testing.T, served, slot, provider, cfg, consumer, value string) *fleet.FleetSnapshot {
	t.Helper()
	iface := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "iface", Version: "1.0.0"},
		Interface: &contract.CanonicalInterface{Serves: []contract.InterfaceServe{{Name: served, Allow: contract.ServeAllowAny}}}}
	offering := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "offering", Version: "1.0.0", Offering: "offering"},
		Configurations: []contract.Configuration{{Name: "provisioning", Schema: "s.json"}}}
	schema := `{"type":"object","properties":{"` + slot + `":{"type":"string","x-pacto-service":"` + served + `"}}}`
	prov := providerNext(provider)
	prov.Service.Version = "1.0.0"
	prov.Configurations = []contract.Configuration{{Name: cfg, Ref: "oci://x/iface@" + hexDigest("iface")}}
	cons := svcContract(consumer, "1.0.0", contract.Owner{Team: "payments"})
	cons.PactoVersion = "2.6"
	cons.Configurations = []contract.Configuration{{Name: "telemetry", Ref: "oci://x/offering@" + hexDigest("offering"), Values: map[string]any{slot: value}}}
	rev := func(c *contract.Contract, fsys fstest.MapFS) fleet.RawRevision {
		if fsys == nil {
			fsys = fstest.MapFS{}
		}
		name := c.Service.Name
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fsys}, Domain: "x", Digest: hexDigest(name), RequestedRef: "oci://x/" + name + ":1.0.0"}
	}
	target := func(name, cluster string) fleet.RawTarget {
		return fleet.RawTarget{Scope: "dev", Kind: "deployment", Name: name, Service: name, Domain: "x", Digest: hexDigest(name), Compliance: fleet.StatusCompliant,
			EvidenceAt: fresh(), Labels: map[string]string{fleet.TargetEnvironmentLabel: "dev"}, Cluster: &fleet.Cluster{ID: cluster, Name: cluster}}
	}
	col := &fleet.Collection{Revisions: []fleet.RawRevision{rev(iface, nil), rev(offering, fstest.MapFS{"s.json": {Data: []byte(schema)}}), rev(prov, nil), rev(cons, nil)},
		Targets: []fleet.RawTarget{target(consumer, "uid-b"), target(provider, "uid-a")}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("test", "memory", col))
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// hexDigest is the digest useSnap gives the revision of name.
func hexDigest(name string) string { return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(name))) }

// providerNext is provider at 1.1.0 with configurations cfgs, each of the
// interface.
func providerNext(provider string, cfgs ...string) *contract.Contract {
	c := svcContract(provider, "1.1.0", contract.Owner{Team: "platform"})
	c.PactoVersion = "2.6"
	for _, n := range cfgs {
		c.Configurations = append(c.Configurations, contract.Configuration{Name: n, Ref: "oci://x/iface@" + hexDigest("iface")})
	}
	return c
}

// TestImpactNamesServiceReferenceConsumersWithCluster: a consumer that
// uses the changed service is listed Via service_reference with the
// cluster its target runs in.
func TestImpactNamesServiceReferenceConsumersWithCluster(t *testing.T) {
	snap := useSnap(t, "otlp", "backend", "obs-platform", "stack", "checkout", "obs-platform@ops")
	res := Analyze(context.Background(), providerNext("obs-platform", "stack"), providerNext("obs-platform", "stack", "spare"), fstest.MapFS{}, fstest.MapFS{}, snap, Options{})
	if len(res.Consumers) != 1 {
		t.Fatalf("consumers %+v", res.Consumers)
	}
	c := res.Consumers[0]
	if c.Service != "checkout" || !slices.Contains(c.Via, fleet.RelationshipServiceRef) || !slices.Equal(c.Clusters, []string{"uid-b"}) ||
		c.CompatibilityVerdict != CompatibilityCompatible || c.Provenance != fleet.ProvenanceDeclared {
		t.Fatalf("%+v", c)
	}
}

// TestGatewayRoutesGainImpactEdges: a route naming a gateway service is
// one of its consumers.
func TestGatewayRoutesGainImpactEdges(t *testing.T) {
	snap := useSnap(t, "gateway", "gateway", "shared-gateway", "gateway", "orders", "shared-gateway")
	res := Analyze(context.Background(), providerNext("shared-gateway", "gateway"), providerNext("shared-gateway"), fstest.MapFS{}, fstest.MapFS{}, snap, Options{})
	if len(res.Consumers) != 1 || res.Consumers[0].Service != "orders" || !slices.Equal(res.Consumers[0].Via, []string{fleet.RelationshipServiceRef}) {
		t.Fatalf("%+v", res.Consumers)
	}
}

// TestImpactRemovingTheServingConfigurationBreaksItsUsers: a new revision
// that no longer serves the used name breaks the consumer, which a named
// configuration gone breaks too; a use that cannot be read is unknown.
func TestImpactRemovingTheServingConfigurationBreaksItsUsers(t *testing.T) {
	old := providerNext("obs-platform", "stack")
	for name, tc := range map[string]struct {
		value   string
		next    *contract.Contract
		verdict string
		note    string
	}{
		"dropped":           {"obs-platform", providerNext("obs-platform"), CompatibilityIncompatible, "obs-platform@1.1.0 no longer serves otlp, which telemetry.backend uses"},
		"named gone":        {"obs-platform/stack", providerNext("obs-platform", "spare"), CompatibilityIncompatible, "no longer serves otlp"},
		"named kept":        {"obs-platform/stack", providerNext("obs-platform", "stack"), CompatibilityCompatible, ""},
		"another serves it": {"obs-platform", providerNext("obs-platform", "spare"), CompatibilityCompatible, ""},
	} {
		snap := useSnap(t, "otlp", "backend", "obs-platform", "stack", "checkout", tc.value)
		res := Analyze(context.Background(), old, tc.next, fstest.MapFS{}, fstest.MapFS{}, snap, Options{})
		if len(res.Consumers) != 1 || res.Consumers[0].CompatibilityVerdict != tc.verdict || !strings.Contains(res.Consumers[0].Note, tc.note) ||
			!slices.Equal(res.Consumers[0].Clusters, []string{"uid-b"}) {
			t.Errorf("%s: %s %+v", name, res.Classification, res.Consumers)
		}
	}
}

// TestUsesVerdictUnread: a use whose slot no longer reads is unknown.
func TestUsesVerdictUnread(t *testing.T) {
	snap := useSnap(t, "otlp", "backend", "obs-platform", "stack", "checkout", "obs-platform")
	v, note := usesVerdict(snap, []fleet.Relationship{{Type: fleet.RelationshipServiceRef, FromRevision: "gone", Via: "telemetry.backend"}}, providerNext("obs-platform"))
	if v != CompatibilityUnknown || !strings.Contains(note, "the use at telemetry.backend was not read") {
		t.Fatalf("%s %s", v, note)
	}
}

// TestImpactListsAConsumerOnce (unified audit R12-36): one consumer listed
// by two paths is one row, with the worst verdict, both relationships and
// the evidence of each.
func TestImpactListsAConsumerOnce(t *testing.T) {
	r := &Result{Consumers: []AffectedConsumer{
		{Service: "orders", Domain: "acme", Via: []string{"dependency"}, CompatibilityVerdict: CompatibilityCompatible},
		{Service: "billing", Domain: "acme"},
		{Service: "orders", Domain: "acme", Via: []string{"observed"}, CompatibilityVerdict: CompatibilityUnknown, Uncontracted: true},
		{Service: "orders", Domain: "other"},
	}}
	r.dedupeConsumers()
	if len(r.Consumers) != 3 || r.Consumers[0].Service != "orders" || len(r.Consumers[0].Via) != 2 || r.Consumers[2].Domain != "other" {
		t.Fatalf("%+v", r.Consumers)
	}
}
