package dashboard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestFieldCheckRoute (R15-forms): POST /api/field-check answers the field
// rule's refusal at the path the request names (value when it names none),
// and none for a value that holds.
func TestFieldCheckRoute(t *testing.T) {
	base := blockHost(t, true)
	var bad, good, at FieldCheck
	postJSON(t, base+"/api/field-check", map[string]any{"rule": "name", "what": "cluster", "value": "EU West"}, http.StatusOK, &bad)
	if len(bad.Refusals) != 1 || bad.Refusals[0].Code != "NameInvalid" || bad.Refusals[0].Path != "value" {
		t.Fatalf("an invalid name: %+v", bad)
	}
	postJSON(t, base+"/api/field-check", map[string]any{"rule": "reason", "what": "why you reject it", "value": " ", "path": "reason"}, http.StatusOK, &at)
	if len(at.Refusals) != 1 || at.Refusals[0].Code != "ReasonRequired" || at.Refusals[0].Path != "reason" {
		t.Fatalf("an empty reason at its path: %+v", at)
	}
	postJSON(t, base+"/api/field-check", map[string]any{"rule": "selector", "what": "the clusters", "value": "region=eu"}, http.StatusOK, &good)
	if good.Refusals == nil || len(good.Refusals) != 0 {
		t.Fatalf("a selector that holds: %+v", good)
	}
}

// TestPlanViewCarriesSourceScopes (R15-forms): a source plan's answer to the
// scopes a form offers reaches the plan the routes answer, refused or not.
func TestPlanViewCarriesSourceScopes(t *testing.T) {
	sc := &block.SourceScopes{Held: []block.SourceHold{{Cluster: "hub", Namespace: "*", By: "argo", Type: "argocd"}}, Free: &block.SourceScope{Cluster: "eu", Namespace: "*"}}
	out := planView(block.Plan{Kind: block.KindSource, Detail: block.SourceDetail{Scopes: sc}}, "")
	if out.Scopes == nil || out.Scopes.Held[0].By != "argo" || out.Scopes.Free.Cluster != "eu" {
		t.Fatalf("scopes: %+v", out.Scopes)
	}
	if c, _ := (BlockChangeInput{Kind: "source", Name: "flux", Scopes: &block.ScopeQuery{Clusters: []string{"hub"}}}).change(); c.Scopes == nil || c.Scopes.Clusters[0] != "hub" {
		t.Fatalf("the change carries the scopes: %+v", c.Scopes)
	}
}

// TestFieldCheckJudgesWhatOnlyTheServerReads (R15-forms): a new cluster's
// name is judged against the hub's members, a name a draft holds (held) is
// taken, and an entity is judged against what Pacto reads of its kind; an
// entity Pacto cannot read is never refused on a guess.
func TestFieldCheckJudgesWhatOnlyTheServerReads(t *testing.T) {
	l := memberList()
	l.Hub.Name = "hub"
	base := startDeliveryWith(t, sampleCluster("acme:team-checkout"), Options{Fleet: ownedFleet(t), Auth: (&authed{state: AuthState{SignedIn: true}}).auth(false, true), ClusterJoins: joinsOf(l, nil)}, true, nil)
	check := func(base string, body map[string]any) string {
		var out FieldCheck
		postJSON(t, base+"/api/field-check", body, http.StatusOK, &out)
		if len(out.Refusals) == 0 {
			return ""
		}
		return string(out.Refusals[0].Code) + " " + out.Refusals[0].Path
	}
	for _, c := range []struct {
		body map[string]any
		want string
	}{
		{map[string]any{"rule": "name", "what": "cluster", "value": "eu-prod", "path": "nm", "new": true}, "NameTaken nm"},
		{map[string]any{"rule": "name", "what": "cluster", "value": "eu-prod", "path": "nm"}, ""},
		{map[string]any{"rule": "name", "what": "environment", "value": "pr-1", "held": []string{"PR-1"}}, "NameTaken value"},
		{map[string]any{"rule": "entity", "what": "environment", "value": "books"}, ""},
		{map[string]any{"rule": "name", "what": "environment", "value": "books", "new": true}, "NameTaken value"},
		{map[string]any{"rule": "name", "what": "environment", "value": "books"}, ""},
		{map[string]any{"rule": "entity", "what": "environment", "value": "nope"}, "NotFound value"},
		{map[string]any{"rule": "entity", "what": "cluster", "value": "eu-prod"}, ""},
		{map[string]any{"rule": "entity", "what": "cluster", "value": "us-west"}, "NotFound value"},
		{map[string]any{"rule": "entity", "what": "team", "value": "team-ledger"}, ""},
		{map[string]any{"rule": "entity", "what": "service", "value": "nope"}, "NotFound value"},
		{map[string]any{"rule": "entity", "what": "galaxy", "value": "nope"}, ""},
	} {
		if got := check(base, c.body); got != c.want {
			t.Errorf("%v: got %q, want %q", c.body, got, c.want)
		}
	}
	// a host that reads none of them refuses nothing it cannot tell
	bare := mapServer(t, Options{})
	for _, what := range []string{"cluster", "environment", "team", "offering"} {
		if got := check(bare, map[string]any{"rule": "entity", "what": what, "value": "x"}); got != "" {
			t.Errorf("unread %s: %q", what, got)
		}
		if got := check(bare, map[string]any{"rule": "name", "what": what, "value": "x", "new": true}); got != "" {
			t.Errorf("unread new %s: %q", what, got)
		}
	}
	// a read that fails is no read
	broken := startDeliveryWith(t, sampleCluster(), Options{Fleet: func(context.Context) (*fleet.Query, error) { return nil, errors.New("down") }, ClusterJoins: joinsOf(l, errors.New("401"))}, true, errors.New("no client"))
	for _, what := range []string{"cluster", "environment", "service"} {
		if got := check(broken, map[string]any{"rule": "entity", "what": what, "value": "x"}); got != "" {
			t.Errorf("broken %s: %q", what, got)
		}
	}
	if got := check(broken, map[string]any{"rule": "name", "what": "cluster", "value": "eu-prod", "new": true}); got != "" {
		t.Errorf("broken new cluster: %q", got)
	}
}

// TestFieldCheckNamesTheServerHolds: a new offering's name is judged against
// the declared offerings the fleet holds, a golden path's against the
// golden paths, and a team against the owners of a service now and the
// caller's own teams.
func TestFieldCheckNamesTheServerHolds(t *testing.T) {
	ctx := context.Background()
	q := fleet.NewQuery(testutil.CanonicalFleet(t))
	s := NewServer(Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }})
	if got := s.heldNames(ctx, "offering"); !reflect.DeepEqual(got, []string{"cache", "postgresql", "xpostgres"}) {
		t.Errorf("declared offerings: %v", got)
	}
	if got, none := s.heldNames(ctx, "golden-path"), s.heldNames(ctx, "service"); len(got) != 0 || none != nil {
		t.Errorf("golden paths %v, a kind with no names %v", got, none)
	}
	me := NewServer(Options{Fleet: fleetOf(teamsQuery(t)), Auth: &Auth{State: carol}, OwnerPolicy: growthPolicy})
	if got := me.entityNames(ctx, "team"); !reflect.DeepEqual(got[len(got)-3:], []string{"growth", "a", "b"}) { // each named once by contract.TeamName
		t.Errorf("the caller's own teams count: %v", got)
	}
	observed := NewServer(Options{Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{}))})
	if got := observed.heldNames(ctx, "offering"); got != nil {
		t.Errorf("no offering: %v", got)
	}
}

// TestFieldCheckRefusesAHeldServiceName (#706 B9): a new service's name the
// fleet already holds is refused NameTaken, naming its owner and the service
// (subject service:<name>, which a page opens), by one lookup of the name,
// so a fleet past any list's first page still refuses it; a name no service
// holds, and the same name on an edit (new unset), pass.
func TestFieldCheckRefusesAHeldServiceName(t *testing.T) {
	snap := fleet.NewQuery(testutil.CanonicalFleet(t)).SnapshotForSerialization()
	for i := range 2000 { // a fleet whose name list never reaches zz-last within a page
		k := fleet.ServiceKey(fmt.Sprintf("svc-%04d-%s", i, strings.Repeat("long", 12)))
		snap.Services[k] = &fleet.ServiceRecord{Key: k, Name: string(k)}
	}
	snap.Services["zz-last"] = &fleet.ServiceRecord{Key: "zz-last", Name: "zz-last"}
	snap.Services["keyed-only"] = &fleet.ServiceRecord{Key: "keyed-only", Name: "shown-as"} // its key matches the lookup, its label is another name
	q := fleet.NewQuery(snap)
	base := startDeliveryWith(t, sampleCluster(), Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }}, true, nil)
	check := func(value string, isNew bool) []refusal.Refusal {
		var out FieldCheck
		postJSON(t, base+"/api/field-check", map[string]any{"rule": "name", "what": "service", "value": value, "path": "name", "new": isNew}, http.StatusOK, &out)
		return out.Refusals
	}
	if r := check("payments", true); len(r) != 1 || r[0].Code != refusal.NameTaken || r[0].Path != "name" || r[0].Subject != "service:payments" ||
		r[0].Message != "The service payments already exists, owned by finance." {
		t.Fatalf("a held name: %+v", r)
	}
	if r := check("zz-last", true); len(r) != 1 || r[0].Subject != "service:zz-last" || r[0].Message != "The service zz-last already exists." {
		t.Fatalf("a held name past the first page, with no owner: %+v", r)
	}
	if r := check("payments-v2", true); len(r) != 0 {
		t.Fatalf("a free name: %+v", r)
	}
	if r := check("payments", false); len(r) != 0 {
		t.Fatalf("an edit's own name: %+v", r)
	}
	if r := check("keyed-only", true); len(r) != 0 {
		t.Fatalf("a key whose service goes by another name holds no name: %+v", r)
	}
	if r := check("   ", true); len(r) != 1 || r[0].Code == refusal.NameTaken {
		t.Fatalf("an empty name is its own rule's refusal, never a taken one: %+v", r)
	}
}
