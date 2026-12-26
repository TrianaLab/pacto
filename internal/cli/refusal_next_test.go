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

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/cli"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// nextCommand matches one `pacto ...` command inside a catalog Next text, up
// to the punctuation or joining word that ends it.
var nextCommand = regexp.MustCompile(`pacto [^,;()]*`)

// TestCatalogNextCommandsExist resolves every `pacto` command a catalog
// entry's Next names against the real command tree: the subcommand path
// exists and every --flag it passes is a flag of that command. A Next step
// that names a command Pacto does not have sends a reader nowhere.
func TestCatalogNextCommandsExist(t *testing.T) {
	root := cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{Version: "test"})
	for _, e := range refusal.Catalog() {
		for _, m := range nextCommand.FindAllString(e.Next, -1) {
			for _, cmdText := range regexp.MustCompile(` (?:then|or|and) `).Split(m, -1) {
				if !strings.HasPrefix(cmdText, "pacto ") {
					continue
				}
				if err := checkNextCommand(root, cmdText); err != "" {
					t.Errorf("%s: Next %q: %s", e.Code, cmdText, err)
				}
			}
		}
	}
}

func checkNextCommand(root *cobra.Command, text string) string {
	fields := strings.Fields(strings.TrimPrefix(text, "pacto "))
	var words []string
	for _, f := range fields {
		if !regexp.MustCompile(`^[a-z][a-z0-9-]*$`).MatchString(f) {
			break
		}
		words = append(words, f)
	}
	cmd, rest, err := root.Find(words)
	if err != nil {
		return err.Error()
	}
	if len(rest) > 0 && cmd.HasSubCommands() && cmd.Args == nil {
		return "no subcommand " + rest[0] + " under " + cmd.CommandPath()
	}
	for _, f := range fields {
		if !strings.HasPrefix(f, "--") {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimPrefix(f, "--"), "=")
		if cmd.Flags().Lookup(name) == nil && cmd.InheritedFlags().Lookup(name) == nil {
			return "no flag --" + name + " on " + cmd.CommandPath()
		}
	}
	return ""
}

// TestWithCLICommandsExist resolves every `pacto` command a refusal's own
// next step names (a WithCLI argument, its string literals joined) against
// the command tree, as TestCatalogNextCommandsExist does for the catalog:
// one rule for every next step, wherever it is built (cold test r11 M12).
func TestWithCLICommandsExist(t *testing.T) {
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
				for _, m := range nextCommand.FindAllString(literals(call.Args[0]), -1) {
					for _, cmdText := range regexp.MustCompile(` (?:then|or|and) `).Split(m, -1) {
						if strings.HasPrefix(cmdText, "pacto ") {
							if msg := checkNextCommand(root, cmdText); msg != "" {
								t.Errorf("%s: WithCLI %q: %s", path, cmdText, msg)
							}
						}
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

// literals is e's string literals joined, a computed part read as a space.
func literals(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.BasicLit:
		if s, err := strconv.Unquote(x.Value); err == nil {
			return s
		}
	case *ast.BinaryExpr:
		return literals(x.X) + literals(x.Y)
	}
	return " "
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
	for _, c := range cmds {
		if msg := checkNextCommand(root, c); msg != "" {
			t.Errorf("%s: %s", c, msg)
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
	ast.Inspect(f, func(node ast.Node) bool {
		vs, ok := node.(*ast.ValueSpec)
		if !ok || len(vs.Names) != 1 || !strings.HasPrefix(vs.Names[0].Name, "Rule") || len(vs.Values) != 1 {
			return true
		}
		n++
		for _, m := range nextCommand.FindAllString(literals(vs.Values[0]), -1) {
			for _, cmdText := range regexp.MustCompile(` (?:then|or|and) `).Split(m, -1) {
				if strings.HasPrefix(cmdText, "pacto ") && !strings.HasPrefix(cmdText, "pacto_") {
					if msg := checkNextCommand(root, cmdText); msg != "" {
						t.Errorf("%s: %q: %s", vs.Names[0].Name, cmdText, msg)
					}
				}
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
