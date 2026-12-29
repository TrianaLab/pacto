package fleet

import (
	"maps"
	"slices"
)

// GatewayAddresses is set, the edit that creates the new service named
// service as one change, with each configuration it adds that sends
// through a shared gateway (values.gateway) and names no host answering at
// the service's address through that gateway (GatewayFit) in each
// environment set declares (add_environments): values.host is the first
// environment's address and each environment's values file
// (set_environment_values) holds its own, as the builder writes them for
// one service. A host the edit already sets, once or for an environment,
// is kept. set is not changed; with no environment or no such
// configuration it is answered as it is.
func (q *Query) GatewayAddresses(service string, set map[string]any) map[string]any {
	var envs []string
	for _, e := range asList(set["add_environments"]) {
		if n, _ := asMap(e)["name"].(string); n != "" {
			envs = append(envs, n)
		}
	}
	if len(envs) == 0 {
		return set
	}
	out := maps.Clone(set)
	envVals := slices.Clone(asList(set["set_environment_values"]))
	typed := func(env, cfg string) bool {
		return slices.ContainsFunc(envVals, func(v any) bool {
			m := asMap(v)
			_, has := asMap(m["values"])["host"]
			return m["environment"] == env && m["configuration"] == cfg && has
		})
	}
	var cfgs []any
	for _, c := range asList(set["add_configuration_refs"]) {
		cfg := maps.Clone(asMap(c))
		values := maps.Clone(asMap(cfg["values"]))
		gw, _ := values["gateway"].(string)
		name, _ := cfg["name"].(string)
		if host, _ := values["host"].(string); gw == "" || host != "" || name == "" {
			cfgs = append(cfgs, c)
			continue
		}
		top := ""
		for _, a := range q.GatewayFit(service, gw, envs, nil).Addresses {
			if a.Host == "" || typed(a.Env, name) {
				continue
			}
			if top == "" {
				top = a.Host
				values["host"] = top
			}
			envVals = append(envVals, map[string]any{"environment": a.Env, "configuration": name, "values": map[string]any{"host": a.Host}})
		}
		cfg["values"] = values
		cfgs = append(cfgs, cfg)
	}
	out["add_configuration_refs"] = cfgs
	if len(envVals) > 0 {
		out["set_environment_values"] = envVals
	}
	return out
}

// asList is v as a JSON list, nil for anything else.
func asList(v any) []any { l, _ := v.([]any); return l }

// asMap is v as a JSON object, nil for anything else.
func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }
