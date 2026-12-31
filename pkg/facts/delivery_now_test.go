package facts

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/fleetgen"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// Delivery Now's Waiting and Moving now (convergence round 3, items 7, 11 and 12): each heading is a change-unit fact
// whose rows are the changes its list draws, by the key the list draws them under.
func TestDeliveryNowFacts(t *testing.T) {
	live := &Live{
		Moving: func() ([]Decision, error) {
			return []Decision{{Namespace: "prod", Name: "w", Service: "a", Environment: "prod", State: "waiting"},
				{Namespace: "prod", Name: "v", Service: "a", Environment: "prod", State: "verifying"},
				{Namespace: "test", Name: "m", Service: "b", Environment: "test", State: "moving"}}, nil
		},
		Waiting: func() ([]Stopped, error) {
			return []Stopped{{Key: "prod/e", Service: "a", Environment: "prod"}, {Key: "frozen:prod/a", Service: "a", Environment: "prod"},
				{Key: "frozen:prod/a", Service: "a", Environment: "prod"}, {Key: "blocked:test/b", Service: "b", Environment: "test"}, {Key: "draft:d1"}}, nil
		},
	}
	now := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, fleetgen.Collection(30, 1, now)))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	in := Input{Q: q, Live: live}
	for _, c := range []struct {
		key  string
		s    Scope
		want []string
	}{
		// a change held for a person is To decide's, never Moving now's
		{"delivery.moving", Scope{}, []string{"prod/v", "test/m"}},
		{"delivery.moving", Scope{Env: "test"}, []string{"test/m"}},
		// each change once; a draft names no environment, so it stays under an environment scope
		{"delivery.waiting", Scope{}, []string{"prod/e", "frozen:prod/a", "blocked:test/b", "draft:d1"}},
		{"delivery.waiting", Scope{Env: "prod"}, []string{"prod/e", "frozen:prod/a", "draft:d1"}},
	} {
		f, err := Compute(in, c.key, c.s)
		if err != nil {
			t.Fatalf("%s %+v: %v", c.key, c.s, err)
		}
		if !f.Known || f.Unit != "change" || f.Total != len(c.want) || !slices.Equal(f.Rows, c.want) {
			t.Errorf("%s %+v = %+v, want %v", c.key, c.s, f, c.want)
		}
	}
	// unread: unknown, never 0
	for _, k := range []string{"delivery.moving", "delivery.waiting"} {
		if f, _ := Compute(Input{Q: q, Live: &Live{}}, k, Scope{}); f.Known {
			t.Errorf("%s with nothing read = %+v, want unknown", k, f)
		}
	}
}

// A ladder's name and its environments may hold a "/" (edge-cluster/staging → prod): its step's gates are still its own.
func TestLadderStepWithSlashes(t *testing.T) {
	live := &Live{Ladders: func() ([]Ladder, error) {
		return []Ladder{{ID: "edge-cluster/staging>prod", Name: "edge-cluster/staging → prod", Steps: []LadderStep{{From: "edge-cluster/staging", To: "prod", Gates: []LadderGate{{Type: "person", State: "clear"}}}}},
			{ID: "edge-cluster>prod", Name: "edge-cluster", Steps: []LadderStep{{From: "x", To: "prod"}}}}, nil
	}}
	st, known, err := ladderStep(Input{Live: live}, Scope{Object: "edge-cluster/staging → prod/edge-cluster/staging>prod"})
	if err != nil || !known || st == nil || len(st.Gates) != 1 || st.Gates[0].Type != "person" {
		t.Fatalf("step = %+v %v %v", st, known, err)
	}
}
