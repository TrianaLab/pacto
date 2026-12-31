package app

import (
	"errors"
	"strings"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// gatePlan plans gate values under e's registry.
func gatePlan(t *testing.T, e *settingsEnv, values map[string]any) block.Plan {
	t.Helper()
	pp := policyPlanner{documentPlanner{block.KindPolicy}, e.svc}
	p, err := pp.Plan(t.Context(), block.Change{Kind: block.KindPolicy, Name: "g", Registry: e.registry, Edit: &block.Edit{Values: values}})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

var externalMira = map[string]any{"type": "external", "provider": "mira"}

// TestGateReferencesBlockWithoutSettings (R15-09): with no settings
// published, or none readable, a name a gate gives cannot be resolved, so
// the plan refuses it at its field, never a note that reads ready; a gate
// naming nothing reads no settings.
func TestGateReferencesBlockWithoutSettings(t *testing.T) {
	e := newSettingsEnv(t)
	if p := gatePlan(t, e, externalMira); len(p.Refusals) != 1 || p.Refusals[0].Code != refusal.NotFound || p.Refusals[0].Path != "values.provider" || !strings.Contains(p.Refusals[0].Message, "No Settings declaration is published") {
		t.Fatalf("no settings: %+v %+v", p.Refusals, p.Notes)
	}
	if p := gatePlan(t, e, map[string]any{"type": "readiness", "minScore": 80}); len(p.Refusals)+len(p.Notes) != 0 {
		t.Fatalf("a gate naming nothing: %+v %+v", p.Refusals, p.Notes)
	}
	e.svc.sys.refusalRepo = func(string) (*remote.Repository, error) { return nil, errors.New("no credentials") }
	if p := gatePlan(t, e, externalMira); len(p.Refusals) != 1 || p.Refusals[0].Code != refusal.RegistryUnreadable || !strings.Contains(p.Refusals[0].Message, "cannot be read (no credentials)") {
		t.Fatalf("unreadable settings: %+v %+v", p.Refusals, p.Notes)
	}
	pp := policyPlanner{documentPlanner{block.KindPolicy}, e.svc}
	if p, _ := pp.Plan(t.Context(), block.Change{Kind: block.KindPolicy, Name: "g", Edit: &block.Edit{Values: externalMira}}); len(p.Refusals) != 1 || !strings.Contains(p.Refusals[0].Message, "names no registry") {
		t.Fatalf("no registry: %+v", p.Refusals)
	}
	if _, err := pp.Plan(t.Context(), block.Change{Kind: block.KindPolicy, Name: "g"}); codeOf(err) != refusal.ArgumentInvalid {
		t.Fatalf("a plan with no values reads no settings: %v", err)
	}
}

// TestGateNamesOnlyWhatSettingsHold: an external gate naming a provider
// delivery.gates.providers lacks, a progressive gate naming a budgetSource
// it lacks, or an approval naming a team declare.teams
// lacks, is NotFound; a person or role approver is never judged.
func TestGateNamesOnlyWhatSettingsHold(t *testing.T) {
	e := newSettingsEnv(t)
	settings := map[string]any{
		"delivery": map[string]any{"gates": map[string]any{"providers": []any{map[string]any{"name": "eval", "type": "eval", "url": "https://eval.acme.com", "signers": []any{map[string]any{"name": "k", "publicKey": "pem"}}}}}},
		"declare":  map[string]any{"teams": map[string]any{"payments": []any{map[string]any{"issuer": "https://idp", "subject": "^ana$"}}}},
	}
	if _, _, err := e.publish(t, e.person, block.Approval{}, settingsValues(settings)); err != nil {
		t.Fatal(err)
	}
	if p := gatePlan(t, e, externalMira); len(p.Refusals) != 1 || p.Refusals[0].Code != refusal.NotFound || p.Refusals[0].Path != "values.provider" {
		t.Fatalf("unknown provider: %+v", p.Refusals)
	}
	if p := gatePlan(t, e, map[string]any{"type": "external", "provider": "eval"}); len(p.Refusals)+len(p.Notes) != 0 {
		t.Fatalf("a known provider: %+v %+v", p.Refusals, p.Notes)
	}
	if p := gatePlan(t, e, map[string]any{"type": "progressive", "waves": 1, "budget": 20, "budgetSource": "prom"}); len(p.Refusals) != 1 || p.Refusals[0].Path != "values.budgetSource" {
		t.Fatalf("a budget source Settings lacks: %+v", p.Refusals)
	}
	if p := gatePlan(t, e, map[string]any{"type": "progressive", "waves": 1, "budget": 20, "budgetSource": "eval"}); len(p.Refusals) != 0 {
		t.Fatalf("a known budget source: %+v", p.Refusals)
	}
	approval := map[string]any{"type": "approval", "approvers": []any{"team:release", "ana@acme.com", "role:sre"}}
	if p := gatePlan(t, e, approval); len(p.Refusals) != 1 || p.Refusals[0].Path != "values.approvers" || !strings.Contains(p.Refusals[0].Message, "team release") {
		t.Fatalf("unknown team: %+v", p.Refusals)
	}
	// RC38: a team is one team in every spelling (contract.TeamName), so team:payments-team names Settings' payments
	for _, team := range []string{"team:payments", "team:payments-team", "team:Team-Payments"} {
		approval["approvers"] = []any{team, "ana@acme.com"}
		if p := gatePlan(t, e, approval); len(p.Refusals) != 0 {
			t.Fatalf("a known team as %s: %+v", team, p.Refusals)
		}
	}
}

// TestGateWouldHoldOverThePast30Days: a gate counts the promotes created
// on the Stages its step leads into over the last 30 days, whatever their
// phase, and none older or with an unreadable time.
func TestGateWouldHoldOverThePast30Days(t *testing.T) {
	now := time.Now()
	st := delivery.StageObject{Spec: delivery.StageSpec{Environment: "production"}}
	st.Metadata.Namespace, st.Metadata.Name = "shop", "shop-prod"
	op := func(age time.Duration, facet string) delivery.OperationObject {
		o := delivery.OperationObject{Spec: delivery.OperationSpec{Stage: "shop-prod", Facet: facet}, Status: delivery.OperationStatus{Phase: delivery.PhaseConcluded}}
		o.Metadata.Namespace, o.Metadata.CreationTimestamp = "shop", now.Add(-age).UTC().Format(time.RFC3339)
		return o
	}
	bad := op(0, delivery.FacetPointer)
	bad.Metadata.CreationTimestamp = "yesterday"
	ops := []delivery.OperationObject{op(time.Hour, delivery.FacetPointer), op(29*24*time.Hour, delivery.FacetPointer),
		op(31*24*time.Hour, delivery.FacetPointer), op(time.Hour, delivery.FacetWorkload), bad}
	if n := countSince([]delivery.StageObject{st}, ops, map[string]bool{"production": true}, now.Add(-30*24*time.Hour)); n != 2 {
		t.Fatalf("countSince = %d, want 2", n)
	}
}

// TestGateWouldHoldReadsTheCluster: with a cluster read, the open promote
// into prod counts now and over the past 30 days; a Stage or operation list
// that fails leaves the count unknown.
func TestGateWouldHoldReadsTheCluster(t *testing.T) {
	op := obj("delivery.pacto.trianalab.io/v1", "Operation", "prod", "op1", map[string]any{"spec": map[string]any{"stage": "payments-prod", "facet": delivery.FacetPointer}})
	op.SetCreationTimestamp(metav1.Now())
	d, c, _ := deliveryFixture(t, "alice", nil, nil, op)
	uses := []block.Use{{Place: "ladders.web.gates.test>prod"}}
	if h := wouldHoldNow(t.Context(), d, uses); h.Changes == nil || *h.Changes != 1 || h.Past30Days == nil || *h.Past30Days != 1 {
		t.Fatalf("%+v", h)
	}
	c.PrependReactor("list", "operations", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("forbidden") })
	if h := wouldHoldNow(t.Context(), d, uses); h.Changes != nil || !strings.Contains(h.Unknown, "operations cannot be listed") {
		t.Fatalf("%+v", h)
	}
	c.PrependReactor("list", "stages", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errors.New("forbidden") })
	if h := wouldHoldNow(t.Context(), d, uses); h.Changes != nil || !strings.Contains(h.Unknown, "Stages cannot be listed") {
		t.Fatalf("%+v", h)
	}
}

// TestGateWouldHoldReadsEachNamespace: a caller who may list neither
// Stages nor operations cluster-wide (alice) gets the count from each
// namespace it reads, never a forbidden list passed up as unknown.
func TestGateWouldHoldReadsEachNamespace(t *testing.T) {
	op := obj("delivery.pacto.trianalab.io/v1", "Operation", "prod", "op1", map[string]any{"spec": map[string]any{"stage": "payments-prod", "facet": delivery.FacetPointer}})
	op.SetCreationTimestamp(metav1.Now())
	d, c, _ := deliveryFixture(t, "alice", nil, nil, op, obj("v1", "Namespace", "", "prod", nil), obj("v1", "Namespace", "", "test", nil))
	for _, res := range []string{"stages", "operations"} {
		c.PrependReactor("list", res, func(a k8stesting.Action) (bool, runtime.Object, error) {
			if a.GetNamespace() == "" {
				return true, nil, apierrors.NewForbidden(gvrStages.GroupResource(), "", errors.New("cluster-wide"))
			}
			return false, nil, nil
		})
	}
	uses := []block.Use{{Place: "ladders.web.gates.test>prod"}}
	if h := wouldHoldNow(t.Context(), d, uses); h.Unknown != "" || h.Changes == nil || *h.Changes != 1 {
		t.Fatalf("%+v", h)
	}
	if stages, err := (planSources{d: d}).Stages(t.Context()); err != nil || len(stages) != 2 {
		t.Fatalf("the plan's Stages = %v %v", stages, err)
	}
	c.PrependReactor("list", "operations", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetNamespace() == "prod" {
			return true, nil, errors.New("down")
		}
		return false, nil, nil
	})
	if h := wouldHoldNow(t.Context(), d, uses); h.Changes != nil || !strings.Contains(h.Unknown, "operations cannot be listed") {
		t.Fatalf("a namespace whose operations fail: %+v", h)
	}
}
