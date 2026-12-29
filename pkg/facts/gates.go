package facts

import (
	"cmp"
	"strings"
)

// The path to production's figures (convergence round 2, frontend-data
// item 13, RC10): every count and tone a step's gates are said with,
// projected from the ONE evaluation per step and candidate the delivery read
// makes (GET /api/delivery/steps, Live.Steps) and from the ladders the
// environments read draws (Live.Ladders). No client file counts, judges or tones a gate.

func init() {
	obj := []string{sObject}
	// the step into one environment of one service (object: <service>/<environment>, its first Stage there)
	for k, keep := range map[string]func(StepGate) bool{
		"step.checks":         func(g StepGate) bool { return g.In },
		"step.checksPlatform": func(g StepGate) bool { return g.In && g.Platform },
		"step.checksServices": func(g StepGate) bool { return g.In && !g.Platform },
		"step.checksFailing":  func(g StepGate) bool { return g.In && g.Result == "fail" },
		"step.checksWaiting":  func(g StepGate) bool { return g.In && g.Result == "waiting" },
		"step.checksUnknown":  func(g StepGate) bool { return g.In && g.Result == "unknown" },
		"step.checksNotRun":   func(g StepGate) bool { return g.In && g.Result == "notrun" },
		"step.checksNotHere":  func(g StepGate) bool { return g.In && g.Result == "nothere" },
		"step.checksAccepted": func(g StepGate) bool { return g.In && g.Result == "accepted" },
		"step.checksPassing":  func(g StepGate) bool { return g.In && g.Result == "pass" },
	} {
		defs[k] = Def{Unit: "gate", Scopes: obj, rows: live(stepChecks(keep))}
		liveKeys[k] = true
	}
	// the step's one tone: a gate that fails holds it (warn), then a person's approval it waits for (wait), then one Pacto
	// cannot tell or that has not run (unknown); else every gate passes (ok). One row, the tone.
	defs["step.tone"] = Def{Unit: "tone", Scopes: obj, rows: live(stepTone)}
	liveKeys["step.tone"] = true
	// a ladder step on the map (object: <ladder>/<from>><to>): its release checks, each gate once by name (waves and an
	// error budget are one progressive rollout), the platform's and those only the services' Stages add, and the gates
	// that judge a release after it lands (verify, soak), listed apart and never counted as checks. Each row is the
	// gate's record (ladderGateRow): every surface that lists a ladder step's gates reads these rows, the ONE ladder-step
	// key (RC10: step.gates, a second list of the same step with its own rule, is gone).
	for k, keep := range map[string]func(LadderGate) bool{
		"ladder.checks":         func(g LadderGate) bool { return !afterRelease[g.Type] },
		"ladder.checksPlatform": func(g LadderGate) bool { return !afterRelease[g.Type] && g.Platform },
		"ladder.checksServices": func(g LadderGate) bool { return !afterRelease[g.Type] && !g.Platform },
		"ladder.checksAfter":    func(g LadderGate) bool { return afterRelease[g.Type] },
	} {
		defs[k] = Def{Unit: "gate", Scopes: obj, rows: live(ladderChecks(keep))}
		liveKeys[k] = true
	}
	// a ladder step's one tone on the map: a gate holding a change (warn), else one Pacto cannot tell (unknown), else ok
	defs["ladder.tone"] = Def{Unit: "tone", Scopes: obj, rows: live(ladderTone)}
	liveKeys["ladder.tone"] = true
}

// GateKinds is the gate vocabulary every surface names a gate by, the ONE record of it (RC10): each gate block type's
// step type (policy.schema.json), each gate type that is part of another's group (waves and an error budget are one
// progressive rollout) and each group's one name. pkg/dashboard TestGateKindsMirror writes the dashboard's copy
// (frontend/src/lib/generated/gates.json); no surface keeps a table of its own.
var GateKinds = struct {
	DrawnAs map[string]string `json:"drawnAs"`
	// Dimensions is the check dimension a failing gate of each type reads (the Fix key's checks:<service>:<dimension>)
	Dimensions map[string]string `json:"dimensions"`
	Groups     map[string]string `json:"groups"`
	Names      map[string]string `json:"names"`
	// Labels is each group's gate as a sentence names it ("the change window gate"), from Names: what GateLabel says of
	// a gate block whose name a form made, and of a gate a draft adds before it is published
	Labels map[string]string `json:"labels"`
}{
	DrawnAs:    map[string]string{"approval": "person", "vulnerability": "vuln", "progressive": "waves"},
	Dimensions: map[string]string{"readiness": "readiness", "check": "contract", "health": "health", "verify": "runtime"},
	Groups:     map[string]string{"waves": "rollout", "budget": "rollout", "errorBudget": "rollout"},
	Names: map[string]string{
		"check": "Contract check", "impact": "Impact check", "readiness": "Readiness minimum", "person": "Approval",
		"vuln": "Vulnerability check", "rollout": "Progressive rollout", "verify": "Verification", "soak": "Soak time",
		"policy": "Policy", "window": "Change window", "external": "External check", "runtime": "Runtime match",
	},
	Labels: map[string]string{},
}

func init() {
	for k, n := range GateKinds.Names {
		GateKinds.Labels[k] = "the " + strings.ToLower(n) + " gate"
	}
}

// GateDrawnAs is the step gate type a gate block type t draws as; any other type draws as itself.
func GateDrawnAs(t string) string { return cmp.Or(GateKinds.DrawnAs[t], t) }

// GateLabel is gate block name, of gate block type t, as every sentence names it: "the change window gate", by the one
// name of its group (GateKinds), with name after it only when a person gave it one. A name a form makes is never one: the
// type itself, a type that draws as the same gate, or <type>-into-<environment> (MadeGateName).
func GateLabel(name, t string) string {
	label := cmp.Or(GateKinds.Labels[GateGroup(t)], "the "+t+" gate")
	kind, _, made := strings.Cut(name, "-into-")
	if name == t || GateDrawnAs(name) == GateDrawnAs(t) || made && GateGroup(kind) == GateGroup(t) {
		return label
	}
	return label + " " + name
}

// GateKindOf is the gate kind a gate block named name draws as when no published block says its type: the kind a form
// made the name from (<kind>-into-<environment>), else the name itself (a gate type a step names directly).
func GateKindOf(name string) string {
	kind, _, _ := strings.Cut(name, "-into-")
	return GateDrawnAs(kind)
}

// GateGroup is the one gate a gate type (or gate block type) is part of, by GateKinds: the ladder step merges the Stages
// a group runs on by it, the step evaluation folds a group's results by it and every list draws one gate per group by it.
func GateGroup(t string) string {
	t = GateDrawnAs(t)
	return cmp.Or(GateKinds.Groups[t], t)
}

// stepOf is the step into the environment s.Object names (<service>/<environment>) that holds it: the worst toned
// first, the one step.evaluation reads (envSteps).
func stepOf(in Input, s Scope) (*Step, bool, error) {
	sts, known, err := envSteps(in, s)
	if len(sts) == 0 {
		return nil, known, err
	}
	return &sts[0], true, nil
}

func stepChecks(keep func(StepGate) bool) func(Input, Scope) ([]string, bool, error) {
	return func(in Input, s Scope) ([]string, bool, error) {
		st, known, err := stepOf(in, s)
		if st == nil {
			return nil, known, err
		}
		var rows []string
		for _, g := range st.Gates {
			if keep(g) {
				rows = append(rows, cmp.Or(g.Name, g.Type))
			}
		}
		return rows, true, nil
	}
}

func stepTone(in Input, s Scope) ([]string, bool, error) {
	st, known, err := stepOf(in, s)
	if st == nil {
		return nil, known, err
	}
	return []string{gatesTone(inGates(*st))}, true, nil
}

// ladderChecks is one ladder step's gates that keep (ladderStep: by the ladder's name or id), each listed once by name,
// the platform's first so a name both carry is listed as the platform's; each row the gate's record and its group.
func ladderChecks(keep func(LadderGate) bool) func(Input, Scope) ([]string, bool, error) {
	return func(in Input, s Scope) ([]string, bool, error) {
		st, known, err := ladderStep(in, s)
		if st == nil {
			return nil, known, err
		}
		var rows []string
		for i, grp := range GateGroups(st.Gates) {
			if grp != "" && keep(st.Gates[i]) {
				rows = append(rows, ladderGateRow(st.Gates[i], grp))
			}
		}
		return rows, true, nil
	}
}

// GateGroups is the list each gate of one ladder step is drawn in, by index:
// after (it judges a release once it lands), platform (the platform map names
// its block) or services (only the Stages add it), each gate name once, the
// platform's first; "" for a gate another row of the same name stands for
// (waves and an error budget are one progressive rollout). The environments
// read serves it on every gate (SegmentGate.Group), so no surface groups a
// step's gates itself.
func GateGroups(gs []LadderGate) []string {
	out := make([]string, len(gs))
	seen := map[string]bool{}
	for _, platformFirst := range []bool{true, false} {
		for i, g := range gs {
			if g.Platform != platformFirst || seen[GateGroup(g.Type)] {
				continue
			}
			seen[GateGroup(g.Type)] = true
			switch {
			case afterRelease[g.Type]:
				out[i] = "after"
			case g.Platform:
				out[i] = "platform"
			default:
				out[i] = "services"
			}
		}
	}
	return out
}

func ladderTone(in Input, s Scope) ([]string, bool, error) {
	holding, known, err := ladderChecks(func(g LadderGate) bool { return g.State == "holding" })(in, s)
	if !known {
		return nil, false, err
	}
	unknown, _, _ := ladderChecks(func(g LadderGate) bool { return g.State == "unknown" })(in, s)
	switch {
	case len(holding) > 0:
		return []string{"warn"}, true, nil
	case len(unknown) > 0:
		return []string{"unknown"}, true, nil
	}
	return []string{"ok"}, true, nil
}
