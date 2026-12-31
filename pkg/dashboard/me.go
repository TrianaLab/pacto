package dashboard

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// LimitationOwnerPolicyUnread: the owner policy, which names the signers
// that count as each team's members, was not read, so no team comes from it.
const LimitationOwnerPolicyUnread = "OWNER_POLICY_UNREAD"

// MeIdentity is who is looking, as the identity layer names them.
type MeIdentity struct {
	Login   string `json:"login,omitempty" doc:"The username the API server names the person by"`
	Email   string `json:"email,omitempty" doc:"The email claim of the person's ID token"`
	Subject string `json:"subject,omitempty" doc:"The sub claim of the person's ID token"`
	Issuer  string `json:"issuer,omitempty" doc:"The iss claim of the person's ID token"`
}

// MeTeam is one team the person belongs to and every reason why.
type MeTeam struct {
	OwnerKey   string    `json:"ownerKey" doc:"The canonical owner key, team:NAME or dri:NAME"`
	Label      string    `json:"label"`
	Why        []string  `json:"why" enum:"contract-dri,contract-contact,owner-policy,session-group" doc:"contract-dri: a contract the team owns names the person as DRI; contract-contact: as an email contact; owner-policy: an owner-policy signer rule of the team matches the person; session-group: one of the person's groups is named like the team"`
	Provenance string    `json:"provenance" enum:"declared,inferred" doc:"declared when a contract or the owner policy says so; inferred when only a group named like the team does"`
	AsOf       time.Time `json:"asOf"`
}

// MeAnswer is who is looking and which teams are theirs.
type MeAnswer struct {
	Identity    MeIdentity         `json:"identity"`
	SignedIn    bool               `json:"signedIn"`
	Teams       []MeTeam           `json:"teams" doc:"Derived from contracts, the owner policy and session groups only; a team the reader chooses in the browser is never one"`
	Owner       string             `json:"owner" doc:"The team what you make is owned by until you pick another, the one owner default every form starts on: your one team a session group or the owner policy verifies, else your one team when you are on exactly one; empty when you are on none, or on several and no single verified team decides, so you choose"`
	Limitations []fleet.Limitation `json:"limitations,omitempty"`
}

type meOutput struct{ Body *MeAnswer }

func (s *Server) registerMeOperations(api huma.API) {
	if s.opts.Fleet == nil {
		return
	}
	huma.Register(api, huma.Operation{
		OperationID: "me", Method: http.MethodGet, Path: "/api/me", Tags: []string{"Auth"},
		Summary:     "Who is looking and their teams",
		Description: "The signed-in person and the teams they belong to, each with why: a contract names them DRI or email contact, an owner-policy signer rule matches them, or a session group is named like the team. With nobody signed in there are no teams.",
	}, s.me)
}

func (s *Server) me(ctx context.Context, _ *struct{}) (*meOutput, error) {
	q, err := s.fleetQuery(ctx)
	if err != nil {
		return nil, err
	}
	me, _ := s.whoIsLooking(ctx, q)
	return &meOutput{Body: me}, nil
}

// whoIsLooking is the caller and their teams over q, and the person to
// narrow "me" to, nil when nobody is identified: the one person.self record
// (personSelf) every permission (factCaller) and the client read too.
func (s *Server) whoIsLooking(ctx context.Context, q *fleet.Query) (*MeAnswer, *fleet.Person) {
	me := s.personSelf(ctx, q)
	return me.answer, me.person
}

// self is who is looking, once (RC38): the identity, the teams with why (/api/me), the caller every permission is
// decided for (facts.Caller: its teams are the answer's teams with a verified why) and the person "me" narrows to.
type self struct {
	answer *MeAnswer
	caller *facts.Caller // nil while nobody is signed in on a shared dashboard
	person *fleet.Person
}

// personSelf is the one identity resolver (RC38). A team is named in one form, facts.TeamName's (team-commerce,
// commerce-team and commerce are team commerce), whichever source names it: a contract naming the person DRI or
// contact, an owner-policy signer rule, or a session group that names no role (pacto-*, anything with a colon).
// q may be nil: the fleet is not read here, so only the owner policy and the groups name teams.
func (s *Server) personSelf(ctx context.Context, q *fleet.Query) self {
	a := s.authSummary(ctx)
	st := a.State
	me := &MeAnswer{Identity: MeIdentity{Login: st.User, Email: st.Email, Subject: st.Subject, Issuer: st.Issuer}, SignedIn: st.SignedIn, Teams: []MeTeam{}}
	out := self{answer: me}
	if a.Mode != "shared" || st.SignedIn {
		out.caller = &facts.Caller{Mode: a.Mode, User: st.User, Agent: s.agentCaller(ctx, st)}
	}
	if !st.SignedIn || st.User == "" && st.Email == "" {
		me.Limitations = []fleet.Limitation{{Code: fleet.LimitationScopeUnresolved,
			Message: "Nobody is signed in, so no team is yours. Teams you choose stay in this browser and are never sent as your identity"}}
		return out
	}
	out.person = &fleet.Person{Login: st.User, Email: st.Email}
	why, lim := s.ownerWhy(ctx, q, st, *out.person)
	if lim != nil {
		me.Limitations = append(me.Limitations, *lim)
	}
	var asOf time.Time
	var verifiedTeams, allTeams []string // the labels of the person's verified teams and of all their teams
	if q != nil {
		asOf = q.AsOf()
	}
	for _, k := range slices.Sorted(maps.Keys(why)) {
		slices.Sort(why[k])
		t, isTeam := meTeamOf(k, why[k], asOf)
		// Only verified membership decides a permission: a session group or an owner-policy signer rule. A
		// contract naming the person DRI or contact is unverified metadata its author writes, so it labels the
		// team on /api/me and scopes views, never grants its change rights (sec-c SEC-C3-AGENT-03).
		verified := slices.ContainsFunc(why[k], verifiedWhy)
		if isTeam && out.caller != nil && verified {
			out.caller.Teams = append(out.caller.Teams, k)
		}
		if isTeam {
			allTeams = append(allTeams, t.Label)
			if verified {
				verifiedTeams = append(verifiedTeams, t.Label)
			}
		}
		me.Teams = append(me.Teams, t)
	}
	ownsFirst(me.Teams, q)
	me.Owner = ownerDefault(verifiedTeams, allTeams)
	return out
}

// ownsFirst orders teams so the ones that own a service in q come first,
// each group in the order it had: the first team is the one every page
// calls "your team" (Home's scope, its headline and the To do badge read
// it), so a person on several teams is never shown a team that owns
// nothing while another of theirs owns the fleet's services. q nil keeps
// the order.
func ownsFirst(teams []MeTeam, q *fleet.Query) {
	if q == nil || len(teams) < 2 {
		return
	}
	owning := owningTeams(q.Snapshot())
	owns := func(t MeTeam) bool { n, ok := contract.TeamOfKey(t.OwnerKey); return ok && owning[n] }
	slices.SortStableFunc(teams, func(a, b MeTeam) int {
		switch oa, ob := owns(a), owns(b); {
		case oa && !ob:
			return -1
		case ob && !oa:
			return 1
		}
		return 0
	})
}

// ownerDefault is the one owner default (MeAnswer.Owner): the single
// verified team, else the single team; "" when neither is single, so the
// person chooses and no team is picked for them.
func ownerDefault(verified, all []string) string {
	switch {
	case len(verified) == 1:
		return verified[0]
	case len(verified) == 0 && len(all) == 1:
		return all[0]
	}
	return ""
}

// ownerWhy is why the signed-in person is each owner key's, by owner key: the
// contracts naming them (q may be nil), the owner policy's signer rules and
// the session groups naming a team, with the limitation saying why the owner
// policy named none.
func (s *Server) ownerWhy(ctx context.Context, q *fleet.Query, st AuthState, person fleet.Person) (map[string][]string, *fleet.Limitation) {
	w := ownerReasons{why: map[string][]string{}, keyOf: map[string]string{}}
	groups := map[string]bool{}
	for _, g := range st.Groups {
		if t, ok := contract.TeamOfGroup(g); ok {
			groups[t] = true
		}
	}
	if q != nil {
		for _, m := range q.Memberships(person, func(team string) bool { return groups[contract.TeamName(team)] }) {
			for _, why := range m.Why {
				w.add(m.OwnerKey, why)
			}
		}
	}
	teams, lim := s.ownerPolicyTeams(ctx, st)
	for _, t := range teams {
		w.add(contract.OwnerKey{Kind: contract.OwnerKindTeam, Value: t}.String(), fleet.WhyOwnerPolicy)
	}
	for _, g := range slices.Sorted(maps.Keys(groups)) {
		w.add(contract.OwnerKey{Kind: contract.OwnerKindTeam, Value: g}.String(), fleet.WhySessionGroup)
	}
	return w.why, lim
}

// ownerReasons is why per owner key; a team is keyed by its fleet owner key
// when a contract names it, else team:<TeamName>.
type ownerReasons struct {
	why   map[string][]string
	keyOf map[string]string // team name to the owner key it is first named by
}

// add records w as a reason the person is k's, once, under the key k's team
// was first named by.
func (o ownerReasons) add(k, w string) {
	if n, ok := contract.TeamOfKey(k); ok {
		if have, seen := o.keyOf[n]; seen {
			k = have
		} else {
			o.keyOf[n] = k
		}
	}
	if !slices.Contains(o.why[k], w) {
		o.why[k] = append(o.why[k], w)
	}
}

// meTeamOf is owner key k as the person's team, with its sorted reasons: declared when anything beyond a session
// group names it, and whether k names a team.
func meTeamOf(k string, why []string, asOf time.Time) (MeTeam, bool) {
	prov := "inferred"
	if slices.ContainsFunc(why, func(w string) bool { return w != fleet.WhySessionGroup }) {
		prov = "declared"
	}
	ownerKey, _ := contract.ParseOwnerKey(k) // every key here is a canonical owner key
	label, isTeam := ownerKey.Value, ownerKey.Kind == contract.OwnerKindTeam
	if isTeam {
		label = contract.TeamName(label)
	}
	return MeTeam{OwnerKey: k, Label: label, Why: why, Provenance: prov, AsOf: asOf}, isTeam
}

// verifiedWhy is whether w is a membership reason a permission reads: one the identity provider or the owner policy
// verified, never one a contract declares.
func verifiedWhy(w string) bool { return w == fleet.WhySessionGroup || w == fleet.WhyOwnerPolicy }

// ownerPolicyTeams are the teams whose owner-policy signer rules match the
// caller's ID token, or the limitation saying why none could be read.
func (s *Server) ownerPolicyTeams(ctx context.Context, st AuthState) ([]string, *fleet.Limitation) {
	policy, lim := s.ownerPolicy(ctx)
	switch {
	case lim != nil:
		return nil, lim
	case st.Issuer == "" || st.Subject == "":
		return nil, &fleet.Limitation{Code: LimitationOwnerPolicyUnread, Message: "Your session carries no ID token issuer and subject, so the owner policy's signer rules were not checked"}
	}
	return policy.TeamsOf(delivery.PublisherIdentity{Issuer: st.Issuer, Subject: st.Subject}), nil
}

// ownerPolicy is the installation's owner policy, read for this request,
// or the limitation saying why there is none.
func (s *Server) ownerPolicy(ctx context.Context) (*delivery.OwnerPolicy, *fleet.Limitation) {
	if s.opts.OwnerPolicy == nil {
		return nil, &fleet.Limitation{Code: LimitationOwnerPolicyUnread, Message: "This dashboard reads no owner policy, so no team comes from one"}
	}
	policy, why := s.opts.OwnerPolicy(ctx)
	if policy == nil {
		return nil, &fleet.Limitation{Code: LimitationOwnerPolicyUnread, Message: "The owner policy could not be read: " + why}
	}
	return policy, nil
}

// maxScopeTeams bounds the owner keys a teams parameter names.
const maxScopeTeams = 200

// ownableKinds are the entity kinds a scope narrows.
var ownableKinds = []string{string(fleet.KindService), string(fleet.KindRevision), string(fleet.KindTarget), string(fleet.KindOwner), string(fleet.KindDomain), string(fleet.KindRepository)}

// scopeOf resolves a read's scope and teams parameters over q: the
// audience to narrow to (nil for the fleet), the scope the answer covers
// and, when the scope asked cannot be resolved, the limitation saying why
// the answer covers the fleet. An empty scope is no scope at all.
func (s *Server) scopeOf(ctx context.Context, q *fleet.Query, scope, teams string) (*fleet.Audience, *fleet.ViewScope, *fleet.Limitation, error) {
	switch scope {
	case "", fleet.ScopeFleet:
		return nil, scopeEcho(scope), nil, nil
	case fleet.ScopeTeams:
		if teams != "" {
			keys := strings.Split(teams, ",")
			if len(keys) > maxScopeTeams {
				return nil, nil, nil, huma.Error400BadRequest("teams: more than 200 owner keys")
			}
			for _, k := range keys {
				if _, err := contract.ParseOwnerKey(k); err != nil {
					return nil, nil, nil, huma.Error400BadRequest("teams: " + err.Error())
				}
			}
			return &fleet.Audience{OwnerKeys: keys}, &fleet.ViewScope{Scope: fleet.ScopeTeams, OwnerKeys: keys, Chosen: true}, nil, nil
		}
	}
	me, p := s.whoIsLooking(ctx, q)
	keys := make([]string, len(me.Teams))
	for i, t := range me.Teams {
		keys[i] = t.OwnerKey
	}
	switch {
	case scope == fleet.ScopeMe && p != nil:
		return &fleet.Audience{Person: p, OwnerKeys: keys}, &fleet.ViewScope{Scope: fleet.ScopeMe, OwnerKeys: keys}, nil, nil
	case scope == fleet.ScopeTeams && len(keys) > 0:
		return &fleet.Audience{OwnerKeys: keys}, &fleet.ViewScope{Scope: fleet.ScopeTeams, OwnerKeys: keys}, nil, nil
	}
	return nil, scopeEcho(fleet.ScopeFleet), &fleet.Limitation{Code: fleet.LimitationScopeUnresolved,
		Message: "Who is looking, or which teams are theirs, could not be told, so this answer covers the whole fleet. Choose your teams, or sign in"}, nil
}

// scopeEcho is the scope an answer echoes: none when none was asked.
func scopeEcho(scope string) *fleet.ViewScope {
	if scope == "" {
		return nil
	}
	return &fleet.ViewScope{Scope: scope}
}

// scoped records the scope an answer covers in its meta and appends the
// limitation, if any, without touching a shared backing array.
func scoped(m *fleet.ProductMeta, vs *fleet.ViewScope, lim *fleet.Limitation) {
	m.Scope = vs
	if lim != nil {
		m.Limitations = append(slices.Clip(m.Limitations), *lim)
	}
}

// fleetQueryIf is the viewer's fleet query when this dashboard serves a fleet, nil when it serves none or it cannot be
// read: a caller outside a fleet read (a draft's permission) still names the teams the policy and groups give.
func (s *Server) fleetQueryIf(ctx context.Context) (*fleet.Query, error) {
	if s.opts.Fleet == nil {
		return nil, nil
	}
	return s.fleetQuery(ctx)
}

// owningTeamsMemo holds owningTeams for the one snapshot the dashboard
// serves now: every request reads who is looking, and a fleet of thousands
// of services is walked once per published snapshot, never per request.
var owningTeamsMemo struct {
	sync.Mutex
	snap *fleet.FleetSnapshot
	set  map[string]bool
}

// owningTeams is the set of teams that own a service in snap, in
// TeamName's one form (contract.SameOwnerKey's rule).
func owningTeams(snap *fleet.FleetSnapshot) map[string]bool {
	m := &owningTeamsMemo
	m.Lock()
	defer m.Unlock()
	if m.snap != snap || m.set == nil {
		m.snap, m.set = snap, map[string]bool{}
		for _, svc := range snap.Services {
			if t, ok := contract.TeamOfKey(svc.Owner.KeyString()); ok {
				m.set[t] = true
			}
		}
	}
	return m.set
}
