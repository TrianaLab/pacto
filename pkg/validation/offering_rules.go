package validation

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// AllowedLists are the lists of the installation an environment targets,
// by name: the values a field closed with x-pacto-allowed may take. An
// empty list allows nothing; a nil *AllowedLists is a list nobody read,
// which checks nothing and passes nothing.
type AllowedLists struct {
	Domains, Issuers, IdentityProviders, Models, StorageLocations []string
}

// Named is the list l holds under name, one of schemax.AllowedListNames;
// nil for any other name.
func (l *AllowedLists) Named(name string) []string {
	switch name {
	case schemax.AllowedDomains:
		return l.Domains
	case schemax.AllowedIssuers:
		return l.Issuers
	case schemax.AllowedIdentityProviders:
		return l.IdentityProviders
	case schemax.AllowedModels:
		return l.Models
	case schemax.AllowedStorageLocations:
		return l.StorageLocations
	}
	return nil
}

// RuleFinding is one value an offering's keyword rules refuse, or a note
// (family info) that a rule could not be checked: its code, its path inside
// the values, what happened (the field left out: callers write
// "<field>: <message>") and the next step.
type RuleFinding struct {
	Code    refusal.Code
	Path    []string
	Message string
	Next    string
}

// note reports whether f is a note, never a refusal.
func (f RuleFinding) note() bool {
	e, _ := refusal.Lookup(f.Code)
	return e.Family == refusal.FamilyInfo
}

// checkOfferingRules applies the keyword rules of the offering schema doc
// to values: each field closed against an installation list
// (x-pacto-allowed, see [allowedFindings]) and each field naming another
// configuration of the same consumer (x-pacto-dependency, see
// [dependencyFindings]), in key order. refs are the consumer's
// configurations, resolved; lists those of the target installation.
// x-pacto-refusal is read where violations are coded (see [refusalCode]).
// base, when given, are the values set once: an environment's set reads a
// sibling it leaves out (the issuer beside its host) there.
func checkOfferingRules(doc, values any, refs ConfigRefs, lists *AllowedLists, base ...any) []RuleFinding {
	var out []RuleFinding
	eachRuleField(doc, values, nil, func(node map[string]any, at []string, v any) {
		if list, ok := schemax.Allowed(node); ok {
			issuer := siblingIssuer(doc, values, at)
			for _, b := range base {
				issuer = cmp.Or(issuer, siblingIssuer(doc, b, at))
			}
			out = append(out, allowedFindings(list, at, v, lists, writeOnlyAt(doc, at), issuer)...)
		}
		if slug, ok := schemax.Dependency(node); ok {
			out = append(out, dependencyFindings(slug, at, v, refs)...)
		}
	})
	return out
}

// eachRuleField calls fn with each schema node under node's properties
// that values sets (a null removes a value and sets none), at its path,
// with the value.
// ponytail: properties only, no items or junctions; a rule inside an array
// item is not read until an offering needs one.
func eachRuleField(node any, values any, at []string, fn func(node map[string]any, at []string, v any)) {
	props, _ := asMap(node)["properties"].(map[string]any)
	set := asMap(values)
	for _, k := range slices.Sorted(maps.Keys(props)) {
		sub, v := asMap(props[k]), set[k]
		if v == nil {
			continue
		}
		p := append(slices.Clone(at), k)
		fn(sub, p, v)
		eachRuleField(sub, v, p, fn)
	}
}

// asMap is v as an object, nil when it is none.
func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

// allowedRule is how one installation list refuses: its code, its words
// and its chart value.
type allowedRule struct {
	code        refusal.Code
	label, key  string
	allowedText string // the next step's verb phrase before the list
}

var allowedRules = map[string]allowedRule{
	schemax.AllowedDomains:           {refusal.HostNotAllowed, "domains", "platform.allowed.domains", "use a host under "},
	schemax.AllowedIssuers:           {refusal.IssuerNotAllowed, "issuers", "platform.allowed.issuers", "use one of "},
	schemax.AllowedIdentityProviders: {refusal.IdentityProviderNotAllowed, "identity providers", "platform.allowed.identityProviders", "use one of "},
	// A model the environment's installation does not allow is a class not
	// offered there: the code table already holds it.
	schemax.AllowedModels:           {refusal.ClassNotOffered, "models", "platform.allowed.models", "use one of "},
	schemax.AllowedStorageLocations: {refusal.StorageLocationNotAllowed, "storage locations", "platform.allowed.storageLocations", "use one of "},
}

// allowedUncheckedNext is the catalog's next step for a value no allowed
// list was read for (cold test r14 M24), so every surface says the same.
var allowedUncheckedNext = func() string { e, _ := refusal.Lookup(refusal.AllowedListUnchecked); return e.Next }()

// allowedFindings judges v, the value at path at of a field closed against
// the installation list named list: nothing when the list holds it, the
// list's code when it does not (the value left out when secret), and a
// note when no list was read. A value that is no string is the schema's.
func allowedFindings(list string, at []string, v any, lists *AllowedLists, secret bool, issuer string) []RuleFinding {
	s, isString := v.(string)
	if !isString {
		return nil
	}
	rule := allowedRules[list]
	if lists == nil {
		return []RuleFinding{{Code: refusal.AllowedListUnchecked, Path: at,
			Message: "unchecked here: the Stage gate checks it against the allowed " + rule.label + " of the installation each environment targets",
			Next:    allowedUncheckedNext}}
	}
	allowed := lists.Named(list)
	ok := slices.Contains(allowed, s)
	if list == schemax.AllowedDomains {
		ok = HostAllowedFor(s, issuer, allowed)
	}
	if ok {
		return nil
	}
	what := s
	if secret {
		what = "the value"
	}
	next, named := "ask the platform team to add it to "+rule.key, "none"
	if len(allowed) > 0 {
		named = strings.Join(allowed, ", ")
		next = rule.allowedText + named + ", or " + next
	}
	if list == schemax.AllowedDomains && InternalIssuer(issuer) {
		next = "use a name inside the cluster, such as the Service the app reaches, or " + next
	}
	return []RuleFinding{{Code: rule.code, Path: at, Message: what + " is outside the installation's allowed " + rule.label + " (" + named + ")", Next: next}}
}

// AllowedHostsSentence says which domains a host may sit under, as an
// input schema and the form read it.
func AllowedHostsSentence(domains []string) string {
	return "The installation allows hosts under " + strings.Join(domains, ", ") + "."
}

// InternalIssuer reports whether issuer signs certificates trusted only
// inside the platform, read from its name: the dashboard's issuerHint
// reads the same words (internal, private, cluster).
// ponytail: the installation's allowed list names issuers without a kind,
// so the name decides; give each allowed issuer a kind in the installation
// list when a name says nothing.
func InternalIssuer(issuer string) bool {
	i := strings.ToLower(issuer)
	return strings.Contains(i, "internal") || strings.Contains(i, "private") || strings.Contains(i, "cluster")
}

// InClusterHost reports whether the cluster resolves host on its own: a
// bare Service name, or a name under svc or cluster.local.
func InClusterHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	return h != "" && !strings.Contains(h, "*") && (!strings.Contains(h, ".") ||
		strings.HasSuffix(h, ".svc") || strings.HasSuffix(h, ".cluster.local"))
}

// HostAllowedFor is the one host rule (cold test r15 B1): a host under the
// allowed domains, or, for a certificate signed by an internal issuer, a
// name inside the cluster, which needs no DNS record. Every surface that
// suggests a host checks it against this rule first.
func HostAllowedFor(host, issuer string, domains []string) bool {
	return hostAllowed(host, domains) || InternalIssuer(issuer) && InClusterHost(host)
}

// siblingIssuer is the issuer set beside the field at at: the string value
// of a sibling field closed against the installation's issuers, "" when
// none is set.
func siblingIssuer(doc, values any, at []string) string {
	for _, v := range AllowedValues(doc, values, schemax.AllowedIssuers) {
		if slices.Equal(v.Path[:len(v.Path)-1], at[:len(at)-1]) {
			return v.Value
		}
	}
	return ""
}

// hostAllowed reports whether host is one of domains or under one,
// case-insensitive and with a trailing dot removed; a wildcard is never
// allowed.
func hostAllowed(host string, domains []string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if h == "" || strings.Contains(h, "*") {
		return false
	}
	for _, d := range domains {
		d = strings.ToLower(strings.TrimSuffix(d, "."))
		if d != "" && (h == d || strings.HasSuffix(h, "."+d)) {
			return true
		}
	}
	return false
}

// dependencyFindings judges v, the value at path at of a field that names
// another configuration of the consumer providing offering slug: nothing
// when refs resolves that configuration to slug, ParameterOutOfRange with
// the configurations that do when it names none of them, and a note when
// the configuration it names did not resolve or no refs were read.
func dependencyFindings(slug string, at []string, v any, refs ConfigRefs) []RuleFinding {
	name, isString := v.(string)
	if !isString {
		return nil
	}
	r, found := refs[name]
	switch {
	case found && r.Err == nil && Provides(r, slug):
		return nil
	case refs == nil || found && r.Err != nil:
		return []RuleFinding{{Code: refusal.DependencyOfferingUnchecked, Path: at,
			Message: "configuration " + name + " did not resolve, so whether it provides " + slug + " is unknown",
			Next:    "resolve the configuration's ref, then pacto validate --closure"}}
	}
	var candidates []string
	for _, n := range slices.Sorted(maps.Keys(refs)) {
		if Provides(refs[n], slug) && !environmentKey(n) {
			candidates = append(candidates, n)
		}
	}
	next := "add a configuration whose ref is a " + slug + " offering and name it here"
	if len(candidates) > 0 {
		next = "name one of " + strings.Join(candidates, ", ")
	}
	return []RuleFinding{{Code: refusal.ParameterOutOfRange, Path: at,
		Message: name + " is no configuration of this service providing " + slug, Next: next}}
}

// Provides reports whether r, a resolved configuration, provides what a
// dependency slot names (x-pacto-dependency): its offering's name, or the
// name of the canonical interface that offering implements.
func Provides(r ResolvedConfigRef, slug string) bool {
	if r.Offering == nil {
		return false
	}
	return r.Offering.Service.Offering == slug || r.Interface != nil && r.Interface.Contract != nil && r.Interface.Contract.Service.Name == slug
}

// belowFindings refuses each parameter of the offering schema doc that
// names a sibling with x-pacto-below and is not below it in effective, the
// merged values, each side read with its schema default when unset: at the
// parameter when effective sets it, else at the sibling. A pair neither side
// of which is set is the offering author's, never the consumer's.
// ponytail: properties only, as eachRuleField walks them.
func belowFindings(doc map[string]any, effective any) []RuleFinding {
	var vals map[string]any
	b, _ := json.Marshal(effective) // numbers as float64 on both sides
	_ = json.Unmarshal(b, &vals)
	var out []RuleFinding
	var visit func(node map[string]any, set map[string]any, at []string)
	visit = func(node map[string]any, set map[string]any, at []string) {
		props := asMap(node["properties"])
		for _, k := range slices.Sorted(maps.Keys(props)) {
			other, ok := schemax.Below(asMap(props[k]))
			if !ok {
				continue
			}
			a, aSet := numberOr(set[k], asMap(props[k])["default"])
			bv, bSet := numberOr(set[other], asMap(props[other])["default"])
			_, setA := set[k]
			_, setB := set[other]
			if !aSet || !bSet || !setA && !setB || a < bv {
				continue
			}
			field := k
			if !setA {
				field = other
			}
			out = append(out, RuleFinding{Code: refusal.ParameterNotBelow, Path: append(slices.Clone(at), field),
				Message: k + " (" + strconv.FormatFloat(a, 'f', -1, 64) + ") is not below " + other + " (" + strconv.FormatFloat(bv, 'f', -1, 64) + ")",
				Next:    "set " + k + " below " + other + ", or raise " + other})
		}
		eachRuleField(node, set, at, func(sub map[string]any, p []string, v any) {
			if m, isMap := v.(map[string]any); isMap && len(p) == len(at)+1 {
				visit(sub, m, p)
			}
		})
	}
	visit(doc, vals, nil)
	return out
}

// numberOr is v as a number, else def as one; ok is false when neither is.
func numberOr(v, def any) (float64, bool) {
	for _, x := range []any{v, def} {
		if f, ok := x.(float64); ok {
			return f, true
		}
	}
	return 0, false
}

// ruleKind is a violation an offering's coded rule (x-pacto-refusal)
// answers: the kind the schema reported and the rule's next step.
type ruleKind struct {
	jsonschema.ErrorKind
	next string
}

// refusalCode is the code and next step of the coded rule a violation at
// schemaURL (its subschema's absolute location) lies under: the deepest
// node on the way from the root of doc that names a parameters code with
// x-pacto-refusal, its description the next step (the catalog's when it
// has none). ok is false when no node on the way names one.
func refusalCode(doc any, schemaURL string) (code refusal.Code, next string, ok bool) {
	_, frag, _ := strings.Cut(schemaURL, "#")
	segs := strings.Split(frag, "/")[1:] // "" is the root, "/allOf/0/then" a path
	node := doc
	for i := 0; ; i++ {
		if c, nx, found := schemax.Refusal(asMap(node)); found {
			e, _ := refusal.Lookup(c)
			code, next, ok = c, cmp.Or(nx, e.Next), true
		}
		if i == len(segs) {
			return code, next, ok
		}
		seg := strings.NewReplacer("~1", "/", "~0", "~").Replace(segs[i])
		if list, isList := node.([]any); isList {
			node = nil
			if j, err := strconv.Atoi(seg); err == nil && j < len(list) {
				node = list[j]
			}
		} else {
			node = asMap(node)[seg]
		}
	}
}

// AllowedValue is a string value set at Path in a field closed against an
// installation list.
type AllowedValue struct {
	Path  []string
	Value string
}

// AllowedValues is every string value values sets in a field of the offering
// schema doc closed against the installation list named list, in key order:
// the hosts a consumer asks for when list is schemax.AllowedDomains.
func AllowedValues(doc, values any, list string) []AllowedValue {
	var out []AllowedValue
	eachRuleField(doc, values, nil, func(node map[string]any, at []string, v any) {
		s, isString := v.(string)
		if l, ok := schemax.Allowed(node); ok && l == list && isString {
			out = append(out, AllowedValue{Path: at, Value: s})
		}
	})
	return out
}

// SameHost reports whether a and b name the same host, case-insensitive
// and with a trailing dot removed.
func SameHost(a, b string) bool {
	return strings.EqualFold(strings.TrimSuffix(a, "."), strings.TrimSuffix(b, "."))
}

// checkInterfaceRefs refuses each inline value of cfg for a root property
// of r's offering schema closed with x-pacto-interface that names none of
// c's interfaces with a port, or one of a type the route does not send to
// (a gRPC route to a grpc interface, an HTTP route to any other,
// schemax.RouteFits): RoutePortNotAnInterface, naming the interfaces that
// fit. The port of the one it names fills the sibling the
// keyword names when the claim renders (delivery).
func checkInterfaceRefs(res *ValidationResult, path string, c *contract.Contract, cfg contract.Configuration, r ResolvedConfigRef) {
	doc, offering, _ := offeringDoc(r)
	if !offering {
		return
	}
	props, _ := asMap(doc)["properties"].(map[string]any)
	var fit []string
	for _, i := range c.Interfaces {
		if i.Port > 0 && schemax.RouteFits(r.Offering.Service.Offering, i.Type) {
			fit = append(fit, i.Name)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(props)) {
		name, set := cfg.Values[k].(string)
		if _, ok := schemax.Interface(asMap(props[k])); !ok || !set || slices.Contains(fit, name) {
			continue
		}
		next := "declare an interface with a port in interfaces[] and name it here"
		if len(fit) > 0 {
			next = "name one of " + strings.Join(fit, ", ")
		}
		res.addFieldError(path, string(refusal.RoutePortNotAnInterface), "configuration "+cfg.Name+": "+k+": "+name+
			" is none of the service's interfaces with a port a "+r.Offering.Service.Offering+" sends to. Next: "+next, k)
	}
}

// AllowedRefusals are the inline values of c's configurations, resolved in
// refs, that lists, the installation's allowed lists, refuse: each with
// its code (HostNotAllowed, IssuerNotAllowed and the rest of
// allowedRules) at configurations.<name>.values.<path> and the next step
// naming what the list allows. A plan refuses with them before anything
// publishes (cold test r2 C4); nil lists, an unread offering and an
// allowed value refuse nothing.
func AllowedRefusals(c *contract.Contract, refs ConfigRefs, lists *AllowedLists) []refusal.Refusal {
	if lists == nil {
		return nil
	}
	var out []refusal.Refusal
	for _, cfg := range c.Configurations {
		doc, offering, _ := offeringDoc(refs[cfg.Name])
		if !offering || len(cfg.Values) == 0 {
			continue
		}
		for _, f := range checkOfferingRules(doc, EffectiveValues(cfg.Values, nil), refs, lists) {
			if _, closed := allowedCodes[f.Code]; closed {
				out = append(out, *refusal.New(f.Code, "configurations."+cfg.Name+".values."+strings.Join(f.Path, "."), f.Message+": "+f.Next))
			}
		}
	}
	return out
}

// AllowedUnread is, for each value of the configurations c names in cfgs
// that an installation list closes (a host, an issuer, a storage
// location), the note that no list was read, so the value is judged when
// the change is planned against its environment (cold test r13 M16).
func AllowedUnread(c *contract.Contract, refs ConfigRefs, cfgs map[string]bool) []RuleFinding {
	var out []RuleFinding
	for _, cfg := range c.Configurations {
		doc, offering, _ := offeringDoc(refs[cfg.Name])
		if !offering || !cfgs[cfg.Name] {
			continue
		}
		for _, f := range checkOfferingRules(doc, EffectiveValues(cfg.Values, nil), refs, nil) {
			if f.Code == refusal.AllowedListUnchecked {
				f.Path = append([]string{"configurations", cfg.Name, "values"}, f.Path...)
				out = append(out, f)
			}
		}
	}
	return out
}

// allowedCodes are the codes an installation list refuses with.
var allowedCodes = func() map[refusal.Code]bool {
	out := map[refusal.Code]bool{}
	for _, r := range allowedRules {
		out[r.code] = true
	}
	return out
}()
