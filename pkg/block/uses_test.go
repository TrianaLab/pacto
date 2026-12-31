package block

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// contractPlanner answers every change with a plan whose declarations, or
// whose bundle content when content is set, are decl.
type contractPlanner struct {
	decl    string
	content bool
}

func (c contractPlanner) Plan(_ context.Context, _ Change) (Plan, error) {
	if c.content {
		return Plan{Content: map[string][]byte{"pacto.yaml": []byte(c.decl)}, IntentDigest: "sha256:intent"}, nil
	}
	return Plan{Declarations: []byte(c.decl), IntentDigest: "sha256:intent"}, nil
}

func (contractPlanner) Publish(_ context.Context, p Plan, _ Approval) (Ref, error) {
	return Ref{Repo: "reg.io/acme/" + p.Name, Digest: "sha256:out"}, nil
}

// failingRegistry fails to resolve the blocks of one repository.
type failingRegistry struct {
	*fakeRegistry
	repo string
}

func (f failingRegistry) Resolve(ctx context.Context, r Ref) (Block, error) {
	if r.Repo == f.repo {
		return Block{}, errors.New("unreachable")
	}
	return f.fakeRegistry.Resolve(ctx, r)
}

const (
	routeRef   = "oci://reg.io/acme/http-route:3.0.0@sha256:route"
	gatewayRef = "oci://reg.io/acme/gateway:1.0.0@sha256:gwo"
)

// gatewayService is a service contract owning one gateway configuration
// with one listener and values (a flow mapping's inner fields).
func gatewayService(name, values string) string {
	return gatewayAt(name, gatewayRef, values)
}

// gatewayAt is gatewayService with the configuration's ref.
func gatewayAt(name, ref, values string) string {
	return "pactoVersion: \"2.6\"\nservice: {name: " + name + ", version: 1.0.0}\nconfigurations:\n" +
		"  - {name: gateway, ref: \"" + ref + "\", configuration: provisioning, required: true, values: {listeners: [{protocol: http, port: 80, hostname: edge.acme.io}], " + values + "}}\n"
}

// routeService is orders with one route to gw, visibility given.
func routeService(gw, visibility string) string {
	return "pactoVersion: \"2.6\"\nservice: {name: orders, version: 1.0.0}\nconfigurations:\n" +
		"  - {name: route-" + gw + ", ref: \"" + routeRef + "\", configuration: provisioning, required: true, values: {gateway: " + gw +
		", interface: api, host: orders.apps.acme.io, visibility: " + visibility + "}}\n"
}

// gatewayIface is the gateway interface: family gateway, serving gateway
// to any service.
const gatewayIface = "pactoVersion: \"2.6\"\nservice: {name: gateway, version: 1.1.0}\n" +
	"interface: {apiVersion: catalog.acme.io/v1, kind: Gateway, xrd: xrd.yaml, category: network, family: gateway, outputs: {}, conditions: [Ready], creates: [], " +
	"serves: [{name: gateway, protocol: http, port: 443, allow: any}]}\n"

// gatewayRegistry holds the route and gateway offerings (the gateway one
// implementing the gateway interface) and the services edge-gw (with a
// certificate), bare-gw (with none), plain (owning no gateway), broken (no
// contract that parses) and web (listeners set on a configuration of
// another offering).
func gatewayRegistry() *fakeRegistry {
	route := Block{Ref: Ref{Repo: "reg.io/acme/http-route", Digest: "sha256:route"}, Kind: KindOffering, Name: "http-route",
		Params: schemax.Doc{"properties": map[string]any{"gateway": map[string]any{schemax.ServiceKeyword: "gateway"}}}}
	gw := Block{Ref: Ref{Repo: "reg.io/acme/gateway", Digest: "sha256:gwo"}, Kind: KindOffering, Name: "gateway", Files: map[string][]byte{"pacto.yaml": []byte(
		"pactoVersion: \"2.6\"\nservice: {name: gateway, version: 1.1.0, offering: gateway, implements: {ref: \"oci://reg.io/acme/gateway-iface:1.1.0@sha256:gwi\"}}\n")}}
	iface := Block{Ref: Ref{Repo: "reg.io/acme/gateway-iface", Digest: "sha256:gwi"}, Kind: KindInterface, Name: "gateway", Files: map[string][]byte{"pacto.yaml": []byte(gatewayIface)}}
	svc := func(name, decl string) Block {
		return Block{Ref: Ref{Repo: "reg.io/acme/" + name, Digest: "sha256:" + name}, Kind: KindService, Name: name, Files: map[string][]byte{"pacto.yaml": []byte(decl)}}
	}
	return (&fakeRegistry{}).add(route).add(gw).add(iface).
		add(svc("edge-gw", gatewayService("edge-gw", "class: public, tls: {certificate: edge-tls}"))).
		add(svc("bare-gw", gatewayService("bare-gw", "class: public"))).
		add(svc("plain", "pactoVersion: \"2.6\"\nservice: {name: plain, version: 1.0.0}\n")).
		add(svc("broken", "{not a contract")).
		add(svc("web", gatewayAt("web", routeRef, "class: public")))
}

func planRoute(t *testing.T, reg Resolver, decl string) (Plan, error) {
	t.Helper()
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: decl}}, Registry: reg})
	return k.PlanChange(t.Context(), Change{Kind: KindService, Name: "orders", Registry: "reg.io/acme"})
}

// TestUseResolvesAGatewayAcrossServices: a route's gateway names
// another service of the registry, which the kernel reads at the head of
// its repository and pins by digest: the plan's impact names it and its
// facts digest binds it, so a gateway that moves before publish makes the
// plan stale. A public route takes the gateway's certificate.
func TestUseResolvesAGatewayAcrossServices(t *testing.T) {
	reg := gatewayRegistry()
	p, err := planRoute(t, reg, routeService("edge-gw", "public"))
	if err != nil || p.FactsDigest == "" || len(p.Impact) != 1 || p.Impact[0].Service != "edge-gw" ||
		p.Impact[0].Why != "sends traffic to orders on this route; it does not change itself" {
		t.Fatalf("%+v %v", p, err)
	}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: routeService("edge-gw", "public")}}, Registry: reg})
	stale := k
	reg.add(Block{Ref: Ref{Repo: "reg.io/acme/edge-gw", Digest: "sha256:moved"}, Kind: KindService, Name: "edge-gw",
		Files: map[string][]byte{"pacto.yaml": []byte(gatewayService("edge-gw", "class: public, tls: {certificate: edge-tls}"))}})
	if _, err := k.Publish(t.Context(), p, Approval{}); !refusedWith(err, refusal.PlanStale) {
		t.Fatalf("a gateway that moved: %v", err)
	}
	// The same route from a bundle's content.
	k = NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: routeService("edge-gw", "internal"), content: true}}, Registry: reg})
	if p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "oci://reg.io/acme/orders"}); err != nil || len(p.Impact) != 1 {
		t.Fatalf("a bundle's route: %+v %v", p, err)
	}
	reg.order = slices.DeleteFunc(reg.order, func(key string) bool { return strings.HasPrefix(key, "reg.io/acme/edge-gw@") })
	if _, err := stale.Publish(t.Context(), p, Approval{}); !refusedWith(err, refusal.GatewayUnknown) {
		t.Fatalf("a gateway gone before publish: %v", err)
	}
}

// TestUseGatewayRefusals: a gateway the registry does not hold, a
// service that owns no gateway configuration, a public route through a
// gateway with no certificate and a gateway that cannot be read are
// refused; a contract that does not parse and a value no x-pacto-service
// closes name no gateway.
func TestUseGatewayRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		reg  Resolver
		decl string
		code refusal.Code
	}{
		"missing":              {gatewayRegistry(), routeService("nowhere", "internal"), refusal.GatewayUnknown},
		"no gateway":           {gatewayRegistry(), routeService("plain", "internal"), refusal.GatewayUnknown},
		"no contract":          {gatewayRegistry(), routeService("broken", "internal"), refusal.GatewayUnknown},
		"listeners of a route": {gatewayRegistry(), routeService("web", "internal"), refusal.GatewayUnknown},
		"no tls":               {gatewayRegistry(), routeService("bare-gw", "public"), refusal.PublicRouteWithoutTLS},
		"head unread":          {&fakeRegistry{blocks: gatewayRegistry().blocks, order: gatewayRegistry().order, headErr: errors.New("down")}, routeService("edge-gw", "internal"), refusal.RegistryUnreadable},
		"unresolvable":         {failingRegistry{gatewayRegistry(), "reg.io/acme/edge-gw"}, routeService("edge-gw", "internal"), refusal.RegistryUnreadable},
		"internal, ok":         {gatewayRegistry(), routeService("bare-gw", "internal"), ""},
		"not a service":        {gatewayRegistry(), strings.Replace(routeService("edge-gw", "public"), routeRef, gatewayRef, 1), ""},
		"accept record":        {gatewayRegistry(), `{"accepted": true}`, ""},
		"offering unread":      {gatewayRegistry(), strings.Replace(routeService("edge-gw", "public"), routeRef, "oci://reg.io/acme/nowhere:1.0.0@sha256:none", 1), ""},
	} {
		_, err := planRoute(t, tc.reg, tc.decl)
		if tc.code == "" && err != nil || tc.code != "" && !refusedWith(err, tc.code) {
			t.Errorf("%s: %v, want %q", name, err, tc.code)
		}
	}
}

// TestGatewayPlanListsTheUsesBehindIt: a plan of a gateway service lists
// every route its uses name in the impact; a service that owns no gateway
// reads no gateway uses, only its own users once, for the impact's
// completeness (Kernel.readImpact); a gateway plan reads its users once,
// shared by the routes it lists and its impact (withUsesMemo).
func TestGatewayPlanListsTheUsesBehindIt(t *testing.T) {
	read := 0
	uses := func(_ context.Context, kind Kind, r Ref) ([]Use, error) {
		if r.Repo == "reg.io/acme/orders" {
			return nil, nil // the impact read of the service that owns no gateway
		}
		read++
		if kind != KindService || r.Repo != "reg.io/acme/edge-gw" {
			t.Errorf("uses of %s %s", kind, r.Repo)
		}
		return []Use{{Service: "orders", Via: "route-edge.gateway", Serves: "gateway"}, {Service: "billing"}}, nil
	}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: gatewayService("edge-gw", "class: internal")}},
		Registry: gatewayRegistry(), Uses: uses})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "edge-gw", Registry: "reg.io/acme"})
	if err != nil || len(p.Impact) != 1 || p.Impact[0].Service != "orders" || p.Impact[0].Why != "orders uses edge-gw at route-edge.gateway" || read != 1 {
		t.Fatalf("%+v %v", p.Impact, err)
	}
	k = NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: routeService("edge-gw", "internal")}},
		Registry: gatewayRegistry(), Uses: uses})
	if _, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "orders", Registry: "reg.io/acme"}); err != nil || read != 1 {
		t.Fatalf("a service owning no gateway: %v, %d reads", err, read)
	}
}

// TestGatewayInUseNamesItsUses: deleting a gateway service routes still
// use is refused with the uses counted.
func TestGatewayInUseNamesItsUses(t *testing.T) {
	for n, want := range map[int]string{1: "1 configuration still uses edge-gw (orders route-a)", 3: "3 configurations still use edge-gw (orders route-a, orders route-b and orders route-c)"} {
		var uses []Use
		for _, r := range []string{"route-a", "route-b", "route-c"}[:n] {
			uses = append(uses, Use{Service: "orders", Place: "orders " + r, Via: r + ".gateway"})
		}
		k := NewKernel(Options{Planners: map[Kind]Planner{KindService: &fakePlanner{}},
			Uses: func(context.Context, Kind, Ref) ([]Use, error) { return uses, nil }})
		_, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "edge-gw", Registry: "reg.io/acme", Action: ActionDelete})
		var r *refusal.Refusal
		if !errors.As(err, &r) || r.Code != refusal.VersionInUse || !strings.HasPrefix(r.Message, want+": point them at another service") {
			t.Errorf("%d routes: %v", n, err)
		}
	}
	if usesStill([]Use{{Service: "orders"}}, "edge-gw") != "" {
		t.Error("a consumer counted as a use")
	}
}

func refusedWith(err error, code refusal.Code) bool {
	var r *refusal.Refusal
	return errors.As(err, &r) && r.Code == code
}

// obsIface is an interface serving otlp to the services its ingest.allow
// list names: a user-made block, which no kernel code names.
const obsIface = "pactoVersion: \"2.6\"\nservice: {name: telemetry-store, version: 1.0.0}\n" +
	"interface: {apiVersion: catalog.acme.io/v1, kind: Store, xrd: xrd.yaml, category: observability, family: telemetry, outputs: {}, conditions: [Ready], creates: [], " +
	"serves: [{name: otlp, protocol: grpc, port: 4317, allow: ingest.allow}]}\n"

// obsService is a service named name in environments ops and dev whose
// configurations, by name, each serve otlp with the allow list given.
func obsService(name string, allow string, cfgs ...string) string {
	out := "pactoVersion: \"2.6\"\nservice: {name: " + name + ", version: 1.0.0, domain: platform}\nenvironments: [{name: ops}, {name: dev}]\nconfigurations:\n"
	for _, c := range cfgs {
		out += "  - {name: " + c + ", ref: \"oci://reg.io/acme/telemetry-store:1.0.0@sha256:obs\", required: true, values: {ingest: {allow: [" + allow + "]}}}\n"
	}
	return out
}

// checkoutService is payments/checkout in environments prod and dev with
// one collector whose backend is backend.
func checkoutService(backend string) string {
	return "pactoVersion: \"2.6\"\nservice: {name: checkout, version: 1.0.0, domain: payments}\nenvironments: [{name: prod}, {name: dev}]\nconfigurations:\n" +
		"  - {name: telemetry, ref: 'oci://reg.io/acme/collector:1.0.0@sha256:col', required: true, values: {backend: \"" + backend + "\"}}\n"
}

// otlpRegistry holds the collector offering (backend uses otlp), the
// telemetry-store interface and the services obs-platform (serving otlp
// to payments/checkout and payments/checkout@dev), obs-two (two
// configurations serving otlp) and plain (serving nothing).
func otlpRegistry() *fakeRegistry {
	reg := gatewayRegistry()
	svc := func(name, decl string) Block {
		return Block{Ref: Ref{Repo: "reg.io/acme/" + name, Digest: "sha256:" + name}, Kind: KindService, Name: name, Files: map[string][]byte{"pacto.yaml": []byte(decl)}}
	}
	return reg.add(Block{Ref: Ref{Repo: "reg.io/acme/collector", Digest: "sha256:col"}, Kind: KindOffering, Name: "collector",
		Params: schemax.Doc{"properties": map[string]any{"backend": map[string]any{schemax.ServiceKeyword: "otlp"}}}}).
		add(Block{Ref: Ref{Repo: "reg.io/acme/telemetry-store", Digest: "sha256:obs"}, Kind: KindInterface, Name: "telemetry-store", Files: map[string][]byte{"pacto.yaml": []byte(obsIface)}}).
		add(svc("obs-platform", obsService("obs-platform", "payments/checkout, payments/checkout@dev, payments/checkout@prod", "stack"))).
		add(svc("obs-two", obsService("obs-two", "payments/checkout", "stack", "spare")))
}

// planUse plans checkout with backend set to backend over otlpRegistry.
func planUse(t *testing.T, backend string) (Plan, error) {
	t.Helper()
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: checkoutService(backend)}}, Registry: otlpRegistry()})
	return k.PlanChange(t.Context(), Change{Kind: KindService, Name: "checkout", Registry: "reg.io/acme"})
}

func TestParseUseValue(t *testing.T) {
	for v, want := range map[string]UseValue{
		"obs-platform@ops": {Service: "obs-platform", Environment: "ops"},
		"obs/stack":        {Service: "obs", Configuration: "stack"},
		"obs/stack@dev":    {Service: "obs", Configuration: "stack", Environment: "dev"},
		"obs":              {Service: "obs"},
	} {
		if got, err := ParseUseValue(v); err != nil || got != want || got.String() != v {
			t.Errorf("%s: %+v %v", v, got, err)
		}
	}
	if _, err := ParseUseValue("obs@1.2.0"); err == nil || !strings.Contains(err.Error(), "an environment name goes after @; the use pins the revision itself") {
		t.Errorf("a version: %v", err)
	}
	for _, v := range []string{"", "obs@", "obs/", "/stack", "obs/a/b", "obs@a@b"} {
		if _, err := ParseUseValue(v); err == nil {
			t.Errorf("%q parsed", v)
		}
	}
}

// TestUseNamesAServiceThatServesNothing: a use naming a service that
// serves nothing by the slot's name, or no service at all, names the
// services that do; a value that does not parse is refused at its path.
func TestUseNamesAServiceThatServesNothing(t *testing.T) {
	for v, want := range map[string]string{
		"plain":              "the value names plain, which serves no otlp: name a service that serves otlp: obs-platform, obs-two",
		"nowhere":            "the value names nowhere, which reg.io/acme does not hold: name a service that serves otlp: obs-platform, obs-two",
		"obs-platform/spare": "the value names obs-platform/spare, which serves no otlp",
		"obs@1.0.0":          "an environment name goes after @",
	} {
		_, err := planUse(t, v)
		var r *refusal.Refusal
		if !errors.As(err, &r) || r.Code != refusal.ParameterOutOfRange || r.Path != "configurations.telemetry.values.backend" || !strings.Contains(r.Message, want) {
			t.Errorf("%s: %v", v, err)
		}
	}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: checkoutService("plain")}}, Registry: gatewayRegistry().add(Block{Ref: Ref{Repo: "reg.io/acme/collector", Digest: "sha256:col"}, Kind: KindOffering,
		Params: schemax.Doc{"properties": map[string]any{"backend": map[string]any{schemax.ServiceKeyword: "otlp"}}}})})
	if _, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "checkout", Registry: "reg.io/acme"}); err == nil || !strings.Contains(err.Error(), "no service of reg.io/acme serves otlp yet") {
		t.Errorf("no server: %v", err)
	}
}

// TestUseAmbiguousServedNameAsksForConfiguration: a service with two
// configurations that serve the name asks for the one the use means; a
// value naming one resolves.
func TestUseAmbiguousServedNameAsksForConfiguration(t *testing.T) {
	_, err := planUse(t, "obs-two")
	var r *refusal.Refusal
	if !errors.As(err, &r) || r.Code != refusal.ParameterOutOfRange || !strings.Contains(r.Message, "obs-two has 2 configurations that serve otlp (stack, spare): write obs-two/<configuration>") {
		t.Fatalf("%v", err)
	}
	if p, err := planUse(t, "obs-two/spare"); err != nil || len(p.Impact) != 1 || !strings.Contains(p.Impact[0].Why, "pins it at sha256:obs-two") {
		t.Fatalf("named: %+v %v", p.Impact, err)
	}
}

// TestUseResolvesInTheNamedEnvironment: a use with @ resolves the service
// in that environment and pins its head digest; an environment the
// service does not run in is refused.
func TestUseResolvesInTheNamedEnvironment(t *testing.T) {
	p, err := planUse(t, "obs-platform@ops")
	if err != nil || p.FactsDigest == "" || len(p.Impact) != 1 || p.Impact[0].Service != "obs-platform" ||
		p.Impact[0].Why != "obs-platform serves otlp to configuration telemetry of checkout; the plan pins it at sha256:obs-platform" {
		t.Fatalf("%+v %v", p.Impact, err)
	}
	if _, err := planUse(t, "obs-platform@qa"); err == nil || !strings.Contains(err.Error(), "obs-platform runs in no environment qa") {
		t.Fatalf("qa: %v", err)
	}
}

// TestUseOfAUserMadeOfferingNeedsNoCode: a test-only offering whose core
// uses metrics resolves against a service whose interface serves metrics,
// with no kernel code naming either.
func TestUseOfAUserMadeOfferingNeedsNoCode(t *testing.T) {
	iface := strings.ReplaceAll(obsIface, "otlp", "metrics")
	reg := otlpRegistry().
		add(Block{Ref: Ref{Repo: "reg.io/acme/scraper", Digest: "sha256:scr"}, Kind: KindOffering, Name: "scraper",
			Params: schemax.Doc{"properties": map[string]any{"sink": map[string]any{"properties": map[string]any{"to": map[string]any{schemax.ServiceKeyword: "metrics"}}}}}}).
		add(Block{Ref: Ref{Repo: "reg.io/acme/metrics-store", Digest: "sha256:ms"}, Kind: KindInterface, Files: map[string][]byte{"pacto.yaml": []byte(iface)}}).
		add(Block{Ref: Ref{Repo: "reg.io/acme/vm", Digest: "sha256:vm"}, Kind: KindService, Files: map[string][]byte{"pacto.yaml": []byte(
			strings.ReplaceAll(obsService("vm", "payments/checkout", "store"), "telemetry-store:1.0.0@sha256:obs", "metrics-store:1.0.0@sha256:ms"))}})
	decl := "pactoVersion: \"2.6\"\nservice: {name: checkout, version: 1.0.0, domain: payments}\nconfigurations:\n" +
		"  - {name: scrape, required: true, ref: 'oci://reg.io/acme/scraper:1.0.0@sha256:scr', values: {sink: {to: vm}}}\n"
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: decl}}, Registry: reg})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "checkout", Registry: "reg.io/acme"})
	if err != nil || len(p.Impact) != 1 || p.Impact[0].Why != "vm serves metrics to configuration scrape of checkout; the plan pins it at sha256:vm" {
		t.Fatalf("%+v %v", p.Impact, err)
	}
}

func TestAllowAnyAdmitsEveryService(t *testing.T) {
	open := contract.InterfaceServe{Name: "gateway", Allow: contract.ServeAllowAny}
	if !Admits(open, nil, "edge-gw", "payments", "checkout", "prod", "ops") || !Admits(open, nil, "edge-gw", "", "", "", "") {
		t.Fatal("allow any refused a service")
	}
}

// TestNoAllowServesOnlyItsOwnService: a serves entry with no allow admits
// only its own service; a use from another is UseNotAllowed at its path.
func TestNoAllowServesOnlyItsOwnService(t *testing.T) {
	own := contract.InterfaceServe{Name: "otlp"}
	if !Admits(own, nil, "checkout", "payments", "checkout", "prod", "prod") || Admits(own, nil, "obs-platform", "payments", "checkout", "prod", "prod") {
		t.Fatal("no allow admitted another service, or refused its own")
	}
	reg := otlpRegistry().
		add(Block{Ref: Ref{Repo: "reg.io/acme/private-store", Digest: "sha256:priv"}, Kind: KindInterface, Files: map[string][]byte{"pacto.yaml": []byte(strings.Replace(obsIface, ", allow: ingest.allow", "", 1))}}).
		add(Block{Ref: Ref{Repo: "reg.io/acme/obs-private", Digest: "sha256:obs-private"}, Kind: KindService, Files: map[string][]byte{"pacto.yaml": []byte(
			strings.ReplaceAll(obsService("obs-private", "payments/checkout", "stack"), "telemetry-store:1.0.0@sha256:obs", "private-store:1.0.0@sha256:priv"))}})
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: checkoutService("obs-private")}}, Registry: reg})
	_, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "checkout", Registry: "reg.io/acme"})
	var r *refusal.Refusal
	if !errors.As(err, &r) || r.Code != refusal.UseNotAllowed || r.Path != "configurations.telemetry.values.backend" {
		t.Fatalf("%v", err)
	}
}

// allowPlan plans checkout, running in envs, with backend over a registry
// holding obs-x, whose allow list is allow.
func allowPlan(t *testing.T, allow, backend, envs string) error {
	t.Helper()
	reg := otlpRegistry().add(Block{Ref: Ref{Repo: "reg.io/acme/obs-x", Digest: "sha256:obs-x"}, Kind: KindService, Files: map[string][]byte{"pacto.yaml": []byte(obsService("obs-x", allow, "stack"))}})
	decl := strings.Replace(checkoutService(backend), "[{name: prod}, {name: dev}]", envs, 1)
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: decl}}, Registry: reg})
	_, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "checkout", Registry: "reg.io/acme"})
	return err
}

func TestAllowEntryAdmitsSameEnvironment(t *testing.T) {
	if err := allowPlan(t, "payments/checkout", "obs-x", "[{name: prod}]"); err != nil {
		t.Fatal(err)
	}
	if err := allowPlan(t, "payments/checkout", "obs-x@ops", "[]"); !refusedWith(err, refusal.UseNotAllowed) {
		t.Fatalf("a consumer with no environment reaching ops: %v", err)
	}
}

// TestAllowEntryNeverAdmitsAnotherEnvironment: a same-environment entry
// never admits a use reaching another environment; an entry naming the
// consumer's environment does.
func TestAllowEntryNeverAdmitsAnotherEnvironment(t *testing.T) {
	if err := allowPlan(t, "payments/checkout", "obs-x@ops", "[{name: dev}]"); !refusedWith(err, refusal.UseNotAllowed) {
		t.Fatalf("same-environment entry: %v", err)
	}
	if err := allowPlan(t, "payments/checkout@dev", "obs-x@ops", "[{name: dev}]"); err != nil {
		t.Fatalf("entry for dev: %v", err)
	}
	if err := allowPlan(t, "payments/checkout@dev, billing/checkout@prod, 7, '*/checkout'", "obs-x@ops", "[{name: dev}, {name: prod}]"); !refusedWith(err, refusal.UseNotAllowed) {
		t.Fatalf("another domain's entry: %v", err)
	}
}

func TestUseNotAllowedMessage(t *testing.T) {
	err := allowPlan(t, "payments/checkout@dev", "obs-x", "[{name: prod}]")
	var r *refusal.Refusal
	if !errors.As(err, &r) || r.Message != "obs-x does not allow payments/checkout in prod" {
		t.Fatalf("%v", err)
	}
	if err := allowPlan(t, "payments/checkout@dev", "obs-x", "[]"); !errors.As(err, &r) || r.Message != "obs-x does not allow payments/checkout" {
		t.Fatalf("no environment: %v", err)
	}
	decl := strings.Replace(checkoutService("obs-x"), ", domain: payments", "", 1)
	reg := otlpRegistry().add(Block{Ref: Ref{Repo: "reg.io/acme/obs-x", Digest: "sha256:obs-x"}, Kind: KindService, Files: map[string][]byte{"pacto.yaml": []byte(obsService("obs-x", "payments/checkout", "stack"))}})
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: decl}}, Registry: reg})
	if _, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "checkout", Registry: "reg.io/acme"}); !errors.As(err, &r) || r.Message != "obs-x does not allow checkout in prod" {
		t.Fatalf("no domain: %v", err)
	}
}

func TestAllowEntryTenant(t *testing.T) {
	for in, want := range map[string]string{"payments/checkout": "payments.checkout", "payments/checkout@dev": "payments.checkout.dev"} {
		if e, err := ParseAllowEntry(in); err != nil || e.Tenant() != want {
			t.Errorf("%s: %+v %v", in, e, err)
		}
	}
	for _, in := range []string{"payments/*", "*/checkout", "payments", "payments/checkout@", "payments/checkout@*", "Payments/checkout"} {
		if _, err := ParseAllowEntry(in); err == nil {
			t.Errorf("%s parsed", in)
		}
	}
}

// TestInterfaceOfUnread: a ref that names nothing, does not resolve, does
// not parse or implements nothing serves nothing.
func TestInterfaceOfUnread(t *testing.T) {
	reg := (&fakeRegistry{}).
		add(Block{Ref: Ref{Repo: "reg.io/acme/bad", Digest: "sha256:bad"}, Files: map[string][]byte{"pacto.yaml": []byte("{not")}}).
		add(Block{Ref: Ref{Repo: "reg.io/acme/lone", Digest: "sha256:lone"}, Files: map[string][]byte{"pacto.yaml": []byte("pactoVersion: \"2.6\"\nservice: {name: lone, version: 1.0.0}\n")}}).
		add(Block{Ref: Ref{Repo: "reg.io/acme/loop", Digest: "sha256:loop"}, Files: map[string][]byte{"pacto.yaml": []byte(
			"pactoVersion: \"2.6\"\nservice: {name: loop, version: 1.0.0, implements: {ref: 'oci://reg.io/acme/loop:1.0.0@sha256:loop'}}\n")}})
	k := NewKernel(Options{Registry: reg})
	for _, ref := range []string{"", "oci://reg.io/acme/none:1.0.0@sha256:x", "oci://reg.io/acme/bad:1.0.0@sha256:bad", "oci://reg.io/acme/lone:1.0.0@sha256:lone", "oci://reg.io/acme/loop:1.0.0@sha256:loop"} {
		if got := k.interfaceOf(t.Context(), ref); got == nil || got.Serves != nil {
			t.Errorf("%q: %+v", ref, got)
		}
	}
}

// TestOfferingSlotsUnread: an offering whose contract, configuration or
// schema does not read has no slots.
func TestOfferingSlotsUnread(t *testing.T) {
	cfg := contract.Configuration{Name: "route", Ref: "rt@sha256:d"}
	offering := "pactoVersion: \"2.6\"\nservice: {name: http-route, version: 1.0.0, offering: http-route}\nconfigurations: [{name: provisioning, schema: s.json}]\n"
	for name, b := range map[string]bundles{
		"contract":      {"rt": "fail"},
		"configuration": {"rt#pacto.yaml": "pactoVersion: \"2.6\"\nservice: {name: http-route, version: 1.0.0, offering: http-route}\n"},
		"schema":        {"rt#pacto.yaml": offering, "rt#s.json": "fail"},
	} {
		read := b.read
		if name == "schema" {
			read = func(ref, file string) ([]byte, error) {
				if file == "s.json" {
					return nil, errors.New("unreachable")
				}
				return b.read(ref, file)
			}
		}
		if got, isRoute := offeringSlots(cfg, read); got != nil || isRoute {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// partRouteRegistry is otlpRegistry with a stack interface serving otlp
// over grpc through the route its ingest.route names, and route offerings
// grpc-route and http-route (both declaring backend) and old-grpc (none).
func partRouteRegistry() *fakeRegistry {
	route := func(name, digest string, backend bool) Block {
		props := map[string]any{"interface": map[string]any{schemax.InterfaceKeyword: "port"}}
		if backend {
			props[schemax.BackendProperty] = map[string]any{"type": "object"}
		}
		return Block{Ref: Ref{Repo: "reg.io/acme/" + digest, Digest: "sha256:" + digest}, Kind: KindOffering, Name: name, Params: schemax.Doc{"properties": props}}
	}
	iface := strings.Replace(obsIface, "allow: ingest.allow", "route: ingest.route", 1)
	return otlpRegistry().add(route("grpc-route", "grpc", true)).add(route("http-route", "http", true)).add(route("grpc-route", "old", false)).
		add(Block{Ref: Ref{Repo: "reg.io/acme/stack", Digest: "sha256:stack"}, Kind: KindInterface, Files: map[string][]byte{"pacto.yaml": []byte(iface)}})
}

// planPartRoute plans obs-platform with lgtm, whose ingest.route names
// ingest-route, a route of the offering at digest with values.
func planPartRoute(t *testing.T, digest, values string) error {
	t.Helper()
	decl := "pactoVersion: \"2.6\"\nservice: {name: obs-platform, version: 1.0.0}\nconfigurations:\n" +
		"  - {name: lgtm, required: true, ref: 'oci://reg.io/acme/stack:1.0.0@sha256:stack', values: {ingest: {route: ingest-route}}}\n" +
		"  - {name: ingest-route, required: true, ref: 'oci://reg.io/acme/" + digest + ":1.0.0@sha256:" + digest + "', values: {" + values + "}}\n"
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: decl}}, Registry: partRouteRegistry()})
	_, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "obs-platform", Registry: "reg.io/acme"})
	return err
}

func TestPartRouteWithInterfaceIsRefused(t *testing.T) {
	err := planPartRoute(t, "grpc", "interface: api")
	var r *refusal.Refusal
	if !errors.As(err, &r) || r.Code != refusal.ParameterOutOfRange || r.Path != "configurations.ingest-route.values.interface" ||
		!strings.Contains(r.Message, "this route is part of lgtm and sends to its otlp; remove interface") {
		t.Fatalf("%v", err)
	}
	if err := planPartRoute(t, "grpc", "host: otlp.obs.example.io"); err != nil {
		t.Fatalf("a part route with no interface: %v", err)
	}
	if err := planPartRoute(t, "grpc", "backend: {claim: other, serves: x, port: 1}"); err == nil || !strings.Contains(err.Error(), "Pacto sets backend") {
		t.Fatalf("a backend written by hand: %v", err)
	}
}

// TestPartRouteMustFitTheServedProtocol: an http-route named by a grpc
// serves entry, and a route offering that declares no backend, are refused.
func TestPartRouteMustFitTheServedProtocol(t *testing.T) {
	for digest, want := range map[string]string{
		"http": "this route is part of lgtm and sends to its otlp, which speaks grpc: http-route cannot carry it",
		"old":  "grpc-route declares no backend to send there",
	} {
		err := planPartRoute(t, digest, "")
		var r *refusal.Refusal
		if !errors.As(err, &r) || r.Code != refusal.ParameterOutOfRange || r.Path != "configurations.ingest-route.ref" || !strings.Contains(r.Message, want) {
			t.Errorf("%s: %v", digest, err)
		}
	}
	// A route whose ref does not read is no part route's to refuse.
	if err := planPartRoute(t, "missing", ""); err != nil && strings.Contains(err.Error(), "part of lgtm") {
		t.Errorf("unread: %v", err)
	}
}

// TestPublicRouteTakesItsOwnCertificate: a public route that names its own
// certificate may attach to a gateway that has none.
func TestPublicRouteTakesItsOwnCertificate(t *testing.T) {
	decl := strings.Replace(routeService("bare-gw", "public"), "visibility: public}", "visibility: public, tls: {certificate: orders-cert}}", 1)
	if _, err := planRoute(t, gatewayRegistry(), decl); err != nil {
		t.Fatalf("%v", err)
	}
	if _, err := planRoute(t, gatewayRegistry(), routeService("bare-gw", "public")); !refusedWith(err, refusal.PublicRouteWithoutTLS) {
		t.Fatalf("no certificate on either: %v", err)
	}
}

// TestHostsDisagreeRefusesThePlan: a service plan whose route names a
// certificate for another host is HostsDisagree at the certificate's host;
// a configuration with no ref or whose offering does not read is left out.
func TestHostsDisagreeRefusesThePlan(t *testing.T) {
	net := Block{Ref: Ref{Repo: "reg.io/acme/net", Digest: "sha256:net"}, Kind: KindOffering, Name: "net", Params: schemax.Doc{"properties": map[string]any{
		"tls": map[string]any{"properties": map[string]any{"certificate": map[string]any{schemax.DependencyKeyword: "net"}}}}}}
	decl := "pactoVersion: \"2.6\"\nservice: {name: shop, version: 1.0.0}\nenvironments: [{name: prod, file: prod.yaml}]\nconfigurations:\n" +
		"  - {name: route, required: true, ref: 'oci://reg.io/acme/net:1.0.0@sha256:net', values: {host: shop.example.io, tls: {certificate: cert}}}\n" +
		"  - {name: cert, required: true, ref: 'oci://reg.io/acme/net:1.0.0@sha256:net', values: {host: other.example.io}}\n" +
		"  - {name: plain, required: true}\n  - {name: gone, required: true, ref: 'oci://reg.io/acme/gone:1.0.0@sha256:gone'}\n"
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: decl}}, Registry: (&fakeRegistry{}).add(net)})
	_, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "shop", Registry: "reg.io/acme"})
	var r *refusal.Refusal
	if !errors.As(err, &r) || r.Code != refusal.HostsDisagree || r.Path != "configurations.cert.values.host" {
		t.Fatalf("%v", err)
	}
}

// TestRouteServesNoEnvironment: once Runs reads where both run, a route
// through a gateway that runs in no environment the service runs in is the
// note RouteServesNoEnvironment naming whom to ask; one shared environment,
// a side that runs nowhere yet or no Runs port judges nothing.
func TestRouteServesNoEnvironment(t *testing.T) {
	reg := gatewayRegistry()
	reg.add(Block{Ref: Ref{Repo: "reg.io/acme/team-gw", Digest: "sha256:team-gw"}, Kind: KindService, Name: "team-gw",
		Files: map[string][]byte{"pacto.yaml": []byte(strings.Replace(gatewayService("team-gw", "class: internal"), "version: 1.0.0}", "version: 1.0.0, owner: {team: team-b}}", 1))}})
	plan := func(runs map[string][]string, gw string) []Note {
		t.Helper()
		o := Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: routeService(gw, "internal")}}, Registry: reg}
		if runs != nil {
			o.Runs = func(_ context.Context, repo string) []string { return runs[repo] }
		}
		p, err := NewKernel(o).PlanChange(t.Context(), Change{Kind: KindService, Name: "orders", Registry: "reg.io/acme"})
		if err != nil {
			t.Fatal(err)
		}
		// the prerequisites the route also needs (a gateway certificate) are TestPlanPrerequisites'
		return slices.DeleteFunc(p.Notes, func(n Note) bool { return n.Code != refusal.RouteServesNoEnvironment })
	}
	apart := map[string][]string{"reg.io/acme/team-gw": {"dev", "staging"}, "reg.io/acme/edge-gw": {"dev"}, "reg.io/acme/orders": {"test", "prod"}}
	n := plan(apart, "team-gw")
	if len(n) != 1 || n[0].Code != refusal.RouteServesNoEnvironment || n[0].Path != "configurations.route-team-gw.values.gateway" ||
		n[0].Message != "route route-team-gw goes through team-gw, which runs only in dev, staging, while orders runs in test, prod: the route would answer nowhere" ||
		n[0].Next != "ask team-b to run team-gw in test, prod, or route through a gateway that runs there" {
		t.Fatalf("apart: %+v", n)
	}
	if n := plan(apart, "edge-gw"); len(n) != 1 || !strings.HasPrefix(n[0].Next, "ask the team that runs edge-gw ") {
		t.Fatalf("no owner: %+v", n)
	}
	for name, runs := range map[string]map[string][]string{
		"shared":         {"reg.io/acme/team-gw": {"dev", "prod"}, "reg.io/acme/orders": {"test", "prod"}},
		"service unread": {"reg.io/acme/team-gw": {"dev"}},
		"no port":        nil,
	} {
		if n := plan(runs, "team-gw"); len(n) != 0 {
			t.Errorf("%s: %+v", name, n)
		}
	}
}

// TestPublicRouteWithoutTLSNext: the refusal names the gateway's owner and
// the edit that fixes it, a certificate attached to the gateway's own
// configuration, and the golden path that makes a gateway with one (cold
// test r11 C28).
func TestPublicRouteWithoutTLSNext(t *testing.T) {
	r := publicRouteWithoutTLS("web", "edge", "gateway", "platform")
	if r.Subject != "edge" || !strings.Contains(r.Message, "team platform adds one to edge") || !strings.Contains(r.Message, GatewayGoldenPath) ||
		r.CLI != "pacto block plan service/edge --set 'add_configuration_refs=[...]' --attach edge-tls=gateway" ||
		!strings.HasPrefix(r.MCP, `pacto_block_plan {"kind":"service","name":"edge"`) || !strings.Contains(r.MCP, `"attach":[{"attachable":"edge-tls","target":"gateway"}]`) {
		t.Fatalf("%+v", r)
	}
	if r := publicRouteWithoutTLS("web", "edge", "gateway", ""); !strings.Contains(r.Message, "the owner of edge adds one") {
		t.Fatal(r.Message)
	}
}

// TestMissingGatewayNamesThePinnedGoldenPath (cold test r13 C30): a route
// through a gateway the registry does not hold names, as its next step on
// the CLI and over MCP, the shared-gateway golden path pinned at the
// digest the registry holds; with none held it says where to list it.
// pacto validate answers the same refusal through RouteRefusals.
func TestMissingGatewayNamesThePinnedGoldenPath(t *testing.T) {
	reg := gatewayRegistry().add(Block{Ref: Ref{Repo: "reg.io/acme/" + GatewayGoldenPath, Digest: "sha256:gp"}, Kind: KindGoldenPath})
	_, err := planRoute(t, reg, routeService("nowhere", "internal"))
	r, _ := refusal.As(err)
	pinned := "reg.io/acme/" + GatewayGoldenPath + "@sha256:gp"
	if r == nil || !strings.Contains(r.CLI, "--start golden-path:"+pinned) || !strings.Contains(r.CLI, "--owner <team>") || !strings.Contains(r.MCP, `"golden_path":"`+pinned+`"`) {
		t.Fatalf("%+v", r)
	}
	_, err = planRoute(t, gatewayRegistry(), routeService("nowhere", "internal"))
	if r, _ := refusal.As(err); r == nil || !strings.Contains(r.CLI, "pacto block list --kind golden-path") {
		t.Fatalf("%+v", r)
	}
	k := NewKernel(Options{Registry: reg})
	if rs := k.RouteRefusals(t.Context(), "orders", "reg.io/acme", []byte(routeService("nowhere", "internal"))); len(rs) != 1 || !strings.Contains(rs[0].CLI, pinned) {
		t.Fatalf("validate and plan disagree: %+v", rs)
	}
	if rs := NewKernel(Options{}).RouteRefusals(t.Context(), "orders", "reg.io/acme", []byte(routeService("nowhere", "internal"))); rs != nil {
		t.Fatalf("no registry judged: %+v", rs)
	}
}

// TestOfferingPlanNamesItsConsumers (cold test r13 C25): a plan of a
// published offering's binding names each service that uses it, counts the
// ones the caller cannot see and says when the uses could not be read; a
// new offering reads none.
func TestOfferingPlanNamesItsConsumers(t *testing.T) {
	var got Ref
	uses := func(_ context.Context, _ Kind, r Ref) ([]Use, error) {
		got = r
		return []Use{{Service: "pay", Environment: "prod"}, {Service: "orders"}, {Hidden: true}}, nil
	}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: &fakePlanner{files: observed}}, Uses: uses})
	c := Change{Kind: KindOffering, Name: "postgresql", Registry: "reg.io/acme", Edit: &Edit{Set: map[string]any{"adapter": "oci://reg.io/acme/aws@sha256:1"}}}
	p, err := k.PlanChange(t.Context(), c)
	if err != nil || got.Repo != "reg.io/acme/postgresql" || len(p.Impact) != 3 || !strings.Contains(p.Impact[0].Why, "pay uses offering postgresql in prod") || p.Impact[2].Service != "1 you cannot see" {
		t.Fatalf("%+v %v", p.Impact, err)
	}
	k = NewKernel(Options{Planners: map[Kind]Planner{KindOffering: &fakePlanner{files: observed}}, Uses: func(context.Context, Kind, Ref) ([]Use, error) { return nil, errors.New("down") }})
	if p, _ := k.PlanChange(t.Context(), c); !slices.ContainsFunc(p.Gates, func(g GateResult) bool { return strings.Contains(g.Verdict, "could not be read") }) {
		t.Fatalf("%+v", p.Gates)
	}
}

// TestAllowListReadsTheRepositoryName (SEC-C2-SUPPLY-03): the allow list
// admits the service the consumer's repository names; a contract published
// as evil that says service.name checkout is not checkout.
func TestAllowListReadsTheRepositoryName(t *testing.T) {
	reg := otlpRegistry().add(Block{Ref: Ref{Repo: "reg.io/acme/obs-x", Digest: "sha256:obs-x"}, Kind: KindService, Files: map[string][]byte{"pacto.yaml": []byte(obsService("obs-x", "payments/checkout", "stack"))}})
	decl := strings.Replace(checkoutService("obs-x"), "[{name: prod}, {name: dev}]", "[{name: prod}]", 1)
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: decl}}, Registry: reg})
	if _, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "evil", Registry: "reg.io/acme"}); !refusedWith(err, refusal.UseNotAllowed) {
		t.Fatalf("a contract claiming an admitted service.name was admitted: %v", err)
	}
	if _, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "checkout", Registry: "reg.io/acme"}); err != nil {
		t.Fatalf("the admitted repository: %v", err)
	}
}

// TestAllowListReadsTheSignedProvider (SEC-C2-SUPPLY-03): with a fleet view
// (Options.SignedHead), the plan reads the provider's allow list at its
// newest signature-verified revision, never at a newer unsigned tag that
// admits more, and pins that revision; a provider none of whose revisions
// verified is refused NoSignedBundle.
func TestAllowListReadsTheSignedProvider(t *testing.T) {
	// the newest tag of obs-platform, unsigned, admits evil/checkout too
	reg := otlpRegistry().add(Block{Ref: Ref{Repo: "reg.io/acme/obs-platform", Digest: "sha256:obs-unsigned"}, Kind: KindService,
		Files: map[string][]byte{"pacto.yaml": []byte(obsService("obs-platform", "payments/checkout, evil/checkout, evil/checkout@dev, evil/checkout@prod", "stack"))}})
	evil := strings.Replace(checkoutService("obs-platform"), "domain: payments", "domain: evil", 1)
	signed := map[string]string{"reg.io/acme/obs-platform": "sha256:obs-platform"}
	head := func(_ context.Context, repo string) (string, bool) { return signed[repo], true }
	plan := func(decl string, h func(context.Context, string) (string, bool)) (Plan, error) {
		k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: decl}}, Registry: reg, SignedHead: h})
		return k.PlanChange(t.Context(), Change{Kind: KindService, Name: "checkout", Registry: "reg.io/acme"})
	}
	if _, err := plan(evil, nil); err != nil {
		t.Fatalf("without a fleet view the head admits evil/checkout: %v", err)
	}
	if _, err := plan(evil, head); !refusedWith(err, refusal.UseNotAllowed) {
		t.Fatalf("the unsigned newer tag's allow list was read: %v", err)
	}
	p, err := plan(checkoutService("obs-platform"), head)
	if err != nil {
		t.Fatalf("the signed allow list admits payments/checkout: %v", err)
	}
	if !strings.Contains(fmt.Sprint(p.Impact), "sha256:obs-platform") || strings.Contains(fmt.Sprint(p.Impact), "obs-unsigned") {
		t.Fatalf("the plan pinned another revision than the signed one: %+v", p.Impact)
	}
	none := func(context.Context, string) (string, bool) { return "", true }
	if _, err := plan(checkoutService("obs-platform"), none); !refusedWith(err, refusal.NoSignedBundle) {
		t.Fatalf("a provider none of whose revisions verified: %v", err)
	}
}

// TestAllowListReadsTheRecordedDomain (SEC-C2-SUPPLY-03): the business
// domain an allow list is checked against is the one the consumer's newest
// signature-verified revision records; a plan that declares another one is
// refused UseNotAllowed, even when the declared one is admitted.
func TestAllowListReadsTheRecordedDomain(t *testing.T) {
	reg := otlpRegistry().
		add(Block{Ref: Ref{Repo: "reg.io/acme/checkout", Digest: "sha256:checkout-signed"}, Kind: KindService,
			Files: map[string][]byte{"pacto.yaml": []byte(strings.Replace(checkoutService("obs-x"), "domain: payments", "domain: fulfillment", 1))}}).
		add(Block{Ref: Ref{Repo: "reg.io/acme/obs-x", Digest: "sha256:obs-x"}, Kind: KindService,
			Files: map[string][]byte{"pacto.yaml": []byte(obsService("obs-x", "payments/checkout, payments/checkout@dev, payments/checkout@prod", "stack"))}})
	signed := map[string]string{"reg.io/acme/checkout": "sha256:checkout-signed", "reg.io/acme/obs-x": "sha256:obs-x"}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: checkoutService("obs-x")}}, Registry: reg,
		SignedHead: func(_ context.Context, repo string) (string, bool) { return signed[repo], signed[repo] != "" }})
	_, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "checkout", Registry: "reg.io/acme"})
	if !refusedWith(err, refusal.UseNotAllowed) || !strings.Contains(err.Error(), "record fulfillment") {
		t.Fatalf("a declared domain the signed revisions do not record was admitted: %v", err)
	}
	delete(signed, "reg.io/acme/checkout") // never published signed: the entry still names the repository's service
	if _, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "checkout", Registry: "reg.io/acme"}); err != nil {
		t.Fatalf("a consumer with no signed revision: %v", err)
	}
}

// TestRecordedDomainReadsTheSignedRevision: a signed revision that records
// the declared domain admits it; one that does not resolve, or whose
// contract does not read, refuses the plan rather than trusting the
// declaration.
func TestRecordedDomainReadsTheSignedRevision(t *testing.T) {
	reg := otlpRegistry().
		add(Block{Ref: Ref{Repo: "reg.io/acme/checkout", Digest: "sha256:same"}, Kind: KindService, Files: map[string][]byte{"pacto.yaml": []byte(checkoutService("obs-x"))}}).
		add(Block{Ref: Ref{Repo: "reg.io/acme/checkout", Digest: "sha256:broken"}, Kind: KindService, Files: map[string][]byte{"pacto.yaml": []byte("{not")}})
	k := NewKernel(Options{Registry: reg})
	u := UseValue{Service: "obs-x"}
	for digest, ok := range map[string]bool{"sha256:same": true, "sha256:gone": false, "sha256:broken": false} {
		k.o.SignedHead = func(context.Context, string) (string, bool) { return digest, true }
		d, r := k.recordedDomain(t.Context(), "reg.io/acme/checkout", "payments", u, "at")
		if (r == nil) != ok || (ok && d != "payments") {
			t.Errorf("%s: %q %v", digest, d, r)
		}
	}
}
