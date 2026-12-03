package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/internal/mcp"
)

// uiSources maps each dashboard source file a person reads (tests and the
// generated SDK aside) to its text.
func uiSources(t *testing.T) map[string]string {
	t.Helper()
	root := filepath.Join("..", "..", "pkg", "dashboard", "frontend", "src")
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && d.Name() == "generated":
			return filepath.SkipDir
		case d.IsDir() || strings.Contains(d.Name(), ".test.") || !strings.HasSuffix(path, ".ts") && !strings.HasSuffix(path, ".svelte"):
			return nil
		}
		raw, err := os.ReadFile(path)
		out[path] = string(raw)
		return err
	})
	if err != nil || len(out) == 0 {
		t.Fatalf("read %s: %v (%d files)", root, err, len(out))
	}
	return out
}

var uiToolName = regexp.MustCompile(`\bpacto_[a-z_]+`)

// TestUIToolNamesAreRegistered: every MCP tool name the dashboard shows a
// person is one the widest server serves, and every argument a tool call it
// shows passes is one that tool takes (DM-28), so a copied agent line never
// names a tool or an argument that does not exist. The widest agent context
// names every registered tool and prompt and nothing else (internal/mcp
// TestAgentContextNamesEveryRegisteredTool).
func TestUIToolNamesAreRegistered(t *testing.T) {
	served := map[string]bool{}
	for _, n := range uiToolName.FindAllString(mcp.AgentContext(func(string) bool { return true }), -1) {
		served[n] = true
	}
	args := mcpNames(t)
	for path, text := range uiSources(t) {
		for _, n := range uiToolName.FindAllString(text, -1) {
			if !served[n] {
				t.Errorf("%s names %s, which no Pacto MCP server registers", path, n)
			}
		}
		for _, p := range unknownArguments(text, args) {
			t.Errorf("%s: %s", path, p)
		}
	}
	// The check itself: an argument the tool does not take is named.
	expect(t, slices.Equal(unknownArguments(`pacto_block_plan({ kind: "ladder", draft: "platform-map", edit: {"ladders.a.path": ["dev"]} })`, args),
		[]string{"pacto_block_plan takes no argument draft"}), "an unknown argument goes unnoticed")
}

// uiToolCall is a tool call a person can copy: a tool name, an optional
// parenthesis and the opening brace of its arguments.
var uiToolCall = regexp.MustCompile(`\b(pacto_[a-z_]+)\s*\(?\s*\{`)

// uiArgument is one key of an argument object, after its opening brace or
// a comma, quoted or not.
var uiArgument = regexp.MustCompile(`(?:^|,)\s*["']?([a-z_]+)["']?\s*:`)

// unknownArguments names each top-level argument a tool call in text passes
// that args ("<tool>.<argument>") does not hold; nested objects (a start,
// an edit's paths) are values, never arguments.
func unknownArguments(text string, args map[string]bool) []string {
	var out []string
	for _, m := range uiToolCall.FindAllStringSubmatchIndex(text, -1) {
		tool, depth := text[m[2]:m[3]], 0
		var top strings.Builder
		for _, r := range text[m[1]-1:] {
			switch r {
			case '{':
				depth++
				continue
			case '}':
				depth--
			}
			if depth == 0 {
				break
			}
			if depth == 1 {
				top.WriteRune(r)
			}
		}
		for _, a := range uiArgument.FindAllStringSubmatch(top.String(), -1) {
			if !args[tool+"."+a[1]] {
				out = append(out, tool+" takes no argument "+a[1])
			}
		}
	}
	return out
}

// uiCommand is a quoted pacto command line in the dashboard source: the
// words after pacto up to the first flag, placeholder or closing quote.
var uiCommand = regexp.MustCompile("[`'\"]pacto((?: [a-z][a-z-]*)+)")

// TestUICLINamesExist: every pacto command the dashboard shows a person
// resolves to a command of this CLI. A word after a command that only
// groups others must be one of them.
func TestUICLINamesExist(t *testing.T) {
	root := NewRootCommand(nil, VersionInfo{})
	seen := 0
	for path, text := range uiSources(t) {
		for _, m := range uiCommand.FindAllStringSubmatch(text, -1) {
			seen++
			words := strings.Fields(m[1])
			cmd, rest, err := root.Find(words)
			if err != nil || cmd == root || (len(rest) > 0 && cmd.HasSubCommands() && !cmd.Runnable()) {
				t.Errorf("%s shows pacto%s, which this CLI does not have", path, m[1])
			}
		}
	}
	if seen == 0 {
		t.Error("the dashboard shows no pacto command: the pattern no longer matches")
	}
}

// uiPromptTemplates is the dashboard's union of the server's agent prompt
// templates every action prompt is one of.
var uiPromptTemplates = regexp.MustCompile(`export type PromptTemplate = ([^;]+);`)

// TestEveryActionHasAPromptTemplate: every template the dashboard builds an
// action's Agent prompt from is a prompt the server serves (MCP prompts,
// /api/agent-prompt, --agent-prompt), and an action no template covers gets
// no prompt (kit/post.test.ts) rather than one guessed from its label.
func TestEveryActionHasAPromptTemplate(t *testing.T) {
	text := uiSources(t)[filepath.Join("..", "..", "pkg", "dashboard", "frontend", "src", "app", "kit", "prompts.ts")]
	m := uiPromptTemplates.FindStringSubmatch(text)
	if m == nil {
		t.Fatal("kit/prompts.ts declares no PromptTemplate union")
	}
	for _, q := range strings.Split(m[1], "|") {
		name := strings.Trim(strings.TrimSpace(q), "'")
		if _, err := mcp.PromptText(name, map[string]string{"code": "PlanStale", "scope": "owner", "key": "team:payments"}); err != nil {
			t.Errorf("the dashboard builds action prompts from %s, which the server does not serve: %v", name, err)
		}
	}
	if !strings.Contains(text, "if (!tpl) return null;") {
		t.Error("btnSpec no longer refuses an action no template covers")
	}
}
