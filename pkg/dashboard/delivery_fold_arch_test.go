package dashboard

import (
	"math/rand/v2"
	"strconv"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
)

// TestLadderStepIsTheFoldOfItsStepEvaluations (RC10 debt 2): a ladder step's gates are ONE fold of the step evaluations
// of the Stages that step into it, held equal by what both answer, never by how the code that builds them is named or
// shaped. Over generated fleets of Stages (every gate a Stage can declare, every level) with at most one change each, for
// every step of every ladder:
//   - the step lists a gate group exactly when some Stage's evaluation judges a gate of it there (not "not here"),
//   - a gate's Stages count is the number of Stages whose evaluation judges its group,
//   - the step holds on a gate exactly when a Stage's evaluation fails or waits on that gate for the change it judges,
//
// and a step evaluation lists each group (facts.GateGroup) once. A rule that decides a Stage's gates or their state
// beside judgeGates (a list of its own, a second judgement of a change, a rollout merged by gate name) fails here.
func TestLadderStepIsTheFoldOfItsStepEvaluations(t *testing.T) {
	for seed := range uint64(300) {
		stages, ops := ladderFixture(rand.New(rand.NewPCG(seed, 7)))
		ladders, _ := deliveryLadders(stages, ops, nil, nil)
		release, _ := stepOps(ops)
		byKey := map[string]*delivery.StageObject{}
		for i := range stages {
			byKey[delivery.StageKey(stages[i].Metadata, stages[i].Metadata.Name)] = &stages[i]
		}
		for _, l := range ladders {
			for _, seg := range l.Segments {
				judged := map[string]int{} // a group's Stages
				holding := map[string]bool{}
				for i := range stages {
					st := &stages[i]
					if st.Spec.Environment != seg.To || upstreamEnv(st, byKey) != seg.From {
						continue
					}
					op := candidateOf(st, release[delivery.StageKey(st.Metadata, st.Metadata.Name)])
					ev := evaluateStep(stepIn{st: st, op: op, ladders: ladders, upstream: seg.From})
					groups := map[string]bool{}
					for _, g := range ev.Gates {
						if g.Name != "" || g.Result == StepNotHere {
							continue
						}
						grp := facts.GateGroup(g.Type)
						if groups[grp] {
							t.Fatalf("seed %d %s: the step lists %s twice: %+v", seed, ev.Stage, grp, ev.Gates)
						}
						groups[grp] = true
						judged[grp]++
						if g.Result == StepFail || g.Result == StepWaiting {
							holding[grp] = true
						}
					}
				}
				listed, stagesOf, holds := map[string]bool{}, map[string]int{}, map[string]bool{}
				for _, g := range seg.Gates {
					grp := facts.GateGroup(g.Type)
					listed[grp], stagesOf[grp], holds[grp] = true, g.Stages, holds[grp] || g.State == GateHolding
				}
				for grp := range listed {
					if stagesOf[grp] != judged[grp] {
						t.Errorf("seed %d %s>%s %s: the step says %d Stages, %d evaluations judge it", seed, seg.From, seg.To, grp, stagesOf[grp], judged[grp])
					}
					if holds[grp] != holding[grp] {
						t.Errorf("seed %d %s>%s %s: the step holds %v, the evaluations hold it: %v", seed, seg.From, seg.To, grp, holds[grp], holding[grp])
					}
				}
				for grp := range judged {
					if !listed[grp] {
						t.Errorf("seed %d %s>%s: an evaluation judges %s, the step lists no gate of it", seed, seg.From, seg.To, grp)
					}
				}
			}
		}
	}
}

// ladderFixture is a generated fleet: services on test → prod, each Stage declaring a random set of gates at a random
// level, and at most one change per Stage with random verdicts and decisions.
func ladderFixture(r *rand.Rand) ([]delivery.StageObject, []delivery.OperationObject) {
	var stages []delivery.StageObject
	var ops []delivery.OperationObject
	levels := []delivery.Level{delivery.LevelObserve, delivery.LevelAdvise, delivery.LevelAutonomous, ""}
	results := []delivery.Result{delivery.Pass, delivery.Fail, delivery.Unknown}
	for s := range 1 + r.IntN(4) {
		svc := "svc" + strconv.Itoa(s)
		for _, env := range []string{"test", "prod"} {
			up := ""
			if env == "prod" {
				up = "test"
			}
			st := ladderStage(svc, env, up)
			st.Status.Level = levels[r.IntN(len(levels))]
			st.Spec.Approval.Always = r.IntN(4) == 0
			if r.IntN(2) == 0 {
				st.Spec.Gates.ErrorBudget = &delivery.ErrorBudgetGate{Min: 25}
			}
			if r.IntN(2) == 0 {
				st.Spec.Gates.Waves = &delivery.WavesGate{Waves: 2}
			}
			if r.IntN(2) == 0 {
				st.Spec.Gates.Vulnerabilities = &delivery.VulnerabilityGate{MinSeverity: "high"}
			}
			stages = append(stages, st)
			if r.IntN(3) == 0 {
				continue
			}
			o := operation(env, svc+"-"+env+"-op", svc, delivery.OperationStatus{})
			if r.IntN(2) == 0 {
				o.Status.Phase = delivery.PhaseHeld
			}
			// a change carries verdicts of the gates its Stage runs, and checks the step draws no gate for (a suite, listed
			// in its own name)
			gates := []string{delivery.GateImpact, delivery.GateReadiness, delivery.GateSuites}
			if st.Spec.Gates.ErrorBudget != nil {
				gates = append(gates, delivery.GateErrorBudget)
			}
			if st.Spec.Gates.Waves != nil {
				gates = append(gates, delivery.GateWaves)
			}
			if st.Spec.Gates.Vulnerabilities != nil {
				gates = append(gates, delivery.GateVulnerabilities)
			}
			for _, g := range gates {
				if r.IntN(2) == 0 {
					o.Status.Verdicts = append(o.Status.Verdicts, delivery.Verdict{Gate: g, Result: results[r.IntN(len(results))]})
				}
			}
			if r.IntN(5) == 0 {
				o.Status.Approvals = append(o.Status.Approvals, delivery.ApprovalRecord{By: "alice", Decision: delivery.Approve})
			}
			ops = append(ops, o)
		}
	}
	return stages, ops
}
