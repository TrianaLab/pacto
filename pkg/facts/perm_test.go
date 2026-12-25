package facts_test

import (
	"testing"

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

