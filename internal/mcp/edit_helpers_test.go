package mcp

import (
	"reflect"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// TestDependencyEntryShapes: an external dependency with no ref keeps its
// version and identity; one with a ref carries external and identity as
// given, for validation to judge.
func TestDependencyEntryShapes(t *testing.T) {
	got := dependencyEntry(DependencyInput{Name: "stripe", External: true, Version: "2024-06", Identity: "https://api.stripe.com"})
	if got["identity"] != "https://api.stripe.com" || got["version"] != "2024-06" || got["external"] != true {
		t.Errorf("no ref: %v", got)
	}
	got = dependencyEntry(DependencyInput{Name: "pg", Ref: "oci://r/pg:1.0.0", External: true, Identity: "postgres://db:5432"})
	if got["ref"] != "oci://r/pg:1.0.0" || got["external"] != true || got["identity"] != "postgres://db:5432" || got["compatibility"] != contract.CompatibilityUnknown {
		t.Errorf("with a ref: %v", got)
	}
}

// TestDependencyEntryRequiredDefault: a dependency added with no required
// keeps the schema's default, true, and false only when given (flow audit C18).
func TestDependencyEntryRequiredDefault(t *testing.T) {
	no := false
	for _, c := range []struct {
		in   DependencyInput
		want bool
	}{
		{DependencyInput{Ref: "oci://r/pg:1.0.0"}, true},
		{DependencyInput{Name: "stripe", External: true, Version: "v1"}, true},
		{DependencyInput{Ref: "oci://r/pg:1.0.0", Required: &no}, false},
	} {
		if got := dependencyEntry(c.in)["required"]; got != c.want {
			t.Errorf("%+v: required %v", c.in, got)
		}
	}
}

// TestSetTemplate: plugins set service.template and clear removes it.
func TestSetTemplate(t *testing.T) {
	svc := map[string]any{}
	if msg := setTemplate(svc, TemplateInput{Plugins: []contract.TemplatePlugin{{Name: "dockerfile"}}}); msg != "set service template with 1 plugins" || svc["template"] == nil {
		t.Errorf("%s %v", msg, svc)
	}
	if msg := setTemplate(svc, TemplateInput{Clear: true}); msg != "removed service template" || svc["template"] != nil {
		t.Errorf("%s %v", msg, svc)
	}
	tmpl := TemplateInput{Clear: true}
	if changes := applyServiceEdits(map[string]any{"service": map[string]any{"template": map[string]any{}}}, EditInput{Template: &tmpl}); !slices.Contains(changes, "removed service template") {
		t.Errorf("edit: %v", changes)
	}
}

// TestRemoveExternalDependencyByName: an external dependency with no ref is
// removed by its name.
func TestRemoveExternalDependencyByName(t *testing.T) {
	m := map[string]any{"dependencies": []any{map[string]any{"name": "stripe", "external": true}, map[string]any{"name": "pg", "ref": "oci://r/pg:1.0.0"}}}
	if changes := removeDependencies(m, []string{"stripe"}); !reflect.DeepEqual(changes, []string{`removed dependency "stripe"`}) || len(m["dependencies"].([]any)) != 1 {
		t.Errorf("%v %v", changes, m)
	}
}

// TestSummarizeDependenciesWithoutRef: an external dependency and one by
// name read with what they are.
func TestSummarizeDependenciesWithoutRef(t *testing.T) {
	s := summarizeContract(&contract.Contract{Service: contract.Service{Name: "x"}, Dependencies: []contract.Dependency{
		{Name: "stripe", External: true, Version: "2024-06"}, {Name: "ledger", Compatibility: "^1.0.0"}}})
	if len(s.Dependencies) != 2 || s.Dependencies[0] != "stripe (external 2024-06)" || s.Dependencies[1] != "ledger (by name, compatibility ^1.0.0)" {
		t.Errorf("%v", s.Dependencies)
	}
}

// TestOwnerWarningsBareTeam: a bare team name warns about nothing.
func TestOwnerWarningsBareTeam(t *testing.T) {
	if w := ownerWarnings("billing"); w != nil {
		t.Errorf("%v", w)
	}
}

// TestInputSchemaPattern: a property's pattern is declared.
func TestInputSchemaPattern(t *testing.T) {
	s := inputSchema(map[string]property{"v": {Type: "string", Pattern: "^[0-9]+$"}}, []string{"v"})
	if p := s["properties"].(map[string]any)["v"].(map[string]any); p["pattern"] != "^[0-9]+$" {
		t.Errorf("%v", p)
	}
}

// TestOffersParametersSkipsRefOnly: a configuration with no schema of its
// own declares no parameter (flow audit B15).
func TestOffersParametersSkipsRefOnly(t *testing.T) {
	if offersParameters(fstest.MapFS{}, &contract.Contract{Configurations: []contract.Configuration{{Name: "shared"}}}) {
		t.Fatal("a ref-only configuration offers no parameter")
	}
}
