package app

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// usesSnapshot is a fleet where orders accepts pay ^1.0.0 (1.0.0 only, the
// other version is 2.0.0), billing accepts pay * and both reach pg, the
// offering pay and pay2 provide (billing uses both).
func usesSnapshot() *fleet.FleetSnapshot {
	pay, pay2 := fleet.NewServiceKeyDomain("reg.io/acme", "pay"), fleet.NewServiceKey("pay2")
	orders, billing := fleet.NewServiceKey("orders"), fleet.NewServiceKey("billing")
	dep := func(from, to fleet.ServiceKey, rng string) fleet.Relationship {
		return fleet.Relationship{FromService: from, ToService: to, Type: fleet.RelationshipDependency, Provenance: fleet.ProvenanceDeclared, Resolved: true, Compatibility: rng}
	}
	return &fleet.FleetSnapshot{Completeness: fleet.CompletenessComplete,
		Services: map[fleet.ServiceKey]*fleet.ServiceRecord{pay: {Key: pay, Name: "pay", Offering: "pg"}, pay2: {Key: pay2, Name: "pay2", Offering: "pg"},
			orders: {Key: orders, Name: "orders"}, billing: {Key: billing, Name: "billing"}},
		Revisions:     map[fleet.RevisionKey]*fleet.ContractRevision{"p1": {Key: "p1", ServiceKey: pay, Version: "1.0.0"}, "p2": {Key: "p2", ServiceKey: pay, Version: "2.0.0"}},
		Relationships: []fleet.Relationship{dep(orders, pay, "^1.0.0"), dep(billing, pay, "*"), dep(billing, pay2, "*")}}
}

func TestBlockUsesReadsTheCallersView(t *testing.T) {
	s := NewService(nil, nil)
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: usesSnapshot()}})
	names := func(uses []block.Use) []string {
		var out []string
		for _, u := range uses {
			out = append(out, u.Service)
		}
		return out
	}
	for _, tc := range []struct {
		kind block.Kind
		ref  block.Ref
		want []string
	}{
		{block.KindOffering, block.Ref{Repo: "reg.io/acme/pg"}, []string{"billing", "orders"}},
		{block.KindService, block.Ref{Repo: "reg.io/acme/pay"}, []string{"billing", "orders"}},
		{block.KindService, block.Ref{Repo: "reg.io/acme/pay", Version: "1.0.0"}, []string{"orders"}},
		{block.KindService, block.Ref{Repo: "reg.io/acme/pay", Version: "3.0.0"}, nil},
		{block.KindOffering, block.Ref{Repo: "reg.io/acme/none"}, nil},
	} {
		uses, err := s.blockUses(ctx, tc.kind, tc.ref)
		if err != nil || !slices.Equal(names(uses), tc.want) {
			t.Errorf("%s %s: %v %v", tc.kind, tc.ref, names(uses), err)
		}
	}
	partial := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: &fleet.FleetSnapshot{Completeness: fleet.CompletenessPartial}}})
	if _, err := s.blockUses(partial, block.KindOffering, block.Ref{Repo: "reg.io/acme/pg"}); err == nil || !strings.Contains(err.Error(), "read in part (partial)") {
		t.Fatal(err)
	}
	if _, err := s.blockUses(WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: &fleet.FleetSnapshot{}}}), block.KindOffering, block.Ref{}); err == nil ||
		!strings.Contains(err.Error(), "(unknown)") {
		t.Fatal(err)
	}
}

// TestBlockUsesCountsHiddenPlaces: in a restricted view the consumers the
// caller cannot see are counted, never named.
func TestBlockUsesCountsHiddenPlaces(t *testing.T) {
	snap := usesSnapshot()
	snap.Targets = map[fleet.TargetKey]*fleet.TargetRecord{}
	for key, ns := range map[fleet.ServiceKey]string{"orders": "secret", "billing": "shop", "pay2": "db", fleet.NewServiceKeyDomain("reg.io/acme", "pay"): "db"} {
		tk := fleet.TargetKey(ns + "/" + string(key))
		snap.Targets[tk] = &fleet.TargetRecord{Key: tk, ServiceKey: key, Kind: fleet.SourceKindKubernetes, Scope: ns, Cluster: "c1"}
		snap.Services[key].Targets = []fleet.TargetKey{tk}
	}
	q := fleet.NewQuery(snap).Restrict(func(_, ns string) bool { return ns != "secret" }, func(_, ns, _ string) bool { return ns != "secret" })
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: q.SnapshotForSerialization()}})
	uses, err := NewService(nil, nil).blockUses(ctx, block.KindService, block.Ref{Repo: "reg.io/acme/pay"})
	if err != nil {
		t.Fatal(err)
	}
	if len(uses) != 2 || uses[0] != (block.Use{Service: "billing"}) || uses[1] != (block.Use{Hidden: true}) {
		t.Fatalf("%+v", uses)
	}
	// A view read in part for another reason is unknown.
	snap = q.SnapshotForSerialization()
	snap.Limitations = append(snap.Limitations, fleet.Limitation{Code: "SOURCE_UNAVAILABLE", Message: "oci down"})
	ctx = WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: snap}})
	if _, err := NewService(nil, nil).blockUses(ctx, block.KindOffering, block.Ref{Repo: "reg.io/acme/pg"}); err == nil || !strings.Contains(err.Error(), "oci down") {
		t.Fatal(err)
	}
}

// TestBlockUsesReadsTheRegistryFleet: with no view the fleet the block's
// registry publishes is read, and a fleet that cannot be built is the
// error.
func TestBlockUsesReadsTheRegistryFleet(t *testing.T) {
	if _, err := NewService(nil, nil).blockUses(t.Context(), block.KindOffering, block.Ref{Repo: "reg.io/acme/pg"}); err == nil {
		t.Fatal("a fleet with no bundle store was read")
	}
	if _, err := NewService(nil, nil).blockUses(t.Context(), block.KindOffering, block.Ref{Repo: "reg.io/a@b/pg"}); err == nil || strings.Contains(err.Error(), "read in part") {
		t.Fatalf("a registry no fleet can discover: %v", err)
	}
}

// TestKernelRefusesDeletingAnOfferingInUse: the service's kernel reads the
// caller's view through blockUses.
func TestKernelRefusesDeletingAnOfferingInUse(t *testing.T) {
	ctx := WithBlockCaller(context.Background(), BlockCaller{Declare: DeclareRequest{Fleet: usesSnapshot()}})
	_, err := NewService(nil, nil).BlockKernel().PlanChange(ctx, block.Change{Kind: block.KindOffering, Name: "pg", Registry: "reg.io/acme", Action: block.ActionDelete})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.OfferingInUse || !strings.Contains(r.Message, "billing and orders") {
		t.Fatal(err)
	}
}

// TestBlockUsesCountsObservedCallers: a caller Pacto observed or inferred
// (no declared dependency, so no range) uses the service for a delete and
// for a retire of any version; one that declares a range is judged by it,
// a hidden or self edge counts nothing here,
// and a fleet that holds no such service is unknown.
func TestBlockUsesCountsObservedCallers(t *testing.T) {
	snap := usesSnapshot()
	pay, checkout, gone := fleet.NewServiceKeyDomain("reg.io/acme", "pay"), fleet.NewServiceKey("checkout"), fleet.NewServiceKey("gone")
	snap.Services[checkout] = &fleet.ServiceRecord{Key: checkout, Name: "checkout"}
	call := func(from fleet.ServiceKey, prov string) fleet.Relationship {
		return fleet.Relationship{FromService: from, ToService: pay, Type: fleet.RelationshipDependency, Provenance: prov}
	}
	hidden := call(checkout, fleet.ProvenanceObserved)
	hidden.Hidden = true
	snap.Relationships = append(snap.Relationships, call(checkout, fleet.ProvenanceObserved), call(pay, fleet.ProvenanceObserved), hidden,
		call(fleet.NewServiceKey("orders"), fleet.ProvenanceObserved))
	snap.InferredRelationships = []fleet.Relationship{call(gone, fleet.ProvenanceInferred)}
	snap.UncontractedCallers = []fleet.UncontractedCaller{{Caller: "k8s:shop/web", ToService: pay}, {Caller: "k8s:x/y", ToService: checkout}}
	s := NewService(nil, nil)
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: snap}})
	uses, err := s.blockUses(ctx, block.KindService, block.Ref{Repo: "reg.io/acme/pay", Version: "3.0.0"})
	var names []string
	for _, u := range uses {
		names = append(names, u.Service)
	}
	if err != nil || !slices.Equal(names, []string{"checkout", "gone", "k8s:shop/web"}) {
		t.Fatalf("%v %v", names, err)
	}
	// A caller that declares a range is judged by it, and named once.
	if uses, err := s.blockUses(ctx, block.KindService, block.Ref{Repo: "reg.io/acme/pay"}); err != nil || len(uses) != 5 {
		t.Fatalf("%+v %v", uses, err)
	}
	if _, err := s.blockUses(ctx, block.KindService, block.Ref{Repo: "reg.io/acme/nope"}); err == nil || !strings.Contains(err.Error(), "holds no service") {
		t.Fatal(err)
	}
}

// TestBlockUsesReadsGoldenPathOrigins (KB-S8-3): a golden path is used by
// every service whose service.origin names a revision of it, resolved or
// only by its reference, each with that revision, and the services the
// view hides are counted.
func TestBlockUsesReadsGoldenPathOrigins(t *testing.T) {
	path := fleet.NewServiceKeyDomain("reg.io/acme", "http-postgres")
	orders, billing, other := fleet.NewServiceKey("orders"), fleet.NewServiceKey("billing"), fleet.NewServiceKey("other")
	snap := &fleet.FleetSnapshot{Completeness: fleet.CompletenessComplete, Services: map[fleet.ServiceKey]*fleet.ServiceRecord{
		path:    {Key: path, Name: "http-postgres", Template: true, HiddenCreated: 1},
		orders:  {Key: orders, Name: "orders", Origin: &fleet.ServiceOrigin{Ref: "oci://reg.io/acme/http-postgres:1.0.0", GoldenPath: path}},
		billing: {Key: billing, Name: "billing", Origin: &fleet.ServiceOrigin{Ref: "oci://reg.io/acme/http-postgres:0.9.0", Reason: "no golden path revision"}},
		other:   {Key: other, Name: "other", Origin: &fleet.ServiceOrigin{Ref: "oci://reg.io/acme/worker:1.0.0"}},
	}}
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: snap}})
	uses, err := NewService(nil, nil).blockUses(ctx, block.KindGoldenPath, block.Ref{Repo: "reg.io/acme/http-postgres"})
	if err != nil || len(uses) != 3 || uses[0].Service != "billing" || uses[1].Service != "orders" || !uses[2].Hidden ||
		uses[0].Revision != "0.9.0" || uses[1].Revision != "1.0.0" {
		t.Fatalf("%+v %v", uses, err)
	}
	k := NewService(nil, nil).BlockKernel()
	_, err = k.PlanChange(ctx, block.Change{Kind: block.KindGoldenPath, Name: "http-postgres", Registry: "reg.io/acme", Action: block.ActionDelete})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.GoldenPathInUse || !strings.Contains(r.Message, "billing, orders and 1 place you cannot see") {
		t.Fatal(err)
	}
}

// TestOfferingInUseReadsPastCatalogAdapters: a starter catalog copied
// under the registry puts each adapter at adapters/<interface>/<adapter>,
// named <interface>-<adapter>. That is its own repository, never a gap,
// so deleting an offering a service consumes is refused naming it.
func TestOfferingInUseReadsPastCatalogAdapters(t *testing.T) {
	e := newIdxEnv(t)
	e.pushAt(t, "acme/postgresql", offeringYAML("postgresql", "1.0.0"), "")
	e.pushAt(t, "acme/adapters/postgresql/aws-rds", "pactoVersion: \"2.6\"\nservice:\n  name: postgresql-aws-rds\n  version: 1.0.0\n"+
		"  owner: {team: data}\n  implements:\n    ref: oci://"+e.prefix()+"/interfaces/postgresql:1.0.0\n    adapter: awsRds\n", "")
	e.pushAt(t, "acme/invoices", "pactoVersion: \"2.4\"\nservice:\n  name: invoices\n  version: 0.1.0\n  owner: {team: billing}\n"+
		"dependencies:\n  - {name: postgresql, ref: oci://"+e.prefix()+"/postgresql, required: true, compatibility: \"^1.0.0\"}\n", "")
	_, err := e.svc.BlockKernel().PlanChange(t.Context(), block.Change{Kind: block.KindOffering, Name: "postgresql", Registry: e.prefix(),
		Action: block.ActionDelete})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.OfferingInUse || !strings.Contains(r.Message, "in use by invoices") {
		t.Fatal(err)
	}
}

// TestBlockUsesCountsTheRoutesBehindAGateway: the routes that set a use
// of gateway (their offering's schema, read through fleet slots) to a
// gateway service are its uses, each naming its route; a service with no
// contract read routes nothing, and deleting the gateway is refused with
// the routes counted.
func TestBlockUsesCountsTheRoutesBehindAGateway(t *testing.T) {
	snap := routesFleet(t, `{"properties":{"gateway":{"type":"string","x-pacto-service":"gateway"}}}`)
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: snap}})
	uses, err := NewService(nil, nil).blockUses(ctx, block.KindService, block.Ref{Repo: "reg.io/acme/edge-gw"})
	if err != nil || !slices.Equal(uses, []block.Use{{Service: "shop", Place: "shop at route-a.gateway", Via: "route-a.gateway", Serves: "gateway"}, {Service: "shop", Place: "shop at route-b.gateway", Via: "route-b.gateway", Serves: "gateway"}}) {
		t.Fatalf("%+v %v", uses, err)
	}
	_, err = NewService(nil, nil).BlockKernel().PlanChange(ctx, block.Change{Kind: block.KindService, Name: "edge-gw", Registry: "reg.io/acme", Action: block.ActionDelete})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.VersionInUse || !strings.HasPrefix(r.Message, "The service edge-gw is in use: 2 configurations still use edge-gw (shop at route-a.gateway and shop at route-b.gateway)") {
		t.Fatal(err)
	}
}

// routesFleet holds the edge-gw gateway service, an http-route offering
// whose schema is schema ("" for none in its bundle), shop with routes
// route-a and route-b on edge-gw and db on another gateway, and blank,
// whose contract was not read.
func routesFleet(t *testing.T, schema string) *fleet.FleetSnapshot {
	t.Helper()
	const reg = "reg.io/acme"
	digest := func(name string) string { return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(name))) }
	rev := func(c *contract.Contract, files fstest.MapFS) fleet.RawRevision {
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, FS: files}, Domain: reg,
			RequestedRef: "oci://" + reg + "/" + c.Service.Name + ":" + c.Service.Version, Digest: digest(c.Service.Name)}
	}
	files := fstest.MapFS{}
	if schema != "" {
		files["s.json"] = &fstest.MapFile{Data: []byte(schema)}
	}
	route := func(name, gw string) contract.Configuration {
		return contract.Configuration{Name: name, Ref: "oci://" + reg + "/http-route@" + digest("http-route"), Values: map[string]any{"gateway": gw}}
	}
	revs := []fleet.RawRevision{
		rev(&contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "http-route", Version: "1.0.0", Offering: "http-route"},
			Configurations: []contract.Configuration{{Name: "provisioning", Schema: "s.json"}}}, files),
		rev(&contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "edge-gw", Version: "1.0.0"}}, nil),
		rev(&contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "shop", Version: "1.0.0"},
			Configurations: []contract.Configuration{route("route-a", "edge-gw"), route("route-b", "edge-gw"), route("db", "other")}}, nil),
	}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{}, fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: revs}))
	if err != nil {
		t.Fatal(err)
	}
	blank := fleet.NewServiceKey("blank")
	snap.Services[blank] = &fleet.ServiceRecord{Key: blank, Name: "blank", Revisions: []fleet.RevisionKey{"b1"}}
	snap.Revisions["b1"] = &fleet.ContractRevision{Key: "b1", ServiceKey: blank, Version: "1.0.0"}
	return snap
}

// TestBlockInUseNamesUsersWithEnvironmentAndCluster: deleting
// obs-platform, which collectors' backends name, is refused naming each
// with its business domain, environment and cluster.
func TestBlockInUseNamesUsersWithEnvironmentAndCluster(t *testing.T) {
	const reg = "reg.io/acme"
	digest := func(name string) string { return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(name))) }
	rev := func(c *contract.Contract, files fstest.MapFS) fleet.RawRevision {
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, FS: files}, Domain: reg,
			RequestedRef: "oci://" + reg + "/" + c.Service.Name + ":" + c.Service.Version, Digest: digest(c.Service.Name)}
	}
	collector := func(name, value string) contract.Configuration {
		return contract.Configuration{Name: name, Ref: "oci://" + reg + "/collector@" + digest("collector"), Values: map[string]any{"backend": value}}
	}
	svc := func(name string, cfgs ...contract.Configuration) *contract.Contract {
		return &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: name, Version: "1.0.0", Domain: "payments"}, Configurations: cfgs}
	}
	target := func(name, cluster, clusterName, env string) fleet.RawTarget {
		t := fleet.RawTarget{Scope: "payments", Kind: "deployment", Name: name, Service: name, Domain: reg, Digest: digest(name), Compliance: fleet.StatusCompliant}
		if env != "" {
			t.Labels = map[string]string{fleet.TargetEnvironmentLabel: env}
		}
		if cluster != "" {
			t.Cluster = &fleet.Cluster{ID: cluster, Name: clusterName, NameSource: fleet.ClusterNameFromContext}
		}
		return t
	}
	revs := []fleet.RawRevision{
		rev(&contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "collector", Version: "1.0.0", Offering: "collector"},
			Configurations: []contract.Configuration{{Name: "provisioning", Schema: "s.json"}}}, fstest.MapFS{"s.json": {Data: []byte(`{"properties":{"backend":{"type":"string","x-pacto-service":"otlp"}}}`)}}),
		rev(svc("obs-platform"), nil),
		rev(svc("checkout", collector("telemetry", "obs-platform@ops")), nil),
		rev(svc("billing", collector("telemetry", "obs-platform")), nil),
		rev(svc("ledger", collector("telemetry", "obs-platform")), nil),
		rev(svc("audit", collector("telemetry", "obs-platform")), nil),
	}
	build := func(targets ...fleet.RawTarget) *fleet.FleetSnapshot {
		snap, err := fleet.Build(t.Context(), fleet.BuildOptions{}, fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: revs}),
			fleet.NewMemorySource("k8s", fleet.SourceKindKubernetes, &fleet.Collection{Targets: targets}))
		if err != nil {
			t.Fatal(err)
		}
		return snap
	}
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: build(target("checkout", "uid-b", "B", "dev"))}})
	_, err := NewService(nil, nil).BlockKernel().PlanChange(ctx, block.Change{Kind: block.KindService, Name: "obs-platform", Registry: reg, Action: block.ActionDelete})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.VersionInUse || !strings.Contains(r.Message, "4 configurations still use obs-platform") || !strings.Contains(r.Message, "payments/checkout (dev, cluster B)") {
		t.Fatal(err)
	}
}

// TestBlockRunsReadsTheTargets: where a service runs is the environments
// its targets in the caller's view report, each once and sorted; a view
// that cannot be read says nothing.
func TestBlockRunsReadsTheTargets(t *testing.T) {
	snap := &fleet.FleetSnapshot{Targets: map[fleet.TargetKey]*fleet.TargetRecord{
		"a": {Service: "pay", Environment: "prod"}, "b": {Service: "pay", Environment: "dev"}, "c": {Service: "pay", Environment: "prod"},
		"d": {Service: "pay"}, "e": {Service: "orders", Environment: "test"}}}
	s := NewService(nil, nil)
	if got := s.blockRuns(WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: snap}}), "reg.io/acme/pay"); !slices.Equal(got, []string{"dev", "prod"}) {
		t.Fatalf("pay runs in %v", got)
	}
	if got := s.blockRuns(t.Context(), "reg.io/a@b/pay"); got != nil {
		t.Fatalf("an unread view: %v", got)
	}
}

// TestBlockSignedHeadReadsTheVerifiedRevision (SEC-C2-SUPPLY-03): the head
// a use pins is the newest signature-verified revision of the service in
// the caller's view; a view that cannot be read judges nothing.
func TestBlockSignedHeadReadsTheVerifiedRevision(t *testing.T) {
	c := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "pay", Version: "1.0.0"}}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{}, fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{
		{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Domain: "reg.io/acme", RequestedRef: "oci://reg.io/acme/pay:1.0.0", Digest: "sha256:p"}}}))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range snap.Revisions {
		r.Provenance = &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureVerified}}
	}
	s := NewService(nil, nil)
	if d, judged := s.blockSignedHead(WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: snap}}), "reg.io/acme/pay"); d != "sha256:p" || !judged {
		t.Fatalf("signed head = %q %v, want the verified revision", d, judged)
	}
	if d, judged := s.blockSignedHead(t.Context(), "reg.io/a@b/pay"); d != "" || judged {
		t.Fatalf("an unread view = %q %v", d, judged)
	}
}

// TestLadderUsesOfAFleetReadInPart: who follows a ladder over a fleet read
// in part is the error, never the followers read.
func TestLadderUsesOfAFleetReadInPart(t *testing.T) {
	ctx := WithBlockCaller(t.Context(), BlockCaller{Map: &block.PlatformMap{Ladders: []block.MapLadder{{Name: "data"}}},
		Declare: DeclareRequest{Fleet: &fleet.FleetSnapshot{Completeness: fleet.CompletenessPartial}}})
	if _, err := NewService(nil, nil).blockUses(ctx, block.KindLadder, block.Ref{Repo: "reg.io/acme/data"}); err == nil || !strings.Contains(err.Error(), "read in part") {
		t.Fatal(err)
	}
}

// TestLadderUsesAskedForANextMap: asked for the map a ladder plan proposes,
// a ladder's uses are only the followers next takes off it; a next that
// keeps the ladder takes none.
func TestLadderUsesAskedForANextMap(t *testing.T) {
	m := &block.PlatformMap{Ladders: []block.MapLadder{{Name: "data"}}}
	ctx := withLadderNext(WithBlockCaller(t.Context(), BlockCaller{Map: m,
		Declare: DeclareRequest{Fleet: &fleet.FleetSnapshot{Completeness: fleet.CompletenessComplete}}}), m)
	uses, err := NewService(nil, nil).blockUses(ctx, block.KindLadder, block.Ref{Repo: "reg.io/acme/data"})
	if err != nil || len(uses) != 0 {
		t.Fatal(uses, err)
	}
}
