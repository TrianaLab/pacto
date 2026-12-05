package diff

import (
	"encoding/json"
	"io/fs"
	"maps"
	"reflect"
	"slices"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// diffTemplate compares service.template (2.4). Marking or unmarking a golden
// path and changing the plugins it names change nothing a consumer calls.
func diffTemplate(o, n *contract.Template) []Change {
	switch {
	case o == nil && n == nil:
		return nil
	case o == nil:
		c := newChange("service.template", Added, nil, pluginNames(n))
		c.Reason = "the contract becomes a golden path: services are created from it, and nothing a consumer calls changes"
		return []Change{c}
	case n == nil:
		c := newChange("service.template", Removed, pluginNames(o), nil)
		c.Reason = "the contract stops being a golden path; services created from it keep their own contracts"
		return []Change{c}
	}
	if slices.EqualFunc(o.Plugins, n.Plugins, func(a, b contract.TemplatePlugin) bool {
		return a.Name == b.Name && a.Description == b.Description && maps.Equal(a.Options, b.Options)
	}) {
		return nil
	}
	c := newChange("service.template.plugins", Modified, pluginNames(o), pluginNames(n))
	c.Reason = "the plugins the golden path names changed; they run only when a person asks at creation"
	return []Change{c}
}

func pluginNames(t *contract.Template) []string {
	names := make([]string, 0, len(t.Plugins))
	for _, p := range t.Plugins {
		names = append(names, p.Name)
	}
	return names
}

// diffOrigin compares service.origin (2.4), declared provenance only.
func diffOrigin(o, n *contract.Origin) []Change {
	if o == nil && n == nil || o != nil && n != nil && *o == *n {
		return nil
	}
	var oldVal, newVal any
	if o != nil {
		oldVal = o.Ref + "@" + o.Digest
	}
	if n != nil {
		newVal = n.Ref + "@" + n.Digest
	}
	ct := Modified
	switch {
	case o == nil:
		ct = Added
	case n == nil:
		ct = Removed
	}
	c := newChange("service.origin", ct, oldVal, newVal)
	c.Reason = "declared provenance only: where the service was created from; nothing a consumer calls changes"
	return []Change{c}
}

// variablesFile is where a golden path declares its template variables
// (block.VariablesFile; pkg/block imports this package).
const variablesFile = "template/variables.schema.json"

// diffVariables grades a golden path's template variables between two
// revisions: a variable removed or narrowed (a type, enum, const, bound,
// length or pattern that admits fewer values), or a new required one with
// no default, breaks the services and agents that create from the path; a
// variable added or widened does not.
func diffVariables(oldFS, newFS fs.FS) []Change {
	o, n := readVariables(oldFS), readVariables(newFS)
	if o == nil && n == nil {
		return nil
	}
	op, _ := o["properties"].(map[string]any)
	np, _ := n["properties"].(map[string]any)
	required := requiredOf(n)
	var out []Change
	for _, name := range slices.Sorted(maps.Keys(op)) {
		path := "service.template.variables." + name
		ov, _ := op[name].(map[string]any)
		nv, kept := np[name].(map[string]any)
		switch why := narrowed(ov, nv); {
		case !kept:
			out = append(out, Change{Path: path, Type: Removed, OldValue: name, Classification: Breaking,
				Reason: "the golden path no longer takes variable " + name + ": a create that sets it is refused (ParameterNotDeclared)"})
		case why != "":
			out = append(out, Change{Path: path, Type: Modified, OldValue: ov, NewValue: nv, Classification: Breaking,
				Reason: "variable " + name + " admits fewer values (" + why + "): a create that sets a value now outside it is refused (ParameterOutOfRange)"})
		case !reflect.DeepEqual(ov, nv):
			out = append(out, Change{Path: path, Type: Modified, OldValue: ov, NewValue: nv, Classification: NonBreaking,
				Reason: "variable " + name + " changed and admits every value it did"})
		}
	}
	for _, name := range slices.Sorted(maps.Keys(np)) {
		if _, had := op[name]; had {
			continue
		}
		nv, _ := np[name].(map[string]any)
		c := Change{Path: "service.template.variables." + name, Type: Added, NewValue: name, Classification: NonBreaking,
			Reason: "the golden path takes a new variable " + name}
		if _, def := nv["default"]; slices.Contains(required, name) && !def {
			c.Classification, c.Reason = Breaking, "the golden path requires a new variable "+name+" with no default: a create that does not set it is refused (ParameterRequired)"
		}
		out = append(out, c)
	}
	return out
}

// readVariables is the variables schema fsys holds, nil when it holds none
// or it is no JSON object.
func readVariables(fsys fs.FS) map[string]any {
	if fsys == nil {
		return nil
	}
	data, err := fs.ReadFile(fsys, variablesFile)
	if err != nil {
		return nil
	}
	var doc map[string]any
	_ = json.Unmarshal(data, &doc)
	return doc
}

// requiredOf is the names doc requires.
func requiredOf(doc map[string]any) []string {
	var out []string
	list, _ := doc["required"].([]any)
	for _, v := range list {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// narrowed says how the variable node n admits fewer values than o, ""
// when it does not.
func narrowed(o, n map[string]any) string {
	switch {
	case n == nil:
		return ""
	case !reflect.DeepEqual(o["type"], n["type"]):
		return "type"
	case n["const"] != nil && !reflect.DeepEqual(o["const"], n["const"]):
		return "const"
	case n["pattern"] != nil && o["pattern"] != n["pattern"]:
		return "pattern"
	}
	if ne, ok := n["enum"].([]any); ok {
		oe, had := o["enum"].([]any)
		if !had || slices.ContainsFunc(oe, func(v any) bool { return !slices.ContainsFunc(ne, func(w any) bool { return reflect.DeepEqual(v, w) }) }) {
			return "enum"
		}
	}
	for _, k := range []string{"minimum", "exclusiveMinimum", "minLength", "minItems"} {
		if raised(o[k], n[k], 1) {
			return k
		}
	}
	for _, k := range []string{"maximum", "exclusiveMaximum", "maxLength", "maxItems"} {
		if raised(o[k], n[k], -1) {
			return k
		}
	}
	return ""
}

// raised says the bound n is tighter than o in direction sign (1 for a
// lower bound, -1 for an upper one); a bound o did not set is tighter.
func raised(o, n any, sign float64) bool {
	nf, set := n.(float64)
	if !set {
		return false
	}
	of, had := o.(float64)
	return !had || (nf-of)*sign > 0
}
