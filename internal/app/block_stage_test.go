package app

import (
	"slices"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

func stageValues(minSeverity string) map[string]any {
	return map[string]any{"namespace": "payments", "spec": map[string]any{"service": map[string]any{"name": "payments"},
		"environment": "production", "applyRef": map[string]any{"name": "payments"},
		"gates": map[string]any{"vulnerabilities": map[string]any{"minSeverity": minSeverity}}}}
}

// stageRun plans c on the Stage block payments-production under e's
// registry as bc and publishes the plan, as an agent when bc signs with a
// key.
func stageRun(t *testing.T, e *settingsEnv, bc BlockCaller, c block.Change) (block.Plan, block.Ref, error) {
	t.Helper()
	k := e.svc.BlockKernel()
	ctx := WithBlockCaller(t.Context(), bc)
	c.Kind, c.Registry, c.Name = block.KindStage, e.registry, "payments-production"
	p, err := k.PlanChange(ctx, c)
	if err != nil || len(p.Refusals) > 0 {
		return p, block.Ref{}, err
	}
	r, err := k.Publish(ctx, p, block.Approval{Agent: bc.Declare.Signing.Key != "", OnBehalfOf: "dana"})
	return p, r, err
}

var setCritical = block.Change{Edit: &block.Edit{Set: map[string]any{"spec.gates.vulnerabilities.minSeverity": "critical"}}}

// TestStagePlanEditsAGateAndPublishes: a Stage is a block like every other
// installation document. A person publishes it as <name>-<n> of
// <registry>/pacto-stages; one gate field set over the newest declaration
// plans only that key, needs a person (an agent drafts, never publishes)
// and publishes the next declaration, which keeps the rest.
func TestStagePlanEditsAGateAndPublishes(t *testing.T) {
	e := newSettingsEnv(t)
	_, _, err := stageRun(t, e, e.person, setCritical)
	if codeOf(err) != refusal.NotFound {
		t.Fatalf("a set on a Stage never published: %v", err)
	}
	// R11-32: a new Stage is planned whole: the next step reads its schema, then plans with --values-json
	if r, _ := refusal.As(err); r.CLI != "pacto block get stage --detail schema --registry "+e.registry || !strings.HasPrefix(r.MCP, `pacto_block_get {`) ||
		!strings.Contains(r.Message, "--values-json") {
		t.Fatalf("a new Stage's next step: %+v", r)
	}
	if _, r, err := stageRun(t, e, e.person, block.Change{Edit: &block.Edit{Values: stageValues("high")}}); err != nil ||
		r.Version != "payments-production-1" || r.Repo != e.registry+"/"+oci.StagesRepository {
		t.Fatalf("%+v %v", r, err)
	}
	p, _, err := stageRun(t, e, e.agent, setCritical)
	d, _ := p.Detail.(DocumentPlan)
	if codeOf(err) != refusal.SettingNeedsPerson || !slices.Equal(d.Changed, []string{"spec.gates.vulnerabilities.minSeverity"}) || d.Base == "" {
		t.Fatalf("an agent drafts the gate change and a person publishes it: %v %+v", err, d)
	}
	// R7-34: the plan says the old value and that the change weakens the gate
	if len(d.Diff) != 1 || d.Diff[0].From != "high" || d.Diff[0].To != "critical" || !strings.Contains(d.Diff[0].Weakens, "high -> critical") {
		t.Fatalf("the plan hides the weaker gate: %+v", d.Diff)
	}
	stagePublishesTheWeakerGate(t, e)
}

// stagePublishesTheWeakerGate: the person publishes the gate edit as the
// next Stage, and the newest Stage carries it.
func stagePublishesTheWeakerGate(t *testing.T, e *settingsEnv) {
	t.Helper()
	if _, r, err := stageRun(t, e, e.person, setCritical); err != nil || r.Version != "payments-production-2" {
		t.Fatalf("the person publishes the next Stage: %+v %v", r, err)
	}
	values, _, err := e.svc.readDeclaration(t.Context(), stageStore(e.registry, "payments-production"), "")
	if err != nil || values == nil || values["namespace"] != "payments" {
		t.Fatalf("the newest Stage: %v %v", values, err)
	}
	if got := values["spec"].(map[string]any)["gates"].(map[string]any)["vulnerabilities"].(map[string]any)["minSeverity"]; got != "critical" {
		t.Fatalf("the newest Stage carries the edit: %v", got)
	}
}

// TestStagePlanRefusesAndDeletes: a set is checked against the Stage
// document, a set outside the gates is refused, and a delete publishes the
// empty declaration that removes the Stage.
func TestStagePlanRefusesAndDeletes(t *testing.T) {
	e := newSettingsEnv(t)
	if _, _, err := stageRun(t, e, e.person, block.Change{Edit: &block.Edit{Values: stageValues("high")}}); err != nil {
		t.Fatal(err)
	}
	severe := block.Change{Edit: &block.Edit{Set: map[string]any{"spec.gates.vulnerabilities.minSeverity": "severe"}}}
	if p, _, _ := stageRun(t, e, e.person, severe); len(p.Refusals) == 0 || p.Refusals[0].Code != refusal.ParameterOutOfRange {
		t.Fatalf("a set is checked against the Stage document: %+v", p.Refusals)
	}
	if _, _, err := stageRun(t, e, e.person, block.Change{Edit: &block.Edit{Set: map[string]any{"spec.startLevel": "autonomous"}}}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("a set outside the gates: %v", err)
	}
	stageDeleteWaitsForOpenOperations(t, e)
	if _, r, err := stageRun(t, e, withOps(e.person, operation("done", "Concluded")), block.Change{Action: block.ActionDelete}); err != nil || r.Version != "payments-production-2" {
		t.Fatalf("a delete publishes the empty declaration: %+v %v", r, err)
	}
	if values, _, _ := e.svc.readDeclaration(t.Context(), stageStore(e.registry, "payments-production"), ""); len(values) != 0 {
		t.Fatalf("the Stage is removed: %v", values)
	}
}

// TestStagePlanSaysWhatItDoesToAHandWrittenStage: adopting a Stage
// written by hand is a plan, never silent. A plan that reads one says the
// promoter leaves it as it is and how to adopt it; one whose adopts names
// its uid says publishing adopts it; one that reads no cluster says so.
func TestStagePlanSaysWhatItDoesToAHandWrittenStage(t *testing.T) {
	const uid = "0f8fad5b-d9cb-469f-a165-70867728950e"
	live := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "delivery.pacto.trianalab.io/v1", "kind": "Stage",
		"metadata": map[string]any{"namespace": "payments", "name": "payments-production", "uid": uid}}}
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{stageGVR: "StageList"}, live)
	note := func(dyn dynamic.Interface, adopts string) block.Note {
		t.Helper()
		values := stageValues("high")
		if adopts != "" {
			values["adopts"] = adopts
		}
		p, err := NewService(nil, nil).BlockKernel().PlanChange(WithBlockCaller(t.Context(), BlockCaller{Objects: dyn}),
			block.Change{Kind: block.KindStage, Name: "payments-production", Edit: &block.Edit{Values: values}})
		p.Notes = otherNotes(p)
		if err != nil || len(p.Refusals) > 0 || len(p.Notes) != 1 {
			t.Fatalf("%v %+v %+v", err, p.Refusals, p.Notes)
		}
		return p.Notes[0]
	}
	if n := note(dyn, ""); n.Code != refusal.StageHandWritten || n.Next != "set adopts: "+uid+" to apply this block over it" {
		t.Fatalf("a hand-written Stage stays: %+v", n)
	}
	if n := note(dyn, uid); n.Code != refusal.StageHandWritten || !strings.Contains(n.Message, "publishing adopts") {
		t.Fatalf("adopts names its uid: %+v", n)
	}
	if n := note(nil, ""); n.Code != refusal.StageUnread {
		t.Fatalf("no cluster read: %+v", n)
	}
}

// operation is an operation on the Stage payments/payments-production in
// phase.
func operation(name, phase string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{"apiVersion": "delivery.pacto.trianalab.io/v1", "kind": "Operation",
		"metadata": map[string]any{"namespace": "payments", "name": name},
		"spec":     map[string]any{"stage": "payments-production", "type": "delivery.pacto.trianalab.io/promote"},
		"status":   map[string]any{"phase": phase}}}
}

// withOps is bc reading a cluster that holds ops.
func withOps(bc BlockCaller, ops ...runtime.Object) BlockCaller {
	bc.Objects = dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{stageGVR: "StageList", operationGVR: "OperationList"}, ops...)
	return bc
}

// stageDeleteWaitsForOpenOperations: deleting or retiring a Stage block
// while an operation on its Stage is open is refused with its in-use code,
// and so is one whose operations were not read.
func stageDeleteWaitsForOpenOperations(t *testing.T, e *settingsEnv) {
	t.Helper()
	for _, a := range []block.Action{block.ActionDelete, block.ActionRetire} {
		_, _, err := stageRun(t, e, withOps(e.person, operation("open", "Pending"), operation("done", "Concluded")), block.Change{Action: a})
		if codeOf(err) != refusal.BlockInUse || !strings.Contains(err.Error(), "payments/open") || strings.Contains(err.Error(), "payments/done") {
			t.Fatalf("%s with an open operation: %v", a, err)
		}
	}
	if _, _, err := stageRun(t, e, e.person, block.Change{Action: block.ActionDelete}); codeOf(err) != refusal.BlockInUse {
		t.Fatalf("a delete whose operations were not read: %v", err)
	}
}
