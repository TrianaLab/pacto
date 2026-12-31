package main

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestDemoStarterOfferingRefusals: a starter offering needs a release
// version and, the first time, an owner.
func TestDemoStarterOfferingRefusals(t *testing.T) {
	for _, tc := range []struct {
		c    block.Change
		want refusal.Code
	}{
		{block.Change{Version: ""}, refusal.VersionRequired},
		{block.Change{Version: "1.0.0-rc.1"}, refusal.VersionConflict},
		{block.Change{Version: "x"}, refusal.VersionConflict},
		{block.Change{Version: "1.0.0"}, refusal.OwnerRequired},
		{block.Change{Version: "1.0.0", Owner: "team"}, ""},
	} {
		c, want := tc.c, tc.want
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
	ref, draft, err := w.Publish(nil, nil, p, "")
	if err != nil || draft || ref.Digest == "" || len(revs) != 1 {
		t.Fatalf("publish: %+v %v %v (%d revisions)", ref, draft, err, len(revs))
	}
	if _, _, err := (demoBlockWriter{k: demoBlocks(nil), tab: tab}).Publish(nil, nil, p, ""); err == nil || len(revs) != 1 {
		t.Errorf("an unidentified caller folded a revision: %v", err)
	}
	partners, err := NewEmbedSource(treeFS("partners"))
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

// TestDemoOfferingFromAnInterface: Build > Offer something > + New offering,
// From an interface, plans a new offering that implements the starter queue
// interface with an adapter for every environment and one for prod, each
// pinned by digest; a person publishes it and teams can request it, built
// as planned (the "Offer something to teams" demo).
func TestDemoOfferingFromAnInterface(t *testing.T) {
	snap, byRef, err := buildDemoFleet(bundlesFS(t), mustPartners(t))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	im := q.OfferingImplementation("queue") // the starter offering: its interface and adapter, pinned
	if im == nil || len(im.Adapters) == 0 {
		t.Fatalf("queue implementation = %+v", im)
	}
	var revs []fleet.RawRevision
	tab := &tabPublished{onRevision: func(r fleet.RawRevision) error { revs = append(revs, r); return nil }}
	w := demoBlockWriter{k: demoBlockKernel(byRef, func() *fleet.Query { return q }), who: func(*http.Request) string { return "pat@example.com" }, tab: tab}
	nats := im.Adapters[0].Ref
	c := block.Change{Kind: block.KindOffering, Name: "orders-queue", Version: "0.1.0", Owner: "platform",
		Edit: &block.Edit{Set: map[string]any{"implements": im.Interface.Ref, "adapter": nats, "adapters.prod.ref": nats}}}
	p, intent, err := w.Plan(nil, nil, c)
	if err != nil || intent == "" || !strings.Contains(string(p.Declarations), "ref: "+im.Interface.Ref) {
		t.Fatalf("plan: %v (intent %q)\n%s", err, intent, p.Declarations)
	}
	if _, draft, err := w.Publish(nil, nil, p, ""); err != nil || draft || len(revs) != 1 {
		t.Fatalf("publish: %v %v (%d revisions)", draft, err, len(revs))
	}
	assertBuiltOffering(t, revs, "orders-queue")
}

// assertBuiltOffering: with revs folded, the offering name implements the
// queue interface Pacto reads, binds two adapters and teams can request it.
func assertBuiltOffering(t *testing.T, revs []fleet.RawRevision, name string) {
	t.Helper()
	snap, _, err := buildDemoFleet(bundlesFS(t), mustPartners(t), revs...)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	got := q.OfferingImplementation(name)
	if got == nil || !got.Interface.Read || len(got.Adapters) != 2 {
		t.Fatalf("%s implementation = %+v, want the queue interface and two bindings", name, got)
	}
	l, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Consumable: true})
	if err != nil || !slices.ContainsFunc(l.Entities, func(e fleet.EntityRef) bool { return e.Key == name }) {
		t.Errorf("%s is not requestable after a person published it: %v", name, err)
	}
}

// TestDemoOfferingFromAnUnpinnedInterface: an interface named by tag only is
// refused, OfferingRefNotPinned: the copy must name what it copies.
func TestDemoOfferingFromAnUnpinnedInterface(t *testing.T) {
	snap, byRef, err := buildDemoFleet(bundlesFS(t), mustPartners(t))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	w := demoBlockWriter{k: demoBlockKernel(byRef, func() *fleet.Query { return q })}
	_, _, err = w.Plan(nil, nil, block.Change{Kind: block.KindOffering, Name: "orders-queue", Version: "0.1.0", Owner: "platform", Edit: &block.Edit{Set: map[string]any{
		"implements": "oci://ghcr.io/trianalab/pacto/catalog/interfaces/queue:1.0.0", "adapter": "oci://r/a@sha256:" + strings.Repeat("b", 64)}}})
	if !isCode(err, refusal.OfferingRefNotPinned) {
		t.Errorf("an unpinned interface planned: %v", err)
	}
}

// TestDemoOfferingFromNoInterfaceOrOwner: a new offering that implements
// no interface (an empty implements) is refused ParameterRequired at
// implements, and one that names no owner OwnerRequired at owner, as the
// app's binding planner refuses each.
func TestDemoOfferingFromNoInterfaceOrOwner(t *testing.T) {
	snap, byRef, err := buildDemoFleet(bundlesFS(t), mustPartners(t))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	w := demoBlockWriter{k: demoBlockKernel(byRef, func() *fleet.Query { return q })}
	pinned := q.OfferingImplementation("queue").Interface.Ref
	for _, tc := range []struct {
		ref, owner, path string
		code             refusal.Code
	}{{"", "platform", "implements", refusal.ParameterRequired}, {pinned, "", "owner", refusal.OwnerRequired}} {
		_, _, err := w.Plan(nil, nil, block.Change{Kind: block.KindOffering, Name: "orders-queue", Version: "0.1.0", Owner: tc.owner, Edit: &block.Edit{Set: map[string]any{"implements": tc.ref}}})
		if r, ok := refusal.As(err); !ok || r.Code != tc.code || r.Path != tc.path {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}

// isCode says err is a refusal with code.
func isCode(err error, code refusal.Code) bool {
	r, ok := refusal.As(err)
	return ok && r.Code == code
}
