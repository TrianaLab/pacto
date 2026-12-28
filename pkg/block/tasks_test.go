package block

import (
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// TestTaskIndexes (cold test 9, B7): both renderings name every task, the
// CLI one with its command and level, the MCP one with its call, and every
// level reads as a word.
func TestTaskIndexes(t *testing.T) {
	cli, mcp := TaskIndexCLI(), TaskIndexMCP()
	if !strings.HasPrefix(cli, TaskIndexIntro) {
		t.Errorf("the CLI index does not open with the intro:\n%s", cli)
	}
	for _, task := range Tasks() {
		if LevelName(task.Level) == "" {
			t.Errorf("%s: level %d reads as nothing", task.Name, task.Level)
		}
		if !strings.Contains(cli, task.Name+" ("+LevelName(task.Level)+"):\n    "+task.CLI) {
			t.Errorf("the CLI index lacks %q", task.Name)
		}
		if !strings.Contains(mcp, task.Name+": "+strings.Replace(task.MCP, findOffering, FindTheOffering, 1)) {
			t.Errorf("the MCP index lacks %q", task.Name)
		}
		if task.Tool == "" || task.CLI == "" || task.MCP == "" {
			t.Errorf("%s has no CLI, MCP or tool", task.Name)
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

// TestA: a kind reads with its article (unified audit U53).
func TestA(t *testing.T) {
	if A(KindOffering) != "an offering" || A(KindInterface) != "an interface" || A(KindAdapter) != "an adapter" || A(KindService) != "a service" {
		t.Fatal(A(KindOffering), A(KindService))
	}
}

// TestEveryLevelHasAnAgentPath (unified audit U21): every abstraction level
// and the platform plane has a task, and the paths a level needs are in the
// record: an offering's defaults and availability, an interface field with
// its default, the cloud accounts of level 5 linked to the producer's
// identity, and reading a platform document's schema first.
func TestEveryLevelHasAnAgentPath(t *testing.T) {
	byLevel := map[int]string{}
	for _, task := range Tasks() {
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
				t.Errorf("%s has no agent path naming %q:\n%s", LevelName(level), w, byLevel[level])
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
	for _, task := range Tasks() {
		levels[task.Level] = true
	}
	for level := range len(BuildLevels) + 1 {
		if !levels[level] {
			t.Errorf("no task at %s", LevelName(level))
		}
	}
	for _, goal := range []string{"Create a service", "Offer infrastructure", "Compose several offerings", "Define an interface", "Switch an offering's adapter",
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
	for _, p := range OfferingEditPaths {
		stem, _, _ := strings.Cut(p, ".<field>")
		stem, _, _ = strings.Cut(stem, ".<class>")
		if !strings.Contains(cli.String(), stem) || !strings.Contains(mcp.String(), stem) {
			t.Errorf("%s: no task recipe names it on the CLI and over MCP", p)
		}
	}
}

// TestBuildLevelsAreTheDashboards (unified audit R12-33, RC90): the level
// record the CLI help and the MCP index say is the dashboard's step down
// record (BUILD_LEVELS in its vocabulary), word for word, so "How is this
// made?" names the same next level on every surface.
func TestBuildLevelsAreTheDashboards(t *testing.T) {
	raw, err := os.ReadFile("../dashboard/frontend/src/app/kit/vocab.ts")
	if err != nil {
		t.Fatal(err)
	}
	body, ok := strings.CutPrefix(string(raw)[strings.Index(string(raw), "export const BUILD_LEVELS"):], "export const BUILD_LEVELS")
	if !ok {
		t.Fatal("vocab.ts holds no BUILD_LEVELS")
	}
	body, _, _ = strings.Cut(body, "];")
	rows := regexp.MustCompile(`\['([^']*)', '([^']*)'\]`).FindAllStringSubmatch(body, -1)
	if len(rows) != len(BuildLevels) {
		t.Fatalf("the dashboard says %d levels, the record %d", len(rows), len(BuildLevels))
	}
	for i, r := range rows {
		if (BuildLevel{r[1], r[2]}) != BuildLevels[i] {
			t.Errorf("level %d: the dashboard says %q %q, the record %+v", i+1, r[1], r[2], BuildLevels[i])
		}
	}
	for i := range BuildLevels[:len(BuildLevels)-1] {
		if !strings.Contains(TaskIndexIntro, fmt.Sprintf("level %d, the %s: %s", i+2, BuildLevels[i+1].Name, BuildLevels[i+1].Changes)) {
			t.Errorf("level %d does not say what the next level changes", i+1)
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
	for name, rule := range map[string]string{"index": TaskIndexMCP(), "RuleDeliver": RuleDeliver, "RulePreview": RulePreview, "RuleOfferings": RuleOfferings,
		"RuleTwoPeople": RuleTwoPeople, "RuleReads": RuleReads, "RulePreviewValues": RulePreviewValues, "RuleImpact": RuleImpact} {
		for _, m := range cli.FindAllString(rule, -1) {
			if m != "pacto mcp" {
				t.Errorf("%s, rendered over MCP, names the CLI command %q", name, m)
			}
		}
	}
}
