package wrapgen

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

func ptr(f float64) *float64 { return &f }

func helmSource(t *testing.T) Source {
	t.Helper()
	b, err := os.ReadFile("testdata/helm-values.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := yaml.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return Source{Kind: KindHelm, Name: "web", Namespace: "shop", Chart: "web", ChartVersion: "1.2.3",
		Repository: "https://charts.acme.example", Values: v}
}

func objectsSource(t *testing.T) Source {
	t.Helper()
	f, err := os.Open("testdata/objects.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	dec := yaml.NewDecoder(f)
	var objs []map[string]any
	for {
		var o map[string]any
		if err := dec.Decode(&o); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		objs = append(objs, o)
	}
	return Source{Kind: KindObjects, Name: "web", Namespace: "shop", Objects: objs}
}

// schemaOf is the draft's configuration schema.
func schemaOf(t *testing.T, d Draft) map[string]any {
	t.Helper()
	var s map[string]any
	if err := json.Unmarshal(d.Files[schemaFile], &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// yamlOf decodes one draft file.
func yamlOf(t *testing.T, d Draft, name string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := yaml.Unmarshal(d.Files[name], &m); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return m
}

// at follows keys and indexes through decoded YAML or JSON.
func at(v any, path ...any) any {
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m, _ := v.(map[string]any)
			v = m[k]
		case int:
			l, _ := v.([]any)
			if k >= len(l) {
				return nil
			}
			v = l[k]
		}
	}
	return v
}

// resources are the composed resources of the draft's composition.
func resources(t *testing.T, d Draft) []any {
	t.Helper()
	l, _ := at(yamlOf(t, d, compositionFile), "spec", "pipeline", 0, "input", "resources").([]any)
	return l
}

func noFindings(t *testing.T, f []Finding) {
	t.Helper()
	if len(f) != 0 {
		t.Fatalf("findings = %+v", f)
	}
}

func codes(f []Finding) []string {
	var out []string
	for _, x := range f {
		out = append(out, string(x.Code)+" "+x.Path)
	}
	return out
}

// validBundle parses and validates the draft as a contract bundle.
func validBundle(t *testing.T, d Draft) *contract.Contract {
	t.Helper()
	fsys := fstest.MapFS{}
	for k, v := range d.Files {
		fsys[k] = &fstest.MapFile{Data: v}
	}
	c, err := contract.Parse(bytes.NewReader(d.Files[pactoFile]))
	if err != nil {
		t.Fatal(err)
	}
	if res := validation.Validate(c, d.Files[pactoFile], fsys); !res.IsValid() {
		t.Fatalf("invalid contract: %+v", res.Errors)
	}
	return c
}

func TestWrapHelmReleaseDraft(t *testing.T) {
	d, f := Generate(helmSource(t), []Choice{
		{Path: "replicaCount", Tier: schemax.TierTunable, Minimum: ptr(1), Maximum: ptr(10)},
		{Path: "image.tag"},
	})
	noFindings(t, f)
	for _, name := range []string{pactoFile, schemaFile, xrdFile, compositionFile, docsFile, producersFile} {
		eq(t, name+" written", len(d.Files[name]) > 0, true)
	}
	c := validBundle(t, d)
	xrd := yamlOf(t, d, xrdFile)
	// the slug is the lowercased kind, the rule that maps the definition back
	eq(t, "kind", at(xrd, "spec", "names", "kind"), "Web")
	eq(t, "offering", c.Service.Offering, "web")
	eq(t, "name", c.Service.Name, "web")
	eq(t, "xrd apiVersion", at(xrd, "apiVersion"), "apiextensions.crossplane.io/v2")
	eq(t, "xrd scope", at(xrd, "spec", "scope"), "Namespaced")
	spec := at(xrd, "spec", "versions", 0, "schema", "openAPIV3Schema", "properties", "spec")
	eq(t, "xrd class", at(spec, "properties", "class"), nil)
	eq(t, "xrd tier keyword", at(spec, "properties", "replicaCount", schemax.TierKeyword), nil)
	eq(t, "xrd maximum", at(spec, "properties", "replicaCount", "maximum"), 10)
	comp := yamlOf(t, d, compositionFile)
	eq(t, "composition", at(comp, "metadata", "name"), "web-wrap")
	eq(t, "composite kind", at(comp, "spec", "compositeTypeRef", "kind"), "Web")
	rel := at(resources(t, d), 0)
	fp := at(rel, "base", "spec", "forProvider")
	eq(t, "kind", at(rel, "base", "kind"), "Release")
	eq(t, "chart", at(fp, "chart"), map[string]any{"name": "web", "version": "1.2.3", "repository": "https://charts.acme.example"})
	eq(t, "external name", at(rel, "base", "metadata", "annotations", "crossplane.io/external-name"), "web")
	eq(t, "namespace", at(fp, "namespace"), "shop")
	eq(t, "a value nobody chose", at(fp, "values", "service", "port"), 8080)
	eq(t, "a dotted key", at(fp, "values", "podLabels", "app.kubernetes.io/part-of"), "shop")
	eq(t, "patches", at(rel, "patches").([]any)[:2], []any{
		map[string]any{"type": "FromCompositeFieldPath", "fromFieldPath": "spec.replicaCount", "toFieldPath": "spec.forProvider.values.replicaCount"},
		map[string]any{"type": "FromCompositeFieldPath", "fromFieldPath": "spec.image.tag", "toFieldPath": "spec.forProvider.values.image.tag"},
	})
	eq(t, "docs name the release", strings.Contains(string(d.Files[docsFile]), "shop/web"), true)
	eq(t, "summary names the source", c.Service.Summary, "Wrapped from the Helm release web in shop, as it runs today")
}

// TestWrapSummaryNamesSourceNamespace: an objects wrap names the namespace
// its objects run in, which the offering shows as its origin.
func TestWrapSummaryNamesSourceNamespace(t *testing.T) {
	d, _ := Generate(objectsSource(t), []Choice{{Path: "deployment-web.spec.replicas", Tier: schemax.TierTunable, Minimum: ptr(1)}})
	eq(t, "summary", validBundle(t, d).Service.Summary, "Wrapped from the Kubernetes objects of web in shop, as they run today")
	long := &wrap{src: Source{Kind: KindObjects, Name: strings.Repeat("a", 200), Namespace: "shop"}}
	eq(t, "a name too long", long.summary(), "Wrapped from a workload in shop, as they run today")
	odd := &wrap{src: Source{Kind: KindHelm, Name: "web", Namespace: "shop\nx"}}
	eq(t, "no Kubernetes namespace", odd.summary(), "Wrapped from a running workload, as it runs today")
}

// TestWrapNamesItsOwner: the draft's contract names the team the source
// names as owner, and none when it names none.
func TestWrapNamesItsOwner(t *testing.T) {
	choices := []Choice{{Path: "deployment-web.spec.replicas", Tier: schemax.TierTunable, Minimum: ptr(1)}}
	src := objectsSource(t)
	d, _ := Generate(src, choices)
	eq(t, "no owner", validBundle(t, d).Service.Owner.Team, "")
	src.Owner = "platform"
	d, _ = Generate(src, choices)
	eq(t, "owner", validBundle(t, d).Service.Owner.Team, "platform")
}

// eq fails the test when got is not want.
func eq(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %#v, want %#v", what, got, want)
	}
}

// TestWrapProducersFileListsCreates: the producers file lists what the
// composition creates, a Secret left out: no offering creates one through
// creates.
func TestWrapProducersFileListsCreates(t *testing.T) {
	d, _ := Generate(objectsSource(t), []Choice{{Path: "deployment-web.spec.replicas", Tier: schemax.TierTunable, Minimum: ptr(1)}})
	b, err := producer.ParseBinding(d.Files[producersFile])
	if err != nil || !b.Adopts || !slices.Contains(b.Creates, producer.GVK{Group: "kubernetes.m.crossplane.io", Kind: "Object"}) || !slices.Contains(b.Creates, producer.GVK{Group: "apps", Kind: "Deployment"}) ||
		slices.Contains(b.Creates, producer.GVK{Kind: "Secret"}) || len(producer.CheckBinding(b, nil, nil)) != 0 {
		t.Errorf("%+v %v", b, err)
	}
}

func TestWrapObjectsDraft(t *testing.T) {
	d, f := Generate(objectsSource(t), []Choice{{Path: "deployment-web.spec.replicas", Tier: schemax.TierTunable, Minimum: ptr(1)}})
	noFindings(t, f)
	c := validBundle(t, d)
	if c.Service.Offering != "web" {
		t.Errorf("offering = %q, want the first object's name", c.Service.Offering)
	}
	rs := resources(t, d)
	if len(rs) != 4 {
		t.Fatalf("one composed Object per source object: %d", len(rs))
	}
	names := []string{}
	for _, r := range rs {
		if at(r, "base", "kind") != "Object" {
			t.Errorf("base = %v", at(r, "base"))
		}
		names = append(names, at(r, "name").(string))
	}
	if strings.Join(names, ",") != "deployment-web,service-web,secret-web-creds,configmap-web-config" {
		t.Errorf("names = %v", names)
	}
	dep := rs[0]
	if at(dep, "base", "spec", "forProvider", "manifest", "spec", "replicas") != 3 {
		t.Errorf("manifest = %v", at(dep, "base", "spec", "forProvider", "manifest"))
	}
	p := at(dep, "patches", 0)
	if at(p, "fromFieldPath") != "spec.deployment-web.spec.replicas" || at(p, "toFieldPath") != "spec.forProvider.manifest.spec.replicas" {
		t.Errorf("patch = %v", p)
	}
	if at(rs[1], "base", "spec", "forProvider", "manifest", "spec", "ports", 0, "port") != 80 {
		t.Errorf("service manifest = %v", at(rs[1], "base"))
	}
	if at(schemaOf(t, d), "properties", "deployment-web", "properties", "spec", "properties", "replicas", "default") != float64(3) {
		t.Errorf("schema = %s", d.Files[schemaFile])
	}
}

func TestWrapParamsClosedAndTiered(t *testing.T) {
	for _, src := range []Source{helmSource(t), objectsSource(t)} {
		choices := []Choice{{Path: "replicaCount", Tier: schemax.TierTunable}, {Path: "image"}, {Path: "database"}, {Path: "autoscaling"}}
		if src.Kind == KindObjects {
			choices = []Choice{{Path: "deployment-web.spec.replicas", Tier: schemax.TierTunable}, {Path: "service-web.spec"}}
		}
		d, f := Generate(src, choices)
		noFindings(t, f)
		s := schemaOf(t, d)
		if open := schemax.OpenPaths(s); len(open) != 0 {
			t.Errorf("%s: open paths %v", src.Kind, open)
		}
		// every required parameter carries the source's value as its default, which a values check fills in
		if refused := block.Check(t.Context(), block.Input{Block: block.Block{Params: s}}); len(refused) != 0 {
			t.Errorf("%s: %+v", src.Kind, refused)
		}
		if tier, declared := schemax.TierAt(s, strings.Split(choices[0].Path, ".")); tier != schemax.TierTunable || !declared {
			t.Errorf("%s: %s tier = %s %v", src.Kind, choices[0].Path, tier, declared)
		}
	}
	d, _ := Generate(helmSource(t), []Choice{{Path: "replicaCount", Tier: schemax.TierTunable}, {Path: "image.tag"}})
	s := schemaOf(t, d)
	if tier, declared := schemax.TierAt(s, []string{"replicaCount"}); tier != schemax.TierTunable || !declared {
		t.Errorf("replicaCount tier = %s %v", tier, declared)
	}
	if tier, declared := schemax.TierAt(s, []string{"image", "tag"}); tier != schemax.TierContract || declared {
		t.Errorf("an untiered choice reads contract: %s %v", tier, declared)
	}
	if tier, _ := schemax.TierAt(s, []string{"class"}); tier != schemax.TierContract {
		t.Errorf("class tier = %s", tier)
	}
	if at(s, "properties", "class", "enum", 0) != "web-wrap" {
		t.Errorf("class = %v", at(s, "properties", "class"))
	}
}

func TestWrapDefaultsAreTodaysValues(t *testing.T) {
	d, f := Generate(helmSource(t), []Choice{
		{Path: "replicaCount", Minimum: ptr(1), Maximum: ptr(5)},
		{Path: "image.tag", Enum: []any{"1.4.2", "1.5.0"}},
		{Path: "autoscaling"},
		{Path: "extraEnv"},
	})
	noFindings(t, f)
	s := schemaOf(t, d)
	cases := map[string]any{
		"replicaCount": float64(2),
		"image.tag":    "1.4.2",
		"autoscaling":  map[string]any{"enabled": false, "targetCPU": 0.75},
		// the sensitive entry loses its value: a Secret sets it
		"extraEnv": []any{map[string]any{"name": "API_TOKEN"}, map[string]any{"name": "LOG_LEVEL", "value": "info"}},
	}
	for path, want := range cases {
		node := s
		for _, seg := range strings.Split(path, ".") {
			node = at(node, "properties", seg).(map[string]any)
		}
		if !reflect.DeepEqual(node["default"], want) {
			t.Errorf("%s default = %#v, want %#v", path, node["default"], want)
		}
		if !validation.ValueAccepted(node, node["default"]) {
			t.Errorf("%s: the default fails its own node %v", path, node)
		}
	}
	if at(s, "properties", "class", "default") != "web-wrap" {
		t.Errorf("class default = %v", at(s, "properties", "class"))
	}
	if at(s, "properties", "autoscaling", "properties", "targetCPU", "type") != "number" ||
		at(s, "properties", "replicaCount", "type") != "integer" ||
		at(s, "properties", "autoscaling", "properties", "enabled", "type") != "boolean" {
		t.Errorf("leaf types: %s", d.Files[schemaFile])
	}
}

func TestWrapDefaultOutsideChoiceIsFinding(t *testing.T) {
	_, f := Generate(helmSource(t), []Choice{
		{Path: "replicaCount", Maximum: ptr(1)},
		{Path: "service.port", Minimum: ptr(9000)},
		{Path: "image.tag", Enum: []any{"2.0.0"}},
		{Path: "image.repository", Minimum: ptr(1)},
		{Path: "nope.missing"},
		{Path: ""},
		{Path: "database..host"},
		{Path: "replicaCount.deeper"},
	})
	want := []string{
		"ParameterOutOfRange replicaCount", "ParameterOutOfRange service.port", "ParameterOutOfRange image.tag",
		"ParameterOutOfRange image.repository", "ParameterNotDeclared nope.missing", "ParameterNotDeclared ",
		"ParameterNotDeclared database..host", "ParameterNotDeclared replicaCount.deeper",
	}
	if got := codes(f); !reflect.DeepEqual(got, want) {
		t.Errorf("findings = %v", got)
	}
	_, f = Generate(objectsSource(t), []Choice{{Path: "pod-missing.spec"}, {Path: "a..b", Sensitive: true}, {Path: "pod-missing.x", Sensitive: true}})
	if got := codes(f); !reflect.DeepEqual(got, []string{"ParameterNotDeclared a..b", "ParameterNotDeclared pod-missing.x",
		"ParameterNotDeclared pod-missing.spec"}) {
		t.Errorf("findings = %v", got)
	}
}

func TestWrapOpenValueIsFinding(t *testing.T) {
	src := Source{Kind: KindHelm, Name: "app", Values: map[string]any{
		"nothing": nil, "empty": []any{}, "mixed": []any{"a", 1}, "ok": []any{"a", "b"},
		"clash": []any{map[string]any{"a": 1}, map[string]any{"a": "x"}},
	}}
	d, f := Generate(src, []Choice{{Path: "nothing"}, {Path: "empty"}, {Path: "mixed"}, {Path: "ok"}, {Path: "clash"}})
	want := []string{"OfferingSchemaOpen schema.properties.clash.items", "OfferingSchemaOpen schema.properties.empty.items",
		"OfferingSchemaOpen schema.properties.mixed.items", "OfferingSchemaOpen schema.properties.nothing"}
	if got := codes(f); !reflect.DeepEqual(got, want) {
		t.Errorf("findings = %v", got)
	}
	if len(d.Files) == 0 {
		t.Error("an open draft is still returned for a person to fix")
	}
	_, f = Generate(Source{Kind: "kustomize"}, nil)
	if got := codes(f); !reflect.DeepEqual(got, []string{"ParameterOutOfRange kind"}) {
		t.Errorf("findings = %v", got)
	}
	_, f = Generate(Source{Kind: KindHelm, Values: map[string]any{"f": func() {}}}, nil)
	if got := codes(f); !reflect.DeepEqual(got, []string{"OfferingSchemaOpen source"}) {
		t.Errorf("findings = %v", got)
	}
}

func TestWrapNeverCopiesSecretValues(t *testing.T) {
	literals := []string{"s3cr3t-helm-pass", "tok-helm-literal", "c3VwZXItc2VjcmV0", "super-secret-objects",
		"env-literal-password", "cm-literal-password", "db.internal"}
	helm, hf := Generate(helmSource(t), []Choice{{Path: "database"}, {Path: "database.host", Sensitive: true}, {Path: "database.password"}})
	objs, of := Generate(objectsSource(t), []Choice{{Path: "secret-web-creds.data"}})
	noFindings(t, append(hf, of...))
	for _, d := range []Draft{helm, objs} {
		var all strings.Builder
		for name, b := range d.Files {
			all.WriteString(name + "\n" + string(b))
		}
		fmt.Fprintf(&all, "%#v %v", d.Source, d.SecretRefs)
		for _, lit := range literals {
			eq(t, d.Source.Kind+" leaks "+lit, strings.Contains(all.String(), lit), false)
		}
		for id, node := range at(schemaOf(t, d), "properties", "secrets", "properties").(map[string]any) {
			eq(t, id+" writeOnly", at(node, "writeOnly"), true)
			eq(t, id+" default", at(node, "default"), nil)
		}
	}
	eq(t, "docs name the placeholder Secret", strings.Contains(string(helm.Files[docsFile]), "web-wrap-secrets"), true)
	eq(t, "docs name the path", strings.Contains(string(helm.Files[docsFile]), "database.password"), true)
}

// TestRedactedDraftsTheSame: the redacted source holds no secret, and
// drafting from it gives the same files; a refused source keeps no values.
func TestRedactedDraftsTheSame(t *testing.T) {
	literals := []string{"s3cr3t-helm-pass", "tok-helm-literal", "c3VwZXItc2VjcmV0", "super-secret-objects",
		"env-literal-password", "cm-literal-password", "db.internal"}
	for _, tc := range []struct {
		src     Source
		choices []Choice
	}{
		{helmSource(t), []Choice{{Path: "database"}, {Path: "database.host", Sensitive: true}, {Path: "database.password"}}},
		{objectsSource(t), []Choice{{Path: "secret-web-creds.data"}}},
	} {
		want, _ := Generate(tc.src, tc.choices)
		r := Redacted(tc.src, tc.choices)
		for _, lit := range literals {
			eq(t, r.Kind+" redacted leaks "+lit, strings.Contains(fmt.Sprintf("%#v", r), lit), false)
		}
		got, _ := Generate(r, tc.choices)
		eq(t, r.Kind+" files", got.Files, want.Files)
	}
	bad := Redacted(Source{Kind: "kustomize", Values: map[string]any{"password": "x"}}, nil)
	eq(t, "refused values", bad.Values, map[string]any(nil))
	list := []any{"a"}
	setLeaf(list, []string{"[0]"})
	eq(t, "list leaf", list[0], RedactedValue)
	setLeaf([]any{"a"}, []string{"[x]"})
	setLeaf([]any{"a"}, []string{"[0]", "b"})
	setLeaf("leaf", []string{"a"})
}

func TestWrapHelmSecretReferences(t *testing.T) {
	d, f := Generate(helmSource(t), []Choice{{Path: "database"}, {Path: "database.host", Sensitive: true}})
	noFindings(t, f)
	eq(t, "SecretRefs", d.SecretRefs, []string{"database.host", "database.password", "extraEnv[0].value"})
	set := at(resources(t, d), 0, "base", "spec", "forProvider", "set")
	eq(t, "set name", at(set, 1, "name"), "database.password")
	eq(t, "set secret", at(set, 1, "valueFrom", "secretKeyRef"),
		map[string]any{"name": "web-wrap-secrets", "key": "database-password"})
	eq(t, "set env", at(set, 2, "name"), "extraEnv[0].value")
	eq(t, "database default", at(schemaOf(t, d), "properties", "database", "default"), map[string]any{"pool": map[string]any{"max": float64(10)}})
	// The offering's schema stays closed; the XRD's, which a CRD refuses with
	// additionalProperties beside properties, leaves it out.
	eq(t, "schema secrets closed", at(schemaOf(t, d), "properties", "secrets", "additionalProperties"), false)
	crdStructural(t, "xrd", yamlOf(t, d, xrdFile))
}

// crdStructural fails when a schema node under v holds additionalProperties
// beside properties, which a CRD refuses.
func crdStructural(t *testing.T, path string, v any) {
	t.Helper()
	switch x := v.(type) {
	case map[string]any:
		if _, p := x["properties"]; p {
			if _, a := x["additionalProperties"]; a {
				t.Errorf("%s holds additionalProperties beside properties", path)
			}
		}
		for k, e := range x {
			crdStructural(t, path+"."+k, e)
		}
	case []any:
		for i, e := range x {
			crdStructural(t, fmt.Sprintf("%s[%d]", path, i), e)
		}
	}
}

func TestWrapObjectSecretReferences(t *testing.T) {
	d, f := Generate(objectsSource(t), nil)
	noFindings(t, f)
	eq(t, "SecretRefs", d.SecretRefs, []string{"configmap-web-config.data.SMTP_PASSWORD",
		"deployment-web.spec.template.spec.containers[0].env[0].value", "secret-web-creds.data.password"})
	rs := resources(t, d)
	// a Secret's own value is read back from that Secret
	eq(t, "secret reference", at(rs[2], "base", "spec", "references", 0), map[string]any{"toFieldPath": "data.password",
		"patchesFrom": map[string]any{"apiVersion": "v1", "kind": "Secret", "name": "web-creds", "namespace": "shop", "fieldPath": "data.password"}})
	eq(t, "env reference", at(rs[0], "base", "spec", "references", 0, "toFieldPath"), "spec.template.spec.containers[0].env[0].value")
	// a value that already references a Secret is kept as it is
	eq(t, "valueFrom", at(rs[0], "base", "spec", "forProvider", "manifest", "spec", "template", "spec", "containers", 0, "env", 1,
		"valueFrom", "secretKeyRef", "name"), "web-creds")
	patches := at(rs[0], "patches").([]any)
	eq(t, "key patch", at(patches[len(patches)-1], "toFieldPath"), "spec.references[0].patchesFrom.fieldPath")
	eq(t, "key format", at(patches[len(patches)-1], "transforms", 0, "string", "fmt"), "data.%s")
}

func TestWrapStripsRuntimeFields(t *testing.T) {
	d, f := Generate(objectsSource(t), nil)
	noFindings(t, f)
	rs := resources(t, d)
	m := at(rs[0], "base", "spec", "forProvider", "manifest").(map[string]any)
	if m["status"] != nil {
		t.Error("status kept")
	}
	meta := m["metadata"].(map[string]any)
	for _, k := range []string{"uid", "resourceVersion", "managedFields", "generation", "creationTimestamp"} {
		if meta[k] != nil {
			t.Errorf("%s kept", k)
		}
	}
	if !reflect.DeepEqual(meta["annotations"], map[string]any{"team": "shop"}) {
		t.Errorf("annotations = %v", meta["annotations"])
	}
	if at(rs[2], "base", "spec", "forProvider", "manifest", "metadata", "annotations") != nil {
		t.Error("an emptied annotations map is dropped")
	}
	if at(d.Source.Objects[0], "metadata", "uid") != nil {
		t.Error("the returned source is stripped too")
	}
}

func TestWrapStartsObserveOnly(t *testing.T) {
	for _, src := range []Source{helmSource(t), objectsSource(t)} {
		d, _ := Generate(src, nil)
		for _, r := range resources(t, d) {
			b := at(r, "base")
			if !reflect.DeepEqual(at(b, "spec", "managementPolicies"), []any{"Observe"}) ||
				at(b, "metadata", "annotations", "pacto.trianalab.io/wrap-phase") != "observe" {
				t.Errorf("%s: %v", src.Kind, b)
			}
			// orphaned on delete: no phase lists Delete
			if !strings.Contains(at(b, "apiVersion").(string), ".m.crossplane.io/") || at(b, "spec", "deletionPolicy") != nil {
				t.Errorf("%s: not a namespaced managed resource: %v", src.Kind, b)
			}
			phase := map[string]bool{}
			for _, p := range at(r, "patches").([]any) {
				if at(p, "fromFieldPath") != "metadata.annotations[pacto.trianalab.io/wrap-phase]" {
					continue
				}
				phase[at(p, "toFieldPath").(string)] = true
				if m := at(p, "transforms", 0, "map"); m != nil {
					eq(t, "managed", at(m, "managed"), []any{"Observe", "Create", "Update", "LateInitialize"})
					eq(t, "observe", at(m, "observe"), []any{"Observe"})
				}
			}
			eq(t, src.Kind+" phase patches", phase, map[string]bool{"spec.managementPolicies": true,
				"metadata.annotations[pacto.trianalab.io/wrap-phase]": true})
		}
	}
}

func TestWrapBoundsChargedFirst(t *testing.T) {
	many := make([]Choice, maxChoices+1)
	objs := make([]map[string]any, maxObjects+1)
	big := map[string]any{"blob": strings.Repeat("x", maxSourceBytes)}
	for _, tc := range []struct {
		src     Source
		choices []Choice
	}{
		{Source{Kind: KindHelm}, many},
		{Source{Kind: KindObjects, Objects: objs}, nil},
		{Source{Kind: KindHelm, Values: big}, nil},
	} {
		d, f := Generate(tc.src, tc.choices)
		if len(f) != 1 || f[0].Code != codeProvisionTooLarge || d.Files != nil {
			t.Errorf("findings = %v", codes(f))
		}
	}
}

// TestWrapObjectsNeedObjects: an objects source that carries no objects
// drafts nothing and says so, never an offering that composes nothing.
func TestWrapObjectsNeedObjects(t *testing.T) {
	d, f := Generate(Source{Kind: KindObjects, Name: "web", Namespace: "shop"}, nil)
	if len(f) != 1 || f[0].Code != finding.CodeParameterOutOfRange || f[0].Path != "objects" || d.Files != nil {
		t.Errorf("findings = %v", f)
	}
}

func TestWrapNames(t *testing.T) {
	for in, want := range map[string]string{
		"web":                     "Web",
		"my-app":                  "MyApp",
		"Web_API.v2":              "WebApiV2",
		"9lives":                  "W9lives",
		"---":                     "Wrapped",
		strings.Repeat("ab-", 40): strings.Repeat("Ab", 21),
		strings.Repeat("abc", 30): "Abc" + strings.Repeat("abc", 20),
	} {
		eq(t, "kindOf("+in+")", kindOf(in), want)
	}
	eq(t, "fieldPath", fieldPath([]string{"a", "[0]", "b.c", "d"}), "a[0][b.c].d")
	eq(t, "helmPath", helmPath([]string{"a.b", "[1]", "c,d"}), `a\.b[1].c\,d`)
}

func TestWrapKeepsCollidingNames(t *testing.T) {
	// two source objects with one kind and name keep both
	o := map[string]any{"kind": "ConfigMap", "metadata": map[string]any{"name": "x"}, "data": map[string]any{"a-b": "1"}}
	d, f := Generate(Source{Kind: KindObjects, Objects: []map[string]any{o, o, {"kind": "ConfigMap"}, nil}}, nil)
	noFindings(t, f)
	names := []string{}
	for _, r := range resources(t, d) {
		names = append(names, at(r, "name").(string))
	}
	eq(t, "names", strings.Join(names, ","), "configmap-x,configmap-x-1,configmap-object,-object")
	// a Secret key with a dot is read with a bracketed field path
	sec := map[string]any{"kind": "Secret", "metadata": map[string]any{"name": "pull"}, "data": map[string]any{".dockerconfigjson": "e30="}}
	d, f = Generate(Source{Kind: KindObjects, Objects: []map[string]any{sec}}, nil)
	noFindings(t, f)
	eq(t, "dotted key", at(resources(t, d), 0, "base", "spec", "references", 0, "patchesFrom", "fieldPath"), "data[.dockerconfigjson]")
	// two values with one secret id keep both
	d, f = Generate(Source{Kind: KindHelm, Name: "a", Values: map[string]any{"a": map[string]any{"token": "1", "pin": 1234.0},
		"a-token": "2", "apiKeys": []any{"k1", "k2"}}}, []Choice{{Path: "a.pin", Sensitive: true}})
	noFindings(t, f)
	ids := slices.Sorted(maps.Keys(at(schemaOf(t, d), "properties", "secrets", "properties").(map[string]any)))
	eq(t, "ids", ids, []string{"a-pin", "a-token", "a-token-1", "apikeys-0", "apikeys-1"})
	// a list of secrets keeps its length, blanked
	eq(t, "apiKeys", at(resources(t, d), 0, "base", "spec", "forProvider", "values", "apiKeys"), []any{"", ""})
	d, f = Generate(Source{Kind: KindHelm}, nil)
	noFindings(t, f)
	eq(t, "a release with no values", d.Source.Values, map[string]any{})
}

// TestCredentialURLNeverCopied: a URL that carries a credential becomes a
// Secret reference wherever it sits, chosen or not, in a map or a list.
func TestCredentialURLNeverCopied(t *testing.T) {
	src := Source{Kind: KindHelm, Name: "web", Values: map[string]any{
		"database": map[string]any{"url": "postgres://app:s3cret@db:5432/app"},
		"mirrors":  []any{"https://ci:t0ken@git.acme.io/repo.git", "https://git.acme.io/public.git"}}}
	d, f := Generate(src, nil)
	if len(f) != 0 {
		t.Fatalf("%+v", f)
	}
	for name, data := range d.Files {
		for _, secret := range []string{"s3cret", "t0ken"} {
			if strings.Contains(string(data), secret) {
				t.Errorf("%s holds %s", name, secret)
			}
		}
	}
	if !slices.Equal(d.SecretRefs, []string{"database.url", "mirrors[0]"}) || !strings.Contains(string(d.Files[compositionFile]), "https://git.acme.io/public.git") {
		t.Fatalf("%v\n%s", d.SecretRefs, d.Files[compositionFile])
	}
}

// providerCRD compiles the openAPIV3Schema of a vendored provider CRD
// (testdata/crds, the pinned provider versions) closed the way the API
// server prunes: an object node declares every field it keeps, unless it
// keeps unknown fields; metadata is the server's own.
func providerCRD(t *testing.T, file string) *jsonschema.Schema {
	t.Helper()
	b, err := os.ReadFile("testdata/crds/" + file)
	if err != nil {
		t.Fatal(err)
	}
	var crd map[string]any
	if err := yaml.Unmarshal(b, &crd); err != nil {
		t.Fatal(err)
	}
	doc := at(crd, "spec", "versions", 0, "schema", "openAPIV3Schema").(map[string]any)
	schemax.Walk(doc, func(m map[string]any) {
		if m["x-kubernetes-preserve-unknown-fields"] == true {
			m["additionalProperties"] = true
		}
	})
	at(doc, "properties", "metadata").(map[string]any)["additionalProperties"] = true
	schemax.Close(doc)
	c := jsonschema.NewCompiler()
	if err := c.AddResource(file, jsonDoc(t, doc)); err != nil {
		t.Fatal(err)
	}
	s, err := c.Compile(file)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// jsonDoc is v as the JSON values the validator reads.
func jsonDoc(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// TestWrapOutputMatchesProviderCRDs: every Release and Object a wrap
// composes, its Secret references included, holds only fields the pinned
// provider CRDs declare. Only kind caught the namespace a namespaced
// Release's secretKeyRef does not declare; this reads it offline.
func TestWrapOutputMatchesProviderCRDs(t *testing.T) {
	crds := map[string]*jsonschema.Schema{
		"Release": providerCRD(t, "helm.m.crossplane.io_releases.yaml"),
		"Object":  providerCRD(t, "kubernetes.m.crossplane.io_objects.yaml"),
	}
	helm, f := Generate(helmSource(t), []Choice{{Path: "database"}, {Path: "database.host", Sensitive: true}})
	noFindings(t, f)
	objects, f := Generate(objectsSource(t), nil)
	noFindings(t, f)
	for name, d := range map[string]Draft{"helm": helm, "objects": objects} {
		eq(t, name+" secret references", len(d.SecretRefs) > 0, true)
		for i, r := range resources(t, d) {
			base := at(r, "base")
			kind, _ := at(base, "kind").(string)
			s := crds[kind]
			if s == nil {
				t.Fatalf("%s resource %d: no vendored CRD for kind %q", name, i, kind)
			}
			if err := s.Validate(jsonDoc(t, base)); err != nil {
				t.Errorf("%s resource %d (%s) does not match its provider CRD: %v", name, i, kind, err)
			}
		}
	}
}
