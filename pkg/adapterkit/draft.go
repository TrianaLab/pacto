package adapterkit

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// The files a brownfield adapter draft writes beside its producers file:
// the platform's XRD, annotated to implement the interface, and the
// extensions schema of every field of it the core does not cover.
const (
	DraftXRDFile        = "crossplane/xrd.yaml"
	DraftExtensionsFile = "configuration/extensions.schema.json"
)

// DraftInput is what a brownfield adapter is drafted from (D17): the
// canonical interface it implements (pinned at ImplementsRef), the
// adapter's name, version, owner and key, the platform's XRD as the
// cluster or its inferred offering holds it, the names of the
// Compositions that select it, the keys its connection Secret holds
// (nil when they were not read: then only the XRD's connectionSecretKeys
// count) and the name the Compositions give that Secret as outputs.secret
// spells it (SecretNameOf; "" when not read, which declares none).
type DraftInput struct {
	Interface                 Bundle
	ImplementsRef             string
	Name, Version, Owner, Key string
	XRD                       []byte
	Compositions              []string
	SecretKeys                []string
	SecretName                string
}

// Draft is a drafted adapter: its files, a draft a person reviews and
// publishes, and the refusals that keep it from implementing the
// interface (a core input or output with no source, a target annotated
// for another interface).
type Draft struct {
	Files    map[string][]byte
	Refusals []refusal.Refusal
}

// leaf is one typed field of the target XRD's spec: its path under spec,
// its name, its schema node and whether its parent requires it.
type leaf struct {
	path, name string
	node       map[string]any
	required   bool
}

// drafting is one draft run.
type drafting struct {
	in        DraftInput
	ci        *contract.CanonicalInterface
	core      map[string]any
	xrd       XRD
	raw       map[string]any
	target    map[string]any
	leaves    []leaf
	used      map[string]bool
	doc       producer.Binding
	ext       map[string]any
	refusals  []refusal.Refusal
	iface     string
	targetRef producer.AdapterTarget
}

// DraftAdapter drafts the adapter in.Key of in.Interface over the
// platform's XRD (D17): the target is the XRD's claim kind when it has
// one, else its composite kind; each Composition that names a core class
// serves it; each core input lands on the XRD field of its name (nested
// under spec.parameters too), a camelCase suffix of it, or, for an integer
// with a unit suffix (storageGi), the string field of its stem with a
// format ({}Gi); each core connection key the platform writes by name, or
// through outputs.keyMap from the one key holding its name; each required
// core status path the XRD reports by name or suffix. Every XRD spec field
// left is a platform-owned extension mapped to its own path, with the
// XRD's default, required when the XRD requires it with none. A person
// promotes a field to consumer-owned by hand.
func DraftAdapter(in DraftInput) Draft {
	d := &drafting{in: in, used: map[string]bool{}}
	if !d.read() {
		return Draft{Refusals: d.refusals}
	}
	d.fields()
	d.restore()
	d.extensions()
	d.outputs()
	d.classes()
	d.creates()
	return Draft{Files: d.files(), Refusals: d.refusals}
}

func (d *drafting) refuse(code refusal.Code, at, msg string) {
	d.refusals = append(d.refusals, *refusal.New(code, at, msg))
}

// read reads the interface and the XRD; false when nothing can be drafted.
func (d *drafting) read() bool {
	ic := d.in.Interface.Contract
	if ic == nil || ic.Interface == nil {
		d.refuse(refusal.AdapterInterfaceMismatch, "implements", "the bundle --implements names declares no interface block, so it is no canonical interface")
		return false
	}
	d.ci, d.iface = ic.Interface, ic.Service.Name
	d.core = SchemaFile(d.in.Interface, contract.CoreConfiguration)
	x, err := ReadXRD(d.in.XRD)
	if err == nil {
		err = yaml.Unmarshal(d.in.XRD, &d.raw)
	}
	version := x.Version()
	if err != nil || x.Spec.Group == "" || version == "" {
		d.refuse(refusal.AdapterInterfaceMismatch, "target", "the inferred offering holds no XRD that serves a version")
		return false
	}
	d.xrd = x
	if a := x.Metadata.Annotations[AnnotationImplements]; a != "" && a != d.iface {
		d.refuse(refusal.AdapterInterfaceMismatch, "target", "the XRD is annotated "+AnnotationImplements+": "+a+", not the interface "+d.iface)
		return false
	}
	d.targetRef = producer.AdapterTarget{APIVersion: x.Spec.Group + "/" + version, Kind: cmp.Or(x.Spec.ClaimNames.Kind, x.Spec.Names.Kind)}
	d.doc = producer.Binding{Target: &d.targetRef, Fields: map[string]producer.AdapterField{}, Classes: map[string]string{}}
	d.target, _ = x.Schema(version)
	spec, _ := node(d.target, []string{"spec"})
	d.leaves = leavesOf(spec, "spec", true)
	return true
}

// leavesOf is every typed field under n, a spec object at at, shallowest
// first: Crossplane's own fields, spec.restore, spec.extensions and fields
// under preserve-unknown fields are none.
func leavesOf(n map[string]any, at string, top bool) []leaf {
	props, _ := n["properties"].(map[string]any)
	required, _ := n["required"].([]any)
	var out, nested []leaf
	for _, name := range slices.Sorted(maps.Keys(props)) {
		c, _ := props[name].(map[string]any)
		switch {
		case c == nil || c["x-kubernetes-preserve-unknown-fields"] == true:
		case top && (slices.Contains(crossplaneOwned, name) || name == restoreField || name == schemax.ExtensionsProperty):
		case c["type"] == "object" && c["properties"] != nil:
			nested = append(nested, leavesOf(c, at+"."+name, false)...)
		case c["type"] != nil:
			out = append(out, leaf{path: at + "." + name, name: name, node: c, required: slices.Contains(required, any(name))})
		}
	}
	return append(out, nested...)
}

// restoreField is the spec field a governed restore writes.
const restoreField = "restore"

// fields maps each core input to its XRD field.
func (d *drafting) fields() {
	props, _ := d.core["properties"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(props)) {
		if name == schemax.ExtensionsProperty || name == schemax.ClassProperty {
			continue
		}
		cn, _ := props[name].(map[string]any)
		f, ok := d.match(name, cn)
		if !ok {
			d.refuse(refusal.AdapterCoreUnmapped, name, "the core field "+name+" lands on no field of the XRD: no field of its name, a camelCase suffix of it or, for an integer with a unit, its stem as a string")
			continue
		}
		if f.To != "spec."+name || f.Format != "" {
			d.doc.Fields[name] = f
		}
	}
}

// match finds the unused leaf the core field name, typed like cn, lands
// on: its own name, then a camelCase suffix of it, then its unit stem.
func (d *drafting) match(name string, cn map[string]any) (producer.AdapterField, bool) {
	typ := cn["type"]
	same := func(l leaf) bool { return typ == nil || l.node["type"] == typ }
	stem, unit := unitSplit(name)
	for _, rule := range []func(l leaf) (string, bool){
		func(l leaf) (string, bool) { return "", l.name == name && same(l) },
		func(l leaf) (string, bool) { return "", camelSuffix(l.name, name) && same(l) },
		func(l leaf) (string, bool) {
			return "{}" + unit, unit != "" && typ == "integer" && l.name == stem && l.node["type"] == "string"
		},
	} {
		for _, l := range d.leaves {
			if format, ok := rule(l); ok && !d.used[l.path] {
				d.used[l.path] = true
				return producer.AdapterField{To: l.path, Format: format}, true
			}
		}
	}
	return producer.AdapterField{}, false
}

// camelSuffix reports whether have ends with the camelCase word want
// (pgVersion ends with version).
func camelSuffix(have, want string) bool {
	if len(have) <= len(want) || want == "" {
		return false
	}
	w := string(unicode.ToUpper(rune(want[0]))) + want[1:]
	return strings.HasSuffix(have, w)
}

// unitSplit splits a camelCase name whose last word is a size unit
// (storageGi) into its stem and the unit.
func unitSplit(name string) (stem, unit string) {
	for _, u := range []string{"Gi", "Mi", "Ki", "Ti"} {
		if s, ok := strings.CutSuffix(name, u); ok && s != "" {
			return s, u
		}
	}
	return "", ""
}

// restore refuses an interface whose core can be restored over an XRD
// with no spec.restore for the governed restore to write.
func (d *drafting) restore() {
	if len(schemax.Restores(d.core)) == 0 {
		return
	}
	if n, _ := node(d.target, []string{"spec", restoreField}); n == nil {
		d.refuse(refusal.AdapterCoreUnmapped, restoreField, "the interface's core can be restored and the XRD declares no spec.restore for a governed restore to write")
	}
}

// extensions makes each XRD field the core does not use a platform-owned
// extension mapped to its own path.
func (d *drafting) extensions() {
	props := map[string]any{}
	var required []any
	coreProps, _ := d.core["properties"].(map[string]any)
	for _, l := range d.leaves {
		if d.used[l.path] {
			continue
		}
		name := l.name
		if _, taken := props[name]; taken || coreProps[name] != nil {
			name = camelJoin(strings.Split(strings.TrimPrefix(l.path, "spec."), "."))
		}
		props[name] = extensionNode(l.node)
		if l.required && l.node["default"] == nil {
			required = append(required, name)
		}
		d.doc.Fields[schemax.ExtensionsProperty+"."+d.in.Key+"."+name] = producer.AdapterField{To: l.path}
	}
	if len(props) == 0 {
		return
	}
	d.ext = map[string]any{"$schema": "https://json-schema.org/draft/2020-12/schema", "type": "object", "additionalProperties": false, "properties": props}
	if len(required) > 0 {
		d.ext["required"] = required
	}
}

// camelJoin joins path segments camelCase (parameters, size: parametersSize).
func camelJoin(segs []string) string {
	out := segs[0]
	for _, s := range segs[1:] {
		if s != "" {
			out += string(unicode.ToUpper(rune(s[0]))) + s[1:]
		}
	}
	return out
}

// extensionNode is the extension schema of an XRD field: its type and
// bounds, platform-owned and tunable per environment.
func extensionNode(n map[string]any) map[string]any {
	out := map[string]any{schemax.OwnerKeyword: schemax.OwnerPlatform, schemax.TierKeyword: schemax.TierTunable}
	for _, k := range []string{"type", "description", "enum", "default", "minimum", "maximum", "minLength", "maxLength", "pattern", "format", "items"} {
		if v, ok := n[k]; ok {
			out[k] = v
		}
	}
	return out
}

// outputs maps each core connection key and required status path.
func (d *drafting) outputs() {
	d.outputKeys()
	d.outputStatus()
}

// outputKeys maps each core connection key the platform writes by name,
// or through outputs.keyMap from the one key holding its name.
func (d *drafting) outputKeys() {
	keys := slices.Concat(d.in.SecretKeys, d.xrd.Spec.ConnectionSecretKeys)
	claimed := map[string]bool{}
	for _, k := range d.ci.Outputs.Keys {
		if slices.Contains(keys, k) {
			claimed[k] = true
		}
	}
	d.doc.Outputs.Keys = slices.Clone(d.ci.Outputs.Keys)
	if len(d.ci.Outputs.Keys) > 0 {
		d.doc.Outputs.Secret = d.in.SecretName
	}
	for _, k := range d.ci.Outputs.Keys {
		if claimed[k] {
			continue
		}
		var holding []string
		for _, p := range keys {
			if !claimed[p] && !slices.Contains(holding, p) && strings.Contains(strings.ToLower(p), strings.ToLower(k)) {
				holding = append(holding, p)
			}
		}
		if len(holding) != 1 {
			d.refuse(refusal.AdapterOutputMissing, "outputs.keys."+k, fmt.Sprintf("the platform's connection Secret holds no key %s and no one key naming it (it holds %v)", k, keys))
			continue
		}
		claimed[holding[0]] = true
		if d.doc.Outputs.KeyMap == nil {
			d.doc.Outputs.KeyMap = map[string]string{}
		}
		d.doc.Outputs.KeyMap[k] = holding[0]
	}
}

// outputStatus maps each core status path the XRD reports under another
// path by the name of its last segment.
func (d *drafting) outputStatus() {
	status, _ := node(d.target, []string{"status"})
	statusLeaves := leavesOf(status, "", false)
	for _, s := range d.ci.Outputs.Status {
		if n, _ := node(status, strings.Split(s.Path, ".")); n != nil {
			continue
		}
		last := path.Ext("." + s.Path)[1:]
		i := slices.IndexFunc(statusLeaves, func(l leaf) bool { return l.name == last || camelSuffix(l.name, last) })
		switch {
		case i >= 0:
			if d.doc.Outputs.Status == nil {
				d.doc.Outputs.Status = map[string]string{}
			}
			d.doc.Outputs.Status[s.Path] = strings.TrimPrefix(statusLeaves[i].path, ".")
		case s.Required:
			d.refuse(refusal.AdapterOutputMissing, "outputs.status."+s.Path, "the XRD reports no status."+s.Path+" and no status field naming it")
		}
	}
}

// classes maps each core class to the Composition naming it (pg-small
// serves small); an interface with no class maps default to the one
// Composition.
func (d *drafting) classes() {
	props, _ := d.core["properties"].(map[string]any)
	class, hasClass := props[schemax.ClassProperty].(map[string]any)
	comps := slices.Sorted(slices.Values(d.in.Compositions))
	if !hasClass {
		if len(comps) == 1 {
			d.doc.Classes[producer.DefaultClass] = comps[0]
			return
		}
		d.refuse(refusal.ClassNotOffered, "classes.default", fmt.Sprintf("the interface has no class and %d Compositions select the XRD: set classes.default to the one the adapter uses", len(comps)))
		return
	}
	for _, v := range anyList(class["enum"]) {
		c, _ := v.(string)
		for _, comp := range comps {
			if comp == c || strings.HasSuffix(comp, "-"+c) || strings.HasPrefix(comp, c+"-") || strings.Contains(comp, "-"+c+"-") {
				d.doc.Classes[c] = comp
				break
			}
		}
	}
	if len(d.doc.Classes) == 0 {
		d.refuse(refusal.ClassNotOffered, "classes", fmt.Sprintf("no Composition of the XRD (%v) names a class of the interface (%v)", comps, class["enum"]))
	}
}

// creates is every kind the interface's ceiling names by kind, but one no
// adapter may create: what the live leg holds the composed resources to.
func (d *drafting) creates() {
	for _, r := range d.ci.Creates {
		if r.Kind != "" && producer.Denied(producer.GVK{Group: r.Group, Kind: r.Kind}).String() == "" {
			d.doc.Creates = append(d.doc.Creates, producer.GVK{Group: r.Group, Kind: r.Kind})
		}
	}
}

// files writes the draft: pacto.yaml implementing the interface with its
// guarantees, the producers file, the annotated XRD and the extensions.
func (d *drafting) files() map[string][]byte {
	ic := d.in.Interface.Contract
	svc := map[string]any{"name": d.in.Name, "version": cmp.Or(d.in.Version, "0.1.0"), "owner": map[string]any{"team": d.in.Owner},
		"implements": map[string]any{"ref": d.in.ImplementsRef, "adapter": d.in.Key}}
	c := map[string]any{"pactoVersion": "2.6", "service": svc}
	if ic.State != nil {
		c["state"] = ic.State
	}
	if ic.Readiness != nil {
		c["readiness"] = ic.Readiness
	}
	files := map[string][]byte{}
	for _, cl := range readinessEvidence(ic) {
		if b, ok := d.in.Interface.Files[cl]; ok {
			files[cl] = b
		}
	}
	if d.ext != nil {
		c["configurations"] = []map[string]any{{"name": contract.ExtensionsConfiguration, "schema": DraftExtensionsFile, "required": false}}
		files[DraftExtensionsFile], _ = json.MarshalIndent(d.ext, "", "  ")
		files[DraftExtensionsFile] = append(files[DraftExtensionsFile], '\n')
	}
	files["pacto.yaml"] = yamlOf(c)
	if len(d.doc.Fields) == 0 {
		d.doc.Fields = nil
	}
	files[AdapterFile] = yamlOf(d.doc)
	files[DraftXRDFile] = annotated(d.raw, d.iface)
	return files
}

// readinessEvidence is the evidence file of each readiness claim of c.
func readinessEvidence(c *contract.Contract) []string {
	var out []string
	if c.Readiness != nil {
		for _, cl := range c.Readiness.Claims {
			if cl.Evidence != "" && !slices.Contains(out, cl.Evidence) {
				out = append(out, cl.Evidence)
			}
		}
	}
	return out
}

// annotated is the XRD raw with its implements annotation set to slug.
func annotated(raw map[string]any, slug string) []byte {
	meta, _ := raw["metadata"].(map[string]any)
	if meta == nil {
		meta = map[string]any{}
		raw["metadata"] = meta
	}
	ann, _ := meta["annotations"].(map[string]any)
	if ann == nil {
		ann = map[string]any{}
		meta["annotations"] = ann
	}
	ann[AnnotationImplements] = slug
	return yamlOf(raw)
}

func yamlOf(v any) []byte {
	out, _ := yaml.Marshal(v) //nolint:errchkjson // plain data always encodes
	return out
}

// KeyOf is the adapter key of an adapter named name: its kebab words
// joined lowerCamelCase (acme-xpostgres: acmeXpostgres), the inverse of
// catalogpack.Kebab.
func KeyOf(name string) string {
	return camelJoin(strings.Split(name, "-"))
}

// SecretNameOf is the name every connection Secret compositions compose
// gets, as outputs.secret spells it: {name} for one a patch names from the
// composite's metadata.name as is, {name} in place of the %s of a string
// Format transform; "" when none is composed or one is named otherwise,
// which leaves the draft declaring no Secret (producer.ComposedSecretAllowed
// then refuses the one composed) for the person to name.
// ponytail: patch-and-transform bases only, as SecretKeysOf.
func SecretNameOf(compositions []map[string]any) string {
	var names []string
	for _, c := range compositions {
		spec, _ := c["spec"].(map[string]any)
		for _, step := range anyList(spec["pipeline"]) {
			st, _ := step.(map[string]any)
			input, _ := st["input"].(map[string]any)
			for _, r := range anyList(input["resources"]) {
				res, _ := r.(map[string]any)
				if base, _ := res["base"].(map[string]any); base["kind"] == "Secret" {
					names = append(names, patchedName(anyList(res["patches"])))
				}
			}
		}
	}
	slices.Sort(names)
	if names = slices.Compact(names); len(names) != 1 {
		return ""
	}
	return names[0]
}

// patchedName is the name patches give their resource as outputs.secret
// spells it (nameFrom), "" unless exactly one patch writes metadata.name.
func patchedName(patches []any) string {
	var names []string
	for _, p := range patches {
		if m, _ := p.(map[string]any); m["toFieldPath"] == "metadata.name" {
			names = append(names, nameFrom(m))
		}
	}
	if len(names) != 1 {
		return ""
	}
	return names[0]
}

// nameFrom is the name the patch p writes as outputs.secret spells it:
// {name} for the composite's metadata.name as is, {name} in place of the
// %s of one string Format transform; "" for anything else.
func nameFrom(p map[string]any) string {
	typ, _ := p["type"].(string)
	ts := anyList(p["transforms"])
	if cmp.Or(typ, "FromCompositeFieldPath") != "FromCompositeFieldPath" || p["fromFieldPath"] != "metadata.name" ||
		len(ts) > 1 {
		return ""
	}
	if len(ts) == 0 {
		return producer.SecretNamePlaceholder
	}
	t, _ := ts[0].(map[string]any)
	f := stringOf(valueAt(t, []string{"string", "fmt"}))
	if t["type"] != "string" || cmp.Or(stringOf(valueAt(t, []string{"string", "type"})), "Format") != "Format" ||
		strings.Count(f, "%") != 1 || !strings.Contains(f, "%s") {
		return ""
	}
	return strings.Replace(f, "%s", producer.SecretNamePlaceholder, 1)
}

// SecretKeysOf is every key the connection Secrets compositions compose
// carry in their base data or stringData (function-patch-and-transform
// resources), sorted: the keys a platform writes, as a draft reads them.
// ponytail: patch-and-transform bases only; a Composition that writes its
// Secret from another function leaves its keys unread, and the draft
// refuses the keys it cannot find.
func SecretKeysOf(compositions []map[string]any) []string {
	var out []string
	for _, c := range compositions {
		spec, _ := c["spec"].(map[string]any)
		for _, step := range anyList(spec["pipeline"]) {
			st, _ := step.(map[string]any)
			input, _ := st["input"].(map[string]any)
			for _, r := range anyList(input["resources"]) {
				res, _ := r.(map[string]any)
				base, _ := res["base"].(map[string]any)
				if base["kind"] != "Secret" {
					continue
				}
				for _, field := range []string{"data", "stringData"} {
					m, _ := base[field].(map[string]any)
					out = append(out, slices.Collect(maps.Keys(m))...)
				}
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
