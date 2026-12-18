package main

import (
	"context"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestDemoGoldenPathPlanner: the tab plans a golden path accepted from the
// template its catalog lists, refuses one it does not list, and plans the
// installation's own documents (the platform map, a gate, a placement)
// through their document checks.
func TestDemoGoldenPathPlanner(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	k := demoBlockKernel(nil, func() *fleet.Query { return q })
	ctx := context.Background()
	from := func(repo string) *block.Start { return &block.Start{Inferred: &block.Ref{Repo: repo}} }
	p, err := k.PlanChange(ctx, block.Change{Kind: block.KindGoldenPath, Name: "springboot-service", Version: "0.1.0", Owner: "payments", Start: from("default/springboot-service")})
	if err != nil || p.IntentDigest == "" || !strings.Contains(string(p.Declarations), "template: {}") || !strings.Contains(string(p.Declarations), "team: payments") {
		t.Fatalf("golden path: %s %v", p.Declarations, err)
	}
	if r, err := k.PlanChange(ctx, block.Change{Kind: block.KindGoldenPath, Name: "http-service", Version: "1.1.0", Action: block.ActionRetire}); err != nil || !strings.Contains(string(r.Declarations), "status: deprecated") {
		t.Fatalf("retire: %s %v", r.Declarations, err)
	}
	if _, err := k.PlanChange(ctx, block.Change{Kind: block.KindGoldenPath, Name: "x", Version: "0.1.0", Start: from("default/nope")}); !hasCode(err, refusal.TemplateNotFound) {
		t.Fatalf("unknown template: %v", err)
	}
	ladder := map[string]any{"environments": []any{map[string]any{"name": "dev"}, map[string]any{"name": "prod"}},
		"ladders": []any{map[string]any{"name": "web", "path": []any{"dev", "prod"}, "gates": map[string]any{"dev>prod": []any{"prod-gate"}}}}}
	for kind, values := range map[block.Kind]map[string]any{block.KindLadder: ladder, block.KindPolicy: {"type": "readiness", "minScore": 70},
		block.KindPlacement: {"environment": "dev", "target": map[string]any{"cluster": "production", "namespace": "dev"}}} {
		p, err := k.PlanChange(ctx, block.Change{Kind: kind, Name: "x", Edit: &block.Edit{Values: values}})
		if err != nil || p.IntentDigest == "" || len(p.Refusals) > 0 {
			t.Errorf("%s: %+v %v", kind, p.Refusals, err)
		}
	}
}

func hasCode(err error, c refusal.Code) bool { r, ok := refusal.As(err); return ok && r.Code == c }

// TestDemoPlansEveryPick: every pick Build's create flow offers plans in the tab (path coverage, root cause 3): a golden
// path copied from the starter catalog, naming its owner first.
func TestDemoPlansEveryPick(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	k := demoBlockKernel(nil, func() *fleet.Query { return q })
	ctx := context.Background()
	gp := block.Change{Kind: block.KindGoldenPath, Name: "http-postgres", Version: "0.1.0", Start: &block.Start{Catalog: &block.Ref{}}}
	if _, err := k.PlanChange(ctx, gp); !hasCode(err, refusal.OwnerRequired) {
		t.Fatalf("starter golden path with no owner: %v", err)
	}
	gp.Owner = "platform"
	if p, err := k.PlanChange(ctx, gp); err != nil || !strings.Contains(string(p.Declarations), "template: {}") {
		t.Fatalf("starter golden path: %s %v", p.Declarations, err)
	}
}
