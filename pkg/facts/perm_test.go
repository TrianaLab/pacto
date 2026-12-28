package facts_test

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/facts"
)

// TestMayOf is the one permission rule over the personas the dashboard serves:
// a local dashboard's person changes everything, a shared dashboard's person
// changes what their team owns, drafts to another team (asks it for an
// operation), reads only on no team, an agent proposes, and nobody is offered
// an object whose owner Pacto does not read.
func TestMayOf(t *testing.T) {
	alice := facts.Caller{Mode: "shared", Teams: []string{"payments"}}
	val := facts.Caller{Mode: "shared"}
	bot := facts.Caller{Mode: "shared", Agent: true}
	local := facts.Caller{Mode: "local"}
	for _, c := range []struct {
		name         string
		c            facts.Caller
		owner, verb  string
		allowed      bool
		ask, who, wh string
	}{
		{"own team", alice, "team-payments", "publish", true, "", "payments", "change"},
		{"other team draft", alice, "orders", "edit", false, "draft", "orders", "propose"},
		{"other team decide", alice, "orders", "decide", false, "contact", "orders", "propose"},
		{"other team request", alice, "orders", "request", true, "", "orders", "request"},
		{"view only", val, "orders", "publish", false, "access-request", "orders", "view"},
		{"agent", bot, "payments", "publish", false, "draft", "payments", "agent"},
		{"agent request", bot, "payments", "request", false, "contact", "payments", "agent"},
		{"no owner shared", alice, "", "publish", false, "", "", "noowner"},
		{"no owner view only", val, "", "publish", false, "access-request", "", "view"},
		{"local", local, "", "publish", true, "", "", "change"},
		{"local other team", local, "orders", "decide", true, "", "orders", "change"},
		{"local verb", val, "orders", "local", true, "", "", "change"},
	} {
		m := facts.MayOf(c.c, c.owner, c.verb)
		if m.Allowed != c.allowed || m.Ask != c.ask || m.Who != c.who || m.Why != c.wh {
			t.Errorf("%s: %+v", c.name, m)
		}
	}
	in, _, _ := everyKeyFleet(t)
	in.Live.Caller = &alice
	f, err := facts.Compute(in, "person.may", facts.Scope{Object: "payments|publish"})
	if err != nil || !f.Known || len(f.Rows) != 1 || f.Rows[0] != facts.MayOf(alice, "payments", "publish").Encode() {
		t.Errorf("person.may = %+v %v", f, err)
	}
	in.Live.Caller = nil
	if f, _ := facts.Compute(in, "person.may", facts.Scope{Object: "payments|publish"}); f.Known {
		t.Errorf("an unidentified caller's permission is unknown: %+v", f)
	}
}

// personMayGolden is the dashboard's copy of MayOf over a fixed set of callers, owners and verbs: its unit run answers
// person.may with a port of MayOf (src/test-may.ts), and data/may.golden.test.ts holds the port to this table.
const personMayGolden = "../dashboard/frontend/src/app/data/testdata/person-may.json"

// TestPersonMayGolden fails when MayOf changes and the dashboard's table does not; UPDATE_PERSON_MAY=1 writes it again.
func TestPersonMayGolden(t *testing.T) {
	type row struct {
		Caller facts.Caller `json:"caller"`
		Owner  string       `json:"owner"`
		Verb   string       `json:"verb"`
		Row    string       `json:"row"`
	}
	callers := []facts.Caller{
		{Mode: "local"}, {Mode: "local", Agent: true}, {Mode: "shared", Teams: []string{"payments"}}, {Mode: "shared"},
		{Mode: "shared", Agent: true}, {Mode: "shared", Teams: []string{"platform", "orders"}},
		{Mode: "shared", Teams: []string{"payments"}, User: "alice@example.com"},
	}
	var rows []row
	for _, c := range callers {
		for _, owner := range []string{"payments", "team-payments", "platform", "", "\x00", "alice@example.com", "orders,payments", "billing,platform"} {
			for _, verb := range []string{"publish", "edit", "own", "declare", "create", "decide", "operate", "request", "grant", "remove", "local", "withdraw"} {
				m := facts.MayOf(c, owner, verb)
				if verb == "withdraw" { // withdraw is its author's (person.may <author>|withdraw), never a team's
					m = facts.MayWithdraw(c, owner, facts.May{})
				}
				rows = append(rows, row{c, owner, verb, m.Encode()})
			}
		}
		// owner "@": an object Pacto read nobody owns (MayOfObject, R13-01): claimable, never noowner
		for _, verb := range []string{"publish", "edit", "own", "declare", "create", "decide", "operate", "request", "grant", "remove", "local"} {
			rows = append(rows, row{c, "@", verb, facts.MayOfObject(c, facts.Ownership{Known: true}, verb).Encode()})
		}
	}
	b, err := json.MarshalIndent(rows, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	b = append(b, '\n')
	if os.Getenv("UPDATE_PERSON_MAY") == "1" {
		if err := os.WriteFile(personMayGolden, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(personMayGolden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, b) {
		t.Fatalf("%s is not MayOf: run UPDATE_PERSON_MAY=1 go test ./pkg/facts -run TestPersonMayGolden", personMayGolden)
	}
}

// TestObjectOwnerEveryObject (R13-01, RC85, property): for every service of the fleet, every persona and every verb, the
// permission asked by the object's reference is MayOf on the owner ObjectOwner reads, so no page passes an owner; an object
// nobody owns is claimable by a person on a team (never noowner, never unknown); a Stage and a data box read their
// service's owner; a platform kind reads team platform; and object.owner answers the same owner the permission used.
func TestObjectOwnerEveryObject(t *testing.T) {
	in, _, _ := everyKeyFleet(t)
	personas := []facts.Caller{{Mode: "local"}, {Mode: "shared", Teams: []string{"payments"}}, {Mode: "shared"}, {Mode: "shared", Agent: true}}
	snap := in.Q.SnapshotForSerialization()
	for _, s := range snap.Services {
		for _, c := range personas {
			checkObjectOwnerOf(t, in, c, s.Name)
		}
	}
	if len(snap.Services) == 0 {
		t.Fatal("no services")
	}
	alice := facts.Caller{Mode: "shared", Teams: []string{"payments"}}
	checkOwnerDefaults(t, in, alice)
	m := facts.MayOfObject(alice, facts.Ownership{Known: true}, "own")
	if !m.Allowed {
		t.Errorf("claiming an unowned object: %+v", m)
	}
	if m := facts.MayOfObject(alice, facts.Ownership{Known: true}, "remove"); m.Allowed || m.Why != "unowned" {
		t.Errorf("removing an unowned object waits for an owner: %+v", m)
	}
}

// checkObjectOwnerOf checks one service for one persona: the owner is known, its Stage reads the same owner, object.owner
// agrees, and every verb's person.may answers MayOfObject on that owner.
func checkObjectOwnerOf(t *testing.T, in facts.Input, c facts.Caller, name string) {
	t.Helper()
	in.Live.Caller = &c
	o := facts.ObjectOwner(in.Q, &c, "service:"+name)
	if !o.Known {
		t.Fatalf("%s: owner unknown", name)
	}
	if st := facts.ObjectOwner(in.Q, &c, "stage:"+name+"/prod"); !slices.Equal(st.Teams, o.Teams) {
		t.Errorf("%s: its Stage reads owner %v, the service %v", name, st.Teams, o.Teams)
	}
	f, err := facts.Compute(in, "object.owner", facts.Scope{Object: "service:" + name})
	if err != nil || !f.Known || !slices.Equal(f.Rows, o.Teams) && len(o.Teams)+len(f.Rows) > 0 {
		t.Errorf("%s: object.owner %+v vs %v", name, f, o.Teams)
	}
	for _, verb := range []string{"publish", "edit", "own", "declare", "decide", "operate", "remove"} {
		checkPersonMayVerb(t, in, c, o, name, verb)
	}
}

// checkPersonMayVerb checks person.may for one verb against MayOfObject on the owner read.
func checkPersonMayVerb(t *testing.T, in facts.Input, c facts.Caller, o facts.Ownership, name, verb string) {
	t.Helper()
	g, err := facts.Compute(in, "person.may", facts.Scope{Object: "@service:" + name + "|" + verb})
	want := facts.MayOfObject(c, o, verb)
	if err != nil || !g.Known || g.Rows[0] != want.Encode() {
		t.Errorf("%s %s %+v: %+v %v, want %+v", name, verb, c, g, err, want)
	}
	if want.Why == "noowner" {
		t.Errorf("%s %s: an object whose owner was read never answers noowner", name, verb)
	}
	if len(o.Teams) == 0 && c.Mode == "shared" && len(c.Teams) > 0 && !c.Agent && (verb == "own" || verb == "publish") && !want.Allowed {
		t.Errorf("%s: an unowned object is claimable by a person on a team: %+v", name, want)
	}
}

// checkOwnerDefaults checks the owners nobody declared: a new object is its maker's, a platform kind is team platform's,
// and TeamName folds every spelling of a team.
func checkOwnerDefaults(t *testing.T, in facts.Input, alice facts.Caller) {
	t.Helper()
	if o := facts.ObjectOwner(in.Q, &alice, "service:no-such-service"); !slices.Equal(o.Teams, []string{"payments"}) {
		t.Errorf("a new object is its maker's: %+v", o)
	}
	if o := facts.ObjectOwner(in.Q, &alice, "ladder:main"); !slices.Equal(o.Teams, []string{"platform"}) {
		t.Errorf("a platform kind is team platform's: %+v", o)
	}
	if o := facts.ObjectOwner(in.Q, &alice, "mine"); !slices.Equal(o.Teams, []string{"payments"}) {
		t.Errorf("mine: %+v", o)
	}
	for _, n := range []string{"commerce", "team-commerce", "team/commerce", "commerce-team", "team:commerce", " Team-Commerce "} {
		if contract.TeamName(n) != "commerce" {
			t.Errorf("TeamName(%q) = %q", n, contract.TeamName(n))
		}
	}
}
