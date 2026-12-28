package catalog

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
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

// refusalCase is one set of values an offering's value check must refuse
// with code at field; xrd marks a value the interface's XRD must refuse
// too, so the API server never admits what the check refuses.
type refusalCase struct {
	name   string
	values map[string]any
	perEnv map[string]map[string]any
	refs   validation.ConfigRefs
	code   refusal.Code
	field  string
	xrd    bool
}

// allowedCodes is the code a value outside each installation list is
// refused with.
var allowedCodes = map[string]refusal.Code{
	schemax.AllowedDomains: refusal.HostNotAllowed, schemax.AllowedIssuers: refusal.IssuerNotAllowed,
	schemax.AllowedIdentityProviders: refusal.IdentityProviderNotAllowed, schemax.AllowedModels: refusal.ClassNotOffered,
	schemax.AllowedStorageLocations: refusal.StorageLocationNotAllowed,
}

// codedTriggers are values that break each coded rule (x-pacto-refusal) of
// an offering's core, by offering and code, on the conformance fixture.
var codedTriggers = map[string]map[refusal.Code]map[string]any{
	"cache":      {refusal.ReplicasNeedPersistence: {"replicas": 3, "persistence": false}},
	"http-route": {refusal.PublicRouteWithoutTLS: {"visibility": "public"}},
	"grpc-route": {refusal.PublicRouteWithoutTLS: {"visibility": "public"}},
	"gateway":    {refusal.PublicGatewayWithoutTLS: {"class": "public"}},
	"pacto":      {refusal.UIExposedWithoutLogin: {"ui": map[string]any{"expose": true, "route": "web", "tls": "web-cert", "hostname": "web-dns"}}},
	"lgtm":       {refusal.UIExposedWithoutLogin: {"ui": map[string]any{"expose": true, "route": "web", "tls": "web-cert", "hostname": "web-dns"}}},
}

// TestStarterOfferingRefusals (Lane J a2): for every starter offering, the
// value check raises every refusal code its parameter schema can raise,
// each once on the interface's conformance fixture, at the field it names:
// a field it does not declare (ParameterNotDeclared), a value past each
// minimum, maximum, maxLength, pattern, enum or type (ParameterOutOfRange,
// ClassNotOffered for the class), each required field left out
// (ParameterRequired), a literal for a sensitive field or under a key that
// reads sensitive (ParameterSensitive), a contract-tier field set per environment
// (TierNotTunable), a value outside each installation list, a dependency
// slot naming no configuration of the offering it needs
// (ParameterOutOfRange), a field not below the one it names
// (ParameterNotBelow) and each coded rule. Every schema-declared code is
// triggered, and each refused value the XRD can judge is refused by the
// interface's XRD too (crossplane resource validate).
func TestStarterOfferingRefusals(t *testing.T) {
	crossplaneCLI(t)
	s := source(t)
	for _, e := range entries(s, catalogpack.KindOffering) {
		t.Run(e.Name, func(t *testing.T) {
			t.Parallel()
			doc := offeringSchema(t, e)
			base := conformanceBase(t, e.Name)
			lists := listsFor(doc, base)
			if r := refusalsOf(validation.BlockFindings(doc, base, nil, nil, lists)); len(r) > 0 {
				t.Fatalf("the conformance fixture is refused: %v", r)
			}
			cases := schemaCases(t, e.Name, doc, base)
			declared := declaredCodes(doc)
			raised := map[refusal.Code]bool{}
			for _, c := range cases {
				got := validation.BlockFindings(doc, c.values, c.perEnv, c.refs, lists)
				if !slices.ContainsFunc(got, func(f validation.OfferingValueRefusal) bool {
					return string(f.Code) == string(c.code) && f.Field == c.field
				}) {
					t.Errorf("%s: want %s at %s, got %v", c.name, c.code, c.field, refusalsOf(got))
				}
				raised[c.code] = true
			}
			for _, code := range slices.Sorted(maps.Keys(declared)) {
				if !raised[code] {
					t.Errorf("the schema declares %s and no case raises it", code)
				}
			}
			t.Logf("raises %v", slices.Sorted(maps.Keys(raised)))
			xrdRefuses(t, filepath.Join(tree, "interfaces", e.Name, "crossplane", "xrd.yaml"), cases)
		})
	}
}

// conformanceBase is the first conformance fixture of interface name.
func conformanceBase(t *testing.T, name string) map[string]any {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(tree, "interfaces", name, "conformance", "*.yaml"))
	if len(files) == 0 {
		t.Fatalf("interface %s has no conformance fixture", name)
	}
	return yamlDoc(t, files[0])
}

// listsFor are installation lists that allow each value base sets on a
// field an installation list closes, and nothing else.
func listsFor(doc, base map[string]any) *validation.AllowedLists {
	l := &validation.AllowedLists{Domains: []string{}, Issuers: []string{}, IdentityProviders: []string{}, Models: []string{}, StorageLocations: []string{}}
	for _, p := range schemax.Parameters(doc) {
		v, ok := valueAtPath(base, strings.Split(p.Path, ".")).(string)
		if !ok {
			continue
		}
		switch p.Allowed {
		case schemax.AllowedDomains:
			l.Domains = append(l.Domains, v)
		case schemax.AllowedIssuers:
			l.Issuers = append(l.Issuers, v)
		case schemax.AllowedIdentityProviders:
			l.IdentityProviders = append(l.IdentityProviders, v)
		case schemax.AllowedModels:
			l.Models = append(l.Models, v)
		case schemax.AllowedStorageLocations:
			l.StorageLocations = append(l.StorageLocations, v)
		}
	}
	return l
}

// schemaCases are the refusal cases of the offering name's schema doc on
// base.
func schemaCases(t *testing.T, name string, doc, base map[string]any) []refusalCase {
	t.Helper()
	with := func(path []string, v any) map[string]any {
		out := cloneMap(base)
		setAt(out, path, v)
		return out
	}
	cases := []refusalCase{{name: "undeclared", values: with([]string{"zzUndeclared"}, 1), code: refusal.ParameterNotDeclared, field: "values.zzUndeclared", xrd: true},
		// A literal under a key that reads sensitive is refused as one,
		// declared or not: an inline credential never reaches the check.
		{name: "sensitive literal", values: with([]string{"adminPassword"}, "s3cr3t"), code: refusal.ParameterSensitive, field: "values.adminPassword"}}
	add := func(name string, values map[string]any, code refusal.Code, field string, xrd bool) {
		cases = append(cases, refusalCase{name: name, values: values, code: code, field: field, xrd: xrd})
	}
	for _, p := range schemax.Parameters(doc) {
		if strings.HasPrefix(p.Path, schemax.ExtensionsProperty) {
			continue
		}
		at := strings.Split(p.Path, ".")
		field := "values." + p.Path
		node := schemax.NodeAt(doc, at)
		class := p.Path == schemax.ClassProperty
		switch {
		case len(p.Enum) > 0 && class:
			add(p.Path+" not offered", with(at, "zz-not-offered"), refusal.ClassNotOffered, field, false)
		case len(p.Enum) > 0:
			add(p.Path+" not in enum", with(at, "zz-not-offered"), refusal.ParameterOutOfRange, field, true)
		}
		if p.Minimum != nil {
			add(p.Path+" below minimum", with(at, *p.Minimum-1), refusal.ParameterOutOfRange, field, true)
		}
		if p.Maximum != nil {
			add(p.Path+" above maximum", with(at, *p.Maximum+1), refusal.ParameterOutOfRange, field, true)
		}
		switch p.Type {
		case "integer", "number", "boolean":
			add(p.Path+" wrong type", with(at, "zz"), refusal.ParameterOutOfRange, field, true)
		case "string":
			if p.MaxLength != nil && p.Allowed == "" {
				add(p.Path+" too long", with(at, strings.Repeat("a", *p.MaxLength+1)), refusal.ParameterOutOfRange, field, true)
			}
			if re, err := regexp.Compile(p.Pattern); err == nil && p.Pattern != "" && !re.MatchString("ZZ NOT VALID!") {
				add(p.Path+" breaks pattern", with(at, "ZZ NOT VALID!"), refusal.ParameterOutOfRange, field, !class)
			}
		}
		if p.Required && len(at) == 1 && !class && p.Default == nil { // a values check fills in a default, as the XRD does
			v := cloneMap(base)
			delete(v, p.Path)
			add(p.Path+" left out", v, refusal.ParameterRequired, field, true)
		}
		if p.Sensitive {
			add(p.Path+" literal", with(at, "s3cr3t"), refusal.ParameterSensitive, field, false)
		}
		if tier, _ := schemax.TierAt(doc, at); tier != schemax.TierTunable {
			if v := cmpOr(valueAtPath(base, at), p.Default, firstOf(p.Enum)); v != nil {
				cases = append(cases, refusalCase{name: p.Path + " per environment", values: base,
					perEnv: map[string]map[string]any{"staging": with(at, v)}, code: refusal.TierNotTunable, field: "environments[staging]." + field})
			}
		}
		if code, ok := allowedCodes[p.Allowed]; ok {
			v := "zz.elsewhere.example"
			if p.Allowed != schemax.AllowedDomains {
				v = "zz-elsewhere"
			}
			add(p.Path+" outside "+p.Allowed, with(at, v), code, field, false)
		}
		if slug, _ := node[schemax.DependencyKeyword].(string); slug != "" {
			cases = append(cases, refusalCase{name: p.Path + " names no " + slug, values: with(at, "zz-missing"),
				refs: validation.ConfigRefs{}, code: refusal.ParameterOutOfRange, field: field})
		}
		if sibling, ok := schemax.Below(node); ok {
			// Both at the same value within this field's bounds.
			v, _ := cmpOr(p.Default, p.Maximum).(float64)
			if p.Maximum != nil {
				v = *p.Maximum
			}
			pair := with(at, v)
			setAt(pair, append(slices.Clone(at[:len(at)-1]), sibling), v)
			add(p.Path+" not below "+sibling, pair, refusal.ParameterNotBelow, field, false)
		}
	}
	for code, trigger := range codedTriggers[name] {
		v := cloneMap(base)
		maps.Copy(v, trigger)
		r := validation.BlockFindings(doc, v, nil, nil, nil)
		field := ""
		for _, f := range r {
			if string(f.Code) == string(code) {
				field = f.Field
			}
		}
		if field == "" {
			t.Errorf("the %s trigger raises %v", code, refusalsOf(r))
			continue
		}
		add("rule "+string(code), v, code, field, false)
	}
	return cases
}

// declaredCodes are the codes the schema doc names: each coded rule and the
// code of each installation list a field names.
func declaredCodes(doc map[string]any) map[refusal.Code]bool {
	out := map[refusal.Code]bool{}
	var walk func(v any)
	walk = func(v any) {
		switch n := v.(type) {
		case map[string]any:
			if c, ok := n[schemax.RefusalKeyword].(string); ok {
				out[refusal.Code(c)] = true
			}
			if l, ok := n[schemax.AllowedKeyword].(string); ok {
				out[allowedCodes[l]] = true
			}
			for _, x := range n {
				walk(x)
			}
		case []any:
			for _, x := range n {
				walk(x)
			}
		}
	}
	walk(doc)
	return out
}

// xrdRefuses fails t unless crossplane resource validate refuses, against
// the XRD at xrd, the composite of each case marked xrd: its values, the
// class left out (it picks the Composition), at its spec.
func xrdRefuses(t *testing.T, xrd string, cases []refusalCase) {
	t.Helper()
	x := yamlDoc(t, xrd)
	spec := x["spec"].(map[string]any)
	apiVersion := spec["group"].(string) + "/" + spec["versions"].([]any)[0].(map[string]any)["name"].(string)
	kind := spec["names"].(map[string]any)["kind"].(string)
	var stream []string
	var picked []int
	for i, c := range cases {
		if !c.xrd {
			continue
		}
		v := cloneMap(c.values)
		delete(v, schemax.ClassProperty)
		b, _ := yaml.Marshal(map[string]any{"apiVersion": apiVersion, "kind": kind,
			"metadata": map[string]any{"name": fmt.Sprintf("case-%d", i), "namespace": "fixture"}, "spec": v})
		stream = append(stream, string(b))
		picked = append(picked, i)
	}
	if len(stream) == 0 {
		return
	}
	out, _ := validate(t, []byte(strings.Join(stream, "---\n")), xrd)
	for _, i := range picked {
		if !regexp.MustCompile(fmt.Sprintf(`(?m)^\[x\] .*, case-%d :`, i)).MatchString(out) {
			t.Errorf("%s: the XRD admits what the check refuses with %s\n%s", cases[i].name, cases[i].code, out)
		}
	}
}

// refusalsOf are the refusals (no note) of fs as code and field.
func refusalsOf(fs []validation.OfferingValueRefusal) []string {
	var out []string
	for _, f := range fs {
		if e, _ := refusal.Lookup(refusal.Code(f.Code)); e.Family != refusal.FamilyInfo {
			out = append(out, string(f.Code)+" "+f.Field)
		}
	}
	return out
}

// cmpOr is the first of vs that is not nil.
func cmpOr(vs ...any) any {
	for _, v := range vs {
		if v != nil {
			return v
		}
	}
	return nil
}

// firstOf is the first of l, nil when l is empty.
func firstOf(l []any) any {
	if len(l) == 0 {
		return nil
	}
	return l[0]
}

// TestStarterOfferingRefRefusedUnpinned (Lane J a2, pinned ref): each
// starter offering's producers file, as the tree writes it (adapter refs by
// tag), is refused with OfferingRefNotPinned at every ref it binds, and
// passes once each ref is pinned to a digest, as the pack publishes it.
func TestStarterOfferingRefRefusedUnpinned(t *testing.T) {
	s := source(t)
	for _, e := range entries(s, catalogpack.KindOffering) {
		raw, err := os.ReadFile(filepath.Join(tree, e.Path, producer.OfferingFile))
		if err != nil {
			t.Fatal(err)
		}
		b, err := producer.ParseBinding(raw)
		if err != nil {
			t.Fatal(err)
		}
		refs := b.AdapterRefs()
		got := producer.CheckBinding(b, []string{"staging"}, nil)
		for at := range refs {
			if !slices.ContainsFunc(got, func(r refusal.Refusal) bool { return r.Code == refusal.OfferingRefNotPinned && r.Path == at }) {
				t.Errorf("%s: %s is not refused unpinned: %v", e.Name, at, got)
			}
		}
		pinned := regexp.MustCompile(`(oci://\S+:\d+\.\d+\.\d+)`).ReplaceAllString(string(raw), "$1@sha256:"+strings.Repeat("0", 64))
		if b, err = producer.ParseBinding([]byte(pinned)); err != nil {
			t.Fatal(err)
		}
		if got := producer.CheckBinding(b, []string{"staging"}, nil); len(got) > 0 {
			t.Errorf("%s pinned: %v", e.Name, got)
		}
	}
}

// TestStarterExtensionRefusals (Lane J a2, extensions): for every starter
// adapter, bound alone in an environment of its offering, the extension
// check refuses an adapter key no binding names (ParameterNotDeclared), a
// platform-owned field a consumer sets (ExtensionOwnerMismatch), a value
// past each bound of a consumer-owned field (ParameterOutOfRange), a class
// the adapter does not serve (ClassNotOffered) and each coded rule of its
// extensions.
func TestStarterExtensionRefusals(t *testing.T) {
	s := source(t)
	byIface := map[string][]catalogsrc.Entry{}
	for _, a := range entries(s, catalogpack.KindAdapter) {
		byIface[a.Interface] = append(byIface[a.Interface], a)
	}
	for _, name := range slices.Sorted(maps.Keys(byIface)) {
		oa := validation.OfferingAdapters{ByRef: map[string]validation.OfferingAdapter{}}
		oa.Binding.Adapters = map[string]producer.AdapterBinding{}
		classes := map[string]bool{}
		for _, a := range byIface[name] {
			bundle := kit.Load(t, filepath.Join(tree, a.Path), "", "")
			doc, err := producer.ParseBinding(bundle.Files[adapterkit.AdapterFile])
			if err != nil {
				t.Fatal(err)
			}
			ref := "oci://registry.test/" + a.Name + ":1.0.0"
			key := bundle.Contract.Service.Implements.Adapter
			oa.Binding.Adapters[key] = producer.AdapterBinding{Ref: ref}
			served := slices.Sorted(maps.Keys(doc.Classes))
			for _, c := range served {
				classes[c] = true
			}
			oa.ByRef[ref] = validation.OfferingAdapter{Key: key, Ext: adapterkit.SchemaFile(bundle, contract.ExtensionsConfiguration), Classes: served, Binding: doc, Bundle: bundle}
		}
		base := conformanceBase(t, name)
		for _, ad := range oa.ByRef {
			key := ad.Key
			env := key // each adapter is bound alone in the environment named by its key
			check := func(what string, ext map[string]any, class string, code refusal.Code, field string) {
				t.Helper()
				v := cloneMap(base)
				if ext != nil {
					v[schemax.ExtensionsProperty] = ext
				}
				if class != "" {
					v[schemax.ClassProperty] = class
				}
				got := validation.ExtensionValueFindings(oa, env, "values", v, nil)
				if !slices.ContainsFunc(got, func(f validation.OfferingValueRefusal) bool {
					return string(f.Code) == string(code) && f.Field == field
				}) {
					t.Errorf("%s %s: want %s at %s, got %v", name, what, code, field, refusalsOf(got))
				}
			}
			check("unknown key", map[string]any{"zzAdapter": map[string]any{"x": 1}}, "", refusal.ParameterNotDeclared, "values.extensions.zzAdapter")
			for c := range classes {
				if c != producer.DefaultClass && !slices.Contains(ad.Classes, c) {
					check(key+" class "+c, nil, c, refusal.ClassNotOffered, "values.class")
				}
			}
			props, _ := ad.Ext["properties"].(map[string]any)
			for _, p := range schemax.Parameters(ad.Ext) {
				top, _, _ := strings.Cut(p.Path, ".")
				at := "values.extensions." + key + "." + p.Path
				set := func(v any) map[string]any {
					own := map[string]any{}
					setAt(own, strings.Split(p.Path, "."), v)
					return map[string]any{key: own}
				}
				owner, _ := schemax.Owner(mapOf(props[top]))
				if owner == schemax.OwnerPlatform {
					check(key+" platform "+p.Path, set(cmpOr(p.Default, firstOf(p.Enum), "x")), "", refusal.ExtensionOwnerMismatch, "values.extensions."+key+"."+top)
					continue
				}
				if p.Minimum != nil {
					check(key+" "+p.Path+" below minimum", set(*p.Minimum-1), "", refusal.ParameterOutOfRange, at)
				}
				if p.Maximum != nil {
					check(key+" "+p.Path+" above maximum", set(*p.Maximum+1), "", refusal.ParameterOutOfRange, at)
				}
				if len(p.Enum) > 0 {
					check(key+" "+p.Path+" not in enum", set("zz-not-offered"), "", refusal.ParameterOutOfRange, at)
				}
				if p.MaxLength != nil {
					check(key+" "+p.Path+" too long", set(strings.Repeat("a", *p.MaxLength+1)), "", refusal.ParameterOutOfRange, at)
				}
			}
			for code := range declaredCodes(ad.Ext) {
				trigger, ok := extensionTriggers[key][code]
				if !ok {
					t.Errorf("%s: its extensions declare %s and no trigger raises it", key, code)
					continue
				}
				check(key+" rule "+string(code), map[string]any{key: trigger.values}, "", code, "values.extensions."+key+"."+trigger.field)
			}
		}
	}
}

// extensionTriggers are values that break each coded rule of an adapter's
// extensions, by adapter key and code, and the field the refusal names.
var extensionTriggers = map[string]map[refusal.Code]struct {
	values map[string]any
	field  string
}{
	"openbao": {refusal.UIExposedWithoutLogin: {map[string]any{"ui": map[string]any{"expose": true, "route": "web", "tls": "web-cert", "hostname": "web-dns"}}, "ui.login"}},
}
