package tasks

import (
	"reflect"
	"testing"
)

// TestParseCall: the one call grammar reads quoted and bare keys, a bare
// key as its placeholder, nested objects and arrays, placeholders whole,
// several calls in prose, and refuses arguments that do not close.
func TestParseCall(t *testing.T) {
	got, err := ParseCall(`pacto_block_plan {kind: service, name, edit: {"service.lifecycle.deprecated": <YYYY-MM-DD>, add: [1, "x", true]}}, or pacto_block_list then pacto_fleet_get {"id":"<ask the person>"}`)
	if err != nil {
		t.Fatal(err)
	}
	want := []Call{
		{"pacto_block_plan", map[string]any{"kind": "service", "name": "<name>", "edit": map[string]any{"service.lifecycle.deprecated": "<YYYY-MM-DD>", "add": []any{1.0, "x", true}}}},
		{"pacto_block_list", nil},
		{"pacto_fleet_get", map[string]any{"id": "<ask the person>"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v", got)
	}
	if _, err := ParseCall(`pacto_x {a: [1, 2}`); err == nil {
		t.Error("an unclosed array parsed")
	}
	if LeadingTool("pacto_block_plan, then pacto_check") != "pacto_block_plan" || LeadingTool("run pacto_check") != "" {
		t.Error("the leading tool")
	}
}
