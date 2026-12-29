// Package wrapgen drafts an offering from a workload that already runs: a
// Helm release or a group of plain Kubernetes objects, and the values a
// person chose to expose. The draft's parameter space is closed and tiered,
// its defaults are the values running today and it holds no secret value:
// every sensitive value becomes a reference to a Secret key. The rendered
// resources start observe-only, so adopting the draft changes nothing that
// runs. It is pure: values in, files out.
package wrapgen

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/anypath"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// The kinds of Source.
const (
	KindHelm    = "helm"    // a Helm release: Chart, ChartVersion, Repository and Values
	KindObjects = "objects" // a group of plain Kubernetes objects: Objects
)

// Source is the workload to wrap, as it runs.
type Source struct {
	Kind                            string // KindHelm or KindObjects
	Name, Namespace                 string
	Chart, ChartVersion, Repository string           // helm
	Values                          map[string]any   // helm, as running
	Objects                         []map[string]any // objects, as running
	Owner                           string           // the team that owns the offering, none when empty
}

// Choice is one value a person exposes as a parameter. Path is dotted: a
// Helm values path (image.tag), or for objects <kind>-<name> of the object
// lowercased followed by the field path (deployment-web.spec.replicas).
// Tier is schemax.TierContract or TierTunable; empty means contract. A
// sensitive choice becomes a Secret reference.
//
// ponytail: a path segment holds no dot and addresses maps only, so a key
// with a dot or an array element cannot be chosen alone (its parent can); a
// bracket syntax when someone needs one.
type Choice struct {
	Path             string
	Tier             string
	Minimum, Maximum *float64
	Enum             []any
	Sensitive        bool
}

// Draft is the offering drafted: its files (pacto.yaml, the configuration
// schema, xrd.yaml, composition.yaml and docs/wrap.md), the paths whose
// value was replaced by a Secret reference and the source with those values
// and the runtime fields removed.
type Draft struct {
	Files      map[string][]byte
	SecretRefs []string
	Source     Source
}

// Finding is one reason the draft needs a person: a stable code, the choice
// path or schema path it is about and a message that never holds a value.
type Finding struct {
	Code    finding.Code
	Path    string
	Message string
}

// The draft's files.
const (
	pactoFile       = "pacto.yaml"
	schemaFile      = "configuration/provisioning.schema.json"
	xrdFile         = "xrd.yaml"
	compositionFile = "composition.yaml"
	docsFile        = "docs/wrap.md"
	producersFile   = producer.OfferingFile
)

// Bounds, charged before any work.
const (
	maxChoices     = 50
	maxObjects     = 256
	maxSourceBytes = 1 << 20
)

// Codes no pkg/finding constant names yet; each is the same string the
// declaration and provisioning refusals already give.
const (
	codeOfferingSchemaOpen finding.Code = "OfferingSchemaOpen"
	codeProvisionTooLarge  finding.Code = "ProvisionTooLarge"
)

const (
	group           = "wrap.pacto.trianalab.io"
	version         = "v1alpha1"
	phaseAnnotation = "pacto.trianalab.io/wrap-phase"
	lastApplied     = "kubectl.kubernetes.io/last-applied-configuration"
	secretsProperty = "secrets"
)

// resource is one composed resource of the composition.
type resource struct {
	name    string
	base    map[string]any
	target  string // field path of the values inside base
	ns      string
	refs    []any // Helm set entries or object references
	patches []any
	secrets []any // patches of the Secret references, after the choices'
}

// wrap is one Generate call's state.
type wrap struct {
	src      Source
	name     string // offering slug
	class    string
	tree     map[string]any // what a choice path addresses
	res      []*resource
	byKey    map[string]*resource // objects: by the path's first segment
	params   map[string]any       // configuration schema properties
	secrets  map[string]any       // the secrets property's properties
	forced   map[string]bool      // chosen sensitive paths, dot-joined
	hidden   map[string]bool      // replaced paths, dot-joined
	refs     []string             // replaced paths, as field paths
	findings []Finding
}

// Generate drafts an offering from src exposing choices.
func Generate(src Source, choices []Choice) (Draft, []Finding) {
	w, ok := start(src, choices)
	if !ok {
		return Draft{}, w.findings
	}
	w.markSensitive(choices)
	w.scrubAll()
	for _, c := range choices {
		w.choose(c)
	}
	files := w.files()
	slices.Sort(w.refs)
	return Draft{Files: files, SecretRefs: w.refs, Source: w.src}, w.findings
}

// Redacted is src with every value Generate would replace by a Secret
// reference set to RedactedValue, so a plan can print the source it drafted
// from without the secrets: drafting from it again replaces the same
// paths, so the draft is the same. A source Generate refuses keeps no
// values at all.
func Redacted(src Source, choices []Choice) Source {
	w, ok := start(src, choices)
	clean, _ := start(src, choices)
	if !ok {
		clean.src.Values, clean.src.Objects = nil, nil
		return clean.src
	}
	w.markSensitive(choices)
	w.scrubAll()
	for p := range w.hidden {
		setLeaf(clean.tree, strings.Split(p, "."))
	}
	return clean.src
}

// RedactedValue stands in for a replaced value: a URL holding a credential,
// so it reads sensitive under any key.
const RedactedValue = "https://redacted:redacted@redacted.invalid"

// setLeaf sets the value at segs (map keys and [i] list indexes) to
// RedactedValue.
func setLeaf(node any, segs []string) {
	for i, s := range segs {
		last := i == len(segs)-1
		switch n := node.(type) {
		case map[string]any:
			if last {
				n[s] = RedactedValue
				return
			}
			node = n[s]
		case []any:
			j, err := strconv.Atoi(strings.Trim(s, "[]"))
			if err != nil || j >= len(n) {
				return
			}
			if last {
				n[j] = RedactedValue
				return
			}
			node = n[j]
		default:
			return
		}
	}
}

// start charges the bounds, copies the source as plain JSON values and
// builds the composed resources.
func start(src Source, choices []Choice) (*wrap, bool) {
	w := &wrap{params: map[string]any{}, secrets: map[string]any{}, forced: map[string]bool{},
		hidden: map[string]bool{}, byKey: map[string]*resource{}}
	switch {
	case src.Kind != KindHelm && src.Kind != KindObjects:
		return w.fail(finding.CodeParameterOutOfRange, "kind", "the source kind must be helm or objects")
	case len(choices) > maxChoices:
		return w.fail(codeProvisionTooLarge, "choices", fmt.Sprintf("at most %s may be exposed", words.Count(maxChoices, "value", "values")))
	case src.Kind == KindObjects && len(src.Objects) == 0: // nothing to compose, so nothing would make what a consumer asks for
		return w.fail(finding.CodeParameterOutOfRange, "objects", "an objects source carries the objects it wraps, as read: none came with "+src.Namespace+"/"+src.Name)
	case len(src.Objects) > maxObjects:
		return w.fail(codeProvisionTooLarge, "objects", fmt.Sprintf("at most %s may be wrapped", words.Count(maxObjects, "object", "objects")))
	}
	b, err := json.Marshal(struct {
		V map[string]any
		O []map[string]any
	}{src.Values, src.Objects})
	switch {
	case err != nil:
		return w.fail(codeOfferingSchemaOpen, "source", "the source values are not JSON data")
	case len(b) > maxSourceBytes:
		return w.fail(codeProvisionTooLarge, "source", "the source values exceed 1 MiB")
	}
	var plain struct {
		V map[string]any
		O []map[string]any
	}
	_ = json.Unmarshal(b, &plain) // what json.Marshal wrote reads back
	src.Values, src.Objects = plain.V, plain.O
	w.src = src
	if src.Kind == KindHelm {
		w.helm()
	} else {
		w.objects()
	}
	kind := kindOf(w.name)
	w.name, w.class = strings.ToLower(kind), strings.ToLower(kind)+"-wrap"
	return w, true
}

// fail records one finding and stops.
func (w *wrap) fail(code finding.Code, path, msg string) (*wrap, bool) {
	w.findings = append(w.findings, Finding{Code: code, Path: path, Message: msg})
	return w, false
}

// observed is the metadata and spec every composed resource starts with:
// observe only. A namespaced managed resource has no deletionPolicy: one
// whose managementPolicies leave out Delete is orphaned on delete, and
// neither phase lists Delete.
func observed(apiVersion, kind string, annotations map[string]any, forProvider map[string]any) map[string]any {
	annotations[phaseAnnotation] = "observe"
	return map[string]any{"apiVersion": apiVersion, "kind": kind, "metadata": map[string]any{"annotations": annotations},
		"spec": map[string]any{"managementPolicies": []any{"Observe"}, "forProvider": forProvider}}
}

// phasePatches copy the composite's wrap phase to a composed resource: its
// annotation, and its managementPolicies through a map, so the provider's
// adapter moves a wrapped workload to managed by annotating the composite
// alone (Crossplane re-renders the composed resources from the composition,
// so a write to them would not last). With no annotation on the composite
// the base, observe only, stays.
func phasePatches() []any {
	from := "metadata.annotations[" + phaseAnnotation + "]"
	policies := patch(from, "spec.managementPolicies")
	policies["transforms"] = []any{map[string]any{"type": "map", "map": map[string]any{
		"observe": []any{"Observe"}, "managed": []any{"Observe", "Create", "Update", "LateInitialize"}}}}
	return []any{patch(from, from), policies}
}

// helm builds the one Release a Helm source composes.
func (w *wrap) helm() {
	if w.src.Values == nil {
		w.src.Values = map[string]any{}
	}
	w.name, w.tree = w.src.Name, w.src.Values
	fp := map[string]any{"chart": map[string]any{"name": w.src.Chart, "repository": w.src.Repository, "version": w.src.ChartVersion},
		"namespace": w.src.Namespace, "values": w.src.Values}
	r := &resource{name: "release", target: "spec.forProvider.values", ns: w.src.Namespace,
		base: observed("helm.m.crossplane.io/v1beta1", "Release", map[string]any{"crossplane.io/external-name": w.src.Name}, fp)}
	w.res, w.byKey[""] = []*resource{r}, r
}

// objects builds one Object per source object, its runtime fields removed.
func (w *wrap) objects() {
	w.name, w.tree = w.src.Name, map[string]any{}
	for i, o := range w.src.Objects {
		if o == nil {
			o = map[string]any{}
			w.src.Objects[i] = o
		}
		delete(o, "status")
		meta, _ := o["metadata"].(map[string]any)
		for _, k := range []string{"uid", "resourceVersion", "managedFields", "generation", "creationTimestamp"} {
			delete(meta, k)
		}
		if ann, ok := meta["annotations"].(map[string]any); ok {
			delete(ann, lastApplied) // it repeats the whole manifest, a Secret's data included
			if len(ann) == 0 {
				delete(meta, "annotations")
			}
		}
		name, _ := meta["name"].(string)
		if i == 0 {
			w.name = name
		}
		if name == "" {
			name = "object"
		}
		kind, _ := o["kind"].(string)
		key := strings.ToLower(kind) + "-" + name
		if w.tree[key] != nil {
			key += "-" + strconv.Itoa(i)
		}
		ns, _ := meta["namespace"].(string)
		if ns == "" {
			ns = w.src.Namespace
		}
		w.tree[key] = o
		r := &resource{name: key, target: "spec.forProvider.manifest", ns: ns,
			base: observed("kubernetes.m.crossplane.io/v1alpha1", "Object", map[string]any{}, map[string]any{"manifest": o})}
		w.res, w.byKey[key] = append(w.res, r), r
	}
}

// markSensitive records the chosen sensitive paths; one the source lacks is
// a finding.
func (w *wrap) markSensitive(choices []Choice) {
	for _, c := range choices {
		if !c.Sensitive {
			continue
		}
		if segs, ok := w.path(c.Path); ok {
			if _, found := lookup(w.tree, segs); found {
				w.forced[c.Path] = true
				continue
			}
		}
		w.notDeclared(c.Path)
	}
}

// path splits a choice path; an empty segment is no path.
func (w *wrap) path(p string) ([]string, bool) {
	segs := strings.Split(p, ".")
	return segs, !slices.Contains(segs, "")
}

func (w *wrap) notDeclared(p string) {
	w.findings = append(w.findings, Finding{Code: finding.CodeParameterNotDeclared, Path: p,
		Message: "the source holds no value at this path"})
}

// lookup follows segs through maps.
func lookup(tree map[string]any, segs []string) (any, bool) {
	var v any = tree
	for _, s := range segs {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		if v, ok = m[s]; !ok {
			return nil, false
		}
	}
	return v, true
}

// scrubAll replaces every sensitive value of the source with a Secret
// reference. Helm values are a person's data, so a key whose name reads
// sensitive marks its value. Object manifests name Kubernetes fields
// (secretName, secretKeyRef), which point at a Secret rather than hold one,
// so there only a Secret's data, a ConfigMap data key whose name reads
// sensitive and an env entry whose name reads sensitive are marked. Chosen
// sensitive paths are marked in both.
func (w *wrap) scrubAll() {
	if w.src.Kind == KindHelm {
		w.scrub(w.res[0], w.tree, nil, 0, false, true)
		return
	}
	for _, r := range w.res {
		o := w.tree[r.name].(map[string]any)
		kind, _ := o["kind"].(string)
		for _, k := range slices.Sorted(maps.Keys(o)) {
			secret := kind == "Secret" && (k == "data" || k == "stringData")
			heuristic := kind == "ConfigMap" && k == "data"
			w.visit(r, o, k, []string{r.name}, 1, secret, heuristic)
		}
	}
}

// scrub visits every child of node (a map or a list) at path; rel is how
// many leading segments of path are no part of the resource's own values.
func (w *wrap) scrub(r *resource, node any, path []string, rel int, forced, heuristic bool) {
	switch n := node.(type) {
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(n)) {
			w.visit(r, n, k, path, rel, forced, heuristic)
		}
	case []any:
		for i := range n {
			p := append(slices.Clone(path), "["+strconv.Itoa(i)+"]")
			if hot := forced && isSecretLiteral(n[i]) || credentialURL(n[i]); hot {
				n[i] = ""
				w.secret(r, p, rel)
				continue
			}
			w.scrub(r, n[i], p, rel, forced, heuristic)
		}
	}
}

// visit scrubs the value at key k of the map m.
func (w *wrap) visit(r *resource, m map[string]any, k string, path []string, rel int, forced, heuristic bool) {
	p := append(slices.Clone(path), k)
	v := m[k]
	hot := forced || w.forced[strings.Join(p, ".")] || (heuristic && schemax.SensitiveKey(k)) ||
		(k == "value" && sensitiveName(m["name"])) || credentialURL(v)
	switch {
	case hot && isSecretLiteral(v):
		delete(m, k)
		w.secret(r, p, rel)
	case isContainer(v):
		w.scrub(r, v, p, rel, hot, heuristic)
		if mm, ok := v.(map[string]any); ok && hot && len(mm) == 0 {
			delete(m, k)
		}
	}
}

func isContainer(v any) bool {
	switch v.(type) {
	case map[string]any, []any:
		return true
	}
	return false
}

// isSecretLiteral reports whether v is a value worth hiding: a non-empty
// string or a number. A boolean is no secret.
func isSecretLiteral(v any) bool {
	switch x := v.(type) {
	case string:
		return x != ""
	case float64:
		return true
	}
	return false
}

// credentialURL reports whether v is a URL that carries a credential,
// wherever it sits: its value is never copied.
func credentialURL(v any) bool {
	s, ok := v.(string)
	return ok && schemax.SensitiveValue(s)
}

// sensitiveName reports whether an env-style entry's name reads sensitive.
func sensitiveName(v any) bool {
	s, ok := v.(string)
	return ok && schemax.SensitiveKey(s)
}

// secret records a replaced value at path: a writeOnly parameter holding a
// Secret reference, the reference in the composed resource and the patches
// that let a consumer name another Secret.
func (w *wrap) secret(r *resource, path []string, rel int) {
	w.hidden[strings.Join(path, ".")] = true
	w.refs = append(w.refs, fieldPath(path))
	id := w.secretID(path)
	name, key, to := w.name+"-wrap-secrets", id, path[rel:]
	if own := w.src.Kind == KindObjects && len(path) == 3 && (path[1] == "data" || path[1] == "stringData"); own &&
		anypath.String(w.tree, r.name, "kind") == "Secret" {
		// the Secret's own value, read back from that Secret
		name, key, to = anypath.String(w.tree, r.name, "metadata", "name"), path[2], []string{"data", path[2]}
	}
	w.secrets[id] = map[string]any{"type": "object", "writeOnly": true, "additionalProperties": false,
		"properties": map[string]any{"secretKeyRef": map[string]any{"type": "object", "additionalProperties": false,
			"required": []any{"name", "key"},
			"properties": map[string]any{"name": map[string]any{"type": "string", "maxLength": 253},
				"key": map[string]any{"type": "string", "maxLength": 253}}}}}
	from := "spec." + secretsProperty + "." + id + ".secretKeyRef."
	i := strconv.Itoa(len(r.refs))
	if w.src.Kind == KindHelm {
		// A namespaced Release (helm.m.crossplane.io) reads the Secret from its
		// own namespace: its secretKeyRef declares no namespace field.
		r.refs = append(r.refs, map[string]any{"name": helmPath(to),
			"valueFrom": map[string]any{"secretKeyRef": map[string]any{"name": name, "key": key}}})
		r.secrets = append(r.secrets, patch(from+"name", "spec.forProvider.set["+i+"].valueFrom.secretKeyRef.name"),
			patch(from+"key", "spec.forProvider.set["+i+"].valueFrom.secretKeyRef.key"))
		return
	}
	// ponytail: a value outside a Secret arrives as the Secret's base64 data;
	// the render-versus-running compare reports it before anything is managed.
	// Unlike the Release's secretKeyRef, a namespaced Object's patchesFrom
	// declares namespace (provider-kubernetes v1.4.1, see testdata/crds).
	r.refs = append(r.refs, map[string]any{"toFieldPath": fieldPath(to),
		"patchesFrom": map[string]any{"apiVersion": "v1", "kind": "Secret", "name": name, "namespace": r.ns, "fieldPath": fieldPath([]string{"data", key})}})
	keyPatch := patch(from+"key", "spec.references["+i+"].patchesFrom.fieldPath")
	keyPatch["transforms"] = []any{map[string]any{"type": "string", "string": map[string]any{"type": "Format", "fmt": "data.%s"}}}
	r.secrets = append(r.secrets, patch(from+"name", "spec.references["+i+"].patchesFrom.name"), keyPatch)
}

var nonLabel = regexp.MustCompile(`[^a-z0-9]+`)

// secretID is a unique parameter name for a replaced value at path.
func (w *wrap) secretID(path []string) string {
	id := strings.Trim(nonLabel.ReplaceAllString(strings.ToLower(strings.Join(path, "-")), "-"), "-")
	for n, base := 1, id; w.secrets[id] != nil; n++ {
		id = base + "-" + strconv.Itoa(n)
	}
	return id
}

// patch copies a composite field to a composed one.
func patch(from, to string) map[string]any {
	return map[string]any{"type": "FromCompositeFieldPath", "fromFieldPath": from, "toFieldPath": to}
}

// choose exposes one non-sensitive choice: its schema node with today's
// value as the default, and the patch that sets it.
func (w *wrap) choose(c Choice) {
	if c.Sensitive || w.forced[c.Path] {
		return
	}
	segs, ok := w.path(c.Path)
	if !ok {
		w.notDeclared(c.Path)
		return
	}
	v, found := lookup(w.tree, segs)
	if !found {
		if !w.replaced(c.Path) {
			w.notDeclared(c.Path)
		}
		return
	}
	node := schemaFor(v)
	node["default"] = v
	if c.Tier != "" {
		node[schemax.TierKeyword] = c.Tier
	}
	w.bound(c, node, v)
	insert(w.params, segs, node)
	r, rel := w.byKey[""], segs
	if w.src.Kind == KindObjects {
		r, rel = w.byKey[segs[0]], segs[1:]
	}
	to := r.target
	if len(rel) > 0 {
		to += "." + fieldPath(rel)
	}
	r.patches = append(r.patches, patch("spec."+fieldPath(segs), to))
}

// replaced reports whether p is, holds or sits under a replaced value: it is
// already a Secret reference parameter.
func (w *wrap) replaced(p string) bool {
	for h := range w.hidden {
		if h == p || strings.HasPrefix(h, p+".") || strings.HasPrefix(p, h+".") {
			return true
		}
	}
	return false
}

// bound writes the choice's bounds and enum on node; today's value outside
// them is a finding (a default must pass its own node).
func (w *wrap) bound(c Choice, node map[string]any, v any) {
	out := false
	if c.Minimum != nil || c.Maximum != nil {
		n, isNum := v.(float64)
		out = !isNum || (c.Minimum != nil && n < *c.Minimum) || (c.Maximum != nil && n > *c.Maximum)
		if c.Minimum != nil {
			node["minimum"] = *c.Minimum
		}
		if c.Maximum != nil {
			node["maximum"] = *c.Maximum
		}
	}
	if len(c.Enum) > 0 {
		var enum []any
		b, _ := json.Marshal(c.Enum) // an enum is JSON values
		_ = json.Unmarshal(b, &enum)
		node["enum"] = enum
		out = out || !slices.ContainsFunc(enum, func(e any) bool { return reflect.DeepEqual(e, v) })
	}
	if out {
		w.findings = append(w.findings, Finding{Code: finding.CodeParameterOutOfRange, Path: c.Path,
			Message: "today's value is outside the chosen bounds or enum, so it cannot be the default"})
	}
}

// schemaFor is the type of v as a schema: an object's properties, an
// array's items when every element has one schema (objects merge their
// properties, as env entries with value or valueFrom do), and an integer for
// a whole number. A null, an empty array or a mixed array stays open, which
// OpenPaths then names.
//
// ponytail: a whole number reads integer, so a float that runs as 1.0 today
// refuses 1.5 tomorrow; widen the choice's node in the draft when it must.
func schemaFor(v any) map[string]any {
	switch x := v.(type) {
	case bool:
		return map[string]any{"type": "boolean"}
	case float64:
		if x == math.Trunc(x) {
			return map[string]any{"type": "integer"}
		}
		return map[string]any{"type": "number"}
	case string:
		return map[string]any{"type": "string"}
	case map[string]any:
		props := map[string]any{}
		for k, e := range x {
			props[k] = schemaFor(e)
		}
		return map[string]any{"type": "object", "properties": props}
	case []any:
		node := map[string]any{"type": "array"}
		if len(x) == 0 {
			return node
		}
		items := schemaFor(x[0])
		for _, e := range x[1:] {
			if !merge(items, schemaFor(e)) {
				return node
			}
		}
		node["items"] = items
		return node
	}
	return map[string]any{}
}

// merge adds the properties of the object schema b to a; any other
// difference, or one property with two schemas, does not merge.
func merge(a, b map[string]any) bool {
	if reflect.DeepEqual(a, b) {
		return true
	}
	pa, okA := a["properties"].(map[string]any)
	pb, okB := b["properties"].(map[string]any)
	if !okA || !okB {
		return false
	}
	for k, v := range pb {
		if old, set := pa[k]; set && !reflect.DeepEqual(old, v) {
			return false
		}
		pa[k] = v
	}
	return true
}

// insert puts node at segs below props, creating the objects on the way.
func insert(props map[string]any, segs []string, node map[string]any) {
	for _, s := range segs[:len(segs)-1] {
		parent, _ := props[s].(map[string]any)
		if parent == nil {
			parent = map[string]any{"type": "object", "properties": map[string]any{}}
			props[s] = parent
		}
		props = parent["properties"].(map[string]any)
	}
	props[segs[len(segs)-1]] = node
}

var plainSegment = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// fieldPath joins segments as a field path: [n] for an index, [key] for a
// key that is no plain name.
func fieldPath(segs []string) string {
	var b strings.Builder
	for _, s := range segs {
		switch {
		case strings.HasPrefix(s, "["):
			b.WriteString(s)
		case !plainSegment.MatchString(s):
			b.WriteString("[" + s + "]")
		default:
			if b.Len() > 0 {
				b.WriteByte('.')
			}
			b.WriteString(s)
		}
	}
	return b.String()
}

// helmPath joins segments as a Helm --set name, escaping dots and commas.
func helmPath(segs []string) string {
	var b strings.Builder
	for _, s := range segs {
		if !strings.HasPrefix(s, "[") && b.Len() > 0 {
			b.WriteByte('.')
		}
		b.WriteString(strings.NewReplacer(".", `\.`, ",", `\,`).Replace(s))
	}
	return b.String()
}

// kindOf is the composite kind for a name: its DNS label in PascalCase. The
// offering slug is the kind lowercased, the rule that maps the definition
// back to the offering.
func kindOf(name string) string {
	label := strings.Trim(nonLabel.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(label) > 63 {
		label = strings.TrimRight(label[:63], "-")
	}
	if label == "" {
		label = "wrapped"
	}
	var b strings.Builder
	for _, part := range strings.Split(label, "-") {
		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	kind := b.String()
	if kind[0] >= '0' && kind[0] <= '9' {
		kind = "W" + kind
	}
	return kind
}

// files renders the draft's files.
//
// ponytail: a chosen value named class or secrets is replaced by the
// parameter of that name; rename it in the draft if a release uses one.
func (w *wrap) files() map[string][]byte {
	w.params[schemax.ClassProperty] = map[string]any{"type": "string", "enum": []any{w.class}, "default": w.class,
		schemax.TierKeyword: schemax.TierContract}
	if len(w.secrets) > 0 {
		w.params[secretsProperty] = map[string]any{"type": "object", "properties": w.secrets}
	}
	schema := map[string]any{"type": "object", "properties": w.params, "required": []any{schemax.ClassProperty}}
	for _, p := range schemax.Close(schema) {
		w.findings = append(w.findings, Finding{Code: codeOfferingSchemaOpen, Path: p,
			Message: "this value has no single type, so its parameter space cannot be closed"})
	}
	schemaJSON, _ := json.MarshalIndent(schema, "", "  ") // JSON values always marshal
	files := map[string][]byte{
		pactoFile:       marshal(w.pacto()),
		schemaFile:      append(schemaJSON, '\n'),
		xrdFile:         marshal(w.xrd(schema)),
		compositionFile: marshal(w.composition()),
		docsFile:        w.docs(),
	}
	files[producersFile] = w.producers(files)
	return files
}

// producers is the draft's producers file: the kinds the draft's other
// files render, read the way the kernel inventories them, as its creates list.
// A kind no offering may create is left out, so the kernel refuses it once.
func (w *wrap) producers(files map[string][]byte) []byte {
	found, _ := producer.Inventory(files, nil) // a wrap's Release names no chart URL, so none is read
	b := producer.Binding{Adopts: true}        // a wrap adopts what already runs
	for _, f := range found {
		g := producer.GVK{Group: f.Group, Kind: f.Kind}
		if producer.Denied(g).String() == "" && !slices.Contains(b.Creates, g) {
			b.Creates = append(b.Creates, g)
		}
	}
	return marshal(b)
}

// marshal is v as YAML; plain JSON values always marshal.
func marshal(v any) []byte {
	b, _ := yaml.Marshal(v)
	return b
}

func (w *wrap) pacto() map[string]any {
	svc := map[string]any{"name": w.name, "version": "0.1.0", "offering": w.name, "summary": w.summary()}
	if w.src.Owner != "" {
		svc["owner"] = map[string]any{"team": w.src.Owner}
	}
	return map[string]any{"pactoVersion": "2.5", "service": svc,
		"configurations": []any{map[string]any{"name": "provisioning", "schema": schemaFile, "required": true}}}
}

// summary names where the wrapped workload runs, which the offering shows as
// its origin. A name that is no Kubernetes name, or too long for the
// contract's 200-character summary, is left out, and so is a namespace that
// is no Kubernetes name.
func (w *wrap) summary() string {
	what, how := "the Helm release "+w.src.Name, "as it runs today"
	if w.src.Kind == KindObjects {
		what, how = "the Kubernetes objects of "+w.src.Name, "as they run today"
	}
	switch s := fmt.Sprintf("Wrapped from %s in %s, %s", what, w.src.Namespace, how); {
	case !kubeName.MatchString(w.src.Namespace):
		return "Wrapped from a running workload, " + how
	case !kubeName.MatchString(w.src.Name) || len(s) > maxSummary:
		return fmt.Sprintf("Wrapped from a workload in %s, %s", w.src.Namespace, how)
	default:
		return s
	}
}

// maxSummary is the contract's limit on service.summary.
const maxSummary = 200

// kubeName is a Kubernetes object name (a DNS subdomain, length aside).
var kubeName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$`)

// xrd is the namespaced definition: the parameters minus the class, with no
// Pacto keyword (a CRD schema refuses them).
func (w *wrap) xrd(schema map[string]any) map[string]any {
	kind := kindOf(w.name)
	plural := strings.ToLower(kind) + "s"
	spec := crdSchema(schema).(map[string]any)
	delete(spec["properties"].(map[string]any), schemax.ClassProperty)
	delete(spec, "required")
	return map[string]any{"apiVersion": "apiextensions.crossplane.io/v2", "kind": "CompositeResourceDefinition",
		"metadata": map[string]any{"name": plural + "." + group},
		"spec": map[string]any{"scope": "Namespaced", "group": group, "names": map[string]any{"kind": kind, "plural": plural},
			"versions": []any{map[string]any{"name": version, "served": true, "referenceable": true,
				"schema": map[string]any{"openAPIV3Schema": map[string]any{"type": "object",
					"properties": map[string]any{"spec": spec}}}}}}}
}

// crdSchema copies a schema without x-pacto-tier and writeOnly, and without
// additionalProperties beside properties: a CRD refuses the two together,
// and a structural schema prunes unknown fields anyway.
func crdSchema(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			_, props := x["properties"]
			if k != schemax.TierKeyword && k != "writeOnly" && (k != "additionalProperties" || !props) {
				out[k] = crdSchema(e)
			}
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = crdSchema(e)
		}
		return out
	}
	return v
}

func (w *wrap) composition() map[string]any {
	var rs []any
	for _, r := range w.res {
		spec := r.base["spec"].(map[string]any)
		switch {
		case len(r.refs) == 0:
		case w.src.Kind == KindHelm:
			spec["forProvider"].(map[string]any)["set"] = r.refs
		default:
			spec["references"] = r.refs
		}
		rs = append(rs, map[string]any{"name": r.name, "base": r.base, "patches": slices.Concat(r.patches, phasePatches(), r.secrets)})
	}
	return map[string]any{"apiVersion": "apiextensions.crossplane.io/v1", "kind": "Composition",
		"metadata": map[string]any{"name": w.class},
		"spec": map[string]any{"compositeTypeRef": map[string]any{"apiVersion": group + "/" + version, "kind": kindOf(w.name)},
			"mode": "Pipeline",
			"pipeline": []any{map[string]any{"step": "render", "functionRef": map[string]any{"name": "function-patch-and-transform"},
				"input": map[string]any{"apiVersion": "pt.fn.crossplane.io/v1beta1", "kind": "Resources", "resources": rs}}}}}
}

func (w *wrap) docs() []byte {
	var b strings.Builder
	what := "the Helm release"
	if w.src.Kind == KindObjects {
		what = "the Kubernetes objects of"
	}
	fmt.Fprintf(&b, "# Wrapped workload %s/%s\n\nThis offering wraps %s %s/%s as it runs today. "+
		"Every rendered resource starts observe-only and is orphaned on delete, so adopting it changes nothing that runs. "+
		"It moves to managed only through a planned provision change once the render matches the running workload.\n",
		w.src.Namespace, w.src.Name, what, w.src.Namespace, w.src.Name)
	if len(w.refs) > 0 {
		fmt.Fprintf(&b, "\n## Secret references\n\nThese values are read from a Secret and never copied. "+
			"Until a consumer names another Secret, values outside an existing Secret are read from `%s-wrap-secrets`:\n\n", w.name)
		refs := slices.Clone(w.refs)
		slices.Sort(refs)
		for _, r := range refs {
			fmt.Fprintf(&b, "- `%s`\n", r)
		}
	}
	return []byte(b.String())
}
