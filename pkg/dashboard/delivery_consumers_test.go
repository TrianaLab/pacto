package dashboard

import (
	"context"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestChangeConsumersJoinsCallersAndFloor: a change into payments reaches the
// services the fleet sees calling it joined with its plan's floor, sorted and
// each once; a service the fleet does not hold is unread (nil), never none.
func TestChangeConsumersJoinsCallersAndFloor(t *testing.T) {
	b := func(name string, deps ...contract.Dependency) fleet.RawRevision {
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.0", Dependencies: deps,
			Service: contract.Service{Name: name, Version: "1.0.0", Owner: contract.Owner{Team: "t"}}}}}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("local", "local", &fleet.Collection{
		Revisions: []fleet.RawRevision{b("payments"), b("front", contract.Dependency{Name: "payments", Ref: "oci://x/payments"})},
	}))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	s := NewServer(Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }})
	consumers := s.changeConsumers(context.Background())
	if got := consumers("payments", []string{"zeta", "front"}); !slices.Equal(got, []string{"front", "zeta"}) {
		t.Errorf("consumers of payments = %v", got)
	}
	if got := consumers("payments", nil); !slices.Equal(got, []string{"front"}) {
		t.Errorf("consumers of payments, read once = %v", got)
	}
	if got := consumers("nope", []string{"zeta"}); got != nil {
		t.Errorf("an unread service = %v, want nil", got)
	}
	// facts.Callers reads the snapshot only: another request on the same query reads the query's memo, never Callers
	// again (a facts answer per page evaluated every blocked step's callers anew), and edits no answer it served
	again := s.changeConsumers(context.Background())
	again("payments", nil)[0] = "edited"
	q.Memo("dashboard.changeConsumers\x00payments", func() any { t.Error("the callers of payments are not memoized on the query"); return nil })
	if got := again("payments", nil); !slices.Equal(got, []string{"front"}) {
		t.Errorf("consumers of payments, another request = %v", got)
	}
}
