package facts

import (
	"errors"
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
	if _, err := Many(Input{}, make([]string, MaxKeys+1), Scope{}, 0); !errors.As(err, &fe) || !strings.Contains(fe.Error(), "at most") {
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
