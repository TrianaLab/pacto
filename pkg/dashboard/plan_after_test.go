package dashboard

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// TestPlanAfter: the step after a change is decided here, one per case: a
// draft to a team is its review, a draft a signer accepts is a review with
// no team, a service's new version is delivered next, anything else is done.
func TestPlanAfter(t *testing.T) {
	for _, c := range []struct {
		to     string
		signer bool
		kind   block.Kind
		ver    string
		want   PlanAfter
	}{
		{"platform", true, block.KindService, "1.0.0", PlanAfter{Code: "review", Team: "platform", Text: "Team platform reviews it in their Review: nothing changes until they publish it."}},
		{"", true, block.KindService, "1.0.0", PlanAfter{Code: "review", Text: afterSignerText}},
		{"", false, block.KindService, "1.0.0", PlanAfter{Code: "deliver", Service: "pay", Version: "1.0.0", Text: "Deliver pay 1.0.0. " + afterDeliverText}},
		{"", false, block.KindService, "", PlanAfter{Code: "none", Text: afterNoneText}},
		{"", false, block.KindOffering, "1.0.0", PlanAfter{Code: "none", Text: afterNoneText}},
	} {
		if got := planAfter(c.to, c.signer, c.kind, "pay", c.ver); *got != c.want {
			t.Errorf("%+v: got %+v", c, *got)
		}
	}
}

// TestPlanAfterServed: every plan a Review reads carries its after: a
// publish the writer refuses goes to the owner as a draft, a service the
// caller publishes is done, an ask waits in its owner's Review, and a
// declaration a host cannot sign is a draft a person who may sign accepts.
func TestPlanAfterServed(t *testing.T) {
	_, _, w, o := draftHost(t)
	o.BlockWrites = permWriter{w}
	base := serveOptions(t, o)
	var pl BlockPlan
	postJSON(t, base+"/api/block/plan", BlockChangeInput{Kind: "offering", Name: "pg", Edit: map[string]any{"summary": "x"}}, http.StatusOK, &pl)
	expect(t, pl.After != nil && pl.After.Code == "review" && pl.After.Team == "platform", "offering after = %+v", pl.After)
	postJSON(t, base+"/api/block/plan", BlockChangeInput{Kind: "service", Name: "pay", Start: map[string]any{"workload": "pay"}}, http.StatusOK, &pl)
	expect(t, pl.After != nil && pl.After.Code != "review", "service after = %+v", pl.After)
	var d DeclareAnswer
	postJSON(t, claimServer(t, nil, &fakeDeclarer{write: true})+"/api/fleet/declare", map[string]any{"serviceKey": "external:stripe"}, http.StatusOK, &d)
	expect(t, d.After != nil && *d.After == PlanAfter{Code: "review", Text: afterSignerText}, "declare after = %+v", d.After)
}

// TestGateBlockLabel: a gate block's row carries its label, the server's
// one wording (facts.GateLabel), so no page tells a made name from a given
// one; any other block carries none.
func TestGateBlockLabel(t *testing.T) {
	gate := func(name string) block.Block {
		return block.Block{Kind: block.KindPolicy, Name: name, Files: map[string][]byte{"policy.yaml": []byte("type: window\n")}}
	}
	for name, want := range map[string]string{"window-into-prod": "the change window gate", "freeze-friday": "the change window gate freeze-friday"} {
		if got := blockViewOf(gate(name)).Label; got != want {
			t.Errorf("%s: label %q, want %q", name, got, want)
		}
	}
	if got := blockViewOf(block.Block{Kind: block.KindOffering, Name: "pg"}).Label; got != "" {
		t.Errorf("offering label %q", got)
	}
}

// TestDraftToAsksTheOneDecision: a person on another team publishing what
// team platform owns sends it to team platform as a draft by the one
// decision (facts.MayOf), with no writer refusal; their own team's object is
// theirs unless the writer's own check refuses it, and nobody receives what
// no team owns.
func TestDraftToAsksTheOneDecision(t *testing.T) {
	_, _, _, o := draftHost(t)
	s := NewServer(o)
	got := map[string]string{}
	h := o.Auth.Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		for _, owner := range []string{"platform", "payments", ""} {
			got[owner] = s.draftTo(r.Context(), owner, "publish", false)
		}
		got["refused"] = s.draftTo(r.Context(), "payments", "publish", true)
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if got["platform"] != "platform" || got["payments"] != "" || got[""] != "" || got["refused"] != "payments" {
		t.Errorf("draftTo = %v", got)
	}
}
