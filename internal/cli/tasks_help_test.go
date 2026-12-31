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
	var help strings.Builder
	root.SetOut(&help)
	root.SetArgs([]string{"--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	rootHelp := help.String()
	if !strings.Contains(rootHelp, pactomcp.ToolFamilyModes()) {
		t.Errorf("pacto --help names no tool family modes:\n%s", rootHelp)
	}
	// it leads with its commands (cold test W8): the command list comes before the guide
	if c, g := strings.Index(rootHelp, "Available Commands:"), strings.Index(rootHelp, "What you can build:"); c < 0 || g < c || c > 400 {
		t.Errorf("pacto --help lists its commands at %d, its guide at %d: the commands come first", c, g)
	}
	// Each kind the agent of cold test 10 (B8) looked for is found by its word.
	for _, kind := range []string{"database", "backup", "certificate", "route", "preview", "temporary environment"} {
		if !strings.Contains(strings.ToLower(rootHelp), kind) {
			t.Errorf("pacto --help names no %s", kind)
		}
	}
	for _, task := range block.Tasks() {
		for name, long := range map[string]string{"pacto": rootHelp, "pacto block": blockCmd.Long} {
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
