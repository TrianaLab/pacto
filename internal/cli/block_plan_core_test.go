package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
)

// TestInterfacePlanPrintsItsCore: the text plan of an interface prints the
// core schema it would publish, as pacto_block_plan's files carry it
// (unified audit W27), and the platform map plan prints every reference it
// adds or removes (W26).
func TestInterfacePlanPrintsItsCore(t *testing.T) {
	set := map[string]any{"interface.category": "cache", "interface.family": "keyValue", "interface.conditions": []any{"Ready"},
		"interface.creates":       []any{map[string]any{"group": "example.org"}},
		"core.properties.sizeGiB": map[string]any{"type": "integer", "default": 1, "x-pacto-tier": "tunable"},
		"interface.outputs":       map[string]any{"status": []any{map[string]any{"path": "endpoint", "required": true}}}}
	c := block.Change{Kind: block.KindInterface, Name: "queue", Owner: "platform", Start: &block.Start{Scratch: &block.Scratch{}}, Edit: &block.Edit{Set: set}}
	p, err := app.NewService(nil, nil).BlockKernel().PlanChange(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	core := interfaceCore(p)
	var w bytes.Buffer
	printEnginePlan(&w, p, &app.BlockSeen{})
	if core == "" || !strings.Contains(w.String(), "core schema "+core+":") || !strings.Contains(w.String(), `"sizeGiB"`) {
		t.Fatalf("core %q:\n%s", core, w.String())
	}
	w.Reset()
	printEnginePlan(&w, block.Plan{Detail: app.DocumentPlan{Adds: []block.MapReference{{Kind: block.KindPolicy, Name: "g", At: "ladders.web.gates.a>b"}},
		Removes: []block.MapReference{{Kind: block.KindPolicy, Name: "approval", At: "ladders.web.gates.a>b"}}}}, &app.BlockSeen{})
	if !strings.Contains(w.String(), "adds: policy g at ladders.web.gates.a>b") || !strings.Contains(w.String(), "removes: policy approval at") {
		t.Fatal(w.String())
	}
}
