package schemax

import "slices"

// Walk calls fn on node and on every subschema below it: the values of
// properties, patternProperties, $defs and definitions, items (one schema or
// a list), prefixItems, a schema-valued additionalProperties, the members of
// allOf, anyOf and oneOf, and not. A node that is no object is skipped.
func Walk(node any, fn func(map[string]any)) {
	walk(node, false, func(m map[string]any, _ bool) { fn(m) })
}

// walk is [Walk] telling fn whether the node is a member of allOf, anyOf,
// oneOf or not, which narrows its parent's values instead of holding its own.
func walk(node any, member bool, fn func(m map[string]any, member bool)) {
	m, ok := node.(map[string]any)
	if !ok {
		return
	}
	fn(m, member)
	for _, k := range []string{"properties", "patternProperties", "$defs", "definitions"} {
		if sub, ok := m[k].(map[string]any); ok {
			for _, v := range sub {
				walk(v, false, fn)
			}
		}
	}
	for _, k := range []string{"items", "prefixItems", "allOf", "anyOf", "oneOf"} {
		if list, ok := m[k].([]any); ok {
			for _, v := range list {
				walk(v, k != "items" && k != "prefixItems", fn)
			}
		}
	}
	for _, k := range []string{"items", "additionalProperties", "not"} {
		walk(m[k], k == "not", fn)
	}
}

// Close closes every object node of doc that leaves additionalProperties
// unset: a node whose type is, or lists, "object", and an untyped node that
// declares properties or keeps unknown fields
// (x-kubernetes-preserve-unknown-fields: true), which becomes type: object
// unless it is a member of allOf, anyOf, oneOf or not (a member narrows its
// parent, and closing it would refuse the parent's other properties). A
// node Close closes keeps no unknown fields. An explicit
// additionalProperties is kept. It returns the paths still open after it
// ran (see [OpenPaths]), so a caller that needs a closed parameter space
// names what it could not close.
func Close(doc any) []string {
	walk(doc, false, func(m map[string]any, member bool) {
		if _, set := m["additionalProperties"]; set {
			return
		}
		if _, typed := m["type"]; !typed && !member && (m["properties"] != nil || m[preserveUnknown] == true) {
			m["type"] = "object"
		}
		if isObject(m["type"]) {
			m["additionalProperties"] = false
			delete(m, preserveUnknown)
		}
	})
	return OpenPaths(doc)
}

// preserveUnknown is the Kubernetes keyword that keeps unknown fields.
const preserveUnknown = "x-kubernetes-preserve-unknown-fields"

// isObject reports whether a schema type is "object" or a list holding it.
func isObject(t any) bool { return isType(t, "object") }

// isType reports whether a type keyword is or lists name.
func isType(t any, name string) bool {
	switch v := t.(type) {
	case string:
		return v == name
	case []any:
		return slices.Contains(v, any(name))
	}
	return false
}
