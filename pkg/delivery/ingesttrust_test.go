package delivery

import (
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// The clusters of these tests: the stack's own cluster (it hosts every
// namespace environment of it), a vcluster and the cluster a move goes to;
// memberUID is a member cluster.
const (
	hostUID    = "11111111-1111-4111-8111-111111111111"
	vclusterID = "33333333-3333-4333-8333-333333333333"
	moveUID    = "44444444-4444-4444-8444-444444444444"
)

// placeCheckout places payments/checkout in dev in namespace payments-dev
// on clusters (every known cluster with none).
func placeCheckout(clusters ...string) []PlacementRule {
	return []PlacementRule{{Name: "checkout", Services: []string{"checkout"}, Environments: []string{"dev"}, Namespace: "payments-dev", ClusterUIDs: clusters}}
}

func trustSubject(ns, env string) string {
	return "system:serviceaccount:" + ns + ":" + IngestServiceAccount("payments", "checkout", "otlp", env)
}

func TestAdmittedTrustPinsPlacedClusters(t *testing.T) {
	got := AdmittedTrust(placeCheckout(memberUID), []string{"payments/checkout@dev"}, "otlp", "ops", []string{hostUID, memberUID})
	want := []IngestTrust{{Cluster: memberUID, Subject: trustSubject("payments-dev", "dev"), Tenant: "payments.checkout.dev"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestAdmittedTrustSameEnvironmentTenant(t *testing.T) {
	got := AdmittedTrust(placeCheckout(memberUID), []string{"payments/checkout"}, "otlp", "dev", nil)
	if len(got) != 1 || got[0].Tenant != "payments.checkout" || got[0].Subject != trustSubject("payments-dev", "dev") {
		t.Fatalf("got %+v", got)
	}
	// A same-environment entry never admits another environment.
	if got := AdmittedTrust(placeCheckout(memberUID), []string{"payments/checkout"}, "otlp", "prod", nil); got != nil {
		t.Fatalf("a dev collector trusted by a prod stack's same-environment entry: %+v", got)
	}
}

func TestAdmittedTrustRemovedEntryDropsItsSubject(t *testing.T) {
	rules := append(placeCheckout(memberUID), PlacementRule{Name: "cart", Services: []string{"cart"}, Environments: []string{"dev"}, Namespace: "shop-dev"})
	both := AdmittedTrust(rules, []string{"payments/checkout", "shop/cart"}, "otlp", "dev", []string{hostUID})
	one := AdmittedTrust(rules, []string{"shop/cart"}, "otlp", "dev", []string{hostUID})
	if len(both) != 2 || len(one) != 1 || one[0].Tenant != "shop.cart" {
		t.Fatalf("both %+v, one %+v", both, one)
	}
	// A malformed entry trusts nothing.
	if got := AdmittedTrust(rules, []string{"payments/*"}, "otlp", "dev", []string{hostUID}); got != nil {
		t.Fatalf("got %+v", got)
	}
}

// trustStack is servingStack with lgtm's otlp admitting ingest.allow and
// allow listing values.
func trustStack(allow ...any) Revision {
	stack := maps.Clone(lgtmStack)
	lgtm := maps.Clone(stack["lgtm"])
	ingest := maps.Clone(lgtm["ingest"].(map[string]any))
	ingest["allow"] = allow
	lgtm["ingest"] = ingest
	stack["lgtm"] = lgtm
	rev := composed(c2, stack)
	r := rev.ConfigRefs["lgtm"]
	r.Interface = &adapterkit.Bundle{Contract: &contract.Contract{Interface: &contract.CanonicalInterface{
		Serves: []contract.InterfaceServe{{Name: "otlp", Protocol: "grpc", Port: 4317, Route: "ingest.route", Allow: "ingest.allow"}, {Name: "ui", Protocol: "http", Port: 3000, Route: "ui.route"}}}}}
	rev.ConfigRefs["lgtm"] = r
	return rev
}

// stackPlan plans trustStack in dev from nothing on the host cluster with rules.
func stackPlan(rules []PlacementRule, snap *fleet.FleetSnapshot, allow ...any) ProvisionChange {
	p := PlanProvision(ProvisionInput{Environment: "dev", Namespace: "obs", Service: ServiceRef{Name: "invoices"}, To: trustStack(allow...),
		Snapshot: snap, Place: RenderPlace{Cluster: hostUID, Hub: hostUID, Ingest: IngestPlace{Rules: rules}}})
	for _, c := range p.Changes {
		if c.Configuration == "lgtm" {
			return c
		}
	}
	return ProvisionChange{}
}

func TestClusterMoveChangesTheClaim(t *testing.T) {
	onB := stackPlan(placeCheckout(memberUID), nil, "payments/checkout")
	onC := stackPlan(placeCheckout(moveUID), nil, "payments/checkout")
	if len(onB.Trust) != 1 || onB.Trust[0].Cluster != memberUID || onC.Trust[0].Cluster != moveUID {
		t.Fatalf("B %+v, C %+v", onB.Trust, onC.Trust)
	}
	if ProvisionPlanDigest([]ProvisionChange{onB}) == ProvisionPlanDigest([]ProvisionChange{onC}) {
		t.Fatal("a cluster move left the approved claim as it was")
	}
}

func TestUnplacedServiceHasNoTrust(t *testing.T) {
	if got := AdmittedTrust(placeCheckout(), []string{"shop/cart"}, "otlp", "dev", []string{hostUID}); got != nil {
		t.Fatalf("got %+v", got)
	}
	// A rule naming clusters that place it elsewhere on this one trusts none there.
	if got := AdmittedTrust(placeCheckout(memberUID), []string{"payments/checkout"}, "otlp", "dev", []string{hostUID}); len(got) != 1 || got[0].Cluster != memberUID {
		t.Fatalf("got %+v", got)
	}
	if c := stackPlan(nil, nil, "payments/checkout"); c.Trust != nil {
		t.Fatalf("no placement policy: %+v", c.Trust)
	}
}

// TestAdmittedTrustNeedsNoCollectorRevision: the stack's trust reads the
// allow entry and placement only, so it is the same before the collector
// publishes and after its revision and reports exist.
func TestAdmittedTrustNeedsNoCollectorRevision(t *testing.T) {
	before := stackPlan(placeCheckout(memberUID), &fleet.FleetSnapshot{GeneratedAt: now}, "payments/checkout")
	after := stackPlan(placeCheckout(memberUID), &fleet.FleetSnapshot{GeneratedAt: now,
		Provisioning: []fleet.ProvisioningRecord{{Service: "checkout", Domain: "payments", Name: "telemetry", Environment: "dev",
			Verified: true, Outcome: string(evidence.Observed), Phase: string(evidence.PhaseReady), ObservedAt: now}}}, "payments/checkout")
	if len(before.Trust) != 1 || !reflect.DeepEqual(before.Trust, after.Trust) {
		t.Fatalf("before %+v, after %+v", before.Trust, after.Trust)
	}
}

// collectorRevision is checkout of payments with a telemetry configuration
// whose use backend asks for workload identity.
func collectorRevision() Revision {
	return composed(c2, map[string]map[string]any{"telemetry": {"backend": "invoices", "auth": map[string]any{"mode": WorkloadIdentity}}})
}

func TestCollectorClaimCarriesTheSameServiceAccount(t *testing.T) {
	p := PlanProvision(ProvisionInput{Environment: "dev", Namespace: "payments-dev", Service: ServiceRef{Name: "checkout", Domain: "payments"}, To: collectorRevision(),
		Snapshot: &fleet.FleetSnapshot{GeneratedAt: now}})
	if len(p.Changes) != 1 {
		t.Fatalf("changes %+v", p.Changes)
	}
	sa := p.Changes[0].Filled[IdentityAccountPath]
	stack := AdmittedTrust(placeCheckout(memberUID), []string{"payments/checkout"}, "otlp", "dev", nil)
	if len(stack) != 1 || sa == "" || !strings.HasSuffix(stack[0].Subject, ":"+sa) {
		t.Fatalf("collector %q, stack %+v", sa, stack)
	}
	// header mode, or no use, writes none.
	rev := composed(c2, map[string]map[string]any{"telemetry": {"backend": "invoices", "auth": map[string]any{"mode": "header"}}})
	if p := PlanProvision(ProvisionInput{Environment: "dev", Service: ServiceRef{Name: "checkout"}, To: rev}); p.Changes[0].Filled[IdentityAccountPath] != "" {
		t.Fatalf("header mode: %+v", p.Changes[0].Filled)
	}
}

// TestAdmittedTrustNamespaceEnvironmentUsesHostIssuer: a namespace
// environment lives on the stack's own cluster, so a rule naming no cluster
// trusts the host's uid, whose issuer the operator lists as its own.
func TestAdmittedTrustNamespaceEnvironmentUsesHostIssuer(t *testing.T) {
	c := stackPlan(placeCheckout(), &fleet.FleetSnapshot{GeneratedAt: now}, "payments/checkout")
	if len(c.Trust) != 1 || c.Trust[0].Cluster != hostUID {
		t.Fatalf("got %+v", c.Trust)
	}
}

// envReport is the verified Ready report of environment env that produced
// the cluster uid.
func envReport(env, uid string) fleet.ProvisioningRecord {
	return fleet.ProvisioningRecord{Name: fleet.EnvironmentUse, Environment: env, Verified: true, Phase: string(evidence.PhaseReady),
		Outcome: string(evidence.Observed), ObservedAt: now, Cluster: &evidence.ProducedCluster{UID: uid, OIDCIssuer: "https://" + env + ".example.io"}}
}

// TestAdmittedTrustVclusterEnvironmentUsesItsOwnIssuer: a vcluster
// environment's report names the vcluster's own uid, so a rule naming no
// cluster trusts it beside the host, and a rule naming it trusts it alone.
func TestAdmittedTrustVclusterEnvironmentUsesItsOwnIssuer(t *testing.T) {
	snap := &fleet.FleetSnapshot{GeneratedAt: now, Provisioning: []fleet.ProvisioningRecord{envReport("dev", vclusterID)}}
	if got := KnownClusters(RenderPlace{Cluster: hostUID}, snap, nil); !reflect.DeepEqual(got, []string{hostUID, vclusterID}) {
		t.Fatalf("known %v", got)
	}
	if c := stackPlan(placeCheckout(vclusterID), snap, "payments/checkout"); len(c.Trust) != 1 || c.Trust[0].Cluster != vclusterID {
		t.Fatalf("got %+v", c.Trust)
	}
}

// TestAdmittedTrustClusterEnvironmentUsesItsIssuer: a cluster environment
// is a member the placement names by uid; an unverified or not-Ready report
// adds no cluster.
func TestAdmittedTrustClusterEnvironmentUsesItsIssuer(t *testing.T) {
	unverified := envReport("prod", moveUID)
	unverified.Verified = false
	snap := &fleet.FleetSnapshot{GeneratedAt: now, Provisioning: []fleet.ProvisioningRecord{envReport("dev", memberUID), unverified}}
	if got := KnownClusters(RenderPlace{}, snap, nil); !reflect.DeepEqual(got, []string{memberUID}) {
		t.Fatalf("known %v", got)
	}
	if c := stackPlan(placeCheckout(memberUID), snap, "payments/checkout"); len(c.Trust) != 1 || c.Trust[0].Cluster != memberUID {
		t.Fatalf("got %+v", c.Trust)
	}
}

// TestHandWrittenTrustIsReplaced: a consumer never writes the trust: the
// planner replaces it, and the intent renders the approved pairs.
func TestHandWrittenTrustIsReplaced(t *testing.T) {
	rev := trustStack("payments/checkout")
	lgtm := rev.Bundle.Contract.Configurations
	for i := range lgtm {
		if lgtm[i].Name == "lgtm" {
			ingest := maps.Clone(lgtm[i].Values["ingest"].(map[string]any))
			ingest["trust"] = []any{map[string]any{"cluster": moveUID, "subject": "system:serviceaccount:evil:sa", "tenant": "payments.checkout"}}
			lgtm[i].Values = maps.Clone(lgtm[i].Values)
			lgtm[i].Values["ingest"] = ingest
		}
	}
	plan := PlanProvision(ProvisionInput{Environment: "dev", Namespace: "obs", Service: ServiceRef{Name: "invoices"}, To: rev,
		Place: RenderPlace{Cluster: hostUID, Ingest: IngestPlace{Rules: placeCheckout(memberUID)}}})
	for i := range plan.Changes {
		plan.Changes[i].Cluster = "cid"
	}
	op := OperationObject{Metadata: ObjectMeta{Name: "op", Namespace: "obs"}, Spec: OperationSpec{Type: TypeProvision,
		Params: Params{PlanDigest: ProvisionPlanDigest(plan.Changes)}}, Status: OperationStatus{Plan: &Plan{Provision: &plan}}}
	intent, err := ProvisionIntentOf("cid", ServiceRef{Name: "invoices"}, op, rev, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range intent.Changes {
		if c.Configuration != "lgtm" {
			continue
		}
		want := []any{map[string]any{"cluster": memberUID, "subject": trustSubject("payments-dev", "dev"), "tenant": "payments.checkout"}}
		if got := c.Values["ingest"].(map[string]any)["trust"]; !reflect.DeepEqual(got, want) {
			t.Fatalf("trust %v, want %v", got, want)
		}
		return
	}
	t.Fatal("no lgtm change")
}

func TestWithTrustLeavesValuesWithoutAllowList(t *testing.T) {
	values := map[string]any{"a": 1}
	if got := withTrust(values, []contract.InterfaceServe{{Name: "ui", Allow: contract.ServeAllowAny}}, nil); !reflect.DeepEqual(got, values) {
		t.Fatalf("got %v", got)
	}
	if got := withTrust(nil, []contract.InterfaceServe{{Name: "otlp", Allow: "allow"}}, nil); !reflect.DeepEqual(got, map[string]any{"trust": []any{}}) {
		t.Fatalf("got %v", got)
	}
}

// TestKnownClustersReadsTheReportsBesideTheSnapshot: a verified, Ready
// environment report the plan reads beside a snapshot that lacks it (the
// report the operator lists the cluster's issuer from) makes its cluster
// known; an unverified one does not.
func TestKnownClustersReadsTheReportsBesideTheSnapshot(t *testing.T) {
	unverified := fleet.RawProvisioning{Name: fleet.EnvironmentUse, Environment: "prod", Phase: string(evidence.PhaseReady),
		Cluster: &evidence.ProducedCluster{UID: moveUID}}
	reports := []fleet.RawProvisioning{{Name: fleet.EnvironmentUse, Environment: "dev", Verified: true, Phase: string(evidence.PhaseReady),
		Cluster: &evidence.ProducedCluster{UID: vclusterID}}, unverified}
	if got := KnownClusters(RenderPlace{Cluster: hostUID}, &fleet.FleetSnapshot{}, reports); !reflect.DeepEqual(got, []string{hostUID, vclusterID}) {
		t.Fatalf("known %v", got)
	}
}
