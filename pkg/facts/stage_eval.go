package facts

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// The Stage evaluation (convergence round 1, RC10 RC06): one record per
// service and environment (object: <service>/<environment>), from the
// service's own Stage rows (Live.Offers, the rows GET
// /api/delivery/environments answers). stage.evaluation is that one record;
// stage.targets each Stage it is taken over. Every surface that says whether
// the environment is frozen, paused, what runs there and which target holds
// it reads these; none derives them from the rows.

func init() {
	obj := []string{sObject}
	for k, d := range map[string]Def{
		"stage.evaluation": {Unit: "evaluation", Scopes: obj, rows: live(stageEvaluation)},
		"stage.targets":    {Unit: "target", Scopes: obj, rows: live(stageTargets)},
	} {
		defs[k] = d
		liveKeys[k] = true
	}
}

// targetTone is one Stage's tone as its target reads: a held state (paused,
// failed, frozen) is warn, unknown is unknown, a current Stage is ok when its
// running version verified here and unknown until then.
func targetTone(st Stage) (tone, why string) {
	switch st.State {
	case "paused":
		return "warn", "paused"
	case "failed":
		return "warn", "its last change failed"
	case "frozen":
		return "warn", "frozen"
	case "unknown":
		return "unknown", "unknown: never counted as current"
	}
	if st.Verified {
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
		tone, why := targetTone(st)
		rows[i] = url.Values{"ns": {st.Namespace}, "stage": {st.Name}, "cluster": {st.Cluster}, "tone": {tone}, "why": {why},
			"state": {st.State}, "version": {st.Version}, "level": {st.Level}}.Encode()
	}
	return rows, true, nil
}

// stageEvaluation is the environment's one record: found (a Stage delivers
// it), its tone (no Stage: unknown; else the first warn target, else the
// first unknown, else ok) and the target that sets it (bad: ns/stage), frozen
// and why, the pause's message, the versions it runs and the decisions
// waiting on it; with the path to production read, the step into it
// (stepRecord): candidate, step state, next, its gates by result and tone.
func stageEvaluation(in Input, s Scope) ([]string, bool, error) {
	sts, known, err := envStagesOf(in, s)
	if !known {
		return nil, false, err
	}
	v := url.Values{"found": {strconv.FormatBool(len(sts) > 0)}, "tone": {"unknown"}}
	if len(sts) == 0 {
		return []string{v.Encode()}, true, nil
	}
	var bad *Stage
	for _, want := range []string{"warn", "unknown"} {
		for i := range sts {
			if t, _ := targetTone(sts[i]); t == want && bad == nil {
				bad = &sts[i]
			}
		}
	}
	tone := "ok"
	if bad != nil {
		tone, _ = targetTone(*bad)
		v.Set("bad", bad.Namespace+"/"+bad.Name)
	}
	v.Set("tone", tone)
	var running []string
	held := 0
	frozen := false
	for _, st := range sts {
		if st.Version != "" && !slices.Contains(running, st.Version) {
			running = append(running, st.Version)
		}
		held += st.Held
		if st.State == "frozen" && !frozen {
			frozen = true
			v.Set("frozenReason", st.FrozenReason)
		}
		if st.State == "paused" && v.Get("paused") == "" {
			v.Set("paused", st.PauseMessage)
		}
	}
	v.Set("frozen", strconv.FormatBool(frozen))
	v.Set("running", strings.Join(running, ", "))
	v.Set("held", strconv.Itoa(held))
	// the step into the environment, evaluated once on the server (Live.Steps): its candidate, state, gates by result
	// and their tone; absent when the path to production was not read, never a count of the client's
	if steps, ok, err := envSteps(in, s); err != nil {
		return nil, false, err
	} else if ok && len(steps) > 0 {
		stepRecord(v, steps[0])
	}
	return []string{v.Encode()}, true, nil
}
