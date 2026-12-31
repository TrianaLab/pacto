package validation

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// offeringDoc reports whether r's chain reaches an offering and returns the
// schema its values follow, decoded. Every offering's values get the
// parameter codes, tiered or not: a field that declares no tier is contract
// (see [schemax.TierAt]). unverified says why the values stay unchecked:
// the offering is inferred (its parameters are not accepted) or its schema
// does not read. An unknown never reads as tunable.
func offeringDoc(r ResolvedConfigRef) (doc any, ok bool, unverified string) {
	p := r.Offering
	if p == nil {
		return nil, false, ""
	}
	for _, fsys := range []fs.FS{r.OfferingFS, r.ProviderFS} { // the offering, and the contract holding its schema
		if UnacceptedOffering(fsys) {
			return nil, false, "the offering " + p.Service.Name + " is inferred, so its parameters are not accepted"
		}
	}
	if r.ProviderFS == nil { // the chain failed past the offering: no files hold its schema
		return nil, false, "cannot read the schema of offering " + p.Service.Name + ": its bundle holds no files"
	}
	data, err := fs.ReadFile(r.ProviderFS, r.SchemaPath)
	if err == nil {
		err = json.Unmarshal(data, &doc)
	}
	if err != nil {
		return nil, false, fmt.Sprintf("cannot read the schema %s of offering %s: %v", r.SchemaPath, p.Service.Name, err)
	}
	return narrowedByOffering(doc, r.OfferingFS), true, ""
}

// narrowedByOffering is the schema doc narrowed by the overlay the
// offering's producers file sets for every environment (D2), the one
// reading every consumer's values goes through; doc itself when it sets
// none. An environment's own overlay narrows further where the
// environment is judged (block.Input EnvOverlays).
func narrowedByOffering(doc any, fsys fs.FS) any {
	m, _ := doc.(map[string]any)
	if fsys == nil || m == nil {
		return doc
	}
	raw, err := fs.ReadFile(fsys, producer.OfferingFile)
	if err != nil {
		return doc
	}
	b, err := producer.ParseBinding(raw)
	if err != nil || b.Overlay == nil || schemax.Narrows(m, b.Overlay, ValueAccepted) != nil {
		return doc // an overlay that does more than narrow is refused where it is planned, never applied
	}
	return schemax.Overlaid(m, b.Overlay)
}

// OfferingSchema is the schema document the values of the offering r
// resolved to follow, or why they cannot be checked: the ref did not
// resolve, it names no offering, the offering is inferred or its schema
// does not read. Callers judge values against it with block.Check.
func OfferingSchema(r ResolvedConfigRef) (map[string]any, string) {
	if r.Schema == nil {
		return nil, fmt.Sprintf("its schema comes from %s, which could not be resolved: %v", r.Ref, r.Err)
	}
	doc, ok, why := offeringDoc(r)
	if !ok && why == "" {
		why = r.Ref + " names no offering"
	}
	m, _ := doc.(map[string]any)
	return m, why
}

// paramFinding is one value outside an offering's parameter space.
type paramFinding struct {
	code string
	path []string // inside the configuration's values
	msg  string   // "<subject> <what>. Next: <step>"
	note bool     // a note (family info): a warning, never a failure
}

// offeringParams judges values against an offering's schema: each
// violation mapped through parameterCode, and the rest, the violations the
// parameter codes do not cover, through legacy with the configuration's
// usual code. subject names a path in messages. refs are the consumer's
// configurations and lists the target installation's (nil: unread), which
// the keyword rules read (see [checkOfferingRules]).
type offeringParams struct {
	r       ResolvedConfigRef
	doc     any
	cfgIdx  int
	subject func(path []string) string
	refs    ConfigRefs
	lists   *AllowedLists
}

// rules is each finding of the offering's keyword rules on values (see
// [checkOfferingRules]), its next step from the rule.
func (o offeringParams) rules(values any) []paramFinding {
	var out []paramFinding
	for _, f := range checkOfferingRules(o.doc, values, o.refs, o.lists) {
		out = append(out, paramFinding{code: string(f.Code), path: f.Path, msg: o.subject(f.Path) + ": " + f.Message + ". Next: " + f.Next, note: f.note()})
	}
	return out
}

// violations is each violation of schema by values as a parameter finding;
// one that maps to no parameter code is passed to legacy.
func (o offeringParams) violations(schema *jsonschema.Schema, values any, legacy func(*jsonschema.ValidationError)) []paramFinding {
	var out []paramFinding
	eachParameter(o.doc, schema, values, legacy, func(code string, at []string, k jsonschema.ErrorKind) {
		suggest := ""
		switch {
		case code == string(finding.CodeParameterNotDeclared):
			suggest, k = contract.DidYouMean(at[len(at)-1], schemaProperties(o.doc, at[:len(at)-1])), nil
		case !writeOnlyAt(o.doc, at): // a suggestion would hint at a secret value
			suggest = enumSuggestion(k)
		}
		out = append(out, o.finding(code, at, suggest, k))
	})
	return out
}

// eachParameter calls fn with the parameter code, the instance path and the
// error kind of each violation of schema by values that parameterCode
// covers, once per key for an undeclared field or a missing one; legacy
// takes the others. A violation under a coded rule of doc (x-pacto-refusal,
// see [refusalCode]) takes the rule's code, its kind a *ruleKind. A
// violation at or below a sensitive field set to a Secret reference is
// none: the reference is how such a field is set (see [secretRefAt]).
func eachParameter(doc any, schema *jsonschema.Schema, values any, legacy func(*jsonschema.ValidationError), fn func(code string, at []string, k jsonschema.ErrorKind)) {
	seen := map[string]bool{}
	for _, v := range schemaViolations(schema.Validate(values)) {
		if secretRefAt(doc, values, v.InstanceLocation) {
			continue
		}
		code, k := parameterCode(v), v.ErrorKind
		if c, next, ok := refusalCode(doc, v.SchemaURL); ok {
			code, k = string(c), &ruleKind{v.ErrorKind, next}
		}
		var keys []string
		switch e := v.ErrorKind.(type) {
		case *kind.AdditionalProperties:
			keys = e.Properties
		case *kind.Required:
			keys = e.Missing
		case *kind.PropertyNames:
			for _, at := range keyHolders(values, v.SchemaURL, e.Property, v.InstanceLocation) {
				if !seen[paramKey(append(at, e.Property))] { // parameterCode covers every key violation
					seen[paramKey(append(at, e.Property))] = true
					fn(code, append(at, e.Property), k)
				}
			}
			continue
		}
		switch {
		case code == "":
			legacy(v)
		case keys != nil:
			for _, key := range keys {
				fn(code, append(slices.Clone(v.InstanceLocation), key), k)
			}
		default:
			fn(code, v.InstanceLocation, k)
		}
	}
}

// requiredKind reports whether k is a missing required key, under a coded
// rule or not: required is judged on the merged values.
func requiredKind(k jsonschema.ErrorKind) bool {
	if r, ok := k.(*ruleKind); ok {
		k = r.ErrorKind
	}
	_, ok := k.(*kind.Required)
	return ok
}

// finding is the paramFinding for code at path.
func (o offeringParams) finding(code string, path []string, suggest string, k jsonschema.ErrorKind) paramFinding {
	p := o.r.Offering.Service
	what := map[string]string{
		string(finding.CodeTierNotTunable):       tierWhat[1:] + "%s %s, so it cannot change per environment",
		string(finding.CodeParameterOutOfRange):  "is outside the parameters of offering %s %s",
		string(finding.CodeParameterNotDeclared): "is not a parameter of offering %s %s",
		string(finding.CodeClassNotOffered):      "names a class offering %s %s does not offer",
		string(finding.CodeParameterRequired):    "is required by offering %s %s and has no value",
		string(finding.CodeParameterSensitive):   "is writeOnly in offering %s %s, so a literal value is refused",
	}[code]
	if _, rule := k.(*ruleKind); rule {
		what = "fails a rule of offering %s %s"
	}
	note := ""
	if j := junctionAt(o.doc, path); code == string(finding.CodeTierNotTunable) && j != "" {
		note = "; the tier sits behind a " + j + " Pacto does not follow"
	}
	msg := o.subject(path) + " " + fmt.Sprintf(what, p.Name, p.Version) + note + ". Next: " + nextStep(code, o.r, o.cfgIdx, o.doc, path, suggest, k)
	return paramFinding{code: code, path: path, msg: msg}
}

// tierWhat follows the subject of a TierNotTunable message.
const tierWhat = " is contract-tier in offering "

// TierNotTunableField is the subject a TierNotTunable message names, such as
// "environment prod: db.storageGB", or "" when msg is no such message. It
// leaves out the offering version, which differs between revisions.
func TierNotTunableField(msg string) string {
	field, _, _ := strings.Cut(msg, tierWhat)
	if field == msg {
		return ""
	}
	return field
}

// junctionAt is the first of $ref, oneOf, anyOf and allOf a node on the way
// to path uses, where [schemax.TierAt] stops reading tiers; "" when none does.
func junctionAt(doc any, path []string) string {
	for i := 0; i <= len(path); i++ {
		n := schemax.NodeAt(doc, path[:i])
		for _, k := range []string{"$ref", "oneOf", "anyOf", "allOf"} {
			if _, ok := n[k]; ok {
				return k
			}
		}
	}
	return ""
}

// tierFindings is a TierNotTunable finding for each path given sets that the
// offering does not mark tunable (see untunablePaths). reported holds the
// paths already reported with a parameter code, which are skipped with
// everything under them.
func (o offeringParams) tierFindings(given any, reported map[string]bool) []paramFinding {
	var out []paramFinding
	for _, at := range untunablePaths(o.doc, given, reported) {
		out = append(out, o.finding(string(finding.CodeTierNotTunable), at, "", nil))
	}
	return out
}

// untunablePaths is each path given sets that the configuration schema doc
// does not mark tunable (see [schemax.TierAt]): a non-null leaf, a null (it
// removes the value, on a leaf or an object, and with an object every field
// the schema declares under it) and values that are not an object (they
// replace the configuration root). Paths in skip, keyed by paramKey, are
// left out with everything under them.
func untunablePaths(doc, given any, skip map[string]bool) [][]string {
	var out [][]string
	var walk func(at []string, v any, root bool)
	walk = func(at []string, v any, root bool) {
		if skip[paramKey(at)] {
			return
		}
		// A Secret reference sets its field whole, as one value.
		if m, isMap := v.(map[string]any); isMap && (root || !secretRefAt(doc, given, at)) {
			for _, k := range slices.Sorted(maps.Keys(m)) {
				walk(append(slices.Clone(at), k), m[k], false)
			}
			return
		}
		if root && v == nil {
			return // a configuration given no values sets nothing
		}
		tier, _ := schemax.TierAt(doc, at)
		switch {
		case tier != schemax.TierTunable:
			out = append(out, at)
		case v == nil:
			out = append(out, untunableBelow(doc, at)...)
		}
	}
	walk(nil, given, true)
	return out
}

// untunableBelow is each field the schema doc declares under the tunable
// path at that is not tunable itself, the nearest one on each branch: a null
// at removes them all.
func untunableBelow(doc any, at []string) [][]string {
	var out [][]string
	for _, k := range schemaProperties(doc, at) {
		p := append(slices.Clone(at), k)
		if tier, _ := schemax.TierAt(doc, p); tier != schemax.TierTunable {
			out = append(out, p)
			continue
		}
		out = append(out, untunableBelow(doc, p)...)
	}
	return out
}

// paramKey is path as a map key.
func paramKey(path []string) string { return strings.Join(path, "\x00") }

// offeringFindings judges the values an environment gives (given) a
// configuration backed by an offering, merged over its defaults: each
// literal given sets at a writeOnly path, each violation of schema through
// parameterCode, then each path given sets that is not tunable (see
// tierFindings). Values that replace a contract-tier root report only that.
// legacy takes the violations no parameter code covers. The defaults alone
// are never tier-checked: they apply in every environment, which is where a
// contract-tier field is set.
func offeringFindings(o offeringParams, schema *jsonschema.Schema, defaults map[string]any, given any, legacy func(*jsonschema.ValidationError)) []paramFinding {
	if _, isMap := given.(map[string]any); !isMap && given != nil {
		if root := o.tierFindings(given, nil); len(root) > 0 {
			return root
		}
	}
	out := o.sensitive(given)
	reported := map[string]bool{}
	for _, f := range out {
		reported[paramKey(f.path)] = true
	}
	for _, f := range o.violations(schema, schemax.WithDefaults(o.doc, EffectiveValues(defaults, given)), legacy) {
		if !reported[paramKey(f.path)] {
			reported[paramKey(f.path)] = true
			out = append(out, f)
		}
	}
	out = append(out, o.tierFindings(given, reported)...)
	return append(out, o.rules(given)...)
}

// sensitive is a ParameterSensitive finding for each literal values sets at
// a path the offering's schema marks writeOnly: a Secret reference sets it.
func (o offeringParams) sensitive(values any) []paramFinding {
	var out []paramFinding
	eachLeaf(values, func(at []string, v any) {
		if v != nil && len(at) > 0 && writeOnlyAt(o.doc, at) && !secretRefAt(o.doc, values, at) {
			out = append(out, o.finding(string(finding.CodeParameterSensitive), at, "", nil))
		}
	})
	return out
}

// eachLeaf calls fn with the path and value of each leaf of v, in key
// order; v itself is the one leaf when it is not an object.
func eachLeaf(v any, fn func(at []string, v any)) {
	var walk func(at []string, v any)
	walk = func(at []string, v any) {
		if m, isMap := v.(map[string]any); isMap {
			for _, k := range slices.Sorted(maps.Keys(m)) {
				walk(append(slices.Clone(at), k), m[k])
			}
			return
		}
		fn(at, v)
	}
	walk(nil, v)
}

// valuesFindings judges the values an environment gives (given) a
// configuration, merged over its defaults: through [offeringFindings] when
// it is backed by an offering, else as plain schema violations, every one
// passed to legacy (a service's own configuration schema).
func valuesFindings(o offeringParams, schema *jsonschema.Schema, offering bool, defaults map[string]any, given any, legacy func(*jsonschema.ValidationError)) []paramFinding {
	if !offering {
		for _, v := range schemaViolations(schema.Validate(EffectiveValues(defaults, given))) {
			legacy(v)
		}
		return nil
	}
	return offeringFindings(o, schema, defaults, given, legacy)
}

// parameterCode is the parameter code for a violation of an offering's
// schema, or "" for one the offering's parameters do not cover.
func parameterCode(v *jsonschema.ValidationError) string {
	switch v.ErrorKind.(type) {
	case *kind.Required:
		return string(finding.CodeParameterRequired)
	case *kind.Enum:
		if slices.Equal(v.InstanceLocation, []string{"class"}) { // classes are the root class enum
			return string(finding.CodeClassNotOffered)
		}
		return string(finding.CodeParameterOutOfRange)
	case *kind.AdditionalProperties:
		return string(finding.CodeParameterNotDeclared)
	case *kind.Minimum, *kind.Maximum, *kind.ExclusiveMinimum, *kind.ExclusiveMaximum, *kind.MinLength,
		*kind.MaxLength, *kind.Pattern, *kind.Type, *kind.MultipleOf, *kind.Const, *kind.Format,
		*kind.MinItems, *kind.MaxItems, *kind.UniqueItems, *kind.AdditionalItems, *kind.Contains, *kind.MinContains,
		*kind.MaxContains, *kind.MinProperties, *kind.MaxProperties, *kind.PropertyNames, *kind.DependentRequired,
		*kind.FalseSchema, *kind.Not, *kind.ContentEncoding, *kind.ContentMediaType:
		// Every bound the offering owner declares on a value is theirs.
		return string(finding.CodeParameterOutOfRange)
	}
	return ""
}

// nextStep is the step that fixes a parameter finding. It is built from the
// schema only, never from the value, which may be a secret.
func nextStep(code string, r ResolvedConfigRef, cfgIdx int, doc any, path []string, suggest string, k jsonschema.ErrorKind) string {
	p := r.Offering.Service
	lists := refusal.ParamsHint(r.Ref)
	if rule, ok := k.(*ruleKind); ok {
		return rule.next
	}
	if _, ok := k.(*kind.PropertyNames); ok {
		return "rename it to a key " + keyBound(doc, path[:len(path)-1]) + lists
	}
	switch code {
	case string(finding.CodeTierNotTunable):
		owner := cmp.Or(p.Owner.DisplayString(), "the offering owner")
		return fmt.Sprintf("set it once in configurations[%d].values, or ask %s to mark it %s: %s", cfgIdx, owner, schemax.TierKeyword, schemax.TierTunable)
	case string(finding.CodeParameterNotDeclared):
		return "remove it" + suggest + lists
	case string(finding.CodeClassNotOffered):
		return "use one of " + joinValues(k.(*kind.Enum).Want) + suggest
	case string(finding.CodeParameterRequired):
		return "set it" + lists
	case string(finding.CodeParameterSensitive):
		return "set it from a Secret reference, never a literal"
	}
	return "use a value " + cmp.Or(schemaBound(doc, path), "the schema allows") + suggest + lists
}

// schemaProperties is the property names the schema doc declares at path.
func schemaProperties(doc any, path []string) []string {
	props, _ := schemax.NodeAt(doc, path)["properties"].(map[string]any)
	return slices.Sorted(maps.Keys(props))
}

// keyHolders are the paths of the objects in values that hold key where
// the propertyNames at schemaURL applies. The validator reports a key's
// violation at a location slice it later reuses for a sibling, so the
// location is walked again from the schema path.
// ponytail: properties.<name> and items alone; any other keyword on the way
// ($ref, allOf) falls back to the reported location.
func keyHolders(values any, schemaURL, key string, reported []string) [][]string {
	type node struct {
		at []string
		v  any
	}
	_, frag, _ := strings.Cut(schemaURL, "#/")
	tokens := strings.Split(frag, "/")
	nodes := []node{{nil, values}}
	for i := 0; i < len(tokens)-1; i++ {
		var next []node
		for _, n := range nodes {
			switch tokens[i] {
			case "properties":
				m, _ := n.v.(map[string]any)
				next = append(next, node{append(slices.Clone(n.at), tokens[i+1]), m[tokens[i+1]]})
			case "items":
				list, _ := n.v.([]any)
				for j, item := range list {
					next = append(next, node{append(slices.Clone(n.at), strconv.Itoa(j)), item})
				}
			default:
				return [][]string{slices.Clone(reported)}
			}
		}
		if tokens[i] == "properties" {
			i++
		}
		nodes = next
	}
	var out [][]string
	for _, n := range nodes {
		if _, has := n.v.(map[string]any)[key]; has {
			out = append(out, n.at)
		}
	}
	return out
}

// keyBound describes the keys the schema doc allows in the object at path:
// its propertyNames' description, bounds and first example.
func keyBound(doc any, path []string) string {
	n, _ := schemax.NodeAt(doc, path)["propertyNames"].(map[string]any)
	parts := []string{nodeBound(n)}
	if d, ok := n["description"].(string); ok {
		parts = append([]string{d}, parts...)
	}
	if ex, _ := n["examples"].([]any); len(ex) > 0 {
		parts = append(parts, fmt.Sprintf("such as %v", ex[0]))
	}
	return cmp.Or(strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), ", "), "the schema allows")
}

// schemaBound describes the values the schema doc allows at path, such as
// "of type integer, >= 1, <= 5"; empty when the node states no bound.
func schemaBound(doc any, path []string) string {
	return nodeBound(schemax.NodeAt(doc, path))
}

// nodeBound describes the values the schema node n allows.
func nodeBound(n map[string]any) string {
	var parts []string
	for _, b := range []struct{ key, text, one, many string }{
		{key: "type", text: "of type %v"}, {key: "enum", text: "in %v"}, {key: "const", text: "equal to %v"},
		{key: "minimum", text: ">= %v"}, {key: "exclusiveMinimum", text: "> %v"}, {key: "maximum", text: "<= %v"}, {key: "exclusiveMaximum", text: "< %v"},
		{key: "multipleOf", text: "a multiple of %v"}, {key: "minLength", text: "at least %s long", one: "character", many: "characters"},
		{key: "maxLength", text: "at most %s long", one: "character", many: "characters"}, {key: "pattern", text: "matching %v"}, {key: "format", text: "in format %v"},
		{key: "minItems", text: "with at least %s", one: "item", many: "items"}, {key: "maxItems", text: "with at most %s", one: "item", many: "items"},
		{key: "minProperties", text: "with at least %s", one: "key", many: "keys"}, {key: "maxProperties", text: "with at most %s", one: "key", many: "keys"},
	} {
		v, ok := n[b.key]
		if !ok {
			continue
		}
		if list, isList := v.([]any); isList {
			v = joinValues(list)
		}
		if b.one != "" {
			// a count and its noun are one value (words.Count): a bound of 1 reads "1 character"
			if f, isNum := v.(float64); isNum && f == float64(int(f)) {
				v = words.Count(int(f), b.one, b.many)
			} else {
				v = fmt.Sprint(v) + " " + b.many
			}
		}
		parts = append(parts, fmt.Sprintf(b.text, v))
	}
	return strings.Join(parts, ", ")
}

// writeOnlyAt reports whether the schema doc marks the node at path, or an
// ancestor, writeOnly or of format password (see [schemax.SecretNode]): its
// value is a secret no message may carry.
func writeOnlyAt(doc any, path []string) bool {
	for i := 0; i <= len(path); i++ {
		if schemax.SecretNode(schemax.NodeAt(doc, path[:i])) {
			return true
		}
	}
	return false
}

// secretRefAt reports whether path at lies at or below a sensitive node of
// doc (writeOnly, or a key [schemax.SensitiveKey] names) that values sets
// to a Secret reference (see isSecretRef): the shape block.InputSchema
// gives a sensitive field and the consume snippet writes, never a literal.
// ponytail: only check and the gates accept the reference; the adapter
// passes values as they are, so a field whose XRD wants the literal fails
// at apply. Resolve the reference there when an offering needs it.
func secretRefAt(doc, values any, at []string) bool {
	for i := 1; i <= len(at); i++ {
		if (writeOnlyAt(doc, at[:i]) || schemax.SensitiveKey(at[i-1])) && isSecretRef(valueAt(values, at[:i])) {
			return true
		}
	}
	return false
}

// The names a Secret and its keys take in Kubernetes: a placeholder such
// as the consume snippet's <secret> is neither. Both are at most 253 bytes,
// checked in code: a {1,253} repeat overflows a WebKit worker's call stack at
// package init and stops the WASM demo loading.
var (
	secretName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$`)
	secretKey  = regexp.MustCompile(`^[-._a-zA-Z0-9]+$`)
)

// isSecretRef reports whether v is {secretKeyRef: {name, key}} and nothing
// else, with a Secret name and a key Kubernetes accepts.
func isSecretRef(v any) bool {
	m, _ := v.(map[string]any)
	ref, _ := m["secretKeyRef"].(map[string]any)
	name, _ := ref["name"].(string)
	key, _ := ref["key"].(string)
	return len(m) == 1 && len(ref) == 2 && len(name) <= 253 && len(key) <= 253 && secretName.MatchString(name) && secretKey.MatchString(key)
}

// valueAt is the value at path in v, nil when none.
func valueAt(v any, path []string) any {
	for _, k := range path {
		m, _ := v.(map[string]any)
		v = m[k]
	}
	return v
}

// joinValues is vals as "a, b".
func joinValues(vals []any) string {
	s := make([]string, len(vals))
	for i, v := range vals {
		s[i] = fmt.Sprint(v)
	}
	return strings.Join(s, ", ")
}
