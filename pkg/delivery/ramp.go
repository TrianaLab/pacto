package delivery

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// Blocker kinds only a service-wide raise lists.
const (
	// BlockerHandWritten is a Stage Pacto did not create: raise it per Stage.
	BlockerHandWritten = "hand-written-stage"
	// BlockerNotGuarded is a Stage below autonomous, or a production Stage
	// that no longer asks a person for every promote.
	BlockerNotGuarded = "not-guarded"
	// BlockerReadiness is a production readiness that does not pass.
	BlockerReadiness = "readiness"
	// BlockerNothingToLift is a service whose non-production Stages already
	// ship without a person.
	BlockerNothingToLift = "nothing-to-lift"
)

// RampProposal is the one service-wide raise a service earned, or the
// blockers that keep it from one. Anchor is the service's first Stage in
// ladder order, the one the operation is raised on.
type RampProposal struct {
	Anchor StageRef
	// Stages are the namespace/name of every non-production Stage whose
	// approval.always the raise lifts, sorted; Environments are theirs, in
	// ladder order.
	Stages       []string
	Environments []string
	// Promotions are the verified promotes the first lifted Stage earned the
	// raise with. The question's "0 rollbacks" holds by construction: any
	// rollback or freeze since a Stage's last level change blocks the raise,
	// whoever raised it (rampPersonIncidents).
	Promotions int
	// Provisions are how many of Promotions were verified provisions.
	Provisions int
	Blockers   []Blocker
}

// ProposeRamp says whether service earned one raise that lifts
// approval.always on its non-production Stages, and which ones. Every Stage
// of the service must be one Pacto created (owned: the promoter passes its
// private state, a client the label Pacto writes on the Stages it creates
// and shows the answer as a claim),
// autonomous and guarded, recording, unfrozen and verified on
// cmp.Or(spec.autonomy.proposeAfter, DefaultProposeAfter) promotes in a row
// since its last level change; and running, the contract on the production
// Stage, must declare a passing readiness at now. Production (the name rule
// over production, or the end of the service's chain) is never lifted.
func ProposeRamp(service ServiceRef, stages []StageObject, owned func(StageObject) bool, production []string, running *contract.Contract, now time.Time) RampProposal {
	var p RampProposal
	block := func(kind, subject, msg string) {
		if len(p.Blockers) < MaxBlockers {
			p.Blockers = append(p.Blockers, Blocker{Kind: kind, Subject: subject, Message: msg})
		}
	}
	ladder := ladderOrder(service, stages)
	if len(ladder) > 0 {
		p.Anchor = StageRef{Name: ladder[0].Metadata.Name, Namespace: ladder[0].Metadata.Namespace}
	}
	for _, s := range ladder {
		prod := rampProduction(s, stages, production)
		promotes, provisions := rampStageBlockers(s, prod, owned, block)
		if !prod && s.Spec.Approval.Always {
			if len(p.Stages) == 0 {
				p.Promotions, p.Provisions = promotes, provisions
			}
			p.Stages = append(p.Stages, stageKey(s))
			p.Environments = append(p.Environments, s.Spec.Environment)
		}
	}
	if v := ReadinessVerdict(running, now); v.Result != Pass {
		block(BlockerReadiness, service.Name, "the contract running in production: "+v.Message)
	}
	if len(p.Stages) == 0 {
		block(BlockerNothingToLift, service.Name, "no Stage of "+service.Name+" below production still asks a person for every promote")
	}
	slices.Sort(p.Stages)
	if len(p.Blockers) > 0 {
		p.Stages, p.Environments, p.Promotions, p.Provisions = nil, nil, 0, 0
	}
	return p
}

// rampStageBlockers blocks a service-wide raise on what s lacks, and returns
// the verified promotes and provisions s earned, and how many of them were
// provisions.
func rampStageBlockers(s StageObject, prod bool, owned func(StageObject) bool, block func(kind, subject, msg string)) (earned, provisions int) {
	name, st := stageKey(s), s.Status
	switch level := CurrentLevel(s.Spec, st); {
	case owned == nil || !owned(s):
		block(BlockerHandWritten, name, name+" was not created by Pacto: raise it per Stage")
	case level != LevelAutonomous:
		block(BlockerNotGuarded, name, name+" is on "+string(level)+", not autonomous: raise it per Stage")
	case prod && !s.Spec.Approval.Always:
		block(BlockerNotGuarded, name, name+" is production and no longer asks a person for every promote")
	}
	ev, _ := promoteEvidence(st, cmp.Or(s.Spec.Autonomy.ProposeAfter, DefaultProposeAfter), block)
	rampPersonIncidents(st, block)
	if st.Frozen {
		block(BlockerIncident, name, name+" is frozen: "+st.FrozenReason)
	}
	if !conditionIs(st, ConditionRecordStoreReady) {
		block(BlockerNoRecordStore, name, "the recorder is not writing "+name+"'s records, and every grant of autonomy must be a signed record")
	}
	for _, c := range st.Stream.Concluded {
		if c.Type == TypeProvision && slices.Contains(ev, c.UID) {
			provisions++
		}
	}
	return len(ev), provisions
}

// rampPersonIncidents blocks a service-wide raise on a rollback or freeze a
// person raised since the Stage's last level change. promoteEvidence already
// blocks the automatic ones and every failure; a per-Stage proposal lets a
// person's own rollback pass, but the raise lifts the person gate on every
// Stage and its question says 0 rollbacks.
func rampPersonIncidents(st StageStatus, block func(kind, subject, msg string)) {
	for _, c := range slices.Backward(st.Stream.Concluded) {
		if c.Type == TypeAutonomy && c.Outcome == Succeeded {
			return
		}
		if c.Person && c.Outcome != Failed && (c.Type == TypeRollback || c.Type == TypeFreeze) {
			block(BlockerIncident, c.UID, "a person's "+c.Type+" ended "+string(c.Outcome)+" since the level last changed: "+c.Reason)
		}
	}
}

// rampProduction says whether s is production among stages: by name over
// production, or by ending its service's chain (productionStage).
func rampProduction(s StageObject, stages []StageObject, production []string) bool {
	prod, _ := productionStage(PlanInput{Spec: OperationSpec{Stage: s.Metadata.Name}, Stage: s.Spec, Stages: stages, ProductionEnvironments: production})
	return prod
}

// RampProductionStage is the first production Stage of service in ladder
// order, whose running contract a service-wide raise reads the readiness
// of; nil when the service has none.
// ponytail: the first production Stage only; check every one when a
// service runs different versions in several production Stages.
func RampProductionStage(service ServiceRef, stages []StageObject, production []string) *StageObject {
	for _, s := range ladderOrder(service, stages) {
		if rampProduction(s, stages, production) {
			return &s
		}
	}
	return nil
}

// ladderOrder is service's Stages, upstream first: by how many of its own
// Stages each follows, then by namespace/name.
func ladderOrder(service ServiceRef, stages []StageObject) []StageObject {
	var own []StageObject
	for _, s := range stages {
		if s.Spec.Service == service {
			own = append(own, s)
		}
	}
	depth := func(s StageObject) int {
		d := 0
		for u := s.Spec.Candidates.UpstreamStage; u != nil && d < len(own); u = s.Spec.Candidates.UpstreamStage {
			ns := cmp.Or(u.Namespace, s.Metadata.Namespace)
			i := slices.IndexFunc(own, func(o StageObject) bool { return o.Metadata.Name == u.Name && o.Metadata.Namespace == ns })
			if i < 0 {
				break
			}
			s, d = own[i], d+1
		}
		return d
	}
	slices.SortStableFunc(own, func(a, b StageObject) int {
		return cmp.Or(cmp.Compare(depth(a), depth(b)), cmp.Compare(stageKey(a), stageKey(b)))
	})
	return own
}

func stageKey(s StageObject) string { return s.Metadata.Namespace + "/" + s.Metadata.Name }

// RampQuestion is the one question a service-wide raise asks.
func RampQuestion(service string, p RampProposal) string {
	first := ""
	if len(p.Environments) > 0 {
		first = p.Environments[0] + " "
	}
	what := "promotions"
	if p.Provisions > 0 {
		what = "promotions and provisions"
	}
	return fmt.Sprintf("Raise %s to automatic %s and approval-gated production (%d verified %s%s, 0 rollbacks)?",
		service, strings.Join(p.Environments, ", "), p.Promotions, first, what)
}

// rampGate judges a service-wide raise: only the promoter raises one, and
// it passes only when a raise recomputed from the Stages as they are now
// (in.Owned saying which Pacto created, in.From the contract running on the
// service's production Stage) has no blocker and lifts exactly the Stages
// the operation names, from the service's first Stage. Anything it cannot
// tell fails: the promoter's own raise is never accepted on an unknown. On
// a pass a person of the service team approves it. It runs at admission
// and again before the promoter applies it.
func rampGate(ctx context.Context, in PlanInput, p *Plan) {
	v := Verdict{Gate: GateAutonomy, Phase: "pre", Result: Fail, Citation: map[string]string{"stages": strings.Join(in.Spec.Params.Stages, ",")}}
	defer func() { p.Verdicts = append(p.Verdicts, v) }()
	svc := in.Stage.Service
	prodStage := RampProductionStage(svc, in.Stages, in.ProductionEnvironments)
	in.From = rampRunning(ctx, in, prodStage)
	var running *contract.Contract
	if in.From.Bundle != nil {
		running = in.From.Bundle.Contract
	}
	prop := ProposeRamp(svc, rampUnlifted(in.Stages, in.Spec.Params.Stages), in.Owned, in.ProductionEnvironments, running, in.Now)
	switch {
	case in.Class != ClassController:
		v.Message = "only the promoter raises a service-wide raise"
	case in.StagesErr != nil:
		v.Message = "the Stages cannot be listed: " + in.StagesErr.Error()
	case in.ProductionUnknown != "":
		v.Message = "Pacto cannot tell which Stages are production: " + in.ProductionUnknown
	case len(prop.Blockers) > 0:
		v.Message = svc.Name + " has not earned a service-wide raise" + blockerText(&Proposal{Blockers: prop.Blockers})
	case prop.Anchor.Name != in.Spec.Stage:
		v.Message = "a service-wide raise is raised on the first Stage of " + svc.Name + ", " + prop.Anchor.Name + ", not " + in.Spec.Stage
	case prodStage == nil || prodStage.Status.Pointer != in.From.Digest:
		v.Message = "the readiness read is not the contract running on the production Stage of " + svc.Name
	case !slices.Equal(prop.Stages, in.Spec.Params.Stages):
		v.Message = "the Stages " + svc.Name + " earns lifting now are [" + strings.Join(prop.Stages, ", ") + "], not the ones the operation names"
	default:
		v.Result = Pass
		v.Message = fmt.Sprintf("Pacto proposes a service-wide raise of %s: %d verified promotes and provisions, every Stage guarded and the production readiness passes", svc.Name, prop.Promotions)
		p.Floor = Floor{Human: true, Decision: Approve, Owners: serviceTeam(in)}
		p.Question = RampQuestion(svc.Name, prop)
	}
}

// rampUnlifted is stages with each Stage the operation lists read as still
// asking a person for every promote. The promoter lifts them before it
// writes the conclusion, so a conclusion that did not land (a stale cached
// operation, a failed Stage write) reruns this gate on Stages it already
// lifted: they must count as the approved raise, never as nothing to lift.
// A Stage that became production since is still judged production.
func rampUnlifted(stages []StageObject, listed []string) []StageObject {
	out := slices.Clone(stages)
	for i := range out {
		if slices.Contains(listed, stageKey(out[i])) {
			out[i].Spec.Approval.Always = true
		}
	}
	return out
}

// rampRunning is the revision running on prod, the production Stage under
// the policy: in.From when AssemblePlanInput (which reads no policy) already
// described it, read again through in.Candidates when the policy names
// another Stage.
func rampRunning(ctx context.Context, in PlanInput, prod *StageObject) Revision {
	if prod == nil || prod.Status.Pointer == "" || prod.Status.Pointer == in.From.Digest || in.Candidates == nil {
		return in.From
	}
	return in.Candidates(ctx, *prod, prod.Status.Pointer)
}
