package dashboard

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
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
// narrow "me" to, nil when nobody is identified.
func (s *Server) whoIsLooking(ctx context.Context, q *fleet.Query) (*MeAnswer, *fleet.Person) {
	st := s.authState(ctx)
	me := &MeAnswer{Identity: MeIdentity{Login: st.User, Email: st.Email, Subject: st.Subject, Issuer: st.Issuer}, SignedIn: st.SignedIn, Teams: []MeTeam{}}
	if !st.SignedIn || st.User == "" && st.Email == "" {
		me.Limitations = []fleet.Limitation{{Code: fleet.LimitationScopeUnresolved,
			Message: "Nobody is signed in, so no team is yours. Teams you choose stay in this browser and are never sent as your identity"}}
		return me, nil
	}
	p := &fleet.Person{Login: st.User, Email: st.Email}
	why := map[string][]string{}
	for _, m := range q.Memberships(*p, st.Groups) {
		why[m.OwnerKey] = m.Why
	}
	teams, lim := s.ownerPolicyTeams(ctx, st)
	for _, t := range teams {
		k := contract.OwnerKey{Kind: contract.OwnerKindTeam, Value: t}.String()
		why[k] = append(why[k], fleet.WhyOwnerPolicy)
	}
	if lim != nil {
		me.Limitations = append(me.Limitations, *lim)
	}
	asOf := q.ProductMeta().AsOf
	for _, k := range slices.Sorted(maps.Keys(why)) {
		slices.Sort(why[k])
		prov := "inferred"
		if slices.ContainsFunc(why[k], func(w string) bool { return w != fleet.WhySessionGroup }) {
			prov = "declared"
		}
		ownerKey, _ := contract.ParseOwnerKey(k) // every key here is a canonical owner key
		me.Teams = append(me.Teams, MeTeam{OwnerKey: k, Label: ownerKey.Value, Why: why[k], Provenance: prov, AsOf: asOf})
	}
	return me, p
}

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
