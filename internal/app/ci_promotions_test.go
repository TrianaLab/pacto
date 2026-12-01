package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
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

// TestRegistryLadder: the ladder the verified target snapshots carry wins
// over the cluster read; none falls back to it; clusters whose ladders
// differ leave the ladder unread.
func TestRegistryLadder(t *testing.T) {
	prod := delivery.EnvironmentsView{Declared: []delivery.LadderRung{{Name: "production", Upstream: "dev"}, {Name: "dev"}}}
	qa := delivery.EnvironmentsView{Declared: prod.Declared, Confirmed: []delivery.LadderRung{{Name: "qa"}}}
	cluster := ladderOf(qa, nil)
	if registryLadder(nil, nil) != nil {
		t.Fatal("no snapshot and no cluster read a ladder")
	}
	for name, c := range map[string]struct {
		ladders map[string]delivery.EnvironmentsView
		want    delivery.EnvironmentsView
		err     string
	}{
		"fallback": {nil, qa, ""},
		"one":      {map[string]delivery.EnvironmentsView{snapA: prod}, prod, ""},
		"same":     {map[string]delivery.EnvironmentsView{snapA: prod, snapB: prod}, prod, ""},
		"differ": {map[string]delivery.EnvironmentsView{snapA: prod, snapB: qa}, delivery.EnvironmentsView{},
			"the target snapshots of clusters " + snapA + ", " + snapB + " carry different installation ladders"},
	} {
		v, err := registryLadder(c.ladders, cluster)(t.Context())
		if !reflect.DeepEqual(v, c.want) || (err == nil) != (c.err == "") || (err != nil && err.Error() != c.err) {
			t.Errorf("%s: %+v %v", name, v, err)
		}
	}
}

// TestTargetSnapshotCarriesTheLadder: only a fresh snapshot a key scoped to
// its cluster verified hands its ladder to pacto ci; an unverified, unscoped
// or stale one, and one with no ladder, hand none.
func TestTargetSnapshotCarriesTheLadder(t *testing.T) {
	t.Parallel()
	view := delivery.EnvironmentsView{Declared: []delivery.LadderRung{{Name: "production", Upstream: "dev"}, {Name: "dev"}}}
	e := newSnapEnv(t)
	fresh := ledgerSnapshot(snapA, snapNow)
	fresh.Ladder = &view
	stale := ledgerSnapshot(snapB, snapNow.Add(-delivery.TargetSnapshotFreshness-time.Minute))
	stale.Ladder = &view
	e.push(t, e.key, snapA, fresh)
	e.push(t, e.key, snapB, stale)
	bare := filepath.Join(t.TempDir(), "recorder.pub.pem")
	_ = os.WriteFile(bare, []byte(e.pub), 0o600)
	for name, c := range map[string]struct {
		trust string
		want  map[string]delivery.EnvironmentsView
	}{
		"scoped":     {trustFile(t, e.scoped("rec", snapA, snapB)), map[string]delivery.EnvironmentsView{snapA: view}},
		"unscoped":   {bare, map[string]delivery.EnvironmentsView{}},
		"unverified": {"", map[string]delivery.EnvironmentsView{}},
	} {
		opts := snapOpts(c.trust, "oci://"+e.repo)
		opts.ladders = map[string]delivery.EnvironmentsView{}
		if _, err := (&Service{}).targetSnapshotSources(t.Context(), opts); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(opts.ladders, c.want) {
			t.Errorf("%s: %+v", name, opts.ladders)
		}
	}
	// No ladders map reads the snapshots as before.
	if _, err := (&Service{}).targetSnapshotSources(t.Context(), snapOpts(trustFile(t, e.scoped("rec", snapA)), "oci://"+e.repo)); err != nil {
		t.Fatal(err)
	}
}
