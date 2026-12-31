package facts

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestTodoDraftsLadder: the installation ladder proposal the caller may confirm is a row of their own drafts lane (over
// everything or their own teams, never another team's slice or one service's), so Home lists Confirm the new environment
// under the count that names it.
func TestTodoDraftsLadder(t *testing.T) {
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	digest := "sha256:abc"
	in := Input{Q: fleet.NewQuery(snap), Live: &Live{
		Drafts: func() ([]Draft, error) { return nil, nil },
		Ladder: func() (string, error) { return digest, nil },
		Caller: &Caller{Mode: "shared", Teams: []string{"team:payments"}},
	}}
	for _, c := range []struct {
		s    Scope
		want bool
	}{{Scope{}, true}, {Scope{Team: "team:payments"}, true}, {Scope{Team: "team:orders"}, false}, {Scope{Service: "pay"}, false}} {
		rows, known, err := rowsOf(todoDrafts)(in, c.s)
		if err != nil || !known || slices.Contains(rows, "ladder:"+digest) != c.want {
			t.Errorf("todo.drafts over %+v = %v %v %v, want the ladder row %v", c.s, rows, known, err, c.want)
		}
	}
	digest = ""
	if rows, _, _ := rowsOf(todoDrafts)(in, Scope{}); slices.ContainsFunc(rows, func(r string) bool { return r == "ladder:" }) {
		t.Errorf("no proposal to confirm still lists a ladder row: %v", rows)
	}
	in.Live.Ladder = func() (string, error) { return "", errors.New("unreadable") }
	if _, known, err := rowsOf(todoDrafts)(in, Scope{}); known || err == nil {
		t.Errorf("an unreadable ladder reads as known: %v %v", known, err)
	}
}
