package refusaltest

import (
	"reflect"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// TestFillCall: every placeholder at any depth is filled, a whole one as
// JSON when the fill reads as JSON, one with no fill kept.
func TestFillCall(t *testing.T) {
	fill := func(n string) string { return map[string]string{"n": "3", "service": "payments"}[n] }
	got := FillCall(tasks.Call{Tool: "pacto_x", Args: map[string]any{"a": "<n>", "b": []any{"svc <service>", map[string]any{"c": "<other>"}}}}, fill)
	want := tasks.Call{Tool: "pacto_x", Args: map[string]any{"a": 3.0, "b": []any{"svc payments", map[string]any{"c": "<other>"}}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v", got)
	}
}

// TestFillText: a placeholder with a fill is filled, one with none kept.
func TestFillText(t *testing.T) {
	fill := func(n string) string { return map[string]string{"service": "payments"}[n] }
	if FillText("pacto delivery get <operation> --service <service>", fill) != "pacto delivery get <operation> --service payments" {
		t.Error("FillText")
	}
}
