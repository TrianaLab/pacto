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

// gatewayOffering is the gateway offering, and the name it serves: the
// one served name a use resolves across services until uses are generic.
const gatewayOffering = "gateway"

// gatewayRead is what the kernel read of the gateways a service plan's
// routes name: the digest each gateway service was pinned at, by name, the
// consumers they reach and the refusals.
type gatewayRead struct {
	pins     map[string]string
	impact   []Affected
	refusals []refusal.Refusal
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
// services: a configuration value at a use (schemax.Slots) of its
// offering's schema that serves gateway. Each names a service of p's
// registry,
// read at the head of its repository and pinned at that digest, which must
// own a configuration of the gateway offering. A public route takes its
// certificate from that gateway, so a gateway with no tls.certificate is
// PublicRouteWithoutTLS. A gateway the registry does not hold, or one that
// owns no gateway configuration, is ParameterOutOfRange.
func (k *Kernel) gateways(ctx context.Context, p Plan) gatewayRead {
	out := gatewayRead{pins: map[string]string{}}
	if p.Kind != KindService || removes(p.Change) {
		return out
	}
	for _, cfg := range declaredContract(p).Configurations {
		if cfg.Ref == "" || len(cfg.Values) == 0 {
			continue
		}
		b, r := k.resolve(ctx, ParseRef(contract.TrimOCIScheme(cfg.Ref)))
		if r != nil {
			continue
		}
		for _, s := range schemax.Slots(b.Params) {
			name, set := slotValue(cfg, s).(string)
			if s.Kind != schemax.SlotUse || s.Serves != gatewayOffering || !set {
				continue
			}
			k.gatewayUse(ctx, p, cfg, name, "configurations."+cfg.Name+".values."+s.Path, &out)
		}
	}
	return out
}

// gatewayUse resolves the gateway name route cfg of service plan p names
// at at into out.
func (k *Kernel) gatewayUse(ctx context.Context, p Plan, cfg contract.Configuration, name, at string, out *gatewayRead) {
	tls, digest, r := k.gateway(ctx, serviceRegistry(p), name, at)
	if r != nil {
		out.refusals = append(out.refusals, *r)
		return
	}
	out.pins[name] = digest
	out.impact = append(out.impact, Affected{Service: name, Why: "gateway " + name + " serves route " + cfg.Name + " of " + p.Name + "; the plan pins it at " + digest})
	if cfg.Values["visibility"] == "public" && tls == "" {
		out.refusals = append(out.refusals, *refusal.New(refusal.PublicRouteWithoutTLS, "configurations."+cfg.Name+".values.visibility",
			"route "+cfg.Name+" is public through gateway "+name+", which names no tls.certificate: attach a certificate to "+name+", or make the route internal"))
	}
}

// slotValue is the value cfg sets at slot s, nil when it sets none.
func slotValue(cfg contract.Configuration, s schemax.Slot) any {
	v, _ := valueAt(cfg.Values, strings.Split(s.Path, "."))
	return v
}

// useValues are the use values cfg sets for the slots of its offering's
// schema that serve serves, in slot order.
func useValues(cfg contract.Configuration, slots []schemax.Slot, serves string) []string {
	var out []string
	for _, s := range slots {
		if v, ok := slotValue(cfg, s).(string); ok && s.Kind == schemax.SlotUse && s.Serves == serves {
			out = append(out, v)
		}
	}
	return out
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

// gateway reads the gateway service name of registry at the head of its
// repository: its digest and the tls.certificate of the configuration
// through which it owns the gateway offering ("" for none). A route whose
// offering resolved (namesService) has a registry to read it from.
func (k *Kernel) gateway(ctx context.Context, registry, name, at string) (tls, digest string, r *refusal.Refusal) {
	repo := repoOf(KindService, registry, name)
	head, err := k.o.Registry.Head(ctx, repo)
	switch {
	case err != nil:
		return "", "", refusal.New(refusal.RegistryUnreadable, repo, "reading "+repo+": "+err.Error()+"; the gateway the route names is unknown")
	case head == "":
		return "", "", refusal.New(refusal.ParameterOutOfRange, at, "the route names gateway "+name+", which "+registry+" does not hold: publish the gateway service first, from the gateway golden path")
	}
	b, r := k.resolve(ctx, Ref{Repo: repo, Digest: head})
	if r != nil {
		return "", "", r
	}
	gw, err := contract.Parse(bytes.NewReader(b.Files["pacto.yaml"]))
	if err != nil {
		gw = &contract.Contract{}
	}
	if cfg, ok := k.gatewayConfiguration(ctx, gw); ok {
		tls, _ := cfg.Values["tls"].(map[string]any)
		cert, _ := tls["certificate"].(string)
		return cert, head, nil
	}
	return "", "", refusal.New(refusal.ParameterOutOfRange, at, fmt.Sprintf("the route names %s, which owns no configuration of the %s offering: name a gateway service", name, gatewayOffering))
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
