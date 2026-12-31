package mcp

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/tasks"
)

// useCase is one use case of the dashboard's catalog, with its CLI and
// MCP paths.
type useCase struct {
	ID   string   `yaml:"id"`
	Kind string   `yaml:"kind"`
	CLI  []string `yaml:"cli"`
	MCP  []string `yaml:"mcp"`
}

func readUseCases(t *testing.T) []useCase {
	t.Helper()
	raw, err := os.ReadFile("../../pkg/dashboard/frontend/e2e-functional/use-cases.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		UseCases []useCase `yaml:"usecases"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.UseCases
}

// TestEveryWriteGoalHasAnAgentPath (unified audit R4-38, RC19, property
// X3): every write use case names a CLI path and an MCP path, each MCP
// path a tool a server registers, and every task of the one task record
// that names a use case is in that use case's lists: its tool among the
// MCP paths and its command among the CLI paths. A capability a newcomer
// cannot reach from the CLI or an agent is missing.
func TestEveryWriteGoalHasAnAgentPath(t *testing.T) {
	// the tools every server serves, as the MCP reference lists them: a
	// publish, drafts or catalog server registers tools a composed one does not
	var docs string
	for _, f := range []string{"mcp-reference.md", "mcp-integration.md"} {
		b, _ := os.ReadFile("../../docs/" + f)
		docs += string(b)
	}
	ucs := readUseCases(t)
	byID := map[string]useCase{}
	for _, u := range ucs {
		byID[u.ID] = u
		if u.Kind == "write" && (len(u.CLI) == 0 || len(u.MCP) == 0) {
			t.Errorf("%s: a write goal with no CLI or no MCP path (cli %v, mcp %v)", u.ID, u.CLI, u.MCP)
		}
		for _, m := range u.MCP {
			if !strings.Contains(docs, "`"+m+"`") {
				t.Errorf("%s: mcp %s is no tool the MCP reference lists", u.ID, m)
			}
		}
	}
	for _, task := range tasks.Tasks() {
		for _, g := range task.Goals {
			u, ok := byID[g]
			if !ok {
				t.Errorf("task %q names %s, which is no use case", task.Name, g)
				continue
			}
			if !slices.Contains(u.MCP, task.Tool) {
				t.Errorf("task %q: %s's mcp %v lacks its tool %s", task.Name, g, u.MCP, task.Tool)
			}
			if !slices.ContainsFunc(u.CLI, func(c string) bool { return strings.HasPrefix(task.CLI, c+" ") }) {
				t.Errorf("task %q: %s's cli %v lacks its command %s", task.Name, g, u.CLI, task.CLI)
			}
		}
	}
}

// TestTaskExamplesNameRequiredArguments (R4-38, X3): every MCP example of
// the one task record names each argument its tool requires, and
// on_behalf_of on every tool that writes for a person (every MCP caller is
// an agent, so a write without it is refused), so the first call an agent
// copies from help, capabilities, the instructions or the skills is never
// refused for an argument the example left out.
func TestTaskExamplesNameRequiredArguments(t *testing.T) {
	tools := listTools(t, mustNew("test", Authoring{}, composedModes(t, true)))
	for _, task := range tasks.Tasks() {
		calls, _ := tasks.ParseCall(task.MCP) // TestTaskCallsParse answers for a call that does not parse
		for _, c := range calls {
			tl := tools[c.Tool]
			if tl == nil {
				t.Errorf("task %q calls %s, which no server registers", task.Name, c.Tool)
				continue
			}
			if c.Args == nil {
				continue // a tool named in prose, with no example call
			}
			var schema struct {
				Required   []string                   `json:"required"`
				Properties map[string]json.RawMessage `json:"properties"`
			}
			raw, _ := json.Marshal(tl.InputSchema)
			_ = json.Unmarshal(raw, &schema)
			need := slices.Clone(schema.Required)
			if _, ok := schema.Properties["on_behalf_of"]; ok && !tl.Annotations.ReadOnlyHint && c.Tool != "pacto_block_plan" {
				need = append(need, "on_behalf_of")
			}
			for _, arg := range need {
				if _, ok := c.Args[arg]; !ok {
					t.Errorf("task %q: %s example leaves out the required %s", task.Name, c.Tool, arg)
				}
			}
		}
	}
}

// TestTaskCallsParse (C6): every MCP example of the one task record parses
// in the one call grammar (tasks.ParseCall) and passes only arguments its
// tool's input schema declares, so a call an agent copies from help,
// capabilities or the instructions is never refused for its shape.
func TestTaskCallsParse(t *testing.T) {
	tools := toolRegistry(t)
	for _, task := range tasks.Tasks() {
		for _, b := range checkMCPNext(tools, task.MCP) {
			t.Errorf("task %q: MCP %q: %s", task.Name, task.MCP, b)
		}
	}
}

// TestTaskFlagsAreToolArguments (unified audit R8-33, RC19): one record per
// task and field. Every flag a delivery task's command or caveat names is
// its tool's argument with - for _, so --restore-configuration on the CLI is
// restore_configuration on MCP (it was --configuration); a task whose last
// plan edits a service is level 1, whatever it composes (Compose read level
// 2 over a service edit); and every tool a goal of the dashboard's catalog
// names is one a server registers, never a deprecated alias.
func TestTaskFlagsAreToolArguments(t *testing.T) {
	tools := listTools(t, mustNew("test", Authoring{}, composedModes(t, true)))
	flag := regexp.MustCompile(`--([a-z][a-z-]*)`)
	plan := regexp.MustCompile(`pacto block plan ([a-z-]+)/`)
	for _, task := range tasks.Tasks() {
		if p := plan.FindAllStringSubmatch(task.CLI, -1); len(p) > 0 && p[len(p)-1][1] == "service" && task.Level != 1 {
			t.Errorf("task %q plans a service edit but reads level %d", task.Name, task.Level)
		}
		if task.Mode != "--delivery" {
			continue
		}
		tl := tools[task.Tool]
		if tl == nil {
			t.Fatalf("task %q: no server registers %s", task.Name, task.Tool)
		}
		var schema struct {
			Properties map[string]json.RawMessage `json:"properties"`
		}
		raw, _ := json.Marshal(tl.InputSchema)
		_ = json.Unmarshal(raw, &schema)
		for _, m := range flag.FindAllStringSubmatch(task.CLI+" "+task.CaveatFor(false), -1) {
			if _, ok := schema.Properties[strings.ReplaceAll(m[1], "-", "_")]; !ok {
				t.Errorf("task %q: --%s is no argument of %s", task.Name, m[1], task.Tool)
			}
		}
	}
	checkDeprecatedAliases(t, tools)
}

// checkDeprecatedAliases: a deprecated alias, as the composed server describes it and as the MCP reference's alias
// table marks it, and no goal of the dashboard's catalog names one.
func checkDeprecatedAliases(t *testing.T, tools map[string]*mcpsdk.Tool) {
	t.Helper()
	ref, _ := os.ReadFile("../../docs/mcp-reference.md")
	deprecated := map[string]bool{}
	for _, m := range regexp.MustCompile("(?m)^\\| `(pacto_[a-z_]+)` \\|.*\\| Deprecated alias").FindAllStringSubmatch(string(ref), -1) {
		deprecated[m[1]] = true
	}
	for name, tl := range tools {
		if strings.HasPrefix(tl.Description, "Deprecated alias") && !deprecated[name] {
			t.Errorf("%s is a deprecated alias the MCP reference's alias table does not mark", name)
		}
	}
	if len(deprecated) == 0 {
		t.Fatal("the MCP reference marks no deprecated alias: the check reads nothing")
	}
	for _, u := range readUseCases(t) {
		for _, m := range u.MCP {
			if deprecated[m] {
				t.Errorf("%s: a goal names the deprecated alias %s, not the tool it stands for", u.ID, m)
			}
		}
	}
}

// agentPathless are the use cases of the dashboard's catalog with no CLI or
// MCP path, each with why: reading the dashboard itself.
var agentPathless = map[string]string{
	"UC-GLOSSARY": "the dashboard's glossary dialog; an agent reads pacto://agent-context",
	"UC-LIVE":     "the dashboard's own refresh; every CLI and MCP answer carries its asOf",
}

// TestEveryUseCaseHasBothAgentPaths (unified audit R12-36, RC19): every use
// case of the dashboard's catalog, of any kind, names a CLI path and an MCP
// path (or agentPathless says why it has none), each CLI path a command the
// CLI reference documents and each MCP path a tool the MCP reference lists,
// so help, capabilities and the catalog agree on how a goal is reached: the
// install use case had no agent path and evidence no MCP one.
func TestEveryUseCaseHasBothAgentPaths(t *testing.T) {
	cliRef, err := os.ReadFile("../../docs/cli-reference.md")
	if err != nil {
		t.Fatal(err)
	}
	var docs string
	for _, f := range []string{"mcp-reference.md", "mcp-integration.md"} {
		b, _ := os.ReadFile("../../docs/" + f)
		docs += string(b)
	}
	for _, u := range readUseCases(t) {
		if why, ok := agentPathless[u.ID]; ok {
			if len(u.CLI)+len(u.MCP) > 0 || why == "" {
				t.Errorf("%s is marked pathless but names paths (cli %v, mcp %v)", u.ID, u.CLI, u.MCP)
			}
			continue
		}
		if len(u.CLI) == 0 || len(u.MCP) == 0 {
			t.Errorf("%s: no CLI or no MCP path (cli %v, mcp %v)", u.ID, u.CLI, u.MCP)
		}
		for _, c := range u.CLI {
			if !regexp.MustCompile("(?m)^#+ `" + regexp.QuoteMeta(c) + "`$").Match(cliRef) {
				t.Errorf("%s: cli %q is no command the CLI reference documents", u.ID, c)
			}
		}
		for _, m := range u.MCP {
			if !strings.Contains(docs, "`"+m+"`") {
				t.Errorf("%s: mcp %s is no tool the MCP reference lists", u.ID, m)
			}
		}
	}
}
