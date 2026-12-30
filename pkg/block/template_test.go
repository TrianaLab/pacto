package block

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

func TestSensitiveTemplateFile(t *testing.T) {
	for name, want := range map[string]bool{
		".github/workflows/ci.yaml": true, ".GitHub/Actions/x/action.yml": true, ".gitlab-ci.yml": true, "CODEOWNERS": true,
		".github/CODEOWNERS": true, "Dockerfile": true, "build/Dockerfile.prod": true, "app.dockerfile": true, "Containerfile": true,
		"Jenkinsfile": true, ".circleci/config.yml": true, "README.md": false,
		// Files a tool runs on clone, open or commit: a dev container (its
		// commands get the repository's codespace secrets), editor tasks,
		// git hooks, direnv, pre-commit, submodule URLs, package registries.
		".devcontainer/devcontainer.json": true, ".devcontainer.json": true, ".vscode/tasks.json": true, ".husky/pre-commit": true,
		".envrc": true, ".pre-commit-config.yaml": true, ".gitmodules": true, ".npmrc": true, ".yarnrc": true, ".yarnrc.yml": true, "docs/.envrc": true, "deploy/values.yaml": false, "sub/.gitlab-ci.yml": false,
		// Gitea, Forgejo, Semaphore, AppVeyor, Cirrus and Bitrise run with
		// repository secrets too (p12-independent F11).
		".gitea/workflows/ci.yml": true, ".gitea/actions/a/action.yml": true, ".forgejo/workflows/release.yml": true, ".forgejo/actions/a/action.yml": true,
		".semaphore/semaphore.yml": true, "appveyor.yml": true, ".appveyor.yml": true, ".cirrus.yml": true, "bitrise.yml": true, ".bitrise.yml": true,
		// A skeleton's file is judged where its skeleton copies it (F10).
		"skeletons/go/.github/workflows/pr.yml": true, "skeletons/go/.gitlab-ci.yml": true, "skeletons/go/main.go": false, "skeletons/.gitlab-ci.yml": false,
	} {
		if got := SensitiveTemplateFile(name, nil); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
	for data, want := range map[string]bool{"token: ${{ secrets.TOKEN }}": true, "valueFrom:\n  secretKeyRef: {name: a}": true, "envFrom:\n- secretRef: {name: a}": true, "replicas: 2": false} {
		if got := SensitiveTemplateFile("deploy/app.yaml", []byte(data)); got != want {
			t.Errorf("%q: %v", data, got)
		}
	}
}

func TestCheckTemplatePath(t *testing.T) {
	for name, ok := range map[string]bool{"a/b.yaml": true, "../x": false, "/etc/passwd": false, "a/../../x": false, `a\b`: false, ".": false, "": false,
		".git/config": false, "sub/.GIT/HEAD": false, "x/.git": false, ".github/x": true, "a.git/b": true} {
		if err := CheckTemplatePath(name); (err == nil) != ok {
			t.Errorf("%q: %v", name, err)
		}
	}
}

// variables is a closed variables schema: replicas renders into a YAML and
// a JSON file, region into pacto.yaml.
func variables() schemax.Doc {
	return schemax.Doc{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"replicas": map[string]any{"type": "integer", "minimum": 1.0, "maximum": 5.0, "default": 2.0, schemax.TierKeyword: schemax.TierTunable,
			RendersKeyword: []any{"deploy/values.yaml#/replicas", "deploy/app.json#/spec/0/n"}},
		"region": map[string]any{"type": "string", "enum": []any{"eu", "us"}, schemax.TierKeyword: schemax.TierTunable,
			RendersKeyword: []any{"pacto.yaml#/service/summary"}},
	}}
}

func templateFiles() map[string][]byte {
	return map[string][]byte{
		"deploy/values.yaml": []byte("# replicas of the service\nreplicas: 1 # one\nname: x\n"),
		"deploy/app.json":    []byte(`{"spec":[{"n":1}]}`),
		"pacto.yaml":         []byte("service:\n  summary: none\n"),
	}
}

func TestRenderVariables(t *testing.T) {
	files := templateFiles()
	out, refused := RenderVariables(files, variables(), map[string]any{"region": "us"})
	if len(refused) > 0 {
		t.Fatal(refused)
	}
	if got := string(out["deploy/values.yaml"]); got != "# replicas of the service\nreplicas: 2 # one\nname: x\n" {
		t.Errorf("yaml %q", got)
	}
	if got := string(out["deploy/app.json"]); got != "{\n  \"spec\": [\n    {\n      \"n\": 2\n    }\n  ]\n}\n" {
		t.Errorf("json %q", got)
	}
	if got := string(out["pacto.yaml"]); got != "service:\n  summary: us\n" {
		t.Errorf("pacto.yaml %q", got)
	}
	if string(files["deploy/values.yaml"]) != "# replicas of the service\nreplicas: 1 # one\nname: x\n" {
		t.Error("the golden path's files changed")
	}
	// region has no default and no value: its field stays.
	out, _ = RenderVariables(files, variables(), nil)
	if string(out["pacto.yaml"]) != "service:\n  summary: none\n" {
		t.Errorf("pacto.yaml %q", out["pacto.yaml"])
	}
}

func TestRenderVariablesRefusesWhatSetsNothing(t *testing.T) {
	files := templateFiles()
	files["README.md"] = []byte("hi")
	files["bad.yaml"] = []byte(":\n- [")
	files["bad.json"] = []byte("{")
	for target, want := range map[string]string{
		"missing.yaml#/a":             "holds no file missing.yaml",
		"../x.yaml#/a":                "no path a golden path may write",
		"README.md#/a":                "no YAML or JSON file",
		"deploy/values.yaml#a":        "no JSON pointer",
		"deploy/values.yaml#/nope":    "no field nope",
		"deploy/values.yaml#/name/x":  "no field name/x",
		"deploy/app.json#/spec/7":     "no field 7",
		"deploy/app.json#/nope":       "no field nope",
		"deploy/app.json#/spec/0/n/x": "no field x",
		"bad.yaml#/a":                 "no YAML document",
		"bad.json#/a":                 "is no JSON",
		"deploy/app.json#/sp~1ec":     "no field sp/ec",
	} {
		doc := schemax.Doc{"type": "object", "properties": map[string]any{"v": map[string]any{"type": "integer", "default": 1.0, RendersKeyword: []any{target, 7.0}}}}
		_, refused := RenderVariables(files, doc, nil)
		if len(refused) != 1 || refused[0].Code != refusal.ParameterNotDeclared || refused[0].Path != "variables.v" || !strings.Contains(refused[0].Message, want) {
			t.Errorf("%s: %v", target, refused)
		}
	}
	if err := renderInto(map[string][]byte{"a.yaml": []byte("[1]")}, "a.yaml#/0", 2); err != nil {
		t.Error(err)
	}
}

func TestCheckVariables(t *testing.T) {
	got, notes := CheckVariables(variables(), map[string]any{"replicas": 9, "zone": "a"})
	if len(got) != 2 || got[0].Code != refusal.ParameterOutOfRange || got[0].Path != "variables.replicas" || got[1].Code != refusal.ParameterNotDeclared || got[1].Path != "variables.zone" {
		t.Fatalf("%+v", got)
	}
	if notes != nil {
		t.Fatal(notes)
	}
	if got, _ := CheckVariables(variables(), map[string]any{"replicas": 3}); got != nil {
		t.Fatal(got)
	}
	// A variable closed against an installation list is unknown here.
	doc := schemax.Doc{"type": "object", "additionalProperties": false, "properties": map[string]any{"host": map[string]any{"type": "string", schemax.AllowedKeyword: schemax.AllowedDomains}}}
	if got, notes := CheckVariables(doc, map[string]any{"host": "a.example"}); got != nil || len(notes) != 1 || notes[0].Code != refusal.AllowedListUnchecked || notes[0].Path != "variables.host" {
		t.Fatal(got, notes)
	}
}

// TestCheckVariablesNamesTheVariables: a value no variable declares is
// refused in the golden path's own words, naming the variables it takes,
// never as an offering's parameter.
func TestCheckVariablesNamesTheVariables(t *testing.T) {
	doc := schemax.Doc{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"requestsPerMinute": map[string]any{"type": "integer"}, "warmPoolSize": map[string]any{"type": "integer"}}}
	got, _ := CheckVariables(doc, map[string]any{"model": map[string]any{"requestsPerMinute": 120}})
	if len(got) != 1 || got[0].Code != refusal.ParameterNotDeclared || got[0].Path != "variables.model" ||
		got[0].Message != "The name model is not a variable of this golden path: its variables are requestsPerMinute, warmPoolSize." ||
		!strings.Contains(got[0].CLI, "requestsPerMinute, warmPoolSize") || strings.Contains(got[0].CLI, "offering") {
		t.Fatalf("%+v", got)
	}
}

func TestGoldenPathVariablesAreItsParameters(t *testing.T) {
	c := &contract.Contract{PactoVersion: "2.5", Service: contract.Service{Name: "http", Version: "1.0.0", Template: &contract.Template{}}}
	files := templateFiles()
	files[VariablesFile] = []byte(`{"type":"object","additionalProperties":false,"properties":{"replicas":{"type":"integer","x-pacto-renders":["deploy/values.yaml#/replicas"]}}}`)
	b := FromBundle(Ref{}, c, files)
	if b.Kind != KindGoldenPath || b.Params["properties"] == nil {
		t.Fatalf("%+v", b)
	}
	if at, ok := templateBindings(b, "replicas"); !ok || at != "deploy/values.yaml#/replicas" {
		t.Fatal(at, ok)
	}
	if _, ok := templateBindings(b, "zone"); ok {
		t.Fatal("zone bound")
	}
	if b := FromBundle(Ref{}, c, templateFiles()); b.Params != nil {
		t.Fatal("a golden path with no variables file has parameters")
	}
}

func TestVariablesCheck(t *testing.T) {
	b := Block{Kind: KindGoldenPath, Files: templateFiles(), Params: variables()}
	if got := variablesCheck(context.Background(), nil, b); got != nil {
		t.Fatal(got)
	}
	// A variable rendering into a field whose values already hold every
	// probe changes nothing; one with a single value is not judged.
	b.Params = schemax.Doc{"type": "object", "properties": map[string]any{
		"same":  map[string]any{"type": "integer", "minimum": 1.0, "maximum": 1.0, "enum": []any{1.0}, RendersKeyword: []any{"deploy/values.yaml#/replicas"}},
		"flat":  map[string]any{"type": "string", "enum": []any{"a", "b"}, RendersKeyword: []any{}},
		"one":   map[string]any{"type": "string", "default": "x", RendersKeyword: []any{"deploy/values.yaml#/name"}},
		"wrong": map[string]any{"type": "string", "default": "x", RendersKeyword: []any{"nope.yaml#/a"}},
	}}
	got := variablesCheck(context.Background(), nil, b)
	if len(got) != 2 || got[0].Path != "variables.flat" || !strings.Contains(got[0].Message, "changes nothing") ||
		got[1].Path != "variables.wrong" || !strings.Contains(got[1].Message, "Variable wrong renders into nope.yaml") {
		t.Fatalf("%+v", got)
	}
}

// TestVariablesNeverChooseALanguageOrOffering (DM-10): a golden path's
// variable named for a language, a skeleton, an offering or a bundled
// configuration, or whose values name a skeleton or a bundled offering, is
// ContractInvalid; the language is a skeleton and the offering a bundle.
func TestVariablesNeverChooseALanguageOrOffering(t *testing.T) {
	files := map[string][]byte{"pacto.yaml": []byte("pactoVersion: \"2.6\"\nservice:\n  name: p\n  version: 1.0.0\n  owner: {team: t}\n" +
		"  template:\n    skeletons: [{id: go, ref: skeletons/go}]\nconfigurations:\n  - name: database\n    ref: oci://reg.io/catalog/postgresql:1.0.0\n    required: true\n"),
		"values.yaml": []byte("a: 1\nb: 1\nc: 1\nd: 1\ne: 1\n")}
	leaf := func(f string, enum ...any) map[string]any {
		return map[string]any{"type": "string", "enum": enum, RendersKeyword: []any{"values.yaml#/" + f}}
	}
	b := Block{Kind: KindGoldenPath, Files: files, Params: schemax.Doc{"type": "object", "properties": map[string]any{
		"language": leaf("a", "x", "y"), "Database": leaf("b", "x", "y"), "runtime": leaf("c", "go", "rust"), "store": leaf("d", "postgresql", "mysql"), "tier": leaf("e", "x", "y"),
	}}}
	var paths []string
	for _, r := range relationVariables(b) {
		if r.Code != refusal.ContractInvalid {
			t.Fatal(r)
		}
		paths = append(paths, r.Path)
	}
	if !slices.Equal(paths, []string{"variables.Database", "variables.language", "variables.runtime", "variables.store"}) {
		t.Fatal(paths)
	}
	if got := variablesCheck(t.Context(), nil, b); len(got) != 4 {
		t.Fatal(got)
	}
	b.Files = map[string][]byte{"pacto.yaml": []byte("not: [a contract")}
	if got := relationVariables(b); got != nil {
		t.Fatal(got)
	}
}

func TestSetField(t *testing.T) {
	files := map[string][]byte{"pacto.yaml": []byte("service:\n  # where it came from\n  origin: {ref: a, digest: b}\n")}
	if err := SetField(files, "pacto.yaml#/service/origin", map[string]any{"ref": "c", "digest": "d"}); err != nil {
		t.Fatal(err)
	}
	if got := string(files["pacto.yaml"]); !strings.Contains(got, "# where it came from") || !strings.Contains(got, "ref: c") {
		t.Fatal(got)
	}
}
