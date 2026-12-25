package dashboard

import (
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
)

// kindOwnerCase is one change of the owner fixture: its kind, the owner it
// names ("" for none) and the owner the drafts listing answers for it.
type kindOwnerCase struct {
	Kind  string `json:"kind"`
	Owner string `json:"owner"`
	Want  string `json:"want"`
}

// kindOwnerFixture is the committed fixture the dashboard's own test runs its
// path on (src/app/data/owner.kinds.test.ts): the session's kindOwners and
// one case per kind with no owner, a bare team and a team- prefixed one.
const kindOwnerFixture = "testdata/kind-owners.json"

// TestSessionKindOwners: the session serves draftOwner's answer for every
// registered block kind, the drafts listing (draftView) answers the same for a
// real draft of it, and the committed fixture the client test reads is what
// these real paths produce (UPDATE_KIND_OWNERS=1 rewrites it).
func TestSessionKindOwners(t *testing.T) {
	srv := startServer(t, NewServer(Options{UI: testUI()}))
	_, sess := call(t, http.MethodGet, srv+"/api/session", nil)
	served, _ := sess["kindOwners"].(map[string]any)
	got := struct {
		KindOwners map[string]string `json:"kindOwners"`
		Cases      []kindOwnerCase   `json:"cases"`
	}{KindOwners: map[string]string{}}
	for _, k := range block.Kinds() {
		v, ok := served[string(k.Kind)].(string)
		if !ok {
			t.Fatalf("session has no owner for kind %s: %v", k.Kind, served)
		}
		got.KindOwners[string(k.Kind)] = v
		for _, owner := range []string{"", "payments", "team-payments"} {
			d := draftView(blockdraft.Draft{Kind: k.Kind, Name: "x", Change: block.Change{Owner: owner}})
			if owner == "" && d.Owner != v {
				t.Errorf("kind %s: the listing answers %q, the session %q", k.Kind, d.Owner, v)
			}
			got.Cases = append(got.Cases, kindOwnerCase{Kind: string(k.Kind), Owner: owner, Want: d.Owner})
		}
	}
	if got.KindOwners["service"] != "" || got.KindOwners["offering"] != "platform" || got.KindOwners["stage"] != "platform" {
		t.Errorf("kind owners %v", got.KindOwners)
	}
	b, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	b = append(b, '\n')
	if os.Getenv("UPDATE_KIND_OWNERS") == "1" {
		if err := os.WriteFile(kindOwnerFixture, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	committed, err := os.ReadFile(kindOwnerFixture)
	if err != nil || !reflect.DeepEqual(committed, b) {
		t.Fatalf("%s is not what the session and the listing answer now: run UPDATE_KIND_OWNERS=1 go test -run TestSessionKindOwners ./pkg/dashboard (%v)", kindOwnerFixture, err)
	}
}
