package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// The tab lists what its promoter touches, plans an adoption step as the
// annotations to commit (never published), and lists the test environment's
// placement on its environment offering, so Data sources › Touched and Build
// environments have something to adopt, change and release (#600 M13c).
func TestDemoTouchedAdoptionAndPlacement(t *testing.T) {
	k := demoBlockKernel(nil, nil)
	ctx := context.Background()
	page, err := k.Touched(ctx, block.ListQuery{Relation: block.RelationObserved})
	if err != nil || len(page.Objects) != 1 || page.Objects[0].Name != demoGateObject.Name || page.Partial != "" {
		t.Fatalf("observed: %+v %v", page, err)
	}
	plan := func(name, step string) (block.Plan, error) {
		return k.PlanChange(ctx, block.Change{Kind: block.KindAdoption, Name: name, Edit: &block.Edit{Values: map[string]any{"kind": "Application", "step": step}}})
	}
	p, err := plan(demoGateObject.Name, "oci")
	if err != nil || !strings.Contains(string(p.Declarations), "pacto.trianalab.io/delivery: oci") {
		t.Fatalf("oci step: %s %v", p.Declarations, err)
	}
	if p, err = plan(demoAdoptService, ""); err != nil || !strings.Contains(string(p.Declarations), "pacto.trianalab.io/gate: impact") {
		t.Fatalf("an adopted object steps back to the gate: %s %v", p.Declarations, err)
	}
	var r *refusal.Refusal
	if _, err = plan("no-such-object", ""); !errors.As(err, &r) || r.Code != refusal.NotFound {
		t.Fatalf("unknown object: %v, want NotFound", err)
	}
	if _, err = (demoAdoptionPlanner{}).Publish(ctx, p, block.Approval{}); !errors.As(err, &r) || r.Code != refusal.AdoptionDeclarationInvalid {
		t.Fatalf("publish: %v, want AdoptionDeclarationInvalid", err)
	}
}

// TestDemoTouchedPlacement: the test environment's placement is listed on its
// environment offering.
func TestDemoTouchedPlacement(t *testing.T) {
	l, err := demoBlockKernel(nil, nil).List(context.Background(), block.ListQuery{Kind: block.KindPlacement})
	if err != nil || len(l.Blocks) != 1 || !strings.Contains(string(l.Blocks[0].Files["placement.yaml"]), demoVclusterOffering) {
		t.Fatalf("placements: %+v %v", l.Blocks, err)
	}
}
