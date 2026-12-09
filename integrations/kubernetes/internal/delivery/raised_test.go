package delivery

import (
	"testing"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/goldentest"
	"k8s.io/apimachinery/pkg/types"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// TestRaisedNamesAndIntentDigests (452-R1, operator-07) pins, byte for byte,
// the name and intent digest of every operation the promoter raises for a
// cause (rollback, freeze, step-down) and of a stage-raised promote, so
// sharing how they are built moves neither: a name or digest that moved
// would raise a second operation for a cause that already has one.
func TestRaisedNamesAndIntentDigests(t *testing.T) {
	e := newEnv(t, stageObj(dA))
	stage := e.getStage()
	stage.Status.Stream.Seq = 7
	failed := &dv1.Operation{}
	failed.Namespace, failed.Name, failed.UID = ns, "payments-prod-auto-1", types.UID("uid-1")
	failed.Spec = delivery.OperationSpec{Type: delivery.TypePromote, Params: delivery.Params{From: dA, To: dB}, CorrelationID: "corr"}
	failed.Status.Pointer.Before = dA
	verdict := &delivery.Verdict{Gate: "slo", Result: delivery.Fail, Message: "p99"}
	ctx, policy := t.Context(), e.op.Policy
	if _, err := raiseRollback(ctx, e.c, policy, failed, stage, "slo", verdict); err != nil {
		t.Fatal(err)
	}
	if _, err := raiseFreeze(ctx, e.c, policy, failed, stage, "slo", verdict); err != nil {
		t.Fatal(err)
	}
	if _, err := raiseStepDown(ctx, e.c, policy, failed, stage, "slo", verdict); err != nil {
		t.Fatal(err)
	}
	spec := delivery.OperationSpec{Type: delivery.TypePromote, Stage: stage.Name, Facet: delivery.FacetPointer,
		Params: delivery.Params{From: dA, To: dB}, Actor: delivery.Actor{User: policy.ControllerUser}}
	if _, err := raiseOperation(ctx, e.c, stage, raisedName(stage, "auto", spec.Params), spec); err != nil {
		t.Fatal(err)
	}
	got := map[string]map[string]string{}
	for _, o := range e.ops() {
		got[o.Name] = map[string]string{"type": o.Spec.Type, "intentDigest": o.Spec.IntentDigest, "reason": o.Spec.Reason,
			"correlation": o.Spec.CorrelationID, "stageLabel": o.Labels[StageLabel]}
	}
	goldentest.Assert(t, "testdata/raised-operations.json", got)
}
