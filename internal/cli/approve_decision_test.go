package cli

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestApproveNeedsDecision (APR-13): a bare pacto delivery approve signs
// nothing; it answers which --decision to pass, before it reads a cluster.
func TestApproveNeedsDecision(t *testing.T) {
	_, err := runDelivery(t, deliveryDeps("alice", nil), "text", "approve", "-n", "prod", "held")
	var r *refusal.Refusal
	if !errors.As(err, &r) || r.Code != refusal.ArgumentInvalid || r.Path != "--decision" || !strings.Contains(r.CLI, "--decision approve|reject|accept-unknown") {
		t.Fatalf("err = %#v", err)
	}
}

// runnableApprove is a pacto delivery approve a person can run as printed:
// the command followed by its arguments, never the command named in prose.
var runnableApprove = regexp.MustCompile(`pacto delivery approve( -| <|" \+|"\+| %s)`)

// TestEveryPrintedApproveSaysTheDecision: every pacto delivery approve line
// Pacto prints or documents (help, hints, refusals, the dashboard's copied
// commands, the docs and the docs prose) carries --decision on the same
// statement, so copying it never fails on a missing flag (APR-13).
func TestEveryPrintedApproveSaysTheDecision(t *testing.T) {
	read := func(path string) bool {
		if strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, ".test.ts") || strings.Contains(path, "node_modules") || strings.Contains(path, "/generated/") {
			return false
		}
		return slices.ContainsFunc([]string{".go", ".md", ".ts", ".svelte"}, func(s string) bool { return strings.HasSuffix(path, s) })
	}
	for _, dir := range []string{"../../internal", "../../pkg", "../../docs", "../../cmd/gendocs", "../../integrations/kubernetes/docs"} {
		_ = filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() || !read(path) {
				return err
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			lines := strings.Split(string(raw), "\n")
			for i, l := range lines {
				if strings.HasPrefix(strings.TrimSpace(l), "//") || !runnableApprove.MatchString(l) {
					continue
				}
				stmt := l
				if i+1 < len(lines) && strings.HasSuffix(strings.TrimSpace(l), "+") {
					stmt += lines[i+1]
				}
				if !strings.Contains(stmt, "--decision") {
					t.Errorf("%s:%d prints pacto delivery approve without --decision: %s", path, i+1, strings.TrimSpace(l))
				}
			}
			return nil
		})
	}
}

// TestValidateNextFollowsState: the three states give the three next steps
// app.NextAfterValid prints after a valid contract, and each is a command of
// the tree whose flags and arguments parse.
func TestValidateNextFollowsState(t *testing.T) {
	steps := []string{
		app.NextAfterValid("svc", app.NextState{TargetFlags: "--k8s", GitBase: "origin/main"}),
		app.NextAfterValid("svc", app.NextState{GitBase: "origin/main"}),
		app.NextAfterValid("svc", app.NextState{}),
	}
	if want := []string{"pacto impact --running svc --k8s", "pacto impact origin/main:svc svc --local .", "pacto ci init"}; !slices.Equal(steps, want) {
		t.Fatalf("got %q, want %q", steps, want)
	}
	for _, next := range steps {
		root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
		cmd, rest, err := root.Find(strings.Fields(strings.TrimPrefix(next, "pacto ")))
		if err == nil {
			err = cmd.ParseFlags(rest)
		}
		if err == nil {
			err = cmd.ValidateArgs(cmd.Flags().Args())
		}
		if err != nil || cmd == root {
			t.Errorf("%q does not run as printed: %v", next, err)
		}
	}
}
