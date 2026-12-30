package fleet

import (
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// The scopes a list, attention or map answer narrows to: the services of
// the person looking, of their teams, or the whole fleet.
const (
	ScopeMe    = "me"
	ScopeTeams = "teams"
	ScopeFleet = "fleet"
)

// LimitationScopeUnresolved: the answer was asked for me or my teams, but
// who is looking, or which teams are theirs, could not be told, so it covers
// the whole fleet.
const LimitationScopeUnresolved = "SCOPE_UNRESOLVED"

// Person is who is looking, as the identity layer names them.
type Person struct {
	Login string
	Email string
}

// Audience narrows an answer to some services: those whose current owner
// names Person as DRI or email contact when Person is set, else those any
// of OwnerKeys claims. OwnerKeys also keeps the owner entities. Nil keeps
// everything.
type Audience struct {
	OwnerKeys []string
	Person    *Person
}

// ViewScope says which scope an answer covers and, for teams, which owners.
type ViewScope struct {
	Scope     string   `json:"scope" enum:"me,teams,fleet" doc:"The scope the answer covers: me, my teams or the whole fleet"`
	OwnerKeys []string `json:"ownerKeys,omitempty" doc:"The canonical owner keys the answer is narrowed to"`
	Chosen    bool     `json:"chosen,omitempty" doc:"The teams were chosen by the reader, not derived from who is signed in"`
}

// Membership is one team a person belongs to by what the contracts declare.
type Membership struct {
	OwnerKey string
	// Why is contract-dri, contract-contact or session-group.
	Why []string
}

// The reasons a person belongs to a team.
const (
	WhyContractDRI     = "contract-dri"
	WhyContractContact = "contract-contact"
	WhyOwnerPolicy     = "owner-policy"
	WhySessionGroup    = "session-group"
)

// names reports why o names p: as its DRI, as an email contact, or "".
func (p Person) names(o contract.Owner) string {
	switch {
	case o.DRI != "" && (strings.EqualFold(o.DRI, p.Login) || strings.EqualFold(o.DRI, p.Email)):
		return WhyContractDRI
	case p.Email != "" && slices.ContainsFunc(o.Contacts, func(c contract.OwnerContact) bool {
		return c.Type == "email" && strings.EqualFold(c.Value, p.Email)
	}):
		return WhyContractContact
	}
	return ""
}

// inAudience reports whether s is one of a's services.
func (q *Query) inAudience(a *Audience, s *ServiceRecord) bool {
	if a.Person != nil {
		return q.ownerClaims(s, func(o contract.Owner) bool { return a.Person.names(o) != "" })
	}
	return slices.ContainsFunc(a.OwnerKeys, func(k string) bool { return k != "" && q.matchOwnerKey(s, k) })
}

// serviceSet is a set of services; nil holds every service.
type serviceSet map[ServiceKey]bool

func (s serviceSet) has(k ServiceKey) bool { return s == nil || s[k] }

// audienceServices are a's visible services, asked once per audience and
// query (never once per read: a team's every page asked every service's
// owners again, R16-12) and only read; nil, every service, for no audience.
func (q *Query) audienceServices(a *Audience) serviceSet {
	if a == nil {
		return nil
	}
	return q.Memo("fleet.audienceServices"+audienceKey(a), func() any {
		out := serviceSet{}
		for k, s := range q.snap.Services {
			if q.inAudience(a, s) {
				out[k] = true
			}
		}
		return out
	}).(serviceSet)
}

// AudienceHas reports whether a service is one of a's visible services;
// for a nil a it keeps every key, so a caller checks visibility apart.
func (q *Query) AudienceHas(a *Audience) func(ServiceKey) bool { return q.audienceServices(a).has }

// Memberships are the teams p belongs to by the visible contracts (the
// current owner names them DRI or email contact) and by groups equal to a
// visible team's name, ordered by owner key. An owner with no team or DRI
// names no team. inGroup says whether one of the person's session groups
// names a team (nil: none does); the caller decides how a group names it.
func (q *Query) Memberships(p Person, inGroup func(team string) bool) []Membership {
	why := map[string][]string{}
	add := func(key, w string) {
		if key != "" && !slices.Contains(why[key], w) {
			why[key] = append(why[key], w)
		}
	}
	idx := q.buildOwnerIndex
	if q.ownerIdx != nil {
		idx = q.ownerIdx
	}
	x := idx()
	for _, n := range []string{p.Login, p.Email} {
		if n == "" {
			continue
		}
		for _, i := range x.byName[foldKey(n)] {
			if w := p.names(x.owners[i]); w != "" {
				add(x.keys[i], w)
			}
		}
	}
	if inGroup != nil {
		for team, is := range x.byTeam {
			if inGroup(team) {
				for _, i := range is {
					add(x.keys[i], WhySessionGroup)
				}
			}
		}
	}
	out := make([]Membership, 0, len(why))
	for _, k := range slices.Sorted(maps.Keys(why)) {
		slices.Sort(why[k])
		out = append(out, Membership{OwnerKey: k, Why: why[k]})
	}
	return out
}

// ownerIndex is the current owners (buildCurrentOwners) indexed once per
// query: each owner's key, the owners a DRI or email contact names by its
// case fold (foldKey, what Person.names compares by), and the owners of
// each team. A request's Memberships looks up who is looking and asks each
// team once, never every owner again (every facts read resolves its caller).
type ownerIndex struct {
	owners []contract.Owner
	keys   []string
	byName map[string][]int
	byTeam map[string][]int
}

func (q *Query) buildOwnerIndex() ownerIndex { return indexOwners(q.buildCurrentOwners()) }

func indexOwners(owners []contract.Owner) ownerIndex {
	x := ownerIndex{owners: owners, byName: map[string][]int{}, byTeam: map[string][]int{}}
	for i, o := range x.owners {
		x.keys = append(x.keys, o.KeyString())
		if o.DRI != "" {
			x.byName[foldKey(o.DRI)] = append(x.byName[foldKey(o.DRI)], i)
		}
		for _, c := range o.Contacts {
			if c.Type == "email" {
				x.byName[foldKey(c.Value)] = append(x.byName[foldKey(c.Value)], i)
			}
		}
		if o.Team != "" {
			x.byTeam[o.Team] = append(x.byTeam[o.Team], i)
		}
	}
	return x
}

// foldKey is s with every rune replaced by the least rune of its case
// folding orbit (unicode.SimpleFold): two strings strings.EqualFold holds
// equal have one foldKey, so an index keyed by it finds every name
// Person.names would match.
func foldKey(s string) string {
	var b strings.Builder
	for _, r := range s {
		m := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			m = min(m, f)
		}
		b.WriteRune(m)
	}
	return b.String()
}

// buildCurrentOwners is the owner of every current claim of every service,
// read once per query: a request's Memberships walks these, never every
// revision again.
func (q *Query) buildCurrentOwners() []contract.Owner {
	var out []contract.Owner
	for _, s := range q.snap.Services {
		revs, t := currentOwnerRevisions(q.snap, s)
		for _, r := range revs {
			o, _ := claimOwner(r, t)
			out = append(out, o)
		}
	}
	return out
}

// OwnerDeclaration is one owner a current claim of a service declares.
type OwnerDeclaration struct {
	Service ServiceKey
	Owner   contract.Owner
}

// OwnerDeclarations are the owners the visible services' current claims
// declare that ownerKey names (the claims ownerClaims reads), ordered by
// service key then claim age: what the contracts say about that owner's
// people and contact points.
func (q *Query) OwnerDeclarations(ownerKey string) []OwnerDeclaration {
	out := []OwnerDeclaration{}
	if ownerKey == "" {
		return out
	}
	idx := q.buildOwnerDeclarations
	if q.ownerDecls != nil {
		idx = q.ownerDecls
	}
	return append(out, idx()[contract.OwnerKeyIdentity(ownerKey)]...)
}

// buildOwnerDeclarations is every owner the current claims declare, by the
// identity of its key (contract.OwnerKeyIdentity, what Owner.IsKey compares
// by), in OwnerDeclarations' order: read once per query, so a team's page
// looks its owner up instead of walking every service's claims again.
func (q *Query) buildOwnerDeclarations() map[contract.OwnerKey][]OwnerDeclaration {
	out := map[contract.OwnerKey][]OwnerDeclaration{}
	for _, k := range slices.Sorted(maps.Keys(q.snap.Services)) {
		revs, t := currentOwnerRevisions(q.snap, q.snap.Services[k])
		for _, r := range revs {
			if o, _ := claimOwner(r, t); o.KeyString() != "" {
				id := contract.OwnerKeyIdentity(o.KeyString())
				out[id] = append(out[id], OwnerDeclaration{Service: k, Owner: o})
			}
		}
	}
	return out
}
