package delivery

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// wavesIn is a promote of dB into prod/payments-c, one of three Stages of
// payments in prod (a, b, c by key), with gate g and peers a and b in the
// given statuses.
func wavesIn(t *testing.T, g *WavesGate, a, b StageStatus) PlanInput {
	t.Helper()
	from, to := minorSides()
	in := planIn(t, from, to)
	in.Stage.Gates.Waves = g
	in.Namespace, in.Name = "prod", "payments-c"
	peer := func(name string, st StageStatus) StageObject {
		return StageObject{Metadata: ObjectMeta{Namespace: "prod", Name: name}, Spec: in.Stage, Status: st}
	}
	other := in.Stage
	other.Service.Name = "orders"
	in.Stages = []StageObject{peer("payments-b", b), peer("payments-a", a), {Metadata: ObjectMeta{Namespace: "prod", Name: "orders"}, Spec: other}}
	return in
}

func verifiedAt(at time.Time) StageStatus {
	return StageStatus{Verified: []string{dB}, VerifiedAt: at.UTC().Format(time.RFC3339)}
}

func TestWavesGateOffWhenUnset(t *testing.T) {
	p := PlanFor(context.Background(), wavesIn(t, nil, StageStatus{}, StageStatus{}))
	if p.Waves != nil || slices.ContainsFunc(p.Verdicts, func(v Verdict) bool { return v.Gate == GateWaves }) || p.Predicted != PredictProceeds {
		t.Fatalf("an ungated Stage plans no waves: %+v", p)
	}
}

func TestWavesGateFirstWaveGoes(t *testing.T) {
	in := wavesIn(t, &WavesGate{Waves: 3, Sizes: []string{"1", "50%"}}, StageStatus{}, StageStatus{})
	in.Name = "payments-0" // sorts first
	p := PlanFor(context.Background(), in)
	v := verdict(t, p, GateWaves)
	if v.Result != Pass || v.Citation["wave"] != "1" || p.Predicted != PredictProceeds || p.Waves == nil || p.Waves.Current != 1 {
		t.Fatalf("the first wave goes: %+v %+v", v, p.Waves)
	}
	// 3 targets: 1, then 50% (2), then all.
	sizes := []int{}
	for _, w := range p.Waves.Waves {
		sizes = append(sizes, len(w.Stages))
	}
	if !reflect.DeepEqual(sizes, []int{1, 1, 1}) {
		t.Fatalf("waves of 3 targets: %v", sizes)
	}
}

func TestWavesGateWaitsForEarlierWave(t *testing.T) {
	in := wavesIn(t, &WavesGate{Waves: 2}, verifiedAt(now), StageStatus{})
	p := PlanFor(context.Background(), in)
	v := verdict(t, p, GateWaves)
	if v.Result != Unknown || v.Citation["code"] != string(refusal.WavePending) || p.Predicted != PredictWaits || p.Floor.Human {
		t.Fatalf("a later wave waits while an earlier Stage has not verified: %+v %s %+v", v, p.Predicted, p.Floor)
	}
	if p.Waves.Current != 2 || len(p.Waves.Waves) != 2 || p.Waves.Waves[0].State != WaveStatePending ||
		!reflect.DeepEqual(p.Waves.Waves[0].Stages, []WaveTarget{{"prod/payments-a", WaveStateVerified}, {"prod/payments-b", WaveStatePending}}) {
		t.Fatalf("the plan shows the waves and the current one: %+v", p.Waves)
	}
	if !slices.ContainsFunc(p.Conflicts, func(c string) bool { return strings.HasPrefix(c, "WavePending: pacto.waves: 1 of 2 Stages") }) {
		t.Fatalf("the conflict says what it waits for: %v", p.Conflicts)
	}
}

func TestWavesGatePassesOnceEarlierWavesVerified(t *testing.T) {
	p := PlanFor(context.Background(), wavesIn(t, &WavesGate{Waves: 2}, verifiedAt(now), verifiedAt(now)))
	if v := verdict(t, p, GateWaves); v.Result != Pass || v.Citation["wave"] != "2" || v.Citation["waves"] != "2" || p.Predicted != PredictProceeds {
		t.Fatalf("every earlier Stage verified: %+v %s", v, p.Predicted)
	}
}

func TestWavesGateWait(t *testing.T) {
	g := &WavesGate{Waves: 2, Wait: "30m"}
	p := PlanFor(context.Background(), wavesIn(t, g, verifiedAt(now.Add(-time.Hour)), verifiedAt(now.Add(-10*time.Minute))))
	v := verdict(t, p, GateWaves)
	if v.Citation["code"] != string(refusal.WavePending) || v.Citation["until"] != now.Add(20*time.Minute).UTC().Format(time.RFC3339) || p.Predicted != PredictWaits {
		t.Fatalf("the wave waits after the newest earlier verification: %+v", v)
	}
	p = PlanFor(context.Background(), wavesIn(t, g, verifiedAt(now.Add(-time.Hour)), verifiedAt(now.Add(-31*time.Minute))))
	if v := verdict(t, p, GateWaves); v.Result != Pass {
		t.Fatalf("the wait passed: %+v", v)
	}
	p = PlanFor(context.Background(), wavesIn(t, g, verifiedAt(now), StageStatus{Verified: []string{dB}}))
	if v := verdict(t, p, GateWaves); v.Citation["code"] != string(refusal.WavesUnknown) || p.Floor.Decision != AcceptUnknown {
		t.Fatalf("a verification time not recorded is unknown, never a pass: %+v %+v", v, p.Floor)
	}
	in := wavesIn(t, g, verifiedAt(now.Add(-time.Hour)), verifiedAt(now.Add(-time.Hour)))
	in.Now = time.Time{}
	if v := verdict(t, PlanFor(context.Background(), in), GateWaves); v.Citation["code"] != string(refusal.WavesUnknown) || !strings.Contains(v.Message, "no clock") {
		t.Fatalf("a wait with no clock is unknown: %+v", v)
	}
}

// TestSplitWavesDropsAnEmptyWave: two cuts at the same place make one wave,
// and a Stage in none of them is in wave 0.
func TestSplitWavesDropsAnEmptyWave(t *testing.T) {
	in := wavesIn(t, &WavesGate{Waves: 2}, StageStatus{}, StageStatus{})
	targets := in.Stages[:2]
	plan := splitWaves(in, targets, "prod/payments-b", []int{1, 1, 2})
	if len(plan.Waves) != 2 || plan.Current != 1 || waveOf(plan, "prod/nowhere") != 0 {
		t.Fatalf("%+v", plan)
	}
}

func TestWavesGateFailedWaveHoldsForAPerson(t *testing.T) {
	p := PlanFor(context.Background(), wavesIn(t, &WavesGate{Waves: 2}, verifiedAt(now), StageStatus{FailedDigests: []string{dB}}))
	v := verdict(t, p, GateWaves)
	if v.Citation["code"] != string(refusal.WaveFailed) || p.Predicted != PredictHeld || p.Floor.Decision != Approve ||
		!strings.Contains(p.Question, "prod/payments-b") || p.Waves.Waves[0].State != WaveStateFailed {
		t.Fatalf("a failed wave holds the next for a person: %+v %s %+v %q", v, p.Predicted, p.Floor, p.Question)
	}
}

func TestWavesGateUnknownHolds(t *testing.T) {
	in := wavesIn(t, &WavesGate{Waves: 2}, StageStatus{}, StageStatus{})
	in.StagesErr = errors.New("forbidden")
	p := PlanFor(context.Background(), in)
	if v := verdict(t, p, GateWaves); v.Citation["code"] != string(refusal.WavesUnknown) || p.Predicted != PredictHeld || p.Floor.Decision != AcceptUnknown {
		t.Fatalf("Stages that could not be listed hold for a person: %+v %s", v, p.Predicted)
	}
	for _, g := range []WavesGate{{Waves: 0}, {Waves: 3, Sizes: []string{"1"}}, {Waves: 2, Sizes: []string{"x"}}, {Waves: 2, Wait: "soon"}} {
		v, _ := wavesVerdict(wavesIn(t, &g, StageStatus{}, StageStatus{}), g)
		if v.Result != Unknown || v.Citation["code"] != string(refusal.WavesUnknown) {
			t.Errorf("%+v: %+v", g, v)
		}
	}
}

func TestWaveCuts(t *testing.T) {
	for _, c := range []struct {
		g     WavesGate
		total int
		want  []int
	}{
		{WavesGate{Waves: 1}, 5, []int{5}},
		{WavesGate{Waves: 3}, 8, []int{3, 6, 8}},
		{WavesGate{Waves: 3, Sizes: []string{"1", "25%"}}, 20, []int{1, 5, 20}},
		{WavesGate{Waves: 3, Sizes: []string{"10", "2"}}, 4, []int{4, 4, 4}},
		{WavesGate{Waves: 4}, 2, []int{1, 1, 2, 2}},
	} {
		if got, err := waveCuts(c.g, c.total); err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%+v over %d: %v %v, want %v", c.g, c.total, got, err, c.want)
		}
	}
}

func TestDeclaredProgressiveGateRunsTheWaves(t *testing.T) {
	in := wavesIn(t, nil, verifiedAt(now), StageStatus{})
	in.DeclaredGates = []DeclaredGate{{Name: "waves", Ref: gatesRef, Values: map[string]any{"type": "progressive", "waves": 2}}}
	p := PlanFor(context.Background(), in)
	if v := verdict(t, p, "waves"); v.Citation["code"] != string(refusal.WavePending) || p.Predicted != PredictWaits || p.Waves == nil {
		t.Fatalf("a declared progressive gate waits like pacto.waves: %+v %s", v, p.Predicted)
	}
	in = wavesIn(t, nil, verifiedAt(now), StageStatus{FailedDigests: []string{dB}})
	in.DeclaredGates = []DeclaredGate{{Name: "waves", Values: map[string]any{"type": "progressive", "waves": 2.0}}}
	if p := PlanFor(context.Background(), in); p.Floor.Decision != Approve || p.Predicted != PredictHeld {
		t.Fatalf("a declared failed wave asks a person to approve: %+v", p.Floor)
	}
	in = wavesIn(t, nil, verifiedAt(now), verifiedAt(now))
	in.DeclaredGates = []DeclaredGate{{Name: "waves", Values: map[string]any{"type": "progressive", "waves": 2, "budget": 20}}}
	p = PlanFor(context.Background(), in)
	if v := verdict(t, p, "waves"); v.Result != Unknown || p.Floor.Decision != AcceptUnknown {
		t.Fatalf("an error budget Pacto did not read is unknown, never a pass: %+v", v)
	}
}

func TestVerifiedAtStampedOnVerify(t *testing.T) {
	at := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	var s StageStatus
	ApplyEffects(&s, "op", "uid", promote(dA, dB), OperationStatus{}, Conclusion{Outcome: Succeeded, Verification: Verified, At: at})
	if s.VerifiedAt != "2026-12-04T12:00:00Z" || !slices.Contains(s.Verified, dB) {
		t.Fatalf("a verified promote stamps VerifiedAt: %+v", s)
	}
	ApplyEffects(&s, "op2", "uid2", promote(dB, dA), OperationStatus{}, Conclusion{Outcome: Succeeded, Verification: Unverified, At: at.Add(time.Hour)})
	if s.VerifiedAt != "2026-12-04T12:00:00Z" {
		t.Fatalf("an unverified conclusion keeps VerifiedAt: %+v", s)
	}
}

func TestWaveCodesAreCatalogCodes(t *testing.T) {
	for _, c := range []refusal.Code{refusal.WavePending, refusal.WaveFailed, refusal.WavesUnknown} {
		if e, ok := refusal.Lookup(c); !ok || e.Next == "" || e.MCP == "" {
			t.Errorf("%s: %+v", c, e)
		}
	}
}

// Stages other member clusters record join the waves, every Stage keyed by
// its cluster so each cluster splits them alike: here this cluster (home)
// sorts after c1, whose Stage has not verified, so it waits; a peer read
// that failed, or an unknown home cluster, holds for a person.
func TestWavesGateReadsPeerStagesOfOtherClusters(t *testing.T) {
	in := wavesIn(t, &WavesGate{Waves: 3}, verifiedAt(now), verifiedAt(now))
	in.Stages = nil
	in.Place.Cluster = "home"
	in.PeerStages = []StageObject{
		{Metadata: ObjectMeta{Cluster: "c1", Namespace: "prod", Name: "payments"}, Spec: in.Stage},
		{Metadata: ObjectMeta{Cluster: "zz", Namespace: "prod", Name: "payments"}, Spec: in.Stage, Status: verifiedAt(now)},
	}
	p := PlanFor(context.Background(), in)
	if v := verdict(t, p, GateWaves); v.Citation["code"] != string(refusal.WavePending) || p.Waves.Current != 2 ||
		!reflect.DeepEqual(p.Waves.Waves[0].Stages, []WaveTarget{{"c1/prod/payments", WaveStatePending}}) ||
		!reflect.DeepEqual(p.Waves.Waves[1].Stages, []WaveTarget{{"home/prod/payments-c", WaveStatePending}}) {
		t.Fatalf("a peer of an earlier wave holds this one: %+v %+v", v, p.Waves)
	}
	in.PeerStages[0].Status = verifiedAt(now)
	if v := verdict(t, PlanFor(context.Background(), in), GateWaves); v.Result != Pass {
		t.Fatalf("once the peers of earlier waves verified, the wave goes: %+v", v)
	}
	in.PeerStagesErr = errors.New("c1/prod/payments: the stream is not whole")
	if v := verdict(t, PlanFor(context.Background(), in), GateWaves); v.Citation["code"] != string(refusal.WavesUnknown) || !strings.Contains(v.Message, "other clusters") {
		t.Fatalf("an unread peer is unknown: %+v", v)
	}
	in.PeerStagesErr, in.Place.Cluster = nil, ""
	if v := verdict(t, PlanFor(context.Background(), in), GateWaves); v.Citation["code"] != string(refusal.WavesUnknown) || !strings.Contains(v.Message, "uid is unknown") {
		t.Fatalf("a cluster that cannot name itself cannot place itself: %+v", v)
	}
}

// Stages of the service in the environment that declare other waves, or
// none, are named on the verdict with WAVES_MISMATCH; the verdict itself
// still judges the Stage's own waves.
func TestWavesGateNotesStagesThatDeclareOtherWaves(t *testing.T) {
	g := &WavesGate{Waves: 2, Wait: "10m"}
	in := wavesIn(t, g, verifiedAt(now), verifiedAt(now))
	in.Now = now.Add(time.Hour)
	in.Stages[0].Spec.Gates.Waves, in.Stages[1].Spec.Gates.Waves = &WavesGate{Waves: 2, Wait: "10m"}, &WavesGate{Waves: 2, Wait: "10m"}
	if v := verdict(t, PlanFor(context.Background(), in), GateWaves); v.Citation["note"] != "" || v.Result != Pass {
		t.Fatalf("matching waves note nothing: %+v", v)
	}
	in.Stages[0].Spec.Gates.Waves = &WavesGate{Waves: 3}
	in.Stages[1].Spec.Gates.Waves = nil
	v := verdict(t, PlanFor(context.Background(), in), GateWaves)
	if v.Citation["note"] != string(refusal.WavesMismatch) || v.Result != Pass || !strings.Contains(v.Message, "prod/payments-a, prod/payments-b declare other waves") {
		t.Fatalf("differing waves are noted: %+v", v)
	}
	if _, ok := refusal.Lookup(refusal.WavesMismatch); !ok {
		t.Fatal("the note is catalogued")
	}
}
