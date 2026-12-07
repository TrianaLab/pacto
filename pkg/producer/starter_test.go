package producer

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/pkg/anypath"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

const instanceKind = "rds.aws.upbound.io/v1beta1/Instance"

// rdsSchema reads two top-level forProvider fields of Instance, a nested
// one and a field of another kind.
func rdsSchema() Schema {
	return Schema{Fields: []Field{
		{Kind: instanceKind, Path: "spec.forProvider.region", Type: "string", Enum: []any{"eu-west-1", "us-east-1"}, Description: "Region"},
		{Kind: instanceKind, Path: "spec.forProvider.allocatedStorage", Type: "number", Default: 20.0},
		{Kind: instanceKind, Path: "spec.forProvider.engine"},
		{Kind: instanceKind, Path: "spec.forProvider.tags.team", Type: "string"},
		{Kind: "s3.aws.upbound.io/v1beta1/Bucket", Path: "spec.forProvider.region", Type: "string"},
	}}
}

var starterLabels = map[string]string{"app.kubernetes.io/managed-by": "pacto", "pacto.trianalab.io/block": "rds"}

func TestStarterComposition(t *testing.T) {
	files, refused := Starter("rds-starter", BaseComposition, rdsSchema(), []string{instanceKind}, starterLabels)
	if len(refused) > 0 || len(files) != 2 {
		t.Fatal(refused, files)
	}
	// The definition is structural and typed from the schema; the schema reader reads it back.
	s, err := FromPackage(files[StarterDefinition], "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	wantDefinition(t, files[StarterDefinition])
	if !slices.ContainsFunc(s.Fields, func(f Field) bool { return f.Path == "spec.parameters.instance.region" }) {
		t.Fatal(s.Fields)
	}
	// Every base is labelled and inventoried; nothing is refused.
	if r := CheckHosted(BaseComposition, files, nil, starterLabels, Outputs{}); len(r) != 0 {
		t.Fatal(r)
	}
	found, _ := Inventory(files, nil)
	if len(found) != 1 || KindName(found[0].GVK) != "rds.aws.upbound.io/Instance" || !strings.Contains(string(files[StarterComposition]), "toFieldPath: spec.forProvider.region") {
		t.Fatal(found, string(files[StarterComposition]))
	}
}

// wantDefinition fails t unless raw is a namespaced v2 XRD whose parameters
// are typed from rdsSchema, with no additionalProperties a CRD refuses.
func wantDefinition(t *testing.T, raw []byte) {
	t.Helper()
	var def map[string]any
	_ = yaml.Unmarshal(raw, &def)
	params := anypath.Get(def, "spec", "versions").([]any)[0].(map[string]any)
	params = anypath.Get(params, "schema", "openAPIV3Schema", "properties", "spec", "properties", "parameters").(map[string]any)
	instance := anypath.Get(params, "properties", "instance").(map[string]any)
	region := anypath.Get(instance, "properties", "region").(map[string]any)
	_, pa := params["additionalProperties"]
	_, ia := instance["additionalProperties"]
	if pa || ia || region["type"] != "string" || len(region["enum"].([]any)) != 2 {
		t.Fatalf("%s", raw)
	}
	if fmt.Sprint(anypath.Get(instance, "properties", "allocatedStorage", "default")) != "20" || anypath.Get(instance, "properties", "engine", "type") != "string" ||
		anypath.Get(instance, "properties", "tags") != nil {
		t.Fatalf("%s", raw)
	}
	if anypath.Get(def, "spec", "scope") != "Namespaced" || anypath.Get(def, "apiVersion") != "apiextensions.crossplane.io/v2" || anypath.Get(def, "spec", "names", "kind") != "RdsStarter" {
		t.Fatalf("%s", raw)
	}
}

func TestStarterRefusals(t *testing.T) {
	if _, r := Starter("rds", BaseComposition, rdsSchema(), nil, starterLabels); len(r) != 1 || r[0].Code != refusal.ArgumentInvalid || r[0].Path != "kinds" {
		t.Fatal(r)
	}
	if _, r := Starter("rds", BaseComposition, rdsSchema(), []string{instanceKind, "Unknown"}, starterLabels); len(r) != 1 || r[0].Path != "kinds[1]" {
		t.Fatal(r)
	}
}

func TestStarterChart(t *testing.T) {
	files, refused := Starter("rds", BaseChart, Schema{}, nil, starterLabels)
	var schema map[string]any
	if err := json.Unmarshal(files["values.schema.json"], &schema); err != nil || len(refused) > 0 || schema["additionalProperties"] != false {
		t.Fatal(err, refused, string(files["values.schema.json"]))
	}
	if !strings.Contains(string(files["values.yaml"]), "pacto.trianalab.io/block: rds") || !strings.Contains(string(files["Chart.yaml"]), "name: rds") ||
		!strings.Contains(string(files["templates/_helpers.tpl"]), "commonLabels") {
		t.Fatal(files)
	}
	if r := CheckHosted(BaseChart, files, nil, starterLabels, Outputs{}); len(r) != 0 {
		t.Fatal(r)
	}
}

func TestCheckHostedRefusesAccessAndMissingLabels(t *testing.T) {
	own := []byte(`apiVersion: apiextensions.crossplane.io/v1
kind: Composition
spec:
  pipeline:
    - step: compose
      functionRef: {name: function-patch-and-transform}
      input:
        apiVersion: pt.fn.crossplane.io/v1beta1
        kind: Resources
        resources:
          - name: role
            base:
              apiVersion: kubernetes.crossplane.io/v1alpha2
              kind: Object
              metadata: {labels: {app.kubernetes.io/managed-by: pacto, pacto.trianalab.io/block: rds}}
              spec: {forProvider: {manifest: {apiVersion: rbac.authorization.k8s.io/v1, kind: ClusterRole}}}
          - name: bucket
            base: {apiVersion: s3.aws.upbound.io/v1beta1, kind: Bucket}
`)
	r := CheckHosted(BaseOwn, map[string][]byte{"own.yaml": own}, nil, starterLabels, Outputs{})
	var got []string
	for _, x := range r {
		got = append(got, string(x.Code)+"@"+x.Path)
	}
	want := []string{
		"ProducerResourceNotAllowed@own.yaml:spec.pipeline[0].input.resources[0].base.spec.forProvider.manifest",
		"ObjectNotLabeled@own.yaml:spec.pipeline[0].input.resources[1].base",
		"ObjectNotLabeled@own.yaml:spec.pipeline[0].input.resources[1].base",
	}
	if !slices.Equal(got, want) {
		t.Fatal(got)
	}
	chart := map[string][]byte{"templates/role.yaml": []byte("apiVersion: rbac.authorization.k8s.io/v1\nkind: Role\n---\nkind: {{ .Values.kind }}\n"), "Chart.yaml": []byte("name: x\n")}
	r = CheckHosted(BaseChart, chart, nil, starterLabels, Outputs{})
	if len(r) != 2 || r[0].Path != "templates/role.yaml:[1]" || r[1].Path != "templates/role.yaml:[0]" || r[1].Code != refusal.ProducerResourceNotAllowed {
		t.Fatal(r)
	}
}

// TestCheckHostedAllowsOnlyTheDeclaredConnectionSecret: the Secret the
// offering's outputs declare (outputs.secret {name}, named from the
// composite, holding exactly outputs.keys) is allowed; an undeclared one,
// one outputs.secret names otherwise and one with keys but no
// outputs.secret stay refused.
func TestCheckHostedAllowsOnlyTheDeclaredConnectionSecret(t *testing.T) {
	compose := func(name, keys string) map[string][]byte {
		return map[string][]byte{"c.yaml": []byte(`apiVersion: apiextensions.crossplane.io/v1
kind: Composition
spec:
  pipeline:
    - step: compose
      functionRef: {name: function-patch-and-transform}
      input:
        apiVersion: pt.fn.crossplane.io/v1beta1
        kind: Resources
        resources:
          - name: secret
            base:
              apiVersion: kubernetes.m.crossplane.io/v1alpha1
              kind: Object
              metadata: {labels: {app.kubernetes.io/managed-by: pacto, pacto.trianalab.io/block: rds}}
              spec: {forProvider: {manifest: {apiVersion: v1, kind: Secret, metadata: {name: unset}, stringData: ` + keys + `}}}
            patches:
              - {type: FromCompositeFieldPath, fromFieldPath: ` + name + `, toFieldPath: spec.forProvider.manifest.metadata.name}
`)}
	}
	declared := Outputs{Keys: []string{"endpoint"}, Secret: SecretNamePlaceholder}
	if r := CheckHosted(BaseOwn, compose("metadata.name", "{endpoint: x}"), nil, starterLabels, declared); len(r) != 0 {
		t.Fatalf("the declared connection Secret was refused: %+v", r)
	}
	for name, c := range map[string]struct {
		files   map[string][]byte
		outputs Outputs
	}{
		"no outputs": {compose("metadata.name", "{endpoint: x}"), Outputs{}},
		"other key":  {compose("metadata.name", "{password: x}"), declared},
		"extra key":  {compose("metadata.name", "{endpoint: x, password: y}"), declared},
		"other name": {compose("spec.secretName", "{endpoint: x}"), declared},
		"keys missing": {compose("metadata.name", "{}"),
			Outputs{Keys: []string{"endpoint", "password"}, Secret: SecretNamePlaceholder}},
		"no outputs.secret":  {compose("metadata.name", "{endpoint: x}"), Outputs{Keys: []string{"endpoint"}}},
		"declared elsewhere": {compose("metadata.name", "{endpoint: x}"), Outputs{Keys: []string{"endpoint"}, Secret: "{name}-app"}},
	} {
		r := CheckHosted(BaseOwn, c.files, nil, starterLabels, c.outputs)
		if len(r) != 1 || r[0].Code != refusal.ProducerResourceNotAllowed || !strings.Contains(r[0].Message, "outputs.keys") {
			t.Errorf("%s: an undeclared Secret was not refused: %+v", name, r)
		}
	}
}

// TestPatchedSecretReadsOnlyWhatIsCertain: patches under the resource's
// prefix name the Secret from the composite and add data and stringData
// keys; the composite's own namespace as is is read; a patch set, a
// transformed or other source name or namespace, or a whole data map leave
// nothing Pacto can read for certain, and a patch outside the prefix is
// ignored.
func TestPatchedSecretReadsOnlyWhatIsCertain(t *testing.T) {
	p := func(typ, from, to string) map[string]any {
		m := map[string]any{"fromFieldPath": from, "toFieldPath": to}
		if typ != "" {
			m["type"] = typ
		}
		return m
	}
	f := Found{Rel: "spec.m", Patches: []map[string]any{p("", "metadata.name", "spec.m.metadata.name"), p("", "spec.a", "spec.m.data.a"),
		p("", "spec.b", "spec.m.stringData.b"), p("", "spec.c", "other.data.c"), p("", "metadata.namespace", "spec.m.metadata.namespace")}}
	keys, named := patchedSecret(f)
	if !named || len(keys) != 2 || !keys["a"] || !keys["b"] {
		t.Fatalf("%v %v", keys, named)
	}
	transformed := p("", "metadata.name", "spec.m.metadata.name")
	transformed["transforms"] = []any{}
	for name, bad := range map[string]map[string]any{
		"patch set":   p("PatchSet", "", ""),
		"combine":     p("CombineFromComposite", "metadata.name", "spec.m.metadata.name"),
		"other name":  p("", "spec.name", "spec.m.metadata.name"),
		"transformed": transformed,
		"namespace":   p("", "spec.ns", "spec.m.metadata.namespace"),
		"namespace transformed": func() map[string]any {
			m := p("", "metadata.namespace", "spec.m.metadata.namespace")
			m["transforms"] = []any{}
			return m
		}(),
		"whole data": p("", "spec.d", "spec.m.data"),
	} {
		if keys, named := patchedSecret(Found{Rel: "spec.m", Patches: []map[string]any{bad}}); keys != nil || named {
			t.Errorf("%s: %v %v", name, keys, named)
		}
	}
}

// TestAllowedRefusesAnUndeclaredComposedSecret: a composed Secret that is
// not the declared connection Secret is ProducerResourceNotAllowed.
func TestAllowedRefusesAnUndeclaredComposedSecret(t *testing.T) {
	f := Found{GVK: GVK{Kind: "Secret"}, File: "c.yaml", Path: "spec.x", Object: map[string]any{"metadata": map[string]any{"name": "s"}}}
	got := Allowed([]Found{f}, Binding{})
	if len(got) != 1 || got[0].Code != refusal.ProducerResourceNotAllowed || got[0].Path != "c.yaml:spec.x" {
		t.Fatalf("%+v", got)
	}
}

// composedSecretShapes are the composed Secrets every check judges alike:
// the declared connection Secret, an undeclared one, the starter seaweedfs
// and vcluster shapes, and keys with no outputs.secret, which declare no
// Secret at all. allowed is whether the composite named resource may
// compose a Secret named name.
var composedSecretShapes = []struct {
	name            string
	outputs         Outputs
	resource, check string
	allowed         bool
}{
	{"connection", Outputs{Keys: []string{"uri"}, Secret: "{name}-app"},
		"orders-db", "orders-db-app", true},
	{"undeclared", Outputs{Keys: []string{"uri"}, Secret: "{name}-app"},
		"orders-db", "orders-db-admin", false},
	{"seaweedfs connection", Outputs{Keys: []string{"BUCKET"}, Secret: "{name}-s3"},
		"backups", "backups-s3", true},
	{"seaweedfs identities", Outputs{Keys: []string{"BUCKET"}, Secret: "{name}-s3"},
		"backups", "backups-s3-identities", false},
	{"vcluster kubeconfig", Outputs{Keys: []string{"kubeconfig"}, Secret: "{name}-kubeconfig"},
		"preview", "preview-kubeconfig", true},
	{"keys, no secret", Outputs{Keys: []string{"kubeconfig"}},
		"preview", "preview-kubeconfig", false},
}

// TestComposedSecretAllowedShapes: a composed Secret is allowed only when
// it is the connection Secret the outputs declare for the composite, and a
// control-plane binding declares none.
func TestComposedSecretAllowedShapes(t *testing.T) {
	for _, c := range composedSecretShapes {
		conn, _ := (&Binding{Outputs: c.outputs}).WorkloadSecret(c.resource)
		if got := ComposedSecretAllowed(c.check, conn); got != c.allowed {
			t.Errorf("%s: allowed %v", c.name, got)
		}
		conn, _ = (&Binding{Outputs: c.outputs, RendersOn: RendersOnControlPlane}).WorkloadSecret(c.resource)
		if ComposedSecretAllowed(c.check, conn) {
			t.Errorf("%s: a control-plane binding allows a composed Secret", c.name)
		}
	}
}

// TestAllowedChartSecretIsRefused: a Secret a Release's chart template
// composes, whose name is not read, is refused even beside a declared
// connection Secret; the declared one and one a function only reads pass.
func TestAllowedChartSecretIsRefused(t *testing.T) {
	b := Binding{Outputs: Outputs{Keys: []string{"uri"}, Secret: SecretNamePlaceholder}}
	chart := Found{GVK: GVK{Kind: "Secret"}, File: "c.yaml",
		Path: "spec.resources[0].base.spec.forProvider.chart[templates/s.yaml][0]"}
	got := Allowed([]Found{chart}, b)
	if len(got) != 1 || got[0].Code != refusal.ProducerResourceNotAllowed ||
		!strings.Contains(got[0].CLI, "outputs.secret") {
		t.Fatalf("%+v", got)
	}
	read := Found{GVK: GVK{Kind: "Secret"}, File: "c.yaml", Path: "spec.pipeline[0].input.spec.extraResources[0]",
		Read: true}
	declared := Found{GVK: GVK{Kind: "Secret"}, File: "c.yaml", Path: "spec.resources[1].base",
		Object:  map[string]any{"stringData": map[string]any{"uri": "x"}},
		Patches: []map[string]any{{"fromFieldPath": "metadata.name", "toFieldPath": "metadata.name"}}}
	if got = Allowed([]Found{read, declared}, b); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}
