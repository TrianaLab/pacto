package mcp

import (
	"testing"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestMCPPlanRestore (A7): the plan tool takes the restore type and its
// restore_* fields onto the request, and answers the plan's verdicts with
// their codes, DestructiveNeedsPerson for a restore that replaces data.
func TestMCPPlanRestore(t *testing.T) {
	for _, code := range []refusal.Code{refusal.DestructiveNeedsPerson, refusal.RestoreNotAllowed} {
		planRestoreOverMCP(t, code)
	}
}

func planRestoreOverMCP(t *testing.T, code refusal.Code) {
	t.Helper()
	api := &stubDelivery{plan: delivery.PlanAnswer{Plan: delivery.Plan{Verdicts: []delivery.Verdict{{Gate: delivery.GateDestructive, Phase: "pre",
		Result: delivery.Unknown, Citation: map[string]string{"code": string(code)}}}}}}
	server := mustNew("v", Authoring{}, Modes{Delivery: &DeliveryMode{API: api, Writes: true}})
	var plan delivery.PlanAnswer
	decode(t, callToolOn(t, server, "pacto_delivery_operation_plan", map[string]any{
		"namespace": "team-billing", "stage": "invoices-staging", "type": delivery.TypeRestore,
		"restore_configuration": "database", "restore_point_in_time": "2026-11-30T10:00:00Z", "restore_target_namespace": "billing-restore"}), &plan)
	r := api.req.Restore
	if api.req.Type != delivery.TypeRestore || r == nil || r.Configuration != "database" || r.PointInTime != "2026-11-30T10:00:00Z" || r.TargetNamespace != "billing-restore" {
		t.Fatalf("request %+v", api.req)
	}
	if len(plan.Verdicts) != 1 || plan.Verdicts[0].Citation["code"] != string(code) {
		t.Fatalf("plan %+v", plan)
	}
}
