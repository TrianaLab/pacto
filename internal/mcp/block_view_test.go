package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// notePlanner plans every change with a note, so the view carries notes.
type notePlanner struct{}

func (notePlanner) Plan(_ context.Context, c block.Change) (block.Plan, error) {
	return block.Plan{Declarations: []byte("x\n"), IntentDigest: "sha256:" + c.Name,
		Notes: []block.Note{{Code: refusal.AllowedListUnchecked, Path: "host", Message: "allowed list not read"}}}, nil
}

func (notePlanner) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return block.Ref{}, nil
}

// pacto_block_plan answers the plan view pacto block plan -o json prints,
// field for field (the change, notes and the engine's own plan included),
// and a wrap source's secret value never reaches it.
func TestBlockPlanViewParity(t *testing.T) {
	k := block.NewKernel(block.Options{Planners: map[block.Kind]block.Planner{block.KindService: notePlanner{}}})
	seen := &app.BlockSeen{Environment: &app.EnvironmentPlan{}}
	caller := func(ctx context.Context, _ block.Change, _ block.Approval) (context.Context, error) {
		return app.WithBlockCaller(ctx, app.BlockCaller{Seen: seen}), nil
	}
	server := newBareServer("test", mcpsdk.ServerOptions{})
	registerBlockTools(server, &BlockMode{Kernel: k, Writes: true, Caller: caller}, &blockPlans{plans: map[string]block.Plan{}})
	s := catalogSession(t, server)
	wrap := map[string]any{"kind": "helm", "name": "web", "chart": "web",
		"values":  map[string]any{"auth": map[string]any{"password": "hunter2"}, "replicaCount": 2},
		"choices": []any{map[string]any{"path": "replicaCount", "tier": "tunable"}}}
	args := map[string]any{"kind": "service", "name": "web", "start": map[string]any{"wrap": wrap}}
	res := blockCall(t, s, "pacto_block_plan", args)
	got := contentText(res)
	if res.IsError || strings.Contains(got, "hunter2") {
		t.Fatalf("the MCP plan view carries the secret or failed: %s", got)
	}
	var ca block.ChangeArgs
	raw, _ := json.Marshal(args)
	_ = json.Unmarshal(raw, &ca)
	c, err := ca.Change()
	if err != nil {
		t.Fatal(err)
	}
	p, err := k.PlanChange(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	view := app.BlockPlanView(p, seen)
	for i := range view.Next {
		view.Next[i].Agent = "" // over MCP the agent's step is the tool call beside it (unified audit R13-36)
	}
	want, _ := json.Marshal(view)
	var gotM, wantM map[string]any
	_ = json.Unmarshal([]byte(got), &gotM)
	_ = json.Unmarshal(want, &wantM)
	delete(gotM, "impactAsOf") // two plans read who they reach at two times
	delete(wantM, "impactAsOf")
	gb, _ := json.Marshal(gotM)
	wb, _ := json.Marshal(wantM)
	if string(gb) != string(wb) {
		t.Fatalf("MCP view\n%s\nCLI view\n%s", gb, wb)
	}
	for _, field := range []string{"change", "notes", "environment"} {
		if _, ok := gotM[field]; !ok {
			t.Errorf("the MCP plan view has no %q", field)
		}
	}
}
