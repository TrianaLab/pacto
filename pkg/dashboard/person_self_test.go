package dashboard

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// selfQuery is a fleet whose owners spell their teams every way a contract does (commerce-team, team-payments,
// platform) and names dana as a DRI, so a resolver that normalises a team differently from facts.TeamName disagrees.
func selfQuery(t *testing.T) *fleet.Query {
	t.Helper()
	rev := func(name string, o contract.Owner, d string) fleet.RawRevision {
		digest := "sha256:" + strings.Repeat(d, 64)
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.0",
			Service: contract.Service{Name: name, Version: "1.0.0", Owner: o}}, RawYAML: []byte(name), FS: fstest.MapFS{}},
			ResolvedRef: "oci://x/" + name + "@" + digest, Digest: digest}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("local", "local", &fleet.Collection{
		Revisions: []fleet.RawRevision{
			rev("orders", contract.Owner{Team: "commerce-team"}, "a"),
			rev("payments", contract.Owner{Team: "team-payments"}, "b"),
			rev("catalog", contract.Owner{Team: "platform"}, "c"),
			rev("web", contract.Owner{Team: "web-team", DRI: "dana@example.com"}, "d"),
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

// TestOneIdentity (RC38): who is looking is one record. For every persona the teams /api/me names (whoIsLooking) with a
// verified why (a session group or the owner policy, sec-c SEC-C3-AGENT-03) are the teams every permission is decided for (factCaller), by the one owner key each team is keyed by, and the teams the
// session serves the client (self.teams, each in contract.TeamName's form).
func TestOneIdentity(t *testing.T) {
	q := selfQuery(t)
	val := story.Persona{Name: "val", User: "val@example.com", Groups: []string{"pacto-viewers"}}
	for _, p := range []story.Persona{story.PayAgent, story.Dana, story.Alice, story.Carol, story.Sam, story.Lena, story.Pat, val} {
		st := AuthState{SignedIn: true, User: p.User, Email: p.User, Groups: p.Groups}
		s := NewServer(Options{Fleet: fleetOf(q), Auth: viewerAuth(false, st)})
		r, _ := http.NewRequest(http.MethodGet, "/api/me", nil)
		ctx := context.WithValue(t.Context(), requestKey{}, r)
		me, _ := s.whoIsLooking(ctx, q)
		var looking []string
		for _, tm := range me.Teams {
			if _, ok := contract.TeamOfKey(tm.OwnerKey); ok && slices.ContainsFunc(tm.Why, verifiedWhy) && !slices.Contains(looking, tm.OwnerKey) {
				looking = append(looking, tm.OwnerKey)
			}
		}
		var caller []string
		if c := s.factCaller(ctx); c != nil {
			caller = slices.Clone(c.Teams)
		}
		slices.Sort(looking)
		slices.Sort(caller)
		if !slices.Equal(looking, caller) {
			t.Errorf("%s: whoIsLooking teams %v, factCaller teams %v", p.Name, looking, caller)
		}
		// the session's self names each of those teams once, in contract.TeamName's form
		var labels []string
		for _, k := range caller {
			labels = append(labels, contract.TeamName(k))
		}
		sess, err := s.session(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.Sorted(slices.Values(sess.Body.Self.Teams)); !slices.Equal(got, slices.Sorted(slices.Values(labels))) && len(got)+len(labels) > 0 {
			t.Errorf("%s: the session serves teams %v, the caller's are %v", p.Name, got, labels)
		}
	}
}
