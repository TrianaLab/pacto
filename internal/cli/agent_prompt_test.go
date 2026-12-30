package cli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/fleet"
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
	if err := printAgentPrompts(cmd, []promptAsk{{"pacto_fix_all_in_scope", map[string]string{"scope": "cluster"}}}); err == nil {
		t.Error("a refused scope printed a prompt")
	}
}

// TestValidateAgentPrompt: pacto validate and pacto block check print one
// pacto_fix_problem prompt per finding, with its code, path and the run's next
// step, and keep the run's exit.
func TestValidateAgentPrompt(t *testing.T) {
	dir := filepath.Join(offeringTree(t), "orders")
	for _, args := range [][]string{{"validate"}, {"block", "check"}} {
		out, err := runLocal(t, append(args, "--agent-prompt", dir)...)
		if err == nil || !strings.HasPrefix(out, "Fix a problem Pacto reported\n") || !strings.Contains(out, "TierNotTunable") || strings.Contains(out, "PASS") {
			t.Errorf("%v: %v\n%s", args, err, out)
		}
	}
}

func TestRefusalAsks(t *testing.T) {
	body := `{"asOf":"2026-12-10T00:00:00Z","completeness":"partial","refusals":[
	 {"service":"pay","code":"VersionBumpRequired","cli":"bump the version","reason":"same version"},
	 {"service":"pay","namespace":"shop","stage":"prod","cluster":"eu","code":"ManifestRefused","cli":"fix it"},
	 {"service":"pay","reason":"uncoded"}],
	 "provision":[{"service":{"name":"db"},"namespace":"shop","stage":"dev","codes":["A","B"],"next":"n","message":"m"}]}`
	asks, err := refusalAsks([]byte(body))
	if err != nil || len(asks) != 4 {
		t.Fatalf("%v %+v", err, asks)
	}
	if a := asks[0].args; a["subject"] != "service/pay" || a["next"] != "bump the version" || a["completeness"] != "partial" || a["as_of"] != "2026-12-10T00:00:00Z" {
		t.Errorf("publish refusal: %+v", a)
	}
	if a := asks[1].args; a["subject"] != "stage/shop/prod on member eu" {
		t.Errorf("member refusal: %+v", a)
	}
	if a := asks[3].args; a["code"] != "B" || a["subject"] != "stage/shop/dev" || a["next"] != "n" || a["message"] != "m" {
		t.Errorf("provision refusal: %+v", a)
	}
	if _, err := refusalAsks([]byte("{")); err == nil {
		t.Error("a broken body made prompts")
	}
	cmd := &cobra.Command{}
	cmd.Flags().Bool("agent-prompt", true, "")
	if err := printDeliveryView(cmd, "refusals", []byte("{")); err == nil {
		t.Error("--agent-prompt over a broken refusals view printed prompts")
	}
}

// TestMCPConfig: pacto mcp config prints the client configuration alone on
// stdout, the stdio server by default and the served /mcp with --url, and
// what the agent is told on stderr; a bad scope is refused.
func TestMCPConfig(t *testing.T) {
	out, stderr, err := runRoot(t, defaultDeps(), nil, "mcp", "config")
	if err != nil || !strings.Contains(out, `"command": "pacto"`) || !strings.Contains(stderr, "emergency access") {
		t.Errorf("stdio: %v %s %s", err, out, stderr)
	}
	out, _, err = runRoot(t, defaultDeps(), nil, "mcp", "config", "--url", "https://pacto.example", "--scope", "authoring")
	if err != nil || !strings.Contains(out, `"url": "https://pacto.example/mcp?scope=authoring"`) || strings.Contains(out, "note") {
		t.Errorf("http: %v %s", err, out)
	}
	if _, _, err := runRoot(t, defaultDeps(), nil, "mcp", "config", "--scope", "authoring"); err == nil {
		t.Error("a scope with no URL was accepted")
	}
}
