package mcp

import (
	"encoding/json"
	"testing"
)

// Surface budgets (cold test r18 R18-8): what an agent reads before its
// first call, the initialize instructions and tools/list of a server that
// serves every family. A ratchet: lower them as guidance moves into the
// task record, never raise them.
const (
	// 1.7 KB with fleet and delivery since W7a counted each family's tools
	// (tools/list names them), from 2.7 KB in W0c and 21.8 KB before; the
	// guidance per family is the agent context's.
	maxInstructionsBytes = 7 << 8
	maxToolsListBytes    = 210 << 10 // 208 KB for 54 tools, from 510 KB with the code enum on each
)

// TestAgentSurfaceFitsItsBudget: the instructions and the tool list stay
// within their budgets, so an agent's context is not mostly tool schema;
// the refusal catalog is served once at pacto://refusals, never per tool.
func TestAgentSurfaceFitsItsBudget(t *testing.T) {
	full := composedModes(t, true)
	full.Bundle, full.Transport = nil, "stdio"
	srv := mustNew("test", Authoring{}, full)
	instr := catalogSession(t, srv).InitializeResult().Instructions
	tools := listTools(t, srv)
	raw, _ := json.Marshal(tools)
	t.Logf("instructions %d bytes, tools/list %d bytes for %d tools", len(instr), len(raw), len(tools))
	if len(instr) > maxInstructionsBytes {
		t.Errorf("the instructions are %d bytes, over %d", len(instr), maxInstructionsBytes)
	}
	if len(raw) > maxToolsListBytes {
		t.Errorf("tools/list is %d bytes, over %d", len(raw), maxToolsListBytes)
	}
}
