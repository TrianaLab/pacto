// Package adapterkit is the conformance kit of interface adapters: it
// proves, from two bundles alone, that an adapter implements a canonical
// interface. Static is the static leg: the interface's identity, the
// adapter's target, every core input mapped, every field target a typed
// field of the target XRD, the outputs, the creates ceiling, the classes
// it serves, the core domains it narrows, its extension rules and its
// guarantees. It is Kubernetes-free and imports no adapter: the block
// kernel, the delivery gate and the operator call it.
package adapterkit

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/schemax"
)

// AdapterFile is the bundle file of an adapter that names its target,
// classes, field map and outputs.
const AdapterFile = "producers.yaml"

// maxAdapterFileBytes is the largest adapter file ParseAdapter reads.
const maxAdapterFileBytes = 64 << 10

// Bundle is one bundle as the kit reads it: the reference it was read at
// (repository@digest, "" for a draft), its contract, its files by path
// and the signer whose signature verified ("" when none did).
type Bundle struct {
	Ref      string
	Contract *contract.Contract
	Files    map[string][]byte
	Signer   string
}

// Target is the composite kind an adapter writes.
type Target struct {
	APIVersion string `yaml:"apiVersion" json:"apiVersion"`
	Kind       string `yaml:"kind" json:"kind"`
}

// Field is where one core or extension field lands on the target: its
// path, and a string template with a single {} when the value is
// formatted. It reads from a bare path too.
type Field struct {
	To     string `yaml:"to" json:"to"`
	Format string `yaml:"format,omitempty" json:"format,omitempty"`
}

// UnmarshalYAML reads a bare path or {to, format}.
func (f *Field) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		f.To = n.Value
		return nil
	}
	type plain Field
	return n.Decode((*plain)(f))
}

// Outputs is what an adapter writes: its connection keys, the platform
// Secret key each canonical key is copied from, and the XR status path
// each core status path is read from.
type Outputs struct {
	Keys   []string          `yaml:"keys,omitempty" json:"keys,omitempty"`
	KeyMap map[string]string `yaml:"keyMap,omitempty" json:"keyMap,omitempty"`
	Status map[string]string `yaml:"status,omitempty" json:"status,omitempty"`
}

// Adapter is an adapter's producers file: its Crossplane package, the
// composite kind it writes, the Composition each class it serves picks,
// where fields land (empty is identity), the kinds it composes, its
// outputs and where its claims render.
type Adapter struct {
	Producer  string                       `yaml:"producer"`
	Target    Target                       `yaml:"target"`
	Classes   map[string]string            `yaml:"classes"`
	Fields    map[string]Field             `yaml:"fields,omitempty"`
	Creates   []contract.InterfaceResource `yaml:"creates,omitempty"`
	Outputs   Outputs                      `yaml:"outputs,omitempty"`
	RendersOn string                       `yaml:"rendersOn,omitempty"`
}

// ParseAdapter reads an adapter's producers file strictly: bounded, and an
// unknown key refused.
// ponytail: its own type until the bindings phase folds the adapter fields into producer.Binding.
func ParseAdapter(data []byte) (Adapter, error) {
	var a Adapter
	if len(data) > maxAdapterFileBytes {
		return a, fmt.Errorf("%s is %d bytes, at most %d", AdapterFile, len(data), maxAdapterFileBytes)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&a); err != nil && !errors.Is(err, io.EOF) {
		return Adapter{}, fmt.Errorf("%s: %w", AdapterFile, err)
	}
	return a, nil
}

// Identity is what makes two interfaces the same one: the slug, the major
// and the verified signer. Two interfaces of one slug from different
// signers are never the same.
type Identity struct {
	Slug   string `json:"slug"`
	Major  uint64 `json:"major"`
	Signer string `json:"signer,omitempty"`
}

// GuaranteeAttested is the status of a guarantee the static leg records:
// only the live leg verifies one, through a status echo.
const GuaranteeAttested = "attested"

// Guarantee is one guarantee of the interface the adapter honours, and
// how: attested by the static leg, verified only by the live leg through
// a status echo.
type Guarantee struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

// Note is a fact the static leg reports without refusing: an info code
// (refusal.FamilyInfo), the path and what it found.
type Note struct {
	Code    refusal.Code `json:"code"`
	Path    string       `json:"path"`
	Message string       `json:"message"`
}

// Report is what the static leg found: the refusals, the notes (a partial
// class coverage), the interface's identity and canonical core digest, the
// adapter's canonical digest, the classes it serves, the core domains it
// narrows and the guarantees it honours.
type Report struct {
	Refusals   []refusal.Refusal `json:"refusals,omitempty"`
	Notes      []Note            `json:"notes,omitempty"`
	Interface  Identity          `json:"interface"`
	Core       string            `json:"core,omitempty"`
	Adapter    string            `json:"adapter,omitempty"`
	Serves     []string          `json:"serves,omitempty"`
	Narrows    []string          `json:"narrows,omitempty"`
	Guarantees []Guarantee       `json:"guarantees,omitempty"`
}

// The spec fields Crossplane owns: no field of an adapter lands under one.
var crossplaneOwned = []string{"crossplane", "compositionRef", "compositionSelector", "compositionUpdatePolicy",
	"writeConnectionSecretToRef", "resourceRefs", "claimRef", "providerConfigRef"}

// kit is one static run: the two bundles, read.
type kit struct {
	iface, adapter Bundle
	ci             *contract.CanonicalInterface
	key            string // the adapter key
	doc            Adapter
	core, ext      map[string]any
	target         map[string]any // the target XRD's schema at the target version
	comps          map[string]composition
	r              Report
}

// Static runs the static leg over iface, a canonical interface, and
// adapter, one adapter of it, from their bundles alone. A refusal that
// stops the read (no interface, no adapter key, no target XRD) ends the
// run there.
func Static(iface, adapter Bundle) Report {
	k := &kit{iface: iface, adapter: adapter}
	if !k.read() {
		return k.r
	}
	k.mapped()
	k.fieldTargets()
	k.outputs()
	k.creates()
	k.classes()
	k.narrows()
	if k.ext != nil {
		k.r.Refusals = append(k.r.Refusals, ExtensionSchemaFindings(k.ext, k.core)...)
	}
	k.guarantees()
	return k.r
}

func (k *kit) refuse(code refusal.Code, at, msg string) {
	k.r.Refusals = append(k.r.Refusals, *refusal.New(code, at, msg))
}

// read reads both bundles and judges the interface's identity and the
// adapter's target; false when the rest cannot run.
func (k *kit) read() bool {
	ic, ac := k.iface.Contract, k.adapter.Contract
	if ic == nil || ic.Interface == nil {
		k.refuse(refusal.AdapterInterfaceMismatch, "interface", "the bundle the adapter is checked against declares no interface block, so it is no canonical interface")
		return false
	}
	if ac == nil || ac.Service.Implements == nil || ac.Service.Implements.Adapter == "" {
		k.refuse(refusal.AdapterInterfaceMismatch, "service.implements", "the adapter declares no service.implements with an adapter key")
		return false
	}
	k.ci, k.key = ic.Interface, ac.Service.Implements.Adapter
	k.r.Interface = Identity{Slug: ic.Service.Name, Signer: k.iface.Signer}
	if v, err := semver.StrictNewVersion(ic.Service.Version); err == nil {
		k.r.Interface.Major = v.Major()
	}
	k.identity(ac.Service.Implements.Ref)
	k.core = schemaFile(k.iface, contract.CoreConfiguration)
	k.ext = schemaFile(k.adapter, contract.ExtensionsConfiguration)
	k.r.Core, k.r.Adapter = CoreDigest(k.iface), CanonicalDigest(k.adapter.Files)
	raw, ok := k.adapter.Files[AdapterFile]
	if !ok {
		k.refuse(refusal.AdapterCoreUnmapped, AdapterFile, "the adapter holds no "+AdapterFile+", so it maps nothing of the core")
		return false
	}
	doc, err := ParseAdapter(raw)
	if err != nil {
		k.refuse(refusal.ContractInvalid, AdapterFile, err.Error())
		return false
	}
	k.doc = doc
	return k.targetXRD()
}

// identity refuses an implements ref that names another interface than
// the bundle checked against: another slug, or another digest.
func (k *kit) identity(ref string) {
	repo, _, digest := contract.SplitOCIRef(contract.TrimOCIScheme(ref))
	_, _, have := contract.SplitOCIRef(k.iface.Ref)
	switch {
	case path.Base(repo) != k.r.Interface.Slug:
		k.refuse(refusal.AdapterInterfaceMismatch, "service.implements.ref", "the adapter implements "+repo+", not the interface "+k.r.Interface.Slug)
	case digest != "" && have != "" && digest != have:
		k.refuse(refusal.AdapterInterfaceMismatch, "service.implements.ref", "the adapter implements "+k.r.Interface.Slug+"@"+digest+", not the revision "+have+" it is checked against")
	}
}

// targetXRD finds the XRD of the adapter's target: the interface's own
// embedded XRD, or one the adapter bundle carries annotated to implement
// the interface.
func (k *kit) targetXRD() bool {
	t := k.doc.Target
	_, version, _ := strings.Cut(t.APIVersion, "/")
	var xrds []XRD
	if t.APIVersion == k.ci.APIVersion && t.Kind == k.ci.Kind {
		if x, err := ReadXRD(k.iface.Files[k.ci.XRD]); err == nil {
			xrds = []XRD{x}
		}
	} else {
		all, _ := crossplaneObjects(k.adapter.Files)
		xrds = slices.DeleteFunc(all, func(x XRD) bool { return x.Metadata.Annotations[AnnotationImplements] != k.r.Interface.Slug })
	}
	_, k.comps = crossplaneObjects(k.adapter.Files)
	for _, x := range xrds {
		if x.Defines(t.APIVersion, t.Kind) {
			k.target, _ = x.Schema(version)
			return true
		}
	}
	k.refuse(refusal.AdapterInterfaceMismatch, "target", fmt.Sprintf("the target %s %s is neither the interface's XRD nor an XRD the adapter carries annotated %s: %s", t.APIVersion, t.Kind, AnnotationImplements, k.r.Interface.Slug))
	return false
}

// coreFields are the core's input fields, extensions and class aside (the
// class picks the Composition).
func (k *kit) coreFields() []string {
	props, _ := k.core["properties"].(map[string]any)
	return slices.DeleteFunc(slices.Sorted(maps.Keys(props)), func(n string) bool {
		return n == schemax.ExtensionsProperty || n == schemax.ClassProperty
	})
}

// to is where the field src lands on the target: its fields entry, or
// spec.<field> (spec.extensions.<key>.<field> for an extension).
func (k *kit) to(src string) Field {
	if f, ok := k.doc.Fields[src]; ok {
		return f
	}
	return Field{To: "spec." + src}
}

// mapped refuses each core input that lands on no declared spec field.
func (k *kit) mapped() {
	for _, name := range k.coreFields() {
		f := k.to(name)
		if n, _ := node(k.target, strings.Split(f.To, ".")); n == nil {
			k.refuse(refusal.AdapterCoreUnmapped, name, "the core field "+name+" lands on "+f.To+", which the target XRD does not declare")
		}
	}
}

// fieldTargets refuses a fields entry whose source is no core or own
// extension field, and a target that is not a declared, typed spec field,
// sits under a Crossplane-owned field or, for a core field, under
// preserve-unknown fields, receives two sources, has another type than
// its source, or takes a format into a non-string field.
func (k *kit) fieldTargets() {
	seen := map[string]string{}
	for _, src := range slices.Sorted(maps.Keys(k.doc.Fields)) {
		f := k.doc.Fields[src]
		if why := k.fieldProblem(src, f, seen); why != "" {
			k.refuse(refusal.AdapterFieldTargetInvalid, "fields."+src, "the adapter's field "+src+" "+why)
		}
		seen[f.To] = src
	}
	k.extensionsLand()
}

// source is the schema node of the fields source src, a core field or
// extensions.<key>.<field> of the adapter's own extensions; nil when it is
// neither.
func (k *kit) source(src string) (n map[string]any, isExt bool) {
	if ext, ok := strings.CutPrefix(src, schemax.ExtensionsProperty+"."+k.key+"."); ok {
		props, _ := k.ext["properties"].(map[string]any)
		n, _ = props[ext].(map[string]any)
		return n, true
	}
	props, _ := k.core["properties"].(map[string]any)
	if src != schemax.ExtensionsProperty {
		n, _ = props[src].(map[string]any)
	}
	return n, false
}

// fieldProblem is why the fields entry src, landing as f, is invalid; ""
// when it is not. seen are the targets mapped so far, by target.
func (k *kit) fieldProblem(src string, f Field, seen map[string]string) string {
	srcNode, isExt := k.source(src)
	if srcNode == nil {
		return "maps " + src + ", which is neither a core field nor a field of the adapter's own extensions"
	}
	segs := strings.Split(f.To, ".")
	switch {
	case len(segs) < 2 || segs[0] != "spec":
		return "lands on " + f.To + ", outside spec"
	case slices.Contains(crossplaneOwned, segs[1]):
		return "lands on " + f.To + ", under spec." + segs[1] + ", which Crossplane owns"
	case seen[f.To] != "":
		return "lands on " + f.To + ", which " + seen[f.To] + " already maps to"
	}
	n, preserved := node(k.target, segs)
	return targetProblem(f, n, srcNode, preserved, isExt)
}

// targetProblem is why the target node n of f is invalid for a source
// typed like src: undeclared, under preserve-unknown fields (an extension
// may sit there), untyped, or what typeProblem refuses.
func targetProblem(f Field, n, src map[string]any, preserved, isExt bool) string {
	switch {
	case n == nil && (!isExt || !preserved):
		return "lands on " + f.To + ", which the target XRD does not declare"
	case preserved && !isExt:
		return "lands on " + f.To + ", under preserve-unknown fields, where the API server checks nothing"
	case n != nil && n["type"] == nil && !preserved:
		return "lands on " + f.To + ", which has no type"
	}
	return typeProblem(f, n, src)
}

// typeProblem is why the target node n of f does not take its source's
// value: a format that is not one string with a single {} into a string
// field, or, unformatted, another type than src's.
func typeProblem(f Field, n, src map[string]any) string {
	switch {
	case f.Format != "" && (strings.Count(f.Format, "{}") != 1 || n == nil || n["type"] != "string"):
		return "formats into " + f.To + ": a format is one string with a single {} into a string field"
	case f.Format == "" && n != nil && src["type"] != nil && n["type"] != nil && src["type"] != n["type"]:
		return fmt.Sprintf("lands on %s, typed %v, from a field typed %v", f.To, n["type"], src["type"])
	}
	return ""
}

// extensionsLand refuses an adapter with extensions none of whose fields
// it maps, when the target XRD declares no spec.extensions for them.
func (k *kit) extensionsLand() {
	props, _ := k.ext["properties"].(map[string]any)
	mapsOne := slices.ContainsFunc(slices.Collect(maps.Keys(k.doc.Fields)), func(s string) bool {
		return strings.HasPrefix(s, schemax.ExtensionsProperty+".")
	})
	if n, _ := node(k.target, []string{"spec", schemax.ExtensionsProperty}); len(props) > 0 && !mapsOne && n == nil {
		k.refuse(refusal.AdapterFieldTargetInvalid, "fields", "the adapter's extensions land on spec.extensions."+k.key+", which the target XRD does not declare")
	}
}

// outputs refuses a core connection key the adapter does not write, a
// required core status path the target XRD does not report, an extra key
// without the adapter's prefix and a keyMap entry for no core key.
func (k *kit) outputs() {
	var paths []string
	for _, s := range k.ci.Outputs.Status {
		if s.Required {
			paths = append(paths, cmp.Or(k.doc.Outputs.Status[s.Path], s.Path))
		}
	}
	status, _ := node(k.target, []string{"status"})
	for _, m := range MissingOutputs(status, k.doc.Outputs.Keys, paths, k.ci.Outputs.Keys, "") {
		k.refuse(refusal.AdapterOutputMissing, "outputs", "the adapter does not write the interface's "+m)
	}
	for _, key := range k.doc.Outputs.Keys {
		if !slices.Contains(k.ci.Outputs.Keys, key) && !strings.HasPrefix(key, k.key+".") {
			k.refuse(refusal.AdapterOutputUndeclared, "outputs.keys", "the adapter's own key "+key+" carries no "+k.key+". prefix")
		}
	}
	for _, key := range slices.Sorted(maps.Keys(k.doc.Outputs.KeyMap)) {
		if !slices.Contains(k.ci.Outputs.Keys, key) {
			k.refuse(refusal.AdapterOutputUndeclared, "outputs.keyMap."+key, "outputs.keyMap maps "+key+", which is no connection key of the interface")
		}
	}
}

// creates refuses each kind the adapter composes outside the interface's
// ceiling.
func (k *kit) creates() {
	for i, c := range k.doc.Creates {
		if !slices.ContainsFunc(k.ci.Creates, func(r contract.InterfaceResource) bool {
			return r.Group == c.Group && (r.Kind == "" || r.Kind == c.Kind)
		}) {
			k.refuse(refusal.ProducerResourceNotAllowed, fmt.Sprintf("creates[%d]", i), "the adapter composes "+c.Group+"/"+c.Kind+", outside the creates ceiling of the interface")
		}
	}
}

// classes records the classes the adapter serves and refuses one the core
// does not declare, a class-less adapter with no default, and a class that
// picks no Composition of the target the bundle carries. Serving some of
// the core's classes is allowed and noted.
func (k *kit) classes() {
	props, _ := k.core["properties"].(map[string]any)
	class, hasClass := props[schemax.ClassProperty].(map[string]any)
	enum, _ := class["enum"].([]any)
	if len(k.doc.Classes) == 0 {
		k.refuse(refusal.ClassNotOffered, "classes", "the adapter serves no class: map each class it serves (default for an interface with no class) to a Composition")
		return
	}
	for _, c := range slices.Sorted(maps.Keys(k.doc.Classes)) {
		if why := k.classProblem(c, hasClass, enum); why != "" {
			k.refuse(refusal.ClassNotOffered, "classes."+c, why)
			continue
		}
		k.r.Serves = append(k.r.Serves, c)
	}
	if !hasClass && len(k.r.Serves) == 0 {
		k.refuse(refusal.ClassNotOffered, "classes.default", "the interface has no class, so the adapter maps default to its Composition")
	}
	k.partial(enum)
}

// classProblem is why the adapter may not serve class c of an interface
// that has a class (hasClass) of enum; "" when it may.
func (k *kit) classProblem(c string, hasClass bool, enum []any) string {
	comp, carried := k.comps[k.doc.Classes[c]]
	switch {
	case !hasClass && c != "default":
		return "the interface has no class, so the adapter maps only default"
	case hasClass && len(enum) > 0 && !slices.Contains(enum, any(c)):
		return "the interface's classes do not include " + c
	case len(k.comps) > 0 && (!carried || comp.Spec.CompositeTypeRef.APIVersion != k.doc.Target.APIVersion || comp.Spec.CompositeTypeRef.Kind != k.doc.Target.Kind):
		return "class " + c + " picks " + k.doc.Classes[c] + ", which is no Composition of the target the adapter carries"
	}
	return ""
}

// partial notes the classes of enum an adapter that serves some leaves
// out.
func (k *kit) partial(enum []any) {
	var left []string
	for _, v := range enum {
		if s, _ := v.(string); !slices.Contains(k.r.Serves, s) {
			left = append(left, s)
		}
	}
	if len(left) > 0 && len(k.r.Serves) > 0 {
		k.r.Notes = append(k.r.Notes, Note{Code: refusal.AdapterPartialCoverage, Path: "classes",
			Message: "the adapter serves " + strings.Join(k.r.Serves, ", ") + " and leaves out " + strings.Join(left, ", ")})
	}
}

// narrows records each core domain the target serves only in part: an
// enum it keeps some values of, a minimum it raises or a maximum it
// lowers. Formatted fields are not compared: their domain is a string.
// ponytail: enum, minimum and maximum only; compare pattern and lengths if an adapter narrows them.
func (k *kit) narrows() {
	props, _ := k.core["properties"].(map[string]any)
	for _, name := range k.coreFields() {
		f := k.to(name)
		want, _ := props[name].(map[string]any)
		got, _ := node(k.target, strings.Split(f.To, "."))
		if got == nil || f.Format != "" {
			continue
		}
		if we, ge := anyList(want["enum"]), anyList(got["enum"]); len(we) > 0 && len(ge) > 0 {
			kept := slices.DeleteFunc(slices.Clone(we), func(v any) bool { return !slices.Contains(ge, v) })
			if len(kept) < len(we) {
				k.r.Narrows = append(k.r.Narrows, fmt.Sprintf("%s: enum %v of %v", name, kept, we))
			}
		}
		if g, ok := num(got["minimum"]); ok {
			if w, wok := num(want["minimum"]); !wok || g > w {
				k.r.Narrows = append(k.r.Narrows, fmt.Sprintf("%s: minimum %v", name, g))
			}
		}
		if g, ok := num(got["maximum"]); ok {
			if w, wok := num(want["maximum"]); !wok || g < w {
				k.r.Narrows = append(k.r.Narrows, fmt.Sprintf("%s: maximum %v", name, g))
			}
		}
	}
}

// guarantees compares the adapter's guarantees with the interface's, field
// by field, refusing a weaker one (ProviderCannotSatisfy), and records
// each one the adapter honours as attested: only the live leg verifies.
func (k *kit) guarantees() {
	ic, ac := k.iface.Contract, k.adapter.Contract
	if ic.State != nil {
		k.weakerOr("state", stateProblem(ic.State, ac.State))
	}
	if ic.Readiness != nil {
		for _, c := range ic.Readiness.Claims {
			why := "readiness lacks the claim " + c.ID
			if ac.Readiness != nil && slices.ContainsFunc(ac.Readiness.Claims, func(a contract.ReadinessClaim) bool { return a.ID == c.ID }) {
				why = ""
			}
			k.weakerOr("readiness."+c.ID, why)
		}
	}
	for _, i := range ic.Interfaces {
		if i.Guarantees == nil {
			continue
		}
		dep := contract.Dependency{Requires: []contract.Requirement{{Interface: i.Name, Guarantees: *i.Guarantees}}}
		why := ""
		if unmet := contract.Unmet(k.r.Interface.Slug, dep, ac); len(unmet) > 0 {
			why = "interface " + i.Name + " (" + unmet[0].String() + ")"
		}
		k.weakerOr("interfaces."+i.Name, why)
	}
	for _, r := range schemax.Restores(k.core) {
		k.weakerOr("restore."+r, "") // the core carries it: every adapter honours it, verified by the live leg's echo
	}
}

// weakerOr refuses the guarantee name as weaker for why, or records it
// honoured (attested) when why is "".
func (k *kit) weakerOr(name, why string) {
	if why != "" {
		k.refuse(refusal.ProviderCannotSatisfy, name, "the adapter's "+why+", which is weaker than the interface's")
		return
	}
	k.r.Guarantees = append(k.r.Guarantees, Guarantee{Name: name, Status: GuaranteeAttested})
}

// stateProblem is how the adapter's state as is weaker than the
// interface's is; "" when it is not.
func stateProblem(is, as *contract.State) string {
	switch {
	case as == nil:
		return "state is none"
	case as.Type != is.Type:
		return "state type is " + as.Type
	case is.Persistence.Durability == contract.DurabilityPersistent && as.Persistence.Durability != contract.DurabilityPersistent:
		return "durability is " + as.Persistence.Durability
	case is.Persistence.Scope != "" && as.Persistence.Scope != is.Persistence.Scope:
		return "persistence scope is " + as.Persistence.Scope
	case slices.Index(criticality, as.DataCriticality) < slices.Index(criticality, is.DataCriticality):
		return "dataCriticality is " + as.DataCriticality
	}
	return ""
}

// criticality orders state.dataCriticality.
var criticality = []string{"", contract.DataCriticalityLow, contract.DataCriticalityMedium, contract.DataCriticalityHigh}

// schemaFile is the JSON schema of b's configuration named name, nil when
// it is absent or does not read.
func schemaFile(b Bundle, name string) map[string]any {
	for _, cfg := range b.Contract.Configurations {
		if cfg.Name == name && cfg.Schema != "" {
			var doc map[string]any
			_ = json.Unmarshal(b.Files[path.Clean(cfg.Schema)], &doc)
			return doc
		}
	}
	return nil
}

func anyList(v any) []any {
	l, _ := v.([]any)
	return l
}

func num(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	}
	return 0, false
}
