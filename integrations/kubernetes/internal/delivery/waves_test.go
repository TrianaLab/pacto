package delivery

import (
	"context"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestPromoterMovesThroughWaves: a promote into a Stage of the second wave
// waits while the first wave's Stage has not verified the version, moves
// once it has, records the pacto.waves verdict on the operation and, on
// verifying, stamps the Stage's verifiedAt for the wave after it.
func TestPromoterMovesThroughWaves(t *testing.T) {
	e := baseEnv(t, nil)
	s := e.getStage()
	s.Spec.Gates.Waves = &delivery.WavesGate{Waves: 2}
	must(t, e.c.Update(context.Background(), s))
	canary := stageObj(dA)
	canary.Name, canary.Spec.ApplyRef.Name = "payments-canary", "payments-canary"
	e.create(canary)
	op := opObj("p1", delivery.TypePromote, dA, dB, bot)
	op.Spec.IntentDigest = delivery.IntentDigest(op.Spec, s.Spec)
	e.create(op)
	o := e.drive("p1")
	if o.Status.Applied || o.Status.Reason != reasonWaiting || !strings.Contains(o.Status.Message, string(refusal.WavePending)) {
		t.Fatalf("the second wave waits for the first: %s %v %q", o.Status.Phase, o.Status.Applied, o.Status.Message)
	}
	if w := o.Status.Plan.Waves; w == nil || w.Current != 2 || len(w.Waves) != 2 || w.Waves[0].Stages[0].Stage != ns+"/payments-canary" {
		t.Fatalf("the plan shows the waves: %+v", o.Status.Plan.Waves)
	}
	canary.Status.Verified, canary.Status.VerifiedAt = append(canary.Status.Verified, dB), ts(e.now)
	must(t, e.c.Status().Update(context.Background(), canary))
	o = e.drive("p1")
	if !o.Status.Applied || e.ociDigest("payments") != dB {
		t.Fatalf("the first wave verified, so the second moves: %s %q", o.Status.Phase, o.Status.Message)
	}
	if v := verdictOf(o.Status.Verdicts, delivery.GateWaves); v.Result != delivery.Pass || v.Citation["wave"] != "2" {
		t.Fatalf("the operation records the waves verdict: %+v", v)
	}
	e.apply(dB)
	e.drive("p1")
	e.evaluate(c2, "Compliant")
	wantOutcome(t, e.drive("p1"), delivery.Succeeded, "Verified")
	if got := e.getStage().Status.VerifiedAt; got != ts(e.now) {
		t.Fatalf("a verified promote stamps verifiedAt: %q, want %q", got, ts(e.now))
	}
}
