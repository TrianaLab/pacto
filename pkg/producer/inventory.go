package producer

import (
	"bytes"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/anypath"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// The bounds of what Inventory reads, charged before anything is parsed.
const (
	MaxInventoryFiles = 256
	MaxInventoryBytes = 8 << 20
)

// Found is one object kind a producer can create, and where it was read:
// Object is the object as written there, nil for a kind read from a
// template or an extra-resource request. Patches are the patches of the
// patch-and-transform resource the object was read in, and Rel is where
// the object sits under that resource's base ("" for the base itself).
// Read is true for an extra-resource request: a kind a function reads,
// never composes.
type Found struct {
	GVK
	File, Path string
	Object     map[string]any
	Patches    []map[string]any
	Rel        string
	Read       bool
}

// ChartReader reads the files of the chart a ref pins, by path.
type ChartReader func(ref string) (map[string][]byte, error)

// The function inputs Inventory reads, by apiVersion group and kind; the
// fixtures' pinned functions (tests/acceptance/kind/fixtures/provisioning
// functions.yaml) document them:
//   - function-patch-and-transform, input pt.fn.crossplane.io Resources:
//     every resources[].base is composed.
//   - function-extra-resources, input extra-resources.fn.crossplane.io
//     Input: every spec.extraResources[] {apiVersion, kind} is read for the
//     composite, so it counts as reached.
//   - function-auto-ready takes no input and composes nothing.
//
// Any other input (a templating function among them) cannot be
// inventoried, and is refused: fail closed.
const (
	inputPatchAndTransform = "pt.fn.crossplane.io/Resources"
	inputExtraResources    = "extra-resources.fn.crossplane.io/Input"
	functionAutoReady      = "function-auto-ready"
)

// Inventory is every object kind the Compositions among files can create,
// read through every indirection (KB-S5-3): each composed base, the
// manifest of a provider-kubernetes Object (an Object inside an Object
// too), every kind: of the templates of a provider-helm Release's chart
// read through charts, and each extra resource a function step requests.
// What cannot be inventoried (a templated kind, a chart that does not
// read, a function input it does not know) is ProducerResourceNotAllowed,
// and more files or bytes than the bounds are refused before parsing.
func Inventory(files map[string][]byte, charts ChartReader) ([]Found, []refusal.Refusal) {
	total := 0
	for _, data := range files {
		total += len(data)
	}
	if len(files) > MaxInventoryFiles || total > MaxInventoryBytes {
		return nil, []refusal.Refusal{*refusal.New(refusal.ContractInvalid, OfferingFile,
			fmt.Sprintf("The producer holds %s of %s; Pacto inventories at most %s and %s", words.Count(len(files), "file", "files"), words.Count(total, "byte", "bytes"), words.Count(MaxInventoryFiles, "file", "files"), words.Count(MaxInventoryBytes, "byte", "bytes")))}
	}
	w := &inventory{charts: charts}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if !strings.HasSuffix(name, ".yaml") && !strings.HasSuffix(name, ".yml") {
			continue
		}
		dec := yaml.NewDecoder(bytes.NewReader(files[name]))
		for {
			var doc map[string]any
			if dec.Decode(&doc) != nil {
				break
			}
			if gvkOf(doc) == (GVK{Group: "apiextensions.crossplane.io", Version: "v1", Kind: "Composition"}) {
				w.file = name
				w.composition(doc)
			}
		}
	}
	return w.found, w.refused
}

// inventory is one Inventory walk.
type inventory struct {
	charts  ChartReader
	file    string
	found   []Found
	refused []refusal.Refusal
}

// refuse records that what is at path cannot be inventoried, and why.
func (w *inventory) refuse(path, why string) {
	w.refused = append(w.refused, *refusal.New(refusal.ProducerResourceNotAllowed, w.file+":"+path, why+", so what it creates cannot be inventoried"))
}

// composition reads a Composition's pipeline steps and, in the legacy
// resources mode, its resources' bases.
func (w *inventory) composition(doc map[string]any) {
	spec, _ := doc["spec"].(map[string]any)
	for i, r := range list(spec["resources"]) {
		w.object(r["base"], fmt.Sprintf("spec.resources[%d].base", i), list(r["patches"]), "")
	}
	for i, step := range list(spec["pipeline"]) {
		w.step(step, fmt.Sprintf("spec.pipeline[%d]", i))
	}
}

// step reads one pipeline step through the input of the function it runs.
func (w *inventory) step(step map[string]any, at string) {
	input, _ := step["input"].(map[string]any)
	fn, _ := step["functionRef"].(map[string]any)
	g := gvkOf(input)
	switch g.Group + "/" + g.Kind {
	case inputPatchAndTransform:
		for i, r := range list(input["resources"]) {
			w.object(r["base"], fmt.Sprintf("%s.input.resources[%d].base", at, i), list(r["patches"]), "")
		}
	case inputExtraResources:
		spec, _ := input["spec"].(map[string]any)
		for i, r := range list(spec["extraResources"]) {
			w.add(gvkOf(r), fmt.Sprintf("%s.input.spec.extraResources[%d]", at, i))
			w.found[len(w.found)-1].Read = true
		}
	case "/":
		// ponytail: a step with no input is known only as the function the
		// fixtures pin by that name; any other may compose anything.
		if input == nil && fn["name"] == functionAutoReady {
			return
		}
		w.refuse(at, fmt.Sprintf("step %v runs function %v with an input Pacto does not read", step["step"], fn["name"]))
	default:
		w.refuse(at, fmt.Sprintf("step %v runs function %v with input %s, which Pacto does not read", step["step"], fn["name"], KindName(g)))
	}
}

// object records the kind of a composed object, with the patches of its
// resource and where it sits under the resource's base (rel), and reads
// through the objects that create others.
func (w *inventory) object(v any, at string, patches []map[string]any, rel string) {
	o, ok := v.(map[string]any)
	if !ok {
		return
	}
	g := gvkOf(o)
	w.add(g, at)
	f := &w.found[len(w.found)-1]
	f.Object, f.Patches, f.Rel = o, patches, rel
	forProvider, _ := anypath.Get(o, "spec", "forProvider").(map[string]any)
	switch {
	case g.Kind == "Object" && strings.HasPrefix(g.Group, "kubernetes.") && strings.HasSuffix(g.Group, "crossplane.io"):
		w.object(forProvider["manifest"], at+".spec.forProvider.manifest", patches, strings.TrimPrefix(rel+".spec.forProvider.manifest", "."))
	case g.Kind == "Release" && strings.HasPrefix(g.Group, "helm.") && strings.HasSuffix(g.Group, "crossplane.io") && !observeOnly(o):
		w.release(forProvider, at+".spec.forProvider.chart")
	}
}

// observeOnly is whether o's managementPolicies are exactly Observe: it
// reads what already runs and creates nothing, as a wrap's Release does, so
// its chart is not read. Managing it later is a new revision, inventoried again.
func observeOnly(o map[string]any) bool {
	p, _ := anypath.Get(o, "spec", "managementPolicies").([]any)
	return len(p) == 1 && p[0] == "Observe"
}

// release reads every kind the templates of a Release's chart create.
// ponytail: a static superset of helm template: a conditional template
// counts as created; render with the Helm SDK if the superset refuses a
// real offering.
func (w *inventory) release(forProvider map[string]any, at string) {
	chart, _ := forProvider["chart"].(map[string]any)
	ref, _ := chart["url"].(string)
	if ref == "" {
		w.refuse(at, "the Release names its chart by repository and name, not by a URL pinned to a digest")
		return
	}
	files, err := w.charts(ref)
	if err != nil {
		w.refuse(at, "the chart "+ref+" was not read: "+err.Error())
		return
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if isTemplate(name) {
			w.template(files[name], at+"["+name+"]")
		}
	}
}

// isTemplate is whether a chart file at name is a YAML template.
func isTemplate(name string) bool {
	return strings.Contains(name, "templates/") && (strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".yml"))
}

// ChartInventory is every object kind the templates among a chart's files
// create, read statically as a Release's chart is (a templated kind is
// ProducerResourceNotAllowed), each found at its template and document.
func ChartInventory(files map[string][]byte) ([]Found, []refusal.Refusal) {
	w := &inventory{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if isTemplate(name) {
			w.file = name
			w.template(files[name], "")
		}
	}
	return w.found, w.refused
}

// templateKey is a top-level apiVersion: or kind: line of a template.
var templateKey = regexp.MustCompile(`(?m)^(apiVersion|kind):[ \t]*(.*)$`)

// documentSeparator splits a template into its YAML documents.
var documentSeparator = regexp.MustCompile(`(?m)^---.*$`)

// template records the kind of each document of one chart template.
func (w *inventory) template(data []byte, at string) {
	for i, doc := range documentSeparator.Split(string(data), -1) {
		var apiVersion, kind string
		for _, m := range templateKey.FindAllStringSubmatch(doc, -1) {
			if v := strings.Trim(strings.TrimSpace(m[2]), `"'`); m[1] == "kind" {
				kind = v
			} else {
				apiVersion = v
			}
		}
		switch {
		case kind == "":
			continue
		case strings.Contains(kind+apiVersion, "{{"):
			w.refuse(fmt.Sprintf("%s[%d]", at, i), "a template spells its kind or apiVersion with a template expression")
			continue
		}
		w.add(gvkOf(map[string]any{"apiVersion": apiVersion, "kind": kind}), fmt.Sprintf("%s[%d]", at, i))
	}
}

// add records one kind found at path.
func (w *inventory) add(g GVK, at string) {
	w.found = append(w.found, Found{GVK: g, File: w.file, Path: at})
}

// Allowed refuses every kind of inv the binding does not allow: one that
// grants access always; a composed Secret unless it is the connection
// Secret the binding's outputs declare (ConnectionSecret, the rule of
// ComposedSecretAllowed), so one read from a chart template, whose name is
// not read, is refused too; a Secret a function only reads unless the
// binding gives connection keys; and any other kind not in creates (matched
// by group and kind), each one ProducerResourceNotAllowed at the file and
// path it was read at.
func Allowed(inv []Found, b Binding) []refusal.Refusal {
	var out []refusal.Refusal
	for _, f := range inv {
		why := Denied(f.GVK)
		secret := f.Group == "" && f.Kind == "Secret"
		switch {
		case secret && f.Read:
			if len(b.Outputs.Keys) > 0 {
				continue
			}
		case secret && ConnectionSecret(f, b):
			continue
		case secret:
			out = append(out, *refusal.New(refusal.ProducerResourceNotAllowed, f.File+":"+f.Path,
				"the producer composes a Secret the offering's outputs do not declare").
				WithCLI("compose only the connection Secret: name it from the composite's metadata.name, " +
					"in its namespace, holding exactly outputs.keys " + fmt.Sprint(b.Outputs.Keys) +
					`, and declare it in outputs.keys and outputs.secret ("{name}") of the offering's producers file`))
			continue
		case why == "" && slices.ContainsFunc(b.Creates, func(c GVK) bool { return c.Group == f.Group && c.Kind == f.Kind }):
			continue
		case why == "":
			why = "The kind " + KindName(f.GVK) + " is not in the offering's creates list"
		}
		out = append(out, *refusal.New(refusal.ProducerResourceNotAllowed, f.File+":"+f.Path, why)) // refusal: words (Denied answers why in words)
	}
	return out
}

// gvkOf is the kind an object's apiVersion and kind name.
func gvkOf(o map[string]any) GVK {
	apiVersion, _ := o["apiVersion"].(string)
	kind, _ := o["kind"].(string)
	group, version, found := strings.Cut(apiVersion, "/")
	if !found {
		group, version = "", apiVersion
	}
	return GVK{Group: group, Version: version, Kind: kind}
}

// list is the maps of a YAML sequence.
func list(v any) []map[string]any {
	items, _ := v.([]any)
	out := make([]map[string]any, 0, len(items))
	for _, x := range items {
		m, _ := x.(map[string]any)
		out = append(out, m)
	}
	return out
}
