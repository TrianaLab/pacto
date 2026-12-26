package mcp

import (
	"context"
	"slices"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// ToolGrant is what the caller ctx names may call and whether a grant
// narrows it at all (the agent-access grant the operator applied from OCI
// names it); an ungoverned caller keeps every tool the server serves.
type ToolGrant func(ctx context.Context) (grant block.AgentGrant, governed bool)

// grantedTools refuses a governed caller's call of a tool its grant does
// not list with ToolNotGranted, lists only the tools it does, and carries
// the environments the grant reaches to the delivery writes
// (block.WithAgentEnvironments).
func grantedTools(grant ToolGrant) mcpsdk.Middleware {
	return func(next mcpsdk.MethodHandler) mcpsdk.MethodHandler {
		return func(ctx context.Context, method string, req mcpsdk.Request) (mcpsdk.Result, error) {
			g, governed := grant(ctx)
			if !governed {
				return next(ctx, method, req)
			}
			tools := g.Tools
			ctx = block.WithAgentEnvironments(ctx, g.Environments)
			if call, ok := req.(*mcpsdk.CallToolRequest); ok && !slices.Contains(tools, call.Params.Name) {
				r := refusal.New(refusal.ToolNotGranted, call.Params.Name,
					"the agent-access grant that names "+CallerFrom(ctx)+" does not list "+call.Params.Name)
				return refusalResult(r, nil), nil
			}
			res, err := next(ctx, method, req)
			if list, ok := res.(*mcpsdk.ListToolsResult); ok && list != nil {
				granted := *list
				granted.Tools = nil
				for _, t := range list.Tools {
					if slices.Contains(tools, t.Name) {
						granted.Tools = append(granted.Tools, t)
					}
				}
				return &granted, err
			}
			return res, err
		}
	}
}
