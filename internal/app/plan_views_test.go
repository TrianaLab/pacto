package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestBlockPlanView: the view carries what the engine saw (the declare
// plan's pull request among it) and the plan's files as text; nothing seen
// carries none of it.
func TestBlockPlanView(t *testing.T) {
	p := block.Plan{Kind: block.KindService, Name: "orders", Files: map[string][]byte{"pacto.yaml": []byte("x")}}
	pr := &PRPlan{}
	v := BlockPlanView(p, &BlockSeen{DeclarePlan: &DeclarePlan{Version: "1.0.0", PullRequest: pr}})
	if v.Declare == nil || v.PullRequest != pr || v.Files["pacto.yaml"] != "x" {
		t.Fatalf("%+v", v)
	}
	// An engine plan refused before it planned a version is left out, and a
	// refused plan names no intent and no next step (cold test r12, r13 B2).
	refused := block.Plan{Kind: block.KindService, Name: "orders", IntentDigest: "sha256:i", Refusals: []refusal.Refusal{*refusal.New(refusal.ServiceExists, "orders", "taken")}}
	v = BlockPlanView(refused, &BlockSeen{DeclarePlan: &DeclarePlan{Service: "orders", PullRequest: pr}, AcceptPlan: &AcceptPlan{}})
	if v.Declare != nil || v.Accept != nil || v.PullRequest != nil || v.IntentDigest != "" || v.Next != nil {
		t.Fatalf("%+v", v)
	}
	if v := BlockPlanView(block.Plan{Name: "orders"}, nil); v.Declare != nil || v.PullRequest != nil || v.Files != nil {
		t.Fatalf("%+v", v)
	}
}

// TestPlanPeerStages: no joins reads no peers; a member plans no waves of
// its own; a list read only partly is an error; and a hub reads the Stages
// its approved members record (none here: the member lists no stream).
func TestPlanPeerStages(t *testing.T) {
	t.Parallel()
	e := newJoinEnv(t, capabilities.ReferrersNative)
	if e.svc.PlanPeerStages(nil) != nil {
		t.Fatal("no joins read peers")
	}
	svc := delivery.ServiceRef{Name: "payments"}
	member := e.opts()
	member.Resolve = func(context.Context) (JoinOptions, error) { return JoinOptions{Member: true}, nil }
	if _, err := e.svc.PlanPeerStages(&member)(t.Context(), svc, "prod"); !errors.Is(err, errMemberPeers) {
		t.Fatalf("member: %v", err)
	}
	partial := e.opts()
	partial.Resolve = func(context.Context) (JoinOptions, error) { return JoinOptions{}, errors.New("no detection") }
	if _, err := e.svc.PlanPeerStages(&partial)(t.Context(), svc, "prod"); err == nil || !strings.Contains(err.Error(), "read only partly") {
		t.Fatalf("partial: %v", err)
	}
	m := newMember(memberA, "eu-prod")
	e.publish(t, m, m.key, snapNow)
	e.decide(t, m, delivery.JoinApprove)
	hub := e.opts()
	if got, err := e.svc.PlanPeerStages(&hub)(t.Context(), svc, "prod"); err != nil || len(got) != 0 {
		t.Fatalf("hub: %+v %v", got, err)
	}
}

// TestClientPlanErrorBudgetAndPeers: a client reads the budget the promoter
// recorded when its source matches, and any other is unknown; it reads the
// peers' Stages only through the reader it is given.
func TestClientPlanErrorBudgetAndPeers(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	p := planSources{d: &Delivery{Now: func() time.Time { return now }}}
	stage := delivery.StageObject{Spec: delivery.StageSpec{Service: delivery.ServiceRef{Name: "payments"}, Environment: "prod"}}
	stage.Status.ErrorBudget = &delivery.ErrorBudget{Source: "mira", Completeness: "complete"}
	if b := p.ErrorBudget(t.Context(), stage, "mira"); b.Source != "mira" {
		t.Fatalf("recorded: %+v", b)
	}
	for _, source := range []string{"other", ""} {
		s := stage
		if source == "" {
			s.Status.ErrorBudget = nil
		}
		b := p.ErrorBudget(t.Context(), s, source)
		if b.Completeness != delivery.BudgetUnknown || (source != "" && !strings.Contains(b.Why, "from other")) {
			t.Fatalf("%q: %+v", source, b)
		}
	}
	if got, err := p.PeerStages(t.Context(), stage); err != nil || got != nil {
		t.Fatal(got, err)
	}
	p.d.PeerStages = func(context.Context, delivery.ServiceRef, string) ([]delivery.StageObject, error) {
		return []delivery.StageObject{stage}, nil
	}
	if got, err := p.PeerStages(t.Context(), stage); err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
}

// TestInstallationUnreadCluster: a cluster whose identity cannot be read
// gives no facts.
func TestInstallationUnreadCluster(t *testing.T) {
	svc, _ := touchedWorld(t)
	if f := svc.installation(t.Context()); f.Producers != nil || f.Profile != "" {
		t.Fatalf("%+v", f)
	}
}
