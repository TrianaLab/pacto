package cli_test

import (
	"bytes"
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/cli"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestEveryCodeReadsOneRecordOnTheCLI (unified audit R5-35, RC18): every
// refusal code of the catalog, raised for the caller's own command, gives
// on the CLI the catalog's next step at the caller's registry, or the
// caller's own command corrected with the one flag it left out, at
// refusal.Placeholder, exactly when it left it out and the command takes
// it, the rule MCP's TestEveryCodeReadsOneRecordOverMCP holds for the same
// samples; and the step runs: never the refused command again, never a
// registry placeholder the caller filled, and every pacto command it names
// a command with those flags.
func TestEveryCodeReadsOneRecordOnTheCLI(t *testing.T) {
	root := cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{Version: "test"})
	cmd, _, _ := root.Find([]string{"block", "plan"})
	inline := cli.InlineFlag(cmd)
	samples := []struct {
		argv []string
		path string
	}{
		{[]string{"block", "plan", "service/payments", "--registry", "reg.io/acme"}, ""},
		{[]string{"block", "plan", "service/payments", "--registry", "reg.io/acme"}, "name"},
		{[]string{"block", "plan", "service/payments"}, "--registry"},
		{[]string{"block", "plan", "service/payments"}, "registry"},
		{[]string{"block", "plan", "service/payments"}, ""},
		{[]string{"block", "plan", "service/payments"}, "values"},
	}
	for _, e := range refusal.Catalog() {
		if e.Family == refusal.FamilyInfo {
			continue
		}
		for _, s := range samples {
			registry := ""
			if len(s.argv) > 3 {
				registry = s.argv[4]
			}
			got := refusal.New(e.Code, s.path, "refused").AtRegistry(registry).ForCommand(s.argv, inline).CLI
			refused := "pacto " + strings.Join(s.argv, " ")
			want := refusal.New(e.Code, s.path, "refused").AtRegistry(registry).CLI
			if arg := refusal.ArgOf(s.path); s.path != "" && registry == "" && inline(refusal.FlagOf(arg)) != "" {
				want = refused + " --" + inline(refusal.FlagOf(arg)) + " " + refusal.ShellQuote(refusal.Placeholder(arg))
			}
			if got != want {
				t.Errorf("%s at %q for %s: CLI next %q, want %q", e.Code, s.path, refused, got, want)
			}
			if got == refused {
				t.Errorf("%s at %q: the next step repeats the refused command", e.Code, s.path)
			}
			if registry != "" && (strings.Contains(got, refusal.RegistryPlaceholder) || strings.Contains(got, "<registry>")) {
				t.Errorf("%s at %q: the next step keeps a registry placeholder the caller filled: %s", e.Code, s.path, got)
			}
			checkNextCommandsRun(t, root, e.Code, got)
		}
	}
}

// checkNextCommandsRun checks every pacto command a next step names is a
// command with those flags.
func checkNextCommandsRun(t *testing.T, root *cobra.Command, code refusal.Code, next string) {
	t.Helper()
	for _, m := range nextCommand.FindAllString(next, -1) {
		for _, c := range regexp.MustCompile(` (?:then|or|and) `).Split(m, -1) {
			if !strings.HasPrefix(c, "pacto ") {
				continue
			}
			if msg := checkNextCommand(root, c); msg != "" {
				t.Errorf("%s: next %q: %s", code, c, msg)
			}
		}
	}
}

// TestRefusedCommandPrintsItsOwnCommandCorrected (R5-35): a command
// refused for a flag it left out prints, as its next step, the same
// command with that flag, the call MCP's next step makes from the same
// arguments: here the listing's own call (listCommand), its placeholder
// quoted as one shell word.
func TestRefusedCommandPrintsItsOwnCommandCorrected(t *testing.T) {
	t.Setenv("PACTO_REGISTRY", "")
	t.Setenv("HOME", t.TempDir())
	root := cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{Version: "test"})
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	err := cli.Execute(context.Background(), root, []string{"block", "list", "--kind", "offering"})
	r, ok := refusal.As(err)
	if !ok || r.Code != refusal.NoRegistry || r.CLI != "pacto block list --registry '<host/path>' --kind offering" {
		t.Fatalf("%v %+v", err, r)
	}
}

// TestUnreachableRegistryNextKeepsCallerFlags (R7-33, RC18): a listing
// refused because the registry did not answer names the caller's registry
// and kind in its next step, on the CLI and over MCP alike.
func TestUnreachableRegistryNextKeepsCallerFlags(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{Version: "test"})
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	err := cli.Execute(context.Background(), root, []string{"block", "list", "--kind", "offering", "--registry", "127.0.0.1:1/acme"})
	r, ok := refusal.As(err)
	if !ok || r.Code != refusal.RegistryUnreadable || !strings.Contains(r.CLI, "--registry 127.0.0.1:1/acme --kind offering") ||
		!strings.Contains(r.MCP, `"kind":"offering"`) || strings.Contains(r.CLI+r.MCP, refusal.RegistryPlaceholder) {
		t.Fatalf("%v %+v", err, r)
	}
}

// TestRefusedNextStepsRunAsWritten (unified audit R11-32, RC18): a delivery
// command with no cluster in the kubeconfig is ClusterUnreachable with the
// step that points the kubeconfig at the hub, never client-go's bare
// KUBERNETES_MASTER error.
func TestRefusedNextStepsRunAsWritten(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("KUBECONFIG", t.TempDir()+"/none")
	root := cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{Version: "test"})
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	argv := []string{"delivery", "propose", "--stage", "s", "--intent-digest", "sha256:" + strings.Repeat("0", 64)}
	r, ok := refusal.As(cli.Execute(context.Background(), root, argv))
	if !ok || r.Code != refusal.ClusterUnreachable || r.CLI != cli.ClusterContextNext || strings.Contains(r.CLI, "KUBERNETES_MASTER") {
		t.Errorf("kubeconfig: %+v (%s)", r, out.String())
	}
}
