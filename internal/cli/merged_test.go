package cli

import (
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// mergeRun is what one run of a merged command's implementation got.
type mergeRun struct {
	Args  []string
	Flags map[string]string
}

// sampleArgv is argv old accepts: the fewest placeholder arguments its
// Args take and a value for each flag it requires.
func sampleArgv(t *testing.T, old *cobra.Command) []string {
	t.Helper()
	var argv []string
	old.LocalFlags().VisitAll(func(f *pflag.Flag) {
		if len(f.Annotations[cobra.BashCompOneRequiredFlag]) == 0 {
			return
		}
		switch f.Value.Type() {
		case "bool":
			argv = append(argv, "--"+f.Name)
		case "duration":
			argv = append(argv, "--"+f.Name+"=1s")
		default:
			argv = append(argv, "--"+f.Name+"=1")
		}
	})
	for n := 0; n <= 3; n++ {
		args := make([]string, n)
		for i := range args {
			args[i] = "x"
		}
		if old.ValidateArgs(args) == nil {
			return append(args, argv...)
		}
	}
	t.Fatalf("pacto %s takes no argv of up to 3 arguments", old.CommandPath())
	return nil
}

// runMergeRecorded runs argv on a fresh tree whose old implementation of m
// records what it got instead of running, and returns that and stderr.
func runMergeRecorded(t *testing.T, m tasks.Merge, argv []string) (mergeRun, string) {
	t.Helper()
	// a source of each kind, so requireSource lets the recorder run
	t.Setenv("PACTO_REGISTRY", "127.0.0.1:1/acme")
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, deliveryDeps("alice", nil))
	old := mustFind(root, m.Old)
	var got mergeRun
	old.RunE = func(cmd *cobra.Command, args []string) error {
		got = mergeRun{Args: args, Flags: map[string]string{}}
		cmd.LocalFlags().VisitAll(func(f *pflag.Flag) {
			if f.Changed {
				got.Flags[f.Name] = f.Value.String()
			}
		})
		return nil
	}
	var stdout, stderr strings.Builder
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs(argv)
	if err := root.Execute(); err != nil {
		t.Fatalf("pacto %s: %v\n%s", strings.Join(argv, " "), err, stderr.String())
	}
	if got.Flags == nil {
		t.Fatalf("pacto %s never ran pacto %s's implementation", strings.Join(argv, " "), m.Old)
	}
	return got, stderr.String()
}

// mergeSourceVerdict runs argv through the root, with no source configured
// in an empty folder and old's implementation stubbed out, and answers the
// refusal the root's source gate (requireSource) gives, nil when it lets
// the command run.
func mergeSourceVerdict(t *testing.T, m tasks.Merge, argv []string) *refusal.Refusal {
	t.Helper()
	t.Setenv("PACTO_REGISTRY", "")
	t.Setenv(app.EvidenceSourceEnv, "")
	t.Chdir(t.TempDir())
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, deliveryDeps("alice", nil))
	mustFind(root, m.Old).RunE = func(*cobra.Command, []string) error { return nil }
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs(argv)
	r, _ := refusal.As(root.Execute())
	return r
}

// TestEveryMergeIsAHiddenAlias (product review #706, section 4.4, D10):
// every tasks.Merges old name is a hidden command that says its new name,
// and pacto <old> <argv> and pacto <new> <Flags> <argv> run one
// implementation with the same arguments and flags. The aliases live for
// one release: pkg/tasks TestAliasesLiveOneRelease.
func TestEveryMergeIsAHiddenAlias(t *testing.T) {
	for _, m := range tasks.Merges {
		t.Run(m.Old, func(t *testing.T) {
			root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
			old, nw := mustFind(root, m.Old), mustFind(root, m.New)
			if !old.Hidden || nw.Hidden {
				t.Fatalf("pacto %s hidden %v, pacto %s hidden %v", m.Old, old.Hidden, m.New, nw.Hidden)
			}
			if !strings.Contains(old.Long, mergeCall(m)) {
				t.Errorf("pacto %s --help does not name %s", m.Old, mergeCall(m))
			}
			argv := sampleArgv(t, old)
			viaOld, note := runMergeRecorded(t, m, append(strings.Fields(m.Old), argv...))
			viaNew, quiet := runMergeRecorded(t, m, append(append(strings.Fields(m.New), m.Flags...), argv...))
			// the flag that selects the old behaviour on the new path is one
			// old never had, or one of old's own at its default
			if name := strings.TrimPrefix(m.Flags[0], "--"); old.LocalFlags().Lookup(name) == nil || viaNew.Flags[name] == old.LocalFlags().Lookup(name).DefValue {
				delete(viaNew.Flags, name)
			}
			if !reflect.DeepEqual(viaOld, viaNew) {
				t.Errorf("pacto %s ran %+v, %s %+v", m.Old, viaOld, mergeCall(m), viaNew)
			}
			if !strings.Contains(note, "is now "+mergeCall(m)) || strings.Contains(quiet, "is now") {
				t.Errorf("the old name's note: old %q, new %q", note, quiet)
			}
			// with no source, both paths read one source: both run or both
			// refuse, and the new path's next step keeps its selector
			oldR := mergeSourceVerdict(t, m, append(strings.Fields(m.Old), argv...))
			newR := mergeSourceVerdict(t, m, append(append(strings.Fields(m.New), m.Flags...), argv...))
			if (oldR == nil) != (newR == nil) || (oldR != nil && oldR.Code != newR.Code) {
				t.Errorf("with no source pacto %s refused %v, %s %v", m.Old, oldR, mergeCall(m), newR)
			}
			if newR != nil && newR.Code == refusal.NoSource && !strings.HasPrefix(newR.CLI, mergeCall(m)+" ") {
				t.Errorf("%s refused NoSource with the next step %q, which drops %s", mergeCall(m), newR.CLI, strings.Join(m.Flags, " "))
			}
		})
	}
}

// TestMergedFlagIsAHiddenAlias: each tasks.FlagMerges old flag sets its new
// flag and no help names it.
func TestMergedFlagIsAHiddenAlias(t *testing.T) {
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	for oldName, newName := range tasks.FlagMerges {
		found := false
		var walk func(c *cobra.Command)
		walk = func(c *cobra.Command) {
			for _, sub := range c.Commands() {
				walk(sub)
			}
			f := c.Flags().Lookup(newName)
			if f == nil {
				return
			}
			found = true
			if err := c.Flags().Set(oldName, "http://a:4318"); err != nil || !strings.Contains(f.Value.String(), "http://a:4318") {
				t.Errorf("pacto %s --%s did not set --%s: %v", c.CommandPath(), oldName, newName, err)
			}
			if strings.Contains(c.UsageString(), "--"+oldName) {
				t.Errorf("pacto %s --help names --%s", c.CommandPath(), oldName)
			}
		}
		walk(root)
		if !found {
			t.Errorf("no command has --%s", newName)
		}
	}
}
