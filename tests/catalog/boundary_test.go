package catalog

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/cmd/gencatalogpack/catalogsrc"
	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
	kit "github.com/trianalab/pacto/v5/tests/adapterkit"
)

// renderGoldens is where the boundary renders' goldens live, one directory
// per adapter, one file per fixture.
const renderGoldens = "testdata/render"

// fluxCRDs are the Flux CRDs the operator chart ships: the composed
// HelmRelease and OCIRepository objects validate against them.
var fluxCRDs = []string{
	"../../integrations/kubernetes/charts/pacto-operator/files/flux/customresourcedefinition-helmreleases.helm.toolkit.fluxcd.io.yaml",
	"../../integrations/kubernetes/charts/pacto-operator/files/flux/customresourcedefinition-ocirepositories.source.toolkit.fluxcd.io.yaml",
}

// TestStarterRenderBoundaries (Lane J a1): every Composition of the starter
// catalog renders, through the conformance kit's render leg, every class it
// serves and the boundary values of every core field and every
// consumer-owned extension (minimum, maximum, default and each enum value),
// with the core schema's defaults applied as the API server applies the
// XRD's. That is each adapter's Compositions, and each frozen Composition of
// an interface package (crossplane/<interface>), which composites from
// starter 1.0.0 keep until their next provision, rendered with the binding
// of the adapter that took it over. Each render passes the kit's
// assertions, equals its golden under testdata/render (UPDATE_GOLDEN=1
// rewrites them) and, with its input composite, passes crossplane resource
// validate against the interface's XRD and the Flux CRDs; a composed kind
// with no schema there (a third-party CRD the repository does not carry) is
// reported missing, not failed.
func TestStarterRenderBoundaries(t *testing.T) {
	crossplaneCLI(t)
	s := source(t)
	var mu sync.Mutex
	goldens := map[string]bool{}
	type leg struct {
		name, pkg      string
		iface, adapter adapterkit.Bundle
		xrd            string
	}
	var legs []leg
	byIface := map[string][]adapterkit.Bundle{}
	for _, a := range entries(s, catalogpack.KindAdapter) {
		iface := kit.Load(t, filepath.Join(tree, "interfaces", a.Interface), "", "pacto release")
		adapter := kit.Load(t, filepath.Join(tree, a.Path), "", "")
		byIface[a.Interface] = append(byIface[a.Interface], adapter)
		legs = append(legs, leg{a.Name, filepath.Join(a.Path, "crossplane"), iface, adapter, filepath.Join(tree, "interfaces", a.Interface, "crossplane", "xrd.yaml")})
	}
	for _, name := range slices.Sorted(maps.Keys(byIface)) {
		iface := kit.Load(t, filepath.Join(tree, "interfaces", name), "", "pacto release")
		files, _ := filepath.Glob(filepath.Join(tree, "crossplane", name, "composition-*.yaml"))
		for _, f := range files {
			comp := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "composition-"), ".yaml")
			legs = append(legs, leg{"frozen-" + name + "-" + comp, name, iface, frozenAdapter(t, f, comp, byIface[name]), filepath.Join(tree, "crossplane", name, "xrd.yaml")})
		}
	}
	ran := 0
	for _, l := range legs {
		t.Run(l.name, func(t *testing.T) {
			t.Parallel()
			fixtures := boundaryFixtures(t, l.iface, l.adapter)
			var outs [][]byte
			run := func(ctx context.Context, xr, comp, required []byte) ([]byte, error) {
				out, err := kitRender(ctx, t, l.pkg, xr, comp, required)
				if err == nil {
					// The XR crossplane render prints is the desired one, a
					// partial spec: the input XR stands for it.
					_, composed, _ := bytes.Cut(bytes.TrimPrefix(out, []byte("---\n")), []byte("\n---\n"))
					validateResources(t, append(append(append([]byte{}, xr...), "\n---\n"...), composed...), l.xrd)
					outs = append(outs, out)
				}
				return out, err
			}
			rep, err := adapterkit.RenderFixtures(t.Context(), l.iface, l.adapter, fixtures, run)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range rep.Refusals {
				t.Errorf("%s at %s: %s", r.Code, r.Path, r.Message)
			}
			names := make([]string, len(fixtures))
			for i, f := range fixtures {
				names[i] = f.Name
			}
			if !slices.Equal(rep.Rendered, names) {
				t.Fatalf("rendered %v, want every fixture %v", rep.Rendered, names)
			}
			mu.Lock()
			ran++
			for _, n := range rep.Rendered {
				goldens[filepath.Join(renderGoldens, l.name, n+".yaml")] = true
			}
			mu.Unlock()
			for i, n := range rep.Rendered {
				renderGolden(t, filepath.Join(renderGoldens, l.name, n+".yaml"), redactSecrets(t, outs[i]))
			}
		})
	}
	t.Cleanup(func() {
		if t.Failed() || ran != len(legs) {
			return // a filtered run renders only some
		}
		// No stale golden: each file is one fixture this test renders.
		files, _ := filepath.Glob(filepath.Join(renderGoldens, "*", "*.yaml"))
		for _, f := range files {
			if !goldens[f] {
				t.Errorf("%s is no fixture this test renders: remove it", f)
			}
		}
	})
}

// frozenAdapter is the adapter of adapters that took over the frozen
// Composition comp (the file f) of an interface package, rewritten to
// render it: its producers file maps the class comp serves (comp itself
// when an adapter serves a class of that name, else default) to comp, and
// its crossplane/ files are comp's alone. The adapter is the one serving
// that class, else the one whose directory comp names, else the first.
func frozenAdapter(t *testing.T, f, comp string, adapters []adapterkit.Bundle) adapterkit.Bundle {
	t.Helper()
	pick, class := adapters[0], producer.DefaultClass
	for _, a := range slices.Backward(adapters) {
		doc, err := producer.ParseBinding(a.Files[adapterkit.AdapterFile])
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case doc.Composition(comp) != "" && comp != producer.DefaultClass:
			pick, class = a, comp
		case class == producer.DefaultClass && strings.HasSuffix(a.Contract.Service.Name, "-"+comp):
			pick = a
		}
	}
	files := map[string][]byte{}
	for p, b := range pick.Files {
		if !strings.HasPrefix(p, "crossplane/") {
			files[p] = b
		}
	}
	raw, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	files["crossplane/composition-"+comp+".yaml"] = raw
	var binding map[string]any
	if err := yaml.Unmarshal(pick.Files[adapterkit.AdapterFile], &binding); err != nil {
		t.Fatal(err)
	}
	binding["classes"] = map[string]any{class: comp}
	files[adapterkit.AdapterFile], _ = yaml.Marshal(binding)
	return adapterkit.Bundle{Contract: pick.Contract, Files: files}
}

// kitRender is the kit's render runner for the package pkg (see pkgDir):
// crossplane render with the functions it depends on, under renderSlots,
// retrying what a later attempt clears (catalogsrc.CrossplaneCLI).
func kitRender(ctx context.Context, t *testing.T, pkg string, xr, comp, required []byte) ([]byte, error) {
	t.Helper()
	dir := t.TempDir()
	args := []string{"render", writeFile(t, dir, "xr.yaml", string(xr)), writeFile(t, dir, "composition.yaml", string(comp)),
		functions(t, dir, pkg)}
	if len(required) > 0 {
		args = append(args, "-e", writeFile(t, dir, "required.yaml", string(required)))
	}
	renderSlots <- struct{}{}
	defer func() { <-renderSlots }()
	return catalogsrc.CrossplaneCLI(ctx, args...)
}

// validateResources runs crossplane resource validate over the YAML stream
// resources against xrd and the Flux CRDs, failing t on any schema error.
func validateResources(t *testing.T, resources []byte, xrd string) {
	t.Helper()
	out, err := validate(t, resources, xrd)
	if err != nil {
		t.Errorf("crossplane resource validate: %v\n%s", err, out)
	}
}

// validate runs crossplane resource validate over resources against xrd and
// the Flux CRDs, offline, and answers its output.
func validate(t *testing.T, resources []byte, xrd string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	ext := filepath.Join(dir, "extensions")
	if err := os.MkdirAll(ext, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range append([]string{xrd}, fluxCRDs...) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, ext, filepath.Base(f), string(b))
	}
	res := writeFile(t, dir, "resources.yaml", string(resources))
	run := func() (string, error) {
		out, err := exec.CommandContext(t.Context(), "crossplane", "resource", "validate", "--cache-dir", validateCache, ext, res).CombinedOutput()
		return string(out), err
	}
	// The first validate downloads Crossplane's schemas into the shared
	// cache; parallel renders that start before it finishes would each
	// download and write the same files and read one another's halves
	// ("cannot load schemas ... cannot parse YAML manifest"). The legs wait
	// for one validate to fill the cache, then validate at once.
	validateWarm.Lock()
	if !validateWarmed {
		out, err := run()
		validateWarmed = err == nil
		validateWarm.Unlock()
		return out, err
	}
	validateWarm.Unlock()
	return run()
}

// validateWarm guards validateWarmed: whether a validate has filled
// validateCache yet.
var (
	validateWarm   sync.Mutex
	validateWarmed bool
)

// redactSecrets is the render out with each Secret's values replaced by
// "<generated>", its keys kept: a composition draws a fresh credential on
// every render.
func redactSecrets(t *testing.T, out []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	dec := yaml.NewDecoder(bytes.NewReader(out))
	for {
		var d map[string]any
		if err := dec.Decode(&d); err != nil {
			break
		}
		if d == nil {
			continue
		}
		if d["kind"] == "Secret" {
			for _, k := range []string{"data", "stringData"} {
				if m, ok := d[k].(map[string]any); ok {
					for key := range m {
						m[key] = "<generated>"
					}
				}
			}
		}
		raw, err := yaml.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		b.WriteString("---\n")
		b.Write(raw)
	}
	return b.Bytes()
}

// validateCache is the schema cache crossplane resource validate shares
// across a run: it downloads Crossplane's own schemas once.
var validateCache = filepath.Join(os.TempDir(), "pacto-catalog-validate-cache")

// renderGolden compares got with the golden at path, written instead when
// UPDATE_GOLDEN is set.
func renderGolden(t *testing.T, path string, got []byte) {
	t.Helper()
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Errorf("no golden %s (UPDATE_GOLDEN=1 writes it; the render is at %s)", path, writeActual(t, path, got))
		return
	}
	if !bytes.Equal(want, got) {
		t.Errorf("%s differs (UPDATE_GOLDEN=1 rewrites it; the render is at %s):\n%s", path, writeActual(t, path, got), got)
	}
}

// writeActual writes got, what a golden at path should hold, under
// $RENDER_ACTUAL_DIR (a temporary folder when unset) at the same path, so
// CI uploads what it rendered and a person commits it once reviewed.
func writeActual(t *testing.T, path string, got []byte) string {
	t.Helper()
	dir := os.Getenv("RENDER_ACTUAL_DIR")
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "pacto-render-actual")
	}
	out := filepath.Join(dir, "tests", "catalog", filepath.Clean(path))
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, got, 0o644); err != nil {
		t.Fatal(err)
	}
	return out
}

// field is one boundary field of a fixture: its path inside the values and
// its schema.
type field struct {
	path []string
	p    schemax.Parameter
}

// boundaryFixtures are the fixtures TestStarterRenderBoundaries renders for
// adapter: each core-only conformance fixture of a class the adapter
// serves, one per served class with none, then on the first of them
// (base) one fixture per boundary (min, max, default, enum-<i>) setting
// that boundary of every field that has it. A combined fixture the
// offering's value check refuses (two boundaries a rule ties together)
// splits into one fixture per field. Every fixture carries the core
// schema's defaults.
func boundaryFixtures(t *testing.T, iface, adapter adapterkit.Bundle) []adapterkit.Fixture {
	t.Helper()
	doc, err := producer.ParseBinding(adapter.Files[adapterkit.AdapterFile])
	if err != nil {
		t.Fatal(err)
	}
	key := adapter.Contract.Service.Implements.Adapter
	core := adapterkit.SchemaFile(iface, contract.CoreConfiguration)
	ext := adapterkit.SchemaFile(adapter, contract.ExtensionsConfiguration)
	var out []adapterkit.Fixture
	classes := map[string]bool{}
	for _, f := range adapterkit.Fixtures(iface, adapter, 0) {
		class, _ := f.Values[schemax.ClassProperty].(string)
		if !strings.HasPrefix(f.Name, "conformance/") || doc.Composition(class) == "" {
			continue
		}
		classes[class] = true
		out = append(out, adapterkit.Fixture{Name: "class-" + strings.TrimSuffix(filepath.Base(f.Name), ".yaml"), Values: f.Values})
	}
	if len(out) == 0 {
		t.Fatal("no conformance fixture of a class the adapter serves")
	}
	base := out[0].Values
	for _, c := range slices.Sorted(maps.Keys(doc.Classes)) {
		if c != producer.DefaultClass && !classes[c] {
			v := cloneMap(base)
			v[schemax.ClassProperty] = c
			out = append(out, adapterkit.Fixture{Name: "class-" + c, Values: v})
		}
	}
	var fields []field
	for _, p := range schemax.Parameters(core) {
		if p.Path != schemax.ClassProperty && !strings.HasPrefix(p.Path, schemax.ExtensionsProperty) {
			fields = append(fields, field{strings.Split(p.Path, "."), p})
		}
	}
	extProps, _ := ext["properties"].(map[string]any)
	for _, p := range schemax.Parameters(ext) {
		top, _, _ := strings.Cut(p.Path, ".")
		if owner, _ := schemax.Owner(mapOf(extProps[top])); owner == schemax.OwnerConsumer {
			fields = append(fields, field{append([]string{schemax.ExtensionsProperty, key}, strings.Split(p.Path, ".")...), p})
		}
	}
	variants := map[string][]field{}
	values := map[string]map[string]any{}
	for _, f := range fields {
		for v, val := range boundaries(f.p) {
			variants[v] = append(variants[v], f)
			if values[v] == nil {
				values[v] = map[string]any{}
			}
			values[v][strings.Join(f.path, ".")] = val
		}
	}
	accepts := func(v map[string]any) bool { return len(valueRefusals(core, ext, key, v)) == 0 }
	for _, v := range slices.Sorted(maps.Keys(variants)) {
		combined := cloneMap(base)
		for _, f := range variants[v] {
			setAt(combined, f.path, values[v][strings.Join(f.path, ".")])
		}
		if accepts(combined) {
			out = append(out, adapterkit.Fixture{Name: v, Values: combined})
			continue
		}
		for _, f := range variants[v] {
			one := cloneMap(base)
			setAt(one, f.path, values[v][strings.Join(f.path, ".")])
			name := v + "-" + strings.ToLower(strings.Join(f.path, "-"))
			if !accepts(one) {
				for k, c := range companions[strings.Join(f.path[len(f.path)-1:], "")] {
					setAt(one, append(slices.Clone(f.path[:len(f.path)-1]), strings.Split(k, ".")...), c)
				}
			}
			if r := valueRefusals(core, ext, key, one); len(r) > 0 {
				t.Errorf("%s: the boundary is refused on the base fixture: %v", name, r)
				continue
			}
			out = append(out, adapterkit.Fixture{Name: name, Values: one})
		}
	}
	for i := range out {
		out[i].Values = withDefaults(core, withFills(core, base, out[i].Values))
	}
	return out
}

// withFills is values as the planner hands them to the render: each sibling
// a set use fills (schemax.Slot.Fills) and values leave unset takes the
// base fixture's value, the stand-in for the used service's signed report.
// The request a person writes leaves it unset, so the check above sees it
// unset, while the composite always carries it. A base with no such value
// leaves it unset: the planner asks a person rather than guess.
func withFills(core, base, values map[string]any) map[string]any {
	out := cloneMap(values)
	for _, s := range schemax.Slots(core) {
		if v, _ := s.Value(out).(string); s.Kind != schemax.SlotUse || v == "" {
			continue
		}
		parent := strings.Split(s.Path, ".")
		parent = parent[:len(parent)-1]
		for sibling := range s.Fills {
			at := append(slices.Clone(parent), sibling)
			if valueAtPath(out, at) == nil && valueAtPath(base, at) != nil {
				setAt(out, at, valueAtPath(base, at))
			}
		}
	}
	return out
}

// companions are the sibling values a coded rule of an offering ties to a
// boundary value, by field name: a boundary the check refuses alone is
// rendered with them. A public route names its certificate
// (PublicRouteWithoutTLS), more than one cache replica needs persistence
// (ReplicasNeedPersistence) and an exposed UI names its route, TLS,
// hostname and login slots (UIExposedWithoutLogin). A nil companion removes
// the sibling a slot fills: an observability backend fills endpoint and a
// DNS record's gateway fills target, so a request never sets both;
// withFills writes the sibling back before the render, as the planner does.
var companions = map[string]map[string]any{
	"backend":    {"endpoint": nil},
	"gateway":    {"target": nil},
	"visibility": {"tls.certificate": "certificate"},
	"replicas":   {"persistence": true},
	"expose":     {"route": "web", "tls": "web-cert", "hostname": "web-dns", "login": "web-login"},
}

// valueRefusals are the refusals (no note) the offering's value check gives
// values: the core against the core schema, the extensions under key
// against the adapter's extensions schema.
func valueRefusals(core, ext map[string]any, key string, values map[string]any) []string {
	coreValues := cloneMap(values)
	delete(coreValues, schemax.ExtensionsProperty)
	fs := validation.BlockFindings(core, coreValues, nil, nil, nil)
	if own, ok := valueAtPath(values, []string{schemax.ExtensionsProperty, key}).(map[string]any); ok && ext != nil {
		fs = append(fs, validation.BlockFindings(ext, own, nil, nil, nil)...)
	}
	var out []string
	for _, f := range fs {
		if e, _ := refusal.Lookup(refusal.Code(f.Code)); e.Family != refusal.FamilyInfo {
			out = append(out, string(f.Code)+" "+f.Field)
		}
	}
	return out
}

// boundaries are the boundary values of p by variant: min and max for a
// bounded number or a string whose length bounds its pattern admits,
// default for a declared default, enum-<i> for each enum value (false and
// true for a boolean); a field an installation list closes keeps its value.
// ponytail: a string is only ever a run of "a"; a pattern that admits no
// such run keeps the base fixture's value, which the conformance fixtures
// choose.
func boundaries(p schemax.Parameter) map[string]any {
	out := map[string]any{}
	if p.Default != nil {
		out["default"] = p.Default
	}
	enum := p.Enum
	if p.Type == "boolean" && len(enum) == 0 {
		enum = []any{false, true}
	}
	for i, v := range enum {
		out[fmt.Sprintf("enum-%d", i)] = v
	}
	if len(enum) > 0 {
		return out
	}
	num := func(v *float64, exclusive *float64, step float64) (any, bool) {
		x := v
		if x == nil && exclusive != nil {
			e := *exclusive + step
			x = &e
		}
		if x == nil {
			return nil, false
		}
		if p.Type == "integer" {
			return int64(*x), true
		}
		return *x, true
	}
	switch p.Type {
	case "integer", "number":
		if v, ok := num(p.Minimum, p.ExclusiveMinimum, 1); ok {
			out["min"] = v
		}
		if v, ok := num(p.Maximum, p.ExclusiveMaximum, -1); ok {
			out["max"] = v
		}
	case "string":
		re, err := regexp.Compile(p.Pattern)
		if err != nil || p.Allowed != "" {
			// An installation list closes the field: the base value is
			// the one the conformance objects allow.
			return out
		}
		lo := 1
		if p.MinLength != nil && *p.MinLength > 1 {
			lo = *p.MinLength
		}
		if s := strings.Repeat("a", lo); re.MatchString(s) {
			out["min"] = s
		}
		if p.MaxLength != nil {
			if s := strings.Repeat("a", *p.MaxLength); re.MatchString(s) {
				out["max"] = s
			}
		}
	}
	return out
}

// withDefaults is values with each core field's default set where values
// leave it unset, as the API server defaults the XR from the XRD.
func withDefaults(core, values map[string]any) map[string]any {
	out := cloneMap(values)
	for _, p := range schemax.Parameters(core) {
		at := strings.Split(p.Path, ".")
		if p.Default != nil && valueAtPath(out, at) == nil {
			setAt(out, at, p.Default)
		}
	}
	return out
}

// cloneMap is a deep copy of v, a decoded YAML or JSON object.
func cloneMap(v map[string]any) map[string]any {
	out := make(map[string]any, len(v))
	for k, x := range v {
		if m, ok := x.(map[string]any); ok {
			x = cloneMap(m)
		}
		out[k] = x
	}
	return out
}

// setAt sets v at the path segs of root, making the objects on the way; a
// nil v removes the leaf.
func setAt(root map[string]any, segs []string, v any) {
	for _, s := range segs[:len(segs)-1] {
		next, ok := root[s].(map[string]any)
		if !ok {
			next = map[string]any{}
			root[s] = next
		}
		root = next
	}
	if v == nil {
		delete(root, segs[len(segs)-1])
		return
	}
	root[segs[len(segs)-1]] = v
}

// valueAtPath is the value at the path segs of m, nil when absent.
func valueAtPath(m map[string]any, segs []string) any {
	var cur any = m
	for _, s := range segs {
		o, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = o[s]
	}
	return cur
}

// mapOf is v as an object, nil when it is none.
func mapOf(v any) map[string]any { m, _ := v.(map[string]any); return m }
