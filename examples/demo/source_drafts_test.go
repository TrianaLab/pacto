package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestDemoDraftsSeedAPendingDraft: the tab opens with one pending agent
// draft whose intent digest the tab's writer plans again; closing it takes
// it off the list once.
func TestDemoDraftsSeedAPendingDraft(t *testing.T) {
	w := demoBlockWriter{k: demoBlocks(nil), who: func(*http.Request) string { return "alice" }}
	s := newDemoDrafts(w)
	ds, _ := s.List(context.Background())
	if len(ds) != 1 || ds[0].ActorClass != "agent" || ds[0].Author != demoDraftAgent || ds[0].IntentDigest == "" {
		t.Fatalf("drafts = %+v", ds)
	}
	p, _, err := w.PlanPending(nil, ds[0].Change)
	if err != nil || p.IntentDigest != ds[0].IntentDigest {
		t.Fatalf("planned again: %v, %q vs %q", err, p.IntentDigest, ds[0].IntentDigest)
	}
	if err := s.Close(context.Background(), ds[0].ID, "withdrawn", "alice", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(context.Background(), ds[0].ID); err == nil {
		t.Error("a closed draft is still pending")
	}
	if err := s.Close(context.Background(), ds[0].ID, "withdrawn", "alice", ""); err == nil {
		t.Error("closed twice")
	}
}

// TestDemoDraftsKeepAnAsk: a person's ask is the newest pending draft.
func TestDemoDraftsKeepAnAsk(t *testing.T) {
	s := newDemoDrafts(demoBlockWriter{k: demoBlocks(nil)})
	d, err := s.Put(context.Background(), blockdraft.Draft{Kind: block.KindOffering, Name: "postgresql", Author: "alice@example.com", ActorClass: "person"})
	ds, _ := s.List(context.Background())
	if err != nil || d.ID == "" || len(ds) == 0 || ds[0].ID != d.ID || ds[0].ActorClass != "person" {
		t.Fatalf("ask = %+v, %v; drafts = %+v", d, err, ds)
	}
}

// TestDemoWriterRefusesAForgedRemoval: a person off team platform cannot plan
// the removal of a platform object, a person on it can, and a service stays
// its own team's.
func TestDemoWriterRefusesAForgedRemoval(t *testing.T) {
	as := func(groups ...string) demoBlockWriter {
		return demoBlockWriter{k: demoBlocks(nil), who: func(*http.Request) string { return "x@example.com" }, groups: func(*http.Request) []string { return groups }}
	}
	del := block.Change{Kind: block.KindOffering, Name: "postgresql", Action: block.ActionDelete}
	if _, _, err := as("team-payments").Plan(nil, nil, del); func() bool { r, ok := refusal.As(err); return !ok || r.Code != refusal.NotAllowed }() {
		t.Fatalf("alice removed an offering: %v", err)
	}
	if err := as("team-platform").mayRemove(nil, del); err != nil {
		t.Fatalf("pat could not: %v", err)
	}
	if err := as("team-payments").mayRemove(nil, block.Change{Kind: block.KindService, Name: "payments", Action: block.ActionRetire}); err != nil {
		t.Fatalf("a service removal was refused here: %v", err)
	}
}

// TestDemoWriterMayPublish: the one check of who publishes (cold test 12
// B8): a person off team platform publishes no offering, a person on it
// does, a service stays its own team's and an agent's change stays a draft.
func TestDemoWriterMayPublish(t *testing.T) {
	as := func(who string, groups ...string) demoBlockWriter {
		return demoBlockWriter{k: demoBlocks(nil), who: func(*http.Request) string { return who }, groups: func(*http.Request) []string { return groups }}
	}
	edit := block.Change{Kind: block.KindOffering, Name: "postgresql", Edit: &block.Edit{Set: map[string]any{"allowedAccounts": []any{"123456789012"}}}}
	if r, ok := refusal.As(as("alice@example.com", "team-payments").MayPublish(nil, edit)); !ok || r.Code != refusal.NotAllowed {
		t.Fatalf("alice may publish platform's offering: %v", r)
	} else if !strings.Contains(r.Message, "publishes an offering:") {
		t.Fatalf("refusal = %q", r.Message)
	}
	if r, ok := refusal.As(as("alice@example.com", "team-payments").MayPublish(nil, block.Change{Kind: block.KindAgentAccess, Name: "x"})); !ok || !strings.Contains(r.Message, "publishes an agent access:") {
		t.Fatalf("agent access refusal = %v", r)
	}
	for name, err := range map[string]error{
		"pat":     as("pat@example.com", "team-platform").MayPublish(nil, edit),
		"service": as("alice@example.com", "team-payments").MayPublish(nil, block.Change{Kind: block.KindService, Name: "payments"}),
		// cold test 12 B8: a new service from a golden path is a service, whoever owns the golden path
		"golden path start": as("alice@example.com", "team-payments").MayPublish(nil, block.Change{Kind: block.KindGoldenPath, Name: "new-svc", Start: &block.Start{GoldenPath: &block.Ref{Repo: "r/gp"}}}),
		"agent":             as(demoDraftAgent).MayPublish(nil, edit),
		"test":              demoBlockWriter{k: demoBlocks(nil)}.MayPublish(nil, edit),
	} {
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestDemoDraftsReplaceInPlace (cold test 14 B2): a joined change keeps the
// draft's id, author, creation and expiry, an id is never reused after a
// close, and a draft no longer pending cannot be replaced.
func TestDemoDraftsReplaceInPlace(t *testing.T) {
	s, ctx := &demoDrafts{}, context.Background()
	a, _ := s.Put(ctx, blockdraft.Draft{Kind: block.KindOffering, Name: "postgresql", Author: "alice"})
	b, err := s.Replace(ctx, a.ID, blockdraft.Draft{Kind: block.KindOffering, Name: "postgresql", Author: "mallory", IntentDigest: "sha256:2"})
	if err != nil || b.ID != a.ID || b.Author != "alice" || !b.ExpiresAt.Equal(a.ExpiresAt) {
		t.Fatalf("replace = %+v %v", b, err)
	}
	if ds, _ := s.List(ctx); len(ds) != 1 || ds[0].IntentDigest != "sha256:2" {
		t.Fatalf("drafts = %+v", ds)
	}
	_ = s.Close(ctx, a.ID, "withdrawn", "alice", "")
	if c, _ := s.Put(ctx, blockdraft.Draft{Author: "alice"}); c.ID == a.ID {
		t.Fatalf("an id was reused: %s", c.ID)
	}
	if _, err := s.Replace(ctx, a.ID, blockdraft.Draft{}); err == nil {
		t.Fatal("a closed draft was replaced")
	}
}

// TestDemoDraftsAskKeepsItsTime (R7-09): an ask is stamped when the person made it, so the same ask replayed into a new
// engine after a reload carries the same proposedAt and the same deadline, proposedAt + 7 days.
func TestDemoDraftsAskKeepsItsTime(t *testing.T) {
	made := time.Now().Add(-3 * time.Hour).UTC().Truncate(time.Second)
	writeClock = made
	defer func() { writeClock = time.Time{} }()
	var at []time.Time
	for range 2 { // the first load, and the replay after a reload
		d, err := (&demoDrafts{}).Put(context.Background(), blockdraft.Draft{Kind: block.KindOffering, Name: "events-queue"})
		if err != nil {
			t.Fatal(err)
		}
		if !d.CreatedAt.Equal(made) || !d.ExpiresAt.Equal(made.Add(blockdraft.DefaultTTL)) {
			t.Fatalf("created %s expires %s, want %s and 7 days later", d.CreatedAt, d.ExpiresAt, made)
		}
		at = append(at, d.ExpiresAt)
	}
	if !at[0].Equal(at[1]) {
		t.Errorf("the deadline moved: %s then %s", at[0], at[1])
	}
}

// TestDemoDraftsSeedARequestForTeamPayments: the tab opens with a pending
// agent draft that adds the starter cache offering to payments-api, a
// service its payments team owns; the tab's writer plans it again to the
// same intent digest, so publishing it plans the same change.
func TestDemoDraftsSeedARequestForTeamPayments(t *testing.T) {
	w, _ := newDemoRequestWriter(t)
	snap := demoFleet(t)
	q := fleet.NewQuery(snap)
	s := newDemoDrafts(w)
	s.seedRequest(w, q)
	ds, _ := s.List(context.Background())
	var d *blockdraft.Draft
	for i := range ds {
		if ds[i].ActorClass == "agent" && ds[i].Kind == block.KindService && ds[i].Name == demoRequestService {
			d = &ds[i]
		}
	}
	if d == nil {
		t.Fatalf("no agent draft for %s in %+v", demoRequestService, ds)
	}
	refs, _ := d.Change.Edit.Set["add_configuration_refs"].([]any)
	if len(refs) == 0 || !strings.Contains(refs[0].(map[string]any)["ref"].(string), "offerings/"+demoRequestOffering+":"+starterVersion(demoRequestOffering)) {
		t.Errorf("the draft adds %v, not the starter %s offering at %s", refs, demoRequestOffering, starterVersion(demoRequestOffering))
	}
	if svc := snap.Services[fleet.NewServiceKey(demoRequestService)]; svc == nil || !strings.HasPrefix(svc.Owner.Team, "payments") {
		t.Errorf("%s is not owned by a payments team", demoRequestService)
	}
	if p, _, err := w.PlanPending(nil, d.Change); err != nil || p.IntentDigest != d.IntentDigest {
		t.Fatalf("planned again: %v, %q vs %q", err, p.IntentDigest, d.IntentDigest)
	}
}

// TestDemoSeededDraftsCarryTheirBase: every draft the tab opens with is
// kept as the dashboard keeps a planned draft, with the head its plan was
// planned on, so the payments-api request, which edits a service that runs,
// reads as a change of it, never as "New service payments-api".
func TestDemoSeededDraftsCarryTheirBase(t *testing.T) {
	w, _ := newDemoRequestWriter(t)
	q := fleet.NewQuery(demoFleet(t))
	s := newDemoDrafts(w)
	s.seedRequest(w, q)
	ds, _ := s.List(context.Background())
	for _, d := range ds {
		p, _, err := w.PlanPending(nil, d.Change)
		if err != nil {
			t.Fatalf("%s %s: %v", d.Kind, d.Name, err)
		}
		if d.BaseDigest != p.BaseDigest {
			t.Errorf("%s %s: kept base %q, its plan reads %q", d.Kind, d.Name, d.BaseDigest, p.BaseDigest)
		}
		if d.Name == demoRequestService && d.BaseDigest == "" {
			t.Errorf("%s: the request edits a service that runs and names no base", d.Name)
		}
	}
}
