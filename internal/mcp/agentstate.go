package mcp

// AgentState is what every server of one process shares with the agents it
// answers: the dashboard and pacto mcp over HTTP build a server per request
// or per session, so state kept in one server would be gone on the next call.
type AgentState struct {
	// pinned are the snapshots cursors read.
	pinned *pinnedQueries
	// hub diffs the fleet while an agent subscribes to a change topic.
	hub *changeHub
}

// NewAgentState is a process's empty agent state.
func NewAgentState() *AgentState { return &AgentState{pinned: &pinnedQueries{}, hub: newChangeHub()} }
