package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// notACapability are the only operations that are no agent capability.
var notACapability = []string{"health", "metrics", "refresh", "fleet-snapshot", "session", "connect"}

// agentPath is one entry of testdata/agent-paths.yaml.
type agentPath struct {
	Tool           string `yaml:"tool"`
	PersonOnly     string `yaml:"person-only"`
	NotACapability string `yaml:"not-a-capability"`
}

// agentPaths is testdata/agent-paths.yaml, by operationId.
func agentPaths(t *testing.T) map[string]agentPath {
	t.Helper()
	raw, err := os.ReadFile("testdata/agent-paths.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]agentPath
	if err := contract.DecodeYAML(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// dashboardOperationIDs are the operationIds of the dashboard OpenAPI the
// SDK is generated from.
func dashboardOperationIDs(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("../../pkg/dashboard/frontend/src/lib/generated/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]struct {
			OperationID string `json:"operationId"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, ops := range doc.Paths {
		for _, op := range ops {
			if op.OperationID != "" {
				ids = append(ids, op.OperationID)
			}
		}
	}
	return ids
}

// TestEveryUIOperationHasAnAgentPath: every dashboard operation has one
// agent path: a tool or prompt the widest composition registers, a person-only
// catalog code, or one of the few operations that are no capability; an
// entry for an operation that is gone fails too.
func TestEveryUIOperationHasAnAgentPath(t *testing.T) {
	paths := agentPaths(t)
	tools := map[string]bool{}
	for name := range mcpNames(t) {
		if prompt, ok := strings.CutPrefix(name, "prompt "); ok {
			tools[prompt] = true
		} else if !strings.Contains(name, " ") {
			tool, _, _ := strings.Cut(name, ".")
			tools[tool] = true
		}
	}
	ids := dashboardOperationIDs(t)
	for _, id := range ids {
		if why := agentPathProblem(id, paths, tools); why != "" {
			t.Error(why)
		}
	}
	for id := range paths {
		if !slices.Contains(ids, id) {
			t.Errorf("%s is no dashboard operation: drop it from testdata/agent-paths.yaml", id)
		}
	}
}

// agentPathProblem is what is wrong with operation id's agent path, ""
// when nothing is.
func agentPathProblem(id string, paths map[string]agentPath, tools map[string]bool) string {
	p, ok := paths[id]
	set := 0
	for _, v := range []string{p.Tool, p.PersonOnly, p.NotACapability} {
		if v != "" {
			set++
		}
	}
	switch {
	case !ok:
		return fmt.Sprintf("%s has no agent path: add it to testdata/agent-paths.yaml (a tool, a person-only code or, for %v only, not-a-capability)", id, notACapability)
	case set != 1:
		return fmt.Sprintf("%s: name exactly one of tool, person-only and not-a-capability: %+v", id, p)
	case p.Tool != "" && !tools[p.Tool]:
		return fmt.Sprintf("%s: %s is no registered tool", id, p.Tool)
	case p.PersonOnly != "" && !personCode(p.PersonOnly):
		return fmt.Sprintf("%s: %s is no catalog code only a person clears", id, p.PersonOnly)
	case p.NotACapability != "" && !slices.Contains(notACapability, id):
		return fmt.Sprintf("%s is a capability: name its tool or its person-only code", id)
	}
	return ""
}

// personCode says code is a catalog code only a person clears.
func personCode(code string) bool {
	c, ok := refusal.Parse(code)
	if !ok {
		return false
	}
	return slices.ContainsFunc(refusal.Catalog(), func(e refusal.Entry) bool { return e.Code == c && e.Person })
}
