package fleet

import (
	"maps"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/refusal"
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
//
// A gateway Pacto read that serves no domain in an environment gives the
// configuration no address there: that is ParameterRequired at the
// configuration's host (decision 2.4), so the combine flow never routes a
// block to nowhere. A gateway it did not read refuses nothing here: its
// address is unknown, and the route check says a gateway the registry does
// not hold (GatewayUnknown).
func (q *Query) GatewayAddresses(service string, set map[string]any) (map[string]any, *refusal.Refusal) {
	var envs []string
	for _, e := range asList(set["add_environments"]) {
		if n, _ := asMap(e)["name"].(string); n != "" {
			envs = append(envs, n)
		}
	}
	if len(envs) == 0 {
		return set, nil
	}
	out := maps.Clone(set)
	envVals := slices.Clone(asList(set["set_environment_values"]))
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
		var r *refusal.Refusal
		if envVals, r = q.gatewayHosts(service, gw, name, envs, values, envVals); r != nil {
			return nil, r
		}
		cfg["values"] = values
		cfgs = append(cfgs, cfg)
	}
	out["add_configuration_refs"] = cfgs
	if len(envVals) > 0 {
		out["set_environment_values"] = envVals
	}
	return out, nil
}

// gatewayHosts writes the address of configuration name, through gateway
// gw, into values (its first environment's) and envVals (each environment's
// values file), keeping a host envVals already sets; a gateway Pacto read
// that serves no domain in an environment is ParameterRequired at the host.
func (q *Query) gatewayHosts(service, gw, name string, envs []string, values map[string]any, envVals []any) ([]any, *refusal.Refusal) {
	typed := func(env string) bool {
		return slices.ContainsFunc(envVals, func(v any) bool {
			m := asMap(v)
			_, has := asMap(m["values"])["host"]
			return m["environment"] == env && m["configuration"] == name && has
		})
	}
	fit := q.GatewayFit(service, gw, envs, nil)
	for _, a := range fit.Addresses {
		switch {
		case typed(a.Env):
		case a.Host == "" && fit.Read:
			return nil, refusal.New(refusal.ParameterRequired, "configurations."+name+".values.host",
				"The gateway "+gw+" serves no domain in "+a.Env+", so "+name+" has no address there: set its host for "+a.Env+", or route it through a gateway that serves a domain there.")
		case a.Host == "":
		default:
			if _, set := values["host"]; !set {
				values["host"] = a.Host
			}
			envVals = append(envVals, map[string]any{"environment": a.Env, "configuration": name, "values": map[string]any{"host": a.Host}})
		}
	}
	return envVals, nil
}

// asList is v as a JSON list, nil for anything else.
func asList(v any) []any { l, _ := v.([]any); return l }

// asMap is v as a JSON object, nil for anything else.
func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }
