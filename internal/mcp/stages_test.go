package mcp

import (
	"context"
	"errors"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestDeliveryStages: the finder answers the one Stage of the caller's own
// cluster in the environment, and nothing for none, two or a failed read.
func TestDeliveryStages(t *testing.T) {
	s := &stubDelivery{rows: []delivery.StageRow{
		{Namespace: "shop", Stage: "pay-dev", Environment: "dev"},
		{Namespace: "shop", Stage: "pay-prod", Environment: "prod"},
		{Cluster: "eu", Namespace: "shop", Stage: "pay-prod", Environment: "prod"},
		{Namespace: "a", Stage: "x", Environment: "qa"}, {Namespace: "b", Stage: "y", Environment: "qa"},
	}}
	find := deliveryStages(s)
	if ns, st, ok := find(t.Context(), "pay", "prod"); !ok || ns != "shop" || st != "pay-prod" || s.status.Service != "pay" {
		t.Errorf("prod: %s %s %v", ns, st, ok)
	}
	for _, env := range []string{"qa", "staging"} {
		if _, _, ok := find(t.Context(), "pay", env); ok {
			t.Errorf("%s found a Stage", env)
		}
	}
	s.err = errors.New("down")
	if _, _, ok := find(t.Context(), "pay", "dev"); ok {
		t.Error("a failed read found a Stage")
	}
}

// TestResolveStagesAsksOnlyForProvisions: items with no provision action
// never read delivery, and no finder reads nothing.
func TestResolveStagesAsksOnlyForProvisions(t *testing.T) {
	calls := 0
	find := func(context.Context, string, string) (string, string, bool) { calls++; return "", "", false }
	items := []fleet.AttentionItem{{}, {}}
	resolveStages(t.Context(), items, nil)
	resolveStages(t.Context(), items, find)
	if calls != 0 {
		t.Errorf("items with no provision action asked %d times", calls)
	}
}

// TestOnceEachAsksOncePerStage: the finder is asked once per service and
// environment, and its answer is kept.
func TestOnceEachAsksOncePerStage(t *testing.T) {
	calls := 0
	ask := onceEach(t.Context(), func(context.Context, string, string) (string, string, bool) { calls++; return "shop", "pay-prod", true })
	for range 2 {
		if ns, st, ok := ask("pay", "prod"); !ok || ns != "shop" || st != "pay-prod" {
			t.Fatalf("%s %s %v", ns, st, ok)
		}
	}
	ask("pay", "dev")
	if calls != 2 {
		t.Fatalf("asked %d times, want once per Stage", calls)
	}
}
