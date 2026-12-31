package adapterkit

import (
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// MissingOutputs lists what status, the schema of a composite's status,
// and keys, the keys of its connection Secret, lack of the outputs an
// interface declares: each of paths (dotted, under status) the schema
// does not declare, or not typed typ when typ is set, as status.<path>;
// then each of wantKeys absent from keys, as "connection secret key <k>".
// Empty when complete.
func MissingOutputs(status map[string]any, keys, paths, wantKeys []string, typ string) []string {
	var missing []string
	for _, p := range paths {
		n, _ := node(status, strings.Split(p, "."))
		if n == nil || n["type"] == nil || typ != "" && n["type"] != typ {
			missing = append(missing, "status."+p)
		}
	}
	for _, k := range wantKeys {
		if !slices.Contains(keys, k) {
			missing = append(missing, "connection secret key "+k)
		}
	}
	return missing
}

// ExtensionSchemaFindings judges an adapter's extensions schema ext: open
// (OfferingSchemaOpen, an x-pacto-owner naming neither owner included), a
// consumer-owned field listed in required (ExtensionRequired: an absent
// extension leaves the adapter's own default) and, when core, the
// interface core, is given, a field named like a core field
// (ExtensionShadowsCore). Paths are extensions.<field>.
func ExtensionSchemaFindings(ext, core map[string]any) []refusal.Refusal {
	var out []refusal.Refusal
	if open := schemax.OpenPaths(ext); len(open) > 0 || ext["additionalProperties"] != false {
		out = append(out, *refusal.New(refusal.OfferingSchemaOpen, "extensions", "the extensions schema is open"+strings.TrimSuffix(" at "+strings.Join(open, ", "), " at ")))
	}
	props, _ := ext["properties"].(map[string]any)
	coreProps, _ := core["properties"].(map[string]any)
	required, _ := ext["required"].([]any)
	for _, name := range slices.Sorted(maps.Keys(props)) {
		node, _ := props[name].(map[string]any)
		at := "extensions." + name
		owner, ok := schemax.Owner(node)
		switch {
		case !ok:
			out = append(out, *refusal.New(refusal.OfferingSchemaOpen, at, "The field "+at+" marks "+schemax.OwnerKeyword+" with neither "+schemax.OwnerConsumer+" nor "+schemax.OwnerPlatform))
		case owner == schemax.OwnerConsumer && slices.Contains(required, any(name)):
			out = append(out, *refusal.New(refusal.ExtensionRequired, at, "The field "+at+" is consumer-owned and required, so a consumer that sets no extension could not use the adapter"))
		}
		if _, shadows := coreProps[name]; shadows {
			out = append(out, *refusal.New(refusal.ExtensionShadowsCore, at, "The field "+at+" carries the name of the core field "+name))
		}
	}
	return out
}
