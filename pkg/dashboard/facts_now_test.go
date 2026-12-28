package dashboard

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
)

// TestNowFactsAreTheRoutesLists (convergence round 3, items 7, 11 and 12): Delivery Now's Waiting and Moving now are
// served facts whose rows are the lists the routes answer, keyed as the page draws them: the inbox's failed changes and
// asks, the held and blocked steps, and the environments answer's moving changes that wait for nobody.
func TestNowFactsAreTheRoutesLists(t *testing.T) {
	f := thawed(sampleCluster("acme:team-checkout"))
	f.stages = append(f.stages, stage("other", "unpaused", "orphan", delivery.StageStatus{}))
	base := startDeliveryWith(t, f, Options{Fleet: ownedFleet(t), Auth: (&authed{state: AuthState{SignedIn: true}}).auth(false, true)}, true, nil)
	var a facts.Answer
	getJSON(t, base+"/api/facts?rows=-1&keys=delivery.waiting,delivery.moving", http.StatusOK, &a)
	expect(t, len(a.Facts) == 2 && a.Facts[0].Known && a.Facts[1].Known && a.Facts[0].Unit == "change" && a.Facts[1].Unit == "change", "facts: %+v", a.Facts)
	waiting, moving := a.Facts[0], a.Facts[1]
	// every failed change the inbox lists, and every Stage its held steps hold that no failed change stands for
	_, inbox := call(t, http.MethodGet, base+"/api/delivery/inbox", nil)
	var want []string
	taken := map[string]bool{}
	for _, e := range inbox["errored"].([]any) {
		m := e.(map[string]any)
		want = append(want, m["namespace"].(string)+"/"+m["name"].(string))
		taken[m["namespace"].(string)+"/"+m["stage"].(string)] = true
	}
	_, held := stepsOfRead(t, base, "held=true")
	for _, x := range held {
		s := x.(map[string]any)
		if at := s["namespace"].(string) + "/" + s["stage"].(string); s["held"] == true && !taken[at] {
			want = append(want, s["condition"].(string)+":"+at)
		}
	}
	expect(t, len(want) > 0, "the fixture stops nothing: nothing compared")
	for _, k := range want {
		expect(t, slices.Contains(waiting.Rows, k), "waiting %v lacks %s", waiting.Rows, k)
	}
	expect(t, waiting.Total == len(waiting.Rows), "the total is its rows: %+v", waiting)
	// Moving now: the environments answer's moving changes that wait for nobody, by operation
	_, env := call(t, http.MethodGet, base+"/api/delivery/environments", nil)
	var mv []string
	for _, x := range env["moving"].([]any) {
		m := x.(map[string]any)
		if m["state"] != "waiting" {
			mv = append(mv, m["namespace"].(string)+"/"+m["name"].(string))
		}
	}
	slices.Sort(mv)
	got := slices.Clone(moving.Rows)
	slices.Sort(got)
	expect(t, slices.Equal(got, mv), "moving %v, the environments answer's %v", got, mv)
	_, counted := env["movingTotal"]
	expect(t, !counted, "the environments answer keeps no count of its own: %v", env)
}

// TestNowFactReadsFail: a read Waiting or VerifiedToday makes that fails is the fact's error, never a figure.
func TestNowFactReadsFail(t *testing.T) {
	f := thawed(sampleCluster("acme:team-checkout"))
	base := startDeliveryWith(t, f, Options{Fleet: ownedFleet(t), Auth: (&authed{state: AuthState{SignedIn: true}}).auth(false, true)}, true, nil)
	// verified today: the History route's own changes into the environment, read and answered (none in this fixture)
	var a facts.Answer
	getJSON(t, base+"/api/facts?keys=environment.verifiedToday&object=prod", http.StatusOK, &a)
	expect(t, len(a.Facts) == 1 && a.Facts[0].Known, "verified today: %+v", a.Facts)
	boom := errors.New("down")
	for _, c := range []struct {
		name string
		set  func()
	}{
		{"history", func() {
			factHistory = func(*Server, context.Context, *historyInput) (*historyOutput, error) { return nil, boom }
		}},
		{"steps", func() {
			factStepsRead = func(*Server, context.Context, *stepsInput) (*stepsOutput, error) { return nil, boom }
		}},
	} {
		h, st := factHistory, factStepsRead
		c.set()
		key := map[string]string{"history": "environment.verifiedToday&object=prod", "steps": "delivery.waiting"}[c.name]
		code, body := call(t, http.MethodGet, base+"/api/facts?keys="+key, nil)
		factHistory, factStepsRead = h, st
		fs, _ := body["facts"].([]any)
		known := len(fs) == 1 && fs[0].(map[string]any)["known"] == true
		expect(t, code != http.StatusOK || !known, "%s failing still answers a figure: %d %v", c.name, code, body)
	}
}
