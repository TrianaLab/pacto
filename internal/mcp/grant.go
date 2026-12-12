package mcp

import (
	"context"
	"slices"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// ToolGrant is the tools the caller ctx names may call and whether a grant
// narrows them at all (the agent-access grant the operator applied from
// OCI names them); an ungoverned caller keeps every tool the server serves.
type ToolGrant func(ctx context.Context) (tools []string, governed bool)

// grantedTools refuses a governed caller's call of a tool its grant does
// not list with ToolNotGranted, and lists only the tools it does.
func grantedTools(grant ToolGrant) mcpsdk.Middleware {
	return func(next mcpsdk.MethodHandler) mcpsdk.MethodHandler {
		return func(ctx context.Context, method string, req mcpsdk.Request) (mcpsdk.Result, error) {
			tools, governed := grant(ctx)
			if !governed {
				return next(ctx, method, req)
			}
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
