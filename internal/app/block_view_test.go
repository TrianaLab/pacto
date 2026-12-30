package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// TestRedactedChange: a wrap start's sensitive values are redacted and the
// change it came from keeps them; a change with no wrap start is itself.
func TestRedactedChange(t *testing.T) {
	plain := block.Change{Kind: block.KindService, Name: "orders"}
	if got := redactedChange(plain); got.Name != "orders" || got.Start != nil {
		t.Fatalf("%+v", got)
	}
	w := &block.WrapSource{Kind: "helm", Name: "pg", Values: map[string]any{"auth": map[string]any{"password": "hunter2"}},
		Choices: []block.WrapChoice{{Path: "auth.password", Tier: "tunable", Sensitive: true}}}
	got := redactedChange(block.Change{Kind: block.KindOffering, Start: &block.Start{Wrap: w}})
	data, _ := json.Marshal(got.Start.Wrap.Values)
	if strings.Contains(string(data), "hunter2") || w.Values["auth"].(map[string]any)["password"] != "hunter2" {
		t.Fatalf("redacted %s, source %v", data, w.Values)
	}
}

// TestBlockPlanNext: a change a preview runs is followed by publish and
// preview, any other by publish alone, and a plan with no digest or one that needs
// a person by nothing; the plan view carries the same steps. The preview
// step names the values vcluster requires (its class has no default), so
// it runs as suggested (cold test r18 R18-3).
func TestBlockPlanNext(t *testing.T) {
	svc := block.Plan{Kind: block.KindService, IntentDigest: "sha256:a", Change: block.Change{Kind: block.KindService, Start: &block.Start{Scratch: &block.Scratch{}}}}
	if n := BlockPlanNext(svc); len(n) != 2 || n[1].Command != "pacto block preview --plan plan.json --values '"+block.PreviewValuesJSON+"'" ||
		fmt.Sprint(n[1].Arguments["preview"]) != "map[values:map[class:vcluster-small]]" || n[0].Arguments["intent_digest"] != "sha256:a" {
		t.Fatalf("%+v", n)
	}
	if n := BlockPlanNext(block.Plan{Kind: block.KindOffering, IntentDigest: "sha256:b", Change: block.Change{Kind: block.KindOffering}}); len(n) != 1 {
		t.Fatalf("%+v", n)
	}
	if BlockPlanNext(block.Plan{Kind: block.KindService}) != nil {
		t.Fatal("no digest has no next step")
	}
	// a plan only a person publishes says so as its one next step, naming the codes (unified audit U49)
	if n := BlockPlanNext(block.Plan{Kind: block.KindOffering, IntentDigest: "sha256:c", NeedsPerson: []refusal.Code{refusal.ParameterPrivileged}}); len(n) != 1 ||
		!strings.HasPrefix(n[0].Why, "only a person publishes it (ParameterPrivileged") || n[0].Command != "pacto block publish --plan plan.json" {
		t.Fatalf("%+v", n)
	}
	if v := BlockPlanView(svc, nil); len(v.Next) != 2 {
		t.Fatalf("%+v", v.Next)
	}
}

// TestBlockDetail: a listing row carries no parameters; a get's detail
// adds them, their input schema and the setup providers, and a block with
// no parameters answers no input schema.
func TestBlockDetail(t *testing.T) {
	b := block.Block{Kind: block.KindOffering, Name: "pg", Ref: block.Ref{Repo: "r/pg", Version: "1.0.0"},
		Params: map[string]any{"type": "object", "properties": map[string]any{"size": map[string]any{"type": "string"},
			"keep": map[string]any{"type": "string", "x-pacto-dependency": "bucket"}}}}
	row := BlockRow(b)
	if row.Name != "pg" || row.Params != nil || row.InputSchema != nil {
		t.Fatalf("row %+v", row)
	}
	d := BlockDetail(b, []string{"aws"})
	if d.Params == nil || len(d.InputSchema) == 0 || len(d.Setup) != 1 {
		t.Fatalf("detail %+v", d)
	}
	// the input schema's slots are served beside it, so no reader reads its keywords
	if want := []schemax.Slot{{Path: "keep", Kind: schemax.SlotNeed, Offering: "bucket"}}; !reflect.DeepEqual(d.InputSlots, want) {
		t.Fatalf("input slots %+v, want %+v", d.InputSlots, want)
	}
	if bare := BlockDetail(block.Block{Kind: block.KindOffering, Name: "x"}, nil); bare.InputSchema != nil {
		t.Fatalf("no parameters, input schema %s", bare.InputSchema)
	}
}

// TestFillNext (unified audit R8-32, RC18): every next step of a plan is
// filled with the caller's state: a plan saved as p1.json names p1.json in
// the person's and the agent's command alike, and a pending draft names its
// own command, which an agent hands to the person.
func TestFillNext(t *testing.T) {
	p := block.Plan{Kind: block.KindService, Name: "orders", IntentDigest: "sha256:i", Change: block.Change{Kind: block.KindService, Name: "orders"}}
	steps := FillNext(BlockPlanNext(p), refusal.Next{PlanFile: "p1.json"})
	for _, s := range steps {
		if strings.Contains(s.Command+s.Agent+s.Why, "plan.json") || !strings.Contains(s.Command, "p1.json") {
			t.Fatalf("%+v", s)
		}
	}
	const pending = "pacto block publish --pending 1-a --registry r"
	steps = FillNext(BlockPlanNext(p), refusal.Next{Pending: pending})
	if steps[0].Command != pending || steps[0].Agent != refusal.HandToPerson {
		t.Fatalf("%+v", steps[0])
	}
	if got := FillNext([]BlockPlanStep{{Command: "pacto fleet audit"}}, refusal.Next{PlanFile: "p1.json"}); got[0].Agent != "" {
		t.Fatalf("a command with no agent step gains none: %+v", got)
	}
}

// TestBlockViewWithSummary: a get's summary carries the block's summary as
// the kernel composed it (block.Kernel.Summary).
func TestBlockViewWithSummary(t *testing.T) {
	v := BlockView{Kind: block.KindService, Name: "api"}.WithSummary(block.Summary{Needs: []block.Need{{Path: "db", Offering: "postgresql", Required: true}},
		Serves: []contract.InterfaceServe{{Name: "http", Protocol: "http", Port: 8080}}, Rows: []string{"Needs: a postgresql", "Serves: http"},
		Cost: map[string]producer.CostSummary{block.AnyEnvironment: {Runs: producer.RunsInCluster, FreeTier: producer.FitsYes}}})
	if len(v.Needs) != 1 || len(v.Serves) != 1 || v.Cost[block.AnyEnvironment].Runs != producer.RunsInCluster || strings.Join(v.Rows, " | ") != "Needs: a postgresql | Serves: http" {
		t.Fatalf("summary = %+v", v)
	}
}
