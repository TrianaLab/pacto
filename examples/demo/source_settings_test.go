package main

import (
	"context"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"gopkg.in/yaml.v3"
)

// TestDemoSettingsHistory: the tab lists three settings declarations newest
// first, each a document the settings schema accepts, and the kind's input
// schema resolves from the bare kind the Settings page asks for.
func TestDemoSettingsHistory(t *testing.T) {
	k := demoBlockKernel(nil, nil)
	page, err := k.List(context.Background(), block.ListQuery{Kind: block.KindSettings})
	if err != nil || len(page.Blocks) != 3 || page.Blocks[0].Ref.Version != "settings-3" || page.Blocks[2].Ref.Version != "settings-1" {
		t.Fatalf("history = %+v, %v", page.Blocks, err)
	}
	for _, b := range page.Blocks {
		var v map[string]any
		if err := yaml.Unmarshal(b.Files["settings.yaml"], &v); err != nil {
			t.Fatal(err)
		}
		if r := block.CheckDocument(context.Background(), block.DocumentOf(block.KindSettings), v); len(r) > 0 {
			t.Errorf("%s refused: %+v", b.Ref.Version, r)
		}
	}
	if _, _, err := k.Get(context.Background(), block.ParseRef("settings")); err != nil {
		t.Errorf("settings kind document: %v", err)
	}
}

// TestDemoDocumentPlanner: the tab plans its settings against the newest
// declaration (a sensitive key needs a person); an agent access removal is
// refused as on a real installation, since Pacto cannot check what uses one.
func TestDemoDocumentPlanner(t *testing.T) {
	k := demoBlockKernel(nil, nil)
	p, err := k.PlanChange(context.Background(), block.Change{Kind: block.KindSettings, Edit: &block.Edit{Values: map[string]any{"profile": "observe", "scope": "cluster"}}})
	if err != nil || p.IntentDigest == "" || len(p.Refusals) > 0 {
		t.Fatalf("settings plan = %+v, %v", p, err)
	}
	if d := p.Detail.(demoDocDetail); len(d.Changed) == 0 || d.Changed[0] == "" {
		t.Fatalf("changed keys = %+v", d)
	}
	was := demoDocumentPlanner{block.KindSettings}.was("")
	was["replicaCount"] = float64(3)
	p, _ = k.PlanChange(context.Background(), block.Change{Kind: block.KindSettings, Edit: &block.Edit{Values: was}})
	if d := p.Detail.(demoDocDetail); len(d.Changed) != 1 || d.Changed[0] != "replicaCount" {
		t.Fatalf("changed keys = %+v", d)
	}
	p, _ = k.PlanChange(context.Background(), block.Change{Kind: block.KindAgentAccess, Name: "read-only", Action: block.ActionDelete})
	if len(p.Refusals) != 1 || p.Refusals[0].Code != "ArgumentInvalid" {
		t.Fatalf("revoke plan = %+v", p)
	}
}
