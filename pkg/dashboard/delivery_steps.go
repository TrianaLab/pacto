package dashboard

import (
	"cmp"
	"context"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// The path to production, evaluated once per step and candidate (unified
// audit RC10): the gates on the step into each Stage of a service with each
// one's result for the change on it, what holds the step (pause, freeze),
// the approvals recorded, its waves and where it sits on the ladder. Every
// surface that shows a gate list, a step state, Approve or a hold reads this
// answer; none evaluates the map itself.

// The results a gate on a step has for its candidate.
const (
	StepPass     = "pass"     // its verdict passed, or a person approved
	StepFail     = "fail"     // its verdict failed, or a person rejected
	StepUnknown  = "unknown"  // its verdict is Unknown, or nobody decided before the change ended
	StepWaiting  = "waiting"  // a person's decision is asked now
	StepAccepted = "accepted" // it did not pass and a person decided past it
	StepNotRun   = "notrun"   // nothing has judged it for this candidate yet
)

// StepGateResult is one gate on a step and its result for the candidate.
type StepGateResult struct {
	Type     string `json:"type" doc:"The gate type, as LadderSegment gates name it"`
	Name     string `json:"name,omitempty" doc:"The verdict's own gate, for a check the step draws no gate for (a provider the Stage names)"`
	Block    string `json:"block,omitempty" doc:"The platform map's gate block, when the published map names one for this step"`
	Platform bool   `json:"platform" doc:"The platform map names it; false is a gate only the Stage's own delivery declaration adds"`
	Rule     string `json:"rule" doc:"The rule, in words"`
	Result   string `json:"result" enum:"pass,fail,unknown,waiting,accepted,notrun"`
	Reason   string `json:"reason,omitempty" doc:"Why it has that result, in words"`
	Cause    string `json:"cause,omitempty" doc:"Why the check could not complete a call, kept beside its reason"`
	Remedy   string `json:"remedy,omitempty" doc:"What makes a gate that failed or that Pacto could not tell pass, in words"`
	By       string `json:"by,omitempty" doc:"Who approved, rejected or accepted it"`
	At       string `json:"at,omitempty" doc:"When they decided (RFC 3339)"`
	After    bool   `json:"after,omitempty" doc:"It judges the release after it lands (the step's verify and soak gates): a gate list on the way in leaves it out unless it failed, could not tell or was accepted"`
}

// StepApproval is one decision recorded on the candidate's change.
type StepApproval struct {
	By       string            `json:"by"`
	Decision delivery.Decision `json:"decision"`
	At       string            `json:"at,omitempty"`
	Note     string            `json:"note,omitempty"`
}

// StepCounts are the gates of a step by result, the one count every surface
// says. Gates judged after release (verify, soak) are in Total and After.
type StepCounts struct {
	Total    int `json:"total"`
	Pass     int `json:"pass"`
	Fail     int `json:"fail"`
	Unknown  int `json:"unknown"`
	Waiting  int `json:"waiting"`
	Accepted int `json:"accepted"`
	NotRun   int `json:"notRun"`
	Platform int `json:"platform" doc:"Of Total, the gates the platform map names"`
	After    int `json:"after" doc:"Of Total, the gates judged after release"`
}

// StepEvaluation is the step into one Stage and its candidate.
type StepEvaluation struct {
	Cluster     string             `json:"cluster,omitempty"`
	Namespace   string             `json:"namespace"`
	Stage       string             `json:"stage"`
	Service     string             `json:"service"`
	Environment string             `json:"environment"`
	From        string             `json:"from,omitempty" doc:"The environment versions come from; empty on the ladder's first rung"`
	Path        []string           `json:"path" doc:"The environments of the Stage's ladder, in promotion order; just its own when it follows none"`
	Running     string             `json:"running,omitempty" doc:"The version the Stage runs"`
	Candidate   string             `json:"candidate,omitempty" doc:"The version the change on this step moves to; the running version when the evaluation is the record of how it landed"`
	Operation   string             `json:"operation,omitempty" doc:"The change judged: open, else the one that landed the running version"`
	Recorded    bool               `json:"recorded,omitempty" doc:"The change judged already concluded: the gates are its record"`
	Condition   string             `json:"condition" enum:"paused,failed,frozen,autohold,waiting,unverified,empty,verified" doc:"The one state the Stage is counted in on the board (counts.byEnvironment, the state filter, MCP): the same evaluation, so state leads with it"`
	State       string             `json:"state" enum:"paused,failed,frozen,autohold,waiting,failing,unknown,moving,verifying,clear,idle" doc:"paused, failed, frozen, autohold or waiting: the Stage's condition, said first (failed: its running version failed; autohold: the promoter held it); waiting: a person decides now; failing: a gate fails; unknown: a gate's verdict is Unknown; moving or verifying: the change is on its way; clear: the running version landed through every gate; idle: nothing has moved here"`
	Hold        *StepHold          `json:"hold,omitempty"`
	Gates       []StepGateResult   `json:"gates"`
	Counts      StepCounts         `json:"counts"`
	Approvals   []StepApproval     `json:"approvals"`
	Waits       string             `json:"waits,omitempty" doc:"What waits for a person's decision on this Stage: the version a held release brings, or the request and who asked (the restore asked by alice)"`
	Approve     bool               `json:"approve" doc:"The caller is offered Approve now: a person's decision is asked, nothing holds the step and the caller's decision would count"`
	Refusal     string             `json:"refusal,omitempty" doc:"Why Approve is not offered while a decision is asked (a refusal code)"`
	Waves       *delivery.WavePlan `json:"waves,omitempty"`
	Next        string             `json:"next" doc:"What the next promotion into the environment waits for, in one sentence"`
}

type stepsInput struct {
	Service     string `query:"service" doc:"Every step of this service"`
	Environment string `query:"environment" doc:"Only the step into this environment"`
	Namespace   string `query:"namespace" doc:"With operation: the namespace of the change to judge"`
	Operation   string `query:"operation" doc:"Judge the step of this change, whatever its state (a decision page)"`
}

type stepsOutput struct {
	Body struct {
		Listing
		Steps []StepEvaluation `json:"steps"`
	}
}

func (s *Server) registerSteps(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "delivery-steps", Method: http.MethodGet, Path: "/api/delivery/steps", Tags: []string{"Delivery"},
		Errors:  []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound},
		Summary: "The path to production, evaluated",
		Description: "Per Stage of a service (or the Stage of one change): the gates on the step into it with each one's result for the change on it, " +
			"what holds the step (paused or frozen), the approvals recorded, its waves, its place on the ladder and whether Approve is offered. " +
			"A paused or frozen step never offers Approve; a recorded approval reads passed."}, s.deliverySteps)
}

func (s *Server) deliverySteps(ctx context.Context, in *stepsInput) (*stepsOutput, error) {
	if in.Service == "" && in.Operation == "" {
		return nil, huma.Error400BadRequest("service or operation is required")
	}
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, err
	}
	caller, err := api.WhoAmI(ctx)
	if err != nil {
		return nil, err
	}
	stages, ops, l, f, err := s.listsAll(ctx, api, true)
	if err != nil {
		return nil, err
	}
	var judged *delivery.OperationObject
	if in.Operation != "" {
		i := slices.IndexFunc(ops, func(o delivery.OperationObject) bool {
			return o.Metadata.Name == in.Operation && (in.Namespace == "" || o.Metadata.Namespace == in.Namespace)
		})
		if i < 0 {
			return nil, Refuse(http.StatusNotFound, refusal.NotFound, "no change "+in.Operation+" you can read")
		}
		judged = &ops[i]
	}
	byKey := delivery.StagesByName(stages)
	service := in.Service
	if judged != nil {
		st := byKey[delivery.StageKey(judged.Metadata, judged.Spec.Stage)]
		if st == nil {
			return nil, Refuse(http.StatusNotFound, refusal.NotFound, "no Stage of the change "+in.Operation+" you can read")
		}
		service = st.Spec.Service.Name
	}
	svcStages, _ := ofService(stages, nil, service, "")
	var mine []delivery.StageObject
	for _, st := range svcStages {
		k := delivery.StageKey(st.Metadata, st.Metadata.Name)
		if judged != nil && k == delivery.StageKey(judged.Metadata, judged.Spec.Stage) || judged == nil && (in.Environment == "" || st.Spec.Environment == in.Environment) {
			mine = append(mine, st)
		}
	}
	out := &stepsOutput{}
	out.Body.Listing, out.Body.Steps = l, []StepEvaluation{}
	if len(mine) == 0 {
		return out, nil
	}
	inst := installationOf(ctx, api, &out.Body.Listing)
	// the service's ladders and the gates on each step, as the map and the service's ladder strip read them
	// (deliveryLadders, the platform map's gate blocks named by namedGates): one gate list per step
	ladders, _ := deliveryLadders(svcStages, nil, inst.view, readinessMinimums(ctx, f, svcStages, inst.view.Production()))
	s.namedGates(ctx, ladders)
	paused, held := pausesOf(ctx, api, &out.Body.Listing, mine), heldByStage(ops)
	access := f.access(mine)
	opsOf, heldOps := map[string][]*delivery.OperationObject{}, map[string][]*delivery.OperationObject{}
	for i := range ops {
		if ops[i].Status.Phase == delivery.PhaseHeld {
			k := delivery.StageKey(ops[i].Metadata, ops[i].Spec.Stage)
			heldOps[k] = append(heldOps[k], &ops[i])
		}
		if _, release := promotionVerbs[ops[i].Spec.Type]; release {
			k := delivery.StageKey(ops[i].Metadata, ops[i].Spec.Stage)
			opsOf[k] = append(opsOf[k], &ops[i])
		}
	}
	var on []digestsOn
	wanted := map[string]bool{}
	for i := range mine {
		wanted[delivery.StageKey(mine[i].Metadata, mine[i].Metadata.Name)] = true
		on = append(on, digestsOn{&mine[i], []string{mine[i].Status.Pointer, mine[i].Status.Candidate}})
	}
	for _, os := range opsOf {
		for _, o := range os {
			if st := byKey[delivery.StageKey(o.Metadata, o.Spec.Stage)]; st != nil && wanted[delivery.StageKey(st.Metadata, st.Metadata.Name)] {
				on = append(on, digestsOn{st, []string{o.Spec.Params.To}})
			}
		}
	}
	read := describedAll(ctx, f, nil, on...)
	for i := range mine {
		st := &mine[i]
		k := delivery.StageKey(st.Metadata, st.Metadata.Name)
		op := judged
		if op == nil {
			op = candidateOf(st, opsOf[k])
		}
		var plan *delivery.Plan
		if op == nil && st.Status.Candidate != "" && st.Status.Candidate != st.Status.Pointer {
			// a candidate nothing proposed yet: its gates as the promoter would judge them now
			if req, ok := delivery.ProgressPlanRequest(*st); ok {
				if p, err := f.at(st.Metadata.Cluster).Plan(ctx, req); err == nil {
					plan = &p.Plan
				}
			}
		}
		ev := evaluateStep(stepIn{st: st, op: op, plan: plan, hold: stepHold(st, paused[k]), ladders: ladders, upstream: upstreamEnv(st, byKey), read: read})
		ev.Counts = countStep(ev.Gates)
		ev.Condition = stageState(*st, held, paused)
		ev.Waits = waitsOf(ev, op, heldOps[k])
		ev.State, ev.Next = stepState(ev, op != nil && op.Status.Phase == delivery.PhaseHeld)
		if op != nil && op.Status.Phase == delivery.PhaseHeld && op.Status.Outcome == "" && op.Metadata.Cluster == "" {
			it := inboxItem(*op)
			acts, why := heldActions([]string{string(it.Decision)}, "", ev.Hold)
			may, unverified := waitsOn(ctx, op, it, caller, access(""))
			ev.Approve = len(acts) == 1 && may && !slices.ContainsFunc(ev.Approvals, func(a StepApproval) bool { return a.Decision == delivery.Approve })
			switch {
			case why != "":
				ev.Refusal = why
			case !may && unverified != "":
				ev.Refusal = "ApproverUnverified"
			case !may:
				ev.Refusal = cmp.Or(answerRefusal(op, caller, it.Decision, func() delivery.WorkloadAccess {
					return delivery.OperationAccess(ctx, access(""), it.Namespace, op.Spec)
				}), "NotPermitted")
			}
		}
		out.Body.Steps = append(out.Body.Steps, ev)
	}
	slices.SortFunc(out.Body.Steps, func(a, b StepEvaluation) int {
		return cmp.Or(cmp.Compare(slices.Index(a.Path, a.Environment), slices.Index(b.Path, b.Environment)), cmp.Compare(a.Environment, b.Environment),
			cmp.Compare(a.Cluster, b.Cluster), cmp.Compare(a.Namespace, b.Namespace))
	})
	return out, nil
}

// candidateOf is the change a step's gates are judged for: its open release
// change (the newest), else the concluded one that landed what the Stage runs.
func candidateOf(st *delivery.StageObject, ops []*delivery.OperationObject) *delivery.OperationObject {
	newest := func(a, b *delivery.OperationObject) int {
		return cmp.Or(cmp.Compare(b.Metadata.CreationTimestamp, a.Metadata.CreationTimestamp), cmp.Compare(b.Status.Seq, a.Status.Seq), cmp.Compare(b.Metadata.Name, a.Metadata.Name))
	}
	ops = slices.SortedFunc(slices.Values(ops), newest)
	if i := slices.IndexFunc(ops, func(o *delivery.OperationObject) bool { return o.Status.Phase != delivery.PhaseConcluded }); i >= 0 {
		return ops[i]
	}
	if st.Status.Pointer == "" {
		return nil
	}
	if i := slices.IndexFunc(ops, func(o *delivery.OperationObject) bool {
		return o.Status.Outcome == delivery.Succeeded && cmp.Or(o.Status.Pointer.After, o.Spec.Params.To) == st.Status.Pointer
	}); i >= 0 {
		return ops[i]
	}
	return nil
}

type stepIn struct {
	st       *delivery.StageObject
	op       *delivery.OperationObject // the change judged; nil when none
	plan     *delivery.Plan            // with no change: the candidate's plan now
	hold     *StepHold
	ladders  []DeliveryLadder
	upstream string // the environment the Stage takes versions from, "" when none
	read     map[string]delivery.Described
}

// evaluateStep is the one evaluation of a step: each gate's result for the
// change judged (or the candidate's plan), the approvals recorded and where
// the step sits on its ladder.
func evaluateStep(in stepIn) StepEvaluation {
	st := in.st
	ev := StepEvaluation{Cluster: st.Metadata.Cluster, Namespace: st.Metadata.Namespace, Stage: st.Metadata.Name, Service: st.Spec.Service.Name,
		Environment: st.Spec.Environment, Running: in.read[st.Status.Pointer].Version, Hold: in.hold}
	var gates []SegmentGate
	ev.Path, ev.From, gates = stepOnLadder(in.ladders, st.Spec.Environment, in.upstream)
	j := gateJudgement{env: st.Spec.Environment, approvals: []StepApproval{}}
	if o := in.op; o != nil {
		ev.Operation, ev.Recorded = o.Metadata.Name, o.Status.Phase == delivery.PhaseConcluded
		ev.Candidate = cmp.Or(in.read[o.Spec.Params.To].Version, planVersion(o.Status.Plan))
		j = judgementOf(o, st.Spec.Environment, ev.Candidate)
		if p := o.Status.Plan; p != nil {
			ev.Waves = p.Waves
		}
	} else if in.plan != nil {
		ev.Candidate, ev.Waves = cmp.Or(in.read[st.Status.Candidate].Version, in.plan.ToVersion), in.plan.Waves
		j.verdicts, j.judged, j.candidate = in.plan.Verdicts, true, ev.Candidate
	}
	ev.Gates, ev.Approvals = judgeGates(gates, j), j.approvals
	return ev
}

// gateJudgement is what a step's gates are judged from: the change's verdicts
// (or a plan's), the decisions recorded on it and whether a person is asked.
type gateJudgement struct {
	op        *delivery.OperationObject // the change judged; nil for a plan or nothing
	verdicts  []delivery.Verdict
	approvals []StepApproval
	owners    []string
	asked     bool // held before it applied: the change waits for a person whatever its gates say
	judged    bool // a change or a plan is judged
	env       string
	candidate string
}

// judgementOf is what o's gates are judged from on the step into env.
func judgementOf(o *delivery.OperationObject, env, candidate string) gateJudgement {
	j := gateJudgement{op: o, verdicts: o.Status.Verdicts, approvals: []StepApproval{}, judged: true, env: env, candidate: candidate, asked: asksPerson(o)}
	if p := o.Status.Plan; p != nil {
		if len(j.verdicts) == 0 {
			j.verdicts = p.Verdicts
		}
		j.owners = p.Floor.Owners
	}
	for _, a := range o.Status.Approvals {
		j.approvals = append(j.approvals, StepApproval{By: a.By, Decision: a.Decision, At: cmp.Or(a.AccessAt, a.AuthTime), Note: a.Note})
	}
	return j
}

// asksPerson is whether o's person gate waits for an approval now: held
// before it applied, with no outcome. A change held after it shipped asks a
// person to accept its Unknown verify gates or reject it, never to approve:
// its verify gate reads unknown. The step evaluation and the ladder's segment
// states read it through judgeGates.
func asksPerson(o *delivery.OperationObject) bool {
	return o.Status.Phase == delivery.PhaseHeld && o.Status.Outcome == "" && !o.Status.Applied
}

// judgeGates is the one judgement of a step's gates for one change or plan:
// each gate's result, then a check the step draws no gate for in its own name.
// The step evaluation and the ladder's segment states both read it.
func judgeGates(gates []SegmentGate, j gateJudgement) []StepGateResult {
	out := []StepGateResult{}
	if j.approvals == nil {
		j.approvals = []StepApproval{}
	}
	decided := func(d delivery.Decision) *StepApproval {
		i := slices.IndexFunc(j.approvals, func(a StepApproval) bool { return a.Decision == d })
		if i < 0 {
			return nil
		}
		return &j.approvals[i]
	}
	approved, rejected, accepted := decided(delivery.Approve), decided(delivery.Reject), decided(delivery.AcceptUnknown)
	byType := gateVerdicts(j.verdicts)
	if (j.asked || approved != nil || rejected != nil) && !slices.ContainsFunc(gates, func(g SegmentGate) bool { return g.Type == GateTypePerson }) {
		// a change held for a person on a step whose level lets changes go on their own (a gate it failed made a person
		// necessary), or one a person decided: the person's gate is listed, so a recorded approval is never left out
		gates = append(slices.Clip(gates), SegmentGate{Type: GateTypePerson, Rule: "A person approves: this change needs one"})
		slices.SortStableFunc(gates, func(a, b SegmentGate) int {
			return cmp.Compare(slices.Index(mapGateOrder, a.Type), slices.Index(mapGateOrder, b.Type))
		})
	}
	o := j.op
	for _, g := range gates {
		r := StepGateResult{Type: g.Type, Block: g.Block, Platform: g.Block != "", Rule: g.Rule, Result: StepNotRun, After: g.Type == GateTypeVerify || g.Type == GateTypeSoak}
		tv := byType[g.Type]
		fail, unknown, pass := tv.fail, tv.unknown, tv.pass
		past := func(by *StepApproval, why string) {
			r.Result, r.By, r.At, r.Reason = StepAccepted, by.By, by.At, why+", accepted by "+by.By
		}
		switch {
		case g.Type == GateTypePerson && approved != nil:
			r.Result, r.By, r.At, r.Reason = StepPass, approved.By, approved.At, "Approved by "+approved.By
		case g.Type == GateTypePerson && rejected != nil:
			r.Result, r.By, r.At, r.Reason = StepFail, rejected.By, rejected.At, "Rejected by "+rejected.By+whySaid(rejected.Note)
		case g.Type == GateTypePerson && j.asked:
			r.Result, r.Reason = StepWaiting, "Waits for a person"+teamsSaid(j.owners)
		case fail != nil && approved != nil:
			past(approved, cmp.Or(fail.Message, "It did not pass"))
		case fail != nil:
			r.Result, r.Reason = StepFail, cmp.Or(fail.Message, "It did not pass")
		case unknown != nil && cmp.Or(accepted, approved) != nil:
			past(cmp.Or(accepted, approved), cmp.Or(unknown.Message, "Pacto could not tell"))
		case unknown != nil:
			r.Result, r.Reason = StepUnknown, cmp.Or(unknown.Message, "Pacto could not tell")
		case pass != nil:
			r.Result, r.Reason = StepPass, pass.Message
		case g.Type == GateTypePerson && o != nil && o.Status.Phase == delivery.PhaseConcluded:
			if o.Status.Outcome == delivery.Succeeded {
				r.Result, r.Reason = StepPass, "No person was asked: the Stage's level let it go on its own"
			} else {
				r.Result, r.Reason = StepUnknown, "Nobody approved before it "+strings.ToLower(cmp.Or(string(o.Status.Outcome), "ended"))
			}
		case r.After && o != nil && o.Status.Outcome == delivery.Succeeded && o.Status.Verification == delivery.Verified:
			r.Result, r.Reason = StepPass, "Verified after release"
		case !j.judged:
			r.Reason = "Nothing has moved into " + j.env + " yet"
		default:
			r.Reason = "Not run yet for " + cmp.Or(j.candidate, "this change")
		}
		for _, v := range []*delivery.Verdict{fail, unknown} {
			if v != nil && r.Cause == "" {
				r.Cause = v.Cause
			}
		}
		r.Remedy = remedyOf(r)
		out = append(out, r)
	}
	// a check the step draws no gate for is listed after them in its own name: every one where the Stage is on no step (a
	// flat organization), else only one that did not pass, so a failing provider check is never left out
	for _, v := range j.verdicts {
		t := gateTypeOfVerdict(v.Gate)
		if t == "" || slices.ContainsFunc(gates, func(g SegmentGate) bool { return g.Type == t }) || len(gates) > 0 && v.Result == delivery.Pass {
			continue
		}
		r := StepGateResult{Type: t, Name: v.Gate, Rule: v.Gate, Reason: v.Message, Cause: v.Cause}
		switch v.Result {
		case delivery.Pass:
			r.Result = StepPass
		case delivery.Fail:
			r.Result, r.Reason = StepFail, cmp.Or(v.Message, "It did not pass")
		default:
			r.Result, r.Reason = StepUnknown, cmp.Or(v.Message, "Pacto could not tell")
		}
		r.Remedy = remedyOf(r)
		out = append(out, r)
	}
	return out
}

// remedies are what makes a gate of a type pass, once it failed and once
// Pacto could not tell; any other type takes the "" row.
var remedies = map[string][2]string{
	GateTypeBudget: {"It passes on its own once enough of the error budget remains again: Pacto reads it again at every re-check. To move now, a person approves past it",
		"It passes once a source answers with the budget; until then a person can accept the unknown"},
	GateTypeReadiness: {"It passes once the service declares what raises its readiness score: open its Readiness section", ""},
	GateTypeVuln: {"It passes once a version without them is published, or a signed VEX statement or exception covers them",
		"It passes once a fresh signed scan of this version is attached; until then a person can accept the unknown"},
	"": {"It passes once its cause is fixed: the promoter checks the change again", ""},
}

// remedyOf is what makes r pass, "" when it passed, waits for a person or has not run.
func remedyOf(r StepGateResult) string {
	i := map[string]int{StepFail: 0, StepUnknown: 1}
	k, ok := i[r.Result]
	if !ok || r.Type == GateTypePerson {
		return ""
	}
	if m, known := remedies[r.Type]; known && m[k] != "" {
		return m[k]
	}
	return cmp.Or(remedies[""][k], "A person can accept the unknown in the Approve dialog")
}

// planVersion is the version a plan names, "" with no plan.
func planVersion(p *delivery.Plan) string {
	if p == nil {
		return ""
	}
	return p.ToVersion
}

// teamsSaid is " from team a, b", or "" with none named.
func teamsSaid(teams []string) string {
	if len(teams) == 0 {
		return ""
	}
	return " from team " + strings.Join(teams, ", ")
}

// upstreamEnv is the environment st takes versions from, "" when none.
func upstreamEnv(st *delivery.StageObject, byKey map[string]*delivery.StageObject) string {
	if up := upstreamStageOf(st, byKey); up != nil {
		return up.Spec.Environment
	}
	return ""
}

// stepOnLadder is where the step into env sits: its ladder's stations, the
// environment before it and the gates on that step, from the ladder whose
// step comes from upstream (else the first that steps into env). A Stage on
// no ladder, or on its first rung, has no step and no gates.
func stepOnLadder(ladders []DeliveryLadder, env, upstream string) ([]string, string, []SegmentGate) {
	var at *DeliveryLadder
	for i := range ladders {
		if j := slices.Index(ladders[i].Stations, env); j > 0 && (at == nil || ladders[i].Stations[j-1] == upstream) {
			at = &ladders[i]
		}
	}
	if at == nil {
		for i := range ladders {
			if slices.Contains(ladders[i].Stations, env) {
				return ladders[i].Stations, "", nil
			}
		}
		return []string{env}, upstream, nil
	}
	j := slices.Index(at.Stations, env)
	from := at.Stations[j-1]
	for _, seg := range at.Segments {
		if seg.From == from && seg.To == env {
			return at.Stations, from, seg.Gates
		}
	}
	return at.Stations, from, nil
}

// countStep counts gates by result.
func countStep(gs []StepGateResult) StepCounts {
	c := StepCounts{Total: len(gs)}
	for _, g := range gs {
		if g.Platform {
			c.Platform++
		}
		if g.After {
			c.After++
		}
		switch g.Result {
		case StepPass:
			c.Pass++
		case StepFail:
			c.Fail++
		case StepUnknown:
			c.Unknown++
		case StepWaiting:
			c.Waiting++
		case StepAccepted:
			c.Accepted++
		default:
			c.NotRun++
		}
	}
	return c
}

// stepState is the step's one state word and the sentence saying what the
// next promotion into its environment waits for. It leads with the Stage's
// condition (stageState, the state the board counts it in): while paused,
// failed, frozen, on auto-hold or waiting for a person, that is said first,
// whatever the gates say. held: the change judged is held for a decision.
func stepState(ev StepEvaluation, held bool) (string, string) {
	env, ver := ev.Environment, cmp.Or(ev.Candidate, "the next version")
	named := func(result string) []string {
		var out []string
		for _, g := range ev.Gates {
			if g.Result == result {
				out = append(out, gateTypeWords(g.Type))
			}
		}
		return out
	}
	open := ev.Operation != "" && !ev.Recorded
	why := ""
	if ev.Hold != nil {
		why = strings.TrimRight(ev.Hold.Why, ". ")
	}
	switch ev.Condition {
	case "paused":
		return "paused", "Paused" + whySaid(why) + ". Nothing moves into " + env + " until Pacto reads the Stage again; no person decides it."
	case "failed":
		return "failed", cmp.Or(ev.Running, "Its running version") + " failed in " + env + ". Nothing moves into " + env + " until it is fixed or rolled back."
	case "frozen":
		said := "Frozen" + whySaid(why)
		if w, ok := strings.CutPrefix(why, "frozen "); ok {
			said = "Frozen " + w // the promoter's words already say it: "frozen by alice while …"
		}
		return "frozen", said + ". Nothing moves into " + env + " until a person unfreezes it."
	case "autohold":
		return "autohold", "On auto-hold. Nothing moves into " + env + " until a person unfreezes it."
	case "waiting":
		switch {
		case open && held && ev.Counts.Waiting > 0:
			return "waiting", ver + " waits for a person to approve it into " + env + "."
		case open && held && ev.Counts.Unknown > 0:
			return "waiting", ver + " landed in " + env + " but Pacto cannot tell " + strings.Join(named(StepUnknown), ", ") + ": it waits for a person to accept that or reject it."
		case open && held:
			return "waiting", ver + " waits for a person's decision at " + env + "."
		}
		w := cmp.Or(ev.Waits, "another change")
		return "waiting", strings.ToUpper(w[:1]) + w[1:] + " waits for a person's decision at " + env + "."
	}
	switch {
	case (open || ev.Operation == "" && ev.Candidate != "") && ev.Counts.Fail > 0:
		return "failing", ver + " is held at " + env + " by " + strings.Join(named(StepFail), ", ") + "."
	case (open || ev.Operation == "" && ev.Candidate != "") && ev.Counts.Unknown > 0:
		return "unknown", ver + " waits at " + env + ": Pacto cannot tell " + strings.Join(named(StepUnknown), ", ") + "."
	case open && ev.Counts.NotRun > ev.Counts.After:
		return "moving", ver + " is on its way into " + env + "."
	case open:
		return "verifying", ver + " landed in " + env + " and is being verified."
	case ev.Running == "" && ev.Operation == "" && ev.Counts.Total == ev.Counts.After:
		return "idle", "Nothing has moved into " + env + " yet."
	case ev.Running == "" && ev.Operation == "":
		return "idle", "Nothing has moved into " + env + " yet; a new version passes " + strconv.Itoa(ev.Counts.Total-ev.Counts.After) + " gates on the way in."
	case ev.Operation == "" && ev.Candidate != "" && ev.Candidate != ev.Running:
		if slices.ContainsFunc(ev.Gates, func(g StepGateResult) bool { return g.Type == GateTypePerson }) {
			return "clear", ver + " can move into " + env + "; a person approves it once it is proposed."
		}
		return "clear", ver + " can move into " + env + " on its own once its gates pass."
	}
	if slices.ContainsFunc(ev.Gates, func(g StepGateResult) bool { return g.Type == GateTypePerson }) {
		return "clear", "The next promotion into " + env + " waits for a person's approval."
	}
	return "clear", "The next promotion into " + env + " goes on its own once its gates pass."
}

// waitsOf names what waits for a person's decision on the step's Stage: the
// candidate when the change judged is held, else the first held request by its
// kind and who asked; "" when nothing is held.
func waitsOf(ev StepEvaluation, op *delivery.OperationObject, held []*delivery.OperationObject) string {
	if op != nil && op.Status.Phase == delivery.PhaseHeld {
		return cmp.Or(ev.Candidate, "a change")
	}
	if len(held) == 0 {
		return ""
	}
	o := held[0]
	said := "the " + strings.ReplaceAll(path.Base(o.Spec.Type), "-", " ")
	if o.Spec.Actor.User != "" {
		said += " asked by " + o.Spec.Actor.User
	}
	return said
}

func whySaid(why string) string {
	if why == "" {
		return ""
	}
	return ": " + why
}

// gateTypeWords names a gate type in words.
func gateTypeWords(t string) string {
	return map[string]string{GateTypeCheck: "the contract check", GateTypeImpact: "the impact check", GateTypeReadiness: "readiness",
		GateTypeVuln: "the vulnerability gate", GateTypeBudget: "the error budget", GateTypeWaves: "waves", GateTypePerson: "a person's approval",
		GateTypeVerify: "verification", GateTypeSoak: "the soak window", GateTypePolicy: "a policy", GateTypeWindow: "the change window",
		GateTypeExternal: "an external check", GateTypeRuntime: "the runtime match"}[t]
}
