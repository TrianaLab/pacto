package facts

import (
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/semver"
)

// The Stage evaluation (convergence round 1, RC10 RC06): one record per
// service and environment (object: <service>/<environment>). step.evaluation
// is that one record, taken over the one step evaluation (Live.Steps: the
// steps into the environment, their condition, hold and running version) and
// the decisions waiting on the step (its held field); stage.targets each Stage it is
// taken over, with the version and level the delivery read lists (Live.Offers).
// Both tone a Stage by one function (targetTone). Every surface that says
// whether the environment is frozen, paused, what runs there, which target
// holds it, its gates and who the change reaches reads these; none derives
// them from the rows.

func init() {
	obj := []string{sObject}
	for k, d := range map[string]Def{
		"stage.targets": {Unit: "target", Scopes: obj, rows: live(stageTargets)},
	} {
		defs[k] = d
		liveKeys[k] = true
	}
}

// targetTone is one Stage's tone from its condition (delivery.StageState: a
// Stage row's State and a step's Condition are that one state): a held state
// (paused, failed, frozen) is warn, unknown is unknown, any other is ok when
// its running version verified here and unknown until then. stage.targets and
// stage.evaluation both read it.
func targetTone(state string, verified bool) (tone, why string) {
	switch state {
	case "paused":
		return "warn", "paused"
	case "failed":
		return "warn", "its last change failed"
	case "frozen":
		return "warn", "frozen"
	case "unknown":
		return "unknown", "unknown: never counted as current"
	}
	if verified {
		return "ok", ""
	}
	return "unknown", ""
}

// envStagesOf is the service's Stages into the environment named by s.Object (<service>/<environment>).
func envStagesOf(in Input, s Scope) ([]Stage, bool, error) {
	svc, env, ok := strings.Cut(s.Object, "/")
	if !ok || svc == "" || env == "" {
		return nil, false, &Error{"a Stage evaluation names one service and environment as <service>/<environment>"}
	}
	if in.Live == nil || in.Live.Offers == nil {
		return nil, false, nil
	}
	all, err := in.Live.Offers(svc)
	if err != nil {
		return nil, false, err
	}
	return slices.DeleteFunc(slices.Clone(all), func(st Stage) bool { return st.Service != svc || st.Environment != env }), true, nil
}

// stageTargets is one row per Stage into the environment, in the order the
// delivery read lists them: ns, stage, cluster, its tone and why, the version
// it runs and its level (each a query-encoded field).
func stageTargets(in Input, s Scope) ([]string, bool, error) {
	sts, known, err := envStagesOf(in, s)
	if !known {
		return nil, false, err
	}
	rows := make([]string, len(sts))
	for i, st := range sts {
		tone, why := targetTone(st.State, st.Verified)
		rows[i] = url.Values{"ns": {st.Namespace}, "stage": {st.Name}, "cluster": {st.Cluster}, "tone": {tone}, "why": {why},
			"state": {st.State}, "version": {st.Version}, "level": {st.Level}}.Encode()
	}
	return rows, true, nil
}

// worstStep is the first warn step, else the first unknown one, else nil.
func worstStep(steps []Step) *Step {
	var bad *Step
	for _, want := range []string{"warn", "unknown"} {
		for i := range steps {
			if t, _ := targetTone(steps[i].Condition, steps[i].Verified); t == want && bad == nil {
				bad = &steps[i]
			}
		}
	}
	return bad
}

// stepEvaluation is the environment's one record, taken over the one step
// evaluation (envSteps: Live.Steps, pkg/dashboard evaluateStep) and the
// decisions waiting on the step (stepHeld; no second key serves them): found (a Stage
// delivers it), its tone (no Stage: unknown; else the first warn step, else
// the first unknown, else ok) and the Stage that sets it (bad: ns/stage),
// frozen and why, the pause's message, the versions it runs and how many
// decisions wait on it; then the step into it (stepRecord): candidate, step
// state, next, its gates by result and tone, the approvals recorded and the
// consumers the change reaches. Nothing here reads a Stage row.
func stepEvaluation(in Input, s Scope) ([]string, bool, error) {
	steps, known, err := envSteps(in, s)
	if !known {
		return nil, false, err
	}
	v := url.Values{"found": {strconv.FormatBool(len(steps) > 0)}, "tone": {"unknown"}}
	if len(steps) == 0 {
		return []string{v.Encode()}, true, nil
	}
	bad := worstStep(steps)
	tone := "ok"
	if bad != nil {
		tone, _ = targetTone(bad.Condition, bad.Verified)
		v.Set("bad", bad.Namespace+"/"+bad.Name)
	}
	v.Set("tone", tone)
	var running []string
	frozen := false
	for _, st := range steps {
		if st.Running != "" && !slices.Contains(running, st.Running) {
			running = append(running, st.Running)
		}
		// the step's condition and what holds it (its Hold), as the step's own state says them first
		if st.Condition == "frozen" && !frozen {
			frozen = true
			v.Set("frozenReason", st.HoldWhy)
		}
		if st.Condition == "paused" && v.Get("paused") == "" {
			v.Set("paused", st.HoldWhy)
		}
	}
	v.Set("frozen", strconv.FormatBool(frozen))
	if len(running) == 0 {
		running = envRunning(in, steps[0].Service, steps[0].Environment)
	}
	if len(running) > 0 { // absent: Pacto cannot name what runs here (unknown, never none)
		v.Set("running", strings.Join(running, ", "))
	}
	// the decisions waiting on the step, unknown (absent) when no decision was read
	if held, ok, err := stepHeld(in, steps[0].Service, steps[0].Environment); err != nil {
		return nil, false, err
	} else if ok {
		v.Set("held", strconv.Itoa(held))
	}
	stepRecord(v, steps[0])
	return []string{v.Encode()}, true, nil
}

// envRunning is what runs in env when no step there names its version:
// service.versionStates' one read (runningEnvs), the one status.perEnv names,
// newest first, so no page picks between the step and the status record.
func envRunning(in Input, svc, env string) []string {
	sv, err := service(in.Q, Scope{Object: svc})
	if err != nil {
		return nil
	}
	var out []string
	for v, es := range runningEnvs(in, sv) {
		if slices.Contains(es, env) {
			out = append(out, v)
		}
	}
	slices.SortFunc(out, func(a, b string) int { return semver.Compare(b, a) })
	return out
}
