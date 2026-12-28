package mcp

import (
	"reflect"
	"testing"

	"github.com/trianalab/pacto/v5/internal/app"
)

// undocumented is every JSON field reachable from struct t (through the
// structs its fields hold) that has no doc tag, as Type.field.
func undocumented(t reflect.Type, seen map[reflect.Type]bool) []string {
	if seen[t] {
		return nil
	}
	seen[t] = true
	var out []string
	for _, f := range docFields(t) {
		if f.doc == "" {
			out = append(out, t.Name()+"."+f.name)
		}
		if inner := structOf(f.typ); inner != nil {
			out = append(out, undocumented(inner, seen)...)
		}
	}
	return out
}

// TestBlockFieldsAreExplainedToAgents (AX): every field of a block an agent
// receives from pacto_block_get (app.BlockView and the structs it holds:
// needs, serves, produces, requires) is explained where the agent reads it,
// the tool's output schema, so a field never reaches an agent unexplained
// whatever the tool description's budget leaves out.
func TestBlockFieldsAreExplainedToAgents(t *testing.T) {
	if missing := undocumented(reflect.TypeFor[app.BlockView](), map[reflect.Type]bool{}); len(missing) > 0 {
		t.Errorf("block fields an agent receives with no doc tag, so its output schema explains nothing: %v", missing)
	}
	props := blockGetOutputSchema()["properties"].(map[string]any)
	for _, f := range docFields(reflect.TypeFor[app.BlockView]()) {
		p, _ := props[f.name].(map[string]any)
		if d, _ := p["description"].(string); d == "" {
			t.Errorf("pacto_block_get's output schema explains no %s", f.name)
		}
	}
	needs := props["needs"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
	if d, _ := needs["offering"].(map[string]any)["description"].(string); d == "" {
		t.Errorf("a need's offering is not explained: %v", needs)
	}
}

// TestBlockFieldsAreExplainedToAgentsDetects: the check finds an
// undocumented field, nested too, and passes a documented one.
func TestBlockFieldsAreExplainedToAgentsDetects(t *testing.T) {
	type inner struct {
		A string `json:"a" doc:"a"`
		B string `json:"b"`
	}
	type outer struct {
		X  string  `json:"x" doc:"x"`
		In []inner `json:"in" doc:"in"`
	}
	if got := undocumented(reflect.TypeFor[outer](), map[reflect.Type]bool{}); len(got) != 1 || got[0] != "inner.b" {
		t.Fatalf("undocumented = %v, want [inner.b]", got)
	}
}

// TestDocSchemaNestsAndSkips: a struct field (never a slice) is described
// by its own properties, a field JSON never writes (json:"-", unexported)
// is left out, and a field with no json name reads by its Go name.
func TestDocSchemaNestsAndSkips(t *testing.T) {
	type leaf struct {
		V string `json:"v" doc:"v"`
	}
	type root struct {
		One    leaf   `json:"one" doc:"one"`
		Hidden string `json:"-"`
		quiet  string //nolint:unused // a field JSON never writes, read by reflection only
		Plain  string `doc:"plain"`
	}
	_ = root{}.quiet
	props := docSchema(reflect.TypeFor[root]())["properties"].(map[string]any)
	one, _ := props["one"].(map[string]any)
	if v, _ := one["properties"].(map[string]any)["v"].(map[string]any); v["description"] != "v" || one["items"] != nil {
		t.Errorf("a struct field = %v, want its own properties", one)
	}
	if _, ok := props["Hidden"]; ok || len(props) != 2 || props["Plain"] == nil {
		t.Errorf("properties = %v, want one and Plain only", props)
	}
}
