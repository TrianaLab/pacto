package block

import (
	"strings"
	"testing"
)

// TestTaskIndexes (cold test 9, B7): both renderings name every task, the
// CLI one with its command and level, the MCP one with its call, and every
// level reads as a word.
func TestTaskIndexes(t *testing.T) {
	cli, mcp := TaskIndexCLI(), TaskIndexMCP()
	if !strings.HasPrefix(cli, TaskIndexIntro) {
		t.Errorf("the CLI index does not open with the intro:\n%s", cli)
	}
	for _, task := range Tasks() {
		if LevelName(task.Level) == "" {
			t.Errorf("%s: level %d reads as nothing", task.Name, task.Level)
		}
		if !strings.Contains(cli, task.Name+" ("+LevelName(task.Level)+"):\n    "+task.CLI) {
			t.Errorf("the CLI index lacks %q", task.Name)
		}
		if !strings.Contains(mcp, task.Name+": "+task.MCP) {
			t.Errorf("the MCP index lacks %q", task.Name)
		}
		if task.Tool == "" || task.CLI == "" || task.MCP == "" {
			t.Errorf("%s has no CLI, MCP or tool", task.Name)
		}
	}
}
