package tasks

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// TestTaskIndexes (cold test 9, B7): the build index names every builder
// task the CLI does with its command and level, every level says what the
// next one changes, and a task's MCP call names its tool.
func TestTaskIndexes(t *testing.T) {
	cli := TaskIndexCLI()
	if !strings.HasPrefix(cli, TaskIndexIntro) {
		t.Errorf("the CLI index does not open with the intro:\n%s", cli)
	}
	for _, task := range Build() {
		if task.CLI != "" && !strings.Contains(cli, task.Name+" ("+block.LevelName(task.Level)+"):\n    "+task.CLI) {
			t.Errorf("the CLI index lacks %q", task.Name)
		}
		if (task.Tool == "") != (task.MCP == "") || task.Tool != "" && !strings.Contains(task.MCP, task.Tool) {
			t.Errorf("%s: its MCP call %q and its tool %q disagree", task.Name, task.MCP, task.Tool)
		}
	}
	for i := range block.BuildLevels[:len(block.BuildLevels)-1] {
		if !strings.Contains(TaskIndexIntro, fmt.Sprintf("level %d, the %s: %s", i+2, block.BuildLevels[i+1].Name, block.BuildLevels[i+1].Changes)) {
			t.Errorf("level %d does not say what the next level changes", i+1)
		}
	}
}

// TestPreviewTaskIsATask (cold test 10, B8): the preview step an edit
// chains is the preview task the indexes list.
func TestPreviewTaskIsATask(t *testing.T) {
	p := PreviewTask()
	found := false
	for _, task := range Tasks() {
		found = found || reflect.DeepEqual(task, p)
	}
	if !found || p.Tool != "pacto_block_publish" {
		t.Fatalf("preview task %+v", p)
	}
}

// TestEveryLevelHasAnAgentPath (unified audit U21): every abstraction level
// and the platform plane has a task, and the paths a level needs are in the
// record: an offering's defaults and availability, an interface field with
// its default, the cloud accounts of level 5 linked to the producer's
// identity, and reading a platform document's schema first.
func TestEveryLevelHasAnAgentPath(t *testing.T) {
	byLevel := map[int]string{}
	for _, task := range Build() {
		byLevel[task.Level] += task.Name + " " + task.MCP + " " + task.CaveatMCP + "\n"
	}
	for level, wants := range map[int][]string{
		0: {"kind: stage", "detail: input_schema"},
		1: {"kind: service"},
		2: {"adapterValues.<field>", "adapters.<env>.values.<field>", "environments.<env>.offerings", "default"},
		3: {"core.properties.<field>", "default"},
		4: {"adapters.<env>.ref", "kind: adapter"},
		5: {"kind: producer", "allowedAccounts", "cloud identity"},
	} {
		for _, w := range wants {
			if !strings.Contains(byLevel[level], w) {
				t.Errorf("%s has no agent path naming %q:\n%s", block.LevelName(level), w, byLevel[level])
			}
		}
	}
}

// TestEveryLevelAndGoalHasATask (unified audit V22, RC19): every level the
// builder names, the platform plane included, and every goal of the
// abstraction-level amendment (composition among them) has a task, so no
// level or goal is missing from the help, the capabilities and the MCP
// instructions that render the task record.
func TestEveryLevelAndGoalHasATask(t *testing.T) {
	levels := map[int]bool{}
	for _, task := range Build() {
		levels[task.Level] = true
	}
	for level := range len(block.BuildLevels) + 1 {
		if !levels[level] {
			t.Errorf("no task at %s", block.LevelName(level))
		}
	}
	for _, goal := range []string{"Create a service", "Offer to teams", "Compose several offerings", "Define an interface", "Switch an offering's adapter",
		"Install a producer", "Limit the cloud accounts", "Change a Stage", "Make an offering available"} {
		if !strings.Contains(TaskIndexCLI(), goal) {
			t.Errorf("no task for the goal %q", goal)
		}
	}
}

// TestEveryOfferingPathIsInHelp (R10-31, RC19): every path an offering's
// binding takes (OfferingEditPaths, the MCP schema's list) is named by a task
// recipe on both surfaces, so the help, the schema and the capabilities read
// one record: adapters.<env>.values was in the schema and in no help.
func TestEveryOfferingPathIsInHelp(t *testing.T) {
	var cli, mcp strings.Builder
	for _, task := range Tasks() {
		cli.WriteString(task.CLI + task.Caveat + "\n")
		mcp.WriteString(task.MCP + task.CaveatMCP + "\n")
	}
	for _, p := range block.OfferingEditPaths {
		stem, _, _ := strings.Cut(p, ".<field>")
		stem, _, _ = strings.Cut(stem, ".<class>")
		if !strings.Contains(cli.String(), stem) || !strings.Contains(mcp.String(), stem) {
			t.Errorf("%s: no task recipe names it on the CLI and over MCP", p)
		}
	}
}

// TestLevelFourSwitchesTheBinding (unified audit R12-33): the level 4 task
// switches the adapter an offering's binding names (adapters.<env>.ref) on
// both surfaces; writing a new adapter is its caveat, never the task.
func TestLevelFourSwitchesTheBinding(t *testing.T) {
	for _, task := range Tasks() {
		if task.Level != 4 {
			continue
		}
		if !strings.Contains(task.CLI, "offering/<name> --set adapters.<env>.ref=") || !strings.Contains(task.MCP, `"adapters.<env>.ref"`) ||
			strings.Contains(task.CLI, "--start scratch") {
			t.Errorf("%s: %s | %s", task.Name, task.CLI, task.MCP)
		}
	}
}

// TestTaskMCPRenderingNamesNoCommand (unified audit R13-36, RC19): for
// every task record, what an MCP surface renders of it (its call and its
// caveat in MCP words) names tools, never a CLI command; only pacto mcp,
// the server a person starts, may be named.
func TestTaskMCPRenderingNamesNoCommand(t *testing.T) {
	cli := regexp.MustCompile(`\bpacto [a-z][a-z-]*`)
	for _, task := range Tasks() {
		for _, m := range cli.FindAllString(task.MCP+" "+task.CaveatFor(true), -1) {
			if m != "pacto mcp" {
				t.Errorf("%s: its MCP rendering names the CLI command %q: %s (%s)", task.Name, m, task.MCP, task.CaveatFor(true))
			}
		}
	}
	// the rules MCP text and the agent context render (their CLI twins,
	// RulePreviewCLI and RuleOfferingsCLI, are CLI help's)
	for name, rule := range map[string]string{"RuleDeliver": block.RuleDeliver, "RulePreview": block.RulePreview, "RuleOfferings": block.RuleOfferings,
		"RuleTwoPeople": block.RuleTwoPeople, "RuleReads": block.RuleReads, "RulePreviewValues": block.RulePreviewValues, "RuleImpact": block.RuleImpact,
		"RuleNeverApprove": block.RuleNeverApprove, "RuleUnknown": block.RuleUnknown} {
		for _, m := range cli.FindAllString(rule, -1) {
			if m != "pacto mcp" {
				t.Errorf("%s, rendered over MCP, names the CLI command %q", name, m)
			}
		}
	}
}

// TestEveryTaskIsGroupedOnce: every task has a unique name and is part of
// See, Gate or Deliver; the six Start tasks are product review #706's
// (section 4.4), in its order; a door is one of the three Build doors.
func TestEveryTaskIsGroupedOnce(t *testing.T) {
	seen := map[string]bool{}
	for _, task := range Tasks() {
		if seen[task.Name] {
			t.Errorf("%q is listed twice", task.Name)
		}
		seen[task.Name] = true
		if !slices.Contains([]string{"see", "gate", "deliver"}, task.Group) {
			t.Errorf("%q: group %q is none of see, gate and deliver", task.Name, task.Group)
		}
		if task.Door != "" && !slices.ContainsFunc(Doors, func(d Door) bool { return d.ID == task.Door }) {
			t.Errorf("%q: door %q is no Build door", task.Name, task.Door)
		}
	}
	var start []string
	for _, task := range Start() {
		start = append(start, task.Command)
	}
	if want := []string{"init", "validate", "diff", "impact", "ci init", "mcp config"}; !slices.Equal(start, want) {
		t.Errorf("Start here lists %v, want %v", start, want)
	}
}

// TestCommandOf: a task's command is the cobra path its CLI runs.
func TestCommandOf(t *testing.T) {
	for cli, want := range map[string]string{"pacto block plan service/<name> --set x": "block plan", "pacto init <name>": "init",
		"pacto block get stage --detail input_schema": "block get", "pacto ci init": "ci init", "": ""} {
		if got := commandOf(cli); got != want {
			t.Errorf("commandOf(%q) = %q, want %q", cli, got, want)
		}
	}
}

// TestInstructionsNameOnlyServedTools: for any set of served tools, the
// instructions name only tools in it, hold the three rules and point at
// the agent context, and fit 20 lines of text.
func TestInstructionsNameOnlyServedTools(t *testing.T) {
	var all []string
	for _, f := range Families {
		all = append(all, f.Tools...)
	}
	name := regexp.MustCompile(`pacto_[a-z_]*[a-z]`)
	for seed := range 64 {
		served := map[string]bool{}
		for i, tool := range all {
			served[tool] = (i*7+seed*13)%(seed%5+2) == 0
		}
		text := Instructions(func(n string) bool { return served[n] })
		for _, n := range name.FindAllString(text, -1) {
			if !served[n] {
				t.Fatalf("seed %d: the instructions name %s, which is not served:\n%s", seed, n, text)
			}
		}
		for _, want := range append(slices.Clone(Rules), AgentContextURI) {
			if !strings.Contains(text, want) {
				t.Fatalf("seed %d: the instructions lack %q", seed, want)
			}
		}
		if n := nonBlankLines(text); n > 20 {
			t.Fatalf("seed %d: the instructions are %d lines, over 20:\n%s", seed, n, text)
		}
	}
}

// nonBlankLines counts the lines of text that hold any.
func nonBlankLines(text string) int {
	n := 0
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimSpace(l) != "" {
			n++
		}
	}
	return n
}

// TestToolTableInDocs: every docs page that maps tools to servers holds
// the one table Families renders, between its pacto:tools markers, and so
// does the CLI reference's pacto mcp note; make gen-cli-docs writes them.
func TestToolTableInDocs(t *testing.T) {
	for _, path := range append(slices.Clone(ToolTablePages), "cli-reference.md") {
		raw, err := os.ReadFile("../../docs/" + path)
		if err != nil {
			t.Fatal(err)
		}
		want, ok := WithToolTable(string(raw))
		if !ok {
			t.Errorf("docs/%s holds no pacto:tools markers", path)
			continue
		}
		if string(raw) != want {
			t.Errorf("docs/%s's tool table drifted from tasks.Families; run make gen-cli-docs", path)
		}
	}
	if _, ok := WithToolTable("no markers"); ok {
		t.Error("a page with no markers took the table")
	}
}

// TestNoHandToolTable (#706 B3): no docs page or CLI note maps pacto mcp
// servers to tools by hand outside the pacto:tools markers: a table whose
// header pairs tools with a server column, or whose rows open with a pacto mcp
// invocation, is a second copy of the registry that drifts.
func TestNoHandToolTable(t *testing.T) {
	serverColumn := regexp.MustCompile(`^\| *Tools? *\|(.*\|)? *(Mode|Served by|Server) *\|`)
	var hits []string
	for _, root := range []string{"../../docs", "../../integrations/kubernetes/docs", "../../cmd/gendocs/prose"} {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".md") || strings.Contains(path, "/superpowers/") {
				return err
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			in := false
			for i, l := range strings.Split(string(raw), "\n") {
				switch {
				case l == strings.TrimSuffix(toolTableOpen, "\n"):
					in = true
				case l == toolTableClose:
					in = false
				case !in && (serverColumn.MatchString(l) || strings.HasPrefix(l, "| `pacto mcp")):
					hits = append(hits, fmt.Sprintf("%s:%d", path, i+1))
				}
			}
			return nil
		})
	}
	if len(hits) > 0 {
		t.Errorf("hand-written server-to-tool tables; render them with the pacto:tools markers:\n%s", strings.Join(hits, "\n"))
	}
	if !serverColumn.MatchString("| Tools | Mode | Read or write |") {
		t.Error("the detector misses a Mode column")
	}
}

// TestToolFamiliesTableMatchesTheRegistry (W0c): the MCP reference's
// hand-written "Tool families and their boundaries" table, under the
// generated one, names in its Tools cells the tools Families holds: the
// Authoring rows are Contract files and Building blocks, the Fleet query rows
// are Fleet reads, and "Outside these families" names Catalog and This
// server. W10 trims the section to its boundaries and deletes this copy and
// this test; PACTO_WAVE_FINAL=1 fails while it is still there.
func TestToolFamiliesTableMatchesTheRegistry(t *testing.T) {
	raw, err := os.ReadFile("../../docs/mcp-reference.md")
	if err != nil {
		t.Fatal(err)
	}
	_, sec, ok := strings.Cut(string(raw), "\n## Tool families and their boundaries\n")
	if !ok {
		t.Skip("the hand-written families table is gone (W10); delete this test")
	}
	if os.Getenv("PACTO_WAVE_FINAL") == "1" {
		t.Error("docs/mcp-reference.md still copies the tool families by hand (owner W10)")
	}
	sec, _, _ = strings.Cut(sec, "\n## ")
	tool := regexp.MustCompile("`(pacto_[a-z_]+)`")
	named := func(s string) []string {
		var out []string
		for _, m := range tool.FindAllStringSubmatch(s, -1) {
			out = append(out, m[1])
		}
		slices.Sort(out)
		return slices.Compact(out)
	}
	of := func(names ...string) []string {
		var out []string
		for _, f := range Families {
			if slices.Contains(names, f.Name) {
				out = append(out, f.Tools...)
			}
		}
		slices.Sort(out)
		return out
	}
	cells := map[string]string{}
	for _, l := range strings.Split(sec, "\n") {
		if c := strings.Split(l, "|"); len(c) > 3 && strings.HasPrefix(strings.TrimSpace(c[1]), "**") {
			fam := strings.Trim(strings.SplitN(strings.TrimSpace(c[1]), "**", 3)[1], "* ")
			cells[fam] += c[2]
		}
		if rest, ok := strings.CutPrefix(l, "Outside these families:"); ok {
			before, _, _ := strings.Cut(rest, "The publish and delivery tools")
			cells["Outside"] = before
		}
	}
	for row, want := range map[string][]string{
		"Authoring":   of("Contract files", "Building blocks"),
		"Fleet query": of("Fleet reads"),
		"Outside":     of("Catalog", "This server"),
	} {
		if got := named(cells[row]); !slices.Equal(got, want) {
			t.Errorf("docs/mcp-reference.md %q names %v, tasks.Families holds %v", row, got, want)
		}
	}
}

// TestRulesSayEachOnce (#706, section 4.5): the three rules every server's
// instructions state each say one thing, so "never approve" is said once.
func TestRulesSayEachOnce(t *testing.T) {
	text := strings.Join(Rules, " ")
	for _, said := range []string{`never (publish or )?approve`, `never publish`, `Unknown is never positive`} {
		if n := len(regexp.MustCompile(said).FindAllString(text, -1)); n != 1 {
			t.Errorf("the rules say %q %d times, want once:\n%s", said, n, text)
		}
	}
}

// TestFamilyModesNameEveryServer: the families line names each family with
// the flag that serves it, a tool another server serves beside its family,
// and the servers of their own; a name no family lists is no tool.
func TestFamilyModesNameEveryServer(t *testing.T) {
	line := FamilyModes()
	for _, f := range Families {
		if !strings.Contains(line, f.Name+" (") {
			t.Errorf("FamilyModes names no family %q: %s", f.Name, line)
		}
	}
	for tool, mode := range toolModes {
		if _, ok := FamilyOf(tool); ok && !strings.Contains(line, tool+": pacto mcp "+mode) {
			t.Errorf("FamilyModes does not say %s is served by %s: %s", tool, mode, line)
		}
	}
	for _, o := range OwnServers {
		if !strings.Contains(line, "pacto mcp "+o.Mode+" serves "+o.Serves) {
			t.Errorf("FamilyModes names no own server %s", o.Mode)
		}
	}
	if IsTool("pacto_no_such_tool") || ModeOf("pacto_no_such_tool") != "" {
		t.Error("a name no family lists reads as a tool")
	}
	for _, f := range Families {
		if len(f.Tools) > 0 && !IsTool(f.Tools[0]) {
			t.Errorf("%s of %s is no tool", f.Tools[0], f.Name)
		}
	}
}

// TestFirstRunSteps (#706 4.1, 5.2): Home's first-run state lists the steps
// of an empty or small fleet, each a registry row with a CLI command or a
// docs page, so CLI help, MCP and docs say the same words; and the four the
// spec names are there, in order.
func TestFirstRunSteps(t *testing.T) {
	var names []string
	for _, s := range FirstRunSteps() {
		names = append(names, s.Name)
		if s.CLI == "" && s.Docs == "" {
			t.Errorf("first-run step %q names neither a CLI command nor a docs page", s.Name)
		}
		if s.Page == "" && s.CLI == "" {
			t.Errorf("first-run step %q has no dashboard page and no command to show", s.Name)
		}
	}
	want := []string{"Create a service", "Add Pacto to CI", "Invite a teammate", "Set a spending budget"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Errorf("first-run steps %v, want %v", names, want)
	}
	// rule 5: past the first run, Home's one next action when nothing waits is exactly one row, with a page
	var next []string
	for _, s := range Tasks() {
		if s.Home == HomeNext {
			if s.Page == "" {
				t.Errorf("Home's next step %q has no dashboard page", s.Name)
			}
			next = append(next, s.Name)
		}
	}
	if len(next) != 1 {
		t.Errorf("Home's next steps %v, want exactly one", next)
	}
}
