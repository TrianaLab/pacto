package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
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
	if noCore := (block.Plan{Kind: p.Kind, Declarations: p.Declarations}); interfaceCore(noCore) != "" {
		t.Fatal("a plan that writes no core named one")
	}
	w.Reset()
	printEnginePlan(&w, block.Plan{Detail: app.DocumentPlan{Adds: []block.MapReference{{Kind: block.KindPolicy, Name: "g", At: "ladders.web.gates.a>b"}},
		Removes: []block.MapReference{{Kind: block.KindPolicy, Name: "approval", At: "ladders.web.gates.a>b"}}}}, &app.BlockSeen{})
	if !strings.Contains(w.String(), "adds: policy g at ladders.web.gates.a>b") || !strings.Contains(w.String(), "removes: policy approval at") {
		t.Fatal(w.String())
	}
}

// TestCorrectedNextKeepsTheTrustFile: a corrected pacto block plan next
// step keeps the --trust-file the refused call passed, so it runs as the
// refused call was judged (unified audit W24).
func TestCorrectedNextKeepsTheTrustFile(t *testing.T) {
	cmd := newBlockPlanCommand(app.NewService(nil, nil), viper.New(), defaultDeps())
	if err := cmd.Flags().Set("trust-file", "/tmp/blocks trust.yaml"); err != nil {
		t.Fatal(err)
	}
	r := refusal.New(refusal.ParameterRequired, "values.size", "size is required")
	r.CLI, r.Corrected = "pacto block plan offering/pg --set values.size=<size>", true
	p := block.Plan{Refusals: []refusal.Refusal{*r}}
	keepJudgingFlags(cmd, &p, &p.Refusals[0])
	if got := p.Refusals[0].CLI; got != "pacto block plan offering/pg --set values.size=<size> --trust-file '/tmp/blocks trust.yaml'" {
		t.Fatal(got)
	}
}

// TestInterfaceCoreOnlyOfAnInterface: a plan of another kind, or one whose
// declarations do not parse, writes no core.
func TestInterfaceCoreOnlyOfAnInterface(t *testing.T) {
	for _, p := range []block.Plan{{Kind: block.KindService}, {Kind: block.KindInterface, Declarations: []byte("{")}} {
		if core := interfaceCore(p); core != "" {
			t.Errorf("%s plan: core %q", p.Kind, core)
		}
	}
}

// TestPrintFieldSaysWhoSetsIt: a field's line names who sets it and its
// tier.
func TestPrintFieldSaysWhoSetsIt(t *testing.T) {
	var w bytes.Buffer
	printField(&w, block.FieldDetail{Path: "values.size", Type: "integer", Owner: "platform", Tier: "tunable", Reference: "r"})
	if !strings.HasPrefix(w.String(), "values.size  integer  set by platform  tier tunable\n") {
		t.Fatal(w.String())
	}
}
