package main

import (
	"context"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// The waves and the error budget on Delivery's map (#600 M15a, owed to
// #640). Both services take each version from their test Stage, as every
// story service does, so the map draws their gates on the step into
// production. wavesService runs two Stages in production, one per region, each
// gated by pacto.waves: its newest version verified in the first wave, and
// the second wave's promote waits for the first wave's wait to pass. budgetService's production Stage
// reads its error budget, and the promoter holds its newest promote
// because less of the budget is left than the Stage asks for. Both are
// planned by delivery.PlanFor on the story's clock; neither service takes
// part in the story, so their revisions are synthetic (simRevision).
const (
	wavesService  = "shipping-rates"
	budgetService = "carrier-gateway"
	// budgetMin is the percent budgetService's production Stage asks for,
	// budgetLeft what the source answered.
	budgetMin, budgetLeft = 25, 12
)

// wavesRegions are the namespaces of wavesService's two production Stages,
// in wave order.
var wavesRegions = []string{"shipping-eu", "shipping-us"}

// simVersions are the synthetic revisions of the two services, by digest.
var simVersions = map[string][2]string{}

func simDigest(service, version string) string {
	dg := story.ArtifactDigest(service, version)
	simVersions[dg] = [2]string{service, version}
	return dg
}

// simRevision is what a digest of wavesService or budgetService carries; ok
// is false for any other.
func simRevision(service, digest string) (delivery.Revision, bool) {
	sv, ok := simVersions[digest]
	if !ok || sv[0] != service {
		return delivery.Revision{}, false
	}
	c := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: service, Version: sv[1]}, Readiness: syntheticReadiness}
	return delivery.Revision{Digest: digest, ContractRef: "oci://registry.example/shipping/" + service + "@" + digest, Bundle: &contract.Bundle{Contract: c}}, true
}

// simTestStage adds service's test Stage, which was published, ran and
// verified old and then cur, and offers both to production: events the
// promoter carried out (delivered), at earlier, then at recent.
func (d *demoDelivery) simTestStage(service, old, cur string, earlier, recent time.Time) {
	s := newStage(service, story.Test)
	s.Status.Conditions = []delivery.Condition{ready}
	d.stages = append(d.stages, s)
	d.delivered(s, old, earlier)
	d.delivered(s, cur, recent)
}

// wavesStages adds both services' Stages and what the promoter planned for
// their newest versions: shipping-rates 2.4.0 verified in the first wave and
// waits for the second wave's wait, carrier-gateway 3.2.0 holds because less
// of the error budget is left than its Stage asks for. Each is the plan
// delivery.PlanFor makes over the Stages as they are (orgPlan).
func (d *demoDelivery) wavesStages() {
	earlier, recent := d.at.Add(-6*time.Hour), d.at.Add(-40*time.Minute)
	old, cur := simDigest(wavesService, "2.3.0"), simDigest(wavesService, "2.4.0")
	d.simTestStage(wavesService, old, cur, earlier, recent)
	var regions []*delivery.StageObject
	for _, ns := range wavesRegions {
		s := newStage(wavesService, story.Prod)
		s.Metadata.Namespace, s.Metadata.UID = ns, "stage-"+ns+"-"+wavesService
		s.Spec.Gates.Waves = &delivery.WavesGate{Waves: len(wavesRegions), Wait: wavesWait}
		s.Status.Conditions = []delivery.Condition{ready}
		d.stages = append(d.stages, s)
		regions = append(regions, s)
	}
	// both waves took 2.3.0 hours ago, the second once the first had run its wait
	d.delivered(regions[0], old, earlier.Add(time.Hour))
	d.delivered(regions[1], old, earlier.Add(4*time.Hour))
	d.delivered(regions[0], cur, recent.Add(10*time.Minute)) // the first wave verified 2.4.0
	d.offer(regions[1], d.Describe(context.Background(), regions[1], cur), wavesService+" 2.4.0 passed its CI")

	was, next := simDigest(budgetService, "3.1.0"), simDigest(budgetService, "3.2.0")
	d.simTestStage(budgetService, was, next, earlier, recent)
	s := newStage(budgetService, story.Prod)
	s.Status.Conditions = []delivery.Condition{ready}
	d.stages = append(d.stages, s)
	d.delivered(s, was, earlier.Add(time.Hour))
	// since then the team gates production on its error budget, and the budget source answers 12% left
	s.Spec.Gates.ErrorBudget = &delivery.ErrorBudgetGate{Min: budgetMin}
	left := budgetLeft
	s.Status.ErrorBudget = &delivery.ErrorBudget{Remaining: &left, Completeness: "complete", Provenance: "observed", Source: "prometheus", SourceType: "prometheus",
		Query: `slo:error_budget_remaining:ratio{service="` + budgetService + `"}`, AsOf: stamp(d.now().Add(-3 * time.Minute))}
	d.offer(s, d.Describe(context.Background(), s, next), budgetService+" 3.2.0 passed its CI")
}

// syntheticReadiness is what the demo's synthetic revisions declare ready:
// the runbook done, so pacto.readiness passes on the way into production.
var syntheticReadiness = &contract.Readiness{Expires: "2099-12-31",
	Claims: []contract.ReadinessClaim{{ID: "runbook", Type: "runbook", Status: contract.StatusDone, Evidence: "docs/runbook.md", Weight: 1}}}

// wavesWait is how long the second wave of wavesService waits after the first verified.
const wavesWait = "2h"
