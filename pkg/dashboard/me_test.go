package dashboard

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// teamsQuery is app, owned by team-a with carol as DRI, and lib, owned by
// team-b; each runs one non-compliant target, so each has attention.
func teamsQuery(t *testing.T) *fleet.Query {
	t.Helper()
	bundle := func(name string, o contract.Owner) *contract.Bundle {
		return &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.0",
			Service: contract.Service{Name: name, Version: "1.0.0", Owner: o}}, RawYAML: []byte(name), FS: fstest.MapFS{}}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("local", "local", &fleet.Collection{
		Revisions: []fleet.RawRevision{
			{Bundle: bundle("app", contract.Owner{Team: "team-a", DRI: "carol"}), ResolvedRef: "oci://x/app@" + validDigest("a"), Digest: validDigest("a")},
			{Bundle: bundle("lib", contract.Owner{Team: "team-b"}), ResolvedRef: "oci://x/lib@" + validDigest("b"), Digest: validDigest("b")},
		},
		Targets: []fleet.RawTarget{
			{Scope: "prod", Kind: "k8s", Name: "app-1", Service: "app", Compliance: fleet.StatusNonCompliant},
			{Scope: "prod", Kind: "k8s", Name: "lib-1", Service: "lib", Compliance: fleet.StatusNonCompliant},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

// carol is signed in with an ID token and the group team-b.
func carol(*http.Request) AuthState {
	return AuthState{SignedIn: true, User: "carol", Email: "carol@x.io", Subject: "carol@x.io", Issuer: "https://idp", Groups: []string{"team-b"}}
}

func growthPolicy(context.Context) (*delivery.OwnerPolicy, string) {
	return &delivery.OwnerPolicy{Teams: map[string][]delivery.SignerRule{"growth": {{Issuer: "https://idp", Subject: `^carol@x\.io$`}}}}, ""
}

func teamKeys(m MeAnswer) map[string][]string {
	out := map[string][]string{}
	for _, t := range m.Teams {
		out[t.OwnerKey] = append(t.Why, t.Provenance)
	}
	return out
}

// TestMeTeamsFromRealSources: the teams come from the contracts (DRI), the
// owner policy (a signer rule) and a session group named like a team, each
// with why and provenance; a group alone is inferred. A team that owns a
// service comes first (ownsFirst): growth owns none, so a is "your team".
func TestMeTeamsFromRealSources(t *testing.T) {
	base := mapServer(t, Options{Fleet: fleetOf(teamsQuery(t)), Auth: &Auth{State: carol}, OwnerPolicy: growthPolicy})
	var me MeAnswer
	getJSON(t, base+"/api/me", http.StatusOK, &me)
	want := map[string][]string{
		"team:team-a": {fleet.WhyContractDRI, "declared"},
		"team:growth": {fleet.WhyOwnerPolicy, "declared"},
		"team:team-b": {fleet.WhySessionGroup, "inferred"},
	}
	if !me.SignedIn || me.Identity != (MeIdentity{Login: "carol", Email: "carol@x.io", Subject: "carol@x.io", Issuer: "https://idp"}) ||
		!reflect.DeepEqual(teamKeys(me), want) || len(me.Limitations) != 0 || me.Teams[0].Label != "a" || me.Teams[0].AsOf.IsZero() {
		t.Errorf("me = %+v", me)
	}
}

// TestMeOwner: the one owner default is served: the single team a session
// group or the owner policy verifies, before a team only a contract names;
// none when two verified teams could own it, so the person chooses; and the
// single team when none is verified.
func TestMeOwner(t *testing.T) {
	for policy, want := range map[bool]string{true: "", false: "b"} {
		o := Options{Fleet: fleetOf(teamsQuery(t)), Auth: &Auth{State: carol}}
		if policy {
			o.OwnerPolicy = growthPolicy
		}
		var me MeAnswer
		getJSON(t, mapServer(t, o)+"/api/me", http.StatusOK, &me)
		if me.Owner != want {
			t.Errorf("policy %v: owner %q, want %q (teams %+v)", policy, me.Owner, want, me.Teams)
		}
	}
	dri := func(*http.Request) AuthState { return AuthState{SignedIn: true, User: "carol", Email: "carol@x.io"} }
	var me MeAnswer
	getJSON(t, mapServer(t, Options{Fleet: fleetOf(teamsQuery(t)), Auth: &Auth{State: dri}})+"/api/me", http.StatusOK, &me)
	if me.Owner != "a" {
		t.Errorf("only a contract names a team: owner %q, want a", me.Owner)
	}
	if got := ownerDefault(nil, []string{"a", "b"}); got != "" {
		t.Errorf("two unverified teams: owner %q, want none", got)
	}
}

// TestMeOwnerPolicyLimitations: an owner policy that is not read, cannot be
// read or cannot be matched without an ID token is a limitation, never a team.
func TestMeOwnerPolicyLimitations(t *testing.T) {
	noToken := func(*http.Request) AuthState { return AuthState{SignedIn: true, User: "carol"} }
	for _, c := range []struct {
		name   string
		state  func(*http.Request) AuthState
		policy func(context.Context) (*delivery.OwnerPolicy, string)
		want   string
	}{
		{"none", carol, nil, "reads no owner policy"},
		{"unreadable", carol, func(context.Context) (*delivery.OwnerPolicy, string) { return nil, "gone" }, "could not be read: gone"},
		{"no token", noToken, growthPolicy, "no ID token issuer and subject"},
	} {
		base := mapServer(t, Options{Fleet: fleetOf(teamsQuery(t)), Auth: &Auth{State: c.state}, OwnerPolicy: c.policy})
		var me MeAnswer
		getJSON(t, base+"/api/me", http.StatusOK, &me)
		if len(me.Limitations) != 1 || me.Limitations[0].Code != LimitationOwnerPolicyUnread || !strings.Contains(me.Limitations[0].Message, c.want) || teamKeys(me)["team:growth"] != nil {
			t.Errorf("%s: %+v", c.name, me)
		}
	}
}

// TestMeUnsignedHasNoTeams: with nobody signed in (the demo, a local host
// with no session) there is no identity and no team, and the answer says so.
func TestMeUnsignedHasNoTeams(t *testing.T) {
	base := mapServer(t, Options{Fleet: fleetOf(teamsQuery(t))})
	var me MeAnswer
	getJSON(t, base+"/api/me", http.StatusOK, &me)
	if me.SignedIn || len(me.Teams) != 0 || me.Identity != (MeIdentity{}) || len(me.Limitations) != 1 || me.Limitations[0].Code != fleet.LimitationScopeUnresolved {
		t.Errorf("me = %+v", me)
	}
	getJSON(t, mapServer(t, Options{Fleet: func(context.Context) (*fleet.Query, error) { return nil, context.Canceled }})+"/api/me", http.StatusServiceUnavailable, nil)
}

func attentionServices(t *testing.T, base, query string) (map[string]bool, *ProductAttentionList) {
	t.Helper()
	var l ProductAttentionList
	getJSON(t, base+"/api/fleet/attention?"+query, http.StatusOK, &l)
	out := map[string]bool{}
	for _, it := range l.Items {
		out[it.Service] = true
	}
	return out, &l
}

// TestMeManualChoiceNotIdentity: teams the reader chooses narrow a read and
// are echoed as chosen, but /api/me never reports them as membership.
func TestMeManualChoiceNotIdentity(t *testing.T) {
	base := mapServer(t, Options{Fleet: fleetOf(teamsQuery(t))})
	got, l := attentionServices(t, base, "scope=teams&teams=team:team-b")
	if len(got) != 1 || !got["lib"] || l.Meta.Scope == nil || !l.Meta.Scope.Chosen || l.Meta.Scope.OwnerKeys[0] != "team:team-b" {
		t.Errorf("chosen teams: %v, scope %+v", got, l.Meta.Scope)
	}
	var me MeAnswer
	getJSON(t, base+"/api/me", http.StatusOK, &me)
	if len(me.Teams) != 0 {
		t.Errorf("a chosen team became membership: %+v", me.Teams)
	}
}

// TestScopeTeamsNarrowsAttention: scope=teams keeps the items of the
// signed-in person's teams, me the items of the services naming them, and
// fleet everything, each echoed in meta.scope.
func TestScopeTeamsNarrowsAttention(t *testing.T) {
	base := mapServer(t, Options{Fleet: fleetOf(teamsQuery(t)), Auth: &Auth{State: carol}})
	all, _ := attentionServices(t, base, "")
	teams, tl := attentionServices(t, base, "scope=teams")
	me, ml := attentionServices(t, base, "scope=me")
	fl, fll := attentionServices(t, base, "scope=fleet")
	if len(all) != 2 || len(teams) != 2 || tl.Meta.Scope.Scope != fleet.ScopeTeams || tl.Meta.Scope.Chosen {
		t.Errorf("teams (team-a by DRI, team-b by group): %v of %v, %+v", teams, all, tl.Meta.Scope)
	}
	if len(me) != 1 || !me["app"] || ml.Meta.Scope.Scope != fleet.ScopeMe {
		t.Errorf("me: %v, %+v", me, ml.Meta.Scope)
	}
	if len(fl) != 2 || fll.Meta.Scope.Scope != fleet.ScopeFleet || len(fll.Meta.Limitations) != 0 {
		t.Errorf("fleet: %v, %+v", fl, fll.Meta)
	}
}

func scopeLimited(m fleet.ProductMeta) bool {
	return m.Scope != nil && m.Scope.Scope == fleet.ScopeFleet && len(m.Limitations) > 0 && m.Limitations[len(m.Limitations)-1].Code == fleet.LimitationScopeUnresolved
}

// TestScopeUnresolvableFallsBackWithLimitation: me or teams with nobody
// identified, and a scope over kinds it cannot narrow, answer the whole
// fleet with a limitation, never an empty list; malformed teams are refused.
func TestScopeUnresolvableFallsBackWithLimitation(t *testing.T) {
	base := mapServer(t, Options{Fleet: fleetOf(teamsQuery(t))})
	for _, s := range []string{"scope=me", "scope=teams"} {
		got, l := attentionServices(t, base, s)
		if len(got) != 2 || !scopeLimited(l.Meta) {
			t.Errorf("%s: %v, %+v", s, got, l.Meta)
		}
	}
	var src ProductEntityList
	getJSON(t, base+"/api/fleet/entities?kinds=source&viewScope=teams&teams=team:team-a", http.StatusOK, &src)
	if src.Total != 1 || !scopeLimited(src.Meta) {
		t.Errorf("sources: %d, %+v", src.Total, src.Meta)
	}
	getJSON(t, base+"/api/fleet/attention?scope=teams&teams=team-a", http.StatusBadRequest, nil)
	getJSON(t, base+"/api/fleet/attention?scope=teams&teams="+strings.Repeat("team:a,", 200)+"team:a", http.StatusBadRequest, nil)
	getJSON(t, base+"/api/fleet/entities?viewScope=teams&teams=x", http.StatusBadRequest, nil)
	getJSON(t, base+"/api/fleet/map?scope=teams&teams=x", http.StatusBadRequest, nil)
	getJSON(t, base+"/api/fleet/map/nodes?group=x&scope=teams&teams=x", http.StatusBadRequest, nil)
}

// TestScopeNarrowsEntitiesAndMap: the entity list, the map and its pages
// draw only the chosen team's services.
func TestScopeNarrowsEntitiesAndMap(t *testing.T) {
	base := mapServer(t, Options{Fleet: fleetOf(teamsQuery(t))})
	var l ProductEntityList
	getJSON(t, base+"/api/fleet/entities?kinds=service&viewScope=teams&teams=team:team-a", http.StatusOK, &l)
	if l.Total != 1 || l.Entities[0].Label != "app" || l.Meta.Scope == nil {
		t.Errorf("entities: %+v", l)
	}
	var m fleet.FleetMap
	getJSON(t, base+"/api/fleet/map?scope=teams&teams=team:team-a", http.StatusOK, &m)
	if m.Totals.Services != 1 || m.Meta.Scope == nil || len(m.Groups) == 0 {
		t.Fatalf("map: %+v", m)
	}
	var p fleet.MapNodes
	getJSON(t, base+"/api/fleet/map/nodes?scope=teams&teams=team:team-a&group="+url.QueryEscape(m.Groups[0].Key), http.StatusOK, &p)
	if len(p.Nodes) != 1 || p.Nodes[0].Name != "app" || p.Meta.Scope == nil {
		t.Errorf("nodes: %+v", p)
	}
	var unscoped fleet.FleetMap
	getJSON(t, base+"/api/fleet/map", http.StatusOK, &unscoped)
	if unscoped.Meta.Scope != nil || unscoped.Totals.Services != 2 {
		t.Errorf("an unscoped map: %+v", unscoped.Meta.Scope)
	}
}
