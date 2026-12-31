package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// TestEveryOfferedDecisionAsksEachUnknownItRestsOn (W9 cold approver B1): on every demo fixture, for every held change a
// person is offered a decision on, each gate its decision page lists on the way in whose evidence says Unknown is one
// the confirm step asks the person to accept (accept, naming the floor's unknowns), or a person's own gate that Approve
// answers. A gate Pacto judges only once the version runs (the contract check, verification, soak) is never listed on
// the way in as an Unknown the approval signs past: the class of "Not run yet" rows an Approve silently overrides. An
// Unknown gate's reason says Unknown in words, so the list never leaves it to a glyph.
func TestEveryOfferedDecisionAsksEachUnknownItRestsOn(t *testing.T) {
	seen := 0
	for _, f := range demoFixtures() {
		b := bootFixture(t, f)
		if err := b.Delivery.SetPersona("alice", false); err != nil {
			t.Fatal(err)
		}
		var inbox struct {
			Held []struct{ Namespace, Name string } `json:"held"`
		}
		if call(t, b.Handler, http.MethodGet, "/api/delivery/inbox", "", &inbox) != http.StatusOK {
			continue
		}
		for _, h := range inbox.Held {
			var op struct {
				Actions []string `json:"actions"`
			}
			call(t, b.Handler, http.MethodGet, "/api/delivery/operations/"+h.Namespace+"/"+h.Name, "", &op)
			offered := false
			for _, a := range op.Actions {
				offered = offered || a == string(delivery.Approve) || a == string(delivery.AcceptUnknown)
			}
			if !offered {
				continue
			}
			var steps struct {
				Steps []dashboard.StepEvaluation `json:"steps"`
			}
			call(t, b.Handler, http.MethodGet, "/api/delivery/steps?"+url.Values{"namespace": {h.Namespace}, "operation": {h.Name}}.Encode(), "", &steps)
			for _, s := range steps.Steps {
				for _, g := range s.Gates {
					if !g.In {
						continue
					}
					seen++
					if delivery.StepGateAfterRelease(g.Type) && g.Result == dashboard.StepNotRun {
						t.Errorf("%s %s/%s: %s is judged after release but listed on the way in as not run", f.name, h.Namespace, h.Name, g.Type)
					}
					if g.Verdict == delivery.KindUnknown && g.Type != dashboard.GateTypePerson && !g.Accept {
						t.Errorf("%s %s/%s: %s reads Unknown (%s: %s) and the decision does not ask a person to accept it", f.name, h.Namespace, h.Name, g.Type, g.Result, g.Reason)
					}
					if g.Result == dashboard.StepUnknown && !strings.HasPrefix(g.Reason, "Unknown: ") {
						t.Errorf("%s %s/%s: %s is Unknown and its reason does not say so in words: %q", f.name, h.Namespace, h.Name, g.Type, g.Reason)
					}
				}
			}
		}
	}
	if seen == 0 {
		t.Fatal("no demo fixture offers a decision with gates: the test holds nothing")
	}
}
