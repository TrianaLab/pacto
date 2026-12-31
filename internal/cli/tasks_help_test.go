package cli

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// TestEveryBuilderTaskHasACLIPathInHelp (cold test 9, B7): pacto block
// --help names every builder task the CLI does with its command, every
// task's command is one the tree has, with every flag it names, and pacto
// mcp --help names the pacto mcp flag of every tool family.
func TestEveryBuilderTaskHasACLIPathInHelp(t *testing.T) {
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	blockCmd, _, err := root.Find([]string{"block"})
	if err != nil {
		t.Fatal(err)
	}
	mcpCmd, _, err := root.Find([]string{"mcp"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(mcpCmd.Long, tasks.FamilyModes()) {
		t.Errorf("pacto mcp --help names no tool family modes:\n%s", mcpCmd.Long)
	}
	// Each kind the agent of cold test 10 (B8) looked for is found by its word.
	for _, kind := range []string{"database", "backup", "certificate", "route", "preview", "temporary environment"} {
		if !strings.Contains(strings.ToLower(blockCmd.Long), kind) {
			t.Errorf("pacto block --help names no %s", kind)
		}
	}
	for _, task := range tasks.Build() {
		if task.CLI != "" && (!strings.Contains(blockCmd.Long, task.Name+" (") || !strings.Contains(blockCmd.Long, task.CLI)) {
			t.Errorf("pacto block --help does not name %q with %s", task.Name, task.CLI)
		}
	}
	for _, task := range tasks.Tasks() {
		if task.CLI != "" {
			checkTaskCommand(t, root, task)
		}
	}
}

// checkTaskCommand: task's CLI names a command the tree has, with every flag
// it names.
func checkTaskCommand(t *testing.T, root *cobra.Command, task tasks.Task) {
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
