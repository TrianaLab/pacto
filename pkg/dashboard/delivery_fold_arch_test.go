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
// shaped. Over generated fleets of Stages (every gate a Stage can declare, every level) with up to three changes each, for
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
		f := foldFleet{stages: stages, ladders: ladders, release: release, byKey: map[string]*delivery.StageObject{}}
		for i := range stages {
			f.byKey[delivery.StageKey(stages[i].Metadata, stages[i].Metadata.Name)] = &stages[i]
		}
		for _, l := range ladders {
			for _, seg := range l.Segments {
				judged, holding := f.checkHeld(t, seed, seg)
				checkSegmentFold(t, seed, seg, judged, holding)
			}
		}
	}
}

// foldFleet is one generated fleet the fold test reads: its Stages (by key too), its ladders and each Stage's release
// changes.
type foldFleet struct {
	stages  []delivery.StageObject
	byKey   map[string]*delivery.StageObject
	ladders []DeliveryLadder
	release map[string][]*delivery.OperationObject
}

// checkHeld folds the step evaluations of the Stages that step into seg: the Stages judging each group (judged), those
// whose evaluation holds on it for its open change (holding), each group listed once by an evaluation, and seg's held
// count equal to the evaluations' judged changes that wait for a person.
func (f foldFleet) checkHeld(t *testing.T, seed uint64, seg LadderSegment) (judged, holding map[string]int) {
	t.Helper()
	judged, holding = map[string]int{}, map[string]int{}
	held := 0 // the Stages whose judged change waits for a person
	for i := range f.stages {
		st := &f.stages[i]
		if st.Spec.Environment != seg.To || upstreamEnv(st, f.byKey) != seg.From {
			continue
		}
		op := candidateOf(st, f.release[delivery.StageKey(st.Metadata, st.Metadata.Name)])
		ev := evaluateStep(stepIn{st: st, op: op, ladders: f.ladders, upstream: seg.From})
		// a concluded change is the step's record: it holds nothing
		open := op != nil && !ev.Recorded
		if open && op.Status.Phase == delivery.PhaseHeld {
			held++
		}
		foldEvaluation(t, seed, ev, open, judged, holding)
	}
	if seg.Held != held {
		t.Errorf("seed %d %s>%s: the step says %d held, the evaluations wait on %d", seed, seg.From, seg.To, seg.Held, held)
	}
	return judged, holding
}

// foldEvaluation adds one step evaluation's judged groups to judged and, when its change is open, the groups it fails
// or waits on to holding; an evaluation that lists a group twice fails the test.
func foldEvaluation(t *testing.T, seed uint64, ev StepEvaluation, open bool, judged, holding map[string]int) {
	t.Helper()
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
		if open && (g.Result == StepFail || g.Result == StepWaiting) {
			holding[grp]++
		}
	}
}

// checkSegmentFold holds seg's gates equal to the fold of its Stages' evaluations: a group listed exactly when an
// evaluation judges it, its Stages count, whether it holds and how many it counts held.
func checkSegmentFold(t *testing.T, seed uint64, seg LadderSegment, judged, holding map[string]int) {
	t.Helper()
	listed, stagesOf, holds := map[string]bool{}, map[string]int{}, map[string]bool{}
	count, types := map[string]int{}, map[string]int{}
	for _, g := range seg.Gates {
		grp := facts.GateGroup(g.Type)
		listed[grp], stagesOf[grp], holds[grp] = true, g.Stages, holds[grp] || g.State == GateHolding
		count[grp], types[grp] = max(count[grp], g.Holds), types[grp]+1
	}
	for grp := range listed {
		if stagesOf[grp] != judged[grp] {
			t.Errorf("seed %d %s>%s %s: the step says %d Stages, %d evaluations judge it", seed, seg.From, seg.To, grp, stagesOf[grp], judged[grp])
		}
		if holds[grp] != (holding[grp] > 0) {
			t.Errorf("seed %d %s>%s %s: the step holds %v, the evaluations hold it: %v", seed, seg.From, seg.To, grp, holds[grp], holding[grp] > 0)
		}
		// one gate of a group counts each Stage its evaluation holds; a group's gates each count at most those
		if types[grp] == 1 && count[grp] != holding[grp] || count[grp] > holding[grp] {
			t.Errorf("seed %d %s>%s %s: the step counts %d held, %d evaluations hold it", seed, seg.From, seg.To, grp, count[grp], holding[grp])
		}
	}
	for grp := range judged {
		if !listed[grp] {
			t.Errorf("seed %d %s>%s: an evaluation judges %s, the step lists no gate of it", seed, seg.From, seg.To, grp)
		}
	}
}

// ladderFixture is a generated fleet: services on test → prod, each Stage declaring a random set of gates at a random
// level, and up to three changes per Stage (held, running, concluded, one-off) with random verdicts and decisions.
func ladderFixture(r *rand.Rand) ([]delivery.StageObject, []delivery.OperationObject) {
	var stages []delivery.StageObject
	var ops []delivery.OperationObject
	for s := range 1 + r.IntN(4) {
		svc := "svc" + strconv.Itoa(s)
		for _, env := range []string{"test", "prod"} {
			st := randomLadderStage(r, svc, env)
			stages = append(stages, st)
			// up to three changes per Stage: older ones still held beside a newer one, concluded ones and one-off requests,
			// so a rule that judges any change but the one the step evaluation judges fails here
			for n := range r.IntN(4) {
				ops = append(ops, randomLadderChange(r, st, svc, env, n))
			}
		}
	}
	return stages, ops
}

// randomLadderStage is svc's Stage in env (stepping from test into prod) at a random level, maybe always asking a
// person, with a random set of the error budget, waves and vulnerability gates.
func randomLadderStage(r *rand.Rand, svc, env string) delivery.StageObject {
	levels := []delivery.Level{delivery.LevelObserve, delivery.LevelAdvise, delivery.LevelAutonomous, ""}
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
	return st
}

// randomLadderChange is change n on st: held, concluded failed or running, maybe a one-off restore, with random
// verdicts of the gates st runs and maybe a decision.
func randomLadderChange(r *rand.Rand, st delivery.StageObject, svc, env string, n int) delivery.OperationObject {
	results := []delivery.Result{delivery.Pass, delivery.Fail, delivery.Unknown}
	o := operation(env, svc+"-"+env+"-op"+strconv.Itoa(n), svc, delivery.OperationStatus{Seq: int64(n)})
	o.Metadata.CreationTimestamp = "2026-01-0" + strconv.Itoa(1+r.IntN(3)) + "T00:00:00Z"
	switch r.IntN(4) {
	case 0:
		o.Status.Phase = delivery.PhaseHeld
	case 1:
		o.Status.Phase, o.Status.Outcome = delivery.PhaseConcluded, delivery.Failed
	}
	if r.IntN(6) == 0 {
		o.Spec.Type = delivery.TypeRestore
	}
	for _, g := range stageGateNames(st) {
		if r.IntN(2) == 0 {
			o.Status.Verdicts = append(o.Status.Verdicts, delivery.Verdict{Gate: g, Result: results[r.IntN(len(results))]})
		}
	}
	if r.IntN(5) == 0 {
		o.Status.Approvals = append(o.Status.Approvals, delivery.ApprovalRecord{By: "alice", Decision: delivery.Approve})
	}
	return o
}

// stageGateNames is the gates a change on st carries verdicts of: those st runs, and checks the step draws no gate for
// (a suite, listed in its own name).
func stageGateNames(st delivery.StageObject) []string {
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
	return gates
}
