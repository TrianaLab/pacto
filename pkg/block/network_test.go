package block

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// TestFromIDs: the one format of the node and edge ids a render's objects
// carry, and annotateFrom keeps an id an object already carries.
func TestFromIDs(t *testing.T) {
	for got, want := range map[string]string{
		NodeID(KindService, "checkout"):            "service/checkout",
		NodeID(KindPlacement, "staging"):           "placement/staging",
		ConfigID("checkout", "db"):                 "checkout/db",
		EdgeID("checkout", "ledger", "api"):        "checkout->ledger/api",
		EdgeID("checkout", "ledger", ""):           "checkout->ledger",
		EdgeID("*", "ledger", "api"):               "*->ledger/api",
		RouteID("checkout", "public"):              "route:checkout/public",
		ToLabel("ledger", "api"):                   "to.pacto.trianalab.io/ledger-api",
		ToLabel("ledger", ""):                      "to.pacto.trianalab.io/ledger",
		objectName("checkout", "to", "ledger", ""): "checkout-to-ledger",
	} {
		if got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
	objs := []Object{{"kind": "A"}, {"kind": "B", "metadata": map[string]any{"annotations": map[string]any{AnnotationFrom: "edge"}}}}
	annotateFrom(objs, "service/checkout")
	if objs[0]["metadata"].(map[string]any)["annotations"].(map[string]any)[AnnotationFrom] != "service/checkout" ||
		objs[1]["metadata"].(map[string]any)["annotations"].(map[string]any)[AnnotationFrom] != "edge" {
		t.Fatalf("%v", objs)
	}
}

// TestToLabelHashesPastALabel: a provider and interface past 63
// characters, or holding what a label cannot, keep their first 54 and an
// 8-hex hash, so two long names never share a label.
func TestToLabelHashesPastALabel(t *testing.T) {
	long := strings.Repeat("payments-", 7)
	a, b := ToLabel(long+"a", "api"), ToLabel(long+"b", "api")
	name := strings.TrimPrefix(a, LabelToPrefix)
	if a == b || len(name) > 63 || !labelName.MatchString(name) || !strings.HasPrefix(name, long[:40]) {
		t.Fatalf("%s %s", a, b)
	}
	if odd := strings.TrimPrefix(ToLabel("ledger", "Public API"), LabelToPrefix); !labelName.MatchString(odd) || !strings.HasPrefix(odd, "ledger-public-api-") {
		t.Fatalf("%s", odd)
	}
	if n := objectName(long, long); len(n) > 63 || !strings.HasSuffix(n, "-"+hex8(long+"-"+long)) {
		t.Fatalf("%s", n)
	}
}

// checkout is the service every network golden renders: two providers
// (ledger's api, and audit as a whole), an external system with cidrs,
// three interfaces with a port (one whose label is hashed) and one without, a route through a shared
// gateway, a route with its own Gateway and three data configurations.
func checkout() *contract.Contract {
	c, _ := contract.Parse(strings.NewReader(`pactoVersion: "2.6"
service: {name: checkout, version: 1.2.0}
interfaces:
  - {name: api, type: openapi, ref: api.yaml, port: 8080}
  - {name: rpc, type: grpc, ref: rpc.proto, port: 9090}
  - {name: events, type: asyncapi, ref: events.yaml}
  - {name: settlement-reconciliation-batch-for-every-merchant-account, type: openapi, ref: s.yaml, port: 7000}
dependencies:
  - {name: ledger, ref: "oci://reg.io/acme/ledger@sha256:ledger", compatibility: ^1.0.0, required: true, requires: [{interface: api}]}
  - {name: audit, ref: "oci://reg.io/acme/audit@sha256:audit", compatibility: ^1.0.0, required: true}
  - {name: stripe, external: true, version: "2025-01", required: true, cidrs: [203.0.113.0/24]}
configurations:
  - {name: public, ref: "oci://reg.io/acme/http-route:2.1.0@sha256:route", required: true, values: {gateway: edge-gw, interface: api, host: shop.acme.io}}
  - {name: private, ref: "oci://reg.io/acme/grpc-route:1.0.0@sha256:grpc", required: true, values: {interface: rpc, host: rpc.acme.io}}
  - {name: legacy, ref: "oci://reg.io/acme/http-route:2.1.0@sha256:route", required: true, values: {interface: none, port: 8081}}
  - {name: db, ref: "oci://reg.io/acme/postgresql:1.2.0@sha256:pg", required: true}
  - {name: cache, ref: "oci://reg.io/acme/cache:2.1.0@sha256:cache", required: true}
`))
	return c
}

// providers are checkout's providers: ledger, read by another name, with
// api on 8080; audit with an HTTP and a gRPC port.
func providers() map[string]*contract.Contract {
	return map[string]*contract.Contract{
		"ledger": {Service: contract.Service{Name: "ledger-core"}, Interfaces: []contract.Interface{{Name: "api", Port: 8080}, {Name: "admin", Port: 8443}}},
		"audit":  {Service: contract.Service{Name: "audit"}, Interfaces: []contract.Interface{{Name: "http", Port: 8080}, {Name: "rpc", Port: 9090}, {Name: "web", Port: 8080}, {Name: "events"}}},
	}
}

// endpoints are checkout's data endpoints: pods, an address range.
var endpoints = map[string]producer.Endpoint{
	"db":    {Port: 5432, Protocol: "TCP", Selector: map[string]string{"cnpg.io/podRole": "instance"}},
	"cache": {Port: 6379, CIDR: "10.20.0.0/16"},
}

// TestNetworkGoldens: each edge kind renders its own half, one golden per
// edge kind (go test ./pkg/block -run TestNetworkGoldens -update writes
// them): kube-dns, a consumer's egress, a provider's ingress, a route's
// ingress from its gateway, the egress to a data offering and to an
// external system.
// gatewaySlots are the slots of a route offering whose gateway property
// uses a gateway.
var gatewaySlots = []schemax.Slot{{Path: "gateway", Kind: schemax.SlotUse, Serves: "gateway"}}

// routes are checkout's route configurations: their offering schemas close
// interface with x-pacto-interface.
var routes = map[string]bool{"public": true, "private": true, "legacy": true}

func TestNetworkGoldens(t *testing.T) {
	objs, refused, notes := Network(NetworkInput{Service: checkout(), Environment: "staging", Providers: providers(), Endpoints: endpoints, Uses: map[string][]schemax.Slot{"public": gatewaySlots}, Routes: routes,
		Namespaces: []string{"shop-staging", "edge", "shop-staging"}})
	if len(refused) != 0 || len(notes) != 0 {
		t.Fatalf("%v %v", refused, notes)
	}
	noAnyNamespacePeer(t, objs)
	kinds := map[string]func(from string) bool{
		"dns":      func(f string) bool { return f == "service/checkout" },
		"consumer": func(f string) bool { return strings.HasPrefix(f, "checkout->") && f != "checkout->stripe" },
		"provider": func(f string) bool { return strings.HasPrefix(f, "*->") },
		"route":    func(f string) bool { return strings.HasPrefix(f, "route:") },
		"data":     func(f string) bool { return strings.HasPrefix(f, "checkout/") },
		"external": func(f string) bool { return f == "checkout->stripe" },
	}
	seen := 0
	for kind, keep := range kinds {
		var got []Object
		for _, o := range objs {
			if keep(o["metadata"].(map[string]any)["annotations"].(map[string]any)[AnnotationFrom].(string)) {
				got = append(got, o)
			}
		}
		seen += len(got)
		golden(t, filepath.Join("testdata", "network", kind+".golden.yaml"), got)
	}
	if seen != len(objs) || len(objs) != 12 {
		t.Fatalf("%d of %d objects in a golden", seen, len(objs))
	}
}

// noAnyNamespacePeer (SEC-C2-SUPPLY-02): no peer of a pod selector reaches
// pods of any namespace: each names the namespaces Pacto placed services
// in, or its own. Only a route with its own Gateway admits any pod, as its
// gateway runs where the Gateway's implementation does.
func noAnyNamespacePeer(t *testing.T, objs []Object) {
	t.Helper()
	for _, o := range objs {
		spec := o["spec"].(map[string]any)
		for _, dir := range []string{"ingress", "egress"} {
			rules, _ := spec[dir].([]any)
			for _, r := range rules {
				for _, side := range []string{"from", "to"} {
					peers, _ := r.(map[string]any)[side].([]any)
					for _, p := range peers {
						peer := p.(map[string]any)
						sel, ok := peer["namespaceSelector"].(map[string]any)
						if _, pods := peer["podSelector"]; ok && pods && len(sel) == 0 {
							t.Errorf("%s: a pod peer of any namespace: %v", o["metadata"].(map[string]any)["name"], peer)
						}
					}
				}
			}
		}
	}
}

// golden compares v as YAML with the file at path; -update writes it.
func golden(t *testing.T, path string, v any) {
	t.Helper()
	got, _ := yaml.Marshal(v)
	if *update {
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("%s differs (go test ./pkg/block -run %s -update):\n%s", path, t.Name(), got)
	}
}

// TestNetworkRefusals: an edge with no port, an external system with no
// cidrs and egress Pacto cannot narrow; a provider not read takes every
// port.
func TestNetworkRefusals(t *testing.T) {
	c := checkout()
	c.Dependencies[0].Requires = append(c.Dependencies[0].Requires, contract.Requirement{Interface: "events"})
	bare := providers()
	bare["ledger"].Interfaces = append(bare["ledger"].Interfaces, contract.Interface{Name: "events"})
	delete(bare, "audit")
	c.Configurations = append(c.Configurations,
		contract.Configuration{Name: "events-route", Values: map[string]any{"interface": "events"}},
		contract.Configuration{Name: "port-route", Values: map[string]any{"interface": "none", "port": 7070}},
		contract.Configuration{Name: "json-route", Values: map[string]any{"interface": "none", "port": float64(7071)}},
		contract.Configuration{Name: "blob", Ref: "x"}, contract.Configuration{Name: "queue", Ref: "y"})
	objs, refused, notes := Network(NetworkInput{Service: c, Environment: "staging", Providers: bare, Endpoints: map[string]producer.Endpoint{"blob": {Port: 8333}, "queue": {}},
		Routes: map[string]bool{"public": true, "private": true, "legacy": true, "events-route": true, "port-route": true, "json-route": true}})
	codes := func(rs []refusal.Refusal) (out []string) {
		for _, r := range rs {
			out = append(out, string(r.Code)+"@"+r.Path)
		}
		return out
	}
	if got := codes(refused); !slices.Equal(got, []string{"NoPortForPolicy@dependencies.ledger", "NoPortForPolicy@configurations.events-route.values.interface", "NoPortForPolicy@configurations.queue"}) {
		t.Fatalf("%v", got)
	}
	if len(notes) != 1 || notes[0].Code != refusal.EgressUnenforceable || notes[0].Path != "configurations.blob" {
		t.Fatalf("%v", notes)
	}
	if !slices.ContainsFunc(objs, func(o Object) bool { return o["metadata"].(map[string]any)["name"] == "checkout-route-port-route" }) {
		t.Fatal("a route's port value is its port")
	}
	audit := objs[slices.IndexFunc(objs, func(o Object) bool { return o["metadata"].(map[string]any)["name"] == "checkout-to-audit" })]
	if audit["spec"].(map[string]any)["egress"].([]any)[0].(map[string]any)["ports"] != nil {
		t.Fatalf("a provider not read: %v", audit)
	}
}

// TestNetworkExternalEgress: an external system's egress goes to its
// cidrs; with none it is NoEgressTarget, unless the CNI enforces FQDN
// policies, where it is that policy's to write.
func TestNetworkExternalEgress(t *testing.T) {
	c := checkout()
	c.Dependencies[2].CIDRs = nil
	_, refused, _ := Network(NetworkInput{Service: c, Environment: "staging"})
	if len(refused) != 1 || refused[0].Code != refusal.NoEgressTarget || refused[0].Path != "dependencies.stripe" {
		t.Fatalf("%v", refused)
	}
	_, refused, notes := Network(NetworkInput{Service: c, Environment: "staging", FQDN: true})
	if len(refused) != 0 || len(notes) != 1 || notes[0].Code != refusal.EgressUnenforceable {
		t.Fatalf("%v %v", refused, notes)
	}
}

// bundles is a ReadFile over files by ref and name; errs fails a ref.
type bundles map[string]string

func (b bundles) read(ref, file string) ([]byte, error) {
	ref = strings.TrimSuffix(ref, "@sha256:d") // every ref below is pinned
	if b[ref] == "fail" {
		return nil, errors.New("unreachable")
	}
	data, ok := b[ref+"#"+file]
	if !ok {
		return nil, nil
	}
	return []byte(data), nil
}

// TestDataEndpoints: the endpoint of the adapter an offering binds for the
// environment and class; a port the adapter leaves out is its interface's
// network port. An offering that binds no adapter, an adapter that names
// no endpoint and a route make no egress; what was not read is a note.
func TestDataEndpoints(t *testing.T) {
	const iface = "pactoVersion: \"2.6\"\nservice: {name: postgresql, version: 1.0.0}\n"
	files := bundles{
		"pg#producers.yaml":    "adapter: cnpg@sha256:d\nadapters:\n  production: {ref: 'rds@sha256:d'}\nadapterByClass: {large: 'big@sha256:d'}\n",
		"cnpg#producers.yaml":  "producer: p\ntarget: {apiVersion: a/v1, kind: PostgreSQL}\noutputs: {endpoint: {selector: {cnpg.io/podRole: instance}}}\n",
		"cnpg#pacto.yaml":      "pactoVersion: \"2.6\"\nservice: {name: cnpg, version: 1.0.0, implements: {ref: 'pgi@sha256:d', adapter: cnpg}}\n",
		"pgi#pacto.yaml":       iface + "interface: {apiVersion: c/v1, kind: PostgreSQL, xrd: x.yaml, category: database, family: relational, outputs: {keys: [uri]}, conditions: [Ready], creates: [{group: g}], network: {port: 5432}}\n",
		"rds#producers.yaml":   "producer: p\ntarget: {apiVersion: a/v1, kind: PostgreSQL}\noutputs: {endpoint: {port: 5433, protocol: TCP}}\n",
		"big#producers.yaml":   "producer: p\ntarget: {apiVersion: a/v1, kind: PostgreSQL}\n",
		"plain#producers.yaml": "producers: {staging: p}\n",
		"bare#producers.yaml":  "adapter: lone@sha256:d\n",
		"lone#producers.yaml":  "producer: p\ntarget: {apiVersion: a/v1, kind: PostgreSQL}\noutputs: {endpoint: {selector: {app: lone}}}\n",
		"lone#pacto.yaml":      "pactoVersion: \"2.6\"\nservice: {name: lone, version: 1.0.0}\n",
		"down":                 "fail",
		"ledger#pacto.yaml":    "pactoVersion: \"2.6\"\nservice: {name: ledger-core, version: 1.0.0}\n",
		"rt#pacto.yaml":        "pactoVersion: \"2.6\"\nservice: {name: http-route, version: 1.0.0, offering: http-route}\nconfigurations: [{name: provisioning, schema: s.json}]\n",
		"rt#s.json":            `{"properties":{"gateway":{"type":"string","x-pacto-service":"gateway"},"interface":{"type":"string","x-pacto-interface":"port"}}}`,
	}
	c := &contract.Contract{Service: contract.Service{Name: "checkout"}, Dependencies: []contract.Dependency{
		{Name: "ledger", Ref: "ledger@sha256:d"}, {Name: "fraud", Ref: "down@sha256:d"}, {Name: "local"}, {Name: "stripe", External: true},
	}, Configurations: []contract.Configuration{
		{Name: "db", Ref: "pg@sha256:d"}, {Name: "big", Ref: "pg@sha256:d", Values: map[string]any{"class": "large"}}, {Name: "settings", Ref: "plain@sha256:d"},
		{Name: "bare", Ref: "bare@sha256:d"}, {Name: "down", Ref: "down@sha256:d"}, {Name: "local", Schema: "s.json"}, {Name: "route", Ref: "rt@sha256:d", Values: map[string]any{"gateway": "gw"}},
	}}
	in, notes := ReadNetwork(c, "staging", files.read, nil)
	if len(in.Endpoints) != 2 || in.Endpoints["db"].Port != 5432 || in.Endpoints["db"].Protocol != "" || in.Endpoints["bare"].Port != 0 ||
		len(notes) != 2 || notes[0].Path != "dependencies.fraud" || notes[1].Path != "configurations.down" || len(in.Providers) != 1 || in.Providers["ledger"].Service.Name != "ledger-core" {
		t.Fatalf("%+v %v", in.Endpoints, notes)
	}
	if len(in.Uses) != 1 || !reflect.DeepEqual(in.Uses["route"], gatewaySlots) || !reflect.DeepEqual(in.Routes, map[string]bool{"route": true}) {
		t.Fatalf("uses %+v", in.Uses)
	}
	if in, _ := ReadNetwork(c, "production", files.read, nil); in.Endpoints["db"].Port != 5433 {
		t.Fatalf("%+v", in.Endpoints)
	}
}

// TestDataEndpointsUnread: an adapter, its contract or its interface that
// does not read is a note and no endpoint; an interface with no network
// leaves the port out.
func TestDataEndpointsUnread(t *testing.T) {
	const iface = "pactoVersion: \"2.6\"\nservice: {name: postgresql, version: 1.0.0}\n"
	cnpg := map[string]string{
		"cnpg#producers.yaml": "producer: p\ntarget: {apiVersion: a/v1, kind: PostgreSQL}\noutputs: {endpoint: {selector: {cnpg.io/podRole: instance}}}\n",
		"cnpg#pacto.yaml":     "pactoVersion: \"2.6\"\nservice: {name: cnpg, version: 1.0.0, implements: {ref: 'pgi@sha256:d', adapter: cnpg}}\n",
	}
	files := bundles(cnpg)
	for name, broken := range map[string]bundles{
		"adapter unread":   {"pg#producers.yaml": "adapter: cnpg@sha256:d\n", "cnpg": "fail"},
		"adapter contract": {"pg#producers.yaml": "adapter: cnpg@sha256:d\n", "cnpg#producers.yaml": files["cnpg#producers.yaml"], "cnpg#pacto.yaml": "{not"},
		"interface unread": {"pg#producers.yaml": "adapter: cnpg@sha256:d\n", "cnpg#producers.yaml": files["cnpg#producers.yaml"], "cnpg#pacto.yaml": files["cnpg#pacto.yaml"], "pgi": "fail"},
		"no interface":     {"pg#producers.yaml": "adapter: cnpg@sha256:d\n", "cnpg#producers.yaml": files["cnpg#producers.yaml"], "cnpg#pacto.yaml": files["cnpg#pacto.yaml"], "pgi#pacto.yaml": iface},
	} {
		in, notes := ReadNetwork(&contract.Contract{Configurations: []contract.Configuration{{Name: "db", Ref: "pg@sha256:d"}}}, "staging", broken.read, nil)
		if name == "no interface" {
			if len(notes) != 0 || in.Endpoints["db"].Port != 0 {
				t.Errorf("%s: %+v %v", name, in.Endpoints, notes)
			}
			continue
		}
		if len(notes) != 1 || len(in.Endpoints) != 0 {
			t.Errorf("%s: %+v %v", name, in.Endpoints, notes)
		}
	}
}

// TestReadNetworkReadsPinnedRefsOnly: a reference with no digest is never
// read, so a provider named by tag leaves its egress on every port in a
// plan and on the promoter alike.
func TestReadNetworkReadsPinnedRefsOnly(t *testing.T) {
	read := func(string, string) ([]byte, error) { t.Fatal("a tag was read"); return nil, nil }
	c := &contract.Contract{Service: contract.Service{Name: "checkout"}, Dependencies: []contract.Dependency{{Name: "ledger", Ref: "oci://reg.io/acme/ledger:1.0.0"}}}
	in, notes := ReadNetwork(c, "staging", read, nil)
	if len(in.Providers) != 0 || len(notes) != 1 || !strings.Contains(notes[0].Message, "names no digest") {
		t.Fatalf("%+v %v", in.Providers, notes)
	}
}

// TestPodLabels: a service's pods carry its own label and the label of
// each provider interface it requires; the patches label every workload's
// pod template, and PodLabelsOnly reads them back in pkg/delivery.
func TestPodLabels(t *testing.T) {
	got := PodLabels(NetworkInput{Service: checkout(), Providers: providers()})
	want := map[string]string{LabelService: "checkout", "to.pacto.trianalab.io/ledger-core-api": "true", "to.pacto.trianalab.io/audit": "true"}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%v", got)
		}
	}
	patches := PodLabelPatches(map[string]string{"a": "b"})
	if len(patches) != 5 || !strings.Contains(patches[0].(map[string]any)["patch"].(string), `"labels":{"a":"b"}`) ||
		!strings.Contains(patches[3].(map[string]any)["patch"].(string), `"apiVersion":"batch/v1","kind":"Job"`) ||
		!strings.Contains(patches[4].(map[string]any)["patch"].(string), `"jobTemplate":{"spec":{"template":{"metadata":{"labels":{"a":"b"}}}}}`) {
		t.Fatalf("%v", patches)
	}
}

// TestWouldDeny: each observed call the policies deny is a refusal naming
// it; with nothing observed the preview is partial; a call to itself is no
// edge.
func TestWouldDeny(t *testing.T) {
	flows := []Flow{{From: "checkout", To: "ledger", Port: 9090}, {From: "checkout", To: "audit"}, {From: "web", To: "checkout"},
		{From: "api", To: "checkout", Declared: true}, {From: "checkout", To: "checkout"}, {From: "checkout", To: "fraud"}}
	c := checkout()
	refused, notes := WouldDeny(flows, true, "environments.staging", deniedBy(c))
	var got []string
	for _, r := range refused {
		got = append(got, strings.SplitN(r.Message, ":", 3)[1])
	}
	if len(notes) != 0 || !slices.Equal(got, []string{" web to checkout", " checkout to fraud"}) {
		t.Fatalf("%v %v", got, notes)
	}
	if refused[0].Code != refusal.WouldDenyObservedFlow || (Flow{From: "a", To: "b", Port: 9090}).String() != "a to b:9090" {
		t.Fatalf("%v", refused[0])
	}
	if refused, notes := WouldDeny(nil, false, "at", deniedBy(c)); refused != nil || len(notes) != 1 || notes[0].Code != refusal.WouldDenyObservedFlow {
		t.Fatalf("%v %v", refused, notes)
	}
}

// networkMap is a platform map where staging denies by default and dev
// does not.
func networkMap() *PlatformMap {
	return &PlatformMap{Environments: []MapEnvironment{{Name: "staging", Limits: &EnvLimits{DefaultDeny: true}}, {Name: "dev"}}}
}

// TestServicePlanRendersItsNetwork: a service plan renders the
// NetworkPolicies of each environment it declares that denies by default,
// every object annotated with where it comes from; a provider interface
// with no port is NoPortForPolicy and an observed call no contract
// declares would be denied. With no platform map nothing denies.
func TestServicePlanRendersItsNetwork(t *testing.T) {
	provider := func(name, decl string) Block {
		return Block{Ref: Ref{Repo: "reg.io/acme/" + name, Digest: "sha256:" + name}, Kind: KindService, Name: name, Files: map[string][]byte{"pacto.yaml": []byte(decl)}}
	}
	reg := (&fakeRegistry{}).
		add(provider("ledger", "pactoVersion: \"2.6\"\nservice: {name: ledger, version: 1.0.0}\ninterfaces: [{name: api, type: openapi, ref: a.yaml}]\n")).
		add(provider("audit", "{not a contract"))
	decl := `pactoVersion: "2.6"
service: {version: 1.0.0}
environments: [{name: staging}, {name: dev}]
interfaces: [{name: api, type: openapi, ref: a.yaml, port: 8080}]
dependencies:
  - {name: ledger, ref: "oci://reg.io/acme/ledger@sha256:ledger", compatibility: ^1.0.0, required: true, requires: [{interface: api}]}
  - {name: audit, ref: "oci://reg.io/acme/audit@sha256:audit", compatibility: ^1.0.0, required: true}
  - {name: gone, ref: "oci://reg.io/acme/gone@sha256:gone", compatibility: ^1.0.0, required: true}
  - {name: stripe, external: true, version: "2025-01", required: true, cidrs: [203.0.113.0/24]}
configurations:
  - {name: db, ref: "oci://reg.io/acme/pg@sha256:pg", required: true}
`
	facts := Facts{Map: networkMap(), FlowsRead: true, Flows: []Flow{{From: "web", To: "orders"}}}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: decl}}, Registry: reg, Facts: func(context.Context) Facts { return facts }})
	p, _ := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "orders", Registry: "reg.io/acme"})
	var codes []string
	for _, r := range p.Refusals {
		codes = append(codes, string(r.Code)+"@"+r.Path)
	}
	if !slices.Equal(codes, []string{"NoPortForPolicy@dependencies.ledger", "WouldDenyObservedFlow@environments.staging"}) {
		t.Fatalf("%v", codes)
	}
	var paths []string
	for _, n := range p.Notes {
		paths = append(paths, n.Path)
	}
	if len(p.Render) != 5 || !slices.Equal(paths, []string{"dependencies.audit", "dependencies.gone", "configurations.db"}) {
		t.Fatalf("%d %v", len(p.Render), paths)
	}
	for _, o := range p.Render {
		meta := o["metadata"].(map[string]any)
		if meta["labels"].(map[string]any)[LabelEnvironment] != "staging" || meta["annotations"].(map[string]any)[AnnotationFrom] == nil {
			t.Fatalf("%v", meta)
		}
	}
	facts = Facts{}
	if p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "orders", Registry: "reg.io/acme"}); err != nil || p.Render != nil {
		t.Fatalf("no map: %v %v", p.Render, err)
	}
}

// documentPlanner answers a document plan with decl as its declarations.
type documentAt struct{ decl string }

func (d documentAt) Plan(context.Context, Change) (Plan, error) {
	return Plan{Declarations: []byte(d.decl), IntentDigest: "sha256:intent"}, nil
}

func (documentAt) Publish(context.Context, Plan, Approval) (Ref, error) { return Ref{}, nil }

// TestLadderTurningDefaultDenyOn: a ladder that turns defaultDeny on in an
// environment lists every observed call no contract declares as would be
// denied there, a call observed in another environment never; one already
// on, or one left off, lists none.
func TestLadderTurningDefaultDenyOn(t *testing.T) {
	decl := "environments:\n  - {name: staging, offerings: [], limits: {defaultDeny: true}}\n  - {name: dev, offerings: [], limits: {defaultDeny: true}}\n  - {name: qa, offerings: []}\nladders: []\n"
	facts := Facts{Map: networkMap(), FlowsRead: true, Flows: []Flow{{From: "web", To: "orders"}, {From: "api", To: "orders", Declared: true},
		{From: "cron", To: "orders", Environment: "qa"}}}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindLadder: documentAt{decl}}, Facts: func(context.Context) Facts { return facts }})
	p, _ := k.PlanChange(t.Context(), Change{Kind: KindLadder, Name: "map", Edit: &Edit{Values: map[string]any{}}})
	if len(p.Refusals) != 1 || p.Refusals[0].Path != "environments.dev.limits.defaultDeny" || !strings.Contains(p.Refusals[0].Message, "would be denied: web to orders") {
		t.Fatalf("%v", p.Refusals)
	}
}

// TestDenyNew: an environment the canvas adds denies by default; one that
// runs keeps its value.
func TestDenyNew(t *testing.T) {
	was := PlatformMap{Environments: []MapEnvironment{{Name: "dev"}}}
	next := PlatformMap{Environments: []MapEnvironment{{Name: "dev"}, {Name: "qa"}, {Name: "uat", Limits: &EnvLimits{NodeSelector: map[string]string{"a": "b"}}}}}
	got := next.DenyNew(was)
	if got.Denies("dev") || !got.Denies("qa") || !got.Denies("uat") || got.Environments[2].Limits.NodeSelector["a"] != "b" || next.Denies("qa") {
		t.Fatalf("%+v", got)
	}
}

// TestChangeOrigin: a change names the canvas as its origin, or none.
func TestChangeOrigin(t *testing.T) {
	if c, err := (ChangeArgs{Kind: "ladder", Origin: OriginCanvas}).Change(); err != nil || c.Origin != OriginCanvas {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := (ChangeArgs{Kind: "ladder", Origin: "cli"}).Change(); !refusedWith(err, refusal.ArgumentInvalid) {
		t.Fatal(err)
	}
}

// TestNetworkPolicyFollowsUses: a route's ingress comes from the pods of
// the service its use names, whatever environment or configuration the
// value adds, the same objects a bare gateway name renders.
func TestNetworkPolicyFollowsUses(t *testing.T) {
	render := func(value any) []Object {
		c := checkout()
		c.Configurations[0].Values["gateway"] = value
		objs, _, _ := Network(NetworkInput{Service: c, Environment: "staging", Providers: providers(), Endpoints: endpoints, Uses: map[string][]schemax.Slot{"public": gatewaySlots}, Routes: routes})
		return objs
	}
	want := render("edge-gw")
	for _, v := range []string{"edge-gw@ops", "edge-gw/gateway"} {
		if got := render(v); !reflect.DeepEqual(got, want) {
			t.Errorf("%s renders other objects", v)
		}
	}
	if reflect.DeepEqual(render("edge-gw@1.0.0"), want) || reflect.DeepEqual(render(7), want) {
		t.Error("a value that names no service still peers with its pods")
	}
}

// useFiles are the bundles a use is followed through: a collector
// offering whose backend uses otlp, an lgtm interface that serves otlp
// through its ingest route (and an offering implementing it, and one
// implementing that), a gRPC route offering whose gateway uses a gateway,
// a gateway interface serving on 443, an interface serving otlp with no
// route and one routing everything it serves.
var useFiles = bundles{
	"obs#pacto.yaml":   "pactoVersion: \"2.6\"\nservice: {name: observability, version: 2.1.0, offering: observability}\nconfigurations: [{name: provisioning, schema: s.json}]\n",
	"obs#s.json":       `{"properties":{"backend":{"type":"string","x-pacto-service":"otlp"},"fallback":{"type":"string","x-pacto-service":"otlp"}}}`,
	"lgtm#pacto.yaml":  "pactoVersion: \"2.6\"\nservice: {name: lgtm, version: 1.0.0}\ninterface: {serves: [{name: otlp, protocol: grpc, port: 4317, route: ingest.route}]}\n",
	"helm#pacto.yaml":  "pactoVersion: \"2.6\"\nservice: {name: lgtm-helm, version: 1.0.0, implements: {ref: 'lgtm@sha256:d', adapter: helm}}\n",
	"deep#pacto.yaml":  "pactoVersion: \"2.6\"\nservice: {name: deep, version: 1.0.0, implements: {ref: 'helm@sha256:d', adapter: deep}}\n",
	"grpc#pacto.yaml":  "pactoVersion: \"2.6\"\nservice: {name: grpc-route, version: 1.1.0, offering: grpc-route}\nconfigurations: [{name: provisioning, schema: s.json}]\n",
	"grpc#s.json":      `{"properties":{"backend":{"type":"object"},"gateway":{"type":"string","x-pacto-service":"gateway"}}}`,
	"gw#pacto.yaml":    "pactoVersion: \"2.6\"\nservice: {name: gateway, version: 1.1.0}\ninterface: {serves: [{name: gateway, protocol: http, port: 443, allow: any}]}\n",
	"otlp#pacto.yaml":  "pactoVersion: \"2.6\"\nservice: {name: otlp, version: 1.0.0}\ninterface: {serves: [{name: otlp, protocol: grpc, port: 4317, allow: any}]}\n",
	"relay#pacto.yaml": "pactoVersion: \"2.6\"\nservice: {name: relay, version: 1.0.0}\ninterface: {serves: [{name: otlp, protocol: grpc, port: 4317, route: via}, {name: gateway, protocol: http, port: 443, route: via}]}\n",
	"down":             "fail",
}

// useServices are the services a use names, read as a use resolves them.
func useServices(name string) (*contract.Contract, error) {
	cfg := func(name, ref string, values map[string]any) contract.Configuration {
		return contract.Configuration{Name: name, Ref: ref + "@sha256:d", Values: values}
	}
	route := func(to string) map[string]any { return map[string]any{"ingest": map[string]any{"route": to}} }
	services := map[string][]contract.Configuration{
		"stack":          {cfg("junk", "down", nil), cfg("ingest-route", "grpc", map[string]any{"gateway": "shared-gateway"}), cfg("lgtm", "helm", route("ingest-route"))},
		"shared-gateway": {cfg("gateway", "gw", nil)},
		"plain":          {cfg("edge", "gw", nil), cfg("deep", "deep", nil), cfg("collector", "otlp", nil)},
		"loop":           {cfg("g", "relay", map[string]any{"via": "r"}), cfg("r", "grpc", map[string]any{"gateway": "loop"})},
		"lost":           {cfg("lgtm", "lgtm", route("nowhere"))},
		"bare":           {cfg("lgtm", "lgtm", route("r")), cfg("r", "grpc", nil)},
	}
	if c, ok := services[name]; ok {
		return &contract.Contract{Service: contract.Service{Name: name}, Configurations: c}, nil
	}
	return nil, errors.New(name + " is not published")
}

// TestUseSendsThroughTheGateway: a data configuration whose use names a
// service (an otel-collector's backend) is no route, so it never asks for
// a port. When the used service serves through a route, its egress goes
// to that route's gateway on the port the gateway serves (one path from
// any environment, no shortcut to the used service's pods); else to the
// used service's pods on the port it serves. A use that does not resolve
// is a note and no egress.
func TestUseSendsThroughTheGateway(t *testing.T) {
	c := &contract.Contract{Service: contract.Service{Name: "checkout"}, Configurations: []contract.Configuration{
		{Name: "telemetry", Ref: "obs@sha256:d", Values: map[string]any{"backend": "stack@ops"}},
		{Name: "direct", Ref: "obs@sha256:d", Values: map[string]any{"backend": "plain", "fallback": "missing"}},
	}}
	in, notes := ReadNetwork(c, "staging", useFiles.read, useServices)
	if in.Routes["telemetry"] || len(in.Uses["telemetry"]) != 2 || len(notes) != 1 || notes[0].Path != "configurations.direct.values.fallback" ||
		!strings.Contains(notes[0].Message, "missing is not published") {
		t.Fatalf("%+v %v", in, notes)
	}
	if !reflect.DeepEqual(in.Sends, map[string][]Send{"telemetry": {{Service: "shared-gateway", Port: 443}}, "direct": {{Service: "plain", Port: 4317}}}) {
		t.Fatalf("%+v", in.Sends)
	}
	in.Endpoints = map[string]producer.Endpoint{"telemetry": {Port: 4317, Selector: map[string]string{"app": "collector"}}}
	objs, refused, _ := Network(in)
	if len(refused) != 0 {
		t.Fatalf("%v", refused)
	}
	var names []string
	for _, o := range objs {
		names = append(names, o["metadata"].(map[string]any)["name"].(string))
	}
	if !slices.Equal(names, []string{"checkout-dns", "checkout-to-telemetry", "checkout-uses-telemetry", "checkout-uses-direct"}) {
		t.Fatalf("%v", names)
	}
	egress := objs[2]["spec"].(map[string]any)["egress"]
	want := []any{map[string]any{"to": []any{(&network{in: in}).podsOf(map[string]string{LabelService: "shared-gateway"})}, "ports": []any{port(443, "")}}}
	if !reflect.DeepEqual(egress, want) {
		t.Fatalf("%v", egress)
	}
	for v, why := range map[string]string{
		"stack@1.0.0": "names version 1.0.0",
		"stack/junk":  "stack/junk holds no configuration that serves otlp",
		"loop":        "loop routes gateway through more than 4 routes",
		"lost":        "lost/lgtm names no configuration of lost at ingest.route",
		"bare":        "the route r of bare uses no service to send through",
	} {
		if _, err := sendsTo(v, "otlp", pinnedOnly(useFiles.read), useServices, maxRouteHops); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: %v", v, err)
		}
	}
}

// TestReadServiceAtHead: a use reads the service at the head of its
// repository; no head, an unreadable head and one that does not resolve
// are errors.
func TestReadServiceAtHead(t *testing.T) {
	svc := Block{Ref: Ref{Repo: "reg.io/acme/stack", Digest: "sha256:s"}, Kind: KindService, Name: "stack", Files: map[string][]byte{"pacto.yaml": []byte("pactoVersion: \"2.6\"\nservice: {name: stack, version: 1.0.0}\n")}}
	reg := (&fakeRegistry{}).add(svc)
	read := NewKernel(Options{Registry: reg}).readService(t.Context(), "reg.io/acme")
	if c, err := read("stack"); err != nil || c.Service.Name != "stack" {
		t.Fatalf("%v %v", c, err)
	}
	if _, err := read("gone"); err == nil || !strings.Contains(err.Error(), "reg.io/acme/gone holds no published revision") {
		t.Fatal(err)
	}
	reg.err = errors.New("down")
	if _, err := read("stack"); err == nil {
		t.Fatal("an unresolved head reads")
	}
	reg.headErr = errors.New("no head")
	if _, err := read("stack"); err == nil || err.Error() != "no head" {
		t.Fatal(err)
	}
}
