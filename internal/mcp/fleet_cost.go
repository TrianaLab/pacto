package mcp

import (
	"context"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/pkg/fleet"
)

func fleetCostTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_fleet_cost",
		Description: "Report actual spend by service, owner, offering or environment over the cost sources' window, as OpenCost " +
			"read it through the pacto.trianalab.io labels, most expensive first. Every amount carries its ISO 4217 currency: " +
			"amounts in two currencies are listed apart, never added or converted. 'unattributed' is spend whose label names no " +
			"service, 'idle' is idle capacity and 'managed' is unknown without a cloud billing export, never zero. 'sources' names " +
			"every cost source with its status; 'completeness' is empty with no cost source and partial when one was not read, so a " +
			"missing figure is unknown. Page with cursor and page_size: pass nextCursor, with the same arguments, for the next page. Read-only.",
		InputSchema: inputSchema(withPageProps(map[string]property{
			"by":     {Type: "string", Description: "Group by (default service): " + strings.Join(fleet.CostDimensions, ", "), Enum: fleet.CostDimensions},
			"window": {Type: "string", Description: "The window the spend was read over (default 7d): " + strings.Join(fleet.CostWindows, ", "), Enum: fleet.CostWindows},
			"owner":  {Type: "array", Items: "string", Description: "Only the spend of services these teams own; spend that names no service is then left out"},
		}), nil),
	}
}

type fleetCostArgs struct {
	By     string   `json:"by"`
	Window string   `json:"window"`
	Owner  []string `json:"owner"`
	pageArgs
}

func fleetCostHandler(q *fleet.Query) mcpsdk.ToolHandlerFor[fleetCostArgs, any] {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, a fleetCostArgs) (*mcpsdk.CallToolResult, any, error) {
		pg, err := a.resolve(ctx, a, 0, 0)
		if err != nil {
			return nil, nil, err
		}
		res, err := q.Cost(fleet.CostQuery{By: a.By, Window: a.Window, Owners: a.Owner, Offset: pg.offset, Limit: pg.limit})
		if err != nil {
			return nil, nil, err
		}
		r, err := jsonResult(withNextCursor(res, pg, pg.offset+len(res.Items), res.Truncated))
		return r, nil, err
	}
}
