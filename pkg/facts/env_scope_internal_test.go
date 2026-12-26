package facts

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestEnvironmentFactsShowingReadFails: an environment fact scoped to a Showing team whose services Pacto could not
// read is that error, never every team's rows (R12-29).
func TestEnvironmentFactsShowingReadFails(t *testing.T) {
	boom := errors.New("fleet unreadable")
	ek := entityKeys
	defer func() { entityKeys = ek }()
	entityKeys = func(*fleet.Query, fleet.EntityFilter) ([]string, error) { return nil, boom }
	st := []Stage{{Service: "a", Environment: "prod", Namespace: "prod", Name: "a"}}
	dec := []Decision{{Namespace: "prod", Name: "d", Service: "a", Environment: "prod"}}
	in := Input{Q: fleet.NewQuery(&fleet.FleetSnapshot{}), Live: &Live{Stages: func() ([]Stage, error) { return st, nil },
		Decisions: func() ([]Decision, error) { return dec, nil }, Moving: func() ([]Decision, error) { return dec, nil }}}
	for name, f := range map[string]func(Input, Scope) ([]string, bool, error){"services": envServices, "targets": envTargets, "held": envHeld, "moving": envMoving} {
		if _, _, err := f(in, Scope{Object: "prod", Team: "team:x"}); !errors.Is(err, boom) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestManyBoundsTheKeys: more than MaxKeys keys is an Error before any is computed.
func TestManyBoundsTheKeys(t *testing.T) {
	var fe *Error
	if _, err := Many(Input{}, make([]string, MaxKeys+1), Scope{}, 0, 0); !errors.As(err, &fe) || !strings.Contains(fe.Error(), "at most") {
		t.Errorf("Many over MaxKeys = %v", err)
	}
}

// TestWithdrawIsAnsweredByItsAuthor: withdraw reads who proposed the draft (the fifth part), not its object's team (R12-10).
func TestWithdrawIsAnsweredByItsAuthor(t *testing.T) {
	in := Input{Live: &Live{Caller: &Caller{Mode: "shared", User: "alice@acme.io", Teams: []string{"web"}}}}
	mine, _, err := personMay(in, Scope{Object: "team-payments|withdraw|withdraw:ns/op|Held|alice@acme.io"})
	if err != nil || len(mine) != 1 {
		t.Fatalf("person.may withdraw = %v %v", mine, err)
	}
	other, _, _ := personMay(in, Scope{Object: "team-payments|withdraw|withdraw:ns/op|Held|bob@acme.io"})
	if mine[0] == other[0] {
		t.Errorf("the author and someone else get one answer: %v", mine)
	}
}

// TestWithdrawAgentDraftByTargetOwner: a draft an agent proposed is withdrawn by the team that owns its target as well as
// by its author; a person's draft stays its author's alone, whichever team the caller is on (R12-10, extended).
func TestWithdrawAgentDraftByTargetOwner(t *testing.T) {
	ask := func(c Caller, object string) May {
		t.Helper()
		rows, ok, err := personMay(Input{Live: &Live{Caller: &c}}, Scope{Object: object})
		if err != nil || !ok || len(rows) != 1 {
			t.Fatalf("person.may %s = %v %v %v", object, rows, ok, err)
		}
		q, _ := url.ParseQuery(rows[0])
		return May{Allowed: q.Get("allowed") == "true", Who: q.Get("who"), Why: q.Get("why")}
	}
	owner := Caller{Mode: "shared", User: "pat@acme.io", Teams: []string{"payments"}}
	other := Caller{Mode: "shared", User: "val@acme.io", Teams: []string{"web"}}
	for _, by := range []string{"agent:pacto-agent", "system:serviceaccount:agents:pay-agent"} {
		obj := "team-payments|withdraw|withdraw|draft|" + by
		if m := ask(owner, obj); !m.Allowed {
			t.Errorf("%s: the target's owner may not withdraw it: %+v", by, m)
		}
		if m := ask(other, obj); m.Allowed || m.Why != "agentdraft" || m.Who != "payments" {
			t.Errorf("%s: another team withdraws it or is not told the owner: %+v", by, m)
		}
		if m := ask(Caller{Mode: "shared", Agent: true, User: "system:serviceaccount:agents:other", Teams: []string{"payments"}}, obj); m.Allowed {
			t.Errorf("%s: an agent withdraws another's draft: %+v", by, m)
		}
	}
	if m := ask(owner, "team-payments|withdraw|withdraw|draft|bob@acme.io"); m.Allowed || m.Why != "author" {
		t.Errorf("the target's owner withdraws a person's draft: %+v", m)
	}
	if m := ask(Caller{Mode: "shared", User: "bob@acme.io", Teams: []string{"web"}}, "team-payments|withdraw|withdraw|draft|bob@acme.io"); !m.Allowed {
		t.Errorf("the author may not withdraw their draft: %+v", m)
	}
}

// TestPersonMayUnknownOwner: an object whose owner Pacto cannot read yet (no fleet) answers unknown, never a refusal, for a
// verb and for withdrawing a draft an agent proposed on it; a person's draft is still its author's alone.
func TestPersonMayUnknownOwner(t *testing.T) {
	in := Input{Live: &Live{Caller: &Caller{Mode: "shared", User: "pat@acme.io", Teams: []string{"payments"}}}}
	for _, object := range []string{"@service:orders|publish", "@service:orders|withdraw|withdraw|draft|agent:pacto-agent"} {
		if rows, ok, err := personMay(in, Scope{Object: object}); ok || rows != nil || err != nil {
			t.Errorf("%s = %v %v %v, want unknown", object, rows, ok, err)
		}
	}
	if rows, ok, _ := personMay(in, Scope{Object: "@service:orders|withdraw|withdraw|draft|pat@acme.io"}); !ok || len(rows) != 1 || !strings.Contains(rows[0], "allowed=true") {
		t.Errorf("the author withdraws their own draft whoever owns the object: %v %v", rows, ok)
	}
}
