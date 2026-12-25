package main

import (
	"slices"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// TestWavesAndBudgetHolds: shipping-rates runs two production Stages, the
// second's promote waiting for the first wave with no person asked, and carrier-gateway's promote is held
// because less of its error budget is left than its Stage asks for; each
// version is named and the budget is observed with its source.
func TestWavesAndBudgetHolds(t *testing.T) {
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	if prod := prodWavesStages(d); prod != 2 {
		t.Fatalf("%d waves Stages in prod", prod)
	}
	held := heldOperations(t, d)
	w, b := held[wavesRegions[1]+"/"+wavesService], held["prod/"+budgetService]
	gate := func(o *delivery.OperationObject, g string) delivery.Verdict {
		i := slices.IndexFunc(o.Status.Verdicts, func(v delivery.Verdict) bool { return v.Gate == g })
		if i < 0 {
			return delivery.Verdict{}
		}
		return o.Status.Verdicts[i]
	}
	// the promoter's plan (delivery.PlanFor) waits on the earlier wave and holds on the budget, never the demo
	if w == nil || w.Status.Phase != delivery.PhasePending || w.Status.Plan.Waves == nil || gate(w, delivery.GateWaves).Citation["code"] != "WavePending" {
		t.Fatalf("waves hold: %+v", w)
	}
	if b == nil || b.Status.Phase != delivery.PhaseHeld || b.Status.Plan.ErrorBudget == nil || *b.Status.Plan.ErrorBudget.Remaining != budgetLeft || gate(b, delivery.GateErrorBudget).Result != delivery.Fail {
		t.Fatalf("budget hold: %+v", b)
	}
	st := d.stage(wavesRegions[1], wavesService)
	if r := d.Describe(t.Context(), st, w.Spec.Params.To); r.Bundle == nil || r.Bundle.Contract.Service.Version != "2.4.0" {
		t.Errorf("the version is unnamed: %+v", r)
	}
}

// prodWavesStages counts the waves service's production Stages with a waves gate.
func prodWavesStages(d *demoDelivery) int {
	prod := 0
	for _, s := range d.stages {
		if s.Spec.Service.Name == wavesService && s.Spec.Environment == "prod" && s.Spec.Gates.Waves != nil {
			prod++
		}
	}
	return prod
}

// heldOperations is the held or pending operations by namespace/stage.
func heldOperations(t *testing.T, d *demoDelivery) map[string]*delivery.OperationObject {
	t.Helper()
	ops, _ := d.Operations(t.Context(), "")
	held := map[string]*delivery.OperationObject{}
	for i := range ops {
		if o := &ops[i]; o.Status.Phase == delivery.PhaseHeld || o.Status.Phase == delivery.PhasePending {
			held[o.Metadata.Namespace+"/"+o.Spec.Stage] = o
		}
	}
	return held
}
