package cli

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// gap is one hole of the capability-by-surface matrix
// (pkg/tasks/testdata/gaps.yaml): a task a surface cannot do, a top-level
// command root help cannot group, or a dashboard Build goal no task names,
// with the workstream that fills it, or "rule" for a hole a product rule
// keeps (an agent never approves).
type gap struct {
	Task    string `yaml:"task,omitempty"`
	Command string `yaml:"command,omitempty"`
	Goal    string `yaml:"goal,omitempty"`
	Surface string `yaml:"surface"`
	Owner   string `yaml:"owner"`
	Why     string `yaml:"why"`
}

// key is what the gap is about, on its surface.
func (g gap) key() string { return g.Surface + ": " + g.Task + g.Command + g.Goal }

var workstream = regexp.MustCompile(`^(W([1-9]|1[0-3])|rule)$`)

// gapSurfaces are the surfaces a test holds gaps.yaml to: cli, mcp and docs
// (TestCapabilityBySurface), cli-group (TestRootHelpIsOneScreen) and
// dashboard and dashboard-label (the dashboard's kit/tasks.test.ts). An entry
// on any other surface no test would ever find stale, so it fails here.
var gapSurfaces = []string{"cli", "mcp", "docs", "cli-group", "dashboard", "dashboard-label"}

// readGaps reads the matrix's holes, each with an owner and a reason; under
// PACTO_WAVE_FINAL=1 only the rule-kept holes remain.
func readGaps(t *testing.T) []gap {
	t.Helper()
	raw, err := os.ReadFile("../../pkg/tasks/testdata/gaps.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var gaps []gap
	if err := yaml.Unmarshal(raw, &gaps); err != nil {
		t.Fatal(err)
	}
	for _, g := range gaps {
		if !slices.Contains(gapSurfaces, g.Surface) {
			t.Errorf("%s: surface %q is none of %v, so no test holds the entry", g.key(), g.Surface, gapSurfaces)
		}
		if !workstream.MatchString(g.Owner) || g.Why == "" {
			t.Errorf("%s: owner %q is no workstream W1-W13 or rule, or it says no why", g.key(), g.Owner)
		}
		if os.Getenv("PACTO_WAVE_FINAL") == "1" && g.Owner != "rule" {
			t.Errorf("%s: still open at release (owner %s)", g.key(), g.Owner)
		}
	}
	return gaps
}

// checkGaps holds the holes found on surfaces equal to the gaps file's
// entries for them: a hole it does not name and an entry no hole needs both
// fail, so the file only shrinks.
func checkGaps(t *testing.T, surfaces []string, holes map[string]string) {
	t.Helper()
	listed := map[string]bool{}
	for _, g := range readGaps(t) {
		if !slices.Contains(surfaces, g.Surface) {
			continue
		}
		listed[g.key()] = true
		if _, ok := holes[g.key()]; !ok {
			t.Errorf("stale gap %q: the surface does it now, delete the entry", g.key())
		}
	}
	for k, why := range holes {
		if !listed[k] {
			t.Errorf("%s: %s, and pkg/tasks/testdata/gaps.yaml names no workstream that fills it", k, why)
		}
	}
}

// TestCapabilityBySurface (product review #706, finding B4): every task of
// the registry is done on the CLI (its command is a visible command), over
// MCP (its tool is a Pacto tool served by the pacto mcp flags the registry
// names: internal/mcp TestEveryToolIsServedByItsDocumentedMode builds that
// server for every tool) and in the docs (its page and anchor exist), or
// the gaps file names the hole. The dashboard column is
// pkg/dashboard/frontend/src/app/kit/tasks.test.ts, over the same file.
func TestCapabilityBySurface(t *testing.T) {
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	holes := map[string]string{}
	for _, task := range tasks.Tasks() {
		if why := cliHole(root, task); why != "" {
			holes["cli: "+task.Name] = why
		}
		if why := mcpHole(task); why != "" {
			holes["mcp: "+task.Name] = why
		}
		if why := docsHole(task.Docs); why != "" {
			holes["docs: "+task.Name] = why
		}
	}
	checkGaps(t, []string{"cli", "mcp", "docs"}, holes)
}

// cliHole is why task is not done on the CLI, "" when it is.
func cliHole(root *cobra.Command, task tasks.Task) string {
	if task.Command == "" {
		return "no CLI command"
	}
	cmd, _, err := root.Find(strings.Fields(task.Command))
	if err != nil || cmd.CommandPath() != "pacto "+task.Command || cmd.Hidden {
		return fmt.Sprintf("pacto %s is no visible command", task.Command)
	}
	return ""
}

// mcpHole is why task is not done over MCP, "" when it is.
func mcpHole(task tasks.Task) string {
	switch {
	case task.Tool == "":
		return "no MCP tool"
	case !tasks.IsTool(task.Tool):
		return task.Tool + " is no Pacto tool"
	}
	return ""
}

// docsHole is why page (path#anchor under docs/) does not exist, "" when
// it does.
func docsHole(page string) string {
	if page == "" {
		return "no docs page"
	}
	path, anchor, _ := strings.Cut(page, "#")
	raw, err := os.ReadFile("../../docs/" + path)
	if err != nil {
		return "docs/" + path + " does not exist"
	}
	if anchor != "" && !slices.Contains(docAnchors(string(raw)), anchor) {
		return "docs/" + path + " has no #" + anchor
	}
	return ""
}

var (
	heading    = regexp.MustCompile(`(?m)^#{1,6} +(.+?)(?: +\{ *#([a-z0-9-]+) *\})? *$`)
	declaredID = regexp.MustCompile(`<a id="([a-z0-9-]+)"`)
	notSlug    = regexp.MustCompile(`[^a-z0-9 -]`)
)

// docAnchors are the anchors a docs page declares: each heading's id
// ({ #id }, else its slug as the docs site makes it) and every <a id>.
func docAnchors(md string) []string {
	var out []string
	for _, m := range heading.FindAllStringSubmatch(md, -1) {
		if m[2] != "" {
			out = append(out, m[2])
			continue
		}
		out = append(out, strings.ReplaceAll(notSlug.ReplaceAllString(strings.ToLower(m[1]), ""), " ", "-"))
	}
	for _, m := range declaredID.FindAllStringSubmatch(md, -1) {
		out = append(out, m[1])
	}
	return out
}

// TestRootHelpIsOneScreen (product review #706, section 4.4, finding C3):
// root help opens with the promise, then lists the Start commands
// under "Start here", every visible top-level command sits in See, Gate or
// Deliver (or the gaps file names it for W6), and its line count stays at
// most rootHelpLines, a ratchet W6 lowers to 45 as the merges land.
func TestRootHelpIsOneScreen(t *testing.T) {
	// measured at W0c (74), plus pacto bootstrap the C.1 merge (D11) added
	// as a Start line (W14), which made its no-installation line redundant
	const rootHelpLines = 76
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	var out strings.Builder
	root.SetOut(&out)
	root.SetArgs([]string{"--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	help := out.String()
	// each Start line names the command its task's CLI runs, as the
	// command tree resolves that CLI (never a field of its own), so root
	// help, pacto_capabilities and the docs give one first command (B3)
	_, block, _ := strings.Cut(help, "Start here:\n")
	block, _, _ = strings.Cut(block, "\n\n")
	lines := strings.Split(block, "\n")
	if len(lines) != len(tasks.Start()) {
		t.Fatalf("root help lists %d Start lines, the registry %d:\n%s", len(lines), len(tasks.Start()), help)
	}
	for i, task := range tasks.Start() {
		cmd, _, err := root.Find(strings.Fields(strings.TrimPrefix(task.CLI, "pacto ")))
		if err != nil {
			t.Fatalf("%s: %v", task.Name, err)
		}
		if f := strings.Fields(lines[i]); !strings.HasSuffix(lines[i], " "+task.Name) || strings.Join(f[:len(strings.Fields(cmd.CommandPath()))], " ") != cmd.CommandPath() {
			t.Errorf("Start line %q, want %s for %q (%s)", lines[i], cmd.CommandPath(), task.Name, task.CLI)
		}
	}
	if n := strings.Count(help, "\n"); n > rootHelpLines {
		t.Errorf("root help is %d lines, over %d:\n%s", n, rootHelpLines, help)
	}
	holes := map[string]string{}
	for _, c := range root.Commands() {
		if c.IsAvailableCommand() && c.Name() != "help" && c.Name() != "completion" && c.GroupID == "" {
			holes["cli-group: "+c.Name()] = "no task runs pacto " + c.Name() + ", so root help cannot put it in See, Gate or Deliver"
		}
	}
	checkGaps(t, []string{"cli-group"}, holes)
}
