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
	// R12-29 (RC32): one environment's facts also take the page's Showing (team, domain), so its heading and the rows it
	// lists are those of the services the page shows, never every team's under "Showing: payments"
	envObj := []string{sObject, sTeam, sDomain}
	for k, d := range map[string]Def{
		// the changes stopped on their way, as Delivery Now's Waiting lists them (convergence round 3, items 7 and 12): a
		// failed change whose Stage stays frozen, a Stage a pause, a failure, a freeze or an auto-hold holds, a production
		// candidate a plan refuses now and what the caller asked for that somebody else decides; one row per change, by the
		// key the list draws it under
		"delivery.waiting": {Unit: "change", Scopes: team, rows: live(waitingChanges)},
		// the changes on their way and not waiting for a person: planned, applying or verifying (Delivery Now's Moving now),
		// the very list the environments answer's moving holds (pkg/dashboard allMovingChanges), by operation
		"delivery.moving": {Unit: "change", Scopes: team, rows: live(movingChanges)},
		// a newer candidate a production Stage could run and nothing on the Stage holds (no pause, freeze or failure)
		"delivery.candidates": {Unit: "Stage", Scopes: team, rows: live(stagesWhere(func(s Stage) bool {
			return s.Tier == "prod" && s.Candidate != "" && s.Candidate != s.Pointer && !stopped[s.State]
		}))},
		// one environment (object: its name): its Stages, the services they deliver, the places they run on and the
		// decisions waiting to move a change into it (every gate on the way in holds them; a gate names the environments it guards)
		"environment.stages":   {Unit: "Stage", Scopes: envObj, rows: live(envStages)},
		"environment.services": {Unit: "service", Scopes: envObj, rows: live(envServices)},
		"delivery.targets":     {Unit: "target", Scopes: envObj, rows: live(envTargets)},
		"gate.holdsNow":        {Unit: "change", Scopes: envObj, rows: live(envHeld)},
		"delivery.envChanges":  {Unit: "change", Scopes: envObj, rows: live(envMoving)},
		// the promotions verified into one environment since the start of today (object: its name), as History lists them:
		// the live map's "✓ N verified into <environment> today" (convergence round 3, item 3)
		"environment.verifiedToday": {Unit: "change", Scopes: obj, Window: "day", rows: live(verifiedToday)},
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
	return stagesWhere(func(Stage) bool { return true })(in, Scope{Env: s.Object, Team: s.Team, Domain: s.Domain})
}

// shown is whether a service is among those the scope's Showing (team, domain) holds: every one when it names none.
func shown(in Input, s Scope) (func(service string) bool, error) {
	names, err := stageServices(in.Q, Scope{Team: s.Team, Domain: s.Domain})
	return func(svc string) bool { return names == nil || names[svc] }, err
}

// envServices is the services with a Stage in the environment, each once, by name.
func envServices(in Input, s Scope) ([]string, bool, error) {
	all, known, err := stagesOf(in)
	if !known {
		return nil, false, err
	}
	keep, err := shown(in, s)
	if err != nil {
		return nil, false, err
	}
	var rows []string
	for _, st := range all {
		if st.Environment == s.Object && keep(st.Service) {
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
	keep, err := shown(in, s)
	if err != nil {
		return nil, false, err
	}
	var rows []string
	for _, st := range all {
		if st.Environment == s.Object && keep(st.Service) {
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
	keep, err := shown(in, s)
	if err != nil {
		return nil, false, err
	}
	var rows []string
	for _, d := range all {
		if slices.Contains(envs, d.Environment) && keep(d.Service) {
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
	keep, err := shown(in, s)
	if err != nil {
		return nil, false, err
	}
	var rows []string
	for _, d := range all {
		if d.Environment == s.Object && keep(d.Service) {
			rows = append(rows, decisionRow(d))
		}
	}
	return rows, true, nil
}

// Stopped is one change stopped on its way: its key as Delivery's Waiting list draws it (namespace/operation for a
// change, <condition>:namespace/stage for a Stage that holds the next one, blocked:namespace/stage for a refused
// candidate, draft:<id> for a draft), the service and the environment it waits to enter ("" when unread).
type Stopped struct {
	Key, Service, Environment string
}

// scopedKeys is the keys of the rows whose service and environment s keeps, each once, in their order; a row that
// names no service (a draft) or no environment is in every such scope.
func scopedKeys[T any](in Input, s Scope, all []T, of func(T) (key, service, env string)) ([]string, bool, error) {
	names, err := stageServices(in.Q, s)
	if err != nil {
		return nil, false, err
	}
	seen := map[string]bool{}
	var rows []string
	for _, x := range all {
		k, svc, env := of(x)
		if seen[k] || (names != nil && svc != "" && !names[svc]) || (s.Env != "" && env != "" && env != s.Env) {
			continue
		}
		seen[k] = true
		rows = append(rows, k)
	}
	return rows, true, nil
}

// waitingChanges is every change stopped on its way in scope (Live.Waiting).
func waitingChanges(in Input, s Scope) ([]string, bool, error) {
	if in.Live == nil || in.Live.Waiting == nil {
		return nil, false, nil
	}
	all, err := in.Live.Waiting()
	if err != nil {
		return nil, false, err
	}
	return scopedKeys(in, s, all, func(w Stopped) (string, string, string) { return w.Key, w.Service, w.Environment })
}

// movingChanges is every change on its way in scope that does not wait for a person, by namespace/operation.
func movingChanges(in Input, s Scope) ([]string, bool, error) {
	if in.Live == nil || in.Live.Moving == nil {
		return nil, false, nil
	}
	all, err := in.Live.Moving()
	if err != nil {
		return nil, false, err
	}
	on := slices.DeleteFunc(slices.Clone(all), func(d Decision) bool { return d.State == "waiting" })
	return scopedKeys(in, s, on, func(d Decision) (string, string, string) { return d.Namespace + "/" + d.Name, d.Service, d.Environment })
}

// verifiedToday is the operations verified into the environment s.Object today (Live.VerifiedToday).
func verifiedToday(in Input, s Scope) ([]string, bool, error) {
	if in.Live == nil || in.Live.VerifiedToday == nil {
		return nil, false, nil
	}
	rows, err := in.Live.VerifiedToday(s.Object)
	return rows, err == nil, err
}
