package facts

import (
	"cmp"
	"slices"
	"strings"
)

// The delivery facts the ladder, Delivery, a gate's dialog and the Stage and
// decision pages repeat (round 13, lane facts, RC10): each over the one state
// the delivery read gives a Stage (delivery.StageState: paused, failed,
// frozen, autohold, waiting, empty, unverified, verified, unknown), never a
// second reading of its paused, frozen or held fields.

func init() {
	obj := []string{sObject}
	team := []string{sTeam, sDomain, sEnv}
	for k, d := range map[string]Def{
		// a change stopped on its way (Delivery Now's Waiting, one row per Stage it is stopped at): the next change into a Stage
		// paused, failed, frozen or on auto-hold, or a candidate the promoter's plan refuses (GET /api/delivery/steps?held=true and
		// ?blocked=true, the very steps the Waiting list draws)
		"delivery.waiting": {Unit: "change", Scopes: team, rows: live(stoppedChanges)},
		// a change on its way and not held for a person: planned, applying or verifying (Delivery Now's Moving now); the same
		// changes the environments read's moving list pages (pkg/dashboard allMovingChanges)
		"delivery.moving": {Unit: "change", Scopes: team, rows: live(movingNow)},
		// a newer candidate a production Stage could run and nothing on the Stage holds (no pause, freeze or failure)
		"delivery.candidates": {Unit: "Stage", Scopes: team, rows: live(stagesWhere(func(s Stage) bool {
			return s.Tier == "prod" && s.Candidate != "" && s.Candidate != s.Pointer && !stopped[s.State]
		}))},
		// one environment (object: its name): its Stages, the services they deliver, the places they run on and the
		// decisions waiting to move a change into it (every gate on the way in holds them; a gate names the environments it guards)
		"environment.stages":   {Unit: "Stage", Scopes: obj, rows: live(envStages)},
		"environment.services": {Unit: "service", Scopes: obj, rows: live(envServices)},
		"delivery.targets":     {Unit: "target", Scopes: obj, rows: live(envTargets)},
		"gate.holdsNow":        {Unit: "change", Scopes: obj, rows: live(envHeld)},
		"delivery.envChanges":  {Unit: "change", Scopes: obj, rows: live(envMoving)},
		// the changes verified into one environment today (the map's station: "✓ 3 today")
		"environment.verifiedToday": {Unit: "change", Scopes: obj, Window: "day", rows: live(envVerified)},
		// the Stages into one environment that declare one gate kind (object: <environment>/<kind>)
		"gate.stages": {Unit: "Stage", Scopes: obj, rows: live(gateStages)},
	} {
		defs[k] = d
		liveKeys[k] = true
	}
}

// envVerified is the changes History lists as verified into the environment today.
func envVerified(in Input, s Scope) ([]string, bool, error) {
	if in.Live == nil || in.Live.Verified == nil {
		return nil, false, nil
	}
	rows, err := in.Live.Verified(s.Object)
	return rows, err == nil, err
}

// movingNow is the changes on their way in scope that no person holds.
var movingNow = inStages(func(in Input, in2 func(service, env string) bool) ([]string, bool, error) {
	if in.Live == nil || in.Live.Moving == nil {
		return nil, false, nil
	}
	all, err := in.Live.Moving()
	if err != nil {
		return nil, false, err
	}
	var rows []string
	for _, d := range all {
		if d.State != "waiting" && in2(d.Service, d.Environment) {
			rows = append(rows, decisionRow(d))
		}
	}
	return rows, true, nil
})

// stoppedChanges is one row per Stage in scope a change is stopped at
// (<namespace>/<stage> <service> <environment>): held, then blocked, each Stage once.
var stoppedChanges = inStages(func(in Input, in2 func(service, env string) bool) ([]string, bool, error) {
	if in.Live == nil || in.Live.Stopped == nil {
		return nil, false, nil
	}
	var rows []string
	seen := map[string]bool{}
	for _, blocked := range []bool{false, true} {
		sts, err := in.Live.Stopped(blocked)
		if err != nil {
			return nil, false, err
		}
		for _, st := range sts {
			k := st.Namespace + "/" + st.Name
			if !seen[k] && in2(st.Service, st.Environment) {
				seen[k] = true
				rows = append(rows, k+" "+st.Service+" "+st.Environment)
			}
		}
	}
	return rows, true, nil
})

// stopped are the states a Stage holds a change in.
var stopped = map[string]bool{"paused": true, "failed": true, "frozen": true, "autohold": true, "waiting": true}

func envStages(in Input, s Scope) ([]string, bool, error) {
	return stagesWhere(func(Stage) bool { return true })(in, Scope{Env: s.Object})
}

// envServices is the services with a Stage in the environment, each once, by name.
func envServices(in Input, s Scope) ([]string, bool, error) {
	all, known, err := stagesOf(in)
	if !known {
		return nil, false, err
	}
	var rows []string
	for _, st := range all {
		if st.Environment == s.Object {
			rows = append(rows, st.Service)
		}
	}
	slices.Sort(rows)
	return slices.Compact(rows), true, nil
}

// envTargets is the places the environment's Stages run on, each once: the
// cluster a Stage is read from (this dashboard's own when it names none) and
// its namespace there.
func envTargets(in Input, s Scope) ([]string, bool, error) {
	all, known, err := stagesOf(in)
	if !known {
		return nil, false, err
	}
	var rows []string
	for _, st := range all {
		if st.Environment == s.Object {
			rows = append(rows, cmp.Or(st.Cluster, "this cluster")+"/"+st.Namespace)
		}
	}
	slices.Sort(rows)
	return slices.Compact(rows), true, nil
}

// envHeld is the decisions waiting for a person to move a change into the
// environment, or into any of them (object: comma-separated, the
// environments a gate guards the way into), each decision once.
func envHeld(in Input, s Scope) ([]string, bool, error) {
	all, known, err := decisionsOf(in)
	if !known {
		return nil, false, err
	}
	envs := strings.Split(s.Object, ",")
	var rows []string
	for _, d := range all {
		if slices.Contains(envs, d.Environment) {
			rows = append(rows, decisionRow(d))
		}
	}
	return rows, true, nil
}

// gateStages is the Stages into the environment that declare the gate kind.
func gateStages(in Input, s Scope) ([]string, bool, error) {
	env, kind, ok := strings.Cut(s.Object, "/")
	if !ok {
		return nil, false, &Error{"gate.stages names one gate as <environment>/<kind>"}
	}
	return stagesWhere(func(st Stage) bool { return slices.Contains(st.Gates, kind) })(in, Scope{Env: env})
}

// envMoving is the version changes on their way into the environment.
func envMoving(in Input, s Scope) ([]string, bool, error) {
	if in.Live == nil || in.Live.Moving == nil {
		return nil, false, nil
	}
	all, err := in.Live.Moving()
	if err != nil {
		return nil, false, err
	}
	var rows []string
	for _, d := range all {
		if d.Environment == s.Object {
			rows = append(rows, decisionRow(d))
		}
	}
	return rows, true, nil
}
