package app

import (
	"cmp"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// attachEnv is a registry holding a certificate offering whose interface
// attaches to gateways, relational databases and services, a gateway
// offering whose core takes a certificate, a postgresql offering whose
// cloudnativepg adapter takes one and whose production adapter takes none,
// and two services that claim them: invoices (dev and production) and
// orders (dev only). Its caller's editor records the set it is passed and
// leaves the folder as the attach wrote it.
type attachEnv struct {
	*catEnv
	set map[string]any
	// allowed is the installation lists the caller reads, nil for none.
	allowed *validation.AllowedLists
	// fleet is the operational graph the caller reads, nil for an empty one.
	fleet *fleet.FleetSnapshot
}

// attachSchema is a provisioning schema whose property at path names
// another configuration providing offering.
func attachSchema(offering string, path ...string) string {
	node := `{"type":"string","x-pacto-dependency":"` + offering + `"}`
	for i := len(path) - 1; i >= 0; i-- {
		node = `{"type":"object","properties":{"` + path[i] + `":` + node + `}}`
	}
	return node
}

func newAttachEnv(t *testing.T) *attachEnv {
	t.Helper()
	e := &attachEnv{catEnv: newCatEnv(t, false)}
	reg := e.registry + "/catalog/"
	core := "configurations:\n  - {name: provisioning, schema: core.json, required: true}\n"
	iface := func(name, family, attaches, schema string) string {
		return "oci://" + reg + "interfaces/" + name + "@" + e.pushFiles(t, reg+"interfaces/"+name, "1.0.0", map[string][]byte{
			DefaultContractPath: []byte("pactoVersion: \"2.6\"\nservice: {name: " + name + ", version: 1.0.0, owner: {team: platform}}\n" +
				"interface:\n  apiVersion: catalog.pacto.trianalab.io/v1\n  kind: X\n  xrd: crossplane/xrd.yaml\n  category: platform\n  family: " + family +
				"\n  outputs: {keys: [uri]}\n  conditions: [Ready]\n  creates: [{group: example.io}]\n" + attaches + core),
			"core.json": []byte(schema)}, e.vendor)
	}
	adapter := func(name, key, ifaceRef, ext string) string {
		return "oci://" + reg + "adapters/" + name + "@" + e.pushFiles(t, reg+"adapters/"+name, "1.0.0", map[string][]byte{
			DefaultContractPath: []byte("pactoVersion: \"2.6\"\nservice: {name: " + name + ", version: 1.0.0, owner: {team: platform}, implements: {ref: '" + ifaceRef + "', adapter: " + key + "}}\n" +
				"configurations:\n  - {name: extensions, schema: ext.json, required: false}\n"),
			"ext.json": []byte(ext), "producers.yaml": []byte("{}\n")}, e.vendor)
	}
	offering := func(name, ifaceRef, producers string) string {
		return "oci://" + reg + "offerings/" + name + "@" + e.pushFiles(t, reg+"offerings/"+name, "1.0.0", map[string][]byte{
			DefaultContractPath: []byte("pactoVersion: \"2.6\"\nservice: {name: " + name + ", version: 1.0.0, offering: " + name + ", owner: {team: platform}, implements: {ref: '" + ifaceRef + "'}}\n" + core),
			"core.json":         []byte(`{"type":"object"}`), "producers.yaml": []byte(producers)}, e.vendor)
	}
	certIface := iface("certificate", "certificate", "  attaches: {to: [gateway, relational, service], hint: gateway}\n", `{"type":"object"}`)
	gwIface := iface("gateway", "gateway", "", attachSchema("certificate", "tls", "certificate"))
	pgIface := iface("postgresql", "relational", "", attachSchema("bucket", "backupBucket"))
	cnpg := adapter("cnpg", "cloudnativepg", pgIface, attachSchema("certificate", "tls", "certificate"))
	rds := adapter("rds", "awsRds", pgIface, `{"type":"object"}`)
	cert := offering("certificate", certIface, "{}\n")
	gw := offering("gateway", gwIface, "{}\n")
	pg := offering("postgresql", pgIface, "adapter: "+cnpg+"\nadapters:\n  production: {ref: '"+rds+"'}\n")
	cfgs := "configurations:\n" +
		"  - {name: tls, ref: '" + cert + "', required: true}\n" +
		"  - {name: tls2, ref: '" + cert + "', required: true}\n" +
		"  - {name: gw, ref: '" + gw + "', required: true}\n" +
		"  - {name: gwi, ref: '" + gwIface + "', required: true}\n" +
		"  - {name: db, ref: '" + pg + "', required: true, values: {class: small}}\n" +
		"  - {name: lost, ref: 'oci://" + reg + "offerings/lost@sha256:" + strings.Repeat("0", 64) + "', required: false}\n"
	svc := func(name, envs string) {
		e.pushFiles(t, e.registry+"/"+name, "1.0.0", map[string][]byte{DefaultContractPath: []byte(
			"pactoVersion: \"2.6\"\nservice: {name: " + name + ", version: 1.0.0, owner: {team: billing}}\n" + cfgs + "environments:\n" + envs)}, e.vendor)
	}
	svc("invoices", "  - {name: dev}\n  - {name: production}\n")
	svc("orders", "  - {name: dev}\n")
	routeSchema := `{"type":"object","properties":{"host":{"type":"string","x-pacto-allowed":"domains"}}}`
	routeIface := iface("http-route", "route", "", routeSchema)
	route := "oci://" + reg + "offerings/http-route@" + e.pushFiles(t, reg+"offerings/http-route", "1.0.0", map[string][]byte{
		DefaultContractPath: []byte("pactoVersion: \"2.6\"\nservice: {name: http-route, version: 1.0.0, offering: http-route, owner: {team: platform}, implements: {ref: '" + routeIface + "'}}\n" + core),
		"core.json":         []byte(routeSchema), "producers.yaml": []byte("{}\n")}, e.vendor)
	e.pushFiles(t, e.registry+"/web", "1.0.0", map[string][]byte{DefaultContractPath: []byte(
		"pactoVersion: \"2.6\"\nservice: {name: web, version: 1.0.0, owner: {team: billing}}\nconfigurations:\n" +
			"  - {name: route, ref: '" + route + "', required: true, values: {host: web.example.com}}\n")}, e.vendor)
	// R16-08: a service that runs in test and prod, its route's host set once for both
	e.pushFiles(t, e.registry+"/web2", "1.0.0", map[string][]byte{DefaultContractPath: []byte(
		"pactoVersion: \"2.6\"\nservice: {name: web2, version: 1.0.0, owner: {team: billing}}\nconfigurations:\n" +
			"  - {name: route, ref: '" + route + "', required: true, values: {host: web.example.com}}\nenvironments:\n  - {name: test, file: test.yaml}\n  - {name: prod, file: prod.yaml}\n"),
		"test.yaml": []byte("{}\n"), "prod.yaml": []byte("{}\n")}, e.vendor)
	e.set = map[string]any{"gw2": gw}
	return e
}

func (e *attachEnv) ctx(t *testing.T) context.Context {
	return WithBlockCaller(t.Context(), BlockCaller{Facts: block.Facts{Allowed: e.allowed}, Declare: DeclareRequest{Registry: e.registry, Signing: declareSigning{Key: e.signKey}, Fleet: cmp.Or(e.fleet, &fleet.FleetSnapshot{})},
		EditContract: func(_ context.Context, dir string, set map[string]any, _ *fleet.FleetSnapshot) (any, error) {
			e.set = set
			raw, err := os.ReadFile(filepath.Join(dir, DefaultContractPath))
			return string(raw), err
		}})
}

// attach plans the edit set of service with attach, answering the plan.
func (e *attachEnv) attach(t *testing.T, service string, set map[string]any) (block.Plan, error) {
	t.Helper()
	return servicePlanner{e.svc}.Plan(e.ctx(t), block.Change{Kind: block.KindService, Name: service, Edit: &block.Edit{Set: set}})
}

func attaching(pairs ...string) []any {
	var out []any
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, map[string]any{"attachable": pairs[i], "target": pairs[i+1]})
	}
	return out
}

// TestServiceAttach: attach sets the attachable's name at the input its
// target takes, the core's on a gateway, the cloudnativepg adapter's where
// every environment binds it, nothing on the service itself and the values
// of a configuration the same edit adds; and refuses with
// AttachmentNotAccepted a target no environment's adapter takes, one the
// attachable's interface does not list (naming the targets that take it)
// and an attachable whose interface attaches to nothing.
func TestServiceAttach(t *testing.T) {
	e := newAttachEnv(t)
	gw2 := e.set["gw2"].(string)
	p, err := e.attach(t, "invoices", map[string]any{"attach": attaching("tls", "gw", "tls", "", "tls", "gwi")})
	if err != nil {
		t.Fatal(err)
	}
	if d := p.Detail.(string); strings.Count(d, "certificate: tls") != 2 {
		t.Fatalf("the gateway and the portable gateway take tls in their cores:\n%s", d)
	}
	if len(e.set) != 0 {
		t.Fatalf("attach is resolved before pacto_edit: %v", e.set)
	}
	p, err = e.attach(t, "orders", map[string]any{"attach": attaching("tls", "db")})
	if err != nil || !strings.Contains(p.Detail.(string), "extensions:\n") || !strings.Contains(p.Detail.(string), "cloudnativepg:") {
		t.Fatalf("every environment of orders binds cloudnativepg: %v\n%v", err, p.Detail)
	}
	set := map[string]any{"summary": "with a gateway", "attach": attaching("tls", "gw2"),
		"add_configuration_refs": []any{map[string]any{"name": "gw2", "ref": gw2, "required": true}, map[string]any{"ref": gw2}}}
	if _, err := e.attach(t, "invoices", set); err != nil {
		t.Fatal(err)
	}
	added := e.set["add_configuration_refs"].([]map[string]any)
	if e.set["summary"] != "with a gateway" || added[0]["values"].(map[string]any)["tls"].(map[string]any)["certificate"] != "tls" {
		t.Fatalf("an added configuration takes it in its values: %v", e.set)
	}
	for name, tc := range map[string]struct {
		service string
		set     map[string]any
		code    refusal.Code
		at, msg string
	}{
		"production's adapter takes none": {"invoices", map[string]any{"attach": attaching("tls", "db")}, refusal.AttachmentNotAccepted, "edit.attach[0]",
			"choose an adapter that consumes certificate in production"},
		"a target the interface does not list": {"invoices", map[string]any{"attach": attaching("tls", "tls2")}, refusal.AttachmentNotAccepted, "edit.attach[0]",
			"attach it to one of: gw, gwi, the service itself (an empty target)"},
		"an attachable that attaches to nothing": {"invoices", map[string]any{"attach": attaching("gw", "")}, refusal.AttachmentNotAccepted, "edit.attach[0]",
			"attach an offering whose interface declares interface.attaches"},
		"an unknown attachable":   {"invoices", map[string]any{"attach": attaching("nope", "gw")}, refusal.ArgumentInvalid, "edit.attach[0].attachable", "no configuration nope"},
		"an unresolved target":    {"invoices", map[string]any{"attach": attaching("tls", "lost")}, refusal.ArgumentInvalid, "edit.attach[0].target", "Configuration lost names oci://"},
		"attach of another shape": {"invoices", map[string]any{"attach": "tls=gw"}, refusal.ArgumentInvalid, "edit.attach", "The field attach takes [{attachable, target}]"},
		"added refs of another shape": {"invoices", map[string]any{"attach": attaching("tls", "gw"), "add_configuration_refs": "gw2"}, refusal.ArgumentInvalid,
			"edit.add_configuration_refs", "add_configuration_refs takes"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := e.attach(t, tc.service, tc.set)
			r, ok := refusal.As(err)
			if !ok || r.Code != tc.code || r.Path != tc.at || !strings.Contains(r.Message+" "+r.CLI, tc.msg) {
				t.Fatalf("got %v (%+v), want %s at %s with %q", err, r, tc.code, tc.at, tc.msg)
			}
		})
	}
}

// TestAttachIntoUnreadContract: a pacto.yaml that does not parse is
// ContractInvalid.
func TestAttachIntoUnreadContract(t *testing.T) {
	bad := map[string][]byte{DefaultContractPath: []byte("service: [")}
	_, _, err := (&Service{}).attachInto(t.Context(), "r/x", bad, map[string]any{"attach": attaching("a", "b")})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ContractInvalid {
		t.Fatal(err)
	}
}

// TestServiceEditRefusesAHostOutsideTheAllowedDomains (cold test r2 C4):
// with the installation's allowed lists read, a plan whose configuration
// sets a host outside them is refused with HostNotAllowed at the value and
// the allowed domains in its message, before anything publishes; with no
// lists read it plans, and the provision gate judges it.
func TestServiceEditRefusesAHostOutsideTheAllowedDomains(t *testing.T) {
	e := newAttachEnv(t)
	if _, err := e.attach(t, "web", map[string]any{"summary": "web"}); err != nil {
		t.Fatalf("no lists read: %v", err)
	}
	e.allowed = &validation.AllowedLists{Domains: []string{"example.com"}}
	if _, err := e.attach(t, "web", map[string]any{"summary": "web"}); err != nil {
		t.Fatalf("an allowed host: %v", err)
	}
	e.allowed = &validation.AllowedLists{Domains: []string{"apps.acme.io"}}
	_, err := e.attach(t, "web", map[string]any{"summary": "web"})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.HostNotAllowed || r.Path != "configurations.route.values.host" || !strings.Contains(r.Message, "use a host under apps.acme.io") {
		t.Fatalf("got %v", err)
	}
}

// heldFleet is a fleet whose service shop's route holds host in env, a
// current, verified report of the http-route offering, on the one cluster
// the fleet knows.
func heldFleet(host, env string) *fleet.FleetSnapshot {
	key, digest, at := fleet.NewServiceKey("shop"), "sha256:"+strings.Repeat("d", 64), time.Now()
	return &fleet.FleetSnapshot{GeneratedAt: at, Services: map[fleet.ServiceKey]*fleet.ServiceRecord{key: {Key: key, Name: "shop"}},
		Provisioning: []fleet.ProvisioningRecord{{ServiceKey: key, Service: "shop", Digest: digest, Kind: "configuration", Name: "route", Environment: env,
			Provider: "http-route", Outcome: string(evidence.Observed), Verified: true, ObservedAt: at}},
		Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{fleet.RevisionKey("shop@" + digest): {ServiceKey: key, Digest: digest,
			Contract: &contract.Contract{Configurations: []contract.Configuration{{Name: "route", Values: map[string]any{"host": host}}}}}}}
}

// TestServiceEditRefusesAHostHeldOnTheCluster (R15-hosts): the plan of a
// service's contract refuses a host another service holds on the cluster
// it would serve on, in another environment too, with HostHeld at the
// value naming the holder: the provision gate's own rule over the fleet the
// caller reads, with no allowed lists needed. A host held on another
// cluster, or not held, plans.
func TestServiceEditRefusesAHostHeldOnTheCluster(t *testing.T) {
	e := newAttachEnv(t)
	e.fleet = heldFleet("web.example.com", "staging")
	_, err := e.attach(t, "web", map[string]any{"summary": "web"})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.HostHeld || r.Path != "configurations.route.values.host" ||
		!strings.Contains(r.Message, "host web.example.com is held by shop in staging, which shares a cluster with the default environment") {
		t.Fatalf("got %v", err)
	}
	e.fleet.Clusters = []fleet.ClusterRecord{{Cluster: fleet.Cluster{ID: "hub"}}, {Cluster: fleet.Cluster{ID: "eu"}}}
	e.fleet.Targets = map[fleet.TargetKey]*fleet.TargetRecord{"shop": {ServiceKey: fleet.NewServiceKey("shop"), Service: "shop", Environment: "staging", Cluster: "eu"},
		"web": {ServiceKey: fleet.NewServiceKey("web"), Service: "web", Environment: "", Cluster: "hub"}}
	if _, err := e.attach(t, "web", map[string]any{"summary": "web"}); err != nil {
		t.Fatalf("held on another cluster: %v", err)
	}
	e.fleet = heldFleet("shop.example.com", "staging")
	if _, err := e.attach(t, "web", map[string]any{"summary": "web"}); err != nil {
		t.Fatalf("another host: %v", err)
	}
}

// TestAttachUnusableNamesTheProblem: an attach that names a configuration
// the service lacks says so with the closest name; one whose ref is no
// oci:// reference says to give it one; one whose ref did not resolve says
// why (cold test r11 C25).
func TestAttachUnusableNamesTheProblem(t *testing.T) {
	sc := attachConfigs{cfgs: map[string]contract.Configuration{
		"nightly": {Name: "nightly", Ref: "ghcr.io/acme/backup:1.0.0"},
		"db":      {Name: "db", Ref: "oci://ghcr.io/acme/postgres:1.0.0"},
	}, res: validation.ValidationResult{Errors: []contract.ValidationError{{Path: "configurations[db].ref", Message: "manifest unknown"}}}}
	for name, want := range map[string]string{
		"nightlz": "declares no configuration nightlz (did you mean",
		"nightly": "which is no oci:// reference: give it ref oci://ghcr.io/acme/backup:1.0.0",
		"db":      "did not resolve to an offering: manifest unknown",
	} {
		if got := sc.unusable(name).String(); !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	sc.res = validation.ValidationResult{}
	if got := sc.unusable("db").String(); !strings.HasSuffix(got, "did not resolve to an offering.") {
		t.Error(got)
	}
}

// TestServiceEditRefusesOneHostInTwoEnvironments (R16-08): the plan of a
// service's contract refuses a host it asks for in two of its environments
// that share a cluster, at the later one's value, the same rule a host
// another holds is judged by; environments on clusters of their own plan.
func TestServiceEditRefusesOneHostInTwoEnvironments(t *testing.T) {
	e := newAttachEnv(t)
	e.fleet = &fleet.FleetSnapshot{GeneratedAt: time.Now()}
	two := map[string]any{"summary": "web2"}
	_, err := e.attach(t, "web2", two)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.HostHeld || r.Path != "configurations.route.values.host" ||
		r.Message != "The host web.example.com is asked for in both test and prod, which share a cluster: each environment of web2 serves its own host." {
		t.Fatalf("got %v", err)
	}
	e.fleet.Clusters = []fleet.ClusterRecord{{Cluster: fleet.Cluster{ID: "hub"}}, {Cluster: fleet.Cluster{ID: "eu"}}}
	e.fleet.Targets = map[fleet.TargetKey]*fleet.TargetRecord{"t": {ServiceKey: fleet.NewServiceKey("web2"), Service: "web2", Environment: "test", Cluster: "hub"},
		"p": {ServiceKey: fleet.NewServiceKey("web2"), Service: "web2", Environment: "prod", Cluster: "eu"}}
	if _, err := e.attach(t, "web2", two); err != nil {
		t.Fatalf("each environment on a cluster of its own: %v", err)
	}
}
