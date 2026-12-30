package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/internal/pactify"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestSkillsCommandPrintsContext(t *testing.T) {
	out, _, err := runRoot(t, defaultDeps(), nil, "skills")
	all, _ := pactomcp.ServedOver("stdio", false, false)
	expect(t, err == nil && out == pactomcp.AgentContext(all) && !strings.Contains(out, "pacto_fleet_search") && strings.Contains(out, tasks.RestartCommand("<registry>")),
		"pacto skills describes pacto mcp with no flag (cold test r3 C14): %v\n%s", err, out)
	out, _, err = runRoot(t, defaultDeps(), nil, "skills", "--fleet", "--delivery")
	expect(t, err == nil && strings.Contains(out, "pacto_fleet_get") && strings.Contains(out, "pacto_delivery_status") && !strings.Contains(out, "pacto_publish,"),
		"pacto skills --fleet --delivery: %v\n%s", err, out)
	out, _, err = runRoot(t, defaultDeps(), nil, "skills", "--for", "http")
	http, _ := pactomcp.ServedOver("http", false, false)
	expect(t, err == nil && strings.Contains(out, "pacto_schema") && out == pactomcp.AgentContext(http),
		"pacto skills --for http is the HTTP server's agent context: %v\n%s", err, out)
	_, _, err = runRoot(t, defaultDeps(), nil, "skills", "--for", "ws")
	expect(t, err != nil && strings.Contains(err.Error(), "stdio or http"), "pacto skills --for ws: %v", err)
	out, _, err = runRoot(t, defaultDeps(), nil, "skills", "--output-format", "json")
	var doc map[string]string
	expect(t, err == nil && json.Unmarshal([]byte(out), &doc) == nil && doc["agentContext"] == pactomcp.AgentContext(all), "pacto skills -o json: %v\n%s", err, out)
	_, _, err = runRoot(t, defaultDeps(), failWriter{}, "skills")
	expect(t, err != nil, "a closed output is an error")
}

// TestLLMSTxtIsCurrent: docs/llms.txt is the output of pacto skills; run
// make gen-agent-context after changing the agent context.
func TestLLMSTxtIsCurrent(t *testing.T) {
	want, err := os.ReadFile(filepath.Join("..", "..", "docs", "llms.txt"))
	expect(t, err == nil, "read docs/llms.txt: %v (run make gen-agent-context)", err)
	out, _, err := runRoot(t, defaultDeps(), nil, "skills", "--fleet", "--delivery")
	expect(t, err == nil && out == string(want), "docs/llms.txt is out of date: run make gen-agent-context")
}

// TestInitAgentsSectionSaysWhatTheAgentContextSays: the AGENTS.md section
// pacto init writes and the agent context steer an agent with the same
// line (Amendment 2026-11-27e), and every tool the section names is one
// the widest server registers.
func TestInitAgentsSectionSaysWhatTheAgentContextSays(t *testing.T) {
	const steer = "Operate through Pacto; use the cluster directly only under emergency access."
	all, _ := pactomcp.ServedOver("stdio", true, true)
	context := pactomcp.AgentContext(all)
	if !strings.Contains(pactify.AgentsSection, steer) || !strings.Contains(context, steer) {
		t.Fatalf("the steering line differs:\n%s\n---\n%s", pactify.AgentsSection, context)
	}
	for _, tool := range uiToolName.FindAllString(pactify.AgentsSection, -1) {
		if !strings.Contains(context, tool) {
			t.Errorf("AGENTS.md names %s, which no server registers", tool)
		}
	}
}
