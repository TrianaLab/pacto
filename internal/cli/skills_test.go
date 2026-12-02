package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pactomcp "github.com/trianalab/pacto/v4/internal/mcp"
)

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestSkillsCommandPrintsContext(t *testing.T) {
	out, _, err := runRoot(t, defaultDeps(), nil, "skills")
	all, _ := pactomcp.ServedOver("stdio")
	expect(t, err == nil && out == pactomcp.AgentContext(all), "pacto skills: %v\n%s", err, out)
	out, _, err = runRoot(t, defaultDeps(), nil, "skills", "--for", "http")
	expect(t, err == nil && strings.Contains(out, "pacto_schema") && !strings.Contains(out, "pacto_edit"), "pacto skills --for http: %v\n%s", err, out)
	_, _, err = runRoot(t, defaultDeps(), nil, "skills", "--for", "ws")
	expect(t, err != nil && strings.Contains(err.Error(), "stdio or http"), "pacto skills --for ws: %v", err)
	out, _, err = runRoot(t, defaultDeps(), nil, "skills", "--output-format", "json")
	var doc map[string]string
	expect(t, err == nil && json.Unmarshal([]byte(out), &doc) == nil && doc["agentContext"] == pactomcp.AgentContext(all), "pacto skills -o json: %v\n%s", err, out)
	_, _, err = runRoot(t, defaultDeps(), failWriter{}, "skills")
	expect(t, err != nil, "a closed output is an error")
}

// TestAgentContextFileIsCurrent: docs/agent-context.txt is the output of
// pacto skills; run make gen-llms after changing the agent context.
func TestAgentContextFileIsCurrent(t *testing.T) {
	want, err := os.ReadFile(filepath.Join("..", "..", "docs", "agent-context.txt"))
	expect(t, err == nil, "read docs/agent-context.txt: %v (run make gen-llms)", err)
	out, _, err := runRoot(t, defaultDeps(), nil, "skills")
	expect(t, err == nil && out == string(want), "docs/agent-context.txt is out of date: run make gen-llms")
}
