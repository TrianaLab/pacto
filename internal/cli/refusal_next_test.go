package cli_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/cli"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/refusal/refusaltest"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// nextCommand matches one `pacto ...` command inside a catalog Next text, up
// to the punctuation or joining word that ends it.
var nextCommand = regexp.MustCompile(`pacto [^,;()]*`)

// TestEveryNextReplays (product review #706, C6; the CLI half,
// internal/mcp holds the MCP half and the live replays): every `pacto`
// command a catalog code's next step names, for a person (Next) and for an
// agent (Agent), its placeholders filled from the refusal fixtures, is one
// the command tree runs: the subcommand path exists, its flags parse and
// its arguments are ones the command accepts. A step that names a command
// Pacto does not have, or one it refuses, sends a reader nowhere.
func TestEveryNextReplays(t *testing.T) {
	fx := refusaltest.Load(t)
	root := cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{Version: "test"})
	for _, e := range refusal.Catalog() {
		for field, text := range map[string]string{"next": e.Next, "agent": e.Agent} {
			for _, cmdText := range nextCommands(text) {
				if err := checkNextCommand(root, cmdText, fx.Fill); err != "" {
					t.Errorf("%s at %s (owner %q): %q: %s", e.Code, field, e.Owner, cmdText, err)
				}
			}
		}
	}
	fx.Unfilled(t)
}

// nextCommands are the `pacto` commands a next step text names.
func nextCommands(text string) []string {
	var out []string
	for _, m := range nextCommand.FindAllString(text, -1) {
		m, _, _ = strings.Cut(m, ". ") // a sentence ends the command
		m = strings.TrimSuffix(strings.TrimSpace(m), ".")
		for _, c := range regexp.MustCompile(` (?:then|or|and) `).Split(m, -1) {
			if strings.HasPrefix(c, "pacto ") {
				out = append(out, strings.TrimSpace(c))
			}
		}
	}
	return out
}

// fixtureFill is the refusal fixtures' fill of a placeholder, "" for one
// they hold none of.
func fixtureFill(t *testing.T) func(string) string {
	fills := refusaltest.Load(t).Fills
	return func(n string) string { return fills[n] }
}

// checkNextCommand is "" when text, its placeholders filled
// (tasks.FillText), runs on root's tree: the command exists, its flags
// parse and it accepts its arguments; else why not.
func checkNextCommand(root *cobra.Command, text string, fill func(string) string) string {
	words := refusal.ShellWords(tasks.FillText(strings.TrimPrefix(text, "pacto "), fill))
	cmd, rest, err := root.Find(words)
	if err != nil {
		return err.Error()
	}
	if len(rest) > 0 && cmd.HasSubCommands() && cmd.Args == nil && !strings.HasPrefix(rest[0], "-") {
		return "no subcommand " + rest[0] + " under " + cmd.CommandPath()
	}
	cmd.Flags().VisitAll(func(f *pflag.Flag) { _ = f.Value.Set(f.DefValue); f.Changed = false })
	if err := cmd.ParseFlags(rest); err != nil {
		return err.Error()
	}
	if err := cmd.ValidateArgs(cmd.Flags().Args()); err != nil {
		return err.Error()
	}
	if err := cmd.ValidateRequiredFlags(); err != nil {
		return err.Error()
	}
	if err := cmd.ValidateFlagGroups(); err != nil {
		return err.Error()
	}
	return ""
}

// TestWithCLICommandsExist resolves every `pacto` command a refusal's own
// next step names (a WithCLI argument, its string literals joined) against
// the command tree, as TestCatalogNextCommandsExist does for the catalog:
// one rule for every next step, wherever it is built (cold test r11 M12).
func TestWithCLICommandsExist(t *testing.T) {
	fill := fixtureFill(t)
	root := cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{Version: "test"})
	n := 0
	for _, dir := range []string{"../../pkg", "../../internal"} {
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(f, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if sel, isSel := callSel(call, ok); !isSel || sel != "WithCLI" || len(call.Args) != 1 {
					return true
				}
				n++
				for _, cmdText := range nextCommands(literals(call.Args[0])) {
					if msg := checkNextCommand(root, cmdText, fill); msg != "" {
						t.Errorf("%s: WithCLI %q: %s", path, cmdText, msg)
					}
				}
				return true
			})
			return nil
		})
	}
	if n < 50 {
		t.Fatalf("read %d WithCLI calls: the walk missed the tree", n)
	}
}

// callSel is the selector name call calls, false when it is no x.Sel call.
func callSel(call *ast.CallExpr, ok bool) (string, bool) {
	if !ok {
		return "", false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	return sel.Sel.Name, true
}

// literals is e's string literals joined, a computed part read as the
// placeholder <computed>.
func literals(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.BasicLit:
		if s, err := strconv.Unquote(x.Value); err == nil {
			return s
		}
	case *ast.BinaryExpr:
		return literals(x.X) + literals(x.Y)
	}
	return "<computed>"
}

// TestAgentPersonCommandsExist: the commands pacto_block_publish names for
// the person when it holds no signer (internal/mcp unsignedSet) and the
// next steps of a plan (app.BlockPlanNext) exist with every flag they pass
// (cold test r11 B6, M12).
func TestAgentPersonCommandsExist(t *testing.T) {
	root := cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{Version: "test"})
	cmds := []string{
		"pacto block preview --plan plan-1.json --registry r --offering o --compatibility '^1' --values '{}' --ttl 60m --change-set cs",
		"pacto block preview --discard oci://r/a:1@sha256:9 --change-set cs",
		"pacto block preview --extend oci://r/a:1@sha256:9 --ttl 60m --change-set cs",
		"pacto block publish --plan plan-1.json --change-set cs",
		"pacto block preview --pending 1-a --registry r --change-set cs",
	}
	unpinned, _ := block.UnpinnedNext(block.ParseRef("offering/postgresql"))
	cmds = append(cmds, strings.Split(strings.TrimSuffix(unpinned, " (every row pinned to its digest)"), ", which reads the newest, or ")...)
	cmds = append(cmds, fleet.PreviewNotStartedCLI)
	for _, s := range app.BlockPlanNext(block.Plan{Kind: block.KindService, IntentDigest: "sha256:a", Change: block.Change{Kind: block.KindService, Start: &block.Start{Scratch: &block.Scratch{}}}}) {
		cmds = append(cmds, s.Command)
	}
	fill := fixtureFill(t)
	for _, text := range cmds {
		for _, c := range nextCommands(text) {
			if msg := checkNextCommand(root, c, fill); msg != "" {
				t.Errorf("%s: %s", c, msg)
			}
		}
	}
}

// TestRuleCommandsExist (R7-34, RC19): every pacto command an agent rule of
// pkg/block/rules.go names exists with every flag it passes, and a preview
// is ended with the command that ends it (block preview --discard), never
// with delivery approve.
func TestRuleCommandsExist(t *testing.T) {
	root := cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{Version: "test"})
	f, err := parser.ParseFile(token.NewFileSet(), "../../pkg/block/rules.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	fill := fixtureFill(t)
	ast.Inspect(f, func(node ast.Node) bool {
		vs, ok := node.(*ast.ValueSpec)
		if !ok || len(vs.Names) != 1 || !strings.HasPrefix(vs.Names[0].Name, "Rule") || len(vs.Values) != 1 {
			return true
		}
		n++
		for _, cmdText := range nextCommands(literals(vs.Values[0])) {
			if msg := checkNextCommand(root, cmdText, fill); msg != "" {
				t.Errorf("%s: %q: %s", vs.Names[0].Name, cmdText, msg)
			}
		}
		return true
	})
	if n < 5 {
		t.Fatalf("read %d rules: the parse missed rules.go", n)
	}
	if strings.Contains(block.RulePreviewCLI, "delivery approve") || !strings.Contains(block.RulePreviewCLI, "pacto block preview --discard") {
		t.Fatalf("a preview ends with block preview --discard: %s", block.RulePreviewCLI)
	}
}
