package schemax

import (
	"slices"
	"strconv"
)

// OpenPaths names every path of doc whose values are not a closed parameter
// space, sorted: an object node whose additionalProperties is not false or
// that declares patternProperties (a bounded map aside, see [boundedMap]), a node that keeps unknown fields
// (x-kubernetes-preserve-unknown-fields: true), a node with no type, enum,
// const, allOf, anyOf or oneOf (a true schema included), and a class
// property with no enum. The reserved extensions property at the root
// (see [ReservedExtensions]) is closed by the adapters' own schemas, so it
// is not open here. Paths start at "schema" and follow the keywords,
// such as schema.properties.backups. It walks
// properties, items, prefixItems and the members of allOf, anyOf and oneOf
// of a node that has no type, enum or const of its own. An array with no
// items, or items: true, is open at its items. A keyword value no rule
// reads is open too, at the keyword: an AllowedKeyword naming no
// installation list, a DependencyKeyword that is no DNS label, a
// ServiceKeyword whose value is no string, a FillsKeyword that is no map
// of strings beside a ServiceKeyword and a RefusalKeyword naming no code
// of the parameters family, wherever they sit (a then subschema included).
// ponytail: $ref is not resolved, so a node that only refers reads open; a
// resolver if refs ever appear in offering schemas.
func OpenPaths(doc any) []string {
	var out []string
	openWalk(doc, "schema", &out)
	keywordWalk(doc, "schema", &out)
	slices.Sort(out)
	return out
}

// openWalk appends the open paths of node, at path, and of its subschemas.
func openWalk(node any, path string, out *[]string) {
	m, ok := node.(map[string]any)
	switch {
	case node == false:
		return // a false schema admits no value
	case !ok:
		*out = append(*out, path)
		return
	}
	if open(m) {
		*out = append(*out, path)
	}
	if props, ok := m["properties"].(map[string]any); ok {
		for name, v := range props {
			propertyWalk(name, v, path, out)
		}
	}
	if boundedMap(m) {
		openWalk(m["additionalProperties"], path+".additionalProperties", out)
	}
	switch items, set := m["items"]; {
	case set:
		openWalk(items, path+".items", out) // items: true is open, false closed
	case isType(m["type"], "array"):
		*out = append(*out, path+".items") // no items admits any value past prefixItems
	}
	keys := []string{"prefixItems", "allOf", "anyOf", "oneOf"}
	if constrained(m) {
		// A junctor beside a type, enum or const only narrows values the node
		// already bounds, and a Kubernetes structural schema forbids a type
		// inside one: its untyped members (oneOf: [{required: [a]}]) are no
		// open space.
		keys = keys[:1]
	}
	for _, k := range keys {
		list, _ := m[k].([]any)
		for i, v := range list {
			openWalk(v, path+"."+k+"["+strconv.Itoa(i)+"]", out)
		}
	}
}

// open reports whether the node m itself leaves its values open.
func open(m map[string]any) bool {
	switch {
	case m[preserveUnknown] == true, m["patternProperties"] != nil:
		return true
	case isObject(m["type"]):
		return m["additionalProperties"] != false && !boundedMap(m)
	}
	if constrained(m) {
		return false
	}
	for _, k := range []string{"allOf", "anyOf", "oneOf"} {
		if _, set := m[k]; set {
			return false
		}
	}
	return true
}

// propertyWalk appends the open paths of the property name, node v, of the
// node at path: a class property with no enum is open unless an
// installation list closes it (x-pacto-allowed, as a model name is: each
// adapter serves its own), and the reserved extensions property at the
// root is closed by each adapter's extensions schema.
func propertyWalk(name string, v any, path string, out *[]string) {
	p := path + ".properties." + name
	if sub, ok := v.(map[string]any); ok && name == ClassProperty && sub["enum"] == nil && !allowedClass(sub) {
		*out = append(*out, p)
		return
	}
	if path == "schema" && name == ExtensionsProperty && ReservedExtensions(v) {
		return
	}
	openWalk(v, p, out)
}

// boundedMap reports whether the object node m is a map whose keys and
// count are bounded (propertyNames and maxProperties) and whose values one
// schema judges (additionalProperties), such as labels: its values are
// as closed as that schema, which OpenPaths walks.
func boundedMap(m map[string]any) bool {
	_, names := m["propertyNames"].(map[string]any)
	_, values := m["additionalProperties"].(map[string]any)
	_, count := m["maxProperties"]
	return names && values && count && m["properties"] == nil
}

// constrained reports whether m bounds its values itself, with a type, an
// enum or a const.
func constrained(m map[string]any) bool {
	for _, k := range []string{"type", "enum", "const"} {
		if _, set := m[k]; set {
			return true
		}
	}
	return false
}

// keywordWalk appends the path of each Pacto keyword under node, at path,
// whose value no rule reads (see [Allowed], [Dependency], [Service], [Interface], [Refusal], [Slots]),
// wherever it sits (see [eachPath]).
func keywordWalk(node any, path string, out *[]string) {
	eachPath(node, path, 1, func(path string, _ int, n map[string]any) bool {
		for kw, ok := range map[string]func(map[string]any) bool{
			AllowedKeyword:    func(m map[string]any) bool { _, ok := Allowed(m); return ok },
			DependencyKeyword: func(m map[string]any) bool { _, ok := Dependency(m); return ok },
			RefusalKeyword:    func(m map[string]any) bool { _, _, ok := Refusal(m); return ok },
			BelowKeyword:      func(m map[string]any) bool { _, ok := Below(m); return ok },
			InterfaceKeyword:  func(m map[string]any) bool { _, ok := Interface(m); return ok },
			ServiceKeyword:    func(m map[string]any) bool { _, ok := Service(m); return ok },
			FillsKeyword: func(m map[string]any) bool {
				_, ok := Service(m)
				return ok && fills(m[FillsKeyword]) != nil
			},
		} {
			if _, set := n[kw]; set && !ok(n) {
				*out = append(*out, path+"."+kw)
			}
		}
		return true
	})
}

// eachPath calls fn on every object under node with its path and depth
// (node itself at depth), and descends into an object only when fn returns
// true. It follows every key: the names under properties,
// patternProperties, $defs, definitions and dependentSchemas are names,
// and enum, const, default and examples hold values, never subschemas.
func eachPath(node any, path string, depth int, fn func(path string, depth int, m map[string]any) bool) {
	switch n := node.(type) {
	case []any:
		for i, v := range n {
			eachPath(v, path+"["+strconv.Itoa(i)+"]", depth, fn)
		}
	case map[string]any:
		if !fn(path, depth, n) {
			return
		}
		for k, v := range n {
			switch k {
			case "enum", "const", "default", "examples":
			case "properties", "patternProperties", "$defs", "definitions", "dependentSchemas":
				subs, _ := v.(map[string]any)
				for name, sub := range subs {
					eachPath(sub, path+"."+k+"."+name, depth+1, fn)
				}
			default:
				eachPath(v, path+"."+k, depth+1, fn)
			}
		}
	}
}

// allowedClass reports whether the class node sub is closed by an
// installation list and bounded as a string.
func allowedClass(sub map[string]any) bool {
	_, listed := Allowed(sub)
	return listed && sub["type"] == "string" && sub["maxLength"] != nil
}
