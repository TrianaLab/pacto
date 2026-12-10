package main

import (
	"context"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestDemoHoldsAnExternalFinding: the drill e2e explains an external
// system's findings from its page, so the demo fleet must hold one (#600
// M15r): a missing one fails here instead of skipping in the browser.
func TestDemoHoldsAnExternalFinding(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	h := demoHandler(dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }})
	var att dashboard.ProductAttentionList
	if code := call(t, h, "GET", "/api/fleet/attention?limit=500", "", &att); code != 200 {
		t.Fatalf("attention: %d", code)
	}
	for _, it := range att.Items {
		if it.Service == "" && it.Entity.Kind == "external" {
			return
		}
	}
	t.Fatalf("no attention item on an external system among %d", len(att.Items))
}
