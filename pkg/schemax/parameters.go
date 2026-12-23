package schemax

import (
	"slices"
	"strings"
)

// Parameter is one field a consumer sets in an offering's configuration: its
// dot-notation path, type, tier (see [TierAt]), whether a consumer must set
// it (its parent object requires it, and so does every object above it) and
// the bounds its schema declares. A sensitive field (one that
// is writeOnly, holds a writeOnly node or sits under a writeOnly object) has
// no Default and no Enum, since either can hold its value. Allowed is the
// installation list the field is closed against (see [Allowed]), "" for none.
type Parameter struct {
	Path             string
	Type             string
	Tier             string
	Required         bool
	Enum             []any
	Minimum          *float64
	Maximum          *float64
	ExclusiveMinimum *float64
	ExclusiveMaximum *float64
	MinLength        *int
	MaxLength        *int
	Pattern          string
	Default          any
	Sensitive        bool
	Allowed          string
	// Dependency is the offering another configuration of the same consumer
	// must provide when the field's value names that configuration
	// (DependencyKeyword).
	Dependency string
	// Service is the name another service must serve: the field's value
	// names that service (ServiceKeyword).
	Service string
	// Deprecated is true when the schema marks the field deprecated: a form
	// leaves it out, since the offering keeps it only for older values.
	Deprecated bool
	// Description, Example and Format are what a person needs to fill the
	// field: the schema's description, its first example and its format.
	Description, Format string
	Example             any
	// Labels are the words a person reads for each enum value
	// (LabelsKeyword), so no surface shows a raw code; nil when the schema
	// gives none.
	Labels map[string]string
}

// LabelsKeyword names the display label of each enum value of a field.
const LabelsKeyword = "x-pacto-labels"

// Parameters lists the leaf fields of the configuration schema doc (a parsed
// document or a [Doc]), sorted by path: it follows properties from the root
// and recurses into each object that declares properties, as [Properties]
// flattens them. It is nil when doc is no schema object.
func Parameters(doc any) []Parameter {
	if d, ok := doc.(Doc); ok {
		doc = map[string]any(d)
	}
	root, ok := doc.(map[string]any)
	if !ok {
		return nil
	}
	var out []Parameter
	paramWalk(root, root, nil, false, true, &out)
	return out
}

// paramWalk appends the parameters under node, at path, to out. masked is
// true under a writeOnly object; req is false under an optional object, whose
// fields no consumer must set.
func paramWalk(root, node map[string]any, path []string, masked, req bool, out *[]Parameter) {
	props, _ := node["properties"].(map[string]any)
	required, _ := node["required"].([]any)
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		sub, ok := props[k].(map[string]any)
		if !ok {
			continue // a boolean schema has nothing to set
		}
		p := append(slices.Clip(path), k)
		m := masked || sub["writeOnly"] == true
		if _, nested := sub["properties"].(map[string]any); nested && isObject(sub["type"]) {
			paramWalk(root, sub, p, m, req && slices.Contains(required, any(k)), out)
			continue
		}
		*out = append(*out, parameter(root, sub, p, req && slices.Contains(required, any(k)), m || HoldsWriteOnly(sub)))
	}
}

// parameter is the Parameter of the field node at path in root.
func parameter(root, node map[string]any, path []string, required, sensitive bool) Parameter {
	p := Parameter{
		Path: strings.Join(path, "."), Required: required, Sensitive: sensitive,
		Minimum: number(node["minimum"]), Maximum: number(node["maximum"]),
		ExclusiveMinimum: number(node["exclusiveMinimum"]), ExclusiveMaximum: number(node["exclusiveMaximum"]),
		MinLength: length(node["minLength"]), MaxLength: length(node["maxLength"]),
	}
	p.Tier, _ = TierAt(root, path)
	p.Type, _ = node["type"].(string)
	if list, ok := node["type"].([]any); ok && len(list) > 0 {
		p.Type, _ = list[0].(string)
	}
	p.Pattern, _ = node["pattern"].(string)
	p.Deprecated, _ = node["deprecated"].(bool)
	p.Description, _ = node["description"].(string)
	p.Format, _ = node["format"].(string)
	if ex, _ := node["examples"].([]any); len(ex) > 0 && !sensitive {
		p.Example = ex[0]
	}
	if list, ok := Allowed(node); ok {
		p.Allowed = list
	}
	if dep, ok := Dependency(node); ok {
		p.Dependency = dep
	}
	if serves, ok := Service(node); ok {
		p.Service = serves
	}
	if sensitive {
		return p
	}
	p.Default = node["default"]
	p.Enum, _ = node["enum"].([]any)
	if c, ok := node["const"]; ok && p.Enum == nil {
		p.Enum = []any{c} // ponytail: a const is a one-value enum to a consumer
	}
	if p.Enum == nil {
		p.Enum = choices(node)
	}
	if ls, ok := node[LabelsKeyword].(map[string]any); ok {
		p.Labels = map[string]string{}
		for k, v := range ls {
			if w, ok := v.(string); ok {
				p.Labels[k] = w
			}
		}
	}
	return p
}

// Composed lists the dot paths of the nodes of the configuration schema doc,
// following properties from the root ("" is the root), that compose their
// schema with allOf, anyOf or oneOf in a way [Parameters] cannot enumerate. A
// node whose oneOf or anyOf members each hold a const or an enum is not one:
// Parameters reads it as an enum. Nor is an allOf of if/then rules only,
// the form a node carries more than one coded rule in.
// ponytail: an allOf is never merged; merge its members' properties when a consume schema needs it.
func Composed(doc any) []string {
	if d, ok := doc.(Doc); ok {
		doc = map[string]any(d)
	}
	root, _ := doc.(map[string]any)
	var out []string
	composedWalk(root, nil, &out)
	return out
}

func composedWalk(node map[string]any, path []string, out *[]string) {
	if node == nil {
		return
	}
	allOf, all := node["allOf"]
	all = all && !onlyRules(allOf) // if/then rules constrain values, never which fields exist
	_, anyOf := node["anyOf"]
	_, one := node["oneOf"]
	if all || ((anyOf || one) && choices(node) == nil) {
		*out = append(*out, strings.Join(path, "."))
	}
	props, _ := node["properties"].(map[string]any)
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		sub, _ := props[k].(map[string]any)
		composedWalk(sub, append(slices.Clip(path), k), out)
	}
}

// choices is the values node's oneOf or anyOf members allow when each holds
// a const or an enum, nil otherwise or when node has an allOf or both.
func choices(node map[string]any) []any {
	one, _ := node["oneOf"].([]any)
	anyOf, _ := node["anyOf"].([]any)
	if _, all := node["allOf"]; all || (one != nil && anyOf != nil) {
		return nil
	}
	members := append(one, anyOf...)
	var values []any
	for _, m := range members {
		mm, _ := m.(map[string]any)
		if c, ok := mm["const"]; ok {
			values = append(values, c)
		} else if e, ok := mm["enum"].([]any); ok {
			values = append(values, e...)
		} else {
			return nil
		}
	}
	return values
}

// number is v as a JSON Schema number, nil when v is none; JSON decodes
// float64 and YAML decodes integers.
func number(v any) *float64 {
	var f float64
	switch n := v.(type) {
	case float64:
		f = n
	case int:
		f = float64(n)
	case int64:
		f = float64(n)
	case uint64:
		f = float64(n)
	default:
		return nil
	}
	return &f
}

// length is v as a JSON Schema length, nil when v is no number.
func length(v any) *int {
	f := number(v)
	if f == nil {
		return nil
	}
	n := int(*f)
	return &n
}

// HoldsWriteOnly reports whether node, or any schema node under it, is
// writeOnly.
// ponytail: a $ref is not followed, so a writeOnly definition it names stays unseen; resolve local refs when a consume schema uses them.
func HoldsWriteOnly(node any) bool {
	switch t := node.(type) {
	case map[string]any:
		if t["writeOnly"] == true {
			return true
		}
		for _, v := range t {
			if HoldsWriteOnly(v) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(t, HoldsWriteOnly)
	}
	return false
}

// WithDefaults is values with the default of every required leaf
// parameter of the schema doc that values leaves unset, inside an object
// values holds (an optional one stays unset, so a rule that reads whether
// it was set still does): what a consumer gets with no value
// of its own, so a required parameter with a default is never missing
// (cold test r11 C26). values is changed in place and returned; values
// that are not an object are returned as they are.
func WithDefaults(doc any, values any) any {
	m, ok := values.(map[string]any)
	if !ok {
		return values
	}
	for _, p := range Parameters(doc) {
		segs := strings.Split(p.Path, ".")
		if !p.Required || p.Default == nil || ValueAt(m, segs) != nil {
			continue
		}
		// a default fills an object that is there, never one the values leave out
		if at, ok := ValueAt(m, segs[:len(segs)-1]).(map[string]any); ok {
			at[segs[len(segs)-1]] = p.Default
		}
	}
	return m
}

// ValueAt is the value at segs in m, nil when any step is missing.
func ValueAt(m map[string]any, segs []string) any {
	var v any = m
	for _, s := range segs {
		o, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = o[s]
	}
	return v
}
