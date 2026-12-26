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
