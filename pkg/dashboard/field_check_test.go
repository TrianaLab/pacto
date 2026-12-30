package dashboard

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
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

// TestFieldCheckAcceptRename (#706): an offering accepted from a found
// revision is refused inline under any other name, with the accept plan's
// code; under the offered name it holds.
func TestFieldCheckAcceptRename(t *testing.T) {
	base := blockHost(t, true)
	var renamed, kept FieldCheck
	postJSON(t, base+"/api/field-check", map[string]any{"rule": "name", "what": "offering", "value": "pg", "path": "name", "accept": "rds-postgres"}, http.StatusOK, &renamed)
	if len(renamed.Refusals) != 1 || renamed.Refusals[0].Code != "OfferingMismatch" || renamed.Refusals[0].Path != "name" ||
		renamed.Refusals[0].Message != "The inferred offering offers rds-postgres, not pg: accept it as offering:rds-postgres." {
		t.Fatalf("a renamed accept: %+v", renamed)
	}
	postJSON(t, base+"/api/field-check", map[string]any{"rule": "name", "what": "offering", "value": "rds-postgres", "path": "name", "accept": "rds-postgres"}, http.StatusOK, &kept)
	if len(kept.Refusals) != 0 {
		t.Fatalf("the offered name: %+v", kept)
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

// TestFieldCheckRefusesATakenServiceName (#706 W3 P2): a new service's name
// the fleet holds is refused as taken, naming who owns it and the way out,
// with next.service the service whose page it opens;
// a free name, a name only a draft would hold and a host that reads no
// fleet refuse nothing.
func TestFieldCheckRefusesATakenServiceName(t *testing.T) {
	base := startDeliveryWith(t, sampleCluster(), Options{Fleet: ownedFleet(t)}, true, nil)
	check := func(base string, body map[string]any) []string {
		var out FieldCheck
		postJSON(t, base+"/api/field-check", body, http.StatusOK, &out)
		var got []string
		for _, r := range out.Refusals {
			s := string(r.Code) + " " + r.Path + " " + r.Message
			if r.Next != nil {
				s += " next=" + r.Next.Service
			}
			got = append(got, s)
		}
		return got
	}
	if got := check(base, map[string]any{"rule": "name", "what": "service", "value": "payments", "path": "name", "new": true}); !reflect.DeepEqual(got, []string{"NameTaken name The service payments already exists, owned by team-payments: open it or pick another name. next=payments"}) {
		t.Errorf("a taken service name: %v", got)
	}
	for _, body := range []map[string]any{
		{"rule": "name", "what": "service", "value": "gift-cards", "path": "name", "new": true},
		{"rule": "name", "what": "service", "value": "payments", "path": "name"},
	} {
		if got := check(base, body); len(got) != 0 {
			t.Errorf("%v: %v", body, got)
		}
	}
	if got := check(base, map[string]any{"rule": "name", "what": "service", "value": "orders", "path": "name", "new": true, "held": []string{"orders"}}); len(got) != 1 || !strings.HasPrefix(got[0], "NameTaken name Another service") {
		t.Errorf("a name the draft holds: %v", got)
	}
	if got := check(mapServer(t, Options{}), map[string]any{"rule": "name", "what": "service", "value": "payments", "new": true}); len(got) != 0 {
		t.Errorf("unread fleet: %v", got)
	}
}
