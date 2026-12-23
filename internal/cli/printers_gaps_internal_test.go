package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestPlanPrintsBudgetAndLongWaves: a plan's error budget gets its line,
// and a wave of more than five Stages names five and counts the rest.
func TestPlanPrintsBudgetAndLongWaves(t *testing.T) {
	stages := make([]delivery.WaveTarget, 7)
	for i := range stages {
		stages[i] = delivery.WaveTarget{Stage: "ns/s", State: "pending"}
	}
	var buf bytes.Buffer
	printPlan(&buf, delivery.PlanAnswer{ErrorBudget: &delivery.ErrorBudget{AsOf: "now", Why: "no source"},
		Waves: &delivery.WavePlan{Current: 1, Waves: []delivery.Wave{{Number: 1, State: "pending", Stages: stages}}}})
	out := buf.String()
	expect(t, strings.Contains(out, "budget:    unknown as of now: no source") && strings.Contains(out, "+2 more"), "plan:\n%s", out)
}

// TestServicePrintersShowResourcesAndReasons: an inferred offering and an
// offering's detail list their observed resources, and an error budget
// answer says why it is partial.
func TestServicePrintersShowResourcesAndReasons(t *testing.T) {
	res := fleet.OfferingResourcesPreview{Total: 1, Count: 1, Items: []fleet.OfferingResource{{Type: "db.acme.io/XPostgres", Name: "pg", Ready: "true"}}}
	var buf bytes.Buffer
	printInferredOffering(&buf, fleetOffering{}, &fleet.InferredOfferingFacts{Offering: "postgres", Resources: &res}, "")
	expect(t, strings.Contains(buf.String(), "Resources (observed): 1"), "inferred:\n%s", buf.String())
	buf.Reset()
	printOfferingText(&buf, &fleet.OfferingDetailData{Resources: res})
	expect(t, strings.Contains(buf.String(), "Resources (observed): 1"), "detail:\n%s", buf.String())
	buf.Reset()
	printServiceBudgets(&buf, &fleet.ServiceErrorBudgets{Read: fleet.BudgetsPartial, Reason: "some namespaces could not be read"})
	expect(t, strings.Contains(buf.String(), "  some namespaces could not be read\n"), "budgets:\n%s", buf.String())
}

// TestStageErrorBudgetsUnread: no cluster, a refused list and a failed list
// each say why, never an empty read.
func TestStageErrorBudgetsUnread(t *testing.T) {
	failing := func(err error) func() (dynamic.Interface, error) {
		return func() (dynamic.Interface, error) {
			f := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
				{Group: "delivery.pacto.trianalab.io", Version: "v1", Resource: "stages"}: "StageList"})
			f.PrependReactor("list", "*", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, err })
			return f, nil
		}
	}
	for name, c := range map[string]struct {
		dyn  func() (dynamic.Interface, error)
		read string
	}{
		"no cluster": {func() (dynamic.Interface, error) { return nil, errors.New("no kubeconfig") }, fleet.BudgetsNotRead},
		"forbidden":  {failing(apierrors.NewForbidden(schema.GroupResource{Resource: "stages"}, "", errors.New("no"))), fleet.BudgetsHidden},
		"list fails": {failing(errors.New("apiserver down")), fleet.BudgetsNotRead},
	} {
		b := stageErrorBudgets(deps{newDynamic: c.dyn})(context.Background(), "payments")
		expect(t, b.Read == c.read && b.Reason != "" && b.Items != nil, "%s: %+v", name, b)
	}
}

// TestPrintPlanWritesShowsBeforeAfterAndWeakening (R7-34): the text plan
// says each changed field before -> after and flags a weakened gate, as the
// JSON detail.diff does.
func TestPrintPlanWritesShowsBeforeAfterAndWeakening(t *testing.T) {
	var b strings.Builder
	printPlanWrites(&b, block.Plan{Detail: app.DocumentPlan{Diff: block.FieldChangesOf(
		map[string]any{"spec": map[string]any{"gates": map[string]any{"vulnerabilities": map[string]any{"minSeverity": "high"}}}},
		map[string]any{"spec": map[string]any{"gates": map[string]any{"vulnerabilities": map[string]any{"minSeverity": "critical"}}}})}})
	if got := b.String(); !strings.Contains(got, "changes: spec.gates.vulnerabilities.minSeverity: high -> critical\n") || !strings.Contains(got, "WEAKENS: weakens the gate: refuses fewer vulnerabilities") {
		t.Fatalf("text plan = %q", got)
	}
}
