package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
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
