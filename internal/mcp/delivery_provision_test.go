package mcp

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// TestMCPPlanProvisionReturnsChanges: the plan tool takes the provision type
// and answers its resource changes, and the plan, propose and get tools say
// what its gates are and that a Succeeded provision only recorded the intent.
func TestMCPPlanProvisionReturnsChanges(t *testing.T) {
	api := &stubDelivery{plan: delivery.PlanAnswer{Plan: delivery.Plan{Provision: &delivery.ProvisionPlan{Environment: "staging",
		Changes: []delivery.ProvisionChange{{Action: delivery.ProvisionDelete, Namespace: "team-billing", Name: "invoices-database-staging",
			Offering: "postgresql", Class: "small", Stateful: true, Destructive: true, DeletionPolicy: delivery.DeletionOrphan}}}}}}
	server := mustNew("v", Authoring{}, Modes{Delivery: &DeliveryMode{API: api, Writes: true}})
	var plan delivery.PlanAnswer
	decode(t, callToolOn(t, server, "pacto_delivery_operation_plan", map[string]any{
		"namespace": "team-billing", "stage": "invoices-staging", "type": delivery.TypeProvision}), &plan)
	if api.req.Type != delivery.TypeProvision || plan.Provision == nil || len(plan.Provision.Changes) != 1 ||
		plan.Provision.Changes[0].Action != delivery.ProvisionDelete || !plan.Provision.Changes[0].Destructive {
		t.Fatalf("plan %+v for %+v", plan.Provision, api.req)
	}
	tools := listTools(t, server)
	for _, name := range []string{"pacto_delivery_operation_plan", "pacto_delivery_operation_propose"} {
		d := tools[name].Description
		for _, want := range []string{delivery.TypeProvision, delivery.GateProvisionTarget, delivery.GateOffering, delivery.GateParameters,
			delivery.GateImpact, delivery.GateDestructive, "handed off, not yet reported", "does not mean the resource exists"} {
			if !strings.Contains(d, want) {
				t.Errorf("%s description misses %q", name, want)
			}
		}
	}
	if !strings.Contains(tools["pacto_delivery_get"].Description, "handed off, not yet reported") {
		t.Error("get must say what a Succeeded provision means")
	}
}

// TestMCPRefusalsIncludeProvision: the refusals tool says it lists the
// provisions their gates refused with every code and the next command, and
// answers the route's provision rows as they are.
func TestMCPRefusalsIncludeProvision(t *testing.T) {
	body := `{"refusals":[],"provision":[{"service":{"name":"invoices"},"codes":["ParameterOutOfRange"],"next":"pacto edit ."}]}`
	r := &stubReads{bodies: map[string]string{"refusals": body}}
	server := mustNew("v", Authoring{}, Modes{Delivery: &DeliveryMode{API: &stubDelivery{}, Reads: r.reads}})
	if d := listTools(t, server)["pacto_delivery_refusals"].Description; !strings.Contains(d, "provision lists the provisions their gates refused") || !strings.Contains(d, "every code and next") {
		t.Errorf("refusals description: %q", d)
	}
	if got := resultText(t, callToolOn(t, server, "pacto_delivery_refusals", map[string]any{})); got != body || r.route != "refusals" {
		t.Errorf("refusals answered %q", got)
	}
}
