package fleet

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// collectorSchema is an offering core whose backend uses otlp.
const collectorSchema = `{"type":"object","properties":{"backend":{"type":"string","x-pacto-service":"otlp"}}}`

// usesFleet holds the telemetry-store interface (serving otlp), the
// collector offering, obs-platform (one configuration of the interface),
// checkout (a collector whose backend is backend) and its target in
// cluster B in dev, and edge-gw, a target of which runs in cluster A.
func usesFleet(t *testing.T, backend string) *FleetSnapshot {
	t.Helper()
	iface := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "telemetry-store", Version: "1.0.0"},
		Interface: &contract.CanonicalInterface{Family: "telemetry", Serves: []contract.InterfaceServe{{Name: "otlp", Protocol: "grpc", Port: 4317, Allow: contract.ServeAllowAny}}}}
	collector := svc24("collector", "1.0.0", "collector")
	collector.Configurations = []contract.Configuration{{Name: "provisioning", Schema: "s.json", Required: true}}
	obs := svc24("obs-platform", "1.0.0", "")
	obs.Configurations = []contract.Configuration{{Name: "stack", Ref: "oci://" + acme + "/telemetry-store@" + testDigest(acme, "telemetry-store", "1.0.0"), Required: true}}
	checkout := svc24("checkout", "1.0.0", "")
	checkout.Configurations = []contract.Configuration{
		{Name: "telemetry", Ref: "oci://" + acme + "/collector@" + testDigest(acme, "collector", "1.0.0"), Required: true, Values: map[string]any{"backend": backend}},
		{Name: "unset", Ref: "oci://" + acme + "/collector@" + testDigest(acme, "collector", "1.0.0"), Values: map[string]any{"other": 1}},
	}
	target := func(name, cluster string) RawTarget {
		return RawTarget{Scope: "payments", Kind: SourceKindKubernetes, Name: name, Service: name, Domain: acme, Digest: testDigest(acme, name, "1.0.0"),
			Compliance: StatusCompliant, EvidenceAt: new(fixedNow()), Labels: map[string]string{TargetEnvironmentLabel: "dev"}, Cluster: clusterOf(cluster, cluster, ClusterNameFromContext)}
	}
	return buildProviders(t,
		NewMemorySource("oci", "oci", &Collection{Revisions: []RawRevision{
			ociRev(acme, iface, nil), ociRev(acme, collector, fstest.MapFS{"s.json": {Data: []byte(collectorSchema)}}), ociRev(acme, obs, nil), ociRev(acme, checkout, nil),
		}}),
		NewMemorySource("k8s", SourceKindKubernetes, &Collection{Targets: []RawTarget{target("checkout", "B"), target("obs-platform", "A")}}))
}

// serviceRefs are the service references snap holds.
func serviceRefs(snap *FleetSnapshot) []Relationship {
	var out []Relationship
	for _, r := range snap.Relationships {
		if r.Type == RelationshipServiceRef {
			out = append(out, r)
		}
	}
	return out
}

func TestBuildAddsServiceReferenceEdgePerUse(t *testing.T) {
	snap := usesFleet(t, "obs-platform@ops")
	refs := serviceRefs(snap)
	if len(refs) != 1 || refs[0].Via != "telemetry.backend" || refs[0].ToService != NewServiceKeyDomain(acme, "obs-platform") || !refs[0].Resolved ||
		refs[0].Cluster != "B" || refs[0].FromService != NewServiceKeyDomain(acme, "checkout") {
		t.Fatalf("%+v", refs)
	}
	if deps := snap.reverseDeps[NewServiceKeyDomain(acme, "obs-platform")]; len(deps) != 1 {
		t.Fatalf("dependents %v", deps)
	}
	serves, cfg, unread := UsedName(snap, refs[0])
	if serves != "otlp" || cfg != "" || unread != "" {
		t.Fatalf("used %q %q %q", serves, cfg, unread)
	}
}

// TestServiceReferenceUnresolvedOrUnread: a use naming a service the
// fleet does not hold is unresolved; a value that does not parse makes no
// edge.
func TestServiceReferenceUnresolvedOrUnread(t *testing.T) {
	if refs := serviceRefs(usesFleet(t, "nowhere")); len(refs) != 1 || refs[0].Resolved || refs[0].Reason != "the fleet holds no service nowhere in "+acme {
		t.Errorf("nowhere: %+v", refs)
	}
	if refs := serviceRefs(usesFleet(t, "obs@1.0.0")); len(refs) != 0 {
		t.Errorf("a version: %+v", refs)
	}
}

func TestServiceReferenceIsAConsumesEdge(t *testing.T) {
	rel := Relationship{Type: RelationshipServiceRef, Provenance: ProvenanceDeclared, Resolved: true}
	if !ConsumesEdge(rel) {
		t.Fatal("a resolved declared service reference consumes nothing")
	}
	rel.Resolved = false
	if ConsumesEdge(rel) {
		t.Fatal("an unresolved service reference consumes")
	}
}

// TestServesAndUsedName: what a contract serves comes from the interface
// its configurations resolve to, directly or through an offering; a use
// that cannot be read says why.
func TestServesAndUsedName(t *testing.T) {
	snap := usesFleet(t, "obs-platform/stack")
	ref := serviceRefs(snap)[0]
	if serves, cfg, _ := UsedName(snap, ref); serves != "otlp" || cfg != "stack" {
		t.Fatalf("%q %q", serves, cfg)
	}
	obs := NewestRevision(snap, snap.Services[NewServiceKeyDomain(acme, "obs-platform")], func(*ContractRevision) bool { return true })
	if got := Serves(snap, obs.Contract); len(got["otlp"]) != 1 || got["otlp"][0] != "stack" {
		t.Fatalf("serves %v", got)
	}
	offering := svc24("store", "1.0.0", "store")
	offering.Service.Implements = &contract.Implements{Ref: "oci://" + acme + "/telemetry-store@" + testDigest(acme, "telemetry-store", "1.0.0")}
	snap2, err := Build(context.Background(), BuildOptions{Now: fixedNow}, NewMemorySource("oci", "oci", &Collection{Revisions: []RawRevision{
		ociRev(acme, &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "telemetry-store", Version: "1.0.0"},
			Interface: &contract.CanonicalInterface{Serves: []contract.InterfaceServe{{Name: "otlp"}}}}, nil), ociRev(acme, offering, nil)}}))
	if err != nil {
		t.Fatal(err)
	}
	c := &contract.Contract{Configurations: []contract.Configuration{
		{Name: "via-offering", Ref: "oci://" + acme + "/store@" + testDigest(acme, "store", "1.0.0")}, {Name: "local", Schema: "x.json"},
	}}
	if got := Serves(snap2, c); len(got["otlp"]) != 1 || got["otlp"][0] != "via-offering" {
		t.Fatalf("through an offering: %v", got)
	}
	for name, rel := range map[string]Relationship{
		"no revision": {FromRevision: "nope", Via: "telemetry.backend"},
		"no slot":     {FromRevision: ref.FromRevision, Via: "telemetry.other"},
		"no config":   {FromRevision: ref.FromRevision, Via: "gone.backend"},
	} {
		if _, _, unread := UsedName(snap, rel); unread == "" {
			t.Errorf("%s read", name)
		}
	}
}

// TestConsumerClusterPrefersTheRevision: the cluster of a target running
// the revision wins over another target's; none is "".
func TestConsumerClusterPrefersTheRevision(t *testing.T) {
	snap := &FleetSnapshot{
		Services: map[ServiceKey]*ServiceRecord{"a": {Targets: []TargetKey{"t1", "t2", "t3", "t4"}}, "b": {}},
		Targets:  map[TargetKey]*TargetRecord{"t1": {}, "t2": {Cluster: "other", ContractRevision: "r0"}, "t3": {Cluster: "mine", ContractRevision: "r1"}},
	}
	if got := consumerCluster(snap, "a", "r1"); got != "mine" {
		t.Errorf("revision: %q", got)
	}
	if got := consumerCluster(snap, "a", "r9"); got != "other" {
		t.Errorf("any: %q", got)
	}
	if got := consumerCluster(snap, "b", "r1"); got != "" {
		t.Errorf("none: %q", got)
	}
}
