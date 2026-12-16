package block

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	mmsemver "github.com/Masterminds/semver/v3"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/k8sname"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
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
// they reach and the refusals.
type useRead struct {
	pins     map[string]string
	impact   []Affected
	refusals []refusal.Refusal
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

// uses resolves each use the configurations of service plan p set: a
// value at a use (schemax.Slots) of its offering's schema. Each names a
// service of p's registry, read at the head of its repository and pinned
// at that digest, holding a configuration that serves the slot's served
// name (served).
func (k *Kernel) uses(ctx context.Context, p Plan) useRead {
	out := useRead{pins: map[string]string{}}
	if p.Kind != KindService || removes(p.Change) {
		return out
	}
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
	part := "this route is part of " + head + " and sends to its " + s.Name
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
	if r != nil {
		out.refusals = append(out.refusals, *r)
		return
	}
	if env, ok := admitted(got, u, c, p.Name); !ok {
		who := cmp.Or(c.Service.Name, p.Name)
		if c.Service.Domain != "" {
			who = c.Service.Domain + "/" + who
		}
		if env != "" {
			who += " in " + env
		}
		r := refusal.New(refusal.UseNotAllowed, at, u.Service+" does not allow "+who)
		r.Next = allowNext(got, u, c.Service.Domain, cmp.Or(c.Service.Name, p.Name), env)
		out.refusals = append(out.refusals, *r)
		return
	}
	out.pins[v] = got.digest
	out.impact = append(out.impact, Affected{Service: u.Service, Why: u.Service + " serves " + s.Serves + " to configuration " + cfg.Name + " of " + p.Name + "; the plan pins it at " + got.digest})
	if got.iface.Family == familyGateway && cfg.Values["visibility"] == "public" && got.tls() == "" && servedTLS(cfg.Values) == "" {
		out.refusals = append(out.refusals, *refusal.New(refusal.PublicRouteWithoutTLS, "configurations."+cfg.Name+".values.visibility",
			"route "+cfg.Name+" is public through gateway "+u.Service+", which names no tls.certificate: attach a certificate to "+u.Service+", or make the route internal"))
	}
}

// allowNext is the draft that admits service of domain, refused in env, on
// the configuration got: the entry its allow list takes, with env after @
// when the use u reaches another environment. nil when got serves only its
// own service or the consumer names no domain, as no entry admits either.
func allowNext(got servedConfig, u UseValue, domain, service, env string) *refusal.Next {
	if got.serve.Allow == "" || domain == "" {
		return nil
	}
	entry := domain + "/" + service
	if u.Environment != "" && u.Environment != env {
		entry += "@" + env
	}
	return &refusal.Next{Draft: string(KindService) + "/" + u.Service, Set: got.cfg.Name + "." + got.serve.Allow + "+=" + entry}
}

// admitted reports whether the serving configuration got admits the
// consumer c (planned as name) in each environment it runs in, the use u
// reaching u's environment or the same one; else the first environment it
// is refused in ("" for a contract that declares none).
func admitted(got servedConfig, u UseValue, c *contract.Contract, name string) (string, bool) {
	envs := []string{""}
	if len(c.Environments) > 0 {
		envs = envs[:0]
		for _, e := range c.Environments {
			envs = append(envs, e.Name)
		}
	}
	for _, env := range envs {
		if !Admits(got.serve, got.cfg.Values, u.Service, c.Service.Domain, cmp.Or(c.Service.Name, name), env, cmp.Or(u.Environment, env)) {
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
	head, err := k.o.Registry.Head(ctx, repo)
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
		return servedConfig{}, refusal.New(refusal.ParameterOutOfRange, at, u.Service+" runs in no environment "+u.Environment+": name one it declares")
	}
	var found []servedConfig
	for _, cfg := range c.Configurations {
		if u.Configuration != "" && cfg.Name != u.Configuration {
			continue
		}
		iface := k.interfaceOf(ctx, cfg.Ref)
		if i := slices.IndexFunc(iface.Serves, func(s contract.InterfaceServe) bool { return s.Name == serves }); i >= 0 {
			found = append(found, servedConfig{provider: c, cfg: cfg, iface: iface, serve: iface.Serves[i], digest: head})
		}
	}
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
	return servedConfig{}, refusal.New(refusal.ParameterOutOfRange, at, fmt.Sprintf("%s has %d configurations that serve %s (%s): write %s/<configuration>",
		u.Service, len(found), serves, listed(names), u.Service))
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
	if p.Kind != KindService || k.o.Uses == nil {
		return nil
	}
	declared, head := declaredContract(*p), k.headContract(ctx, *p)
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
			out = append(out, *refusal.New(refusal.BlockInUse, "configurations", p.Name+" no longer serves "+name+", and what uses it could not be read: "+err.Error()))
		case len(users) > 0:
			out = append(out, *refusal.New(refusal.BlockInUse, "configurations", p.Name+" no longer serves "+name+", and "+usesStill(users, p.Name)+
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

// headContract is the contract at the head of the repository of the
// service p plans, an empty one when none reads (the head's own read is
// the seal's to refuse).
func (k *Kernel) headContract(ctx context.Context, p Plan) *contract.Contract {
	repo := path.Join(serviceRegistry(p), p.Name)
	if k.o.Registry == nil {
		return &contract.Contract{}
	}
	if head, err := k.o.Registry.Head(ctx, repo); err == nil && head != "" {
		if b, r := k.resolve(ctx, Ref{Repo: repo, Digest: head}); r == nil {
			if c, re := ContractOf(b); re == nil {
				return c
			}
		}
	}
	return &contract.Contract{}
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
	return fmt.Sprintf("%d configurations still use %s", n, name)
}
