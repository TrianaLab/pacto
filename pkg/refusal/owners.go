package refusal

import (
	"encoding/json"
	"strings"
)

// FieldOwnersRule is the one field-ownership rule every surface states in
// these words (pacto block plan --help, the MCP tool description and
// capabilities, the ExtensionOwnerMismatch next step): each level sets
// what it owns (unified audit R9-26, RC80).
const FieldOwnersRule = "Each level sets what it owns: an adapter field marked x-pacto-owner: platform is set by the offering in adapterValues, " +
	"a default and limit for every service using it; any other adapter field by each service in values.extensions.<adapter>. " +
	"A field set by the other owner is ExtensionOwnerMismatch."

// OwnerNext is the next step of an ExtensionOwnerMismatch at field, a
// field owned by owner ("platform" or "consumer") that the other one set,
// on the offering offering ("" when unknown), as a CLI command and an MCP
// call: the platform's field moves to the offering's adapterValues, the
// consumer's to each service's values.extensions.
func OwnerNext(owner, offering, field string) (cli, mcp string) {
	name := offering
	if name == "" {
		name = "<offering>"
	}
	if owner == "platform" {
		call := MCPCall("pacto_block_plan", struct {
			Kind     string            `json:"kind"`
			Name     string            `json:"name"`
			Edit     map[string]string `json:"edit"`
			Registry string            `json:"registry"`
		}{"offering", name, map[string]string{"adapterValues." + field: "<value>"}, RegistryPlaceholder})
		return "remove " + field + " from the service's values.extensions; the offering's owner sets it for every service: pacto block plan offering/" + name +
				" --set 'adapterValues." + field + "=<value>' --registry " + RegistryPlaceholder,
			call + ", planned by the offering's owner, after removing " + field + " from values.extensions"
	}
	return "remove adapterValues." + field + " from the offering's binding (plan it again without it): each service sets " + field + " in its values.extensions.<adapter>",
		"pacto_block_plan with the same offering edit without adapterValues." + field + ": each service sets " + field + " in its values.extensions.<adapter>"
}

// MCPCall is an MCP call as an agent types it: the tool, then its
// arguments as one JSON object in args' field order, every value encoded
// by the JSON encoder (never spliced between quotes) and with no HTML
// escaping, so a placeholder reads <name>.
func MCPCall(tool string, args any) string {
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(args) // plain structs of strings always encode
	return tool + " " + strings.TrimSuffix(b.String(), "\n")
}

// ParamsHint is the one step a parameter refusal names to read an
// offering's parameters, the same on the CLI and over MCP (unified audit
// R11-32, RC18): the offering's input schema by kind and name, which lists
// every parameter with its enum, bounds and default. pacto fleet get <name>
// is no such step: it is ambiguous where an interface shares the name and
// lists no parameters.
func ParamsHint(offering string) string {
	return "; pacto block get offering/" + offering + " --detail input_schema lists the parameters (" + ParamsMCP(offering) + ")"
}

// ParamsMCP is ParamsHint's MCP call.
func ParamsMCP(offering string) string {
	return MCPCall("pacto_block_get", struct {
		Ref    string `json:"ref"`
		Detail string `json:"detail"`
	}{"offering/" + offering, "input_schema"})
}

// PlatformFieldsSay is what a refusal says of the fields an offering's
// adapterValues may set on one adapter, from its schema's owner record
// (unified audit R11-34, RC80): their names, or that it has none, so
// adapterValues sets nothing on it.
func PlatformFieldsSay(fields []string) string {
	if len(fields) == 0 {
		return "the adapter marks no field x-pacto-owner: platform, so adapterValues sets nothing on it"
	}
	return "the adapter's platform-owned fields, which adapterValues sets: " + strings.Join(fields, ", ")
}
