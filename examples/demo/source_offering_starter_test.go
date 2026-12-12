package main

import (
	"context"
	"net/http"
	"os"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestDemoStarterOfferingRefusals: a starter offering needs a release
// version and, the first time, an owner.
func TestDemoStarterOfferingRefusals(t *testing.T) {
	for c, want := range map[block.Change]refusal.Code{
		{Version: ""}:                     refusal.VersionRequired,
		{Version: "1.0.0-rc.1"}:           refusal.VersionConflict,
		{Version: "x"}:                    refusal.VersionConflict,
		{Version: "1.0.0"}:                refusal.OwnerRequired,
		{Version: "1.0.0", Owner: "team"}: "",
	} {
		c.Kind, c.Name, c.Start = block.KindOffering, "queue", &block.Start{Catalog: &block.Ref{}}
		_, err := demoOfferingPlanner{}.Plan(context.Background(), c)
		if r, ok := refusal.As(err); (want == "" && err != nil) || (want != "" && (!ok || r.Code != want)) {
			t.Errorf("%+v: err = %v, want %q", c, err, want)
		}
	}
}

// TestDemoStarterOfferingPublishedIsRequestable: a person who publishes a new
// offering from the starter catalog through Build folds its first revision
// into the fleet the tab reads, and teams can request it at once (the "Offer
// something to teams" demo ends on it in Offerings).
func TestDemoStarterOfferingPublishedIsRequestable(t *testing.T) {
	var revs []fleet.RawRevision
	tab := &tabPublished{onRevision: func(r fleet.RawRevision) error { revs = append(revs, r); return nil }}
	w := demoBlockWriter{k: demoBlocks(nil), who: func(*http.Request) string { return "pat@example.com" }, tab: tab}
	c := block.Change{Kind: block.KindOffering, Name: "queue", Version: "1.0.0", Owner: "platform", Start: &block.Start{Catalog: &block.Ref{}}}
	p, intent, err := w.Plan(nil, nil, c)
	if err != nil || intent == "" {
		t.Fatalf("plan: %v (intent %q)", err, intent)
	}
	ref, draft, err := w.Publish(nil, nil, p)
	if err != nil || draft || ref.Digest == "" || len(revs) != 1 {
		t.Fatalf("publish: %+v %v %v (%d revisions)", ref, draft, err, len(revs))
	}
	if _, _, err := (demoBlockWriter{k: demoBlocks(nil), tab: tab}).Publish(nil, nil, p); err == nil || len(revs) != 1 {
		t.Errorf("an unidentified caller folded a revision: %v", err)
	}
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, _, err := buildDemoFleet(bundlesFS(t), partners, revs...)
	if err != nil {
		t.Fatal(err)
	}
	l, err := fleet.NewQuery(snap).Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Consumable: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range l.Entities {
		if e.Key == "queue" {
			return
		}
	}
	t.Errorf("queue is not requestable after a person published it: %+v", l)
}
