package facts

import (
	"slices"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// R17-12 (RC101): how far each agent goes on its own has one home, Settings > Agents, which lists every agent (a service
// whose newest revision exposes tools: an mcp interface, the shape a golden path starts as an agent) with the autonomy level
// of each of its Stages; each row opens that Stage's Who approves, where the level changes.

// StageLevel is one Stage's autonomy level as the delivery autonomy read answers it ("" when the Stage reports none).
type StageLevel struct {
	Environment, Level string
}

func init() {
	defs["agents.autonomy"] = Def{Unit: "agent Stage", Scopes: nil, rows: live(agentsAutonomy)}
	liveKeys["agents.autonomy"] = true
}

// agentServices is every service whose newest revision exposes an mcp interface, by name.
func agentServices(q *fleet.Query) []string {
	snap := q.SnapshotForSerialization()
	var out []string
	for _, s := range snap.Services {
		rev := fleet.NewestRevision(snap, s, nil)
		if rev == nil || rev.Contract == nil {
			continue
		}
		if slices.ContainsFunc(rev.Contract.Interfaces, func(i contract.Interface) bool { return i.Type == contract.InterfaceTypeMCP }) {
			out = append(out, s.Name)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// agentsAutonomy is "<agent>\t<environment>\t<level>" for each Stage of each agent, and "<agent>\t\t" for an agent with
// no Stage (it is listed, with no level to change yet).
func agentsAutonomy(in Input, _ Scope) ([]string, bool, error) {
	if in.Live == nil || in.Live.Autonomy == nil {
		return nil, false, nil
	}
	var rows []string
	for _, a := range agentServices(in.Q) {
		st, err := in.Live.Autonomy(a)
		if err != nil {
			return nil, false, err
		}
		if len(st) == 0 {
			rows = append(rows, a+"\t\t")
		}
		for _, x := range st {
			rows = append(rows, a+"\t"+x.Environment+"\t"+x.Level)
		}
	}
	return rows, true, nil
}
