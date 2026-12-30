package adapterkit

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/rand/v2"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// PlatformFile is the adapter bundle file holding the platform-owned
// extension values the render leg renders with, as an offering's binding
// would set them.
const PlatformFile = "conformance/platform.yaml"

// RequiredFile is the adapter bundle file holding the objects of the
// platform's installation its Compositions read (the resources they
// require, such as an allowed-lists ConfigMap), as a YAML stream: the render
// leg renders with them, the live leg with the real ones.
const RequiredFile = "conformance/required.yaml"

// RenderRunner renders the composite xr through the Composition comp (both
// YAML), with the required resources required (a YAML stream, empty for
// none), and answers what it renders: a YAML stream whose first document is
// the composite, as crossplane render prints it.
type RenderRunner func(ctx context.Context, xr, comp, required []byte) ([]byte, error)

// ErrRendererUnavailable marks a RenderRunner that could not render at all
// (no renderer installed, no container runtime): the render leg then did
// not run, which is never a failure of the adapter.
var ErrRendererUnavailable = errors.New("the renderer is unavailable")

// Fixture is one set of values the render leg renders and its name.
type Fixture struct {
	Name   string
	Values map[string]any
}

// RenderReport is what the render leg found: its result (ResultPassed or
// ResultFailed), the refusals, the seed the randomized fixture was drawn
// from, the hash of the platform values used and the fixtures rendered.
type RenderReport struct {
	Result   string            `json:"result"`
	Refusals []refusal.Refusal `json:"refusals,omitempty"`
	Seed     int64             `json:"seed"`
	Platform string            `json:"platform,omitempty"`
	Rendered []string          `json:"rendered,omitempty"`
}

// Render is the render leg (D15) over an adapter that ships Compositions:
// each core-only fixture of the interface (conformance/*.yaml), one fixture
// setting every consumer-owned extension and one with every core value
// drawn within its bounds from seed, each with the adapter's platform
// values (PlatformFile) and the installation objects it reads
// (RequiredFile), render through the Composition the adapter picks for its
// class (an absent class picks classes.default). A fixture of a
// class the adapter does not serve is skipped. Every render must succeed,
// compose only the kinds the adapter's creates lists, write every core
// connection key when it composes the connection Secret and write every
// required status path that echoes no input. Assertions, never goldens. A
// runner that answers ErrRendererUnavailable stops the leg with no result
// and that error.
func Render(ctx context.Context, iface, adapter Bundle, seed int64, run RenderRunner) (RenderReport, error) {
	rep, err := render(ctx, iface, adapter, func() []Fixture { return Fixtures(iface, adapter, seed) }, run)
	rep.Seed = seed
	return rep, err
}

// RenderFixtures is the render leg over fixtures instead of the leg's own
// (Fixtures), with the same platform values, required objects and
// assertions, its report carrying no seed. A fixture of a class the
// adapter does not serve is skipped, so a caller compares its Rendered
// with fixtures.
func RenderFixtures(ctx context.Context, iface, adapter Bundle, fixtures []Fixture, run RenderRunner) (RenderReport, error) {
	return render(ctx, iface, adapter, func() []Fixture { return fixtures }, run)
}

// render is the render leg over the fixtures fixtures answers, called only
// once the interface and the adapter read.
func render(ctx context.Context, iface, adapter Bundle, fixtures func() []Fixture, run RenderRunner) (RenderReport, error) {
	rep := RenderReport{Result: ResultPassed}
	refuse := func(code refusal.Code, at, msg string) {
		rep.Refusals = append(rep.Refusals, *refusal.New(code, at, msg))
		rep.Result = ResultFailed
	}
	ic, ac := iface.Contract, adapter.Contract
	if ic == nil || ic.Interface == nil || ac == nil || ac.Service.Implements == nil {
		refuse(refusal.AdapterInterfaceMismatch, "service.implements", "the render leg needs an interface and an adapter of it")
		return rep, nil
	}
	key := ac.Service.Implements.Adapter
	doc, err := producer.ParseBinding(adapter.Files[AdapterFile])
	if err != nil || doc.Target == nil {
		refuse(refusal.ContractInvalid, AdapterFile, fmt.Sprintf("the adapter's %s names no target to render: %v", AdapterFile, err))
		return rep, nil
	}
	platform, re := platformValues(adapter)
	if re != nil {
		rep.Refusals, rep.Result = append(rep.Refusals, *re), ResultFailed
		return rep, nil
	}
	rep.Platform = hashOf(platform)
	comps := compositionsOf(adapter.Files)
	for _, f := range fixtures() {
		comp := doc.Composition(stringOf(f.Values[schemax.ClassProperty]))
		if comp == "" {
			continue // a class the adapter does not serve: partial coverage, the static leg's note
		}
		values := withPlatform(f.Values, key, platform)
		spec, err := Spec(values, doc)
		var xr []byte
		if err == nil {
			xr, err = composite(*doc.Target, comp, spec, xrdDefining(*doc.Target, iface, adapter))
		}
		if err == nil {
			var out []byte
			if out, err = run(ctx, xr, comps[comp], asServed(adapter.Files[RequiredFile])); err == nil {
				rep.Rendered = append(rep.Rendered, f.Name)
				for _, r := range judgeRender(ic.Interface, doc, out) {
					refuse(r.Code, f.Name, "The file "+f.Name+" is refused: "+r.Message)
				}
				continue
			}
		}
		if errors.Is(err, ErrRendererUnavailable) {
			return RenderReport{Platform: rep.Platform}, err
		}
		code, why := renderFailure(f.Name)
		refuse(code, f.Name, "The file "+f.Name+" does not render through "+comp+" ("+why+"): "+err.Error())
	}
	return rep, nil
}

// The names of the generated fixtures.
const (
	FixtureExtensions = "all-extensions"
	FixtureRandom     = "random"
)

// renderFailure is the code and meaning of a fixture that does not render:
// a core-only fixture needs a consumer extension, the all-extensions one an
// extension value within its schema, the random one a core value within
// the core's bounds.
func renderFailure(name string) (refusal.Code, string) {
	switch name {
	case FixtureExtensions:
		return refusal.AdapterFieldTargetInvalid, "an extension value its schema allows breaks the render"
	case FixtureRandom:
		return refusal.AdapterCoreUnmapped, "a core value within the core's bounds breaks the render"
	}
	return refusal.ExtensionRequired, "the core and the platform values alone do not render, so a consumer would need an extension"
}

// Fixtures are the render leg's fixtures: the interface's core-only ones
// in path order, then FixtureExtensions (the first core-only fixture with
// every consumer-owned extension of the adapter drawn from seed) and
// FixtureRandom (every core value drawn within its bounds from seed, the
// class among those the adapter serves; a field with no value to draw keeps
// the first core-only fixture's, so the fixture stays valid).
func Fixtures(iface, adapter Bundle, seed int64) []Fixture {
	var out []Fixture
	for _, p := range slices.Sorted(maps.Keys(iface.Files)) {
		if path.Dir(p) != "conformance" || !strings.HasSuffix(p, ".yaml") {
			continue
		}
		var v map[string]any
		if yaml.Unmarshal(iface.Files[p], &v) == nil {
			if v == nil {
				v = map[string]any{}
			}
			out = append(out, Fixture{Name: p, Values: v})
		}
	}
	rng := rand.New(rand.NewPCG(uint64(seed), 0)) // #nosec G404 -- fixture values, not secrets
	base := map[string]any{}
	if len(out) > 0 {
		base = maps.Clone(out[0].Values)
	}
	if adapter.Contract != nil && adapter.Contract.Service.Implements != nil {
		ext := drawn(SchemaFile(adapter, contract.ExtensionsConfiguration), rng, func(p schemax.Parameter, root map[string]any) bool {
			return ownerAt(root, p.Path) == schemax.OwnerConsumer
		})
		base[schemax.ExtensionsProperty] = map[string]any{adapter.Contract.Service.Implements.Adapter: ext}
	}
	out = append(out, Fixture{Name: FixtureExtensions, Values: base})
	random := cloneValues(base)
	delete(random, schemax.ExtensionsProperty)
	drawInto(random, SchemaFile(iface, contract.CoreConfiguration), rng, func(p schemax.Parameter, _ map[string]any) bool {
		return p.Path != schemax.ClassProperty && !strings.HasPrefix(p.Path, schemax.ExtensionsProperty)
	})
	doc, _ := producer.ParseBinding(adapter.Files[AdapterFile])
	if served := slices.Sorted(maps.Keys(doc.Classes)); len(served) > 0 && !slices.Contains(served, producer.DefaultClass) {
		random[schemax.ClassProperty] = served[rng.IntN(len(served))]
	}
	return append(out, Fixture{Name: FixtureRandom, Values: random})
}

// cloneValues is a deep copy of v, a decoded YAML or JSON object.
func cloneValues(v map[string]any) map[string]any {
	out := make(map[string]any, len(v))
	for k, x := range v {
		if m, ok := x.(map[string]any); ok {
			x = cloneValues(m)
		}
		out[k] = x
	}
	return out
}

// drawn is a value for each leaf field of the schema doc that keep takes,
// drawn from rng within its bounds; a field with no value to draw (a
// pattern, an object or a list with no default) is left out.
// ponytail: a pattern is never sampled; a default stands in, else the field stays unset.
func drawn(doc map[string]any, rng *rand.Rand, keep func(schemax.Parameter, map[string]any) bool) map[string]any {
	return drawInto(map[string]any{}, doc, rng, keep)
}

// drawInto is drawn setting each value into out, over what out holds.
func drawInto(out, doc map[string]any, rng *rand.Rand, keep func(schemax.Parameter, map[string]any) bool) map[string]any {
	for _, p := range schemax.Parameters(doc) {
		if !keep(p, doc) {
			continue
		}
		if v, ok := draw(p, rng); ok {
			setPath(out, strings.Split(p.Path, "."), v)
		}
	}
	keepBelow(out, doc)
	dropIncomplete(out, doc)
	return out
}

// dropIncomplete removes each object of out, below its root, that lacks a
// property its schema node requires: a draw that reached only some fields
// of an object (a route's backend, whose claim and serves no draw can
// write) never leaves a value its schema refuses.
func dropIncomplete(out, node map[string]any) {
	props, _ := node["properties"].(map[string]any)
	for name, sub := range props {
		schema, _ := sub.(map[string]any)
		v, ok := out[name].(map[string]any)
		if !ok {
			continue
		}
		dropIncomplete(v, schema)
		required, _ := schema["required"].([]any)
		if slices.ContainsFunc(required, func(r any) bool { k, _ := r.(string); _, has := v[k]; return !has }) {
			delete(out, name)
		}
	}
}

// orDefault is v, else def when v is unset.
func orDefault(v, def any) any {
	if v == nil {
		return def
	}
	return v
}

// keepBelow lowers each value in out whose field names a sibling it stays
// below (schemax.BelowKeyword) to one under that sibling's value, each read
// with its default when unset, so a drawn fixture never breaks a rule the
// schema declares. A value its own minimum keeps at or above the sibling
// stays as drawn.
func keepBelow(out, doc map[string]any) {
	for _, p := range schemax.Parameters(doc) {
		segs := strings.Split(p.Path, ".")
		sibling, ok := schemax.Below(schemax.NodeAt(doc, segs))
		if !ok {
			continue
		}
		at := append(slices.Clone(segs[:len(segs)-1]), sibling)
		v, vok := num(orDefault(valueAt(out, segs), p.Default))
		limit, lok := num(orDefault(valueAt(out, at), schemax.NodeAt(doc, at)["default"]))
		if lo := bound(p.Minimum, p.ExclusiveMinimum, 0, 1); vok && lok && v >= limit && float64(lo) < limit {
			setPath(out, segs, int64(limit)-1)
		}
	}
}

// draw is a value of p within its bounds.
func draw(p schemax.Parameter, rng *rand.Rand) (any, bool) {
	if len(p.Enum) > 0 {
		return p.Enum[rng.IntN(len(p.Enum))], true
	}
	switch p.Type {
	case "integer", "number":
		lo, hi := bound(p.Minimum, p.ExclusiveMinimum, 0, 1), bound(p.Maximum, p.ExclusiveMaximum, 0, -1)
		if p.Maximum == nil && p.ExclusiveMaximum == nil {
			hi = lo + 100
		}
		if hi < lo {
			return nil, false
		}
		return lo + rng.Int64N(hi-lo+1), true
	case "boolean":
		return rng.IntN(2) == 1, true
	case "string":
		if s, ok := p.Default.(string); ok {
			return s, true
		}
		if p.Pattern != "" {
			return nil, false
		}
		s := "fixture"
		if p.MinLength != nil && len(s) < *p.MinLength {
			s += strings.Repeat("x", *p.MinLength-len(s))
		}
		if p.MaxLength != nil && len(s) > *p.MaxLength {
			s = s[:*p.MaxLength]
		}
		return s, true
	}
	return p.Default, p.Default != nil
}

// bound is the inclusive integer bound of an inclusive or exclusive
// schema bound, step toward the inside of the range; def when neither.
func bound(inclusive, exclusive *float64, def int64, step int64) int64 {
	switch {
	case inclusive != nil:
		return int64(*inclusive)
	case exclusive != nil:
		return int64(*exclusive) + step
	}
	return def
}

// ownerAt is the owner of the extension field at the dotted path p of
// doc's properties.
func ownerAt(doc map[string]any, p string) string {
	top, _, _ := strings.Cut(p, ".")
	props, _ := doc["properties"].(map[string]any)
	node, _ := props[top].(map[string]any)
	owner, _ := schemax.Owner(node)
	return owner
}

// platformValues are the adapter's platform values, refused when one names
// a field its extensions schema does not declare platform-owned.
func platformValues(adapter Bundle) (map[string]any, *refusal.Refusal) {
	raw, ok := adapter.Files[PlatformFile]
	if !ok {
		return nil, nil
	}
	var v map[string]any
	if err := yaml.Unmarshal(raw, &v); err != nil {
		return nil, refusal.New(refusal.ContractInvalid, PlatformFile, "the adapter's platform values do not parse").WithCause(err)
	}
	ext := SchemaFile(adapter, contract.ExtensionsConfiguration)
	for _, k := range slices.Sorted(maps.Keys(v)) {
		if ownerAt(ext, k) != schemax.OwnerPlatform {
			cli, mcp := refusal.OwnerNext(schemax.OwnerConsumer, "", "", k)
			return nil, refusal.New(refusal.ExtensionOwnerMismatch, PlatformFile+"."+k, "The field "+k+" is no platform-owned extension of the adapter, so no binding sets it").WithCLI(cli).WithMCP(mcp)
		}
	}
	return v, nil
}

// withPlatform is values with platform merged into its extensions under
// key.
func withPlatform(values map[string]any, key string, platform map[string]any) map[string]any {
	if len(platform) == 0 {
		return values
	}
	out := maps.Clone(values)
	exts, _ := out[schemax.ExtensionsProperty].(map[string]any)
	exts = maps.Clone(exts)
	if exts == nil {
		exts = map[string]any{}
	}
	own, _ := exts[key].(map[string]any)
	own = maps.Clone(own)
	if own == nil {
		own = map[string]any{}
	}
	maps.Copy(own, platform)
	exts[key] = own
	out[schemax.ExtensionsProperty] = exts
	return out
}

// Spec is the spec content values render as on the adapter doc's target,
// the one value-to-composite mapping the kit and the provider adapter
// share: every value but the class at its fields target (else the same
// path under spec), each extension field of an adapter key at its own
// (else spec.extensions.<key>.<field>), formatted where its entry sets a
// format. A fields entry of a nested path reaches inside an object value.
// The class picks the Composition and lands nowhere. An error when a
// target sits under a value that is no object. Values are copied.
func Spec(values map[string]any, doc producer.Binding) (map[string]any, error) {
	root := map[string]any{"spec": map[string]any{}}
	for _, k := range slices.Sorted(maps.Keys(values)) {
		if k == schemax.ClassProperty {
			continue
		}
		if err := place(root, []string{k}, values[k], doc); err != nil {
			return nil, err
		}
	}
	return root["spec"].(map[string]any), nil
}

// place sets v, the value at the source path segs, in root where doc's
// fields map lands it, descending into an object value when a fields
// entry names a path inside it.
func place(root map[string]any, segs []string, v any, doc producer.Binding) error {
	src := strings.Join(segs, ".")
	if f, ok := doc.Fields[src]; ok {
		if f.Format != "" {
			v = strings.Replace(f.Format, "{}", fmt.Sprint(v), 1)
		}
		return placeAt(root, strings.Split(f.To, "."), v)
	}
	if m, ok := v.(map[string]any); ok && slices.ContainsFunc(slices.Collect(maps.Keys(doc.Fields)), func(k string) bool {
		return strings.HasPrefix(k, src+".")
	}) {
		for _, k := range slices.Sorted(maps.Keys(m)) {
			if err := place(root, append(slices.Clone(segs), k), m[k], doc); err != nil {
				return err
			}
		}
		return nil
	}
	return placeAt(root, append([]string{"spec"}, segs...), v)
}

// placeAt sets a copy of v at segs in root, making the objects on the way;
// an error when a value that is no object sits on the way.
func placeAt(root map[string]any, segs []string, v any) error {
	for _, s := range segs[:len(segs)-1] {
		cur, set := root[s]
		next, ok := cur.(map[string]any)
		if set && !ok {
			return fmt.Errorf("the adapter maps a field to %s, under a value that is no object", strings.Join(segs, "."))
		}
		if !ok {
			next = map[string]any{}
			root[s] = next
		}
		root = next
	}
	if m, ok := v.(map[string]any); ok {
		v = cloneValues(m)
	}
	root[segs[len(segs)-1]] = v
	return nil
}

// setPath sets v at segs in root, making the objects on the way; a value
// that is no object on the way is replaced.
func setPath(root map[string]any, segs []string, v any) {
	for _, s := range segs[:len(segs)-1] {
		next, ok := root[s].(map[string]any)
		if !ok {
			next = map[string]any{}
			root[s] = next
		}
		root = next
	}
	root[segs[len(segs)-1]] = v
}

// fixtureName is the name and namespace of every composite the render leg
// renders.
const fixtureName = "fixture"

// composite is the composite of target, named fixtureName with the service
// label Pacto writes on every composite, picking the Composition comp, with
// spec. Of a Cluster XRD (xrd, nil for none read) it is cluster-scoped and
// labelled LabelNamespace fixtureName, as the adapter writes it for a
// service in the namespace fixtureName; else it sits in that namespace.
func composite(target producer.AdapterTarget, comp string, spec map[string]any, xrd map[string]any) ([]byte, error) {
	spec = maps.Clone(spec)
	spec["crossplane"] = map[string]any{"compositionRef": map[string]any{"name": comp}}
	labels := map[string]any{"pacto.trianalab.io/service": fixtureName}
	meta := map[string]any{"name": fixtureName, "labels": labels}
	if xrdShape(xrd).scope == "Cluster" {
		labels[LabelNamespace] = fixtureName
	} else {
		meta["namespace"] = fixtureName
	}
	return yaml.Marshal(map[string]any{"apiVersion": target.APIVersion, "kind": target.Kind, "metadata": meta, "spec": spec})
}

// xrdDefining is the XRD among the files of bundles that defines t, nil for
// none.
func xrdDefining(t producer.AdapterTarget, bundles ...Bundle) map[string]any {
	for _, b := range bundles {
		for _, p := range slices.Sorted(maps.Keys(b.Files)) {
			for _, d := range documents(b.Files[p]) {
				if kindOf(d) != "CompositeResourceDefinition" {
					continue
				}
				raw, _ := yaml.Marshal(d) // decoded YAML always marshals
				if x, err := ReadXRD(raw); err == nil && x.Defines(t.APIVersion, t.Kind) {
					return d
				}
			}
		}
	}
	return nil
}

// compositionsOf are the Compositions of files (under crossplane/), each
// as its own YAML document, by name.
func compositionsOf(files map[string][]byte) map[string][]byte {
	out := map[string][]byte{}
	for _, p := range slices.Sorted(maps.Keys(files)) {
		if !strings.HasPrefix(p, "crossplane/") {
			continue
		}
		for _, d := range documents(files[p]) {
			if kindOf(d) == "Composition" {
				name, _ := d["metadata"].(map[string]any)["name"].(string)
				out[name], _ = yaml.Marshal(d)
			}
		}
	}
	return out
}

// documents are the YAML documents of data that decode as objects.
func documents(data []byte) []map[string]any {
	var out []map[string]any
	dec := yaml.NewDecoder(bytes.NewReader(data))
	for {
		var d map[string]any
		if dec.Decode(&d) != nil {
			return out
		}
		if d != nil {
			out = append(out, d)
		}
	}
}

func kindOf(d map[string]any) string { s, _ := d["kind"].(string); return s }

// judgeRender is what the rendered stream out breaks: a composed kind
// outside doc's creates (ProducerResourceNotAllowed), a core connection
// key the composed connection Secret lacks or a required status path the
// composite does not write (AdapterOutputMissing).
func judgeRender(ci *contract.CanonicalInterface, doc producer.Binding, out []byte) []refusal.Refusal {
	docs := slices.DeleteFunc(documents(out), func(d map[string]any) bool {
		api, _ := d["apiVersion"].(string)
		return strings.HasPrefix(api, "render.crossplane.io/")
	})
	if len(docs) == 0 {
		return []refusal.Refusal{*refusal.New(refusal.AdapterOutputMissing, "render", "the render printed no composite")}
	}
	connection, _ := doc.WorkloadSecret(fixtureName)
	refs := composedKinds(doc, connection, docs[1:])
	refs = append(refs, connectionKeys(ci, doc, docs[1:])...)
	status := objectAt(docs[0], "status")
	for _, s := range ci.Outputs.Status {
		at := cmp.Or(doc.Outputs.Status[s.Path], s.Path)
		if s.Required && s.Echoes == "" && valueAt(status, strings.Split(at, ".")) == nil {
			refs = append(refs, *refusal.New(refusal.AdapterOutputMissing, "outputs.status", "the composite's status does not hold "+at))
		}
	}
	return refs
}

// groupOf is the API group of the object d, "" for the core group.
func groupOf(d map[string]any) string {
	api, _ := d["apiVersion"].(string)
	group, _, versioned := strings.Cut(api, "/")
	if !versioned {
		return ""
	}
	return group
}

// composedKinds refuses each composed object whose kind doc's creates does
// not list. A Secret comes only through outputs.keys, never through
// creates: one is allowed only when it is connection, the connection
// Secret doc's outputs declare for the composite
// (producer.ComposedSecretAllowed), and refused otherwise. A composed
// object is a rendered document (metadata.name) or a composite's
// resourceRef (name).
func composedKinds(doc producer.Binding, connection string, composed []map[string]any) []refusal.Refusal {
	var refs []refusal.Refusal
	for _, d := range composed {
		g := producer.GVK{Group: groupOf(d), Kind: kindOf(d)}
		if g.Group == "" && g.Kind == "Secret" {
			name := cmp.Or(stringOf(valueAt(d, []string{"metadata", "name"})), stringOf(d["name"]))
			if !producer.ComposedSecretAllowed(name, connection) {
				refs = append(refs, *refusal.New(refusal.ProducerResourceNotAllowed, "creates",
					"the render composes the Secret "+name+", which is not the connection Secret the adapter's outputs declare: "+
						refusal.Clause(producer.Denied(g).String())).
					WithCLI("compose a Secret only as the connection Secret: declare outputs.keys and outputs.secret " +
						"({name} for the composite's name) in the adapter's producers file"))
			}
			continue
		}
		if !slices.ContainsFunc(doc.Creates, func(c producer.GVK) bool { return c.Group == g.Group && (c.Kind == "" || c.Kind == g.Kind) }) {
			refs = append(refs, *refusal.New(refusal.ProducerResourceNotAllowed, "creates", "the render composes "+producer.KindName(g)+", which the adapter's creates does not list"))
		}
	}
	return refs
}

// connectionKeys refuses each core connection key (through doc's keyMap)
// the composed connection Secret lacks.
// ponytail: a Secret counts as the connection Secret when it holds any
// core key; a Secret only a controller writes at run time is the live leg's.
func connectionKeys(ci *contract.CanonicalInterface, doc producer.Binding, composed []map[string]any) []refusal.Refusal {
	want := make([]string, len(ci.Outputs.Keys))
	for i, k := range ci.Outputs.Keys {
		want[i] = cmp.Or(doc.Outputs.KeyMap[k], k)
	}
	held := map[string]bool{}
	connection := false
	for _, d := range composed {
		if groupOf(d) != "" || kindOf(d) != "Secret" {
			continue
		}
		for _, k := range slices.Concat(slices.Collect(maps.Keys(objectAt(d, "data"))), slices.Collect(maps.Keys(objectAt(d, "stringData")))) {
			held[k], connection = true, connection || slices.Contains(want, k)
		}
	}
	var refs []refusal.Refusal
	for _, k := range want {
		if connection && !held[k] {
			refs = append(refs, *refusal.New(refusal.AdapterOutputMissing, "outputs.keys", "the composed connection Secret lacks the key "+k))
		}
	}
	return refs
}

// objectAt is the object at key of d, nil when none.
func objectAt(d map[string]any, key string) map[string]any {
	m, _ := d[key].(map[string]any)
	return m
}

// valueAt is the value at segs under m, nil when none.
func valueAt(m map[string]any, segs []string) any { return schemax.ValueAt(m, segs) }

// stringOf is v when it is a string, "" otherwise.
func stringOf(v any) string { s, _ := v.(string); return s }

// hashOf is the sha256 of v's JSON, "" for no value.
func hashOf(v map[string]any) string {
	if len(v) == 0 {
		return ""
	}
	b, _ := json.Marshal(v) // map keys marshal sorted
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// SeedOf is the seed the render leg draws an adapter's fixtures from: the
// first eight bytes of its canonical digest, so a rebuild draws the same.
func SeedOf(adapterDigest string) int64 {
	h, _ := hex.DecodeString(strings.TrimPrefix(adapterDigest, "sha256:"))
	var s int64
	for i := 0; i < 8 && i < len(h); i++ {
		s = s<<8 | int64(h[i])
	}
	return s
}

// asServed is the required objects as the API server serves them: a
// Secret's stringData folded into data, base64-encoded, as a write does.
// A render reads them as served, and a required file keeps a credential
// out of the bundle's bytes in stringData (the block secret scan reads an
// encoded value as one). A stream with no stringData, or one that does not
// parse, is returned as it is, for the renderer to refuse.
func asServed(stream []byte) []byte {
	if !bytes.Contains(stream, []byte("stringData")) {
		return stream
	}
	var out bytes.Buffer
	dec := yaml.NewDecoder(bytes.NewReader(stream))
	for {
		var doc map[string]any
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return out.Bytes()
		}
		if err != nil {
			return stream
		}
		if doc == nil {
			continue
		}
		if sd, ok := doc["stringData"].(map[string]any); ok && doc["kind"] == "Secret" {
			data, _ := doc["data"].(map[string]any)
			if data == nil {
				data = map[string]any{}
			}
			for k, v := range sd {
				data[k] = base64.StdEncoding.EncodeToString([]byte(fmt.Sprint(v)))
			}
			doc["data"] = data
			delete(doc, "stringData")
		}
		b, _ := yaml.Marshal(doc) // ponytail: a decoded document always marshals
		out.WriteString("---\n")
		out.Write(b)
	}
}
