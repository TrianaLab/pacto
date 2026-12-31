package facts

import (
	"cmp"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// The path to production, one server evaluation (R11-03, RC10): every gate on
// the step into a service's Stage with its result for the candidate there,
// the value it measured against its threshold, the person's decision and
// what holds the step (pause, freeze). pkg/dashboard evaluates it once per
// step and candidate (evaluateStep, GET /api/delivery/steps) and Live.Steps
// reads that very answer. step.evaluation is its ONE record per service,
// environment and candidate (RC10): its gates and their results, the
// consumers the change reaches, the approvals recorded, the freeze, the pause
// and the decisions held on it; step.checks* and step.tone project that same
// step. A ladder step's own gates (over every Stage on it) are ladder.checks,
// a different object; no surface counts or judges a gate itself.

// Approval is one decision a person recorded on a change: approve, reject or
// accept-unknown, of a service's version into an environment.
// Digest is the artifact the change moves to, which places it when its plan
// did not read Version.
type Approval struct {
	Service, Environment, Version, Digest, By, Decision string
}

// Step is one step into a Stage of a service and its candidate.
type Step struct {
	Service, Environment, Namespace, Name string
	// Candidate is the version the change judged moves to; Operation that change; Recorded: it concluded.
	Candidate, Running, Operation string
	Recorded                      bool
	// State is the step's one state (paused, failed, frozen, autohold, waiting, failing, unknown, moving, verifying,
	// clear or idle) and Next what the next promotion waits for.
	State, Next string
	// Condition is the Stage's one state the step leads with (delivery.StageState: paused, failed, frozen, autohold,
	// waiting, unverified, empty or verified) and HoldWhy why its hold holds it, in the promoter's words.
	Condition, HoldWhy string
	// Frozen, Paused and Held are the step's holds; Verified: its running version verified here; Approve: the caller is
	// offered Approve now.
	Frozen, Paused, Held, Verified, Approve bool
	Gates                                   []StepGate
	// Consumers is who the change reaches: the consumers its impact floor names joined with the services the fleet sees
	// calling the service, nil when Pacto could not read them; Approvals the decisions recorded on it, each by:decision.
	Consumers, Approvals []string
}

// StepGate is one gate on a step and its result for the candidate.
type StepGate struct {
	Type, Name, Block, Rule string
	// Result is pass, fail, unknown, waiting, accepted or notrun.
	Result, Reason, Remedy, By, At string
	// Measured is the value the gate read and Threshold what it needs, in words ("12%", "at least 25%"); Blocking: the
	// measured value meets the gate's blocking threshold.
	Measured, Threshold           string
	Platform, After, In, Blocking bool
}

// GateThreshold is what a gate on a step needs, as the Stages (or the
// platform map's gate block) declare it, one field per figure (RC10: a page
// reads these, never a number out of the rule's words). A field a gate does
// not declare is absent: unknown, never a default the dashboard makes up.
type GateThreshold struct {
	// MinScore is a readiness gate's minimum, the lowest its Stages' contracts declare; MaxScore the highest when they differ.
	MinScore *int `json:"minScore,omitempty" doc:"A readiness gate: the minimum score (the lowest its Stages' contracts declare)"`
	MaxScore *int `json:"maxScore,omitempty" doc:"A readiness gate: the highest minimum, when the Stages' contracts declare different ones"`
	// Severity and MaxScanAge are a vulnerability gate's: the lowest severity that refuses and how old a scan may be.
	Severity   string `json:"severity,omitempty" doc:"A vulnerability gate: the lowest severity that refuses, as the Stage declares it; absent when the installation's applies"`
	MaxScanAge string `json:"maxScanAge,omitempty" doc:"A vulnerability gate: how old a signed scan may be (a Go duration), as the Stage declares it; absent when the installation's applies"`
	// BudgetMin is the percent of the error budget that must remain.
	BudgetMin *int `json:"budgetMin,omitempty" doc:"An error budget gate, or a progressive rollout's: the percent of the error budget that must remain"`
	// Waves, Sizes and Wait are a progressive rollout's: how many waves, the cumulative size of each but the last, the wait between.
	Waves *int     `json:"waves,omitempty" doc:"A progressive rollout: how many waves"`
	Sizes []string `json:"sizes,omitempty" doc:"A progressive rollout: how many targets the waves up to each one cover, every wave but the last"`
	Wait  string   `json:"wait,omitempty" doc:"A progressive rollout: how long a wave waits after the waves before it verified (a Go duration)"`
	// Window is a soak gate's: how long after release the verify gates judge.
	Window string `json:"window,omitempty" doc:"A soak gate: how long after release the verify gates judge (a Go duration)"`
	// Approvers are who an approval gate block asks (team:<name>, role:<name>, user:<name>).
	Approvers []string `json:"approvers,omitempty" doc:"An approval gate block: who it asks (team:<name>, role:<name> or user:<name>)"`
}

// Ladder is one ladder and its steps.
type Ladder struct {
	ID, Name string
	Steps    []LadderStep
}

// LadderStep is one step of a ladder and its gates.
type LadderStep struct {
	From, To string
	Gates    []LadderGate
}

// LadderGate is one gate on a ladder step: its type, the platform map's
// block, its state over the step's changes and how many Stages run it.
type LadderGate struct {
	Type, Block, State, Rule string
	Platform                 bool
	Stages, Holds            int
	// Threshold is what the gate needs, as fields (RC10): no surface reads a figure out of Rule's words
	Threshold *GateThreshold
}

func init() {
	obj := []string{sObject}
	for k, d := range map[string]Def{
		// the one record of the step into one service's environment (object <service>/<environment>): see stepEvaluation
		"step.evaluation": {Unit: "evaluation", Scopes: obj, rows: live(stepEvaluation)},
	} {
		defs[k] = d
		liveKeys[k] = true
	}
}

// afterRelease is whether a gate type judges a release after it lands (delivery.StepGateAfterRelease): a step lists
// them apart and never counts them.
var afterRelease = delivery.StepGateAfterRelease

// toneRank orders the tones a step reads, worst first.
var toneRank = []string{"warn", "wait", "unknown", "ok"}

// gatesTone is the tone of a step's gates: one that fails holds it, then a
// person's approval it waits for, then one not run or Pacto cannot tell, else
// ok. A gate not run yet is pending, never a pass.
func gatesTone(gs []StepGate) string {
	tone := "ok"
	for _, g := range gs {
		t := map[string]string{"fail": "warn", "waiting": "wait", "unknown": "unknown", "notrun": "unknown", "nothere": "unknown"}[g.Result]
		if t != "" && slices.Index(toneRank, t) < slices.Index(toneRank, tone) {
			tone = t
		}
	}
	return tone
}

// inGates are the gates a list on the way in shows.
func inGates(st Step) []StepGate {
	return slices.DeleteFunc(slices.Clone(st.Gates), func(g StepGate) bool { return !g.In })
}

// envSteps is the steps into the environment s.Object names
// (<service>/<environment>), the worst toned first: the step a one-record
// surface reads is the one that holds the environment.
func envSteps(in Input, s Scope) ([]Step, bool, error) {
	svc, env, ok := strings.Cut(s.Object, "/")
	if !ok || svc == "" || env == "" {
		return nil, false, &Error{"a step names one service and environment as <service>/<environment>"}
	}
	if in.Live == nil || in.Live.Steps == nil {
		return nil, false, nil
	}
	all, err := in.Live.Steps(svc)
	if err != nil {
		return nil, false, err
	}
	all = slices.DeleteFunc(slices.Clone(all), func(st Step) bool { return st.Service != svc || st.Environment != env })
	slices.SortStableFunc(all, func(a, b Step) int {
		return slices.Index(toneRank, gatesTone(inGates(a))) - slices.Index(toneRank, gatesTone(inGates(b)))
	})
	return all, true, nil
}

// stepRecord sets on v the step's evaluation: its candidate, state and
// what it waits for, its gates by result and their tone, and whether Approve
// is offered.
func stepRecord(v url.Values, st Step) {
	gs := inGates(st)
	n := map[string]int{}
	plat := 0
	for _, g := range gs {
		n[g.Result]++
		if g.Platform {
			plat++
		}
	}
	for k, x := range map[string]string{"candidate": st.Candidate, "operation": st.Operation, "step": st.State, "next": st.Next,
		"gates": strconv.Itoa(len(gs)), "platformGates": strconv.Itoa(plat), "gatesTone": gatesTone(gs),
		"pass": strconv.Itoa(n["pass"]), "fail": strconv.Itoa(n["fail"]), "unknown": strconv.Itoa(n["unknown"]), "waiting": strconv.Itoa(n["waiting"]),
		"accepted": strconv.Itoa(n["accepted"]), "notRun": strconv.Itoa(n["notrun"]), "notHere": strconv.Itoa(n["nothere"]),
		"recorded": strconv.FormatBool(st.Recorded), "approve": strconv.FormatBool(st.Approve)} {
		v.Set(k, x)
	}
	// each gate on the way in, name:result, in the evaluation's order: the gates every surface lists for the step
	for _, g := range gs {
		v.Add("gate", cmp.Or(g.Name, g.Type)+":"+g.Result)
	}
	for _, a := range st.Approvals {
		v.Add("approval", a)
	}
	// who the change reaches, known or not: an unread set is never said as none
	v.Set("consumersKnown", strconv.FormatBool(st.Consumers != nil))
	for _, c := range st.Consumers {
		v.Add("consumer", c)
	}
}

// ladderStep is the step s.Object names (<ladder>/<from>><to>) on the
// ladders Live reads, by the ladder's name or id; known false with no
// ladders read.
func ladderStep(in Input, s Scope) (*LadderStep, bool, error) {
	if !strings.Contains(s.Object, "/") || !strings.Contains(s.Object, ">") {
		return nil, false, &Error{"a ladder step is named as <ladder>/<from>><to>"}
	}
	if in.Live == nil || in.Live.Ladders == nil {
		return nil, false, nil
	}
	ls, err := in.Live.Ladders()
	if err != nil {
		return nil, false, err
	}
	// a ladder's name and an environment may hold a "/" themselves (edge-cluster/staging → prod): the ladder is the one
	// whose name (or id) and a "/" begin the object, and the rest is its step
	for _, l := range ls {
		step, okName := strings.CutPrefix(s.Object, l.Name+"/")
		if !okName {
			if step, okName = strings.CutPrefix(s.Object, l.ID+"/"); !okName {
				continue
			}
		}
		for i := range l.Steps {
			if l.Steps[i].From+">"+l.Steps[i].To == step {
				return &l.Steps[i], true, nil
			}
		}
		if from, to, isStep := strings.Cut(step, ">"); isStep {
			return &LadderStep{From: from, To: to}, true, nil
		}
	}
	return nil, false, nil
}

func ladderGateRow(g LadderGate, group string) string {
	v := url.Values{"type": {g.Type}, "platform": {strconv.FormatBool(g.Platform)}, "state": {g.State}, "rule": {g.Rule},
		"stages": {strconv.Itoa(g.Stages)}, "holds": {strconv.Itoa(g.Holds)}, "group": {group}}
	if g.Block != "" {
		v.Set("block", g.Block)
	}
	// the gate's threshold, as its fields (GateThreshold's JSON): a page reads them, never the rule's words
	if g.Threshold != nil {
		b, _ := json.Marshal(g.Threshold)
		v.Set("threshold", string(b))
	}
	return v.Encode()
}
