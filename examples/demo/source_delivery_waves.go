package main

import (
	"time"

	"github.com/trianalab/pacto/v4/examples/story"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// The waves and the error budget on Delivery's map (#600 M15a, owed to
// #640). Both services take each version from their test Stage, as every
// story service does, so the map draws their gates on the step into
// production. wavesService runs two Stages in production, one per region, each
// gated by pacto.waves: its newest version verified in the first wave, and
// the second wave's promote waits for the first wave's wait to pass. budgetService's production Stage
// reads its error budget, and the promoter holds its newest promote
// because less of the budget is left than the Stage asks for. Simulated
// on the story's clock: the real promoter plans both with delivery.PlanFor,
// and neither service takes part in the story, so their revisions are
// synthetic (simRevision).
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
	c := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: service, Version: sv[1]}}
	return delivery.Revision{Digest: digest, ContractRef: "oci://registry.example/shipping/" + service + "@" + digest, Bundle: &contract.Bundle{Contract: c}}, true
}

// simTestStage adds service's test Stage, which verified both versions, runs
// the newer and offers both to production.
func (d *demoDelivery) simTestStage(service, old, cur string) {
	s := newStage(service, story.Test)
	s.Status.Conditions = []delivery.Condition{ready}
	s.Status.Pointer, s.Status.Verified, s.Status.Published, s.Status.Offered = cur, []string{old, cur}, []string{old, cur}, []string{old, cur}
	d.stages = append(d.stages, s)
}

// wavesStages adds both services' Stages and the two held promotes.
func (d *demoDelivery) wavesStages() {
	old, cur := simDigest(wavesService, "2.3.0"), simDigest(wavesService, "2.4.0")
	d.simTestStage(wavesService, old, cur)
	plan := &delivery.WavePlan{Current: 2, Waves: []delivery.Wave{
		{Number: 1, State: "verified", Stages: []delivery.WaveTarget{{Stage: stageKey(wavesRegions[0], wavesService), State: "verified"}}},
		{Number: 2, State: "pending", Stages: []delivery.WaveTarget{{Stage: stageKey(wavesRegions[1], wavesService), State: "pending"}}}}}
	for i, ns := range wavesRegions {
		s := newStage(wavesService, story.Prod)
		s.Metadata.Namespace, s.Metadata.UID = ns, "stage-"+ns+"-"+wavesService
		s.Spec.Gates.Waves = &delivery.WavesGate{Waves: len(wavesRegions)}
		s.Status.Conditions = []delivery.Condition{ready}
		s.Status.Pointer, s.Status.Verified, s.Status.Published = old, []string{old}, []string{old, cur}
		if i == 0 { // the first wave verified the new version
			s.Status.Pointer, s.Status.Verified = cur, []string{old, cur}
		}
		d.stages = append(d.stages, s)
	}
	v := delivery.Verdict{Gate: delivery.GateWaves, Phase: "pre", Result: delivery.Unknown,
		Message:  "wave 1 of 2 verified 2.4.0; wave 2 moves once it has run its wait",
		Citation: map[string]string{"code": string(refusal.WavePending)}}
	// the engine's WavePending: the promote waits for the earlier wave, with no person asked (PredictWaits)
	o := d.simHeld(d.stage(wavesRegions[1], wavesService), old, cur, v, func(p *delivery.Plan) {
		p.Waves, p.Predicted, p.Question, p.Floor = plan, delivery.PredictWaits, "", delivery.Floor{}
		p.Conflicts = []string{string(refusal.WavePending) + ": " + delivery.GateWaves + ": " + v.Message}
	}, 25*time.Minute)
	o.Status.Phase, o.Status.Question, o.Status.Times.Held = delivery.PhasePending, "", ""

	was, next := simDigest(budgetService, "3.1.0"), simDigest(budgetService, "3.2.0")
	d.simTestStage(budgetService, was, next)
	s := newStage(budgetService, story.Prod)
	s.Spec.Gates.ErrorBudget = &delivery.ErrorBudgetGate{Min: budgetMin}
	s.Status.Conditions = []delivery.Condition{ready}
	s.Status.Pointer, s.Status.Verified, s.Status.Published = was, []string{was}, []string{was, next}
	left := budgetLeft
	b := &delivery.ErrorBudget{Remaining: &left, Completeness: "complete", Provenance: "observed", Source: "prometheus", SourceType: "prometheus",
		Query: `slo:error_budget_remaining:ratio{service="` + budgetService + `"}`, AsOf: stamp(d.now().Add(-3 * time.Minute))}
	s.Status.ErrorBudget = b
	d.stages = append(d.stages, s)
	v = delivery.Verdict{Gate: delivery.GateErrorBudget, Phase: "pre", Result: delivery.Unknown,
		Message:  "12% of the error budget is left; the Stage asks for 25%",
		Citation: map[string]string{"code": string(refusal.ErrorBudgetLow), "min": "25"}}
	// the promoter judged every gate of the Stage: impact and readiness pass, the error budget is what holds it
	passed := []delivery.Verdict{{Gate: delivery.GateImpact, Phase: "pre", Result: delivery.Pass, Message: "every declared consumer accepts 3.2.0"},
		{Gate: delivery.GateReadiness, Phase: "pre", Result: delivery.Pass, Message: "readiness 82, minimum 70"}}
	d.simHeld(s, was, next, v, func(p *delivery.Plan) { p.ErrorBudget, p.Verdicts = b, append(p.Verdicts, passed...) }, 15*time.Minute)
}

// simHeld holds a promote of to on s for a person, cited by v; more sets
// the plan's own facts.
func (d *demoDelivery) simHeld(s *delivery.StageObject, from, to string, v delivery.Verdict, more func(*delivery.Plan), ago time.Duration) *delivery.OperationObject {
	svc := s.Spec.Service.Name
	q := v.Gate + ": " + v.Message + ". Approve " + simVersions[to][1] + "?"
	spec := delivery.OperationSpec{Type: delivery.TypePromote, Stage: s.Metadata.Name, Facet: delivery.FacetPointer, Reason: svc + " " + simVersions[to][1] + " passed its CI",
		Params: delivery.Params{From: from, To: to}, Actor: delivery.Actor{User: story.Promoter.User}}
	spec.IntentDigest = delivery.IntentDigest(spec, s.Spec)
	at := stamp(d.now().Add(-ago))
	p := delivery.Plan{Predicted: delivery.PredictHeld, Question: q, IntentDigest: spec.IntentDigest,
		Floor: delivery.Floor{Human: true, Decision: delivery.Approve}, Verdicts: []delivery.Verdict{v}}
	more(&p)
	o := &delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: s.Metadata.Namespace, Name: svc + "-promote-" + simVersions[to][1],
		UID: "op-sim-" + s.Metadata.Namespace + "-" + svc, CreationTimestamp: at}, Spec: spec}
	o.Status.ActorClass, o.Status.ActorClassifiedBy = story.Policy.ClassifyBy(delivery.Identity{User: story.Promoter.User})
	o.Status.Plan, o.Status.Verdicts, o.Status.Times.Admitted, o.Status.Times.Held, o.Status.Phase, o.Status.Question = &p, p.Verdicts, at, at, delivery.PhaseHeld, q
	d.ops = append(d.ops, o)
	return o
}
