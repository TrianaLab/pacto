package facts

import (
	"context"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestPersonScopeRows (RC02): each row of a person-scoped key is decided by MayOf on the object it acts on, so a person
// on team platform reads the ladder and platform entities but no other team's Fix, a view-only person reads nothing, and
// nobody identified reads unknown.
func TestPersonScopeRows(t *testing.T) {
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	pat := &Caller{Mode: "shared", User: "pat@example.com", Teams: []string{"platform"}}
	in := Input{Q: q, Live: &Live{Caller: pat}}
	for _, c := range []struct {
		row  string
		want bool
	}{
		{"checks:orders:health", true}, // a service Pacto reads nothing of is the maker's: pat's team makes it
		{"range:orders", true},
		{"ent:cluster:eu%2F1", true},
		{"ladder:sha256:abc", true},
		{"preview:pr-1 true 30 orders test", true},
		{"review:ci", true},
		{"ns/orders-1 orders 1.2.0 prod", true},
		{"d-1 offering postgresql", true},
		{"d-2 settings", true},
		{"lonely", false},
	} {
		if m := defs["todo.own"].Act(in, Scope{}, c.row); m.Allowed != c.want {
			t.Errorf("todo.own row %q: %+v, want allowed %v", c.row, m, c.want)
		}
	}
	if m := defs["person.actions"].Act(in, Scope{Object: "orders/prod"}, "promote"); !m.Allowed {
		t.Errorf("person.actions on a Stage of pat's own making: %+v", m)
	}
	if m := defs["stages.waiting"].Act(in, Scope{}, "orders prod (ns/orders-prod)"); !m.Allowed {
		t.Errorf("stages.waiting on a Stage of pat's own making: %+v", m)
	}
	if defs["services.declared"].Act != nil || defs["decisions.waiting"].Act != nil {
		t.Error("a fact that observes the fleet asks an act of its reader")
	}
	val := Input{Q: q, Live: &Live{Caller: &Caller{Mode: "shared", User: "val@example.com"}}}
	if m := defs["drafts.review"].Act(val, Scope{}, "d-1 offering postgresql"); m.Allowed {
		t.Errorf("a view-only person may publish a draft: %+v", m)
	}
	// Compute: rows the caller may not act on are dropped; nobody identified is unknown
	drafts := func() ([]Draft, error) {
		return []Draft{{ID: "d-1", Kind: "offering", Name: "postgresql", Publishable: true}}, nil
	}
	if f, err := Compute(Input{Q: q, Live: &Live{Caller: val.Live.Caller, Drafts: drafts}}, "drafts.review", Scope{}); err != nil || !f.Known || f.Total != 0 {
		t.Errorf("a view-only person's drafts to review: %+v %v", f, err)
	}
	if f, err := Compute(Input{Q: q, Live: &Live{Caller: pat, Drafts: drafts}}, "drafts.review", Scope{}); err != nil || f.Total != 1 {
		t.Errorf("pat's drafts to review: %+v %v", f, err)
	}
	if f, err := Compute(Input{Q: q, Live: &Live{Drafts: drafts}}, "drafts.review", Scope{}); err != nil || f.Known {
		t.Errorf("nobody identified reads drafts to review as known: %+v %v", f, err)
	}
}
