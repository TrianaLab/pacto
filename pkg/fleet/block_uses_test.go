package fleet

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
)

// usesSnap is a fleet where orders accepts pay ^1.0.0 (1.0.0 only, the
// other version is 2.0.0), billing accepts pay * and both reach pg, the
// offering pay and pay2 provide (billing uses both).
func usesSnap() *FleetSnapshot {
	pay, pay2 := NewServiceKeyDomain("reg.io/acme", "pay"), NewServiceKey("pay2")
	orders, billing := NewServiceKey("orders"), NewServiceKey("billing")
	dep := func(from, to ServiceKey, rng string) Relationship {
		return Relationship{FromService: from, ToService: to, Type: RelationshipDependency, Provenance: ProvenanceDeclared, Resolved: true, Compatibility: rng}
	}
	return &FleetSnapshot{Completeness: CompletenessComplete,
		Services: map[ServiceKey]*ServiceRecord{pay: {Key: pay, Name: "pay", Offering: "pg"}, pay2: {Key: pay2, Name: "pay2", Offering: "pg"},
			orders: {Key: orders, Name: "orders"}, billing: {Key: billing, Name: "billing"}},
		Revisions:     map[RevisionKey]*ContractRevision{"p1": {Key: "p1", ServiceKey: pay, Version: "1.0.0"}, "p2": {Key: "p2", ServiceKey: pay, Version: "2.0.0"}},
		Relationships: []Relationship{dep(orders, pay, "^1.0.0"), dep(billing, pay, "*"), dep(billing, pay2, "*")}}
}

func useNames(uses []block.Use) []string {
	var out []string
	for _, u := range uses {
		out = append(out, u.Service)
	}
	return out
}

// TestBlockUsesByKind: an offering's and a service's consumers, a retire
// judged by each range, and a fleet read in part is unknown.
func TestBlockUsesByKind(t *testing.T) {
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
		uses, err := BlockUses(usesSnap(), tc.kind, tc.ref)
		if err != nil || !slices.Equal(useNames(uses), tc.want) {
			t.Errorf("%s %s: %v %v", tc.kind, tc.ref, useNames(uses), err)
		}
	}
	if _, err := BlockUses(&FleetSnapshot{Completeness: CompletenessPartial}, block.KindOffering, block.Ref{Repo: "reg.io/acme/pg"}); err == nil ||
		!strings.Contains(err.Error(), "read in part (partial)") {
		t.Fatal(err)
	}
	if _, err := BlockUses(usesSnap(), block.KindService, block.Ref{Repo: "reg.io/acme/nope"}); err == nil || !strings.Contains(err.Error(), "holds no service") {
		t.Fatal(err)
	}
}

// TestBlockUsesCountsHiddenAndObserved: a caller Pacto observed or inferred
// counts, one that declares a range is judged by it and named once, a
// hidden or self edge counts nothing and a consumer the view hides is
// counted, never named.
func TestBlockUsesCountsHiddenAndObserved(t *testing.T) {
	snap := usesSnap()
	pay, checkout, gone := NewServiceKeyDomain("reg.io/acme", "pay"), NewServiceKey("checkout"), NewServiceKey("gone")
	snap.Services[checkout] = &ServiceRecord{Key: checkout, Name: "checkout"}
	call := func(from ServiceKey, prov string) Relationship {
		return Relationship{FromService: from, ToService: pay, Type: RelationshipDependency, Provenance: prov}
	}
	hidden := call(checkout, ProvenanceObserved)
	hidden.Hidden = true
	snap.Relationships = append(snap.Relationships, call(checkout, ProvenanceObserved), call(pay, ProvenanceObserved), hidden,
		call(NewServiceKey("orders"), ProvenanceObserved))
	snap.InferredRelationships = []Relationship{call(gone, ProvenanceInferred)}
	snap.UncontractedCallers = []UncontractedCaller{{Caller: "k8s:shop/web", ToService: pay}, {Caller: "k8s:x/y", ToService: checkout},
		{Caller: "k8s:a/b", Entity: checkout, ToService: pay}, {Caller: K8sCaller("c1", "shop", "Deployment", "api"), ToService: pay}}
	uses, err := BlockUses(snap, block.KindService, block.Ref{Repo: "reg.io/acme/pay", Version: "3.0.0"})
	if err != nil || !slices.Equal(useNames(uses), []string{"api (Deployment in shop)", "checkout", "gone", "k8s:shop/web"}) {
		t.Fatalf("%v %v", useNames(uses), err)
	}
	if uses, err := BlockUses(snap, block.KindService, block.Ref{Repo: "reg.io/acme/pay"}); err != nil || len(uses) != 6 {
		t.Fatalf("%+v %v", uses, err)
	}

	snap = usesSnap()
	snap.Targets = map[TargetKey]*TargetRecord{}
	for key, ns := range map[ServiceKey]string{"orders": "secret", "billing": "shop", "pay2": "db", pay: "db"} {
		tk := TargetKey(ns + "/" + string(key))
		snap.Targets[tk] = &TargetRecord{Key: tk, ServiceKey: key, Kind: SourceKindKubernetes, Scope: ns, Cluster: "c1"}
		snap.Services[key].Targets = []TargetKey{tk}
	}
	view := NewQuery(snap).Restrict(func(_, ns string) bool { return ns != "secret" }, func(_, ns, _ string) bool { return ns != "secret" }).SnapshotForSerialization()
	uses, err = BlockUses(view, block.KindService, block.Ref{Repo: "reg.io/acme/pay"})
	if err != nil || len(uses) != 2 || uses[0] != (block.Use{Service: "billing"}) || uses[1] != (block.Use{Hidden: true}) {
		t.Fatalf("%+v %v", uses, err)
	}
	view.Limitations = append(view.Limitations, Limitation{Code: LimitationSourceUnavailable, Message: "oci down"})
	if _, err := BlockUses(view, block.KindOffering, block.Ref{Repo: "reg.io/acme/pg"}); err == nil || !strings.Contains(err.Error(), "oci down") {
		t.Fatal(err)
	}
}

// TestBlockUsesReadsGoldenPathOrigins: a golden path is used by every
// service whose service.origin names a revision of it, resolved or only by
// its reference, and the services the view hides are counted.
func TestBlockUsesReadsGoldenPathOrigins(t *testing.T) {
	path := NewServiceKeyDomain("reg.io/acme", "http-postgres")
	orders, billing, other, tmpl := NewServiceKey("orders"), NewServiceKey("billing"), NewServiceKey("other"), NewServiceKey("tmpl")
	snap := &FleetSnapshot{Completeness: CompletenessComplete, Services: map[ServiceKey]*ServiceRecord{
		path:    {Key: path, Name: "http-postgres", Template: true, HiddenCreated: 1},
		orders:  {Key: orders, Name: "orders", Origin: &ServiceOrigin{Ref: "oci://reg.io/acme/http-postgres:1.0.0", GoldenPath: path}},
		billing: {Key: billing, Name: "billing", Origin: &ServiceOrigin{Ref: "oci://reg.io/acme/http-postgres:0.9.0"}},
		other:   {Key: other, Name: "other", Origin: &ServiceOrigin{Ref: "oci://reg.io/acme/worker:1.0.0"}},
		tmpl:    {Key: tmpl, Name: "tmpl", Template: true, Origin: &ServiceOrigin{GoldenPath: path}},
	}}
	uses, err := BlockUses(snap, block.KindGoldenPath, block.Ref{Repo: "reg.io/acme/http-postgres"})
	if err != nil || len(uses) != 3 || uses[0] != (block.Use{Service: "billing", Revision: "0.9.0"}) ||
		uses[1] != (block.Use{Service: "orders", Revision: "1.0.0"}) || !uses[2].Hidden {
		t.Fatalf("%+v %v", uses, err)
	}
	if uses, _ := BlockUses(snap, block.KindGoldenPath, block.Ref{Repo: "reg.io/acme/none"}); len(uses) != 0 {
		t.Fatalf("%+v", uses)
	}
}

// TestBlockUsesReadsImportedCatalogs: a catalog is used by each block
// imported from it that something uses; an unused or unrelated block is not.
func TestBlockUsesReadsImportedCatalogs(t *testing.T) {
	snap := usesSnap()
	imported := func(catalog string) *BundleProvenance {
		return &BundleProvenance{Import: &BlockImport{Catalog: catalog}}
	}
	pay, pay2, orders := NewServiceKeyDomain("reg.io/acme", "pay"), NewServiceKey("pay2"), NewServiceKey("orders")
	c := &contract.Contract{}
	snap.Revisions = map[RevisionKey]*ContractRevision{
		"p1": {Key: "p1", ServiceKey: pay, Version: "1.0.0", Contract: c, Provenance: imported("starter")},
		"q1": {Key: "q1", ServiceKey: pay2, Version: "1.0.0", Contract: c, Provenance: imported("other")},
		"o1": {Key: "o1", ServiceKey: orders, Version: "1.0.0", Contract: c, Provenance: imported("starter")},
		"b1": {Key: "b1", ServiceKey: NewServiceKey("billing"), Version: "1.0.0", Contract: c},
	}
	for k, r := range snap.Revisions {
		snap.Services[r.ServiceKey].Revisions = append(snap.Services[r.ServiceKey].Revisions, k)
	}
	uses, err := BlockUses(snap, block.KindCatalog, block.Ref{Repo: "reg.io/acme/starter"})
	if err != nil || !slices.Equal(useNames(uses), []string{"pay"}) {
		t.Fatalf("%+v %v", uses, err)
	}
}

// usesOfferingFleet is postgresql (offering postgresql) consumed by orders,
// billing and reports through a configuration reference, each consumer
// declaring the environments declared names, with provisioning reports for
// orders in staging and production and billing in production, plus extra.
func usesOfferingFleet(t *testing.T, declared map[string][]string, extra ...func(report func(consumer, env string) RawProvisioning) RawProvisioning) *FleetSnapshot {
	t.Helper()
	const acme = "ghcr.io/acme"
	digest := func(name string) string { return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(name))) }
	rev := func(c *contract.Contract) RawRevision {
		return RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Domain: acme,
			RequestedRef: "oci://" + acme + "/" + c.Service.Name + ":" + c.Service.Version, Digest: digest(c.Service.Name)}
	}
	revs := []RawRevision{rev(&contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "postgresql", Version: "16.1.0", Offering: "postgresql"},
		Configurations: []contract.Configuration{{Name: "db", Schema: "s.json"}}})}
	for _, name := range []string{"orders", "billing", "reports"} {
		c := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: name, Version: "1.0.0"},
			Configurations: []contract.Configuration{{Name: "db", Ref: "oci://" + acme + "/postgresql@" + digest("postgresql")}}}
		for _, env := range declared[name] {
			c.Environments = append(c.Environments, contract.Environment{Name: env})
		}
		revs = append(revs, rev(c))
	}
	at := time.Now().Add(-time.Minute)
	report := func(consumer, env string) RawProvisioning {
		return RawProvisioning{Service: consumer, Domain: acme, Digest: digest(consumer), Kind: "configuration", Name: "db", Environment: env,
			Provider: "crossplane", ExternalRef: "PostgreSQL " + consumer + "/db-" + env, Phase: "Ready", Outcome: "Observed",
			Producer: "adapter", ProducerKeyID: "k1", ObservedAt: at, AcceptedAt: &at, Verified: true}
	}
	reports := []RawProvisioning{report("orders", "staging"), report("orders", "production"), report("billing", "production")}
	for _, e := range extra {
		reports = append(reports, e(report))
	}
	snap, err := Build(t.Context(), BuildOptions{}, NewMemorySource("oci", "oci", &Collection{Revisions: revs}),
		NewMemorySource("evidence", "evidence-http", &Collection{Provisioning: reports}))
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// TestBlockUsesPerEnvironment: an offering's uses name each environment a
// consumer's provisioning reads in and "" (anywhere) for one that declares
// none; reports that disagree make the uses partial, each still answered.
func TestBlockUsesPerEnvironment(t *testing.T) {
	ref := block.Ref{Repo: "ghcr.io/acme/postgresql", Version: "16.1.0"}
	uses, err := BlockUses(usesOfferingFleet(t, nil), block.KindOffering, ref)
	want := []block.Use{{Service: "billing"}, {Service: "billing", Environment: "production"}, {Service: "orders"},
		{Service: "orders", Environment: "production"}, {Service: "orders", Environment: "staging"}, {Service: "reports"}}
	if err != nil || !slices.Equal(uses, want) {
		t.Fatalf("undeclared environments: %+v %v", uses, err)
	}
	uses, err = BlockUses(usesOfferingFleet(t, map[string][]string{"orders": {"staging", "production"}, "billing": {"production"}, "reports": {"dev"}}), block.KindOffering, ref)
	want = []block.Use{{Service: "billing", Environment: "production"}, {Service: "orders", Environment: "production"},
		{Service: "orders", Environment: "staging"}, {Service: "reports", Environment: "dev"}}
	if err != nil || !slices.Equal(uses, want) {
		t.Fatalf("declared environments: %+v %v", uses, err)
	}
	snap := usesOfferingFleet(t, nil, func(report func(consumer, env string) RawProvisioning) RawProvisioning {
		r := report("billing", "production")
		r.Phase, r.Producer = "Failed", "other"
		return r
	})
	_, err = BlockUses(snap, block.KindOffering, ref)
	var pu *block.PartialUses
	if !errors.As(err, &pu) || len(pu.Uses) == 0 {
		t.Fatalf("in use: %v", err)
	}
}

// TestFleetReadGaps: a read gap is the first limitation that makes the
// fleet partial, a hidden consumer (and, for an environment, an owner
// claim) never one, and the completeness when nothing says why.
func TestFleetReadGaps(t *testing.T) {
	down := []SourceState{{ID: "registry", Status: SourceUnavailable}}
	superseded := Limitation{Code: LimitationContributionSuperseded, Source: "fleet", Message: "superseded"}
	lost := Limitation{Code: LimitationSourceUnavailable, Source: "registry", Message: "registry down"}
	owner := Limitation{Code: LimitationOwnerDeclarationUnverified, Source: "fleet", Message: "owner unchecked"}
	hidden := Limitation{Code: LimitationHiddenByPermissions, Message: "hidden"}
	for name, c := range map[string]struct {
		snap      FleetSnapshot
		read, env string
	}{
		"complete":    {FleetSnapshot{Completeness: CompletenessComplete, Limitations: []Limitation{superseded}}, "", ""},
		"source":      {FleetSnapshot{Completeness: CompletenessPartial, Sources: down, Limitations: []Limitation{superseded, lost}}, "registry down", "registry down"},
		"owner":       {FleetSnapshot{Completeness: CompletenessPartial, Limitations: []Limitation{superseded, owner}}, "", ""},
		"hidden":      {FleetSnapshot{Completeness: CompletenessPartial, Limitations: []Limitation{hidden, superseded}}, "", ""},
		"unexplained": {FleetSnapshot{Completeness: CompletenessPartial, Limitations: []Limitation{superseded}}, "partial", "partial"},
		"unset":       {FleetSnapshot{}, "unknown", "unknown"},
	} {
		if got, env := ReadGap(&c.snap), EnvironmentGap(&c.snap); got != c.read || env != c.env {
			t.Errorf("%s: read %q environment %q, want %q %q", name, got, env, c.read, c.env)
		}
	}
	if !DeclaresNoEnvironment(&FleetSnapshot{}, "ghost") {
		t.Fatal("an unread service may run anywhere")
	}
}

// TestBlockUsesCountsTheRoutesBehindAGateway: the routes that set a use
// of gateway (their offering's schema, read through fleet slots) to a
// gateway service are its uses, each naming its route; a service with no
// contract read routes nothing.
func TestBlockUsesCountsTheRoutesBehindAGateway(t *testing.T) {
	snap := routesFleet(t, `{"properties":{"gateway":{"type":"string","x-pacto-service":"gateway"}}}`)
	uses, err := BlockUses(snap, block.KindService, block.Ref{Repo: "reg.io/acme/edge-gw"})
	if err != nil || !slices.Equal(uses, []block.Use{{Service: "shop", Place: "shop at route-a.gateway", Via: "route-a.gateway", Serves: "gateway"}, {Service: "shop", Place: "shop at route-b.gateway", Via: "route-b.gateway", Serves: "gateway"}}) {
		t.Fatalf("%+v %v", uses, err)
	}
}

// TestServiceRefUsesUnreadSlotsArePartial: a configuration whose offering
// schema does not read, and that sets the gateway's name, leaves whether
// it routes unknown; one that does not set it changes nothing.
func TestServiceRefUsesUnreadSlotsArePartial(t *testing.T) {
	snap := routesFleet(t, "")
	if uses, why := serviceRefUses(NewQuery(snap), NewServiceKeyDomain("reg.io/acme", "edge-gw")); len(uses) != 0 || !strings.Contains(why, "shop route-a") || strings.Contains(why, "shop db") {
		t.Fatalf("%+v %q", uses, why)
	}
	if uses, why := serviceRefUses(NewQuery(snap), NewServiceKeyDomain("reg.io/acme", "nowhere")); len(uses) != 0 || why != "" {
		t.Fatalf("%+v %q", uses, why)
	}
	for v, want := range map[string]bool{"edge-gw": true, "edge-gw@ops": true, "edge-gw/gateway": true, "edge-gwx": false, "x": false} {
		if setsAnywhere(map[string]any{"a": []any{map[string]any{"b": v}}}, "edge-gw") != want || setsAnywhere([]any{3}, "edge-gw") {
			t.Errorf("%s", v)
		}
	}
}

// routesFleet holds the edge-gw gateway service, an http-route offering
// whose schema is schema ("" for none in its bundle), shop with routes
// route-a and route-b on edge-gw and db on another gateway, and blank,
// whose contract was not read.
func routesFleet(t *testing.T, schema string) *FleetSnapshot {
	t.Helper()
	const reg = "reg.io/acme"
	digest := func(name string) string { return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(name))) }
	rev := func(c *contract.Contract, files fstest.MapFS) RawRevision {
		return RawRevision{Bundle: &contract.Bundle{Contract: c, FS: files}, Domain: reg,
			RequestedRef: "oci://" + reg + "/" + c.Service.Name + ":" + c.Service.Version, Digest: digest(c.Service.Name)}
	}
	files := fstest.MapFS{}
	if schema != "" {
		files["s.json"] = &fstest.MapFile{Data: []byte(schema)}
	}
	route := func(name, gw string) contract.Configuration {
		return contract.Configuration{Name: name, Ref: "oci://" + reg + "/http-route@" + digest("http-route"), Values: map[string]any{"gateway": gw}}
	}
	revs := []RawRevision{
		rev(&contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "http-route", Version: "1.0.0", Offering: "http-route"},
			Configurations: []contract.Configuration{{Name: "provisioning", Schema: "s.json"}}}, files),
		rev(&contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "edge-gw", Version: "1.0.0"}}, nil),
		rev(&contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "shop", Version: "1.0.0"},
			Configurations: []contract.Configuration{route("route-a", "edge-gw"), route("route-b", "edge-gw"), route("db", "other")}}, nil),
	}
	snap, err := Build(t.Context(), BuildOptions{}, NewMemorySource("oci", "oci", &Collection{Revisions: revs}))
	if err != nil {
		t.Fatal(err)
	}
	blank := NewServiceKey("blank")
	snap.Services[blank] = &ServiceRecord{Key: blank, Name: "blank", Revisions: []RevisionKey{"b1"}}
	snap.Revisions["b1"] = &ContractRevision{Key: "b1", ServiceKey: blank, Version: "1.0.0"}
	return snap
}

// TestServiceRefUsesNameEnvironmentAndCluster: a collector whose backend
// names obs-platform in another environment is a use naming its business
// domain, environment and cluster.
func TestServiceRefUsesNameEnvironmentAndCluster(t *testing.T) {
	const reg = "reg.io/acme"
	digest := func(name string) string { return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(name))) }
	rev := func(c *contract.Contract, files fstest.MapFS) RawRevision {
		return RawRevision{Bundle: &contract.Bundle{Contract: c, FS: files}, Domain: reg,
			RequestedRef: "oci://" + reg + "/" + c.Service.Name + ":" + c.Service.Version, Digest: digest(c.Service.Name)}
	}
	collector := func(name, value string) contract.Configuration {
		return contract.Configuration{Name: name, Ref: "oci://" + reg + "/collector@" + digest("collector"), Values: map[string]any{"backend": value}}
	}
	svc := func(name string, cfgs ...contract.Configuration) *contract.Contract {
		return &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: name, Version: "1.0.0", Domain: "payments"}, Configurations: cfgs}
	}
	target := func(name, cluster, clusterName, env string) RawTarget {
		t := RawTarget{Scope: "payments", Kind: "deployment", Name: name, Service: name, Domain: reg, Digest: digest(name), Compliance: StatusCompliant}
		if env != "" {
			t.Labels = map[string]string{TargetEnvironmentLabel: env}
		}
		if cluster != "" {
			t.Cluster = &Cluster{ID: cluster, Name: clusterName, NameSource: ClusterNameFromContext}
		}
		return t
	}
	revs := []RawRevision{
		rev(&contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "collector", Version: "1.0.0", Offering: "collector"},
			Configurations: []contract.Configuration{{Name: "provisioning", Schema: "s.json"}}}, fstest.MapFS{"s.json": {Data: []byte(`{"properties":{"backend":{"type":"string","x-pacto-service":"otlp"}}}`)}}),
		rev(svc("obs-platform"), nil),
		rev(svc("checkout", collector("telemetry", "obs-platform@ops")), nil),
		rev(svc("billing", collector("telemetry", "obs-platform")), nil),
		rev(svc("ledger", collector("telemetry", "obs-platform")), nil),
		rev(svc("audit", collector("telemetry", "obs-platform")), nil),
	}
	// The ledger target reports no cluster, which leaves the fleet partial.
	snap, err := Build(t.Context(), BuildOptions{}, NewMemorySource("oci", "oci", &Collection{Revisions: revs}),
		NewMemorySource("k8s", SourceKindKubernetes, &Collection{Targets: []RawTarget{target("checkout", "uid-b", "B", "dev"), target("billing", "uid-c", "", ""), target("ledger", "", "", "prod")}}))
	if err != nil {
		t.Fatal(err)
	}
	uses, why := serviceRefUses(NewQuery(snap), NewServiceKeyDomain(reg, "obs-platform"))
	places := make([]string, len(uses))
	for i, u := range uses {
		places[i] = u.Place
	}
	want := []string{"payments/audit at telemetry.backend", "payments/billing (cluster uid-c) at telemetry.backend",
		"payments/checkout (dev, cluster B) at telemetry.backend", "payments/ledger (prod) at telemetry.backend"}
	if why != "" || !slices.Equal(places, want) || uses[2].Environment != "dev" || uses[2].Cluster != "B" || uses[2].Serves != "otlp" {
		t.Fatalf("%+v %q", uses, why)
	}
}

// TestRoutesBehind (cold test 2, B1): a gateway service's detail lists each
// route a service's newest contract sends through it; a service nothing
// sends to lists none.
func TestRoutesBehind(t *testing.T) {
	snap := routesFleet(t, `{"properties":{"gateway":{"type":"string","x-pacto-service":"gateway"}}}`)
	if got := routesBehind(NewQuery(snap), snap.Services[NewServiceKeyDomain("reg.io/acme", "edge-gw")]); !slices.Equal(got, []RouteBehind{{Service: "shop", Configuration: "route-a"}, {Service: "shop", Configuration: "route-b"}}) {
		t.Errorf("gw routes %+v", got)
	}
	for key, rec := range snap.Services {
		if rec.Name != "edge-gw" {
			if got := routesBehind(NewQuery(snap), rec); got != nil {
				t.Errorf("%s lists %+v", key, got)
			}
		}
	}
}

// TestServicePartsFoldUnderTheirHead: two heads that need one sibling
// share it, a head whose part needs another folds both under it,
// a required need left unset is empty, and a service whose configurations
// need nothing folds nothing.
func TestServicePartsFoldUnderTheirHead(t *testing.T) {
	const schema = `{"type":"object","required":["db"],"properties":{"db":{"type":"string","x-pacto-dependency":"postgresql"},"store":{"type":"string","x-pacto-dependency":"bucket"}}}`
	snap := routesFleet(t, schema)
	key := NewServiceKeyDomain("reg.io/acme", "shop")
	rev := NewestRevision(snap, snap.Services[key], func(r *ContractRevision) bool { return r.Contract != nil })
	set := func(name string, v map[string]any) {
		i := slices.IndexFunc(rev.Contract.Configurations, func(c contract.Configuration) bool { return c.Name == name })
		rev.Contract.Configurations[i].Values = v
	}
	set("route-a", map[string]any{"db": "db"})
	set("route-b", map[string]any{"db": "db"})
	set("db", map[string]any{})
	got := servicePartsOf(snap, rev)
	if got == nil || len(got.Head) != 0 || !slices.Equal(got.Shared["db"], []string{"route-a", "route-b"}) {
		t.Fatalf("shared: %+v", got)
	}
	if len(got.Empty) != 1 || got.Empty[0] != (ServiceSlot{Configuration: "db", Path: "db", Offering: "postgresql"}) {
		t.Fatalf("empty: %+v", got.Empty)
	}
	set("route-a", map[string]any{"db": "route-b"})
	if got := servicePartsOf(snap, rev); got == nil || got.Head["route-b"] != "route-a" || got.Head["db"] != "route-a" || len(got.Shared) != 0 {
		t.Fatalf("head: %+v", got)
	}
	if servicePartsOf(snap, nil) != nil || servicePartsOf(snap, snap.Revisions["b1"]) != nil {
		t.Fatal("no revision folds")
	}
}

// TestServicePartsUnreadSlotsArePartial: a configuration whose slots do not
// read leaves what it needs unknown, so the fold and the served stack say
// it is partial, never complete with no part and no empty need.
func TestServicePartsUnreadSlotsArePartial(t *testing.T) {
	snap := routesFleet(t, "")
	rev := NewestRevision(snap, snap.Services[NewServiceKeyDomain("reg.io/acme", "shop")], func(r *ContractRevision) bool { return r.Contract != nil })
	got := servicePartsOf(snap, rev)
	if got == nil {
		t.Fatal("unread slots served as complete: no fold")
	}
	b, err := json.Marshal(serviceStack(got, nil, nil))
	if err != nil || !strings.Contains(string(b), `"unread":"the needs of route-a (`) || !strings.Contains(string(b), "unknown") {
		t.Fatalf("stack %s %v", b, err)
	}
}

// composedStack is the served stack of a service whose lgtm head folds db
// and store, shares backups with search and leaves its storage need empty.
func composedStack() *ServiceParts {
	f := &partsFold{Head: map[string]string{"db": "lgtm", "store": "lgtm"}, Shared: map[string][]string{"backups": {"lgtm", "search"}},
		Empty: []ServiceSlot{{Configuration: "lgtm", Path: "storage", Offering: "bucket"}}}
	cfgs := []ConfigurationSummary{
		{Name: "lgtm", Ref: "oci://r/catalog/offerings/lgtm:1.0.0@sha256:a", Content: &SchemaContent{Title: "Telemetry store"}},
		{Name: "db", Ref: "oci://r/catalog/offerings/postgresql:17@sha256:b"},
		{Name: "telemetry", Ref: "oci://r/catalog/offerings/bucket:1.0.0@sha256:c"},
	}
	consumed := []OfferingUse{
		{Provisioning: []ProvisioningStatus{{Entry: "db", Phase: "Failed"}, {Entry: "lgtm", Phase: "Ready"}}},
		{Requested: []RequestedConfiguration{{Entry: "store"}}, Provisioning: []ProvisioningStatus{{Phase: "Provisioning"}}},
	}
	return serviceStack(f, consumed, cfgs)
}

// TestServiceStackSaysEachPart: the served stack titles each head from its
// schema, phases it from the provisioning reported for it (claimPhaseOf),
// words it once (ClaimWords), and judges each head's box and parts line.
func TestServiceStackSaysEachPart(t *testing.T) {
	st := composedStack()
	if len(st.Heads) != 2 {
		t.Fatalf("heads %+v", st.Heads)
	}
	h := st.Heads[0]
	if h.Configuration != "lgtm" || h.Title != "Telemetry store" || h.Tone != "ok" || h.Worst != "err" || h.Said != "2 parts, 2 not Ready" || len(h.Parts) != 2 {
		t.Fatalf("head %+v", h)
	}
	if s := st.Heads[1]; s.Configuration != "search" || s.Worst != "unknown" || s.Said != "" {
		t.Fatalf("search %+v", s)
	}
}

// TestServiceStackSaysEachHeadsParts: a part is titled from the offering its
// ref names (else its name) and phased from the provisioning reported for
// it, a lone request standing for an unnamed entry.
func TestServiceStackSaysEachHeadsParts(t *testing.T) {
	h := composedStack().Heads[0]
	if p := h.Parts[0]; p.Configuration != "db" || p.Title != "postgresql" || p.Offering != "postgresql" || p.Tone != "err" || p.Word != "Problem" {
		t.Fatalf("db %+v", p)
	}
	if p := h.Parts[1]; p.Configuration != "store" || p.Title != "store" || p.Phase != PhaseBucketProvisioning || p.Word != "Creating" {
		t.Fatalf("store %+v", p)
	}
}

// TestServiceStackSaysSharedAndEmpty: a shared part names its heads, and an
// empty need lists the other configurations of its offering.
func TestServiceStackSaysSharedAndEmpty(t *testing.T) {
	st := composedStack()
	if len(st.Shared) != 1 || st.Shared[0].Configuration != "backups" || !slices.Equal(st.Shared[0].Heads, []string{"lgtm", "search"}) {
		t.Fatalf("shared %+v", st.Shared)
	}
	if len(st.Empty) != 1 || !slices.Equal(st.Empty[0].Existing, []string{"telemetry"}) {
		t.Fatalf("empty %+v", st.Empty)
	}
}

// TestServiceStackJudgesEachHead: a head whose parts are all Ready says so,
// an empty need of a part warns its head, and no fold is no stack.
func TestServiceStackJudgesEachHead(t *testing.T) {
	ready := serviceStack(&partsFold{Head: map[string]string{"db": "lgtm"}}, []OfferingUse{{Provisioning: []ProvisioningStatus{{Entry: "db", Phase: "Ready"}}}}, nil)
	if h := ready.Heads[0]; h.Said != "1 part, all Ready" || h.Worst != "unknown" {
		t.Fatalf("ready %+v", h)
	}
	warn := serviceStack(&partsFold{Head: map[string]string{"db": "lgtm"}, Empty: []ServiceSlot{{Configuration: "db", Path: "x", Offering: "bucket"}}}, []OfferingUse{{Provisioning: []ProvisioningStatus{{Entry: "db", Phase: "Ready"}, {Entry: "lgtm", Phase: "Ready"}}}}, nil)
	if h := warn.Heads[0]; h.Worst != "warn" {
		t.Fatalf("an empty need of a part warns its head: %+v", h)
	}
	if serviceStack(nil, nil, nil) != nil {
		t.Fatal("no fold, no stack")
	}
	if tone, word := ClaimWords(PhaseBucketRequested); tone != "warn" || word != "Claimed, not created" {
		t.Fatalf("%s %s", tone, word)
	}
}

// TestTemplateRowsNameStacks: a golden path's rows say what it needs and
// the first five services created from it, Behind and the rest counted.
func TestTemplateRowsNameStacks(t *testing.T) {
	d := &TemplateDetail{Requirements: OfferingUsesPreview{Items: []OfferingUse{{Offering: "bucket"}, {Offering: "bucket"}}}}
	if got := templateRows(d); !slices.Equal(got, []string{"Needs: 2 instances of bucket"}) {
		t.Fatalf("%q", got)
	}
	for i := range 6 {
		d.CreatedServices.Items = append(d.CreatedServices.Items, EntityRef{Key: strconv.Itoa(i), Label: "s" + strconv.Itoa(i), Version: "1.0.0"})
	}
	d.CreatedServices.Items[1].Version = ""
	d.CreatedServices.Total = 9
	d.CreatedBehind = map[string]*OriginBehind{"1": {Version: "0.9.0"}}
	if got := templateRows(d); got[1] != "Stacks: s0 1.0.0 · s1 0.9.0 Behind · s2 1.0.0 · s3 1.0.0 · s4 1.0.0 · and 4 more" {
		t.Fatalf("%q", got)
	}
}
