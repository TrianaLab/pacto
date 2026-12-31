package main

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// TestDemoRetireSaysWhatItDeletes (R17-08, RC64): retiring subscriptions, whose database and reports are postgresql data
// stores, plans what it deletes (plan.destroys), so its Review says the data goes from the plan alone. The demo registry
// reads a pinned reference by its content, whatever registry the contract names it under.
func TestDemoRetireSaysWhatItDeletes(t *testing.T) {
	w := testStoryWorld(t)
	f := w.fold
	tab := newTab(f, w, w.delivery, func(err error) { t.Error(err) })
	k := demoTabKernel(f.byRef, f.cur.Load, tab)
	p, _ := k.PlanChange(t.Context(), block.Change{Kind: block.KindService, Name: "subscriptions", Action: block.ActionRetire, Version: "1.0.0"})
	want := []block.Destroyed{{Configuration: "database", Offering: "postgresql"}, {Configuration: "reports", Offering: "postgresql"}}
	if len(p.Destroys) != len(want) || p.Destroys[0] != want[0] || p.Destroys[1] != want[1] {
		t.Fatalf("destroys = %+v", p.Destroys)
	}
}
