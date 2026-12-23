package validation

import (
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// The needs and fields HostRefusals compares: a route's host and the
// certificate it names at tls.certificate, and, under one parent of a
// head's schema, the route and the DNS record its route and hostname needs
// name. The certificate core takes one host and the dns-record core one
// name.
const (
	hostField       = "host"
	recordNameField = "name"
	certificateNeed = "tls.certificate"
	routeNeed       = "route"
	hostnameNeed    = "hostname"
)

// HostRefusals is HostsDisagree for each configuration of c whose host
// differs from the host of the route that reaches it: the certificate a
// route names at tls.certificate, and the DNS record a head's hostname need
// names beside the route its route need names under the same parent. It
// compares the configurations' own values, then each environment's values
// (envValues, configuration name to values) over them. schemaOf is the
// offering schema of a configuration, nil when unread; a configuration with
// none is left out. The first disagreement of a configuration is the one
// reported.
func HostRefusals(c *contract.Contract, schemaOf func(configuration string) map[string]any, envValues func(contract.Environment) map[string]any) []refusal.Refusal {
	slots := map[string][]schemax.Slot{}
	base := map[string]map[string]any{}
	for _, cfg := range c.Configurations {
		if doc := schemaOf(cfg.Name); doc != nil {
			slots[cfg.Name] = schemax.Slots(doc)
		}
		base[cfg.Name] = cfg.Values
	}
	var out []refusal.Refusal
	seen := map[string]bool{}
	add := func(rs []refusal.Refusal) {
		for _, r := range rs {
			if !seen[r.Path] {
				seen[r.Path] = true
				out = append(out, r)
			}
		}
	}
	add(hostsDisagree(c, slots, base, ""))
	for _, e := range c.Environments {
		file := envValues(e)
		vals := map[string]map[string]any{}
		for name, v := range base {
			vals[name], _ = EffectiveValues(v, file[name]).(map[string]any)
		}
		add(hostsDisagree(c, slots, vals, e.Name))
	}
	return out
}

// hostsDisagree is HostsDisagree for each disagreement among vals, the
// values of each configuration of c in env ("" for the configurations' own).
func hostsDisagree(c *contract.Contract, slots map[string][]schemax.Slot, vals map[string]map[string]any, env string) []refusal.Refusal {
	var out []refusal.Refusal
	for _, cfg := range c.Configurations {
		routes := map[string]string{} // parent -> the route its route need names
		for _, s := range slots[cfg.Name] {
			if s.Kind != schemax.SlotNeed {
				continue
			}
			named, _ := s.Value(vals[cfg.Name]).(string)
			parent, leaf := splitPath(s.Path)
			switch {
			case s.Path == certificateNeed:
				out = appendDisagree(out, cfg.Name, vals[cfg.Name], named, hostField, vals, env)
			case leaf == routeNeed:
				routes[parent] = named
			}
		}
		for _, s := range slots[cfg.Name] {
			parent, leaf := splitPath(s.Path)
			named, _ := s.Value(vals[cfg.Name]).(string)
			if route := routes[parent]; s.Kind == schemax.SlotNeed && leaf == hostnameNeed && route != "" {
				out = appendDisagree(out, route, vals[route], named, recordNameField, vals, env)
			}
		}
	}
	return out
}

// splitPath is a slot path's parent ("" at the root) and its last field.
func splitPath(p string) (parent, leaf string) {
	i := strings.LastIndex(p, ".")
	return p[:max(i, 0)], p[i+1:]
}

// appendDisagree is out with HostsDisagree when the host the route sets in
// values differs from field of the configuration other, both set.
func appendDisagree(out []refusal.Refusal, route string, values map[string]any, other, field string, vals map[string]map[string]any, env string) []refusal.Refusal {
	host, _ := values[hostField].(string)
	theirs, _ := vals[other][field].(string)
	if host == "" || theirs == "" || SameHost(host, theirs) {
		return out
	}
	in := ""
	if env != "" {
		in = " in environment " + env
	}
	return append(out, *refusal.New(refusal.HostsDisagree, "configurations."+other+".values."+field,
		"route "+route+" serves "+host+in+", and "+other+" sets "+field+" "+theirs))
}
