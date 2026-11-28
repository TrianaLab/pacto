package dashboard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// provisionDelivery is fakeDelivery whose plans carry a provision plan.
type provisionDelivery struct{ *fakeDelivery }

func (p provisionDelivery) Plan(ctx context.Context, req delivery.Request) (delivery.PlanAnswer, error) {
	a, err := p.fakeDelivery.Plan(ctx, req)
	a.Type, a.Provision = req.Type, &delivery.ProvisionPlan{Environment: "staging", Changes: []delivery.ProvisionChange{{
		Action: delivery.ProvisionDelete, Namespace: "team-billing", Name: "invoices-database-staging", Offering: "postgresql",
		Class: "small", Stateful: true, Destructive: true, DeletionPolicy: delivery.DeletionOrphan}}}
	return a, err
}

func startProvision(t *testing.T, f *fakeDelivery) string {
	t.Helper()
	a := &authed{state: AuthState{SignedIn: true}}
	return startServer(t, NewServer(Options{Fleet: ownedFleet(t), Auth: a.auth(false, true), UI: testUI(), MiraURL: "http://mira",
		DeliveryInstalled: func(context.Context) (bool, error) { return true, nil },
		Delivery: func(r *http.Request) (DeliveryAPI, error) {
			if r == nil {
				return nil, errors.New("no request on the context")
			}
			return provisionDelivery{f}, nil
		}}))
}

// TestRefusalsAPIListsProvision: the refusals answer carries the refused
// provisions newest first and at most 20, each with every code and the same
// next command the CLI and MCP read.
func TestRefusalsAPIListsProvision(t *testing.T) {
	f := sampleCluster("acme:team-payments")
	base := startProvision(t, f)
	f.refusals = &PublishRefusals{Completeness: "complete"}
	for i := range recentRefusals + 2 {
		f.refusals.Provision = append(f.refusals.Provision, ProvisionRefusal{ProvisionRefusal: delivery.ProvisionRefusal{
			Service: delivery.ServiceRef{Name: "payments"}, Namespace: "prod", Stage: "b-payments", Codes: []refusal.Code{refusal.ParameterOutOfRange},
			Next: "pacto edit . --set configurations[database].values.storageGB=500", Record: fmt.Sprintf("prov-%d", i),
			At: fmt.Sprintf("2026-11-22T10:%02d:00Z", i)}, Verified: true})
	}
	_, r := call(t, http.MethodGet, base+"/api/delivery/refusals", nil)
	list := r["provision"].([]any)
	first := list[0].(map[string]any)
	expect(t, len(list) == recentRefusals && first["record"] == "prov-21" && first["codes"].([]any)[0] == "ParameterOutOfRange" &&
		first["next"] == "pacto edit . --set configurations[database].values.storageGB=500" && first["verified"] == true &&
		first["service"].(map[string]any)["name"] == "payments", "newest first, bounded: %d %v", len(list), first)
	expect(t, r["provisionTotal"] == float64(recentRefusals+2), "the count before the cut: %v", r["provisionTotal"])
	// Read and none found is an empty list, never an absent one.
	f.refusals = &PublishRefusals{Completeness: "complete"}
	_, r = call(t, http.MethodGet, base+"/api/delivery/refusals", nil)
	empty, ok := r["provision"].([]any)
	expect(t, ok && len(empty) == 0 && r["provisionTotal"] == float64(0), "an empty provision list: %v", r)
}

// TestPlanAPICarriesProvision: the plan answer of a provision carries its
// resource changes as the planner made them.
func TestPlanAPICarriesProvision(t *testing.T) {
	f := sampleCluster("acme:team-payments")
	base := startProvision(t, f)
	code, p := call(t, http.MethodPost, base+"/api/delivery/plan", delivery.Request{Namespace: "team-billing", Stage: "invoices-staging", Type: delivery.TypeProvision})
	expect(t, code == http.StatusOK && p["provision"] != nil, "plan: %d %v", code, p)
	c := p["provision"].(map[string]any)["changes"].([]any)[0].(map[string]any)
	expect(t, c["action"] == "delete" && c["destructive"] == true && c["deletionPolicy"] == "Orphan" && f.planned[0].Type == delivery.TypeProvision,
		"change: %v", c)
}
