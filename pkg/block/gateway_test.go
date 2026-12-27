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

// TestRouteCertificateNamesTheGateway (cold test r12 M17): a certificate
// attached to a route through a shared gateway is noted as never served,
// naming the gateway's configuration and the team that owns it.
func TestRouteCertificateNamesTheGateway(t *testing.T) {
	web := contract.Configuration{Name: "web", Values: map[string]any{"tls": map[string]any{"certificate": "tls"}}}
	n := routeCertificate(web, "edge-gateway", "gateway", "platform")
	if n == nil || n.Code != refusal.CertificateNeverServed || n.Path != "configurations.web.values.tls.certificate" ||
		!strings.Contains(n.Message, "belongs on edge-gateway, which team platform owns") || !strings.Contains(n.Next, "attach one to gateway of edge-gateway") {
		t.Fatalf("%+v", n)
	}
	if n := routeCertificate(web, "edge-gateway", "gateway", ""); n == nil || !strings.Contains(n.Message, "the owner of edge-gateway owns") {
		t.Fatalf("%+v", n)
	}
	if routeCertificate(contract.Configuration{Name: "web"}, "edge-gateway", "gateway", "platform") != nil {
		t.Fatal("a route with no certificate noted")
	}
	decl := strings.Replace(routeService("edge-gw", "public"), "visibility: public}", "visibility: public, tls: {certificate: tls}}", 1)
	p, err := planRoute(t, gatewayRegistry(), decl)
	if err != nil || !slices.ContainsFunc(p.Notes, func(n Note) bool { return n.Path == "configurations.route-edge-gw.values.tls.certificate" }) {
		t.Fatalf("%+v %v", p.Notes, err)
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
