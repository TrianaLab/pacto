package block

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// gatewayOffering is the one offering a route names across services
// (schemax.ServiceOfferings).
const gatewayOffering = "gateway"

// gatewayRead is what the kernel read of the gateways a service plan's
// routes name: the digest each gateway service was pinned at, by name, the
// consumers they reach, the refusals and the notes (a route whose gateway
// runs in no environment the service runs in).
type gatewayRead struct {
	pins     map[string]string
	impact   []Affected
	refusals []refusal.Refusal
	notes    []Note
}

// declaredContract is the contract a service plan p writes: its
// declarations, else the pacto.yaml of the bundle it carries; an empty one
// when it writes none that parses (an accept record), which names no
// gateway.
func declaredContract(p Plan) *contract.Contract {
	data := p.Declarations
	if len(data) == 0 {
		data = p.Content["pacto.yaml"]
	}
	if c, err := contract.Parse(bytes.NewReader(data)); err == nil {
		return c
	}
	return &contract.Contract{}
}

// gateways resolves each gateway the routes of service plan p name across
// services: a configuration value at gateway whose offering's schema
// closes it with x-pacto-service. Each names a service of p's registry,
// read at the head of its repository and pinned at that digest, which must
// own a configuration of the gateway offering. A public route takes its
// certificate from that gateway, so a gateway with no tls.certificate is
// PublicRouteWithoutTLS. A gateway the registry does not hold, or one that
// owns no gateway configuration, is GatewayUnknown. A gateway that
// runs in no environment p's service runs in, once Options.Runs read where
// both run, is the note RouteServesNoEnvironment: the route answers
// nowhere.
func (k *Kernel) gateways(ctx context.Context, p Plan) gatewayRead {
	out := gatewayRead{pins: map[string]string{}}
	if p.Kind != KindService || removes(p.Change) {
		return out
	}
	for _, cfg := range declaredContract(p).Configurations {
		name, set := cfg.Values[schemax.GatewayProperty].(string)
		if !set || !k.namesService(ctx, cfg.Ref) {
			continue
		}
		at := "configurations." + cfg.Name + ".values." + schemax.GatewayProperty
		tls, gwCfg, digest, owner, r := k.gateway(ctx, serviceRegistry(p), name, at)
		if r != nil {
			out.refusals = append(out.refusals, *r)
			continue
		}
		if n := k.routeApart(ctx, p, cfg.Name, name, owner, at); n != nil {
			out.notes = append(out.notes, *n)
		}
		out.pins[name] = digest
		// in words, never a configuration name or a digest (cold test 15 C3): the pin is the intent digest's
		out.impact = append(out.impact, Affected{Service: name, Why: "sends traffic to " + p.Name + " on this route; it does not change itself"})
		if cfg.Values["visibility"] == "public" && tls == "" {
			out.refusals = append(out.refusals, *publicRouteWithoutTLS(cfg.Name, name, gwCfg, owner))
		}
		if n := routeCertificate(cfg, name, gwCfg, owner); n != nil {
			out.notes = append(out.notes, *n)
		}
	}
	return out
}

// routeCertificate notes a certificate attached to route cfg, which routes
// through the shared gateway service gw (cold test r12 M17): the gateway
// serves its own certificate on gwCfg, so the route's is never served, and
// the note names the team that owns gw.
func routeCertificate(cfg contract.Configuration, gw, gwCfg, owner string) *Note {
	t, _ := cfg.Values["tls"].(map[string]any)
	cert, _ := t["certificate"].(string)
	if cert == "" {
		return nil
	}
	who := "the owner of " + gw
	if owner != "" {
		who = "team " + owner
	}
	return &Note{Code: refusal.CertificateNeverServed, Path: "configurations." + cfg.Name + ".values.tls.certificate",
		Message: "route " + cfg.Name + " goes through the shared gateway " + gw + ", which serves its own certificate (attached to its configuration " + gwCfg +
			"): the certificate " + cert + " attached to the route is never served. A certificate belongs on " + gw + ", which " + who + " owns",
		Next: "drop the attach from the route; to change the certificate, ask " + who + " to attach one to " + gwCfg + " of " + gw}
}

// publicRouteWithoutTLS refuses route, public through gateway service gw
// whose gateway configuration gwCfg names no certificate, with the edit
// that fixes it as its next step, the same on every surface: the gateway's
// owner adds a certificate and attaches it to gwCfg (cold test r11 C28).
func publicRouteWithoutTLS(route, gw, gwCfg, owner string) *refusal.Refusal {
	who := "the owner of " + gw
	if owner != "" {
		who = "team " + owner
	}
	cert := gw + "-tls"
	edit := `{"add_configuration_refs":[{"name":"` + cert + `","ref":"<certificate offering ref>","configuration":"provisioning","values":{"host":"<host>","issuer":"<issuer>"}}],` +
		`"attach":[{"attachable":"` + cert + `","target":"` + gwCfg + `"}]}`
	return refusal.New(refusal.PublicRouteWithoutTLS, "configurations."+route+".values.visibility",
		"route "+route+" is public through gateway "+gw+", which serves no certificate: "+who+" adds one to "+gw+" and attaches it to "+gwCfg+
			" (the "+GatewayGoldenPath+" golden path makes a gateway with one), or make the route internal").
		WithSubject(gw).
		WithCLI("pacto block plan service/" + gw + " --set 'add_configuration_refs=[...]' --attach " + cert + "=" + gwCfg).
		WithMCP(`pacto_block_plan {"kind":"service","name":"` + gw + `","edit":` + edit + `}`)
}

// serviceRegistry is the registry path the service p plans is published
// under: the one its own reference names, else the change's registry. The
// gateways its routes name are services of that registry.
func serviceRegistry(p Plan) string {
	if strings.HasPrefix(p.Change.Name, contract.OCIScheme) {
		return path.Dir(repoOf(KindService, "", p.Change.Name))
	}
	return p.Change.Registry
}

// namesService says the offering ref pins closes its gateway value with
// x-pacto-service; a ref that does not resolve names none.
func (k *Kernel) namesService(ctx context.Context, ref string) bool {
	b, r := k.resolve(ctx, ParseRef(contract.TrimOCIScheme(ref)))
	props, _ := b.Params["properties"].(map[string]any)
	node, _ := props[schemax.GatewayProperty].(map[string]any)
	_, ok := schemax.Service(node)
	return r == nil && ok
}

// routeApart is the note of route of service plan p through the gateway
// service gw (owned by owner, at field at) when Options.Runs read where
// both run and they share no environment, nil otherwise: a service or
// gateway that runs nowhere yet, or a nil port, judges nothing.
func (k *Kernel) routeApart(ctx context.Context, p Plan, route, gw, owner, at string) *Note {
	if k.o.Runs == nil {
		return nil
	}
	registry := serviceRegistry(p)
	gwIn, svcIn := k.o.Runs(ctx, repoOf(KindService, registry, gw)), k.o.Runs(ctx, repoOf(KindService, registry, p.Name))
	if len(gwIn) == 0 || len(svcIn) == 0 || slices.ContainsFunc(gwIn, func(e string) bool { return slices.Contains(svcIn, e) }) {
		return nil
	}
	who := "the team that runs " + gw
	if owner != "" {
		who = owner
	}
	return &Note{Code: refusal.RouteServesNoEnvironment, Path: at,
		Message: "route " + route + " goes through " + gw + ", which runs only in " + strings.Join(gwIn, ", ") + ", while " + p.Name + " runs in " + strings.Join(svcIn, ", ") + ": the route would answer nowhere",
		Next:    "ask " + who + " to run " + gw + " in " + strings.Join(svcIn, ", ") + ", or route through a gateway that runs there"}
}

// gateway reads the gateway service name of registry at the head of its
// repository: the tls.certificate ("" for none) and the name of the
// configuration through which it owns the gateway offering, its digest and
// its owner team.
// A route whose offering resolved (namesService) has a registry to read it
// from.
func (k *Kernel) gateway(ctx context.Context, registry, name, at string) (tls, cfgName, digest, owner string, r *refusal.Refusal) {
	repo := repoOf(KindService, registry, name)
	head, err := k.o.Registry.Head(ctx, repo)
	switch {
	case err != nil:
		return "", "", "", "", refusal.New(refusal.RegistryUnreadable, repo, "reading "+repo+": "+err.Error()+"; the gateway the route names is unknown")
	case head == "":
		return "", "", "", "", k.missingGateway(ctx, registry, name, at)
	}
	b, r := k.resolve(ctx, Ref{Repo: repo, Digest: head})
	if r != nil {
		return "", "", "", "", r
	}
	gw, err := contract.Parse(bytes.NewReader(b.Files["pacto.yaml"]))
	if err != nil {
		gw = &contract.Contract{}
	}
	if cfg, ok := k.gatewayConfiguration(ctx, gw); ok {
		tls, _ := cfg.Values["tls"].(map[string]any)
		cert, _ := tls["certificate"].(string)
		return cert, cfg.Name, head, gw.Service.Owner.Team, nil
	}
	return "", "", "", "", refusal.New(refusal.GatewayUnknown, at, fmt.Sprintf("the route names %s, which owns no configuration of the %s offering: name a gateway service", name, gatewayOffering))
}

// missingGateway refuses a route at at through gateway name, which
// registry does not hold: its next step creates the gateway from the
// shared-gateway golden path pinned at the digest registry holds, the ref
// pacto block list --kind golden-path answers (cold test r13 C30), else
// says to list them.
func (k *Kernel) missingGateway(ctx context.Context, registry, name, at string) *refusal.Refusal {
	gp := "<the " + GatewayGoldenPath + " ref pacto block list --kind golden-path answers>"
	if d, err := k.o.Registry.Head(ctx, registry+"/"+GatewayGoldenPath); err == nil && d != "" {
		gp = registry + "/" + GatewayGoldenPath + "@" + d
	}
	return refusal.New(refusal.GatewayUnknown, at, "the route names gateway "+name+", which "+registry+" does not hold: publish the gateway service first, from the "+GatewayGoldenPath+" golden path").
		WithCLI("pacto block plan golden-path/" + name + " --start golden-path:" + gp + " --registry " + registry + " --owner <team>").
		WithMCP(`pacto_block_plan {"kind":"golden-path","name":"` + name + `","registry":"` + registry + `","owner":"<team>","start":{"golden_path":"` + gp + `"}}`)
}

// gatewayConfiguration is the configuration of c whose ref resolves to the
// gateway offering (or its interface) and sets its listeners, false when c
// owns none.
func (k *Kernel) gatewayConfiguration(ctx context.Context, c *contract.Contract) (contract.Configuration, bool) {
	i := slices.IndexFunc(c.Configurations, func(cfg contract.Configuration) bool {
		// ponytail: only a configuration setting listeners, which the gateway
		// core requires, is read from the registry, so a plan of any other
		// service resolves nothing more.
		if cfg.Values["listeners"] == nil {
			return false
		}
		b, r := k.resolve(ctx, ParseRef(contract.TrimOCIScheme(cfg.Ref)))
		return r == nil && b.Name == gatewayOffering
	})
	if i < 0 {
		return contract.Configuration{}, false
	}
	return c.Configurations[i], true
}

// routesBehind adds to p's impact every route behind the gateway service p
// plans: the uses of its repository that are routes. A plan of a service
// that owns no gateway configuration reaches none; uses that could not be
// read leave the impact without them, which the in-use rule refuses on a
// removal.
func (k *Kernel) routesBehind(ctx context.Context, p *Plan) {
	if p.Kind != KindService || removes(p.Change) || k.o.Uses == nil {
		return
	}
	if _, ok := k.gatewayConfiguration(ctx, declaredContract(*p)); !ok {
		return
	}
	// ponytail: an unread uses answer adds nothing here; the impact is a
	// projection, and a removal reads the uses again and refuses unknown.
	uses, _ := k.o.Uses(ctx, KindService, Ref{Repo: path.Join(serviceRegistry(*p), p.Name)})
	for _, u := range uses {
		if u.Route != "" {
			p.Impact = append(p.Impact, Affected{Service: u.Service, Why: "route " + u.Route + " of " + u.Service + " is served by gateway " + p.Name})
		}
	}
}

// routesStillUse says how many of uses are routes behind the gateway
// name, "" for none: "3 routes still use edge-gw".
func routesStillUse(uses []Use, name string) string {
	n := 0
	for _, u := range uses {
		if u.Route != "" {
			n++
		}
	}
	switch n {
	case 0:
		return ""
	case 1:
		return "1 route still uses " + name
	}
	return fmt.Sprintf("%d routes still use %s", n, name)
}

// RouteRefusals are the refusals the gateway check of a service plan
// answers for declarations, the contract of service name published under
// registry: the one check PlanChange runs, which pacto validate runs too,
// so a route through a gateway the registry does not hold is flagged on
// both (cold test r13 B2). A kernel that reads no registry judges nothing.
func (k *Kernel) RouteRefusals(ctx context.Context, name, registry string, declarations []byte) []refusal.Refusal {
	if k.o.Registry == nil {
		return nil
	}
	return k.gateways(ctx, Plan{Kind: KindService, Name: name, Declarations: declarations,
		Change: Change{Kind: KindService, Name: name, Registry: registry}}).refusals
}

// consumersMoved adds to p's impact every service that uses the published
// offering p edits with no start (a binding: its adapter, adapter values,
// per-environment adapters or allowed accounts): each runs on the new
// binding at its next provision (cold test r13 C25). Hidden uses are
// counted, never named; uses that could not be read add a gate saying so,
// never "no consumer".
func (k *Kernel) consumersMoved(ctx context.Context, p *Plan) {
	if p.Kind != KindOffering || p.Change.Start != nil || removes(p.Change) || k.o.Uses == nil {
		return
	}
	uses, err := k.o.Uses(ctx, KindOffering, Ref{Repo: path.Join(p.Change.Registry, p.Name)})
	if err != nil {
		p.Gates = append(p.Gates, GateResult{Gate: "impact", Verdict: "the services that use offering " + p.Name + " could not be read: " + err.Error()})
		return
	}
	hidden := 0
	for _, u := range uses {
		if u.Hidden {
			hidden++
			continue
		}
		where := ""
		if u.Environment != "" {
			where = " in " + u.Environment
		}
		p.Impact = append(p.Impact, Affected{Service: u.Service, Why: u.Service + " uses offering " + p.Name + where + ": it runs on the new binding at its next provision"})
	}
	if hidden > 0 {
		p.Impact = append(p.Impact, Affected{Service: fmt.Sprintf("%d you cannot see", hidden), Why: "they use offering " + p.Name + " too and run on the new binding at their next provision"})
	}
}
