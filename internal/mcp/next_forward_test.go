package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestNoRefusalSendsTheCallerBack (unified audit R4-37, RC18, property X2):
// for every refusal code of the catalog, a refusal whose MCP next step is
// the refused call itself, returned as an error or as a result, is answered
// with a next step that is not that call: the call without the argument the
// refusal names, or the catalog's step.
func TestNoRefusalSendsTheCallerBack(t *testing.T) {
	str := map[string]any{"type": "string"}
	tool := &mcpsdk.Tool{Name: "pacto_block_plan", InputSchema: map[string]any{"type": "object",
		"properties": map[string]any{"kind": str, "name": str, "registry": str}}}
	args := map[string]any{"kind": "environment", "name": "pr-1", "registry": "reg.io/acme"}
	raw, _ := json.Marshal(args)
	same := "pacto_block_plan " + string(raw)
	for _, e := range refusal.Catalog() {
		if e.Family == refusal.FamilyInfo {
			continue
		}
		for _, path := range []string{"registry", "environments[pr-1]"} {
			for _, asResult := range []bool{false, true} {
				h := func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
					r := refusal.New(e.Code, path, "m").WithMCP(same)
					if asResult {
						return refusalResult(r, nil), nil, nil
					}
					return nil, nil, r
				}
				req := &mcpsdk.CallToolRequest{Params: &mcpsdk.CallToolParamsRaw{Name: tool.Name, Arguments: raw}}
				res, _, _ := coded(tool, h)(t.Context(), req, args)
				r, _ := res.StructuredContent.(map[string]any)["refusal"].(*refusal.Refusal)
				if r == nil || sameAsRefused(r.MCP, tool.Name, args) {
					t.Errorf("%s at %s (result %v): next is the refused call: %+v", e.Code, path, asResult, r)
				}
				if path == "registry" && r != nil && strings.Contains(r.MCP, `"registry"`) {
					t.Errorf("%s: the refused argument is kept: %s", e.Code, r.MCP)
				}
			}
		}
	}
}

// TestForwardKeepsARequiredArgument (C6): a refusal of a required
// argument's value whose next step is the refused call keeps the argument,
// at the person's placeholder, so the next step is never a call the tool's
// schema refuses for the argument it left out.
func TestForwardKeepsARequiredArgument(t *testing.T) {
	tool := &mcpsdk.Tool{Name: "pacto_export", InputSchema: map[string]any{"type": "object", "required": []any{"format"},
		"properties": map[string]any{"format": map[string]any{"type": "string"}, "context": map[string]any{"type": "string"}}}}
	args := map[string]any{"format": "kustomize", "context": "edge"}
	raw, _ := json.Marshal(args)
	for path, want := range map[string]string{"format": `"format":"` + refusal.AskPerson + `"`, "context": `pacto_export {"format":"kustomize"}`} {
		r := forward(refusal.New(refusal.ArgumentInvalid, path, "m").WithMCP("pacto_export "+string(raw)), tool, args)
		if !strings.Contains(r.MCP, want) {
			t.Errorf("%s: next %q, want it to hold %s", path, r.MCP, want)
		}
	}
}

// TestShapeRefusalNextRuns (R4-37, X2): an edit key the kind does not take
// is refused ArgumentInvalid with the closest key, and its next step, run
// as written, is not refused again: the next step renames the key, never
// repeats it with a placeholder.
func TestShapeRefusalNextRuns(t *testing.T) {
	s := blockServer(t, true, &echoPlanner{})
	r := structuredRefusal(t, blockCall(t, s, "pacto_block_plan", map[string]any{"kind": "service", "name": "foo", "edit": map[string]any{"summry": "x"}}))
	if r == nil || r.Code != refusal.ArgumentInvalid || r.Closest != "summary" || strings.Contains(r.MCP, "summry") || strings.Contains(r.CLI, "summry") ||
		!strings.HasPrefix(r.CLI, "pacto block plan service/foo") {
		t.Fatalf("%+v", r)
	}
	var next map[string]any
	if err := json.Unmarshal([]byte(strings.TrimPrefix(r.MCP, "pacto_block_plan ")), &next); err != nil {
		t.Fatalf("%s: %v", r.MCP, err)
	}
	if res := blockCall(t, s, "pacto_block_plan", next); res.IsError {
		t.Fatalf("the next step is refused again: %s", contentText(res))
	}
}

// TestEditImpactCountsServices (unified audit R4-37): an edit's impact
// counts consumer services, never revisions: two revisions of one service
// are one affected service.
func TestEditImpactCountsServices(t *testing.T) {
	got := editImpact(&impact.Result{Consumers: []impact.AffectedConsumer{{Service: "orders"}, {Service: "orders"}, {Service: "billing"}}})
	if got.Affected != 2 {
		t.Fatalf("affected %d, want 2 services", got.Affected)
	}
}
