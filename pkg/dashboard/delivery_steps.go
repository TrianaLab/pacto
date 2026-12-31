package dashboard

import (
	"cmp"
	"context"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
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
	// StepNotHere: a gate the step runs on other Stages that this Stage does not run (SegmentGate on), so its evidence is
	// not observable in this environment. Unknown family (can't observe is no contradiction): never a pass, never a failure.
	StepNotHere = "nothere"
)

// StepGateResult is one gate on a step and its result for the candidate.
type StepGateResult struct {
	Type     string `json:"type" doc:"The gate type, as LadderSegment gates name it"`
	Name     string `json:"name,omitempty" doc:"The verdict's own gate, for a check the step draws no gate for (a provider the Stage names)"`
	Block    string `json:"block,omitempty" doc:"The platform map's gate block, when the published map names one for this step"`
	Platform bool   `json:"platform" doc:"The platform map names it; false is a gate only the Stage's own delivery declaration adds"`
	Rule     string `json:"rule" doc:"The rule, in words"`
	Result   string `json:"result" enum:"pass,fail,unknown,waiting,accepted,notrun,nothere"`
	// Verdict and Accept are the decision's served judgement (W9): what the evidence says, whoever decided, and whether a
	// decision accepts it as an unknown. A page that offers a decision reads these, never Result, to say a gate's kind.
	Verdict   delivery.Kind           `json:"verdict" enum:"Pass,Fail,Unknown,NotApplicable" doc:"What the gate's evidence says of the candidate, whoever decided: Pass, Fail, Unknown (Pacto cannot tell, or it has not run) or NotApplicable (this Stage does not run it). A person's gate is Pass once approved, Fail once rejected and Unknown while it waits"`
	Accept    bool                    `json:"accept,omitempty" doc:"A decision on the change accepts this gate as an unknown: its verdict is Unknown, the plan's floor names it among the unknowns a person accepts, and nobody decided yet. Only an Unknown asks; a Fail, a pass, a person's gate and a gate that is not applicable never do"`
	Accepts   []delivery.UnknownCheck `json:"accepts,omitempty" maxItems:"64" doc:"With accept, the plan's unknowns this gate stands for, by gate and check: what a decision that accepts it sends (the decide body's accepts) and the signed record names"`
	Reason    string                  `json:"reason,omitempty" doc:"Why it has that result, in words"`
	Reasons   []string                `json:"reasons,omitempty" maxItems:"32" doc:"The impact check on a partial graph: each reason it could not check every caller, in plain words (delivery.PartialGraphReasons), the ones its reason joins, so a page lists them one per line"`
	Cause     string                  `json:"cause,omitempty" doc:"Why the check could not complete a call, kept beside its reason"`
	Remedy    string                  `json:"remedy,omitempty" doc:"What makes a gate that failed or that Pacto could not tell pass, in words"`
	By        string                  `json:"by,omitempty" doc:"Who approved, rejected or accepted it"`
	At        string                  `json:"at,omitempty" doc:"When they decided (RFC 3339)"`
	Measured  string                  `json:"measured,omitempty" doc:"The value the gate read for the candidate, in words (12%, 50, 2 at or above high); absent when it read none"`
	Threshold string                  `json:"threshold,omitempty" doc:"What the gate needs, in words (at least 25%, at least 80, none at or above high)"`
	Blocking  bool                    `json:"blocking,omitempty" doc:"The measured value meets the gate's blocking threshold: the gate never reads pass unless a person accepted it"`
	// Score and MinScore are a readiness gate's figures (convergence round 3, item 10): what a page says the candidate
	// needs ("now 62 of 80") reads them, never a number taken from the reason's words.
	Score    *int `json:"score,omitempty" doc:"A readiness gate: the readiness score the candidate declares; absent when the gate read none"`
	MinScore *int `json:"minScore,omitempty" doc:"A readiness gate: the score the gate needs; absent when the gate read none"`
	After    bool `json:"after,omitempty" doc:"It judges the release after it lands (the step's verify and soak gates): a gate list on the way in leaves it out unless it failed, could not tell or was accepted"`
	In       bool `json:"in" doc:"A gate list on the way in shows it: every gate but one judged after release that passed or has not run (counts.in counts these)"`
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
	NotHere  int `json:"notHere" doc:"Gates this Stage does not run, whose evidence is not observable here: never a pass, never a failure"`
	Platform int `json:"platform" doc:"Of Total, the gates the platform map names"`
	After    int `json:"after" doc:"Of Total, the gates judged after release"`
	In       int `json:"in" doc:"Of Total, the gates a list on the way in shows (each gate's in): the figure a step's gate chip says"`
	InPlat   int `json:"inPlatform" doc:"Of In, the gates the platform map names"`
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
	Frozen      bool               `json:"frozen" doc:"A person froze the Stage, paused or not: Unfreeze applies and Freeze does not (the Stage operations read this)"`
	Verified    bool               `json:"verified" doc:"The Stage's running digest passed its verify gates here"`
	Paused      bool               `json:"paused" doc:"Pacto cannot read the Stage now (its promoter is down or degraded): nothing applies, so Promote is not offered"`
	Held        bool               `json:"held" doc:"The Stage's condition holds the step (paused, failed, frozen, on auto-hold or waiting for a person): next says the hold first"`
	Gates       []StepGateResult   `json:"gates"`
	Counts      StepCounts         `json:"counts"`
	Approvals   []StepApproval     `json:"approvals"`
	Consumers   []string           `json:"consumers" nullable:"true" doc:"Who the change reaches: the consumers its impact floor names joined with the services the fleet sees calling the service, each once; null when Pacto could not read who calls it"`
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
	Blocked     bool   `query:"blocked" doc:"With no service and no operation: every step into a prod Stage whose newest candidate nothing proposed yet and whose gates fail now (the promoter's plan refuses it), over every service you may read"`
	Held        bool   `query:"held" doc:"With no service and no operation: every step whose Stage is paused, failed, frozen or on auto-hold, over every service you may read (the Delivery board's held chips, in next's words)"`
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
	if in.Service == "" && in.Operation == "" && !in.Blocked && !in.Held {
		return nil, huma.Error400BadRequest("service, operation, blocked or held is required")
	}
	sc, l, done, err := s.stepsRead(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	out := &stepsOutput{}
	out.Body.Listing, out.Body.Steps = l, []StepEvaluation{}
	sc.listing = &out.Body.Listing
	if in.Service == "" && in.Operation == "" && in.Held {
		out.Body.Steps = append(out.Body.Steps, s.heldSteps(ctx, sc)...)
		return out, nil
	}
	if in.Service == "" && in.Operation == "" {
		out.Body.Steps = append(out.Body.Steps, s.blockedSteps(ctx, sc)...)
		return out, nil
	}
	judged, service, err := stepsScope(in, sc.ops, sc.byKey)
	if err != nil {
		return nil, err
	}
	out.Body.Steps = s.serviceSteps(ctx, sc, judged, service, in.Environment)
	return out, nil
}

// heldSteps is the held read: every step whose Stage is paused, failed, frozen or on auto-hold, over every service.
func (s *Server) heldSteps(ctx context.Context, sc stepsCtx) []StepEvaluation {
	var out []StepEvaluation
	paused := pausesOf(ctx, sc.api, sc.listing, sc.stages)
	for _, service := range heldServices(sc.stages, heldByStage(sc.ops), paused) {
		for _, ev := range s.serviceSteps(ctx, sc, nil, service, "") {
			if delivery.StateHolds(ev.Condition) && ev.Condition != "waiting" {
				out = append(out, ev)
			}
		}
	}
	return out
}

// blockedSteps is the blocked read: every step into a prod Stage whose newest candidate nothing proposed yet and whose
// gates fail now, over every service.
func (s *Server) blockedSteps(ctx context.Context, sc stepsCtx) []StepEvaluation {
	var out []StepEvaluation
	for _, service := range blockedServices(sc.stages, sc.ops) {
		for _, ev := range s.serviceSteps(ctx, sc, nil, service, "") {
			if ev.Operation == "" && ev.State == "failing" && envTier(ev.Environment) == "prod" {
				out = append(out, ev)
			}
		}
	}
	return out
}

// stepsRead is the one read of the Stages and changes every step is evaluated from, with its listing. A facts answer
// (withStepsRead, factsLive) reads it once for every service it evaluates: a read per service listed every Stage and
// change of the fleet again, so the Fix order over everything (todo.fix, keepsFirst) read the whole delivery store once
// per service with a problem and a x1000 tab waited a minute for its To do. done releases the shared read for the next
// service (serviceSteps writes its listing): call it when the answer is built.
func (s *Server) stepsRead(ctx context.Context) (stepsCtx, Listing, func(), error) {
	m, _ := ctx.Value(stepsReadKey{}).(*stepsShared)
	if m == nil {
		sc, l, err := s.readSteps(ctx)
		return sc, l, func() {}, err
	}
	m.once.Do(func() { m.sc, m.l, m.err = s.readSteps(ctx) })
	if m.err != nil {
		return stepsCtx{}, Listing{}, nil, m.err
	}
	m.mu.Lock()
	return m.sc, m.l, m.mu.Unlock, nil
}

func (s *Server) readSteps(ctx context.Context) (stepsCtx, Listing, error) {
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return stepsCtx{}, Listing{}, err
	}
	caller, err := api.WhoAmI(ctx)
	if err != nil {
		return stepsCtx{}, Listing{}, err
	}
	stages, ops, l, f, err := s.listsAll(ctx, api, true)
	if err != nil {
		return stepsCtx{}, Listing{}, err
	}
	return stepsCtx{api: api, caller: caller, stages: stages, ops: ops, f: f, byKey: delivery.StagesByName(stages)}, l, nil
}

// stepsShared is the one stepsRead of a facts answer; mu lets one service's evaluation at a time write its listing.
type stepsShared struct {
	once sync.Once
	mu   sync.Mutex
	sc   stepsCtx
	l    Listing
	err  error
}

type stepsReadKey struct{}

// withStepsRead is ctx reading the Stages and changes once for every step evaluated under it (one facts answer).
func withStepsRead(ctx context.Context) context.Context {
	return context.WithValue(ctx, stepsReadKey{}, &stepsShared{})
}

// stepsCtx is what every service's steps are evaluated from: one read of the
// Stages and changes for the whole answer.
type stepsCtx struct {
	api     DeliveryAPI
	caller  delivery.Caller
	stages  []delivery.StageObject
	ops     []delivery.OperationObject
	f       fanned
	byKey   map[string]*delivery.StageObject
	listing *Listing
}

// blockedServices are the services with a Stage in a prod environment whose
// newest candidate nothing proposed yet, paused and frozen Stages left out:
// the Stages a plan may refuse now (the blocked read).
func blockedServices(stages []delivery.StageObject, ops []delivery.OperationObject) []string {
	open := map[string]bool{}
	for _, o := range ops {
		if o.Status.Phase != delivery.PhaseConcluded {
			open[delivery.StageKey(o.Metadata, o.Spec.Stage)] = true
		}
	}
	var out []string
	for _, st := range stages {
		c := st.Status.Candidate
		if c != "" && c != st.Status.Pointer && !st.Status.Frozen && envTier(st.Spec.Environment) == "prod" && !open[delivery.StageKey(st.Metadata, st.Metadata.Name)] {
			out = append(out, st.Spec.Service.Name)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// heldServices are the services with a Stage that is paused, failed, frozen or
// on auto-hold (the held read), from one pause read over every Stage.
func heldServices(stages []delivery.StageObject, held map[string]int, paused map[string]*delivery.Paused) []string {
	var out []string
	for _, st := range stages {
		if c := stageState(st, held, paused); delivery.StateHolds(c) && c != "waiting" {
			out = append(out, st.Spec.Service.Name)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// serviceSteps evaluates the steps of service (in env, "" for every one), or
// of the judged change's Stage, in path order.
func (s *Server) serviceSteps(ctx context.Context, sc stepsCtx, judged *delivery.OperationObject, service, env string) []StepEvaluation {
	svcStages, _ := ofService(sc.stages, nil, service, "")
	mine := stepsOf(svcStages, judged, env)
	steps := []StepEvaluation{}
	if len(mine) == 0 {
		return steps
	}
	f, caller := sc.f, sc.caller
	inst := installationOf(ctx, sc.api, sc.listing)
	// the service's ladders and the gates on each step, as the map and the service's ladder strip read them
	// (deliveryLadders, the platform map's gate blocks named by namedGates): one gate list per step
	ladders, _ := deliveryLadders(svcStages, nil, inst.view, readinessMinimums(ctx, f, svcStages, inst.view.Production()))
	s.namedGates(ctx, ladders)
	paused, held := pausesOf(ctx, sc.api, sc.listing, mine), heldByStage(sc.ops)
	access := f.access(mine)
	opsOf, heldOps := stepOps(sc.ops)
	consumers := s.changeConsumers(ctx)
	read := describedAll(ctx, f, nil, stepDigests(mine, opsOf, sc.byKey)...)
	for i := range mine {
		st := &mine[i]
		k := delivery.StageKey(st.Metadata, st.Metadata.Name)
		op := judged
		if op == nil {
			op = candidateOf(st, opsOf[k])
		}
		var plan *delivery.Plan
		if op == nil {
			plan = candidatePlan(ctx, f, st)
		}
		ev := evaluateStep(stepIn{st: st, op: op, plan: plan, hold: stepHold(st, paused[k]), ladders: ladders, upstream: upstreamEnv(st, sc.byKey), read: read})
		ev.Counts = countStep(ev.Gates)
		ev.Consumers = consumers(service, floorConsumers(op))
		ev.Condition = stageState(*st, held, paused)
		ev.Held = delivery.StateHolds(ev.Condition)
		ev.Frozen, ev.Paused, ev.Verified = st.Status.Frozen, paused[k] != nil, slices.Contains(st.Status.Verified, st.Status.Pointer)
		ev.Waits = waitsOf(ev, op, heldOps[k])
		ev.State, ev.Next = stepState(ev, op != nil && op.Status.Phase == delivery.PhaseHeld)
		approveOn(ctx, &ev, op, caller, access(""))
		steps = append(steps, ev)
	}
	slices.SortFunc(steps, func(a, b StepEvaluation) int {
		return cmp.Or(cmp.Compare(slices.Index(a.Path, a.Environment), slices.Index(b.Path, b.Environment)), cmp.Compare(a.Environment, b.Environment),
			cmp.Compare(a.Cluster, b.Cluster), cmp.Compare(a.Namespace, b.Namespace))
	})
	return steps
}

// stepsScope is the change in asks to judge (nil when it names none) and the
// service whose steps answer.
func stepsScope(in *stepsInput, ops []delivery.OperationObject, byKey map[string]*delivery.StageObject) (*delivery.OperationObject, string, error) {
	if in.Operation == "" {
		return nil, in.Service, nil
	}
	i := slices.IndexFunc(ops, func(o delivery.OperationObject) bool {
		return o.Metadata.Name == in.Operation && (in.Namespace == "" || o.Metadata.Namespace == in.Namespace)
	})
	if i < 0 {
		return nil, "", Refuse(http.StatusNotFound, refusal.NotFound, "no change "+in.Operation+" you can read")
	}
	st := byKey[delivery.StageKey(ops[i].Metadata, ops[i].Spec.Stage)]
	if st == nil {
		return nil, "", Refuse(http.StatusNotFound, refusal.NotFound, "no Stage of the change "+in.Operation+" you can read")
	}
	return &ops[i], st.Spec.Service.Name, nil
}

// stepsOf are the Stages whose steps answer: the judged change's, else those
// of the service in env ("" for every environment).
func stepsOf(svcStages []delivery.StageObject, judged *delivery.OperationObject, env string) []delivery.StageObject {
	var mine []delivery.StageObject
	for _, st := range svcStages {
		switch {
		case judged != nil:
			if delivery.StageKey(st.Metadata, st.Metadata.Name) == delivery.StageKey(judged.Metadata, judged.Spec.Stage) {
				mine = append(mine, st)
			}
		case env == "" || st.Spec.Environment == env:
			mine = append(mine, st)
		}
	}
	return mine
}

// stepOps are the release changes and the held changes, by Stage key.
func stepOps(ops []delivery.OperationObject) (release, held map[string][]*delivery.OperationObject) {
	release, held = map[string][]*delivery.OperationObject{}, map[string][]*delivery.OperationObject{}
	for i := range ops {
		k := delivery.StageKey(ops[i].Metadata, ops[i].Spec.Stage)
		if ops[i].Status.Phase == delivery.PhaseHeld {
			held[k] = append(held[k], &ops[i])
		}
		if _, ok := promotionVerbs[ops[i].Spec.Type]; ok {
			release[k] = append(release[k], &ops[i])
		}
	}
	return release, held
}

// stepDigests are the digests the steps name: each Stage's running version and
// candidate, and the version each release change on it moves to.
func stepDigests(mine []delivery.StageObject, opsOf map[string][]*delivery.OperationObject, byKey map[string]*delivery.StageObject) []digestsOn {
	var on []digestsOn
	for i := range mine {
		k := delivery.StageKey(mine[i].Metadata, mine[i].Metadata.Name)
		on = append(on, digestsOn{&mine[i], []string{mine[i].Status.Pointer, mine[i].Status.Candidate}})
		for _, o := range opsOf[k] {
			if st := byKey[k]; st != nil {
				on = append(on, digestsOn{st, []string{o.Spec.Params.To}})
			}
		}
	}
	return on
}

// candidatePlan is the plan of a candidate nothing proposed yet: its gates as
// the promoter would judge them now; nil with no such candidate or no plan.
func candidatePlan(ctx context.Context, f fanned, st *delivery.StageObject) *delivery.Plan {
	if st.Status.Candidate == "" || st.Status.Candidate == st.Status.Pointer {
		return nil
	}
	req, ok := delivery.ProgressPlanRequest(*st)
	if !ok {
		return nil
	}
	p, err := f.at(st.Metadata.Cluster).Plan(ctx, req)
	if err != nil {
		return nil
	}
	return &p.Plan
}

// approveOn sets whether ev offers the caller Approve on the change op held
// for a decision on this cluster, and why not as a refusal code.
func approveOn(ctx context.Context, ev *StepEvaluation, op *delivery.OperationObject, caller delivery.Caller, access delivery.StageAccess) {
	if op == nil || op.Status.Phase != delivery.PhaseHeld || op.Status.Outcome != "" || op.Metadata.Cluster != "" {
		return
	}
	it := inboxItem(*op)
	acts, why := heldActions([]string{string(it.Decision)}, "", ev.Hold)
	may, unverified := waitsOn(ctx, op, it, caller, access)
	ev.Approve = len(acts) == 1 && may && !slices.ContainsFunc(ev.Approvals, func(a StepApproval) bool { return a.Decision == delivery.Approve })
	switch {
	case why != "":
		ev.Refusal = why
	case !may && unverified != "":
		ev.Refusal = "ApproverUnverified"
	case !may:
		ev.Refusal = cmp.Or(answerRefusal(op, caller, it.Decision, func() delivery.WorkloadAccess {
			return delivery.OperationAccess(ctx, access, it.Namespace, op.Spec)
		}, nowOf(ctx)), "NotPermitted")
	}
}

// floorConsumers are the consumers op's plan names in its impact floor; nil with no change or plan.
func floorConsumers(op *delivery.OperationObject) []string {
	if op == nil || op.Status.Plan == nil {
		return nil
	}
	return op.Status.Plan.Floor.Consumers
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
		j.verdicts, j.judged, j.candidate, j.unknowns = in.plan.Verdicts, true, ev.Candidate, in.plan.Floor.Unknowns
	}
	j.stage = delivery.StageKey(st.Metadata, st.Metadata.Name)
	// a step lists Progressive rollout once (foldRollout); the ladder's segment states keep judging each gate (judgeGates)
	ev.Gates, ev.Approvals = foldRollout(judgeGates(gates, j)), j.approvals
	return ev
}

// gateJudgement is what a step's gates are judged from: the change's verdicts
// (or a plan's), the decisions recorded on it and whether a person is asked.
type gateJudgement struct {
	op        *delivery.OperationObject // the change judged; nil for a plan or nothing
	verdicts  []delivery.Verdict
	approvals []StepApproval
	owners    []string
	approvedT []string                // the teams whose approval is recorded, of owners
	unknowns  []delivery.UnknownCheck // the unknowns the plan's floor asks a person to accept
	asked     bool                    // held before it applied: the change waits for a person whatever its gates say
	judged    bool                    // a change or a plan is judged
	env       string
	candidate string
	stage     string // the judged Stage's key; "" when none (the ladder's chips judge a step, not a Stage)
}

// judgementOf is what o's gates are judged from on the step into env.
func judgementOf(o *delivery.OperationObject, env, candidate string) gateJudgement {
	j := gateJudgement{op: o, verdicts: o.Status.Verdicts, approvals: []StepApproval{}, judged: true, env: env, candidate: candidate, asked: asksPerson(o)}
	if p := o.Status.Plan; p != nil {
		if len(j.verdicts) == 0 {
			j.verdicts = p.Verdicts
		}
		j.owners, j.unknowns = p.Floor.Owners, p.Floor.Unknowns
	}
	j.approvedT = o.Status.ApprovedTeams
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
	d := decisionsOf(j.approvals)
	byType := gateVerdicts(j.verdicts)
	// a change held for a person on a step whose level lets changes go on their own (a gate it failed made a person
	// necessary), or one a person decided, lists the person's gate, so a recorded approval is never left out
	n := len(gates)
	if (j.asked || d.approved != nil || d.rejected != nil || d.accepted != nil) && !slices.ContainsFunc(gates, func(g SegmentGate) bool { return g.Type == GateTypePerson }) {
		gates = append(slices.Clip(gates), SegmentGate{Type: GateTypePerson, Rule: "A person approves: this change needs one"})
	}
	// a gate block the platform map lists on the step judged the change (D8: the step's block and the Stage's own gate of
	// one type are one gate, the stricter verdict wins), so it is a gate of the type it declares on the step, where the
	// Stage itself declares none of that type too; a block of a type no step draws stays a check in its own name
	for _, v := range j.verdicts {
		_, declared := v.Citation["type"]
		if t := delivery.GateTypeOf(v); declared && t != GateTypeVerify && !slices.ContainsFunc(gates, func(g SegmentGate) bool { return g.Type == t }) {
			gates = append(slices.Clip(gates), SegmentGate{Type: t, Rule: "Set by the gate block " + v.Gate, Block: v.Gate})
		}
	}
	if len(gates) > n { // a copy (Clip): the step's own list is never reordered in place
		slices.SortStableFunc(gates, func(a, b SegmentGate) int {
			return cmp.Compare(slices.Index(mapGateOrder, a.Type), slices.Index(mapGateOrder, b.Type))
		})
	}
	for _, g := range gates {
		out = append(out, gateResult(g, byType[g.Type], d, j))
	}
	// a check the step draws no gate for is listed after them in its own name: every one where the Stage is on no step (a
	// flat organization), else only one that did not pass, so a failing provider check is never left out
	for _, v := range j.verdicts {
		t := delivery.GateTypeOf(v)
		if t == "" || slices.ContainsFunc(gates, func(g SegmentGate) bool { return g.Type == t }) {
			continue
		}
		// a check of a gate group the step draws (an error budget beside waves: one progressive rollout) is that group's
		// gate, judged here, so foldRollout folds it in: the step never says the group is not run here while the plan
		// judged it, and the signed record's row for the group reads what the page read
		if slices.ContainsFunc(gates, func(g SegmentGate) bool { return facts.GateGroup(g.Type) == facts.GateGroup(t) }) {
			if !slices.ContainsFunc(out, func(r StepGateResult) bool { return r.Type == t }) {
				r := gateResult(SegmentGate{Type: t, Rule: "Judged by the promoter for this change"}, byType[t], d, j)
				if t == GateTypeBudget && r.Threshold != "" {
					r.Rule = "At l" + strings.TrimPrefix(r.Threshold, "at l") + " of the error budget remains"
				}
				out = append(out, r)
			}
			continue
		}
		if len(gates) > 0 && v.Result == delivery.Pass {
			continue
		}
		r := verdictGate(t, v)
		r.Accepts, r.Accept = acceptsOf(r, j)
		out = append(out, r)
	}
	return out
}

// judgedGates are the gates a Stage's step evaluation judges of gates (the Stage's own, stageGates), with their
// results: every gate judgeGates returns for j but a check the step draws no gate for and one the Stage does not run
// here. The ladder step folds these over its Stages (segmentOf), gates and states both, so it is a projection of the
// step evaluations, never a second rule.
func judgedGates(gates []SegmentGate, j gateJudgement) ([]SegmentGate, []StepGateResult) {
	var out []SegmentGate
	var results []StepGateResult
	for _, r := range judgeGates(gates, j) {
		if r.Name != "" || r.Result == StepNotHere {
			continue
		}
		g := SegmentGate{Type: r.Type, Rule: r.Rule, Block: r.Block}
		if i := slices.IndexFunc(gates, func(x SegmentGate) bool { return x.Type == r.Type }); i >= 0 {
			g = gates[i]
		}
		out, results = append(out, g), append(results, r)
	}
	return out, results
}

// resultRank orders a gate's results worst first: the one a folded gate reads. Not applicable comes last, as
// delivery.WorseKind ranks it: a group one of whose gates this Stage runs reads that gate's result (W9 cold approver: an
// error budget that passed is never "Not applicable" because the Stage runs no waves, while the signed record says Pass).
var resultRank = []string{"fail", "waiting", "unknown", "notrun", "accepted", "pass", "nothere"}

// foldRollout is R12-04 (RC10): the gates of one group (facts.GateGroup: waves and an error budget are one progressive
// rollout) are one gate a change reads, so a step lists it once, where its first gate stood, with the worst of their
// results (and that one's reason, measure and remedy) and every rule: the Approve dialog, the decision page and the
// Stage never list Progressive rollout twice with opposite results.
func foldRollout(gs []StepGateResult) []StepGateResult {
	out := make([]StepGateResult, 0, len(gs))
	at := map[string]int{} // a group's place in out
	for _, g := range gs {
		grp := facts.GateGroup(g.Type)
		i, seen := at[grp]
		// a group folds gates of different types (two checks of one type are two checks)
		if !seen || out[i].Type == g.Type {
			at[grp] = len(out)
			out = append(out, g)
			continue
		}
		have, rules := out[i], []string{g.Rule, out[i].Rule}
		verdict, accept, accepts := delivery.WorseKind(have.Verdict, g.Verdict), have.Accept || g.Accept, append(slices.Clip(have.Accepts), g.Accepts...)
		if slices.Index(resultRank, g.Result) < slices.Index(resultRank, have.Result) {
			have = g
		}
		have.Verdict, have.Accept, have.Accepts = verdict, accept, accepts
		slices.Sort(rules)
		have.Rule = strings.Join(rules, "; ")
		out[i] = have
	}
	return out
}

// decided are the decisions recorded on a change: an approval, a rejection
// and an accepted unknown (nil when none).
type decided struct{ approved, rejected, accepted *StepApproval }

func decisionsOf(as []StepApproval) decided {
	of := func(d delivery.Decision) *StepApproval {
		i := slices.IndexFunc(as, func(a StepApproval) bool { return a.Decision == d })
		if i < 0 {
			return nil
		}
		return &as[i]
	}
	return decided{of(delivery.Approve), of(delivery.Reject), of(delivery.AcceptUnknown)}
}

// gateResult is one gate's result: a person's gate from the decisions, any
// other from its verdicts and the decisions past them, else not run yet.
func gateResult(g SegmentGate, tv typedVerdicts, d decided, j gateJudgement) StepGateResult {
	r := StepGateResult{Type: g.Type, Block: g.Block, Platform: g.Block != "", Rule: g.Rule, Result: StepNotRun, After: delivery.StepGateAfterRelease(g.Type)}
	done := g.Type == GateTypePerson && personResult(&r, d, j) || verdictResult(&r, tv, d, j.asked) || g.Type == GateTypePerson && concludedPerson(&r, j.op)
	if !done {
		r.Result, r.Reason = notRunResult(g, r, j)
	}
	for _, v := range []*delivery.Verdict{tv.fail, tv.unknown} {
		if v != nil && r.Cause == "" {
			r.Cause = v.Cause
		}
	}
	if v := cmp.Or(tv.fail, tv.unknown, tv.pass); v != nil {
		measure(&r, *v)
	}
	r.Remedy = remedyOf(r)
	r.Verdict = kindOfResult(r, tv)
	r.Accepts, r.Accept = acceptsOf(r, j)
	return r
}

// kindOfResult is the kind r's evidence says (StepGateResult.Verdict), from its result and its verdicts tv: an accepted
// gate keeps the verdict a person decided past, a gate waiting on a pass that holds passed, a person's gate passes once
// approved, fails once rejected and is Unknown while it waits; one that has not run is Unknown (Pacto cannot observe
// it, which is no contradiction) and one this Stage does not run is NotApplicable.
func kindOfResult(r StepGateResult, tv typedVerdicts) delivery.Kind {
	switch r.Result {
	case StepPass:
		return delivery.KindPass
	case StepFail:
		return delivery.KindFail
	case StepNotHere:
		return delivery.KindNotApplicable
	case StepAccepted, StepWaiting:
		switch {
		case r.Type == GateTypePerson && r.Result == StepAccepted:
			return delivery.KindPass
		case r.Type == GateTypePerson:
			return delivery.KindUnknown
		case tv.fail != nil:
			return delivery.KindFail
		case tv.unknown != nil:
			return delivery.KindUnknown
		case tv.pass != nil:
			return delivery.KindPass
		}
	}
	return delivery.KindUnknown
}

// acceptsOf is the plan's unknowns a decision on the change j judges accepts through r (StepGateResult.Accepts), and so
// whether it asks (Accept): r is Unknown and undecided, it is no person's gate (Approve answers that), the change is
// still open and the plan's floor names unknowns of r's gate (of r's own check, for a check the step draws no gate for).
func acceptsOf(r StepGateResult, j gateJudgement) ([]delivery.UnknownCheck, bool) {
	if r.Result != StepUnknown || r.Verdict != delivery.KindUnknown || r.Type == GateTypePerson || j.op != nil && j.op.Status.Phase == delivery.PhaseConcluded {
		return nil, false
	}
	var out []delivery.UnknownCheck
	for _, u := range j.unknowns {
		if u.Gate == r.Type && (r.Name == "" || u.Check == r.Name) {
			out = append(out, u)
		}
	}
	return out, len(out) > 0
}

// measure sets the value r's verdict read against the gate's threshold, from
// its citation (the error budget left, the readiness score, the open
// vulnerabilities at or above the severity), and seals it: a measured value
// that meets the blocking threshold never reads pass, whatever produced the
// verdict, unless a person accepted it past the gate.
func measure(r *StepGateResult, v delivery.Verdict) {
	c := v.Citation
	atoi := func(k string) (int, bool) { n, err := strconv.Atoi(c[k]); return n, err == nil }
	switch v.Gate {
	case delivery.GateImpact:
		r.Reasons = delivery.PartialGraphReasons(c["limitations"])
	case delivery.GateErrorBudget:
		if least, ok := atoi("min"); ok {
			r.Threshold = "at least " + strconv.Itoa(least) + "%"
			if left, ok := atoi("remaining"); ok && v.Result != delivery.Unknown {
				r.Measured, r.Blocking = strconv.Itoa(left)+"%", left < least
			}
		}
	case delivery.GateReadiness:
		score, ok := atoi("score")
		if least, ok2 := atoi("minScore"); ok && ok2 {
			r.Measured, r.Threshold, r.Blocking = strconv.Itoa(score), "at least "+strconv.Itoa(least), score < least
			r.Score, r.MinScore = &score, &least
		}
	case delivery.GateVulnerabilities:
		sev := cmp.Or(c["minSeverity"], "critical")
		r.Threshold = "none at or above " + sev
		switch v.Result {
		case delivery.Fail:
			n := "some" // a failing verdict that cites no ids still names open findings, never a count Pacto did not read
			if ids := slices.DeleteFunc(strings.Split(c["ids"], ","), func(s string) bool { return s == "" }); len(ids) > 0 {
				n = strconv.Itoa(len(ids))
			}
			r.Measured, r.Blocking = n+" at or above "+sev, true
		case delivery.Pass:
			r.Measured = "0 at or above " + sev
		}
	}
	if r.Blocking && r.Result == StepPass {
		r.Result, r.Reason = StepFail, r.Measured+" meets the gate's blocking threshold: it needs "+r.Threshold
	}
}

// personResult judges a person's gate from the decisions recorded and whether
// a person is asked now; false when neither says. A person who accepted the
// change's unknowns answered its gate as an approval does: every signed
// decision but a reject passes it (W9 cold approver: a header that says
// approved never sits over an Approval gate that says not run).
func personResult(r *StepGateResult, d decided, j gateJudgement) bool {
	switch {
	case d.approved != nil && j.asked && len(j.owners) > 1 && len(j.approvedT) < len(j.owners):
		// one team approved, another is still asked: the gate waits, saying how many of the teams approved and who is left
		left := slices.DeleteFunc(slices.Clone(j.owners), func(t string) bool { return slices.Contains(j.approvedT, t) })
		r.Result, r.By, r.At = StepWaiting, d.approved.By, d.approved.At
		r.Reason = "Approved by " + d.approved.By + " (" + strconv.Itoa(len(j.approvedT)) + " of " + words.Count(len(j.owners), "team", "teams") + "); waits for a person" + teamsSaid(left)
	case d.approved != nil:
		r.Result, r.By, r.At, r.Reason = StepPass, d.approved.By, d.approved.At, "Approved by "+d.approved.By
	case d.accepted != nil && d.rejected == nil:
		r.Result, r.By, r.At, r.Reason = StepPass, d.accepted.By, d.accepted.At, "Approved by "+d.accepted.By+", accepting the unknowns"
	case d.rejected != nil:
		r.Result, r.By, r.At, r.Reason = StepFail, d.rejected.By, d.rejected.At, "Rejected by "+d.rejected.By+whySaid(d.rejected.Note)
	case j.asked:
		r.Result, r.Reason = StepWaiting, "Waits for a person"+teamsSaid(j.owners)
	default:
		return false
	}
	return true
}

// verdictResult judges a gate from its verdicts: a fail or an unknown a person
// decided past reads accepted; false with no verdict.
// A verdict that passed only in that it ran (delivery.CiteHolds: a breaking diff, an impact that breaks consumers) is no
// pass while the change waits for a person: it waits with the change, and reads accepted once a person approved past it
// (R18-03, RC10: a completed check is drawn by its verdict, never as ok because it ran).
func verdictResult(r *StepGateResult, tv typedVerdicts, d decided, asked bool) bool {
	past := func(by *StepApproval, why string) {
		r.Result, r.By, r.At, r.Reason = StepAccepted, by.By, by.At, why+", accepted by "+by.By
	}
	switch {
	case tv.fail != nil && d.approved != nil:
		past(d.approved, cmp.Or(tv.fail.Message, "It did not pass"))
	case tv.fail != nil:
		r.Result, r.Reason = StepFail, cmp.Or(tv.fail.Message, "It did not pass")
	case tv.unknown != nil && cmp.Or(d.accepted, d.approved) != nil:
		past(cmp.Or(d.accepted, d.approved), cmp.Or(tv.unknown.Message, "Pacto could not tell"))
	case tv.unknown != nil:
		r.Result, r.Reason = StepUnknown, unknownSaid(tv.unknown.Message)
	case tv.pass != nil && tv.pass.Holds() != "" && d.approved != nil:
		past(d.approved, tv.pass.Holds())
	case tv.pass != nil && tv.pass.Holds() != "" && asked:
		r.Result, r.Reason = StepWaiting, tv.pass.Holds()+": waits for a person"
	case tv.pass != nil:
		r.Result, r.Reason = StepPass, tv.pass.Message
	default:
		return false
	}
	return true
}

// concludedPerson judges the person's gate of a change that concluded with no
// decision: passed when it succeeded on its own, else nobody approved.
func concludedPerson(r *StepGateResult, o *delivery.OperationObject) bool {
	if o == nil || o.Status.Phase != delivery.PhaseConcluded {
		return false
	}
	if o.Status.Outcome == delivery.Succeeded {
		r.Result, r.Reason = StepPass, "No person was asked: the Stage's level let it go on its own"
	} else {
		r.Result, r.Reason = StepUnknown, "Nobody approved before it "+strings.ToLower(cmp.Or(string(o.Status.Outcome), "ended"))
	}
	return true
}

// notRunResult is the result of a gate no verdict or decision judged, and why:
// one the step runs on other Stages and the judged one does not (g.on, the
// Stages segmentOf counts) is not observable here, a person's gate too unless
// the judged change asks a person (judgeGates lists it then, and segmentOf
// counts the Stage); a gate judged after release of a change
// that succeeded verified passed; else it has not run yet.
func notRunResult(g SegmentGate, r StepGateResult, j gateJudgement) (string, string) {
	o := j.op
	switch {
	case j.stage != "" && g.on != nil && !g.on[j.stage] && (g.Type != GateTypePerson || !j.asked):
		return StepNotHere, "Not applicable: this Stage does not run this check, so a decision here signs no result for it" + runsFor(g.on)
	case r.After && o != nil && o.Status.Outcome == delivery.Succeeded && o.Status.Verification == delivery.Verified:
		return StepPass, "Verified after release"
	case !j.judged:
		return StepNotRun, "Nothing has moved into " + j.env + " yet"
	}
	return StepNotRun, "Not run yet for " + cmp.Or(j.candidate, "this change")
}

// runsFor names the Stages on the step that do run a gate (its on set, by Stage key): "; on this step it runs for
// payments-reconciler", at most three by name, so a gate another page says runs into the environment never reads as
// absent from it.
func runsFor(on map[string]bool) string {
	names := make([]string, 0, len(on))
	for k := range on {
		names = append(names, k[strings.LastIndex(k, "/")+1:])
	}
	slices.Sort(names)
	if len(names) == 0 {
		return ""
	}
	said := strings.Join(names[:min(len(names), 3)], ", ")
	if len(names) > 3 {
		said += " and " + words.Count(len(names)-3, "more", "more")
	}
	return "; on this step it runs for " + said
}

// unknownSaid is the reason of a gate whose verdict is Unknown: the word itself first, so every list that draws the gate
// says it is Unknown in words, never only by its glyph (W9 cold approver B1), then why.
func unknownSaid(why string) string { return "Unknown: " + cmp.Or(why, "Pacto could not tell") }

// verdictGate is a check the step draws no gate for, in its own name.
func verdictGate(t string, v delivery.Verdict) StepGateResult {
	r := StepGateResult{Type: t, Name: v.Gate, Rule: v.Gate, Reason: v.Message, Cause: v.Cause}
	switch v.Result {
	case delivery.Pass:
		r.Result = StepPass
	case delivery.Fail:
		r.Result, r.Reason = StepFail, cmp.Or(v.Message, "It did not pass")
	default:
		r.Result, r.Reason = StepUnknown, unknownSaid(v.Message)
	}
	measure(&r, v)
	r.Remedy = remedyOf(r)
	r.Verdict = kindOfResult(r, typedVerdicts{})
	return r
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
	for i := range gs {
		g := &gs[i]
		g.In = !g.After || g.Result == StepFail || g.Result == StepUnknown || g.Result == StepAccepted
		if g.In {
			c.In++
			if g.Platform {
				c.InPlat++
			}
		}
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
		case StepNotHere:
			c.NotHere++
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
	if state, next := conditionState(ev, held); state != "" {
		return state, next
	}
	if state, next := gatesState(ev); state != "" {
		return state, next
	}
	return restingState(ev)
}

// namedGates are the gates of ev with result, in words.
func namedGates(ev StepEvaluation, result string) string {
	var out []string
	for _, g := range ev.Gates {
		if g.Result == result {
			out = append(out, gateTypeWords(g.Type))
		}
	}
	return strings.Join(out, ", ")
}

// conditionState is the step's state while its Stage's condition holds it;
// "" when it does not.
func conditionState(ev StepEvaluation, held bool) (string, string) {
	env := ev.Environment
	// R14-05 (RC10): a hold is one Stage's, one service in one environment: it names that service, never "nothing moves
	// into prod" beside a freeze whose caption says other services keep moving
	what := cmp.Or(ev.Service, "This service") + " does not move into "
	why := ""
	if ev.Hold != nil {
		why = strings.TrimRight(ev.Hold.Why, ". ")
	}
	// R17-03 (R10-03 kept): a held Stage's person gate still waits, so the sentence says what follows the hold, never that no
	// person decides the change the gate list says waits for one
	then := ""
	if ev.Counts.Waiting > 0 {
		then = " Then the change waits for a person to approve it."
	}
	switch ev.Condition {
	case "paused":
		return "paused", "Paused" + whySaid(why) + ". " + what + env + " until Pacto reads the Stage again and resumes it on its own." + then
	case "failed":
		return "failed", cmp.Or(ev.Running, "Its running version") + " failed in " + env + ". " + what + env + " until it is fixed or rolled back." + then
	case "frozen":
		said := "Frozen" + whySaid(why)
		if w, ok := strings.CutPrefix(why, "frozen "); ok {
			said = "Frozen " + w // the promoter's words already say it: "frozen by alice while …"
		}
		return "frozen", said + ". " + what + env + " until a person unfreezes it." + then
	case "autohold":
		return "autohold", "On auto-hold. " + what + env + " until a person unfreezes it." + then
	case "waiting":
		return "waiting", waitingNext(ev, held)
	}
	return "", ""
}

// waitingNext says what a person decides on a Stage waiting for one.
func waitingNext(ev StepEvaluation, held bool) string {
	env, ver := ev.Environment, cmp.Or(ev.Candidate, "the next version")
	open := ev.Operation != "" && !ev.Recorded && held
	switch {
	case open && ev.Counts.Waiting > 0:
		return ver + " waits for a person to approve it into " + env + "."
	case open && ev.Counts.Unknown > 0:
		return ver + " landed in " + env + " but Pacto cannot tell " + namedGates(ev, StepUnknown) + ": it waits for a person to accept that or reject it."
	case open:
		return ver + " waits for a person's decision at " + env + "."
	}
	w := cmp.Or(ev.Waits, "another change")
	return strings.ToUpper(w[:1]) + w[1:] + " waits for a person's decision at " + env + "."
}

// gatesState is the step's state while a change or a candidate is judged on
// it; "" when nothing is.
func gatesState(ev StepEvaluation) (string, string) {
	env, ver := ev.Environment, cmp.Or(ev.Candidate, "the next version")
	open := ev.Operation != "" && !ev.Recorded
	candidate := open || ev.Operation == "" && ev.Candidate != ""
	switch {
	case candidate && ev.Counts.Fail > 0:
		return "failing", ver + " is held at " + env + " by " + namedGates(ev, StepFail) + "."
	case candidate && ev.Counts.Unknown > 0:
		return "unknown", ver + " waits at " + env + ": Pacto cannot tell " + namedGates(ev, StepUnknown) + "."
	case open && ev.Counts.NotRun+ev.Counts.NotHere > ev.Counts.After:
		return "moving", ver + " is on its way into " + env + "."
	case open:
		return "verifying", ver + " landed in " + env + " and is being verified."
	}
	return "", ""
}

// asksNext is R18-03 (RC10): a person's gate that asks a person for the next promotion is one this Stage runs (never one
// Not applicable here) and that its level does not let go on its own (a pass nobody gave: "No person was asked: the Stage's
// level let it go on its own"). The Next sentence and the Stage's Who approves line read this one rule, so "Everything goes
// on its own" never sits beside "The next promotion into prod waits for a person's approval".
func asksNext(g StepGateResult) bool {
	return g.Type == GateTypePerson && g.Result != StepNotHere && (g.Result != StepPass || g.By != "")
}

// restingState is the step's state with no change on its way: idle when
// nothing ran here, else clear, saying what the next promotion waits for.
func restingState(ev StepEvaluation) (string, string) {
	env, ver := ev.Environment, cmp.Or(ev.Candidate, "the next version")
	person := slices.ContainsFunc(ev.Gates, asksNext)
	switch {
	case ev.Running == "" && ev.Operation == "" && ev.Counts.Total == ev.Counts.After:
		return "idle", "Nothing has moved into " + env + " yet."
	case ev.Running == "" && ev.Operation == "":
		return "idle", "Nothing has moved into " + env + " yet; a new version passes " + words.Count(ev.Counts.Total-ev.Counts.After, "gate", "gates") + " on the way in."
	case ev.Operation == "" && ev.Candidate != "" && ev.Candidate != ev.Running && person:
		return "clear", ver + " can move into " + env + "; a person approves it once it is proposed."
	case ev.Operation == "" && ev.Candidate != "" && ev.Candidate != ev.Running:
		return "clear", ver + " can move into " + env + " on its own once its gates pass."
	case person:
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
