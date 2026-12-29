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
	// 21.3 KB with fleet and delivery, plus 512 bytes for the promise block
	// that opens every server (W0a); W0c cuts the instructions to about 15
	// lines and lowers this well under 22 KB.
	maxInstructionsBytes = 22<<10 + 512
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
