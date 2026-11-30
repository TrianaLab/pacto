package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// runFleet runs pacto fleet args over q and returns its output.
func runFleet(t *testing.T, q *fleet.Query, args ...string) (string, error) {
	t.Helper()
	orig := buildQuery
	t.Cleanup(func() { buildQuery = orig })
	buildQuery = func(*cobra.Command, *app.Service) (*fleet.Query, error) { return q, nil }
	t.Setenv("PACTO_NO_UPDATE_CHECK", "1")
	root := NewRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"})
	root.SetArgs(append([]string{"fleet"}, args...))
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&bytes.Buffer{})
	err := root.Execute()
	return out.String(), err
}

// TestFleetAgentPrompt: --agent-prompt prints the shared prompt for what
// the command reports, with its asOf and completeness, and the task alone.
func TestFleetAgentPrompt(t *testing.T) {
	q := explainFleet(t)
	out, err := runFleet(t, q, "status", "--agent-prompt")
	if err != nil || !strings.HasPrefix(out, "Fix a problem Pacto reported\n") || !strings.Contains(out, "on service/cart") ||
		!strings.Contains(out, "\n---\n") || !strings.Contains(out, "Pacto observed it at 2026-07-29T12:00:00Z") || strings.Contains(out, "http") {
		t.Errorf("status: %v\n%s", err, out)
	}
	out, err = runFleet(t, q, "explain", "pay", "--agent-prompt")
	if err != nil || !strings.HasPrefix(out, "Fix every problem in a scope\n") || !strings.Contains(out, "pacto_fleet_attention with service pay") {
		t.Errorf("explain service: %v\n%s", err, out)
	}
	out, err = runFleet(t, q, "explain", "prod/k8s/pay", "--kind", "target", "--agent-prompt")
	if err != nil || out != "Nothing here needs a fix.\n" {
		t.Errorf("explain a target with no reason: %v\n%s", err, out)
	}
}

func TestExplainAsks(t *testing.T) {
	res := &fleet.ExplainResult{Kind: "target", Subject: "prod/k8s/pay", Reasons: []fleet.Reason{{Code: "STALE"}, {Code: "STALE"}, {Message: "uncoded"}, {Code: "MISSING", Message: "m"}}}
	asks := explainAsks(res)
	if len(asks) != 2 || asks[0].args["code"] != "STALE" || asks[1].args["subject"] != "target/prod/k8s/pay" || asks[1].args["message"] != "m" {
		t.Errorf("asks = %+v", asks)
	}
	cmd := &cobra.Command{}
	addAgentPromptFlag(cmd)
	if err := printAgentPrompts(cmd, []promptAsk{{"fix_all_in_scope", map[string]string{"scope": "cluster"}}}); err == nil {
		t.Error("a refused scope printed a prompt")
	}
}
