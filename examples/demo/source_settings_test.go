package main

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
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
// declaration (a sensitive key needs a person); revoking an agent access
// plans, as on a real installation: nothing uses a grant.
func TestDemoDocumentPlanner(t *testing.T) {
	k := demoBlockKernel(nil, nil)
	p, err := k.PlanChange(context.Background(), block.Change{Kind: block.KindSettings, Edit: &block.Edit{Values: map[string]any{"profile": "observe", "scope": "cluster"}}})
	if err != nil || p.IntentDigest == "" || len(p.Refusals) > 0 {
		t.Fatalf("settings plan = %+v, %v", p, err)
	}
	if d := p.Detail.(demoDocDetail); len(d.Changed) == 0 || d.Changed[0] == "" {
		t.Fatalf("changed keys = %+v", d)
	}
	// R11-32: a plan without its document names the schema read, then --values-json, as the installation's planner does
	if _, err := k.PlanChange(context.Background(), block.Change{Kind: block.KindSettings}); err == nil {
		t.Fatal("a settings plan without its document")
	} else if r, _ := refusal.As(err); !strings.HasPrefix(r.CLI, "pacto block get settings --detail schema") || !strings.Contains(r.Message, "--values-json") {
		t.Fatalf("no document: %+v", r)
	}
	was := demoDocumentPlanner{kind: block.KindSettings}.was("")
	was["replicaCount"] = float64(3)
	p, _ = k.PlanChange(context.Background(), block.Change{Kind: block.KindSettings, Edit: &block.Edit{Values: was}})
	if d := p.Detail.(demoDocDetail); len(d.Changed) != 1 || d.Changed[0] != "replicaCount" {
		t.Fatalf("changed keys = %+v", d)
	}
	p, _ = k.PlanChange(context.Background(), block.Change{Kind: block.KindAgentAccess, Name: "read-only", Action: block.ActionDelete})
	if len(p.Refusals) > 0 || p.IntentDigest == "" {
		t.Fatalf("revoke plan = %+v", p)
	}
	// the tab's ladder plan checks the map as the installation's does: a step into itself and a step twice are their codes
	for code, path := range map[refusal.Code][]any{refusal.EnvironmentSelfUpstream: {"dev", "dev", "prod"}, refusal.LadderCycle: {"dev", "prod", "dev"}} {
		m := map[string]any{"environments": []any{map[string]any{"name": "dev"}, map[string]any{"name": "prod"}}, "ladders": []any{map[string]any{"name": "web", "path": path}}}
		p, _ = k.PlanChange(context.Background(), block.Change{Kind: block.KindLadder, Name: "platform-map", Edit: &block.Edit{Values: m}})
		if !slices.ContainsFunc(p.Refusals, func(r refusal.Refusal) bool { return r.Code == code }) {
			t.Errorf("%v: refusals = %+v", path, p.Refusals)
		}
	}
}

// TestDemoLadderInUse: the tab's ladder plan refuses dropping a ladder a
// service of its fleet still follows (LadderInUse at the ladder), as the
// installation's ladder planner does, and lets one nobody follows go.
func TestDemoLadderInUse(t *testing.T) {
	key := fleet.ServiceKey("demo.pacto.local/orders")
	rk := fleet.RevisionKey(string(key) + "@1")
	snap := &fleet.FleetSnapshot{Services: map[fleet.ServiceKey]*fleet.ServiceRecord{key: {Key: key, Name: "orders", Revisions: []fleet.RevisionKey{rk}}},
		Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{rk: {Key: rk, ServiceKey: key, Contract: &contract.Contract{Service: contract.Service{Name: "orders", Domain: "loyalty"}}}}}
	k := demoBlockKernel(nil, func() *fleet.Query { return fleet.NewQuery(snap) })
	without := func(ladder string) map[string]any {
		m := *demoPlatformMapFacts()
		m.Ladders = slices.DeleteFunc(slices.Clone(m.Ladders), func(l block.MapLadder) bool { return l.Name == ladder })
		m.Assignments = slices.DeleteFunc(slices.Clone(m.Assignments), func(a block.MapAssignment) bool { return a.Ladder == ladder })
		return m.Values()
	}
	inUse := func(ladder string) bool {
		p, _ := k.PlanChange(context.Background(), block.Change{Kind: block.KindLadder, Name: "platform-map", Edit: &block.Edit{Values: without(ladder)}})
		return slices.ContainsFunc(p.Refusals, func(r refusal.Refusal) bool { return r.Code == refusal.LadderInUse && r.Path == "ladders."+ladder })
	}
	if !inUse("eu") {
		t.Error("dropping eu, which orders follows, planned")
	}
	if inUse("eu-us") {
		t.Error("dropping eu-us, which nobody follows, refused")
	}
	// renaming eu moves its rules with it: no binding breaks, so nothing is in use
	m := *demoPlatformMapFacts()
	m.Ladders, m.Assignments = slices.Clone(m.Ladders), slices.Clone(m.Assignments)
	for i := range m.Ladders {
		if m.Ladders[i].Name == "eu" {
			m.Ladders[i].Name = "europe"
		}
	}
	for i := range m.Assignments {
		if m.Assignments[i].Ladder == "eu" {
			m.Assignments[i].Ladder = "europe"
		}
	}
	if p, _ := k.PlanChange(context.Background(), block.Change{Kind: block.KindLadder, Name: "platform-map", Edit: &block.Edit{Values: m.Values()}}); slices.ContainsFunc(p.Refusals, func(r refusal.Refusal) bool { return r.Code == refusal.LadderInUse }) {
		t.Errorf("renaming eu, whose rules move with it, refused: %+v", p.Refusals)
	}
	if demoLaddersUsed(nil, nil, nil) != nil {
		t.Error("a tab with no fleet judged who follows a ladder")
	}
}
