package block

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	mmsemver "github.com/Masterminds/semver/v3"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/k8sname"
	"github.com/trianalab/pacto/v5/pkg/prereq"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// UseValue is the value a use (schemax.SlotUse) sets: the service it
// names, the configuration of that service when the value names one, and
// the environment after @ ("" for the claim's own environment).
type UseValue struct{ Service, Configuration, Environment string }

// String is the value as written.
func (u UseValue) String() string {
	s := u.Service
	if u.Configuration != "" {
		s += "/" + u.Configuration
	}
	if u.Environment != "" {
		s += "@" + u.Environment
	}
	return s
}

// envHint is why a use value whose @ suffix is a version is refused.
const envHint = "an environment name goes after @; the use pins the revision itself"

// ParseUseValue reads v, "<service>", "<service>/<configuration>" or
// either with "@<environment>". A suffix that reads as a semantic version
// is refused: the use pins the revision itself.
func ParseUseValue(v string) (UseValue, error) {
	rest, env, at := strings.Cut(v, "@")
	svc, cfg, slash := strings.Cut(rest, "/")
	switch {
	case at && env == "", slash && cfg == "", svc == "", strings.ContainsAny(env+cfg, "/@"):
		return UseValue{}, fmt.Errorf("%q is no <service>, <service>/<configuration> or either with @<environment>", v)
	case at:
		if _, err := mmsemver.NewVersion(env); err == nil {
			return UseValue{}, fmt.Errorf("%q names version %s: %s", v, env, envHint)
		}
	}
	return UseValue{Service: svc, Configuration: cfg, Environment: env}, nil
}

// useRead is what the kernel read of the uses a service plan sets: the
// digest each named service was pinned at, by use value, the services
// they reach, the refusals and the notes (a route whose gateway runs in no
// environment the service runs in).
type useRead struct {
	pins     map[string]string
	impact   []Affected
	refusals []refusal.Refusal
	notes    []Note
	// read is what the prerequisite rule reads of each gateway a route
	// names, by use value, and apart the routes RouteServesNoEnvironment
	// already says answer nowhere; envs is where the service runs
	// (Options.Runs).
	read  map[string]*prereq.Gateway
	apart map[string]bool
	envs  []string
}

// declaredContract is the contract a service plan p writes: its
// declarations, else the pacto.yaml of the bundle it carries; an empty one
// when it writes none that parses (an accept record), which sets no use.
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

// writesService is whether plan p writes a service contract
// (Change.WritesService, read at the plan's kind). Every check of a service
// plan runs on both a service plan and a golden-path start.
func writesService(p Plan) bool {
	return Change{Kind: p.Kind, Start: p.Change.Start}.WritesService()
}

// WritesService is whether c writes a service contract: a service change,
// or a golden-path start, which creates a service from the golden path it
// pins (StartsGoldenPath).
func (c Change) WritesService() bool {
	return c.Kind == KindService || c.StartsGoldenPath()
}

// StartsGoldenPath is whether c is a golden-path start: a change of kind
// golden-path that creates a service from the golden path it pins. It is
// the one rule every reader asks (product review B11): what such a change
// writes is a service, so the kernel checks it as one, a preview runs it
// and a listing names it a service.
func (c Change) StartsGoldenPath() bool {
	return c.Kind == KindGoldenPath && c.Start != nil && c.Start.GoldenPath != nil
}

// uses resolves each use the configurations of service plan p set: a
// value at a use (schemax.Slots) of its offering's schema. Each names a
// service of p's registry, read at the head of its repository and pinned
// at that digest, holding a configuration that serves the slot's served
// name (served).
func (k *Kernel) uses(ctx context.Context, p Plan) useRead {
	out := useRead{pins: map[string]string{}, read: map[string]*prereq.Gateway{}, apart: map[string]bool{}}
	if !writesService(p) || removes(p.Change) {
		return out
	}
	out.envs = k.runs(ctx, repoOf(KindService, serviceRegistry(p), p.Name))
	c := declaredContract(p)
	for _, cfg := range c.Configurations {
		if cfg.Ref == "" || len(cfg.Values) == 0 {
			continue
		}
		b, r := k.resolve(ctx, ParseRef(contract.TrimOCIScheme(cfg.Ref)))
		if r != nil {
			continue
		}
		for _, s := range schemax.Slots(b.Params) {
			if v, set := s.Value(cfg.Values).(string); set && s.Kind == schemax.SlotUse {
				k.use(ctx, p, c, cfg, s, v, &out)
			}
		}
	}
	out.refusals = append(out.refusals, k.partRoutes(ctx, c)...)
	out.refusals = append(out.refusals, k.hostRefusals(ctx, p, c)...)
	return out
}

// hostRefusals is HostsDisagree (validation.HostRefusals) for the contract
// c service plan p writes, over each configuration's resolved offering
// schema and each environment's file p carries.
func (k *Kernel) hostRefusals(ctx context.Context, p Plan, c *contract.Contract) []refusal.Refusal {
	schemaOf := func(name string) map[string]any {
		i := slices.IndexFunc(c.Configurations, func(cfg contract.Configuration) bool { return cfg.Name == name })
		if c.Configurations[i].Ref == "" {
			return nil
		}
		b, r := k.resolve(ctx, ParseRef(contract.TrimOCIScheme(c.Configurations[i].Ref)))
		if r != nil {
			return nil
		}
		return b.Params
	}
	envValues := func(e contract.Environment) map[string]any {
		values, _ := contract.ParseEnvironmentValues(p.Content[e.File])
		return values
	}
	return validation.HostRefusals(c, schemaOf, envValues)
}

// partRoutes refuses each part route of c: a configuration a serves[].route
// of another configuration's interface names, which sends to what that
// head serves (the planner renders its backend). It may set no field
// closed with x-pacto-interface, its offering must carry the served
// protocol (schemax.RouteFits) and declare the backend it renders. No
// configuration writes a route's backend (an object) itself; a use that
// happens to be called backend is a string and stays.
func (k *Kernel) partRoutes(ctx context.Context, c *contract.Contract) []refusal.Refusal {
	var out []refusal.Refusal
	for _, head := range c.Configurations {
		if _, written := head.Values[schemax.BackendProperty].(map[string]any); written {
			out = append(out, *refusal.New(refusal.ParameterOutOfRange, "configurations."+head.Name+".values."+schemax.BackendProperty,
				"Pacto sets "+schemax.BackendProperty+" on a route that another configuration's serves entry names; remove it"))
		}
		for _, s := range k.interfaceOf(ctx, head.Ref).Serves {
			name, _ := valueAt(head.Values, strings.Split(s.Route, "."))
			i := slices.IndexFunc(c.Configurations, func(cfg contract.Configuration) bool { return cfg.Name == name })
			if s.Route == "" || i < 0 || name == head.Name {
				continue
			}
			if r := k.partRoute(ctx, head.Name, c.Configurations[i], s); r != nil {
				out = append(out, *r)
			}
		}
	}
	return out
}

// partRoute is why route, a part of head sending to what s serves, is
// refused; nil when it is not (or its ref does not read: that read is
// refused on its own).
func (k *Kernel) partRoute(ctx context.Context, head string, route contract.Configuration, s contract.InterfaceServe) *refusal.Refusal {
	b, r := k.resolve(ctx, ParseRef(contract.TrimOCIScheme(route.Ref)))
	if r != nil {
		return nil
	}
	part := "This route is part of " + head + " and sends to its " + s.Name
	props, _ := b.Params["properties"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(props)) {
		node, _ := props[name].(map[string]any)
		if _, ok := schemax.Interface(node); ok && route.Values[name] != nil {
			return refusal.New(refusal.ParameterOutOfRange, "configurations."+route.Name+".values."+name, part+"; remove "+name)
		}
	}
	at := "configurations." + route.Name + ".ref"
	if !schemax.RouteFits(b.Name, s.Protocol) {
		return refusal.New(refusal.ParameterOutOfRange, at, part+", which speaks "+cmp.Or(s.Protocol, "http")+": "+b.Name+" cannot carry it; name a route that carries "+cmp.Or(s.Protocol, "http"))
	}
	if props[schemax.BackendProperty] == nil {
		return refusal.New(refusal.ParameterOutOfRange, at, part+", and "+b.Name+" declares no "+schemax.BackendProperty+" to send there: name a version of it that does")
	}
	return nil
}

// use resolves value v that configuration cfg of service plan p (whose
// contract is c) sets at slot s into out.
func (k *Kernel) use(ctx context.Context, p Plan, c *contract.Contract, cfg contract.Configuration, s schemax.Slot, v string, out *useRead) {
	at := "configurations." + cfg.Name + ".values." + s.Path
	u, err := ParseUseValue(v)
	if err != nil {
		out.refusals = append(out.refusals, *refusal.New(refusal.ParameterOutOfRange, at, err.Error()))
		return
	}
	got, r := k.served(ctx, serviceRegistry(p), u, s.Serves, at)
	if r != nil && s.Serves == familyGateway {
		r = k.gatewayUnknown(ctx, serviceRegistry(p), u.Service, at, r)
	}
	if r != nil {
		out.refusals = append(out.refusals, *r)
		return
	}
	// the consumer is the service its repository names, never only what its contract says it is
	name := cmp.Or(contract.DependencyName(p.Change.Name), p.Name, c.Service.Name)
	domain := c.Service.Domain
	if got.serve.Allow != "" && got.serve.Allow != contract.ServeAllowAny {
		// an allow list names a business domain: the one the consumer's signed revisions record, never one it declares
		recorded, r := k.recordedDomain(ctx, repoOf(KindService, serviceRegistry(p), name), domain, u, at)
		if r != nil {
			out.refusals = append(out.refusals, *r)
			return
		}
		domain = recorded
	}
	if env, ok := admitted(got, u, c, domain, name); !ok {
		who := name
		if domain != "" {
			who = domain + "/" + who
		}
		if env != "" {
			who += " in " + env
		}
		r := refusal.New(refusal.UseNotAllowed, at, "The service "+u.Service+" does not allow "+who)
		r.Next = allowNext(got, u, domain, name, env)
		out.refusals = append(out.refusals, *r)
		return
	}
	out.pins[v] = got.digest
	if got.iface.Family != familyGateway {
		out.impact = append(out.impact, Affected{Service: u.Service, Why: u.Service + " serves " + s.Serves + " to configuration " + cfg.Name + " of " + p.Name + "; the plan pins it at " + got.digest})
		return
	}
	k.useGateway(ctx, p, cfg, u, v, at, got, out)
}

// useGateway reads gateway got, which value v that configuration cfg of
// service plan p sets at at (parsed as u) sends traffic through, into out:
// its impact in words, its read, a note when the route runs apart from it
// and a refusal for a public route neither serves a certificate to.
func (k *Kernel) useGateway(ctx context.Context, p Plan, cfg contract.Configuration, u UseValue, v, at string, got servedConfig, out *useRead) {
	// a gateway's impact in words, never a configuration name or a digest (cold test 15 C3): the pin is the intent digest's
	out.impact = append(out.impact, Affected{Service: u.Service, Why: "sends traffic to " + p.Name + " on this route; it does not change itself"})
	owner := got.provider.Service.Owner.Team
	read := prereq.GatewayOf(got.provider, filesFS(got.files), out.envs)
	// where its Stages place it (Runs) and where a target reports it running (Running), the fleet's read of a gateway
	repo := repoOf(KindService, serviceRegistry(p), u.Service)
	placed := k.runs(ctx, repo)
	read.Delivered, read.Running = placed, placed
	if k.o.Running != nil && path.Dir(repo) != "." {
		read.Running = k.o.Running(ctx, repo)
	}
	if read.Running == nil && len(out.envs) > 0 {
		// ponytail: Options.Runs answers none both for a view it could not read and for a service that runs
		// nowhere; the service's own answer proves the view read, so the gateway runs nowhere. A Runs that
		// tells them apart when a view can fail between the two reads.
		read.Running = []string{}
	}
	out.read[v] = read
	if n := routeApart(p, cfg.Name, u.Service, owner, at, placed, out.envs); n != nil {
		out.notes, out.apart[cfg.Name] = append(out.notes, *n), true
	}
	if cfg.Values["visibility"] == "public" && got.tls() == "" && servedTLS(cfg.Values) == "" {
		out.refusals = append(out.refusals, *publicRouteWithoutTLS(cfg.Name, u.Service, got.cfg.Name, owner))
	}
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
			" (the "+GatewayGoldenPath+" golden path makes a gateway with one), give the route a certificate of its own, or make the route internal").
		WithSubject(gw).
		WithCLI("pacto block plan service/" + gw + " --set 'add_configuration_refs=[...]' --attach " + cert + "=" + gwCfg).
		WithMCP(`pacto_block_plan {"kind":"service","name":"` + gw + `","edit":` + edit + `}`)
}

// gatewayUnknown is GatewayUnknown for a route at at whose gateway service
// name, of registry, could not serve it (r, ParameterOutOfRange from
// served); other refusals stay as they are. A gateway registry does not
// hold names, as its next step, the shared-gateway golden path pinned at
// the digest registry holds, the ref pacto block list --kind golden-path
// answers (cold test r13 C30), else says to list them.
func (k *Kernel) gatewayUnknown(ctx context.Context, registry, name, at string, r *refusal.Refusal) *refusal.Refusal {
	if r.Code != refusal.ParameterOutOfRange {
		return r
	}
	if !strings.Contains(r.Message, "which "+registry+" does not hold") {
		return refusal.New(refusal.GatewayUnknown, at, r.Message)
	}
	gp := "<the " + GatewayGoldenPath + " ref pacto block list --kind golden-path answers>"
	if d, err := k.o.Registry.Head(ctx, registry+"/"+GatewayGoldenPath); err == nil && d != "" {
		gp = registry + "/" + GatewayGoldenPath + "@" + d
	}
	return refusal.New(refusal.GatewayUnknown, at, "the route names gateway "+name+", which "+registry+" does not hold: publish the gateway service first, from the "+GatewayGoldenPath+" golden path").
		WithCLI("pacto block plan golden-path/" + name + " --start golden-path:" + gp + " --registry " + registry + " --owner <team>").
		WithMCP(`pacto_block_plan {"kind":"golden-path","name":"` + name + `","registry":"` + registry + `","owner":"<team>","start":{"golden_path":"` + gp + `"}}`)
}

// runs is where the service published at repo runs, as Options.Runs reads
// it; nil with no port, and nil for a repo under no registry (a push or
// publish whose change names none), which has no fleet to read.
func (k *Kernel) runs(ctx context.Context, repo string) []string {
	if k.o.Runs == nil || path.Dir(repo) == "." {
		return nil // a repository under no registry: no fleet names where it runs
	}
	return k.o.Runs(ctx, repo)
}

// routeApart is the note of route of service plan p through the gateway
// service gw (owned by owner, at field at) when gwIn and svcIn, where each
// runs (Options.Runs), share no environment, nil otherwise: a service or
// gateway that runs nowhere yet judges nothing.
func routeApart(p Plan, route, gw, owner, at string, gwIn, svcIn []string) *Note {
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

// RouteRefusals are the refusals the use check of a service plan answers
// for declarations, the contract of service name published under
// registry: the one check PlanChange runs, which pacto validate runs too,
// so a route through a gateway the registry does not hold is flagged on
// both (cold test r13 B2). A kernel that reads no registry judges nothing.
func (k *Kernel) RouteRefusals(ctx context.Context, name, registry string, declarations []byte) []refusal.Refusal {
	if k.o.Registry == nil {
		return nil
	}
	return k.uses(ctx, Plan{Kind: KindService, Name: name, Declarations: declarations,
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

// allowNext is the draft that admits service of domain, refused in env, on
// the configuration got: the entry its allow list takes, with env after @
// when the use u reaches another environment. nil when got serves only its
// own service or the consumer names no domain, as no entry admits either.
func allowNext(got servedConfig, u UseValue, domain, service, env string) *refusal.Call {
	if got.serve.Allow == "" || domain == "" {
		return nil
	}
	entry := domain + "/" + service
	if u.Environment != "" && u.Environment != env {
		entry += "@" + env
	}
	return &refusal.Call{Draft: string(KindService) + "/" + u.Service, Set: got.cfg.Name + "." + got.serve.Allow + "+=" + entry,
		Service: u.Service, Entry: entry, Edit: allowEdit(got.cfg, got.serve.Allow, entry)}
}

// allowEdit is the block edit, as JSON, that writes cfg again with entry
// appended to the list at the dotted path allow (an entry it holds is not
// added twice).
func allowEdit(cfg contract.Configuration, allow, entry string) string {
	// a deep copy: values read from a contract always marshal
	var values map[string]any
	b, _ := json.Marshal(cfg.Values)
	_ = json.Unmarshal(b, &values)
	if values == nil {
		values = map[string]any{}
	}
	at, steps := values, strings.Split(allow, ".")
	for _, k := range steps[:len(steps)-1] {
		next, ok := at[k].(map[string]any)
		if !ok {
			next = map[string]any{}
			at[k] = next
		}
		at = next
	}
	last := steps[len(steps)-1]
	list, _ := at[last].([]any)
	if !slices.Contains(list, any(entry)) {
		list = append(list, entry)
	}
	at[last] = list
	cfg.Values = values
	out, _ := json.Marshal(map[string]any{"remove_configuration_refs": []string{cfg.Name}, "add_configuration_refs": []contract.Configuration{cfg}})
	return string(out)
}

// admitted reports whether the serving configuration got admits the
// consumer c, the service its repository names (name, whatever its
// service.name says) of business domain domain, in each environment it runs in, the use u reaching
// u's environment or the same one; else the first environment it is
// refused in ("" for a contract that declares none).
func admitted(got servedConfig, u UseValue, c *contract.Contract, domain, name string) (string, bool) {
	envs := []string{""}
	if len(c.Environments) > 0 {
		envs = envs[:0]
		for _, e := range c.Environments {
			envs = append(envs, e.Name)
		}
	}
	for _, env := range envs {
		if !Admits(got.serve, got.cfg.Values, u.Service, domain, name, env, cmp.Or(u.Environment, env)) {
			return env, false
		}
	}
	return "", true
}

// AllowEntry is one entry of an allow list: a service of a domain, and
// the environment it is admitted from ("" for the same environment as the
// serving one).
type AllowEntry struct{ Domain, Service, Environment string }

// ParseAllowEntry reads s, "<domain>/<service>" or
// "<domain>/<service>@<environment>", each part a DNS label (never *).
func ParseAllowEntry(s string) (AllowEntry, error) {
	rest, env, at := strings.Cut(s, "@")
	domain, svc, _ := strings.Cut(rest, "/")
	if !k8sname.Label(domain) || !k8sname.Label(svc) || at && !k8sname.Label(env) {
		return AllowEntry{}, fmt.Errorf("%q is no <domain>/<service> or <domain>/<service>@<environment>", s)
	}
	return AllowEntry{Domain: domain, Service: svc, Environment: env}, nil
}

// Tenant is the tenant ID of e: "<domain>.<service>", or
// "<domain>.<service>.<environment>" when e names an environment. Loki,
// Tempo and Mimir accept dots and refuse / and @.
func (e AllowEntry) Tenant() string {
	return strings.Join(slices.DeleteFunc([]string{e.Domain, e.Service, e.Environment}, func(s string) bool { return s == "" }), ".")
}

// Admits reports whether serve, of a configuration of service provider
// with values, admits service of domain running in consumerEnv to use it
// in providerEnv: every service when serve.Allow is ServeAllowAny, only
// provider itself with no Allow, else an entry of the allow list at
// serve.Allow naming the service, with consumerEnv after @ or, with no @,
// only when both environments are the same.
func Admits(serve contract.InterfaceServe, values map[string]any, provider, domain, service, consumerEnv, providerEnv string) bool {
	switch serve.Allow {
	case contract.ServeAllowAny:
		return true
	case "":
		return service == provider
	}
	_, ok := Admitting(serve, values, domain, service, consumerEnv, providerEnv)
	return ok
}

// Admitting is the first entry of the allow list at serve.Allow in values
// that admits service of domain running in consumerEnv to use it in
// providerEnv (see [Admits]); false when none does.
func Admitting(serve contract.InterfaceServe, values map[string]any, domain, service, consumerEnv, providerEnv string) (AllowEntry, bool) {
	list, _ := valueAt(values, strings.Split(serve.Allow, "."))
	items, _ := list.([]any)
	for _, item := range items {
		s, _ := item.(string)
		e, err := ParseAllowEntry(s)
		if err == nil && e.Domain == domain && e.Service == service &&
			(e.Environment == "" && consumerEnv == providerEnv || e.Environment != "" && e.Environment == consumerEnv) {
			return e, true
		}
	}
	return AllowEntry{}, false
}

// familyGateway is the interface family whose served name a public route
// takes its certificate from (PublicRouteWithoutTLS): data the interface
// declares, read from the resolved contract.
const familyGateway = "gateway"

// usedServices are the services the uses cfg sets name, in slot order.
func usedServices(cfg contract.Configuration, slots []schemax.Slot) []string {
	var out []string
	for _, s := range slots {
		if v, ok := s.Value(cfg.Values).(string); ok && s.Kind == schemax.SlotUse {
			if u, err := ParseUseValue(v); err == nil {
				out = append(out, u.Service)
			}
		}
	}
	return out
}

// serviceRegistry is the registry path the service p plans is published
// under: the one its own reference names, else the change's registry. The
// services its uses name are services of that registry.
func serviceRegistry(p Plan) string {
	if strings.HasPrefix(p.Change.Name, contract.OCIScheme) {
		return path.Dir(repoOf(KindService, "", p.Change.Name))
	}
	return p.Change.Registry
}

// servedConfig is the configuration of a used service that serves a
// name: the service's contract, the configuration, the interface it
// resolves to, the serves entry and the digest the service was read at.
type servedConfig struct {
	provider *contract.Contract
	cfg      contract.Configuration
	iface    *contract.CanonicalInterface
	serve    contract.InterfaceServe
	digest   string
	files    map[string][]byte
}

// tls is the certificate the served configuration names, "" for none.
func (s servedConfig) tls() string {
	return servedTLS(s.cfg.Values)
}

// servedTLS is the certificate values name at tls.certificate, "" for
// none: a public route serves its own when it names one, else the
// gateway's.
func servedTLS(values map[string]any) string {
	t, _ := values["tls"].(map[string]any)
	cert, _ := t["certificate"].(string)
	return cert
}

// served reads the service u names in registry at the head of its
// repository and finds its configuration that serves serves (the one u
// names when it names one) in u's environment. A service the registry
// does not hold, one that runs in no such environment, one that serves
// nothing by that name and one with two configurations that do are
// ParameterOutOfRange at at.
func (k *Kernel) served(ctx context.Context, registry string, u UseValue, serves, at string) (servedConfig, *refusal.Refusal) {
	repo := repoOf(KindService, registry, u.Service)
	head, err := k.signedHead(ctx, repo)
	if re, ok := refusal.As(err); ok {
		return servedConfig{}, re
	}
	switch {
	case err != nil:
		return servedConfig{}, refusal.New(refusal.RegistryUnreadable, repo, "reading "+repo+": "+err.Error()+"; the service the value names is unknown")
	case head == "":
		return servedConfig{}, refusal.New(refusal.ParameterOutOfRange, at, "the value names "+u.Service+", which "+registry+" does not hold: "+k.servers(ctx, registry, serves))
	}
	b, r := k.resolve(ctx, Ref{Repo: repo, Digest: head})
	if r != nil {
		return servedConfig{}, r
	}
	c, err := contract.Parse(bytes.NewReader(b.Files["pacto.yaml"]))
	if err != nil {
		c = &contract.Contract{}
	}
	if u.Environment != "" && len(c.Environments) > 0 && !slices.ContainsFunc(c.Environments, func(e contract.Environment) bool { return e.Name == u.Environment }) {
		return servedConfig{}, refusal.New(refusal.ParameterOutOfRange, at, "The service "+u.Service+" runs in no environment "+u.Environment+": name one it declares")
	}
	found := k.serving(ctx, c, u, serves, head, b.Files)
	switch len(found) {
	case 0:
		return servedConfig{}, refusal.New(refusal.ParameterOutOfRange, at, "the value names "+u.String()+", which serves no "+serves+": "+k.servers(ctx, registry, serves))
	case 1:
		return found[0], nil
	}
	names := make([]string, len(found))
	for i, f := range found {
		names[i] = f.cfg.Name
	}
	return servedConfig{}, refusal.New(refusal.ParameterOutOfRange, at, fmt.Sprintf("The service %s has %s that serve %s (%s): write %s/<configuration>",
		u.Service, words.Count(len(found), "configuration", "configurations"), serves, listed(names), u.Service))
}

// serving is each configuration of provider c, read at digest head with
// files, that serves serves (only the one u names when it names one).
func (k *Kernel) serving(ctx context.Context, c *contract.Contract, u UseValue, serves, head string, files map[string][]byte) []servedConfig {
	var found []servedConfig
	for _, cfg := range c.Configurations {
		if u.Configuration != "" && cfg.Name != u.Configuration {
			continue
		}
		iface := k.interfaceOf(ctx, cfg.Ref)
		if i := slices.IndexFunc(iface.Serves, func(s contract.InterfaceServe) bool { return s.Name == serves }); i >= 0 {
			found = append(found, servedConfig{provider: c, cfg: cfg, iface: iface, serve: iface.Serves[i], digest: head, files: files})
		}
	}
	return found
}

// recordedDomain is the business domain the consumer published at repo
// records: the service.domain of its newest signature-verified revision
// (Options.SignedHead), whatever the plan's contract declares (declared).
// A declared domain that disagrees with the record is refused
// UseNotAllowed at at, since an allow list entry names the record. With
// no signed revision read (no fleet view, or a service never published
// signed) declared stands: the entry still names the repository's service.
func (k *Kernel) recordedDomain(ctx context.Context, repo, declared string, u UseValue, at string) (string, *refusal.Refusal) {
	if k.o.SignedHead == nil {
		return declared, nil
	}
	d, _ := k.o.SignedHead(ctx, repo)
	if d == "" {
		return declared, nil
	}
	b, r := k.resolve(ctx, Ref{Repo: repo, Digest: d})
	if r != nil {
		return "", r
	}
	c, r := ContractOf(b)
	if r != nil {
		return "", r
	}
	if recorded := c.Service.Domain; recorded != declared {
		return "", refusal.New(refusal.UseNotAllowed, at, "this contract declares business domain "+cmp.Or(declared, "(none)")+
			", but the signed revisions of "+repo+" record "+cmp.Or(recorded, "(none)")+", the domain "+u.Service+
			"'s allow list is checked against: publish the domain change without this use first")
	}
	return declared, nil
}

// signedHead is the digest a use reads the service published at repo at:
// its newest signature-verified revision (Options.SignedHead), refused
// NoSignedBundle when Pacto judged its revisions and none verified, else
// the repository's head as it is ("" for an empty repository).
func (k *Kernel) signedHead(ctx context.Context, repo string) (string, error) {
	if k.o.SignedHead != nil {
		d, judged := k.o.SignedHead(ctx, repo)
		switch {
		case d != "":
			return d, nil
		case judged:
			return "", refusal.New(refusal.NoSignedBundle, repo, "no revision of "+repo+
				" carries a publisher signature this installation verifies, so Pacto reads no allow list or business domain from it")
		}
	}
	return k.o.Registry.Head(ctx, repo)
}

// interfaceOf is the canonical interface ref resolves to: the interface
// itself, or the one the offering it names implements. An empty one for
// a ref that resolves to neither, which serves nothing.
func (k *Kernel) interfaceOf(ctx context.Context, ref string) *contract.CanonicalInterface {
	for range 2 {
		if ref == "" {
			break
		}
		b, r := k.resolve(ctx, ParseRef(contract.TrimOCIScheme(ref)))
		if r != nil {
			break
		}
		c, re := ContractOf(b)
		switch {
		case re != nil:
			return &contract.CanonicalInterface{}
		case c.Interface != nil:
			return c.Interface
		case c.Service.Implements == nil:
			return &contract.CanonicalInterface{}
		}
		ref = c.Service.Implements.Ref
	}
	return &contract.CanonicalInterface{}
}

// servers names the services of registry, on its first page, that serve
// serves, for a use whose value names none.
// ponytail: one page of MaxListPage services is read; a registry with more
// names the ones it read.
func (k *Kernel) servers(ctx context.Context, registry, serves string) string {
	page, err := k.o.Registry.List(ctx, ListQuery{Kind: KindService, Registry: registry, Limit: MaxListPage})
	var names []string
	for _, b := range page.Blocks {
		if b.Kind != KindService {
			continue
		}
		c, re := ContractOf(b)
		if re == nil && slices.ContainsFunc(c.Configurations, func(cfg contract.Configuration) bool {
			return slices.ContainsFunc(k.interfaceOf(ctx, cfg.Ref).Serves, func(s contract.InterfaceServe) bool { return s.Name == serves })
		}) {
			names = append(names, c.Service.Name)
		}
	}
	if err != nil || len(names) == 0 {
		return "no service of " + registry + " serves " + serves + " yet; publish one first"
	}
	return "name a service that serves " + serves + ": " + listed(names)
}

// usersBehind adds to p's impact every use of the service p plans when
// its configurations serve any name, or its published head did: the uses
// of its repository that set a value (Use.Via). A plan that no longer
// serves a name a use needs is BlockInUse, naming each user; one whose
// uses could not be read is refused too, since unknown is never "not in
// use". A plan of a service that serves nothing reaches none. A dropped
// head no use needs proposes its parts (removedHeads).
func (k *Kernel) usersBehind(ctx context.Context, p *Plan) []refusal.Refusal {
	if !writesService(*p) || k.o.Uses == nil {
		return nil
	}
	// a new service, or a head that does not read (the seal's to refuse), served nothing
	declared, head := declaredContract(*p), cmp.Or(k.headContract(ctx, *p), &contract.Contract{})
	now, was := k.servedNames(ctx, declared), k.servedNames(ctx, head)
	if len(now) == 0 && len(was) == 0 {
		return nil
	}
	uses, err := k.o.Uses(ctx, KindService, Ref{Repo: path.Join(serviceRegistry(*p), p.Name)})
	k.removedHeads(ctx, p, head, declared, uses, err)
	for _, u := range uses {
		if u.Via != "" {
			p.Impact = append(p.Impact, Affected{Service: u.Service, Why: u.Service + " uses " + p.Name + " at " + u.Via})
		}
	}
	var out []refusal.Refusal
	for _, name := range slices.Sorted(maps.Keys(was)) {
		if now[name] {
			continue
		}
		users := slices.DeleteFunc(slices.Clone(uses), func(u Use) bool { return u.Serves != name })
		switch {
		case err != nil:
			out = append(out, *refusal.New(refusal.BlockInUse, "configurations", "The service "+p.Name+" no longer serves "+name+", and what uses it could not be read: "+err.Error()))
		case len(users) > 0:
			out = append(out, *refusal.New(refusal.BlockInUse, "configurations", "The service "+p.Name+" no longer serves "+name+", and "+usesStill(users, p.Name)+
				" ("+places(users)+"): point them at another service or keep a configuration that serves "+name))
		}
	}
	return out
}

// servedNames are the names the configurations of c serve.
func (k *Kernel) servedNames(ctx context.Context, c *contract.Contract) map[string]bool {
	out := map[string]bool{}
	for _, cfg := range c.Configurations {
		for _, s := range k.interfaceOf(ctx, cfg.Ref).Serves {
			out[s.Name] = true
		}
	}
	return out
}

// usesStill says how many of uses set a value naming the service name,
// "" for none: "3 configurations still use edge-gw".
func usesStill(uses []Use, name string) string {
	n := 0
	for _, u := range uses {
		if u.Via != "" {
			n++
		}
	}
	switch n {
	case 0:
		return ""
	case 1:
		return "1 configuration still uses " + name
	}
	return fmt.Sprintf("%s still %s %s", words.Count(n, "configuration", "configurations"), words.Plural(n, "uses", "use"), name)
}
