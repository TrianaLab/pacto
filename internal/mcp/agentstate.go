package mcp

import (
	"time"

	"github.com/trianalab/pacto/v4/pkg/block"
)

// AgentState is what every server of one process shares with the agents it
// answers: the dashboard and pacto mcp over HTTP build a server per request
// or per session, so state kept in one server would be gone on the next call.
type AgentState struct {
	// pinned are the snapshots cursors read.
	pinned *pinnedQueries
	// hub diffs the fleet while an agent subscribes to a change topic.
	hub *changeHub
	// feedback counts each caller's pacto_feedback reports.
	feedback *feedbackLimiter
	// blocks are the block plans pacto_block_publish takes by intent digest.
	blocks *blockPlans
}

// NewAgentState is a process's empty agent state.
func NewAgentState() *AgentState {
	return &AgentState{pinned: &pinnedQueries{}, hub: newChangeHub(), feedback: newFeedbackLimiter(time.Now), blocks: &blockPlans{plans: map[string]block.Plan{}}}
}
