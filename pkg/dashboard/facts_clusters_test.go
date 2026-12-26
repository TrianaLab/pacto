package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestClusterFacts: the Clusters page's one list, each cluster once: the hub,
// each member not removed (pending while it waits) and each unmatched
// candidate no member already is, by name or display name.
func TestClusterFacts(t *testing.T) {
	l := delivery.ClusterJoinList{Clusters: []delivery.ClusterJoinState{{UID: "u1", Name: "eu-1", State: delivery.JoinApproved}, {UID: "u2", State: delivery.JoinPending},
		{UID: "u3", Name: "gone", State: delivery.JoinRemoved}}, Candidates: []delivery.ClusterCandidate{{Name: "eu-1", Match: "unmatched"}, {Name: "x", DisplayName: "edge", Match: "unmatched"},
		{Name: "edge", Match: "unmatched"}, {Name: "m", Match: "matched"}}}
	got := clusterFacts(l)
	want := []facts.Cluster{{Name: "hub", Kind: "hub"}, {Name: "eu-1", Kind: "member"}, {Name: "u2", Kind: "member", Pending: true}, {Name: "edge", Kind: "found"}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: %+v, want %+v", i, got[i], want[i])
		}
	}
}

// TestClusterAndMemberFactsServed: GET /api/facts answers the Clusters page's
// parts from the one clusters read and a team's members from its team read;
// a team no contract names has none, an owner key that does not parse and a
// clusters read that fails are no answer, never a count.
func TestClusterAndMemberFactsServed(t *testing.T) {
	type answer struct {
		Facts []facts.Fact `json:"facts"`
	}
	srv := statsServer(t, Options{Fleet: ownedFleet(t), ClusterJoins: joinsOf(memberList(), nil)})
	code, body := fetch(t, srv, "/api/facts?rows=-1&keys=clusters.listed,clusters.pending,clusters.joined")
	var a answer
	if err := json.Unmarshal([]byte(body), &a); code != http.StatusOK || err != nil || len(a.Facts) != 3 {
		t.Fatalf("status %d, %v: %s", code, err, body)
	}
	if a.Facts[0].Total != 3 || a.Facts[1].Total != 1 || a.Facts[2].Total != 2 {
		t.Errorf("clusters = %+v", a.Facts)
	}
	teamMemberFactsServed(t)
	down := statsServer(t, Options{Fleet: ownedFleet(t), ClusterJoins: joinsOf(delivery.ClusterJoinList{}, errors.New("401"))})
	if code, body = fetch(t, down, "/api/facts?keys=clusters.listed"); code == http.StatusOK && strings.Contains(body, `"known":true`) {
		t.Errorf("a failed clusters read answered: %s", body)
	}
}

// teamMemberFactsServed: a team's members are its team read's, a team no contract names has none and an owner key
// that does not parse is no answer (TestClusterAndMemberFactsServed).
func teamMemberFactsServed(t *testing.T) {
	t.Helper()
	type answer struct {
		Facts []facts.Fact `json:"facts"`
	}
	// a team whose contract names its DRI: one member
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("local", "local", &fleet.Collection{Revisions: []fleet.RawRevision{{Bundle: &contract.Bundle{
		Contract: &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "payments", Version: "1.0.0", Owner: contract.Owner{Team: "payments", DRI: "ana@acme.io"}}}}}}}))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	srv := statsServer(t, Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }})
	for owner, want := range map[string]int{"team:payments": 1, "team:nobody": 0} {
		code, body := fetch(t, srv, "/api/facts?keys=team.members&object="+owner)
		a := answer{}
		if err := json.Unmarshal([]byte(body), &a); code != http.StatusOK || err != nil || len(a.Facts) != 1 || !a.Facts[0].Known || a.Facts[0].Total != want {
			t.Errorf("%s: status %d, %v: %s", owner, code, err, body)
		}
	}
	if code, body := fetch(t, srv, "/api/facts?keys=team.members&object=not-an-owner"); code == http.StatusOK && strings.Contains(body, `"known":true`) {
		t.Errorf("a bad owner key answered: %s", body)
	}
}
