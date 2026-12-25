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
		// a change stopped on its way, as Delivery Now's Waiting lists it: a failed change, a Stage that holds what comes
		// next (paused, failed, frozen, on auto-hold or refused by its plan) and what the caller asked for that waits for
		// somebody else; one row per change, its key first
		"delivery.waiting": {Unit: "change", Scopes: team, rows: live(waitingChanges)},
		// a change on its way and not stopped (Delivery Now's Moving now): applying or verifying; one held for a person
		// is the To do's (todo.decide), never moving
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
		// the Stages into one environment that declare one gate kind (object: <environment>/<kind>)
		"gate.stages": {Unit: "Stage", Scopes: obj, rows: live(gateStages)},
	} {
		defs[k] = d
		liveKeys[k] = true
	}
}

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

// stageScope keeps a service and environment in s (its services, its environment when one is named).
func stageScope(in Input, s Scope) (func(service, env string) bool, error) {
	names, err := stageServices(in.Q, s)
	if err != nil {
		return nil, err
	}
	return func(svc, env string) bool { return (names == nil || names[svc]) && (s.Env == "" || env == s.Env) }, nil
}

// waitingChanges is the changes Delivery Now's Waiting lists, in scope.
func waitingChanges(in Input, s Scope) ([]string, bool, error) {
	if in.Live == nil || in.Live.Waiting == nil {
		return nil, false, nil
	}
	all, err := in.Live.Waiting()
	if err != nil {
		return nil, false, err
	}
	keep, err := stageScope(in, s)
	if err != nil {
		return nil, false, err
	}
	var rows []string
	for _, w := range all {
		if keep(w.Service, w.Environment) {
			rows = append(rows, w.Key+" "+w.Service+" "+w.Environment)
		}
	}
	slices.Sort(rows)
	return slices.Compact(rows), true, nil
}

// movingNow is the version changes applying or verifying, in scope.
func movingNow(in Input, s Scope) ([]string, bool, error) {
	if in.Live == nil || in.Live.Moving == nil {
		return nil, false, nil
	}
	all, err := in.Live.Moving()
	if err != nil {
		return nil, false, err
	}
	keep, err := stageScope(in, s)
	if err != nil {
		return nil, false, err
	}
	var rows []string
	for _, d := range all {
		if d.State != "waiting" && keep(d.Service, d.Environment) {
			rows = append(rows, decisionRow(d))
		}
	}
	return rows, true, nil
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
