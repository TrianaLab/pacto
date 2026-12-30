package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestDashboardMCPServesCatalogSchemas (cold test r18 R18-8: the code names pacto://refusals, the catalog served once): the dashboard's /mcp serves the same
// refusal schemas, pacto://refusals and structured argument refusals as
// pacto mcp over stdio.
func TestDashboardMCPServesCatalogSchemas(t *testing.T) {
	_, h := newDashMCP(t)
	var tools struct {
		Tools []struct {
			Name         string
			OutputSchema struct {
				Properties struct {
					Refusal struct {
						Properties struct {
							Code struct{ Description string } `json:"code"`
						} `json:"properties"`
					} `json:"refusal"`
				} `json:"properties"`
			} `json:"outputSchema"`
		}
	}
	rpcResult(t, h, "agent", listTools, &tools)
	expect(t, len(tools.Tools) > 0, "no tools")
	for _, tl := range tools.Tools {
		expect(t, strings.Contains(tl.OutputSchema.Properties.Refusal.Properties.Code.Description, "pacto://refusals"), "%s: names no catalog", tl.Name)
	}

	var read struct{ Contents []struct{ Text string } }
	rpcResult(t, h, "agent", `{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"pacto://refusals"}}`, &read)
	expect(t, len(read.Contents) == 1 && strings.Contains(read.Contents[0].Text, refusal.CatalogVersion), "pacto://refusals: %+v", read)

	var call struct {
		IsError           bool
		StructuredContent struct{ Refusal refusal.Refusal } `json:"structuredContent"`
	}
	rpcResult(t, h, "agent", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"pacto_fleet_map","arguments":{"traverse":true,"max_depth":"3"}}}`, &call)
	r := call.StructuredContent.Refusal
	expect(t, call.IsError && r.Code == refusal.ArgumentInvalid && r.Path == "pacto_fleet_map", "%+v", call)
	b, _ := json.Marshal(r)
	expect(t, strings.Contains(string(b), `"cli"`), "%s", b)
}
