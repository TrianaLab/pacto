package fleet_test

import (
	"testing"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestServiceStates: every service's sole owner key and the worst part of
// its strip, as StatusOf computes it; AudienceHas keeps a's services, and
// every key for no audience; RevisionRef is the revision's reference.
func TestServiceStates(t *testing.T) {
	q := peopleQuery(t)
	states := q.ServiceStates()
	if len(states) != 3 || states["app"].OwnerKey != "team:team-a" || states["solo"].OwnerKey != "dri:alice@x.io" {
		t.Fatalf("states %+v", states)
	}
	st := q.StatusOf(fleet.KindService, "lib")
	if w := st.Parts[st.Worst]; states["lib"] != (fleet.ServiceState{OwnerKey: "team:team-b", Part: w.Name, State: w.State, Reason: w.Reason}) {
		t.Errorf("lib %+v, strip %+v", states["lib"], w)
	}
	has := q.AudienceHas(&fleet.Audience{OwnerKeys: []string{"team:team-b"}})
	if !has("lib") || has("app") || !q.AudienceHas(nil)("anything") {
		t.Error("audience")
	}
	for _, r := range q.SnapshotForSerialization().Revisions {
		if ref := fleet.RevisionRef(r); ref.Kind != fleet.KindRevision || ref.Key != string(r.Key) {
			t.Errorf("ref %+v", ref)
		}
	}
}
