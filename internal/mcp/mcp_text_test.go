package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// mcpTextCommands are the CLI commands an MCP tool's text may still name,
// each a person's step an agent hands over or the CLI twin a description
// compares the tool with, never a step the agent runs (unified audit
// R13-36, RC19). A new one fails until it is a tool or justified here.
var mcpTextCommands = map[string]string{
	"pacto_block_get pacto block get":                "the lookup the CLI does the same way",
	"pacto_block_plan pacto block get":               "the CLI form beside pacto_block_get",
	"pacto_block_withdraw pacto block drafts":        "a person's withdraw of another's draft",
	"pacto_ci_init pacto ci":                         "the CLI twin that writes the same file, and the command the caller runs in CI",
	"pacto_check pacto validate":                     "the CLI the check matches",
	"pacto_edit pacto init":                          "the person's command that writes the field",
	"pacto_export pacto export":                      "the person's push and sign of the chart",
	"pacto_feedback pacto stats":                     "the person's read of the run record",
	"pacto_fleet_get pacto validate":                 "the CI check a provider schema fails",
	"pacto_impact pacto impact":                      "the CLI exit codes and flags the answer matches",
	"pacto_block_publish pacto block preview":        "a person's own preview, the CLI twin of preview",
	"pacto_delivery_status pacto publish":            "what published a version: the release, not a step",
	"pacto_delivery_history pacto publish":           "what published a version: the release, not a step",
	"pacto_delivery_operation_plan pacto publish":    "what published a version: the release, not a step",
	"pacto_delivery_operation_propose pacto publish": "what published a version: the release, not a step",
	"pacto_delivery_inbox pacto delivery":            "the person's confirm of a proposed rung",
	"pacto_delivery_operation_plan pacto ci":         "the CI scan that refreshes evidence, a pipeline's step",
	"pacto_fleet_clusters pacto cluster":             "a person's signed approval and group mapping",
}

// TestMCPTextNamesToolsNotCommands: no MCP tool's description or input
// schema tells an agent to run a CLI command where a tool does it (it said
// "start with pacto delivery status" and "run pacto lock"); pacto mcp, the
// server a person starts, and the justified mentions above are the rest.
func TestMCPTextNamesToolsNotCommands(t *testing.T) {
	cli := regexp.MustCompile(`\bpacto [a-z][a-z-]*( [a-z][a-z-]*)?`)
	for name, tl := range listTools(t, mustNew("test", Authoring{}, composedModes(t, true))) {
		schema, _ := json.Marshal(tl.InputSchema)
		for _, m := range cli.FindAllStringSubmatch(tl.Description+" "+string(schema), -1) {
			cmd := regexp.MustCompile(`^pacto [a-z][a-z-]*`).FindString(m[0])
			if cmd == "pacto mcp" {
				continue
			}
			if _, ok := mcpTextCommands[name+" "+cmd]; !ok && mcpTextCommands[name+" "+m[0]] == "" {
				t.Errorf("%s names the CLI command %q: name the tool, or justify it in mcpTextCommands", name, m[0])
			}
		}
	}
}

// downResolver is a registry that answers nothing; upResolver one that
// lists an empty index.
type downResolver struct{ up bool }

func (d downResolver) Resolve(context.Context, block.Ref) (block.Block, error) {
	return block.Block{}, errors.New("dial tcp: connection refused")
}

func (d downResolver) List(context.Context, block.ListQuery) (block.ListPage, error) {
	if d.up {
		return block.ListPage{}, nil
	}
	return block.ListPage{}, errors.New("dial tcp: connection refused")
}
func (d downResolver) Head(context.Context, string) (string, error) { return "", nil }
func (d downResolver) Previous(context.Context, block.Ref) (block.Ref, error) {
	return block.Ref{}, nil
}

// TestCapabilitiesProbeTheRegistry (unified audit R13-36, RC19): writes
// and the registry's completeness come from a live read of the registry:
// one that does not answer reports writes false, completeness partial and
// a summary that says it did not answer (never "pass a registry"); one
// that answers reports the block writes, complete.
func TestCapabilitiesProbeTheRegistry(t *testing.T) {
	for _, up := range []bool{false, true} {
		m := Modes{Transport: "stdio", Blocks: &BlockMode{Kernel: block.NewKernel(block.Options{Registry: downResolver{up: up}}), Writes: true, Registry: "r.example/acme"}}
		out, err := capabilities(t.Context(), nil, Authoring{}, m)
		if err != nil {
			t.Fatal(err)
		}
		reg := out.Installation.Registry.Completeness
		switch {
		case !up && (out.Writes || reg != fleet.InstallationPartial || !strings.Contains(out.WritesSummary, "did not answer") || strings.Contains(out.WritesSummary, "pass registry")):
			t.Errorf("an unreachable registry: writes %v, completeness %s, %q", out.Writes, reg, out.WritesSummary)
		case up && (!out.Writes || reg != fleet.InstallationComplete):
			t.Errorf("a registry that answers: writes %v, completeness %s", out.Writes, reg)
		}
	}
}
