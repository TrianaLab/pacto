package facts

import (
	"slices"
	"testing"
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
	rows, known, err := todoDecide(in, Scope{})
	if err != nil || !known || !slices.Equal(rows, []string{"test/b pay 1.10.0 test", "prod/r pay ? prod", "prod/c ledger 2.0.0 prod"}) {
		t.Fatalf("todo.decide = %v %v %v", rows, known, err)
	}
	in.Live.Stages = func() ([]Stage, error) {
		return []Stage{{Service: "ledger", Environment: "prod", CandidateVersion: "2.1.0"}}, nil
	}
	if rows, _, _ := todoDecide(in, Scope{}); slices.Contains(rows, "prod/c ledger 2.0.0 prod") {
		t.Fatalf("a Stage's newer candidate leaves the older promotion in: %v", rows)
	}
}
