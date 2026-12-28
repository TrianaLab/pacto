package producer

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func parsed(t *testing.T, name string) Doc {
	t.Helper()
	d, err := Parse(fixture(t, name))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// at is the code and path of each refusal.
func at(rs []refusal.Refusal) []string {
	var out []string
	for _, r := range rs {
		out = append(out, string(r.Code)+"@"+r.Path)
	}
	return out
}

func TestProducerDocClosed(t *testing.T) {
	var doc any
	if err := json.Unmarshal(SchemaBytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if open := schemax.OpenPaths(doc); len(open) > 0 {
		t.Fatalf("open paths %v", open)
	}
}

// TestProducerSchemaMatchesDoc: every field the schema admits lands in Doc,
// so Parse drops nothing the schema let through.
func TestProducerSchemaMatchesDoc(t *testing.T) {
	d := parsed(t, "provider.yaml")
	if d.Spec.Identity[0].Principal == "" || d.Spec.Identity[1].SecretRef == "" || d.Spec.Install[0].Identity == "" || d.Spec.Dependencies[0].Type != TypeProvider {
		t.Fatalf("%+v", d)
	}
	d.Spec.Hosted = &Hosted{Base: "own", Files: []string{"a"}}
	var got struct {
		Spec map[string]any `json:"spec"`
	}
	j, _ := json.Marshal(d)
	_ = json.Unmarshal(j, &got)
	var schema struct {
		Properties struct {
			Spec struct {
				Properties map[string]any `json:"properties"`
			} `json:"spec"`
		} `json:"properties"`
	}
	_ = json.Unmarshal(SchemaBytes(), &schema)
	for k := range schema.Properties.Spec.Properties {
		if _, ok := got.Spec[k]; !ok {
			t.Errorf("schema property spec.%s has no Doc field", k)
		}
	}
}

func TestProducerParseBoundsChargedFirst(t *testing.T) {
	big := make([]byte, MaxBytes+1)
	big[0] = '{' // not YAML a decoder would accept: only the size answers
	if _, err := Parse(big); err == nil || !strings.Contains(err.Error(), "at most") {
		t.Fatal(err)
	}
	if _, err := Parse(fixture(t, "oversized-hosted.yaml")); err == nil || !strings.Contains(err.Error(), "maxItems") {
		t.Fatal(err)
	}
	for in, want := range map[string]string{
		"a: [":                           "producer.yaml",
		"kind: Producer\n---\nkind: x\n": "more than one document",
		"version: .inf":                  "unsupported value",
		"kind: Producer\nextra: 1\n":     "additional properties",
	} {
		if _, err := Parse([]byte(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", in, err)
		}
	}
}

func TestProducerFixturesCheckClean(t *testing.T) {
	for _, name := range []string{"provider.yaml", "function.yaml", "configuration.yaml", "chart.yaml", "hosted.yaml"} {
		if got := Check(parsed(t, name)); len(got) > 0 {
			t.Errorf("%s: %v", name, at(got))
		}
	}
}

func TestProducerPackageMustBeDigestPinned(t *testing.T) {
	got := Check(parsed(t, "tag-only.yaml"))
	if !slices.Equal(at(got), []string{"BlockRefNotPinned@spec.package"}) || !strings.Contains(got[0].Message, "@sha256") {
		t.Fatal(at(got))
	}
}

func TestProducerDependenciesPinnedAndListed(t *testing.T) {
	if got := at(Check(parsed(t, "unpinned-dependency.yaml"))); !slices.Equal(got, []string{"BlockRefNotPinned@spec.dependencies[0].package"}) {
		t.Fatal(got)
	}
	if _, err := Parse([]byte("kind: Producer\nname: p\nversion: 1.0.0\nspec: {type: provider, dependencies: [{type: provider}]}\n")); err == nil {
		t.Fatal("a dependency names its package")
	}
}

func TestProducerTypeAndPackageAgree(t *testing.T) {
	hosted, provider := parsed(t, "hosted.yaml"), parsed(t, "provider.yaml")
	for _, c := range []struct {
		want string
		doc  func() Doc
	}{
		{"ContractInvalid@spec.package", func() Doc { d := hosted; d.Spec.Package = provider.Spec.Package; return d }},
		{"ParameterRequired@spec.hosted", func() Doc { d := hosted; d.Spec.Hosted = nil; return d }},
		{"ContractInvalid@spec.hosted", func() Doc { d := provider; d.Spec.Hosted = hosted.Spec.Hosted; return d }},
		{"ContractInvalid@spec.package", func() Doc { d := provider; d.Spec.Package = ""; return d }},
		{"ContractInvalid@version", func() Doc { d := provider; d.Version = "v1"; return d }},
	} {
		if got := at(Check(c.doc())); !slices.Equal(got, []string{c.want}) {
			t.Errorf("%s: %v", c.want, got)
		}
	}
}

func TestProducerInstallNeedsAMember(t *testing.T) {
	d := parsed(t, "chart.yaml")
	d.Spec.Install = nil
	if got := at(Check(d)); !slices.Equal(got, []string{"ParameterRequired@spec.install"}) {
		t.Fatal(got)
	}
	d = parsed(t, "provider.yaml")
	d.Spec.Identity[1].SecretRef = ""
	if got := at(Check(d)); !slices.Equal(got, []string{"ParameterRequired@spec.identity[1].secretRef"}) {
		t.Fatal(got)
	}
}

// TestProducerIdentityHasNoCredentialField: an identity names a principal
// and at most a reference; no field can carry a key, token or password.
func TestProducerIdentityHasNoCredentialField(t *testing.T) {
	for _, typ := range []reflect.Type{reflect.TypeFor[Identity](), reflect.TypeFor[Spec](), reflect.TypeFor[Install]()} {
		for f := range typ.Fields() {
			n := strings.ToLower(f.Name)
			if strings.Contains(n, "key") || strings.Contains(n, "token") || strings.Contains(n, "password") || strings.Contains(n, "credential") ||
				n == "secret" || n == "secretvalue" {
				t.Errorf("%s.%s may carry a credential", typ.Name(), f.Name)
			}
		}
	}
}

func TestProducerRepositoryAndWrites(t *testing.T) {
	if got := Repository("reg.io/acme", "provider-aws"); got != "reg.io/acme/platform/producers/provider-aws" {
		t.Fatal(got)
	}
	if len(Writes()) != 6 || MediaType != "application/vnd.pacto.producer.v1+yaml" {
		t.Fatal(Writes())
	}
	for repo, want := range map[string]bool{Repository("reg.io/acme", "provider-aws"): true, "reg.io/acme/provider-aws": false, "reg.io/platform/producers/x/y": false} {
		if IsRepository(repo) != want {
			t.Error(repo)
		}
	}
}

func TestRemovalRoundTrips(t *testing.T) {
	for _, a := range []string{"delete", "retire"} {
		if got := Removal(map[string][]byte{RemovalFile: RemovalYAML(a)}); got != a {
			t.Error(a, got)
		}
	}
	for _, files := range []map[string][]byte{nil, {RemovalFile: []byte("action: edit\n")}, {RemovalFile: []byte("action: delete")}} {
		if got := Removal(files); got != "" {
			t.Error(files, got)
		}
	}
}

func TestDraftVersion(t *testing.T) {
	for _, c := range []struct{ change, pkg, head, want string }{
		{"2.0.0", "x.io/a:v1.0.0@sha256:1", "0.1.0", "2.0.0"},
		{"", "x.io/a:v1.0.0@sha256:1", "0.1.0", "1.0.0"},
		{"", "x.io/a@sha256:1", "0.1.0", "0.1.0"},
		{"", "", "0.1.0", "0.1.0"},
	} {
		if got := DraftVersion(c.change, c.pkg, c.head); got != c.want {
			t.Errorf("DraftVersion(%q, %q, %q) = %q, want %q", c.change, c.pkg, c.head, got, c.want)
		}
	}
}
