package block

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/xpkg"
)

// checkBindings judges each parameter of b against the field it binds to
// (27f, KB-S7-2): a parameter that binds to none is ParameterNotDeclared,
// one wider than its bound field ParameterOutOfRange, and one that exposes
// a privileged field other than as a contract const or a tunable enum
// TierNotTunable, a canonical core aside (canonicalCore). Exposing a
// privileged field at all needs a person (ParameterPrivileged). A schema that cannot be read leaves every
// parameter unknown, which refuses the block.
func checkBindings(ctx context.Context, k *Kernel, spec KindSpec, b Block) (refusals []refusal.Refusal, person []Note) {
	params := leafParams(b.Params)
	if len(params) == 0 {
		return nil, nil
	}
	if unknownBindings(b) != nil {
		// What each parameter sets is unknown, so whether one grants access
		// is too: a person decides, and nothing is refused on a guess.
		return nil, []Note{{Code: refusal.ParameterPrivileged, Path: "parameters", Message: "what each parameter sets is unknown, so whether one grants access is unknown too: " + PersonPublishes}}
	}
	var doc map[string]any
	if spec.Schema != nil {
		raw, _, err := k.schemaOf(ctx, spec, schemaTarget(b))
		if err != nil {
			return []refusal.Refusal{unreadableSchema(spec, b.Kind, err)}, nil
		}
		_ = json.Unmarshal(raw, &doc) // a schema that is no JSON object holds no field to compare
	}
	for _, p := range params {
		at := "parameters." + p.path
		bound, ok := "", false
		if spec.Bindings != nil {
			bound, ok = spec.Bindings(b, p.path)
		}
		if !ok {
			refusals = append(refusals, *refusal.New(refusal.ParameterNotDeclared, at, "parameter "+p.path+" sets no field of the "+string(spec.SchemaSource)+
				" schema, so it changes nothing: bind it to a field or remove it"))
			continue
		}
		if why, closest := wider(p.node, nodeAt(doc, bound)); why != "" {
			refusals = append(refusals, *refusal.New(refusal.ParameterOutOfRange, at, "parameter "+p.path+" is wider than the field "+bound+" it sets: "+why).WithClosest(closest))
		}
		if extra := producer.Privileged(); !schemax.Privileged(bound, extra) && !grantsBelow(p.node, nodeAt(doc, bound), bound, extra) {
			continue
		}
		person = append(person, Note{Code: refusal.ParameterPrivileged, Path: at, Message: "parameter " + p.path + " sets " + bound + ", a field that grants access: " + PersonPublishes})
		if canonicalCore(spec, b) {
			continue // what the composite's field grants is each adapter's Composition's: a person decides
		}
		if r := untunedPrivileged(p, at, bound); r != nil {
			refusals = append(refusals, *r)
		}
	}
	return refusals, person
}

// PersonPublishes is how every note of a code that needs a person ends:
// what the agent does and what the person does (unified audit U49).
const PersonPublishes = "a person publishes it, signed as them; an agent's publish keeps it for them"

// untunedPrivileged is the TierNotTunable refusal of parameter p, at at,
// which sets bound, a field that grants access: nil when p fixes its values
// (a contract const or a tunable enum).
func untunedPrivileged(p param, at, bound string) *refusal.Refusal {
	tier, _ := p.node[schemax.TierKeyword].(string)
	_, isConst := p.node["const"]
	_, isEnum := p.node["enum"]
	if tier == schemax.TierTunable && isEnum || tier != schemax.TierTunable && isConst {
		return nil
	}
	return refusal.New(refusal.TierNotTunable, at, "parameter "+p.path+" sets "+bound+", a field that grants access: expose it as "+
		schemax.TierContract+" with a const, or as "+schemax.TierTunable+" with an enum a person approves")
}

// grantsBelow is whether a parameter p that sets a whole object or list at
// bound can set a privileged field under it (sec-c S-02): its field f
// declares one at any depth, or f is unknown, so what p reaches is too. A
// parameter that fixes its values, or holds a scalar or a list of scalars,
// reaches nothing below.
func grantsBelow(p, f map[string]any, bound string, extra []string) bool {
	if fixed(p) != nil || scalarNode(p) {
		return false
	}
	if items, _ := p["items"].(map[string]any); p["type"] == "array" && scalarNode(items) {
		return false
	}
	return f == nil || privilegedUnder(f, bound, extra)
}

// scalarNode is whether the schema node n holds a scalar: a type other than
// object and array.
func scalarNode(n map[string]any) bool {
	t, _ := n["type"].(string)
	return t != "" && t != "object" && t != "array"
}

// privilegedUnder is whether the schema node f at path declares a privileged
// field below it: a property, the items of a list or the values of a map
// (whose key is free, so its map's own path judges it).
func privilegedUnder(f map[string]any, path string, extra []string) bool {
	props, _ := f["properties"].(map[string]any)
	for name, child := range props {
		c, _ := child.(map[string]any)
		if schemax.Privileged(path+"["+name+"]", extra) || c != nil && privilegedUnder(c, path+"["+name+"]", extra) {
			return true
		}
	}
	for _, key := range []string{"items", "additionalProperties"} {
		if c, ok := f[key].(map[string]any); ok && privilegedUnder(c, path+"[*]", extra) {
			return true
		}
	}
	return false
}

// canonicalCore is whether b's parameters are a canonical interface core:
// the interface's own, or an offering's that implements one. They land on
// the interface's composite, and only an adapter's Composition turns a
// field of it into access.
func canonicalCore(spec KindSpec, b Block) bool {
	if spec.Kind == KindInterface {
		return true
	}
	c, re := ContractOf(b)
	return spec.Kind == KindOffering && re == nil && c.Service.Implements != nil && c.Service.Implements.Adapter == ""
}

// unreadableSchema is the refusal of a kind's schema that cannot be read: a
// schema the cluster serves is ClusterUnreachable, any other
// RegistryUnreadable.
func unreadableSchema(spec KindSpec, kind Kind, err error) refusal.Refusal {
	code := refusal.RegistryUnreadable
	switch {
	case errors.Is(err, xpkg.ErrNoSuchFile) || errors.Is(err, fs.ErrNotExist):
		code = refusal.SchemaFileMissing // the package lacks the file: nothing to retry (R10-30)
	case spec.SchemaSource == SchemaProducerCRD || spec.SchemaSource == SchemaClusterOpenAPI:
		code = refusal.ClusterUnreachable
	}
	return *refusal.New(code, "schema", "reading the "+string(spec.SchemaSource)+" schema of a "+string(kind)+
		" block: "+err.Error()+"; nothing the change sets can be judged")
}

// param is one leaf parameter: its dotted path, its schema node and
// whether it or an object holding it is writeOnly (a secret).
type param struct {
	path      string
	node      map[string]any
	writeOnly bool
}

// leafParams is every parameter of params that holds a value: a node with
// properties is an object of parameters, any other node one parameter. A
// writeOnly object makes every parameter under it writeOnly.
func leafParams(params schemax.Doc) []param {
	var out []param
	var walk func(prefix string, node map[string]any, writeOnly bool)
	walk = func(prefix string, node map[string]any, writeOnly bool) {
		writeOnly = writeOnly || node["writeOnly"] == true
		props, _ := node["properties"].(map[string]any)
		if len(props) == 0 && prefix != "" {
			out = append(out, param{strings.TrimPrefix(prefix, "."), node, writeOnly})
			return
		}
		for _, name := range slices.Sorted(maps.Keys(props)) {
			if child, ok := props[name].(map[string]any); ok {
				walk(prefix+"."+name, child, writeOnly)
			}
		}
	}
	walk("", map[string]any(params), false)
	return out
}

// wider says how the parameter node p is wider than the field node f, ""
// when it is not or f is unknown, and the field's bound as the closest.
// ponytail: type, enum and bounds; a pattern or length is not compared.
func wider(p, f map[string]any) (why, closest string) {
	if f == nil {
		// ponytail: a bound field the schema read lacks is not compared.
		return "", ""
	}
	if values := fixed(p); values != nil {
		for _, v := range values {
			if !validation.ValueAccepted(f, v) {
				return fmt.Sprintf("the field does not accept %v", v), boundOf(f)
			}
		}
		return "", ""
	}
	if ft, ok := f["type"].(string); ok && p["type"] != ft && (p["type"] != "integer" || ft != "number") {
		return fmt.Sprintf("its type %v is not the field's %s", p["type"], ft), ft
	}
	if fe, ok := f["enum"].([]any); ok {
		return "the field takes only its enum", fmt.Sprint(fe)
	}
	return widerBounds(p, f)
}

// widerBounds says how p's bounds are wider than f's, "" when they are not.
func widerBounds(p, f map[string]any) (why, closest string) {
	if fmin, ok := number(f["minimum"]); ok {
		if pmin, ok := number(p["minimum"]); !ok || pmin < fmin {
			return fmt.Sprintf("the field's minimum is %v", fmin), fmt.Sprint(fmin)
		}
	}
	if fmax, ok := number(f["maximum"]); ok {
		if pmax, ok := number(p["maximum"]); !ok || pmax > fmax {
			return fmt.Sprintf("the field's maximum is %v", fmax), fmt.Sprint(fmax)
		}
	}
	return "", ""
}

// fixed is the values a node fixes (its const or enum), nil when it fixes
// none.
func fixed(node map[string]any) []any {
	if c, ok := node["const"]; ok {
		return []any{c}
	}
	e, _ := node["enum"].([]any)
	return e
}

// boundOf is a field's enum, else its bounds, as the closest a person reads.
func boundOf(f map[string]any) string {
	if e, ok := f["enum"]; ok {
		return fmt.Sprint(e)
	}
	var bounds []string
	for _, k := range []string{"minimum", "maximum"} {
		if v, ok := f[k]; ok {
			bounds = append(bounds, fmt.Sprintf("%s %v", k, v))
		}
	}
	return strings.Join(bounds, ", ")
}

// number is v as a float, false when it is no number.
func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	}
	return 0, false
}

// nodeAt is the schema node of doc at the field path, nil when doc holds
// none: an index segment steps into items, any other into properties.
func nodeAt(doc map[string]any, path string) map[string]any {
	node := doc
	for _, seg := range Segments(path) {
		if node == nil {
			return nil
		}
		if _, err := strconv.Atoi(seg); err == nil {
			node, _ = node["items"].(map[string]any)
			continue
		}
		props, _ := node["properties"].(map[string]any)
		node, _ = props[seg].(map[string]any)
	}
	return node
}

// Segments splits a field path (a.b[0].c, a[some.key]) into its segments.
func Segments(path string) []string {
	var out []string
	for path != "" {
		switch path[0] {
		case '.':
			path = path[1:]
		case '[':
			end := strings.IndexByte(path, ']')
			if end < 0 {
				return append(out, path[1:])
			}
			out, path = append(out, path[1:end]), path[end+1:]
		default:
			end := strings.IndexAny(path, ".[")
			if end < 0 {
				end = len(path)
			}
			out, path = append(out, path[:end]), path[end:]
		}
	}
	return out
}

// patch is one Composition patch: the composite field it reads and the
// composed field it sets.
type patch struct{ from, to string }

// patchesOf is every patch of the YAML and JSON files of files, in file
// order: a map with a fromFieldPath, whose toFieldPath defaults to it.
func patchesOf(files map[string][]byte) []patch {
	var out []patch
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if from, ok := x["fromFieldPath"].(string); ok {
				to, _ := x["toFieldPath"].(string)
				out = append(out, patch{from, cmp.Or(to, from)})
			}
			for _, k := range slices.Sorted(maps.Keys(x)) {
				walk(x[k])
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if !strings.HasSuffix(name, ".yaml") && !strings.HasSuffix(name, ".yml") && !strings.HasSuffix(name, ".json") {
			continue
		}
		dec := yaml.NewDecoder(strings.NewReader(string(files[name])))
		for {
			var doc any
			if dec.Decode(&doc) != nil {
				break
			}
			walk(doc)
		}
	}
	return out
}

// plainSegment is a path segment written without brackets.
var plainSegment = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// compositeField is the composite field path of the parameter at the
// dotted path p: spec.<p>, a segment that is no plain name in brackets.
func compositeField(p string) string {
	var b strings.Builder
	b.WriteString("spec")
	for _, seg := range strings.Split(p, ".") {
		if plainSegment.MatchString(seg) {
			b.WriteString("." + seg)
		} else {
			b.WriteString("[" + seg + "]")
		}
	}
	return b.String()
}

// classField is the field an offering's class sets: the name of the
// Composition the adapter selects for a claim.
const classField = "spec.compositionRef.name"

// offeringBindings binds an offering's parameter: the class to the
// Composition it selects, any other through the patch of the Composition
// the offering hosts that reads the parameter's composite field (or an
// object holding it), else to that composite field of the producer its
// producers file names, which defines the composite.
func offeringBindings(b Block, p string) (string, bool) {
	if p == schemax.ClassProperty {
		return classField, true
	}
	from := compositeField(p)
	patches := patchesOf(b.Files)
	if len(patches) == 0 {
		return from, namesProducerRef(b)
	}
	for _, pt := range patches {
		if pt.from == from {
			return pt.to, true
		}
		if rest, ok := strings.CutPrefix(from, pt.from); ok && (rest[0] == '.' || rest[0] == '[') {
			return pt.to + rest, true
		}
	}
	return "", false
}

// namesProducerRef is whether b's producers file names a producer by ref,
// one Pacto can resolve; a producer a detection observed is never read.
func namesProducerRef(b Block) bool {
	reqs, _ := ReadProducers(b.Files[ProducersFile])
	return slices.ContainsFunc(reqs, func(q Requirement) bool { return q.Ref != "" })
}

// unknownBindings is why what an offering's parameters set cannot be read,
// nil when it can: one that hosts no Composition patches binds through the
// producer its producers file names by ref, so one naming no producer
// (OfferingWithoutProducer) or only one a detection observed binds to
// nothing Pacto reads. Neither is a parameter that sets nothing.
func unknownBindings(b Block) *refusal.Refusal {
	if b.Kind != KindOffering || len(patchesOf(b.Files)) > 0 || namesProducerRef(b) {
		return nil
	}
	if reqs, _ := ReadProducers(b.Files[ProducersFile]); len(reqs) > 0 {
		return refusal.New(refusal.OfferingSchemaOpen, ProducersFile, "the parameter bindings were not judged: the offering names only producers a detection observed, whose schema Pacto never reads")
	}
	return refusal.New(refusal.OfferingWithoutProducer, ProducersFile, "the offering neither names a producer nor hosts a Composition, so what each parameter sets is unknown: name its producer in "+ProducersFile)
}

// unbound is the bindings of a kind whose blocks declare no parameters: a
// service has none, so any parameter binds to nothing.
func unbound(Block, string) (string, bool) { return "", false }

// hostsProducer is whether one of files patches composed objects from the
// offering's parameters.
func hostsProducer(files map[string][]byte) bool { return len(patchesOf(files)) > 0 }

// specOf is kind's row, the zero row (no bindings, no schema) for a kind
// Pacto does not know.
func specOf(kind Kind) KindSpec {
	rows := Kinds()
	if i := slices.IndexFunc(rows, func(s KindSpec) bool { return s.Kind == kind }); i >= 0 {
		return rows[i]
	}
	return KindSpec{Kind: kind}
}
