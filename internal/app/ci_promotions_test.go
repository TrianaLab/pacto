package app

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/internal/ci"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/impact"
)

// promotionsPlan is a plan with one changed and one unchanged row.
func promotionsPlan(gate string, readiness *ci.ReadinessDelta) *ci.Plan {
	return &ci.Plan{Rows: []ci.Row{
		{Service: "payments", Changed: "yes", Impact: ci.Impact{Gate: gate}, Readiness: readiness},
		{Service: "ledger", Changed: "no", Impact: ci.Impact{Gate: impact.GateClear}},
	}}
}

func ladderOf(v delivery.EnvironmentsView, err error) func(context.Context) (delivery.EnvironmentsView, error) {
	return func(context.Context) (delivery.EnvironmentsView, error) { return v, err }
}

// envNames are the environments of a row's promotions.
func envNames(prs []ci.Promotion) []string {
	var out []string
	for _, p := range prs {
		out = append(out, p.Environment)
	}
	return out
}

// TestPromotionsInLadderOrder: the registry-fed rungs first, each rung
// after its upstream, a confirmed rung beside the declared ones, a
// duplicate once, a cycle left out; a contract's declared environments
// narrow the ladder, outside ones last and retiring ones dropped; only a
// changed row is promoted.
func TestPromotionsInLadderOrder(t *testing.T) {
	v := delivery.EnvironmentsView{
		Declared: []delivery.LadderRung{{Name: "production", Upstream: "staging"}, {Name: "staging", Upstream: "dev"}, {Name: "dev"},
			{Name: "a", Upstream: "b"}, {Name: "b", Upstream: "a"}},
		Confirmed: []delivery.LadderRung{{Name: "qa", Upstream: "dev"}, {Name: "dev", Upstream: "gone"}},
	}
	p := promotionsPlan(impact.GateClear, nil)
	ciPromotions(t.Context(), p, []*contract.Contract{{}, {}}, ladderOf(v, nil), time.Now())
	if got := envNames(p.Rows[0].Promotions); !reflect.DeepEqual(got, []string{"dev", "qa", "staging", "production"}) || p.Rows[1].Promotions != nil {
		t.Fatalf("order %v, unchanged %v", got, p.Rows[1].Promotions)
	}
	if prod := p.Rows[0].Promotions[3]; !prod.Production || len(prod.Gates) != 4 || prod.Gates[2] != (ci.Gate{Name: ci.GateApprovals}) || prod.Gates[3] != (ci.Gate{Name: ci.GateChangeWindow}) || p.Rows[0].Promotions[0].Production {
		t.Fatalf("production %+v", p.Rows[0].Promotions)
	}
	now := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	c := &contract.Contract{Environments: []contract.Environment{{Name: "pr-1", Lifetime: contract.EnvironmentTemporary, Expires: "2026-11-20T00:00:00Z"},
		{Name: "sandbox"}, {Name: "production"}, {Name: "dev"}}}
	p = promotionsPlan(impact.GateClear, nil)
	ciPromotions(t.Context(), p, []*contract.Contract{c, nil}, ladderOf(v, nil), now)
	if got := envNames(p.Rows[0].Promotions); !reflect.DeepEqual(got, []string{"dev", "production", "sandbox"}) {
		t.Fatalf("declared environments %v", got)
	}
	p = promotionsPlan(impact.GateClear, nil)
	ciPromotions(t.Context(), p, []*contract.Contract{nil, nil}, ladderOf(v, nil), now)
	if len(p.Rows[0].Promotions) != 4 {
		t.Fatalf("unreadable contract takes the ladder: %v", p.Rows[0].Promotions)
	}
}

// TestPromotionGateMetOnlyWhenJudged: the impact gate follows the row's
// gate (unverified stays unjudged); production's readiness is met at or
// above the minimum, failed below it and unjudged when either side is not
// declared; the approval and change window rules are never judged.
func TestPromotionGateMetOnlyWhenJudged(t *testing.T) {
	yes, no := true, false
	for _, c := range []struct {
		gate      string
		readiness *ci.ReadinessDelta
		impactMet *bool
		ready     ci.Gate
	}{
		{impact.GateClear, &ci.ReadinessDelta{After: new(70), Min: new(70)}, &yes, ci.Gate{Name: ci.GateReadiness, Detail: "70 ≥ 70", Met: &yes}},
		{impact.GateBlocked, &ci.ReadinessDelta{After: new(60), Min: new(70)}, &no, ci.Gate{Name: ci.GateReadiness, Detail: "60 < 70", Met: &no}},
		{impact.GateUnverified, &ci.ReadinessDelta{After: new(90)}, nil, ci.Gate{Name: ci.GateReadiness, Detail: "not declared"}},
		{impact.GateUnverified, nil, nil, ci.Gate{Name: ci.GateReadiness, Detail: "not declared"}},
	} {
		p := promotionsPlan(c.gate, c.readiness)
		ciPromotions(t.Context(), p, []*contract.Contract{nil, nil}, ladderOf(delivery.EnvironmentsView{Declared: []delivery.LadderRung{{Name: "production"}}}, nil), time.Now())
		got := p.Rows[0].Promotions[0].Gates
		want := []ci.Gate{{Name: ci.GateImpact, Met: c.impactMet}, c.ready, {Name: ci.GateApprovals}, {Name: ci.GateChangeWindow}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s %+v: %+v", c.gate, c.readiness, got)
		}
	}
}

// TestUnreadLadderIsUnknownInThePlan: no reader, a failed read and an
// empty ladder each say why and promote no row; a plan with no changed row
// reads nothing.
func TestUnreadLadderIsUnknownInThePlan(t *testing.T) {
	for _, c := range []struct {
		ladder func(context.Context) (delivery.EnvironmentsView, error)
		want   string
	}{
		{nil, noLadder},
		{ladderOf(delivery.EnvironmentsView{}, errors.New("forbidden")), "forbidden"},
		{ladderOf(delivery.EnvironmentsView{}, nil), "the installation ladder holds no rung"},
	} {
		p := promotionsPlan(impact.GateClear, nil)
		ciPromotions(t.Context(), p, []*contract.Contract{nil, nil}, c.ladder, time.Now())
		if p.PromotionsUnknown != c.want || p.Rows[0].Promotions != nil {
			t.Errorf("%q: %q %+v", c.want, p.PromotionsUnknown, p.Rows[0].Promotions)
		}
	}
	p := &ci.Plan{Rows: []ci.Row{{Changed: "no"}}}
	ciPromotions(t.Context(), p, []*contract.Contract{nil}, func(context.Context) (delivery.EnvironmentsView, error) {
		t.Fatal("ladder read for an unchanged plan")
		return delivery.EnvironmentsView{}, nil
	}, time.Now())
	if p.PromotionsUnknown != "" {
		t.Fatal(p.PromotionsUnknown)
	}
}

// TestFolderContract: an unread folder has no contract.
func TestFolderContract(t *testing.T) {
	c := &contract.Contract{}
	if folderContract(&ciFolder{}) != nil || folderContract(&ciFolder{b: &contract.Bundle{Contract: c}}) != c {
		t.Fatal("folder contract")
	}
}
