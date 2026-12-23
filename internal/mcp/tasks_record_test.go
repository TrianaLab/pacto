package mcp

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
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
	for _, f := range []string{"mcp-reference.md", "mcp-integration.md", "mcp-delivery-tools.md", "fleet-tools.md"} {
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
	for _, task := range block.Tasks() {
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
	call := regexp.MustCompile(`(pacto_[a-z_]+) \{([^}]*)`)
	for _, task := range block.Tasks() {
		for _, m := range call.FindAllStringSubmatch(task.MCP, -1) {
			tl := tools[m[1]]
			if tl == nil {
				t.Errorf("task %q calls %s, which no server registers", task.Name, m[1])
				continue
			}
			var schema struct {
				Required   []string                   `json:"required"`
				Properties map[string]json.RawMessage `json:"properties"`
			}
			raw, _ := json.Marshal(tl.InputSchema)
			_ = json.Unmarshal(raw, &schema)
			need := slices.Clone(schema.Required)
			if _, ok := schema.Properties["on_behalf_of"]; ok && !tl.Annotations.ReadOnlyHint && m[1] != "pacto_block_plan" {
				need = append(need, "on_behalf_of")
			}
			for _, arg := range need {
				if !regexp.MustCompile(`\b` + arg + `\b`).MatchString(m[2]) {
					t.Errorf("task %q: %s example %q leaves out the required %s", task.Name, m[1], m[0], arg)
				}
			}
		}
	}
}
