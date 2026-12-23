package cli

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/block"
)

// TestEveryBuilderTaskHasACLIPathInHelp (cold test 9, B7): pacto --help
// and pacto block --help name every builder task with its command, every
// command is one the tree has, with every flag it names, and pacto --help
// names the pacto mcp flag of every tool family.
func TestEveryBuilderTaskHasACLIPathInHelp(t *testing.T) {
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	blockCmd, _, err := root.Find([]string{"block"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(root.Long, pactomcp.ToolFamilyModes()) {
		t.Errorf("pacto --help names no tool family modes:\n%s", root.Long)
	}
	// Each kind the agent of cold test 10 (B8) looked for is found by its word.
	for _, kind := range []string{"database", "backup", "certificate", "route", "preview", "temporary environment"} {
		if !strings.Contains(strings.ToLower(root.Long), kind) {
			t.Errorf("pacto --help names no %s", kind)
		}
	}
	for _, task := range block.Tasks() {
		for name, long := range map[string]string{"pacto": root.Long, "pacto block": blockCmd.Long} {
			if !strings.Contains(long, task.Name+" (") || !strings.Contains(long, task.CLI) {
				t.Errorf("%s --help does not name %q with %s", name, task.Name, task.CLI)
			}
		}
		checkTaskCommand(t, root, task)
	}
}

// checkTaskCommand: task's CLI names a command the tree has, with every flag
// it names.
func checkTaskCommand(t *testing.T, root *cobra.Command, task block.Task) {
	t.Helper()
	words := strings.Fields(task.CLI)
	var path []string
	for _, w := range words[1:] {
		if strings.HasPrefix(w, "-") || strings.ContainsAny(w, "/<") {
			break
		}
		path = append(path, w)
	}
	cmd, _, err := root.Find(path)
	if err != nil || cmd == root {
		t.Errorf("%s: %q is no command", task.Name, strings.Join(path, " "))
		return
	}
	for _, w := range words {
		if flag, ok := strings.CutPrefix(w, "--"); ok && cmd.Flags().Lookup(flag) == nil {
			t.Errorf("%s: %s has no flag --%s", task.Name, cmd.CommandPath(), flag)
		}
	}
}
