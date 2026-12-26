package facts

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// The path to production, one server evaluation (R11-03, RC10): every gate on
// the step into a service's Stage with its result for the candidate there,
// the value it measured against its threshold, the person's decision and
// what holds the step (pause, freeze). pkg/dashboard evaluates it once per
// step and candidate (evaluateStep, GET /api/delivery/steps) and Live.Steps
// reads that very answer; step.evaluation serves its gates, stage.evaluation
// its counts, tone and state, and step.gates the gates a ladder step counts,
// so no surface counts or judges a gate itself.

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
}

func init() {
	obj := []string{sObject}
	for k, d := range map[string]Def{
		// the gates a list on the way into one service's environment shows (object <service>/<environment>), each with
		// its result for the candidate there; step.after the gates judged after release, listed apart
		"step.evaluation": {Unit: "gate", Scopes: obj, rows: live(stepEvaluation(true))},
		"step.after":      {Unit: "gate", Scopes: obj, rows: live(stepEvaluation(false))},
	} {
		defs[k] = d
		liveKeys[k] = true
	}
}

// stepGroup is the gate a type counts as: waves and an error budget are one
// gate a change reads (Progressive rollout), the platform's first.
func stepGroup(t string) string {
	if t == "budget" {
		return "waves"
	}
	return t
}

// afterRelease are the gate types that judge a release after it lands: a
// step lists them apart and never counts them.
var afterRelease = map[string]bool{"verify": true, "soak": true}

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

// stepGateRow is one gate's record as a query-encoded row.
func stepGateRow(st Step, g StepGate) string {
	v := url.Values{"type": {g.Type}, "result": {g.Result}, "rule": {g.Rule}, "platform": {strconv.FormatBool(g.Platform)},
		"stage": {st.Namespace + "/" + st.Name}, "candidate": {st.Candidate}}
	for k, x := range map[string]string{"name": g.Name, "block": g.Block, "reason": g.Reason, "remedy": g.Remedy, "by": g.By, "at": g.At,
		"measured": g.Measured, "threshold": g.Threshold} {
		if x != "" {
			v.Set(k, x)
		}
	}
	if g.Blocking {
		v.Set("blocking", "true")
	}
	// the step's holds are each gate's effect: nothing passes a frozen or paused step, whatever the gate says
	if st.Frozen {
		v.Set("effect", "frozen")
	} else if st.Paused {
		v.Set("effect", "paused")
	}
	return v.Encode()
}

// stepEvaluation is the gates of the step into one service's environment
// (in: those a list on the way in shows, else those judged after release),
// in the evaluation's order.
func stepEvaluation(in bool) func(Input, Scope) ([]string, bool, error) {
	return func(i Input, s Scope) ([]string, bool, error) {
		sts, known, err := envSteps(i, s)
		if !known || len(sts) == 0 {
			return nil, known, err
		}
		var rows []string
		for _, g := range sts[0].Gates {
			if g.In == in {
				rows = append(rows, stepGateRow(sts[0], g))
			}
		}
		return rows, true, nil
	}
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
	return v.Encode()
}

// ladderStepGates is the release gates of a ladder step that keep holds:
// once per gate a change reads (waves and an error budget are one), the
// platform map's first, the gates judged after release left out.
func ladderStepGates(keep func(LadderGate) bool) func(Input, Scope) ([]string, bool, error) {
	return func(in Input, s Scope) ([]string, bool, error) {
		st, known, err := ladderStep(in, s)
		if st == nil {
			return nil, known, err
		}
		gs := slices.DeleteFunc(slices.Clone(st.Gates), func(g LadderGate) bool { return afterRelease[g.Type] })
		slices.SortStableFunc(gs, func(a, b LadderGate) int { return boolRank(b.Platform) - boolRank(a.Platform) })
		seen := map[string]bool{}
		gs = slices.DeleteFunc(gs, func(g LadderGate) bool {
			dup := seen[stepGroup(g.Type)]
			seen[stepGroup(g.Type)] = true
			return dup
		})
		// each row carries the list the step draws it in (GateGroups), the one grouping every surface reads
		groups := GateGroups(gs)
		var rows []string
		for i, g := range gs {
			if keep(g) {
				rows = append(rows, ladderGateRow(g, groups[i]))
			}
		}
		return rows, true, nil
	}
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}
