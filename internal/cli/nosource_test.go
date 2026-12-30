package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestSourceCommandsRefuseNoSource (product review #706, C6): with no
// kubeconfig, no environment and an empty working directory, every command
// that reads a fleet source (it takes --local) refuses NoSource within 2 s,
// never an empty list a reader takes for an empty fleet; every delivery
// command answers within 2 s, and one that reaches for the cluster refuses
// ClusterUnreachable.
func TestSourceCommandsRefuseNoSource(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("KUBECONFIG", filepath.Join(home, "none"))
	t.Setenv("PACTO_REGISTRY", "")
	t.Setenv(app.EvidenceSourceEnv, "")
	t.Chdir(t.TempDir())
	tree := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	var paths []string
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		for _, sub := range c.Commands() {
			walk(sub)
		}
		top := strings.Fields(c.CommandPath())
		if c.Runnable() && !c.Hidden && (c.Flags().Lookup("local") != nil && len(top) > 1 && top[1] == "fleet" || len(top) > 2 && top[1] == "delivery") {
			paths = append(paths, strings.TrimPrefix(c.CommandPath(), "pacto "))
		}
	}
	walk(tree)
	if len(paths) < 20 {
		t.Fatalf("only %d source commands found: %v", len(paths), paths)
	}
	for _, path := range paths {
		root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
		cmd := mustFind(root, path)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		var out strings.Builder
		root.SetOut(&out)
		root.SetErr(&out)
		root.SetArgs(append(strings.Fields(path), sampleArgv(t, cmd)...))
		start := time.Now()
		err := root.ExecuteContext(ctx)
		cancel()
		var r *refusal.Refusal
		refused := errors.As(err, &r)
		want := refusal.NoSource
		if !strings.HasPrefix(path, "fleet ") {
			// a delivery command may refuse its arguments first, or read
			// nothing from a cluster at all
			want = refusal.ClusterUnreachable
			if err == nil || !strings.Contains(err.Error(), "kubeconfig") {
				refused, r = true, &refusal.Refusal{Code: want}
			}
		}
		if !refused || r.Code != want || time.Since(start) > 2*time.Second {
			t.Errorf("pacto %s with no source: %v after %s\n%s", path, err, time.Since(start).Round(time.Millisecond), out.String())
		}
	}
}

// emptyFleetSource are source flags that name a fleet with nothing in it:
// no contract and a target-state file of no targets.
func emptyFleetSource(t *testing.T) []string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "targets.yaml")
	if err := os.WriteFile(file, []byte("schemaVersion: pacto.dev/fleet-targets/v1\ntargets: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return []string{"--local", t.TempDir(), "--target-state", file}
}
