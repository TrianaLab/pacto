package fleet

// ServiceState is what a change feed compares for one service between two
// snapshots: who owns it and its status strip's worst part.
type ServiceState struct {
	// OwnerKey is the canonical owner key when the current claims name
	// exactly one owner with a team or DRI, else "".
	OwnerKey string
	// Part, State and Reason are the worst part of the service's strip.
	Part   string
	State  string
	Reason string
}

// ServiceStates is the state of every service q holds.
func (q *Query) ServiceStates() map[ServiceKey]ServiceState {
	out := make(map[ServiceKey]ServiceState, len(q.snap.Services))
	for k, s := range q.snap.Services {
		_, owner := q.ownershipState(s)
		st := q.serviceStrip(s)
		w := st.Parts[st.Worst]
		out[k] = ServiceState{OwnerKey: owner, Part: w.Name, State: w.State, Reason: w.Reason}
	}
	return out
}
