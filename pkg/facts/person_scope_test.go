package facts

import (
	"context"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestPersonScopeRows (RC02): each row of a person-scoped key carries the act its record asks (a decision decides its
// Stage, a draft publishes its block, the ladder is decided by its owner, a preview is its requester's, the CI step edits
// the caller's own repositories, an action operates its Stage), so a person on team platform reads what platform may act
// on, a view-only person reads nothing, and nobody identified reads unknown. A key lists rows or acts, never both.
func TestPersonScopeRows(t *testing.T) {
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	pat := &Caller{Mode: "shared", User: "pat@example.com", Teams: []string{"platform"}}
	val := &Caller{Mode: "shared", User: "val@example.com"}
	live := func(c *Caller) *Live {
		return &Live{Caller: c,
			Drafts: func() ([]Draft, error) {
				return []Draft{{ID: "d-1", Kind: "offering", Name: "postgresql", Publishable: true}}, nil
			},
			Decisions: func() ([]Decision, error) {
				return []Decision{{Namespace: "ns", Name: "orders-1", Service: "orders", Version: "1.2.0", Environment: "prod"}}, nil
			},
			Ladder: func() (string, error) { return "sha256:abc", nil },
			Stages: func() ([]Stage, error) {
				return []Stage{{Service: "orders", Environment: "prod", Namespace: "ns", Name: "orders-prod", State: "waiting"}}, nil
			},
			Offers: func(string) ([]Stage, error) {
				return []Stage{{Environment: "prod", Offers: []Offer{{Action: "promote", Available: true}, {Action: "pause", Reason: "already paused"}}}}, nil
			},
		}
	}
	want := map[string][]string{
		"todo.decide":    {"ns/orders-1 orders 1.2.0 prod"},
		"todo.own":       {"d-1 offering postgresql", "ladder:sha256:abc"},
		"drafts.review":  {"d-1 offering postgresql"},
		"stages.waiting": {"orders prod (ns/orders-prod)"},
	}
	for key, rows := range want {
		f, err := Compute(Input{Q: q, Live: live(pat)}, key, Scope{})
		if err != nil || !f.Known || !slices.Equal(f.Rows, rows) {
			t.Errorf("pat's %s = %v %v, want %v", key, f.Rows, err, rows)
		}
		if f, err := Compute(Input{Q: q, Live: live(val)}, key, Scope{}); err != nil || !f.Known || f.Total != 0 {
			t.Errorf("view-only val's %s = %+v %v, want known and empty", key, f, err)
		}
		if f, err := Compute(Input{Q: q, Live: live(nil)}, key, Scope{}); err != nil || f.Known {
			t.Errorf("nobody identified reads %s as known: %+v %v", key, f, err)
		}
	}
	if f, err := Compute(Input{Q: q, Live: live(pat)}, "person.actions", Scope{Object: "orders/prod"}); err != nil || !slices.Equal(f.Rows, []string{"promote"}) {
		t.Errorf("pat's actions on a Stage of pat's own making: %v %v", f.Rows, err)
	}
	if f, err := Compute(Input{Q: q, Live: live(val)}, "person.refused", Scope{Object: "orders/prod"}); err != nil || !slices.Equal(f.Rows, []string{"pause: already paused"}) {
		t.Errorf("the refused actions are an observation, the same for everyone: %v %v", f.Rows, err)
	}
	if rows, ok, _, _ := defs["decisions.waiting"].Asks(Input{Q: q, Live: live(val)}, Scope{}); ok || rows != nil {
		t.Error("a fact that observes the fleet asks an act of its reader")
	}
	if rows, ok, known, err := defs["todo.decide"].Asks(Input{Q: q, Live: live(val)}, Scope{}); !ok || !known || err != nil || len(rows) != 1 || rows[0].Verb != "decide" {
		t.Errorf("a decision asks its Stage's owner to decide it, before MayOf keeps it: %+v %v", rows, err)
	}
	if rows, ok, known, _ := defs["todo.decide"].Asks(Input{Q: q, Live: live(nil)}, Scope{}); !ok || known || rows != nil {
		t.Errorf("nothing is asked of nobody: %+v", rows)
	}
	for _, d := range []Def{{}, {rows: count(servicesAll), asks: todoDecide}} {
		if _, _, _, err := d.list(Input{Q: q}, Scope{}); err == nil {
			t.Errorf("a key with rows and asks %v, %v answers", d.rows != nil, d.asks != nil)
		}
	}
	// a preview is its requester's: asked of the one who asked for it, by name
	if m := MayOfObject(*pat, previewAsk("preview:pr-1 true 30 orders test", pat.User).Owner, "withdraw"); !m.Allowed {
		t.Errorf("the requester may not act on their own preview: %+v", m)
	}
	if m := MayOfObject(*val, previewAsk("preview:pr-1 true 30 orders test", pat.User).Owner, "withdraw"); m.Allowed {
		t.Errorf("another person may act on a preview: %+v", m)
	}
}
