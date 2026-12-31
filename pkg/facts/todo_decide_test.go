package facts

import (
	"context"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestTodoDecideReplaced (convergence round 4, item 10): the To decide leaves out a promotion a newer version of the same
// service replaces, by the server's semver order, whether the newer one waits too or is already a Stage's candidate (its
// own decision signed and gone, R18-39); another kind of decision is never replaced by a promotion.
func TestTodoDecideReplaced(t *testing.T) {
	dec := []Decision{
		{Namespace: "prod", Name: "a", Service: "pay", Version: "1.8.0", Environment: "prod", Type: "promote"},
		{Namespace: "test", Name: "b", Service: "pay", Version: "1.10.0", Environment: "test", Type: "promote"},
		{Namespace: "prod", Name: "r", Service: "pay", Environment: "prod", Type: "delivery.pacto.trianalab.io/restore"},
		{Namespace: "prod", Name: "c", Service: "ledger", Version: "2.0.0", Environment: "prod", Type: "promote"},
	}
	in := Input{Live: &Live{Decisions: func() ([]Decision, error) { return dec, nil }}}
	rows, known, err := rowsOf(todoDecide)(in, Scope{})
	if err != nil || !known || !slices.Equal(rows, []string{"test/b pay 1.10.0 test 1", "prod/r pay ? prod", "prod/c ledger 2.0.0 prod"}) {
		t.Fatalf("todo.decide = %v %v %v", rows, known, err)
	}
	in.Live.Stages = func() ([]Stage, error) {
		return []Stage{{Service: "ledger", Environment: "prod", CandidateVersion: "2.1.0"}}, nil
	}
	if rows, _, _ := rowsOf(todoDecide)(in, Scope{}); slices.Contains(rows, "prod/c ledger 2.0.0 prod") {
		t.Fatalf("a Stage's newer candidate leaves the older promotion in: %v", rows)
	}
}

// TestTodoDecidePaused (R12-04, RC10): a decision on a paused Stage is in no To decide, so no page claims it waits on a
// person's Home while the pause holds it; lifting the pause brings it back.
func TestTodoDecidePaused(t *testing.T) {
	dec := []Decision{{Namespace: "prod-us", Name: "p", Service: "pay-agent", Version: "1.0.0", Environment: "prod-us", Type: "promote"}}
	state := "paused"
	in := Input{Live: &Live{Decisions: func() ([]Decision, error) { return dec, nil }, Stages: func() ([]Stage, error) {
		return []Stage{{Service: "pay-agent", Environment: "prod-us", State: state}}, nil
	}}}
	if rows, _, _ := rowsOf(todoDecide)(in, Scope{}); len(rows) != 0 {
		t.Fatalf("a paused Stage's decision is in To decide: %v", rows)
	}
	state = "waiting"
	if rows, _, _ := rowsOf(todoDecide)(in, Scope{}); len(rows) != 1 {
		t.Fatalf("the decision did not come back once the pause lifted: %v", rows)
	}
}

// TestTodoOwnViewOnly (R14-03, RC02): a known caller on no team (view-only Val) has nothing waiting for them: every
// todo.own key is known and empty. A caller not read yet is unknown.
func TestTodoOwnViewOnly(t *testing.T) {
	dec := []Decision{{Namespace: "prod", Name: "a", Service: "pay", Version: "1.0.0", Environment: "prod", Type: "promote"}}
	in := Input{Live: &Live{Decisions: func() ([]Decision, error) { return dec, nil }, Caller: &Caller{Mode: "shared", User: "val@example.com"}}}
	for _, k := range []string{"todo.own.decide", "todo.own.drafts", "todo.own"} {
		rows, _, known, err := defs[k].list(in, Scope{})
		if err != nil || !known || len(rows) != 0 {
			t.Errorf("%s for a view-only caller = %v known %v err %v, want known and empty", k, rows, known, err)
		}
	}
	in.Live.Caller = nil
	if _, _, known, _ := defs["todo.own.decide"].list(in, Scope{}); known {
		t.Error("todo.own.decide is known before the caller is read")
	}
}

// TestTodoViewOnlyDecidesNothing (R14-03, RC02): for a view-only caller no decision waits on any scope (MayOf refuses
// them every decision), so the rail's Decide agrees with the headline; the fleet's decisions.waiting still lists it.
func TestTodoViewOnlyDecidesNothing(t *testing.T) {
	snap, _ := fleet.Build(context.Background(), fleet.BuildOptions{})
	dec := []Decision{{Namespace: "prod", Name: "a", Service: "pay", Version: "1.0.0", Environment: "prod", Type: "promote"}}
	in := Input{Q: fleet.NewQuery(snap), Live: &Live{Decisions: func() ([]Decision, error) { return dec, nil }, Caller: &Caller{Mode: "shared", User: "val@example.com"}}}
	if f, _ := Compute(in, "todo.decide", Scope{}); !f.Known || f.Total != 0 {
		t.Errorf("view-only To decide = %v known %v, want known and empty", f.Rows, f.Known)
	}
	if f, _ := Compute(in, "decisions.waiting", Scope{}); f.Total != 1 {
		t.Errorf("the fleet lost the waiting decision: %v", f.Rows)
	}
}

// TestTodoViewOnlyDraftsNothing (R14-03, RC02): a view-only caller reviews no draft, even one that could be published;
// a person on a team reads the same draft.
func TestTodoViewOnlyDraftsNothing(t *testing.T) {
	ds := []Draft{{ID: "d1", Kind: "service", Name: "pay", Publishable: true}}
	snap, _ := fleet.Build(context.Background(), fleet.BuildOptions{})
	in := Input{Q: fleet.NewQuery(snap), Live: &Live{Drafts: func() ([]Draft, error) { return ds, nil }, Caller: &Caller{Mode: "shared", User: "val@example.com"}}}
	// the row's act is decided by MayOf in Compute (the fact's Act), never by the row reader
	if f, _ := Compute(in, "todo.drafts", Scope{Service: "pay"}); !f.Known || f.Total != 0 {
		t.Errorf("view-only drafts lane = %v known %v, want known and empty", f.Rows, f.Known)
	}
	in.Live.Caller = &Caller{Mode: "shared", User: "alice@example.com", Teams: []string{"payments"}}
	if f, _ := Compute(in, "todo.drafts", Scope{Service: "pay"}); f.Total != 1 {
		t.Errorf("a person on a team lost the draft: %v", f.Rows)
	}
}

// TestTodoDecideAskedTeam (delivery-demo B7): a held change asked of team orders on a service team payments owns waits
// on orders: it is in orders' scoped To decide. A person's own To decide is the inbox's answer rule
// (Decision.AsksCaller), never a match on their teams: carol is asked it, and a payments person, or an orders person
// the rule does not ask (a gate naming another approver), is not.
func TestTodoDecideAskedTeam(t *testing.T) {
	snap, _ := fleet.Build(context.Background(), fleet.BuildOptions{})
	dec := []Decision{{Namespace: "prod", Name: "payments-auto", Service: "payments", Version: "3.0.0", Environment: "prod", Type: "promote", Asked: []string{"orders"}, AsksCaller: true}}
	carol := &Caller{Mode: "shared", User: "carol@example.com", Teams: []string{"orders"}}
	in := Input{Q: fleet.NewQuery(snap), Live: &Live{Decisions: func() ([]Decision, error) { return dec, nil }, Caller: carol}}
	if f, _ := Compute(in, "todo.decide", Scope{Team: "orders"}); !f.Known || f.Total != 1 {
		t.Errorf("orders' To decide = %v known %v, want the change asked of orders", f.Rows, f.Known)
	}
	if f, _ := Compute(in, "todo.own.decide", Scope{}); !f.Known || f.Total != 1 {
		t.Errorf("carol's own To decide = %v known %v, want the change the inbox asks of her", f.Rows, f.Known)
	}
	dec[0].AsksCaller = false
	for _, who := range []*Caller{{Mode: "shared", User: "pat@example.com", Teams: []string{"payments"}}, carol} {
		in.Live.Caller = who
		if f, _ := Compute(in, "todo.own.decide", Scope{}); f.Total != 0 {
			t.Errorf("%s is asked a change the inbox does not ask of them: %v", who.User, f.Rows)
		}
	}
}
