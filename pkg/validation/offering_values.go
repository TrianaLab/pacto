package validation

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// codeOfferingSchemaOpen is the declare refusal for an offering whose
// configuration schema is not a closed parameter space. It names the same
// refusal the declaration engine gives; no validate finding carries it.
const codeOfferingSchemaOpen finding.Code = "OfferingSchemaOpen"

// OfferingValueRefusal is one value an offering's closed configuration
// schema refuses. Field is relative to the offering: values.<key> for a
// value set once, environments[<env>].values.<key> for one environment,
// with nested keys dotted. Closest is the nearest value the schema accepts
// (a clamped bound, the first allowed value or the nearest declared name),
// nil when there is none to suggest; Allowed lists an enum's values. Neither
// ever carries the refused value.
type OfferingValueRefusal struct {
	Code    finding.Code
	Field   string
	Message string
	Closest any
	Allowed []any
	// Type is the JSON Schema type of the field a ParameterRequired names,
	// "" when the schema names none.
	Type string
}

// BlockFindings is the one value check behind block.Check, and only
// pkg/block calls it: it judges the values a consumer sets on an offering
// against its configuration schema, values once for every environment and
// perEnv per environment name. It returns every refusal, sorted by field:
// a field the schema does not declare (ParameterNotDeclared), a value
// outside its bounds, enum, type or pattern (ParameterOutOfRange), a class
// the offering does not offer (ClassNotOffered), a per-environment value on
// a field that is not x-pacto-tier: tunable (TierNotTunable; no tier reads
// contract), any literal for a writeOnly field, one under a writeOnly
// object or one whose name reads sensitive (ParameterSensitive), and a
// required parameter the values leave out (ParameterRequired: values alone,
// or values merged with each environment's when perEnv names any), and a
// parameter not below the sibling its x-pacto-below names, judged on the same
// merged values with defaults (ParameterNotBelow). A schema
// that is not closed refuses every value with one OfferingSchemaOpen
// refusal. The keyword rules judge each set too (see [checkOfferingRules]):
// refs are the consumer's configurations, resolved, and lists the target
// installation's, nil when unread; a rule that cannot be checked is a note
// of family info, never a refusal. nil means every value is inside the
// parameter space.
func BlockFindings(schema, values map[string]any, perEnv map[string]map[string]any, refs ConfigRefs, lists *AllowedLists) []OfferingValueRefusal {
	compiled, code, why := closedSchema(schema)
	if why != "" {
		return []OfferingValueRefusal{{Code: code, Field: "values",
			Message: "The offering's configuration schema is " + why + ": its owner fixes it before anyone consumes it."}}
	}
	c := valueCheck{doc: schema, schema: compiled, refs: refs, lists: lists, base: EffectiveValues(values, nil)}
	c.check("values", values, false)
	for _, env := range slices.Sorted(maps.Keys(perEnv)) {
		c.check("environments["+env+"].values", perEnv[env], true)
	}
	// a required parameter's schema default counts as given (schemax.WithDefaults)
	if len(perEnv) == 0 {
		c.required("values", schemax.WithDefaults(schema, EffectiveValues(values, nil)))
		c.below("values", EffectiveValues(values, nil)) // below reads the defaults itself
	}
	for _, env := range slices.Sorted(maps.Keys(perEnv)) {
		c.required("environments["+env+"].values", schemax.WithDefaults(schema, EffectiveValues(values, perEnv[env])))
		c.below("environments["+env+"].values", EffectiveValues(values, perEnv[env]))
	}
	slices.SortStableFunc(c.out, func(a, b OfferingValueRefusal) int { return strings.Compare(a.Field, b.Field) })
	return said(c.out)
}

// said words each finding's message as a sentence a form shows at its field
// (maintainer decision 2): a message that opens with its field path opens
// with "The field" instead, and every one ends with a full stop. Every
// values check of this family returns through it, so a new message is a
// sentence without its own wording (TestOfferingValueMessagesAreSentences).
func said(fs []OfferingValueRefusal) []OfferingValueRefusal {
	for i, f := range fs {
		m := f.Message
		switch {
		case f.Field == "":
		case strings.HasPrefix(m, f.Field+": "):
			m = "About the field " + f.Field + ": " + strings.TrimPrefix(m, f.Field+": ")
		case strings.HasPrefix(m, f.Field+" "):
			m = "The field " + m
		}
		fs[i].Message = Sentence(m)
	}
	return fs
}

// typeAt is the JSON Schema type of the field at in doc (properties by
// name, items by index), "" when doc names none.
func typeAt(doc map[string]any, at []string) string {
	node := doc
	for _, step := range at {
		next, _ := propsOf(node)[step].(map[string]any)
		if next == nil {
			next, _ = node["items"].(map[string]any)
		}
		if next == nil {
			return ""
		}
		node = next
	}
	t, _ := node["type"].(string)
	return t
}

// required refuses each required parameter the effective values leave out,
// at its field under prefix.
func (c *valueCheck) required(prefix string, effective any) {
	eachParameter(c.doc, c.schema, effective, func(*jsonschema.ValidationError) {}, func(code string, at []string, k jsonschema.ErrorKind) {
		switch rule, coded := k.(*ruleKind); {
		case !requiredKind(k): // a missing key holds no other refusal
		case coded:
			c.out = append(c.out, OfferingValueRefusal{Code: finding.Code(code), Field: fieldAt(prefix, at),
				Message: fieldAt(prefix, at) + " is required by a rule of this offering: " + rule.next})
		default:
			c.out = append(c.out, OfferingValueRefusal{Code: finding.CodeParameterRequired, Field: fieldAt(prefix, at),
				Message: fieldAt(prefix, at) + " is required by this offering and has no value", Type: typeAt(c.doc, at)})
		}
	})
}

// below refuses each parameter the effective values leave not below the
// sibling its x-pacto-below names (see [belowFindings]), at its field under
// prefix, unless that field already holds a refusal.
func (c *valueCheck) below(prefix string, effective any) {
	for _, f := range belowFindings(c.doc, effective) {
		field := fieldAt(prefix, f.Path)
		if slices.ContainsFunc(c.out, func(r OfferingValueRefusal) bool { return r.Field == field }) {
			continue
		}
		c.out = append(c.out, OfferingValueRefusal{Code: finding.Code(f.Code), Field: field, Message: field + ": " + f.Message + ". Next: " + f.Next})
	}
}

// closedSchema compiles schema, or says why it is no parameter space to
// judge values in, with the code: past the size bounds (SchemaTooLarge,
// charged before it compiles), open at some paths (OfferingSchemaOpen), a
// default outside its own node (DefaultOutOfRange) or not a schema that
// compiles (OfferingSchemaOpen).
// ponytail: resolving the configuration ref already compiled the schema
// once (readConfigSchema); charge the bounds there too if that compile
// ever costs.
func closedSchema(schema map[string]any) (*jsonschema.Schema, finding.Code, string) {
	if breach := schemax.CheckBounds(schema); breach != nil {
		return nil, finding.Code(refusal.SchemaTooLarge), "too large: " + breach[0]
	}
	if paths := schemax.OpenPaths(schema); len(paths) > 0 {
		return nil, codeOfferingSchemaOpen, "open at " + strings.Join(paths, ", ")
	}
	if paths := schemax.DefaultsOutOfRange(schema, ValueAccepted); len(paths) > 0 {
		return nil, finding.Code(refusal.DefaultOutOfRange), "defaulted outside its own fields at " + strings.Join(paths, ", ")
	}
	data, _ := json.Marshal(schema) // a decoded JSON document always marshals
	compiled, err := compileConfigSchema(data)
	if err != nil {
		return nil, codeOfferingSchemaOpen, "unreadable (" + err.Error() + ")"
	}
	return compiled, "", ""
}

// valueCheck collects the refusals of one offering's values.
type valueCheck struct {
	doc    map[string]any
	schema *jsonschema.Schema
	refs   ConfigRefs
	lists  *AllowedLists
	base   any // the values set once, where an environment's set finds a sibling it leaves out
	out    []OfferingValueRefusal
}

// check judges one set of values, under prefix; perEnv adds the tier rule.
func (c *valueCheck) check(prefix string, set map[string]any, perEnv bool) {
	if len(set) == 0 {
		return
	}
	given := EffectiveValues(set, nil) // a JSON copy, the types the validator reads
	refused := c.sensitive(prefix, set)
	c.hidden(prefix, set, refused)
	eachParameter(c.doc, c.schema, given, func(v *jsonschema.ValidationError) {
		// Every keyword parameterCode leaves out (items, dependent schemas)
		// still refuses.
		c.refuse(prefix, refused, finding.CodeParameterOutOfRange, v.InstanceLocation, v.ErrorKind)
	}, func(code string, at []string, k jsonschema.ErrorKind) {
		// One set alone may leave a required value to another: required
		// is judged on the merged values (see required).
		if !requiredKind(k) {
			c.refuse(prefix, refused, finding.Code(code), at, k)
		}
	})
	for _, f := range checkOfferingRules(c.doc, given, c.refs, c.lists, c.base) {
		r := OfferingValueRefusal{Code: finding.Code(f.Code), Field: fieldAt(prefix, f.Path), Message: fieldAt(prefix, f.Path) + ": " + f.Message}
		if f.note() {
			c.out = append(c.out, r) // a note refuses nothing, so the field stays open to a refusal
			continue
		}
		r.Message += ". Next: " + f.Next // the rule's own step names the list, which the catalog's cannot
		c.add(refused, f.Path, r)
	}
	c.out = append(c.out, extensionNotes(c.doc, prefix, set)...)
	if perEnv {
		for _, at := range untunablePaths(c.doc, given, refused) {
			c.add(refused, at, OfferingValueRefusal{Code: finding.CodeTierNotTunable, Field: fieldAt(prefix, at),
				Message: fieldAt(prefix, at) + " is contract-tier in this offering, so it cannot change per environment: set it once in values, or ask the offering owner to mark it " + schemax.TierKeyword + ": " + schemax.TierTunable})
		}
	}
}

// hidden refuses each value set at a field the offering's overlay hides
// (schemax.HiddenKeyword, D2) with ParameterHidden, its default as
// closest: the field takes its default.
func (c *valueCheck) hidden(prefix string, set map[string]any, refused map[string]bool) {
	var walk func(at []string, v any)
	walk = func(at []string, v any) {
		if node := schemax.NodeAt(c.doc, at); len(at) > 0 && node[schemax.HiddenKeyword] == true {
			c.add(refused, at, OfferingValueRefusal{Code: finding.Code(refusal.ParameterHidden), Field: fieldAt(prefix, at), Closest: node["default"],
				Message: fieldAt(prefix, at) + " is set by the offering, which hides it from teams: leave it out, and it takes " + fmt.Sprint(node["default"])})
			return
		}
		if m, ok := v.(map[string]any); ok {
			for _, k := range slices.Sorted(maps.Keys(m)) {
				walk(append(slices.Clone(at), k), m[k])
			}
		}
	}
	walk(nil, set)
}

// hiddenKeywords are the constraints a field set from a Secret reference
// hides: Pacto never reads the value behind it.
var hiddenKeywords = []string{"enum", "const", "pattern", "format", "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum",
	"minLength", "maxLength", "multipleOf", schemax.AllowedKeyword}

// hiddenConstraint notes the field at, set from a Secret reference, when
// its schema node constrains its value: the value behind the reference is
// never checked, so a person decides, never a pass.
// ponytail: the field's own keywords; a coded rule on a parent that tests
// this field is not looked for.
func (c *valueCheck) hiddenConstraint(prefix string, at []string, set map[string]any) {
	node := schemax.NodeAt(c.doc, at)
	kw := ""
	for _, k := range hiddenKeywords {
		if _, ok := node[k]; ok && kw == "" {
			kw = k
		}
	}
	if offering, ok := schemax.Dependency(node); ok && kw == "" {
		kw = "need of a " + offering // a need is read through schemax, never by its keyword
	}
	if kw == "" {
		return
	}
	ref, _ := valueAt(set, at).(map[string]any)["secretKeyRef"].(map[string]any)
	name, _ := ref["name"].(string) // a Secret reference names one (isSecretRef)
	c.out = append(c.out, OfferingValueRefusal{Code: finding.CodeSecretValueUnchecked, Field: fieldAt(prefix, at),
		Message: fieldAt(prefix, at) + " is set from Secret " + name + ", whose value Pacto never reads: it is not checked against the field's " + kw})
}

// sensitive refuses every sensitive literal leaf of set and returns the
// paths it refused, keyed by paramKey.
func (c *valueCheck) sensitive(prefix string, set map[string]any) map[string]bool {
	refused := map[string]bool{}
	var walk func(at []string, v any)
	walk = func(at []string, v any) {
		if len(at) > 0 && secretRefAt(c.doc, set, at) {
			c.hiddenConstraint(prefix, at, set)
			return // set the way a sensitive field is set
		}
		if m, isMap := v.(map[string]any); isMap {
			for _, k := range slices.Sorted(maps.Keys(m)) {
				walk(append(slices.Clone(at), k), m[k])
			}
			return
		}
		_, isString := v.(string)
		byName := isString && sensitiveName(c.doc, at)
		if v == nil || !writeOnlyAt(c.doc, at) && !byName {
			return // a null removes a value; a number or a flag is no credential by its name (maxContextTokens)
		}
		refused[paramKey(at)] = true
		c.out = append(c.out, OfferingValueRefusal{Code: finding.CodeParameterSensitive, Field: fieldAt(prefix, at),
			Message: fieldAt(prefix, at) + " is sensitive: set it through a Secret reference, never a literal"})
	}
	walk(nil, set)
	return refused
}

// sensitiveName reports whether the key at path at reads sensitive by its
// name on a field not typed as a number or a flag and not closed to a set
// of words: a string set on a count (maxContextTokens) is that field's type
// mistake, and a word outside an enum (installationKeyAlgorithm) is that
// field's range mistake, never a credential (R15-09: the sensitive refusal
// hid the range refusal, and settings dropped both).
func sensitiveName(doc map[string]any, at []string) bool {
	node := schemax.NodeAt(doc, at)
	switch node["type"] {
	case "integer", "number", "boolean":
		return false
	}
	if _, closed := node["enum"]; closed {
		return false
	}
	if _, closed := node["const"]; closed {
		return false
	}
	return schemax.SensitiveKey(at[len(at)-1])
}

// refuse adds the refusal for a parameter violation at path.
func (c *valueCheck) refuse(prefix string, refused map[string]bool, code finding.Code, at []string, k jsonschema.ErrorKind) {
	r := OfferingValueRefusal{Code: code, Field: fieldAt(prefix, at)}
	rule, coded := k.(*ruleKind)
	switch {
	case coded:
		r.Message = r.Field + " fails a rule of this offering: " + rule.next
	case code == finding.CodeParameterNotDeclared:
		r.Closest = nearestName(at[len(at)-1], schemaProperties(c.doc, at[:len(at)-1]))
		r.Message = r.Field + " is not a parameter of this offering"
	case code == finding.CodeClassNotOffered:
		r.Allowed = k.(*kind.Enum).Want
		r.Closest = nearestOf(k.(*kind.Enum).Got, r.Allowed)
		r.Message = r.Field + " names a class this offering does not offer: use one of " + joinValues(r.Allowed)
	case isKey(k):
		r.Message = r.Field + " is not a key this offering's parameters take: use a key " + keyBound(c.doc, at[:len(at)-1])
	case targetList(c.doc, at, k):
		r.Code, r.Allowed = finding.Code(refusal.TargetNotAllowed), k.(*kind.Enum).Want
		r.Closest = nearestOf(k.(*kind.Enum).Got, r.Allowed)
		r.Message = r.Field + " names a target this offering does not list: use one of " + joinValues(r.Allowed)
	default:
		r.Closest, r.Allowed = closest(schemax.NodeAt(c.doc, at), k)
		r.Message = r.Field + " is outside this offering's parameters: use a value " + cmp.Or(schemaBound(c.doc, at), "the schema allows")
	}
	c.add(refused, at, r)
}

// isKey reports whether k is a violation of a key's name (propertyNames).
func isKey(k jsonschema.ErrorKind) bool {
	_, key := k.(*kind.PropertyNames)
	return key
}

// targetList reports whether k is an enum violation of the parameter at at
// marked envoffering.KeywordProviderConfig: its enum is the target list.
func targetList(doc map[string]any, at []string, k jsonschema.ErrorKind) bool {
	_, isEnum := k.(*kind.Enum)
	_, marked := schemax.NodeAt(doc, at)[envoffering.KeywordProviderConfig]
	return isEnum && marked
}

// add appends r, the refusal at path, unless that path already holds one,
// and marks it refused: one refusal per field, a sensitive one first.
func (c *valueCheck) add(refused map[string]bool, at []string, r OfferingValueRefusal) {
	if refused[paramKey(at)] {
		return
	}
	refused[paramKey(at)] = true
	c.out = append(c.out, r)
}

// closest is the value nearest a refused one the schema node accepts: the
// bound a number crossed, the first allowed value of an enum (with the list)
// or the const. nil when the violation names no such value.
func closest(node map[string]any, k jsonschema.ErrorKind) (any, []any) {
	switch e := k.(type) {
	case *kind.Minimum:
		return node["minimum"], nil
	case *kind.Maximum:
		return node["maximum"], nil
	case *kind.Enum:
		return nearestOf(e.Got, e.Want), e.Want
	case *kind.Const:
		return node["const"], nil
	}
	return nil, nil
}

// nearestOf is the allowed value nearest got (R10-30): the one value of a
// one-value enum, which is the fix near or not; else the one equal to got
// but for case ("Tue" is tue), else the name close by edit distance; else
// nil (R14-30, R11-32: tiny never reads as large, and a number or a
// non-string enum names no closest value, never the list's first).
func nearestOf(got any, want []any) any {
	if len(want) == 1 {
		return want[0]
	}
	g, ok := got.(string)
	if !ok {
		return nil
	}
	var names []string
	for _, w := range want {
		s, ok := w.(string)
		if !ok {
			return nil
		}
		if strings.EqualFold(s, g) {
			return w
		}
		names = append(names, s)
	}
	return nearestName(g, names)
}

// nearestName is the declared name closest to got (see
// [contract.DidYouMean]), nil when none is close enough.
func nearestName(got string, names []string) any {
	hint := contract.DidYouMean(got, names) // ` (did you mean "x"?)`
	if hint == "" {
		return nil
	}
	name, _ := strconv.Unquote(strings.TrimSuffix(strings.TrimPrefix(hint, " (did you mean "), "?)"))
	return name
}

// fieldAt is the field of path under prefix, its keys dotted.
func fieldAt(prefix string, path []string) string {
	if len(path) == 0 {
		return prefix
	}
	return prefix + "." + strings.Join(path, ".")
}
