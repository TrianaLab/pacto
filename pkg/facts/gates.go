package facts

import (
	"cmp"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// The path to production's figures (convergence round 2, frontend-data
// item 13, RC10): every count, tone and tally a step's gates are said with,
// projected from the ONE evaluation per step and candidate the delivery read
// makes (GET /api/delivery/steps, Live.Steps) and from the ladders the
// environments read draws (Live.Ladders), and the four-state tally of one
// drill's findings. No client file counts, judges or tones a gate.

// StepEval is one Stage's step as GET /api/delivery/steps evaluates it: the
// gates on the way in for the change it judges, each with its result.
type StepEval struct {
	Namespace, Stage, Cluster, Environment string
	Gates                                  []StepGate
}

// StepGate is one gate of a step: its type and name, whether the platform map
// names it, whether it judges after release, whether a list on the way in shows
// it (In) and its result (pass, fail, unknown, waiting, accepted, notrun).
type StepGate struct {
	Type, Name, Result string
	Platform, After    bool
	In                 bool
}

// LadderStep is one step of a ladder as the environments read draws it: the
// gates its Stages run, at most one per type.
type LadderStep struct {
	Ladder, From, To string
	Gates            []LadderGate
}

// LadderGate is one gate on a ladder step: its type, its platform map block
// and whether the platform map names it (false: only the Stages' declarations add it).
type LadderGate struct {
	Type, Block string
	Platform    bool
	// State is the gate's state on the step: clear, holding (a change waits on it now) or unknown.
	State string
}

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
	// that judge a release after it lands (verify, soak), listed apart and never counted as checks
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
	// one drill's open findings in the four results a person reads (object: checks:<service>:<dimension>, the To do's Fix
	// row): problems (errors), warnings, the ones Pacto cannot tell (stale or unknown evidence) and suggestions (info)
	for k, which := range map[string]string{"drill.problems": "err", "drill.warnings": "warn", "drill.cantTell": "unknown", "drill.suggestions": "ok"} {
		defs[k] = Def{Unit: map[string]string{"err": "problem", "warn": "warning", "unknown": "finding Pacto can't tell", "ok": "suggestion"}[which],
			Many: map[string]string{"unknown": "findings Pacto can't tell"}[which], Scopes: obj, rows: count(drillTally(which))}
	}
}

// afterRelease are the gate types that judge a release after it lands.
var afterRelease = map[string]bool{"soak": true, "verify": true}

// gateName is the one name a gate type is listed under: waves and an error budget are one progressive rollout.
func gateName(t string) string {
	if t == "waves" || t == "budget" || t == "errorBudget" {
		return "rollout"
	}
	return t
}

// stepOf is the first Stage's step into the environment s.Object names (<service>/<environment>).
func stepOf(in Input, s Scope) (*StepEval, bool, error) {
	svc, env, ok := strings.Cut(s.Object, "/")
	if !ok || svc == "" || env == "" {
		return nil, false, &Error{"a step names one service and environment as <service>/<environment>"}
	}
	if in.Live == nil || in.Live.Steps == nil {
		return nil, false, nil
	}
	steps, err := in.Live.Steps(svc)
	if err != nil {
		return nil, false, err
	}
	for i := range steps {
		if steps[i].Environment == env {
			return &steps[i], true, nil
		}
	}
	return nil, true, nil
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
	tone := "ok"
	for _, rank := range []struct{ result, tone string }{{"fail", "warn"}, {"waiting", "wait"}, {"unknown", "unknown"}, {"notrun", "unknown"}} {
		for _, g := range st.Gates {
			if g.In && g.Result == rank.result && tone == "ok" {
				tone = rank.tone
			}
		}
	}
	return []string{tone}, true, nil
}

func ladderChecks(keep func(LadderGate) bool) func(Input, Scope) ([]string, bool, error) {
	return func(in Input, s Scope) ([]string, bool, error) {
		lad, step, ok := strings.Cut(s.Object, "/")
		from, to, ok2 := strings.Cut(step, ">")
		if !ok || !ok2 {
			return nil, false, &Error{"a ladder step names one step as <ladder>/<from>><to>"}
		}
		if in.Live == nil || in.Live.Ladders == nil {
			return nil, false, nil
		}
		all, err := in.Live.Ladders()
		if err != nil {
			return nil, false, err
		}
		var rows []string
		seen := map[string]bool{}
		// the platform's gates first, so a name both carry is listed once as the platform's
		for _, platformFirst := range []bool{true, false} {
			for _, ls := range all {
				if ls.Ladder != lad || ls.From != from || ls.To != to {
					continue
				}
				for _, g := range ls.Gates {
					if g.Platform != platformFirst || seen[gateName(g.Type)] {
						continue
					}
					seen[gateName(g.Type)] = true
					if keep(g) {
						rows = append(rows, gateName(g.Type))
					}
				}
			}
		}
		return rows, true, nil
	}
}

// drillTally is one drill's open findings of one result: info is a suggestion, stale or unknown evidence is a finding
// Pacto cannot tell, every other error a problem and every other finding a warning.
func drillTally(which string) func(*fleet.Query, Scope) ([]string, error) {
	return func(q *fleet.Query, s Scope) ([]string, error) {
		rest, ok := strings.CutPrefix(s.Object, "checks:")
		i := strings.LastIndex(rest, ":")
		if !ok || i <= 0 {
			return nil, &Error{"a drill names one service and dimension as checks:<service>:<dimension>"}
		}
		name, dim := rest[:i], rest[i+1:]
		items, err := findings(q, Scope{Service: name})
		if err != nil {
			return nil, err
		}
		var rows []string
		for _, it := range items {
			if drillDim(it.Category) != dim {
				continue
			}
			r := "warn"
			switch {
			case it.Severity == "info":
				r = "ok"
			case it.Category == "stale" || it.Category == "unknown":
				r = "unknown"
			case it.Severity == "error":
				r = "err"
			}
			if r == which {
				rows = append(rows, string(it.Entity.Kind)+":"+it.Entity.Key+" "+it.Code)
			}
		}
		return rows, nil
	}
}

// drillDim is the drill dimension an attention category is listed under: the To do's (fixDim), evidence for stale or
// unknown evidence.
func drillDim(category string) string {
	if category == "stale" || category == "unknown" {
		return "evidence"
	}
	return cmp.Or(fixDim[category], category)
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
