package dashboard

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// teamQuery is app (team-a, DRI carol, contacts bob by email and a chat
// channel) running in shop, worker (team-a, DRI dave, contact erin)
// running in ops, lib (team-b) running in ops and solo (zed alone) in shop.
func teamQuery(t testing.TB) *fleet.Query {
	t.Helper()
	c := &fleet.Collection{}
	add := func(name, ns string, o contract.Owner) {
		d := validDigest(fmt.Sprintf("%x", sha256.Sum256([]byte(name))))
		c.Revisions = append(c.Revisions, fleet.RawRevision{Bundle: &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.0",
			Service: contract.Service{Name: name, Version: "1.0.0", Owner: o}}, RawYAML: []byte(name), FS: fstest.MapFS{}},
			ResolvedRef: "oci://x/" + name + "@" + d, Digest: d})
		c.Targets = append(c.Targets, fleet.RawTarget{Scope: ns, Kind: fleet.SourceKindKubernetes, Name: name + "-1", Service: name, Compliance: fleet.StatusCompliant})
	}
	add("app", "shop", contract.Owner{Team: "team-a", DRI: "carol", Contacts: []contract.OwnerContact{
		{Type: "email", Value: "bob@x.io", Purpose: "ownership"}, {Type: "chat", Value: "#team-a"}}})
	add("worker", "ops", contract.Owner{Team: "team-a", DRI: "dave", Contacts: []contract.OwnerContact{{Type: "email", Value: "erin@x.io"}}})
	add("lib", "ops", contract.Owner{Team: "team-b"})
	add("solo", "shop", contract.Owner{DRI: "ops.lead_01/zed@x.io"})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return feedStart }}, fleet.NewMemorySource("k8s", fleet.SourceKindKubernetes, c))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

// teamPolicy pins ivy to team-a, lets any ops signer count for it and
// names one default approver.
func teamPolicy(context.Context) (*delivery.OwnerPolicy, string) {
	return &delivery.OwnerPolicy{
		Teams: map[string][]delivery.SignerRule{"team-a": {
			{Issuer: "https://idp", Subject: `^ivy@x\.io$`},
			{Issuer: "https://idp", Subject: `^.+@ops\.x\.io$`},
		}},
		DefaultApprovers: []delivery.SignerRule{{Name: "platform", Issuer: "https://idp", Subject: `^root@x\.io$`}},
	}, ""
}

// teamDelivery has a Stage of app whose signed records name frank (a
// person who promoted twice) and gina (who approved), and lines that name
// nobody: a CI actor, an unsigned line and an approval with no time. Two
// changes are held: one asks team-a, one team-b.
func teamDelivery() *fakeDelivery {
	at := func(d time.Duration) string { return feedStart.Add(d).Format(time.RFC3339) }
	held := func(name string, owners ...string) delivery.OperationObject {
		o := delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: "shop", Name: name}}
		o.Spec.Stage, o.Spec.Type, o.Status.Phase = "app-prod", delivery.TypePromote, delivery.PhaseHeld
		o.Status.Plan = &delivery.Plan{Floor: delivery.Floor{Decision: delivery.Approve, Owners: owners}}
		return o
	}
	done := held("op-done", "team-a")
	done.Status.Phase = delivery.PhaseConcluded
	return &fakeDelivery{
		stages: []delivery.StageObject{{Metadata: delivery.ObjectMeta{Namespace: "shop", Name: "app-prod"},
			Spec: delivery.StageSpec{Service: delivery.ServiceRef{Name: "app"}, Environment: "production"}}},
		ops: []delivery.OperationObject{held("op-a", "team-a"), held("op-b", "team-b"), done},
		history: &delivery.History{Completeness: "complete", Entries: []delivery.HistoryEntry{
			{Type: delivery.TypePromote, Finished: at(time.Hour), Actor: "frank", ActorClass: delivery.ClassHuman, Record: "rec-1",
				Approvals: []delivery.RecordApproval{{By: "gina", Decision: delivery.Approve, AuthTime: at(50 * time.Minute)}, {By: "nobody", AuthTime: "soon"}}},
			{Type: delivery.TypeRollback, Applied: at(2 * time.Hour), Actor: "frank", ActorClass: delivery.ClassBreakGlass, Record: "rec-2"},
			{Type: delivery.TypePromote, Finished: at(3 * time.Hour), Actor: "ci", ActorClass: delivery.ClassCI, Record: "rec-3"},
			{Type: delivery.TypePromote, Finished: at(4 * time.Hour), Actor: "hank", ActorClass: delivery.ClassHuman,
				Approvals: []delivery.RecordApproval{{By: "hank", AuthTime: at(4 * time.Hour)}}},
		}},
	}
}

func teamHost(t *testing.T, o Options) string {
	t.Helper()
	if o.Fleet == nil {
		o.Fleet = fleetOf(teamQuery(t))
	}
	return mapServer(t, o)
}

func withDelivery(f *fakeDelivery) func(*http.Request) (DeliveryAPI, error) {
	return func(*http.Request) (DeliveryAPI, error) { return f, nil }
}

func team(t *testing.T, base, owner string) TeamAnswer {
	t.Helper()
	var a TeamAnswer
	getJSON(t, base+"/api/fleet/team?owner="+url.QueryEscape(owner), http.StatusOK, &a)
	return a
}

func membersBy(a TeamAnswer) map[string]TeamMember {
	out := map[string]TeamMember{}
	for _, m := range a.Members {
		out[m.Identity] = m
	}
	return out
}

// TestTeamMembersFromContractDRI: every DRI of the team's contracts is a
// declared dri, every email contact a declared member, DRIs first.
func TestTeamMembersFromContractDRI(t *testing.T) {
	a := team(t, teamHost(t, Options{}), "team:team-a")
	m := membersBy(a)
	if c := m["carol"]; c.AsOf.IsZero() {
		t.Errorf("carol has no asOf: %+v", c)
	}
	for who, want := range map[string]TeamMember{
		"carol":    {Identity: "carol", Role: "dri", Provenance: "declared", Sources: []string{memberContractDRI}},
		"bob@x.io": {Identity: "bob@x.io", Email: "bob@x.io", Role: "member", Provenance: "declared", Sources: []string{memberContractContact}},
	} {
		got := m[who]
		got.AsOf = time.Time{}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v", who, got)
		}
	}
	if len(a.Members) != 4 || a.Members[0].Role != "dri" || a.Members[1].Role != "dri" || a.Owner.Href == "" || a.Owner.Label != "team-a" {
		t.Errorf("members: %+v owner %+v", a.Members, a.Owner)
	}
	// The fixture's services call nobody: the relations are empty lists, never absent.
	if r := a.Relations; r.Callers == nil || r.Callees == nil || r.Offerings == nil {
		t.Errorf("relations %+v", r)
	}
	if !hasLimitation(a.Meta.Limitations, LimitationOwnerPolicyUnread) || a.Meta.AsOf.IsZero() || a.Hidden != (TeamHidden{}) {
		t.Errorf("meta %+v hidden %+v", a.Meta, a.Hidden)
	}
}

// TestTeamMembersFromOwnerPolicy: a team rule that pins one subject names a
// declared member with its subject and issuer; a rule matching many names
// nobody, and every rule is said in words with the default approvers.
func TestTeamMembersFromOwnerPolicy(t *testing.T) {
	a := team(t, teamHost(t, Options{OwnerPolicy: teamPolicy}), "team:team-a")
	ivy := membersBy(a)["ivy@x.io"]
	if ivy.Subject != "ivy@x.io" || ivy.Issuer != "https://idp" || ivy.Provenance != "declared" || !slices.Equal(ivy.Sources, []string{memberOwnerPolicy}) {
		t.Errorf("ivy: %+v", ivy)
	}
	want := []string{
		`Signers from https://idp whose subject matches ^ivy@x\.io$ count as members of team-a, who may set the owner of its services`,
		`Signers from https://idp whose subject matches ^.+@ops\.x\.io$ count as members of team-a, who may set the owner of its services`,
		`platform: signers from https://idp whose subject matches ^root@x\.io$ may set the owner of any service`,
	}
	if len(a.Members) != 5 || !slices.Equal(a.Approvals, want) || hasLimitation(a.Meta.Limitations, LimitationOwnerPolicyUnread) {
		t.Errorf("members %+v approvals %q", a.Members, a.Approvals)
	}
	// A team only the owner policy names is a team; a dri owner has no team rules.
	if p := team(t, teamHost(t, Options{OwnerPolicy: func(ctx context.Context) (*delivery.OwnerPolicy, string) {
		p, _ := teamPolicy(ctx)
		p.Teams["team-z"] = p.Teams["team-a"][:1]
		return p, ""
	}}), "team:team-z"); len(p.Members) != 1 || len(p.Contacts) != 0 {
		t.Errorf("policy-only team: %+v", p)
	}
	if d := team(t, teamHost(t, Options{OwnerPolicy: teamPolicy}), "dri:ops.lead_01/zed@x.io"); len(d.Approvals) != 1 || len(d.Members) != 1 {
		t.Errorf("dri owner: %+v", d)
	}
}

// TestTeamMembersFromRecords: a person a signed record of the team's
// Stages names as the actor or an approver is an observed member; a CI
// actor, an unsigned line and an approval with no time name nobody. The
// held change whose question names the team is pending.
func TestTeamMembersFromRecords(t *testing.T) {
	a := team(t, teamHost(t, Options{Delivery: withDelivery(teamDelivery())}), "team:team-a")
	m := membersBy(a)
	for _, who := range []string{"frank", "gina"} {
		if r := m[who]; r.Role != "member" || r.Provenance != "observed" || !slices.Equal(r.Sources, []string{memberRecord}) {
			t.Errorf("%s: %+v", who, r)
		}
	}
	for _, who := range []string{"ci", "hank", "nobody"} {
		if _, ok := m[who]; ok {
			t.Errorf("%s is a member", who)
		}
	}
	if !reflect.DeepEqual(a.Pending, []TeamPending{{Namespace: "shop", Name: "op-a", Stage: "app-prod", Type: delivery.TypePromote, Decision: delivery.Approve}}) {
		t.Errorf("pending: %+v", a.Pending)
	}
	// team-b's services have no Stage: no record names its people.
	if b := team(t, teamHost(t, Options{Delivery: withDelivery(teamDelivery())}), "team:team-b"); len(b.Members) != 0 || len(b.Pending) != 1 {
		t.Errorf("team-b: %+v", b)
	}
	f := teamDelivery()
	f.historyErr = errors.New("records down")
	if u := team(t, teamHost(t, Options{Delivery: withDelivery(f)}), "team:team-a"); !hasLimitation(u.Meta.Limitations, LimitationDeliveryUnread) {
		t.Errorf("unread: %+v", u.Meta.Limitations)
	}
}

// TestTeamContactsAreDeclaredOnly: the contacts are exactly what the
// contracts declare, and every member, role and identity comes from a
// contract, the owner policy or a record.
func TestTeamContactsAreDeclaredOnly(t *testing.T) {
	a := team(t, teamHost(t, Options{OwnerPolicy: teamPolicy, Delivery: withDelivery(teamDelivery())}), "team:team-a")
	want := []fleet.OwnerContactPoint{{Type: "chat", Value: "#team-a"}, {Type: "email", Value: "bob@x.io", Purpose: "ownership"}, {Type: "email", Value: "erin@x.io"}}
	if !reflect.DeepEqual(a.Contacts, want) {
		t.Errorf("contacts: %+v", a.Contacts)
	}
	named := map[string]string{"carol": "dri", "dave": "dri", "bob@x.io": "member", "erin@x.io": "member", "ivy@x.io": "member", "frank": "member", "gina": "member"}
	got := map[string]string{}
	for _, m := range a.Members {
		got[m.Identity] = m.Role
		if len(m.Sources) == 0 {
			t.Errorf("%s has no source", m.Identity)
		}
	}
	if !reflect.DeepEqual(got, named) {
		t.Errorf("members %v, want %v", got, named)
	}
}

// TestTeamReadsCallerOwnerPolicy: the owner policy and the delivery
// records are read for the caller's own request, never another identity.
func TestTeamReadsCallerOwnerPolicy(t *testing.T) {
	var policyBy, deliveryBy []string
	base := teamHost(t, Options{
		OwnerPolicy: func(ctx context.Context) (*delivery.OwnerPolicy, string) {
			policyBy = append(policyBy, requestFrom(ctx).Header.Get("Authorization"))
			return teamPolicy(ctx)
		},
		Delivery: func(r *http.Request) (DeliveryAPI, error) {
			deliveryBy = append(deliveryBy, r.Header.Get("Authorization"))
			return teamDelivery(), nil
		}})
	for _, who := range []string{"Bearer carol", "Bearer dave"} {
		req, _ := http.NewRequest(http.MethodGet, base+"/api/fleet/team?owner=team:team-a", nil)
		req.Header.Set("Authorization", who)
		resp, err := http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %v %v", who, err, resp)
		}
		_ = resp.Body.Close()
	}
	if !slices.Equal(policyBy, []string{"Bearer carol", "Bearer dave"}) || !slices.Equal(deliveryBy, policyBy) {
		t.Errorf("policy read as %q, delivery as %q", policyBy, deliveryBy)
	}
}

// TestTeamHiddenMembersCounted: a viewer who may not see worker reads its
// service and the people only its contract names as counts, never names.
func TestTeamHiddenMembersCounted(t *testing.T) {
	a := team(t, teamHost(t, Options{View: shopView}), "team:team-a")
	for _, m := range a.Members {
		if m.Identity == "dave" || m.Identity == "erin@x.io" {
			t.Errorf("hidden member named: %+v", m)
		}
	}
	if a.Hidden != (TeamHidden{Services: 1, Members: 2}) || len(a.Members) != 2 || len(a.Contacts) != 2 {
		t.Errorf("hidden %+v members %+v contacts %+v", a.Hidden, a.Members, a.Contacts)
	}
	// A team whose services are all hidden and no policy names is unknown.
	getJSON(t, teamHost(t, Options{View: shopView})+"/api/fleet/team?owner=team:team-b", http.StatusNotFound, nil)
}

// TestTeamRefusals: a malformed key is refused, an unknown owner is not
// found and an unreadable snapshot is unavailable.
func TestTeamRefusals(t *testing.T) {
	base := teamHost(t, Options{})
	getJSON(t, base+"/api/fleet/team?owner=team-a", http.StatusBadRequest, nil)
	getJSON(t, base+"/api/fleet/team?owner=team:nobody", http.StatusNotFound, nil)
	down := teamHost(t, Options{Fleet: func(context.Context) (*fleet.Query, error) { return nil, context.Canceled }})
	getJSON(t, down+"/api/fleet/team?owner=team:team-a", http.StatusServiceUnavailable, nil)
	getJSON(t, down+"/api/fleet/people/carol", http.StatusServiceUnavailable, nil)
}

func personRead(t *testing.T, base, id, query string) PersonAnswer {
	t.Helper()
	var a PersonAnswer
	getJSON(t, base+"/api/fleet/people/"+url.PathEscape(id)+query, http.StatusOK, &a)
	return a
}

// TestPersonDecisionsNewestFirstPaged: a person's signed acts, newest
// first, paged, and the team of the Stage's service as an observed team.
func TestPersonDecisionsNewestFirstPaged(t *testing.T) {
	base := teamHost(t, Options{Delivery: withDelivery(teamDelivery())})
	p := personRead(t, base, "frank", "?pageSize=1")
	if p.Total != 2 || len(p.Decisions) != 1 || p.Next != "1" || p.Identity != "frank" {
		t.Fatalf("page 1: %+v", p)
	}
	if d := p.Decisions[0]; d.Kind != "rollback" || d.Record != "rec-2" || d.Stage != "shop/app-prod" || d.Subject.Href == "" {
		t.Errorf("newest: %+v", d)
	}
	if p2 := personRead(t, base, "frank", "?pageSize=1&cursor=1"); len(p2.Decisions) != 1 || p2.Next != "" || p2.Decisions[0].Kind != "promote" {
		t.Fatalf("page 2: %+v", p2)
	}
	if !reflect.DeepEqual(p.Teams, []PersonTeam{{OwnerKey: "team:team-a", Label: "team-a", Role: "member", Provenance: "observed", Sources: []string{memberRecord}}}) {
		t.Errorf("teams: %+v", p.Teams)
	}
	getJSON(t, base+"/api/fleet/people/frank?cursor=x", http.StatusBadRequest, nil)
}

// TestPersonApprovalMatchesAnyCase: a decision in a record counts for the
// person whatever case the identity is asked in.
func TestPersonApprovalMatchesAnyCase(t *testing.T) {
	g := personRead(t, teamHost(t, Options{Delivery: withDelivery(teamDelivery())}), "GINA", "")
	if len(g.Decisions) != 1 || g.Decisions[0].Kind != "approve" || g.Decisions[0].Record != "rec-1" {
		t.Errorf("gina: %+v", g)
	}
}

// TestPersonTeamsFromContractsAndPolicy: a person a contract names has
// that team as declared; one an owner-policy rule pins has its team; a DRI
// of a service whose Stage they never acted on has no decision.
func TestPersonTeamsFromContractsAndPolicy(t *testing.T) {
	f := teamDelivery()
	f.stages[0].Spec.Service.Name = "ghost" // a Stage of a service the fleet does not hold
	base := teamHost(t, Options{OwnerPolicy: teamPolicy, Delivery: withDelivery(f)})
	c := personRead(t, base, "carol", "")
	if len(c.Decisions) != 0 || !reflect.DeepEqual(c.Teams, []PersonTeam{{OwnerKey: "team:team-a", Label: "team-a", Role: "dri", Provenance: "declared", Sources: []string{memberContractDRI}}}) {
		t.Errorf("carol: %+v", c)
	}
	if i := personRead(t, base, "ivy@x.io", ""); len(i.Teams) != 1 || !slices.Equal(i.Teams[0].Sources, []string{memberOwnerPolicy}) {
		t.Errorf("ivy: %+v", i)
	}
	if fr := personRead(t, base, "frank", ""); len(fr.Teams) != 0 || fr.Decisions[0].Subject.Href != "" || fr.Decisions[0].Subject.Label != "ghost" {
		t.Errorf("frank on a ghost Stage: %+v", fr)
	}
}

// TestPersonUnknownIdentity404: an identity no source names is not found,
// whatever it looks like, and the limitations of what was not read do not
// turn it into a person.
func TestPersonUnknownIdentity404(t *testing.T) {
	base := teamHost(t, Options{Delivery: withDelivery(teamDelivery())})
	for _, id := range []string{"mallory", "ops.lead_01/acme-x@example.com"} {
		getJSON(t, base+"/api/fleet/people/"+url.PathEscape(id), http.StatusNotFound, nil)
	}
	// An identity with every separator a DRI may hold is one path segment.
	if z := personRead(t, base, "ops.lead_01/zed@x.io", ""); len(z.Teams) != 1 || z.Teams[0].Role != "dri" {
		t.Errorf("zed: %+v", z)
	}
}

// TestLiteralSubject: only an anchored pattern of a literal pins one subject.
func TestLiteralSubject(t *testing.T) {
	for p, want := range map[string]string{`^ivy@x\.io$`: "ivy@x.io", `^.+@x\.io$`: "", `ivy`: "", `^(ivy$`: "", `^$`: ""} {
		if got, ok := literalSubject(p); got != want && ok || ok != (want != "") {
			t.Errorf("literalSubject(%q) = %q, %v", p, got, ok)
		}
	}
}

// TestPendingOnWaitingLongestFirst: the change held longest leads the
// team's list, whatever order the records come in.
func TestPendingOnWaitingLongestFirst(t *testing.T) {
	op := func(name, held string) delivery.OperationObject {
		o := delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: "shop", Name: name}}
		o.Status.Phase, o.Status.Times.Held = delivery.PhaseHeld, held
		o.Status.Plan = &delivery.Plan{Floor: delivery.Floor{Decision: delivery.Approve, Owners: []string{"team-a"}}}
		return o
	}
	got := pendingOn([]delivery.OperationObject{op("new", "2026-12-02T10:00:00Z"), op("old", "2026-12-02T08:00:00Z")}, contract.OwnerKey{Value: "team-a"})
	if len(got) != 2 || got[0].Name != "old" || got[1].Name != "new" {
		t.Fatalf("pending %+v", got)
	}
}

// R7-15 (RC38): one person under a handle and an email is one member.
func TestTeamMemberHandleAndEmailAreOnePerson(t *testing.T) {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	m := memberSet{}
	m.add("james.wilson@acme.com", memberContractDRI, at)
	m.add("james.wilson", memberRecord, at.Add(time.Hour))
	m.add("ana@acme.com", memberContractDRI, at)
	m.add("bo", memberRecord, at)
	m.add("bo@acme.com", memberContractDRI, at.Add(2*time.Hour))
	got := m.sorted()
	if len(got) != 3 {
		t.Fatalf("members = %+v, want james.wilson once, ana and bo once", got)
	}
	var jw, bo TeamMember
	for _, x := range got {
		switch x.Identity {
		case "james.wilson":
			jw = x
		case "bo":
			bo = x
		}
	}
	if !bo.AsOf.Equal(at.Add(2 * time.Hour)) {
		t.Fatalf("bo is as of his newest sighting: %+v", bo)
	}
	if jw.Email != "james.wilson@acme.com" || jw.Role != "dri" || jw.Provenance != "declared" || len(jw.Sources) != 2 || !jw.AsOf.Equal(at.Add(time.Hour)) {
		t.Fatalf("merged member = %+v", jw)
	}
}

// TestTeamMailboxIsNoMember (R17-20, RC38): an email contact named after the team itself is the team's mailbox, listed
// under Contacts and never counted a member; a person's email contact stays a member.
func TestTeamMailboxIsNoMember(t *testing.T) {
	m := memberSet{}
	m.contract(contract.Owner{Team: "payments", DRI: "james.wilson", Contacts: []contract.OwnerContact{{Type: "email", Value: "Payments@acme.com"}, {Type: "email", Value: "bob@acme.com"}}}, time.Now())
	if _, ok := m["payments@acme.com"]; ok || m["bob@acme.com"] == nil || m["james.wilson"] == nil {
		t.Fatalf("members = %v, want james.wilson and bob@acme.com, never the mailbox payments@acme.com", slices.Collect(maps.Keys(m)))
	}
}

// TestPersonSaid: the teams a person page draws are the first
// personTeamsDrawn, the rest counted, and the header sentence is served:
// the first three by name, the rest counted, never "and more" with no count.
func TestPersonSaid(t *testing.T) {
	team := func(n int) []PersonTeam {
		out := make([]PersonTeam, n)
		for i := range out {
			out[i] = PersonTeam{Label: fmt.Sprintf("t%d", i)}
		}
		return out
	}
	for n, want := range map[int]string{0: "Pacto reads no team that names this person.", 1: "Member of t0.", 3: "Member of t0, t1 and t2.",
		4: "Member of t0, t1, t2 and 1 more team.", 9: "Member of t0, t1, t2 and 6 more teams."} {
		if got := personSaid(team(n)); got != want {
			t.Errorf("%d teams: %q, want %q", n, got, want)
		}
	}
	p := personRead(t, teamHost(t, Options{Delivery: withDelivery(teamDelivery())}), "frank", "")
	if p.TeamsMore != 0 || p.Said != "Member of team-a." {
		t.Errorf("frank: more %d, said %q", p.TeamsMore, p.Said)
	}
}
