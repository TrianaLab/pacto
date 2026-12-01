package diff

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

func assertOneNonBreaking(t *testing.T, changes []Change, path string, ct ChangeType, reason string) {
	t.Helper()
	if len(changes) != 1 {
		t.Fatalf("changes = %+v, want one", changes)
	}
	c := changes[0]
	if c.Path != path || c.Type != ct || c.Classification != NonBreaking || !strings.Contains(c.Reason, reason) {
		t.Errorf("change = %+v, want %s %s NON_BREAKING with reason %q", c, path, ct, reason)
	}
}

func TestDiffTemplate(t *testing.T) {
	plugins := func(opt string) *contract.Template {
		return &contract.Template{Plugins: []contract.TemplatePlugin{
			{Name: "dockerfile"},
			{Name: "github-actions", Options: map[string]string{"go-version": opt}},
		}}
	}
	if got := diffTemplate(nil, nil); got != nil {
		t.Errorf("nil/nil = %+v", got)
	}
	if got := diffTemplate(plugins("1.27"), plugins("1.27")); got != nil {
		t.Errorf("unchanged = %+v", got)
	}
	assertOneNonBreaking(t, diffTemplate(nil, plugins("1.27")), "service.template", Added, "becomes a golden path")
	assertOneNonBreaking(t, diffTemplate(&contract.Template{}, nil), "service.template", Removed, "stops being a golden path")
	changes := diffTemplate(plugins("1.26"), plugins("1.27"))
	assertOneNonBreaking(t, changes, "service.template.plugins", Modified, "run only when a person asks")
	if got := changes[0].NewValue.([]string); strings.Join(got, ",") != "dockerfile,github-actions" {
		t.Errorf("new value = %v", got)
	}
}

func TestDiffOrigin(t *testing.T) {
	a := &contract.Origin{Ref: "oci://ghcr.io/acme/http-service:1.0.0", Digest: "sha256:" + strings.Repeat("a", 64)}
	b := &contract.Origin{Ref: a.Ref, Digest: "sha256:" + strings.Repeat("b", 64)}
	const reason = "declared provenance only"
	if got := diffOrigin(nil, nil); got != nil {
		t.Errorf("nil/nil = %+v", got)
	}
	if got := diffOrigin(a, &contract.Origin{Ref: a.Ref, Digest: a.Digest}); got != nil {
		t.Errorf("unchanged = %+v", got)
	}
	added := diffOrigin(nil, a)
	assertOneNonBreaking(t, added, "service.origin", Added, reason)
	if added[0].NewValue != a.Ref+"@"+a.Digest {
		t.Errorf("new value = %v", added[0].NewValue)
	}
	assertOneNonBreaking(t, diffOrigin(a, b), "service.origin", Modified, reason)
	assertOneNonBreaking(t, diffOrigin(a, nil), "service.origin", Removed, reason)
}

func variablesFS(doc string) fstest.MapFS {
	return fstest.MapFS{variablesFile: &fstest.MapFile{Data: []byte(doc)}}
}

func TestDiffVariables(t *testing.T) {
	old := variablesFS(`{"type":"object","properties":{
		"replicas":{"type":"integer","minimum":1,"maximum":5},
		"region":{"type":"string","enum":["eu","us"]},
		"name":{"type":"string","maxLength":30},
		"tier":{"type":"string"},
		"kept":{"type":"string","description":"a"},
		"same":{"type":"string"},
		"gone":{"type":"string"}}}`)
	neu := variablesFS(`{"type":"object","required":["zone","port"],"properties":{
		"replicas":{"type":"integer","minimum":2,"maximum":9},
		"region":{"type":"string","enum":["eu","us","ap"]},
		"name":{"type":"string","maxLength":20},
		"tier":{"type":"integer"},
		"kept":{"type":"string","description":"b"},
		"same":{"type":"string"},
		"zone":{"type":"string"},
		"port":{"type":"integer","default":80},
		"extra":{"type":"string"}}}`)
	got := map[string]Change{}
	for _, c := range Compare(context.Background(), &contract.Contract{}, &contract.Contract{}, old, neu).Changes {
		got[c.Path] = c
	}
	for name, want := range map[string]Classification{
		"replicas": Breaking, "region": NonBreaking, "name": Breaking, "tier": Breaking, "kept": NonBreaking,
		"gone": Breaking, "zone": Breaking, "port": NonBreaking, "extra": NonBreaking,
	} {
		if c, ok := got["service.template.variables."+name]; !ok || c.Classification != want {
			t.Errorf("%s: %+v", name, c)
		}
	}
	if _, ok := got["service.template.variables.same"]; ok || len(got) != 9 {
		t.Errorf("changes %v", got)
	}
	if c := got["service.template.variables.replicas"]; !strings.Contains(c.Reason, "minimum") || !strings.Contains(c.Reason, "ParameterOutOfRange") {
		t.Errorf("reason %q", c.Reason)
	}
	if diffVariables(nil, fstest.MapFS{}) != nil {
		t.Error("no variables on either side")
	}
}

func TestNarrowed(t *testing.T) {
	for name, tc := range map[string]struct {
		o, n map[string]any
		want string
	}{
		"const":      {map[string]any{}, map[string]any{"const": "a"}, "const"},
		"pattern":    {map[string]any{}, map[string]any{"pattern": "^a"}, "pattern"},
		"enum added": {map[string]any{}, map[string]any{"enum": []any{"a"}}, "enum"},
		"min set":    {map[string]any{}, map[string]any{"minimum": 1.0}, "minimum"},
		"max lower":  {map[string]any{"maxItems": 3.0}, map[string]any{"maxItems": 2.0}, "maxItems"},
		"wider":      {map[string]any{"maximum": 3.0}, map[string]any{}, ""},
		"removed":    {map[string]any{}, nil, ""},
	} {
		if got := narrowed(tc.o, tc.n); got != tc.want {
			t.Errorf("%s: %q", name, got)
		}
	}
}
