package dashboard

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard/productview"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/prereq"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// The sources that name a person as a member of a team.
const (
	memberContractDRI     = fleet.WhyContractDRI
	memberContractContact = fleet.WhyContractContact
	memberOwnerPolicy     = fleet.WhyOwnerPolicy
	memberRecord          = "record"
)

// TeamMember is one person the sources name as a member of a team.
type TeamMember struct {
	Identity   string    `json:"identity" doc:"The login, email or OIDC subject the sources name the person by"`
	Email      string    `json:"email,omitempty" doc:"Set when the identity is an email address"`
	Subject    string    `json:"subject,omitempty" doc:"The OIDC subject an owner-policy signer rule of the team pins"`
	Issuer     string    `json:"issuer,omitempty" doc:"The OIDC issuer of that rule"`
	Role       string    `json:"role" enum:"dri,member" doc:"dri: a contract the team owns names the person as its DRI; member: any other source names them"`
	Provenance string    `json:"provenance" enum:"declared,observed" doc:"declared: a contract or the owner policy names the person; observed: only a signed delivery record of the team's services does (a member from a record)"`
	Sources    []string  `json:"sources" enum:"contract-dri,contract-contact,owner-policy,record" doc:"Every source that names the person: a contract's DRI or email contact, an owner-policy signer rule of the team that pins one subject, or a signed delivery record of the team's services in which the person made or decided on a change"`
	AsOf       time.Time `json:"asOf" doc:"When the freshest source naming the person was read"`
}

// TeamPending is one held change waiting on the team: a reference only.
type TeamPending struct {
	Namespace string            `json:"namespace"`
	Name      string            `json:"name" doc:"The Operation's name"`
	Stage     string            `json:"stage"`
	Type      string            `json:"type" doc:"The Operation's type: a promote asks to confirm a placement"`
	Decision  delivery.Decision `json:"decision,omitempty" doc:"The decision asked for: approve, or accept-unknown"`
}

// TeamHidden counts what the team holds that you may not see.
type TeamHidden struct {
	Services int `json:"services" doc:"Services of the team you may not see: counted, never named"`
	Members  int `json:"members" doc:"People only those services' contracts name: counted, never named"`
}

// TeamAnswer is a team composed from the contracts, the owner policy and
// the signed delivery records you may read.
type TeamAnswer struct {
	Meta      fleet.ProductMeta         `json:"meta"`
	Owner     productview.ProductRef    `json:"owner"`
	Members   []TeamMember              `json:"members" doc:"DRIs first, then by identity. No member comes from anything but a contract, the owner policy or a signed record"`
	Contacts  []fleet.OwnerContactPoint `json:"contacts" doc:"The contact points the team's contracts declare, and only those"`
	Approvals []string                  `json:"approvals" doc:"What the owner policy lets signers do for the team, in words: who counts as its members and who may set the owner of any service"`
	Pending   []TeamPending             `json:"pending" doc:"Held changes on Stages you may read whose question names the team"`
	Hidden    TeamHidden                `json:"hidden"`
	Relations fleet.TeamRelations       `json:"relations" doc:"Who relies on the team and whom it relies on, over the services you may see"`
}

// PersonTeam is one team a person belongs to and why.
type PersonTeam struct {
	OwnerKey   string   `json:"ownerKey"`
	Label      string   `json:"label"`
	Role       string   `json:"role" enum:"dri,member" doc:"As on a team member"`
	Provenance string   `json:"provenance" enum:"declared,observed" doc:"As on a team member"`
	Sources    []string `json:"sources" enum:"contract-dri,contract-contact,owner-policy,record" doc:"As on a team member; record: the person made or decided on a change of a service the team owns"`
}

// PersonDecision is one change a person made or decided on, as a signed
// record says.
type PersonDecision struct {
	At      time.Time              `json:"at" doc:"When the change finished, else reached the Stage; for a decision, when the person signed in to decide"`
	Kind    string                 `json:"kind" doc:"The change the person made (promote, rollback, freeze...) or the decision they took on one (approve, reject, accept-unknown)"`
	Subject productview.ProductRef `json:"subject" doc:"The service of the Stage. One this dashboard's fleet does not hold has no href"`
	Stage   string                 `json:"stage" doc:"The Stage, namespace/name"`
	Record  string                 `json:"record" doc:"The id of the signed record"`
}

// PersonAnswer is a person's teams and a page of their recent decisions.
type PersonAnswer struct {
	Meta      fleet.ProductMeta `json:"meta"`
	Identity  string            `json:"identity"`
	Teams     []PersonTeam      `json:"teams" doc:"The teams a page draws, at most 7, in the order of every team the person belongs to"`
	TeamsMore int               `json:"teamsMore" doc:"The teams the person belongs to beyond teams"`
	Said      string            `json:"said" doc:"The teams in one sentence, the first three by name and the rest counted: what a page's header says"`
	Decisions []PersonDecision  `json:"decisions" doc:"Newest first"`
	Total     int               `json:"total" doc:"The decisions over every page"`
	Next      string            `json:"nextCursor,omitempty" doc:"Pass as cursor for the next page; absent on the last one"`
}

type fleetTeamInput struct {
	Owner string `query:"owner" required:"true" doc:"The canonical owner key, team:NAME or dri:NAME"`
}

type fleetTeamOutput struct{ Body *TeamAnswer }

type fleetPersonInput struct {
	ID       string `path:"id" doc:"The login, email or OIDC subject of the person"`
	Cursor   string `query:"cursor" doc:"The nextCursor of the previous page"`
	PageSize int    `query:"pageSize" minimum:"0" maximum:"200" doc:"Decisions per page (default 50)"`
}

type fleetPersonOutput struct{ Body *PersonAnswer }

func (s *Server) registerTeamOperations(api huma.API) {
	if s.opts.Fleet == nil {
		return
	}
	huma.Register(api, huma.Operation{
		OperationID: "fleet-team", Method: http.MethodGet, Path: "/api/fleet/team", Tags: []string{"Fleet"},
		Summary: "A team",
		Description: "The members of a team, each with the sources that name them (contract DRI and email contacts, owner-policy signer rules " +
			"and the signed delivery records of its services), the contact points its contracts declare, what the owner policy lets signers do " +
			"for it and the held changes that ask it. Delivery records and the owner policy are read with your identity.",
	}, s.fleetTeam)
	huma.Register(api, huma.Operation{
		OperationID: "fleet-person", Method: http.MethodGet, Path: "/api/fleet/people/{id}", Tags: []string{"Fleet"},
		Summary:     "A person",
		Description: "The teams a person belongs to, from the same sources as a team, and the changes they made or decided on in the signed delivery records you may read, newest first.",
	}, s.fleetPerson)
}

func (s *Server) fleetTeam(ctx context.Context, in *fleetTeamInput) (*fleetTeamOutput, error) {
	key, err := contract.ParseOwnerKey(in.Owner)
	if err != nil {
		return nil, huma.Error400BadRequest("owner: " + err.Error())
	}
	full, q, err := s.fleetQueries(ctx)
	if err != nil {
		return nil, err
	}
	owner := key.String()
	decls := q.OwnerDeclarations(owner)
	policy, plim := s.ownerPolicy(ctx)
	var rules []delivery.SignerRule
	if key.Kind == contract.OwnerKindTeam {
		rules = policy.RulesOf(key.Value)
	}
	if len(decls) == 0 && len(rules) == 0 {
		return nil, huma.Error404NotFound("no contract you may see and no owner-policy rule names " + owner)
	}
	now, asOf := s.now(), q.AsOf()
	ans := &TeamAnswer{Meta: q.ProductMeta(), Owner: productview.Ref(fleet.OwnerRef(owner)), Pending: []TeamPending{}}
	members := memberSet{}
	services := map[fleet.ServiceKey]bool{}
	for _, d := range decls {
		services[d.Service] = true
		members.contract(d.Owner, asOf)
	}
	ans.Contacts = declaredContacts(decls)
	members.policy(rules, now)
	ans.Approvals = policyWords(policy, key)
	if plim != nil {
		ans.Meta.Limitations = append(slices.Clip(ans.Meta.Limitations), *plim)
	}
	read, dlims := s.stageHistories(ctx, func(k fleet.ServiceKey) bool { return services[k] }, key.Kind == contract.OwnerKindTeam)
	ans.Meta.Limitations = append(slices.Clip(ans.Meta.Limitations), dlims...)
	for _, h := range read.histories {
		for _, a := range signedActs(h) {
			members.add(a.who, memberRecord, now)
		}
	}
	ans.Pending = pendingOn(read.ops, key)
	ans.Hidden = hiddenOfTeam(full, q, owner, services, members)
	ans.Relations = q.TeamRelations(owner)
	ans.Members = members.sorted()
	return &fleetTeamOutput{Body: ans}, nil
}

// hiddenOfTeam counts the team's services in full that the viewer's q
// does not show and the people only those services' contracts name.
func hiddenOfTeam(full, q *fleet.Query, owner string, visible map[fleet.ServiceKey]bool, seen memberSet) TeamHidden {
	var h TeamHidden
	if full == q {
		return h
	}
	unseen := memberSet{}
	hidden := map[fleet.ServiceKey]bool{}
	for _, d := range full.OwnerDeclarations(owner) {
		if !visible[d.Service] {
			hidden[d.Service] = true
			unseen.contract(d.Owner, time.Time{})
		}
	}
	for k := range unseen {
		if seen[k] == nil {
			h.Members++
		}
	}
	h.Services = len(hidden)
	return h
}

// memberSet is the people of a team by lowercase identity.
type memberSet map[string]*TeamMember

// add records that source names identity, as of asOf.
func (m memberSet) add(identity, source string, asOf time.Time) *TeamMember {
	identity = strings.TrimSpace(identity)
	if identity == "" {
		return nil
	}
	k := strings.ToLower(identity)
	t := m[k]
	if t == nil {
		t = &TeamMember{Identity: identity, Role: "member", Provenance: "observed", Sources: []string{}}
		if strings.Contains(identity, "@") {
			t.Email = identity
		}
		m[k] = t
	}
	if !slices.Contains(t.Sources, source) {
		t.Sources = append(t.Sources, source)
	}
	if source == memberContractDRI {
		t.Role = "dri"
	}
	if source != memberRecord {
		t.Provenance = "declared"
	}
	if asOf.After(t.AsOf) {
		t.AsOf = asOf
	}
	return t
}

// contract adds the DRI and the email contacts o declares. An email contact named after the team itself (payments@acme.com
// for team payments) is the team's mailbox, a contact point listed under Contacts, never a person on the team (R17-20, RC38).
func (m memberSet) contract(o contract.Owner, asOf time.Time) {
	m.add(o.DRI, memberContractDRI, asOf)
	for _, c := range o.Contacts {
		if local, _, _ := strings.Cut(c.Value, "@"); c.Type == "email" && !contract.SameTeam(local, o.Team) {
			m.add(c.Value, memberContractContact, asOf)
		}
	}
}

// policy adds the subject of every rule that pins exactly one.
func (m memberSet) policy(rules []delivery.SignerRule, asOf time.Time) {
	for _, r := range rules {
		if subject, ok := literalSubject(r.Subject); ok {
			t := m.add(subject, memberOwnerPolicy, asOf)
			t.Subject, t.Issuer = subject, r.Issuer
		}
	}
}

// sorted are the members, DRIs first, then by identity, sources sorted.
// One person named by a handle and by an email whose local part is that handle
// (james.wilson and james.wilson@acme.com) is one member: the handle is the
// identity, the email rides along and the sources join (R7-15, RC38).
func (m memberSet) sorted() []TeamMember {
	for k, t := range m {
		at := strings.IndexByte(k, '@')
		if at <= 0 {
			continue
		}
		h, ok := m[k[:at]]
		if !ok || h == t {
			continue
		}
		if h.Email == "" {
			h.Email = t.Email
		}
		for _, src := range t.Sources {
			if !slices.Contains(h.Sources, src) {
				h.Sources = append(h.Sources, src)
			}
		}
		if t.Role == "dri" {
			h.Role = "dri"
		}
		if t.Provenance == "declared" {
			h.Provenance = "declared"
		}
		if t.AsOf.After(h.AsOf) {
			h.AsOf = t.AsOf
		}
		delete(m, k)
	}
	out := make([]TeamMember, 0, len(m))
	for _, k := range slices.Sorted(maps.Keys(m)) {
		t := *m[k]
		slices.Sort(t.Sources)
		out = append(out, t)
	}
	slices.SortStableFunc(out, func(a, b TeamMember) int { return cmp.Compare(a.Role, b.Role) }) // "dri" < "member"
	return out
}

// literalSubject is the one subject a pinned pattern matches, when it
// matches a literal and nothing else.
func literalSubject(pattern string) (string, bool) {
	re, err := regexp.Compile(strings.TrimSuffix(strings.TrimPrefix(pattern, "^"), "$"))
	if err != nil || !strings.HasPrefix(pattern, "^") || !strings.HasSuffix(pattern, "$") {
		return "", false
	}
	lit, complete := re.LiteralPrefix()
	return lit, complete && lit != ""
}

// declaredContacts are the distinct contact points decls declare, in the
// order the first declaration lists them.
func declaredContacts(decls []fleet.OwnerDeclaration) []fleet.OwnerContactPoint {
	out := []fleet.OwnerContactPoint{}
	for _, d := range decls {
		for _, c := range d.Owner.ContactSet() {
			p := fleet.OwnerContactPoint{Type: c.Type, Value: c.Value, Purpose: c.Purpose}
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out
}

// policyWords say what the owner policy lets signers do for the team.
func policyWords(policy *delivery.OwnerPolicy, key contract.OwnerKey) []string {
	out := []string{}
	if policy == nil {
		return out
	}
	if key.Kind == contract.OwnerKindTeam {
		for _, r := range policy.RulesOf(key.Value) {
			out = append(out, fmt.Sprintf("%s count as members of %s, who may set the owner of its services", ruleWords(r), key.Value))
		}
	}
	for _, r := range policy.DefaultApprovers {
		out = append(out, ruleWords(r)+" may set the owner of any service")
	}
	return out
}

func ruleWords(r delivery.SignerRule) string {
	w := "Signers from " + r.Issuer + " whose subject matches " + r.Subject
	if r.Name != "" {
		w = r.Name + ": " + strings.ToLower(w[:1]) + w[1:]
	}
	return w
}

// pendingOn are the held changes of ops whose question names the team, the
// one waiting longest first.
func pendingOn(ops []delivery.OperationObject, key contract.OwnerKey) []TeamPending {
	type held struct {
		since string
		p     TeamPending
	}
	var hs []held
	for _, o := range ops {
		if it := inboxItem(o); it.Phase == delivery.PhaseHeld && slices.Contains(it.Owners, key.Value) {
			hs = append(hs, held{cmp.Or(o.Status.Times.Held, o.Status.Times.Admitted),
				TeamPending{Namespace: it.Namespace, Name: it.Name, Stage: it.Stage, Type: it.Type, Decision: it.Decision}})
		}
	}
	// ponytail: RFC 3339 times in UTC sort as text
	slices.SortStableFunc(hs, func(a, b held) int { return strings.Compare(a.since, b.since) })
	out := []TeamPending{}
	for _, h := range hs {
		out = append(out, h.p)
	}
	return out
}

// signedAct is one act a signed delivery record names: who made a change,
// or decided on one, what, when and the record.
type signedAct struct {
	who, kind, record string
	at                time.Time
}

// signedActs are the acts h's signed records name: the person who made
// each change (an actor classified as a person) and every decision. A
// line read from an Operation's status, which no record vouches for, names
// nobody; an act with no readable time is left out.
func signedActs(h *delivery.History) []signedAct {
	var out []signedAct
	if h == nil {
		return out
	}
	for _, e := range h.Entries {
		if at, ok := timeAtOrAfter(cmp.Or(e.Finished, e.Applied), time.Time{}); ok && e.Record != "" &&
			(e.ActorClass == delivery.ClassHuman || e.ActorClass == delivery.ClassBreakGlass) {
			out = append(out, signedAct{who: e.Actor, kind: path.Base(e.Type), record: e.Record, at: at})
		}
		for _, a := range e.Approvals {
			if at, ok := timeAtOrAfter(a.AuthTime, time.Time{}); ok && cmp.Or(a.Record, e.Record) != "" {
				out = append(out, signedAct{who: a.By, kind: string(a.Decision), record: cmp.Or(a.Record, e.Record), at: at})
			}
		}
	}
	return out
}

func (s *Server) fleetPerson(ctx context.Context, in *fleetPersonInput) (*fleetPersonOutput, error) {
	offset, err := feedCursor(in.Cursor)
	if err != nil {
		return nil, err
	}
	q, err := s.fleetQuery(ctx)
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(in.ID)
	ans := &PersonAnswer{Meta: q.ProductMeta(), Identity: id}
	teams := personTeams{}
	for _, m := range q.Memberships(fleet.Person{Login: id, Email: id}, nil) {
		for _, w := range m.Why {
			teams.add(m.OwnerKey, w)
		}
	}
	policy, plim := s.ownerPolicy(ctx)
	if plim != nil {
		ans.Meta.Limitations = append(slices.Clip(ans.Meta.Limitations), *plim)
	}
	for _, t := range policyTeamsOf(policy, id) {
		teams.add(contract.OwnerKey{Kind: contract.OwnerKindTeam, Value: t}.String(), memberOwnerPolicy)
	}
	read, dlims := s.stageHistories(ctx, func(fleet.ServiceKey) bool { return true }, false)
	ans.Meta.Limitations = append(slices.Clip(ans.Meta.Limitations), dlims...)
	decisions := personDecisions(q, read, id, teams)
	if len(teams) == 0 && len(decisions) == 0 {
		return nil, huma.Error404NotFound("no contract, owner-policy rule or signed record you may read names " + id)
	}
	all := teams.sorted()
	ans.Teams, ans.TeamsMore, ans.Said = all[:min(len(all), personTeamsDrawn)], max(len(all)-personTeamsDrawn, 0), personSaid(all)
	ans.Total = len(decisions)
	ans.Decisions, ans.Next = cursorPage(decisions, offset, cmp.Or(in.PageSize, feedPage))
	return &fleetPersonOutput{Body: ans}, nil
}

// personTeamsDrawn is how many of a person's teams a page draws.
const personTeamsDrawn = 7

// personSaid is a person's teams in one sentence: the first three by name,
// the rest counted.
func personSaid(teams []PersonTeam) string {
	if len(teams) == 0 {
		return "Pacto reads no team that names this person."
	}
	names := make([]string, 0, 4)
	for _, t := range teams[:min(len(teams), 3)] {
		names = append(names, t.Label)
	}
	if rest := len(teams) - len(names); rest > 0 {
		names = append(names, words.Count(rest, "more team", "more teams"))
	}
	return "Member of " + prereq.AndList(names) + "."
}

// policyTeamsOf are the teams whose owner-policy rules match id as a
// subject from any issuer the policy names.
func policyTeamsOf(policy *delivery.OwnerPolicy, id string) []string {
	if policy == nil {
		return nil
	}
	var out []string
	for _, rules := range policy.Teams {
		for _, r := range rules {
			for _, t := range policy.TeamsOf(delivery.PublisherIdentity{Issuer: r.Issuer, Subject: id}) {
				if !slices.Contains(out, t) {
					out = append(out, t)
				}
			}
		}
	}
	return out
}

// personDecisions are id's signed acts in read, newest first; each adds
// the team that owns the Stage's service to teams.
func personDecisions(q *fleet.Query, read stageReads, id string, teams personTeams) []PersonDecision {
	out := []PersonDecision{}
	snap := q.SnapshotForSerialization()
	for i, st := range read.stages {
		for _, a := range signedActs(read.histories[i]) {
			if !strings.EqualFold(a.who, id) {
				continue
			}
			out = append(out, PersonDecision{At: a.at, Kind: a.kind, Subject: stageRef(q, st), Stage: st.Metadata.Namespace + "/" + st.Metadata.Name, Record: a.record})
			if svc := snap.Services[stageService(st)]; svc != nil && svc.Owner.KeyString() != "" {
				teams.add(svc.Owner.KeyString(), memberRecord)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b PersonDecision) int { return b.At.Compare(a.At) })
	return out
}

// personTeams are a person's teams by owner key.
type personTeams map[string]*PersonTeam

func (p personTeams) add(ownerKey, source string) {
	t := p[ownerKey]
	if t == nil {
		k, _ := contract.ParseOwnerKey(ownerKey) // every key here is a canonical owner key
		t = &PersonTeam{OwnerKey: ownerKey, Label: k.Value, Role: "member", Provenance: "observed", Sources: []string{}}
		p[ownerKey] = t
	}
	if !slices.Contains(t.Sources, source) {
		t.Sources = append(t.Sources, source)
	}
	if source == memberContractDRI {
		t.Role = "dri"
	}
	if source != memberRecord {
		t.Provenance = "declared"
	}
}

func (p personTeams) sorted() []PersonTeam {
	out := make([]PersonTeam, 0, len(p))
	for _, k := range slices.Sorted(maps.Keys(p)) {
		t := *p[k]
		slices.Sort(t.Sources)
		out = append(out, t)
	}
	return out
}
