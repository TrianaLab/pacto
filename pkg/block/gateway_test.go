package block

import (
	"context"
	"errors"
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

// gatewayRegistry holds the route and gateway offerings and the services
// edge-gw (with a certificate), bare-gw (with none), plain (owning no
// gateway), broken (no contract that parses) and web (listeners set on a
// configuration of another offering).
func gatewayRegistry() *fakeRegistry {
	route := Block{Ref: Ref{Repo: "reg.io/acme/http-route", Digest: "sha256:route"}, Kind: KindOffering, Name: "http-route",
		Params: schemax.Doc{"properties": map[string]any{"gateway": map[string]any{schemax.ServiceKeyword: "gateway"}}}}
	gw := Block{Ref: Ref{Repo: "reg.io/acme/gateway", Digest: "sha256:gwo"}, Kind: KindOffering, Name: "gateway"}
	svc := func(name, decl string) Block {
		return Block{Ref: Ref{Repo: "reg.io/acme/" + name, Digest: "sha256:" + name}, Kind: KindService, Name: name, Files: map[string][]byte{"pacto.yaml": []byte(decl)}}
	}
	return (&fakeRegistry{}).add(route).add(gw).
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

// TestRouteResolvesItsGatewayAcrossServices: a route's gateway names
// another service of the registry, which the kernel reads at the head of
// its repository and pins by digest: the plan's impact names it and its
// facts digest binds it, so a gateway that moves before publish makes the
// plan stale. A public route takes the gateway's certificate.
func TestRouteResolvesItsGatewayAcrossServices(t *testing.T) {
	reg := gatewayRegistry()
	p, err := planRoute(t, reg, routeService("edge-gw", "public"))
	if err != nil || p.FactsDigest == "" || len(p.Impact) != 1 || p.Impact[0].Service != "edge-gw" ||
		!strings.HasSuffix(p.Impact[0].Why, "pins it at sha256:edge-gw") {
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
	if _, err := stale.Publish(t.Context(), p, Approval{}); !refusedWith(err, refusal.ParameterOutOfRange) {
		t.Fatalf("a gateway gone before publish: %v", err)
	}
}

// TestRouteGatewayRefusals: a gateway the registry does not hold, a
// service that owns no gateway configuration, a public route through a
// gateway with no certificate and a gateway that cannot be read are
// refused; a contract that does not parse and a value no x-pacto-service
// closes name no gateway.
func TestRouteGatewayRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		reg  Resolver
		decl string
		code refusal.Code
	}{
		"missing":              {gatewayRegistry(), routeService("nowhere", "internal"), refusal.ParameterOutOfRange},
		"no gateway":           {gatewayRegistry(), routeService("plain", "internal"), refusal.ParameterOutOfRange},
		"no contract":          {gatewayRegistry(), routeService("broken", "internal"), refusal.ParameterOutOfRange},
		"listeners of a route": {gatewayRegistry(), routeService("web", "internal"), refusal.ParameterOutOfRange},
		"no tls":               {gatewayRegistry(), routeService("bare-gw", "public"), refusal.PublicRouteWithoutTLS},
		"head unread":          {&fakeRegistry{blocks: gatewayRegistry().blocks, order: gatewayRegistry().order, headErr: errors.New("down")}, routeService("edge-gw", "internal"), refusal.RegistryUnreadable},
		"unresolvable":         {failingRegistry{gatewayRegistry(), "reg.io/acme/edge-gw"}, routeService("edge-gw", "internal"), refusal.RegistryUnreadable},
		"internal, ok":         {gatewayRegistry(), routeService("bare-gw", "internal"), ""},
		"not a service":        {gatewayRegistry(), strings.Replace(routeService("edge-gw", "public"), routeRef, gatewayRef, 1), ""},
		"accept record":        {gatewayRegistry(), `{"accepted": true}`, ""},
	} {
		_, err := planRoute(t, tc.reg, tc.decl)
		if tc.code == "" && err != nil || tc.code != "" && !refusedWith(err, tc.code) {
			t.Errorf("%s: %v, want %q", name, err, tc.code)
		}
	}
}

// TestGatewayPlanListsTheRoutesBehindIt: a plan of a gateway service lists
// every route its uses name in the impact; a service that owns no gateway
// reads no uses.
func TestGatewayPlanListsTheRoutesBehindIt(t *testing.T) {
	read := 0
	uses := func(_ context.Context, kind Kind, r Ref) ([]Use, error) {
		read++
		if kind != KindService || r.Repo != "reg.io/acme/edge-gw" {
			t.Errorf("uses of %s %s", kind, r.Repo)
		}
		return []Use{{Service: "orders", Route: "route-edge"}, {Service: "billing"}}, nil
	}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: gatewayService("edge-gw", "class: internal")}},
		Registry: gatewayRegistry(), Uses: uses})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "edge-gw", Registry: "reg.io/acme"})
	if err != nil || len(p.Impact) != 1 || p.Impact[0].Service != "orders" || p.Impact[0].Why != "route route-edge of orders is served by gateway edge-gw" {
		t.Fatalf("%+v %v", p.Impact, err)
	}
	k = NewKernel(Options{Planners: map[Kind]Planner{KindService: contractPlanner{decl: routeService("edge-gw", "internal")}},
		Registry: gatewayRegistry(), Uses: uses})
	if _, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "orders", Registry: "reg.io/acme"}); err != nil || read != 1 {
		t.Fatalf("a service owning no gateway: %v, %d reads", err, read)
	}
}

// TestGatewayInUseNamesItsRoutes: deleting a gateway service routes still
// use is refused with the routes counted.
func TestGatewayInUseNamesItsRoutes(t *testing.T) {
	for n, want := range map[int]string{1: "1 route still uses edge-gw (orders route-a)", 3: "3 routes still use edge-gw (orders route-a, orders route-b and orders route-c)"} {
		var uses []Use
		for _, r := range []string{"route-a", "route-b", "route-c"}[:n] {
			uses = append(uses, Use{Service: "orders", Place: "orders " + r, Route: r})
		}
		k := NewKernel(Options{Planners: map[Kind]Planner{KindService: &fakePlanner{}},
			Uses: func(context.Context, Kind, Ref) ([]Use, error) { return uses, nil }})
		_, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "edge-gw", Registry: "reg.io/acme", Action: ActionDelete})
		var r *refusal.Refusal
		if !errors.As(err, &r) || r.Code != refusal.VersionInUse || !strings.HasPrefix(r.Message, want+": move them to another gateway") {
			t.Errorf("%d routes: %v", n, err)
		}
	}
	if routesStillUse([]Use{{Service: "orders"}}, "edge-gw") != "" {
		t.Error("a consumer counted as a route")
	}
}

func refusedWith(err error, code refusal.Code) bool {
	var r *refusal.Refusal
	return errors.As(err, &r) && r.Code == code
}

// TestGatewaysReadOnlyGatewayUses: only a set use of gateway names a
// gateway; a route whose offering does not resolve, a need and a use of
// another served name name none.
func TestGatewaysReadOnlyGatewayUses(t *testing.T) {
	reg := gatewayRegistry().add(Block{Ref: Ref{Repo: "reg.io/acme/collector", Digest: "sha256:col"}, Kind: KindOffering, Name: "collector",
		Params: schemax.Doc{"properties": map[string]any{
			"backend": map[string]any{schemax.ServiceKeyword: "otlp"},
			"tls":     map[string]any{"x-pacto-dependency": "certificate"},
			"gateway": map[string]any{schemax.ServiceKeyword: "gateway"}}}})
	decl := "pactoVersion: \"2.6\"\nservice: {name: orders, version: 1.0.0}\nconfigurations:\n" +
		"  - {name: lost, ref: 'oci://reg.io/acme/nowhere:1.0.0@sha256:none', values: {gateway: edge-gw}}\n" +
		"  - {name: col, ref: 'oci://reg.io/acme/collector:1.0.0@sha256:col', values: {backend: obs, tls: cert}}\n"
	p, err := planRoute(t, reg, decl)
	if err != nil || len(p.Impact) != 0 {
		t.Fatalf("%+v %v", p.Impact, err)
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
		if got := offeringSlots(cfg, read); got != nil {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
