package mcp

import (
	"context"
	"slices"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// PublishArgs are the publish tools' arguments: the contract directory, the
// revision to stamp and, for a contract with no publish section, how the one
// Pacto derives is shaped (the flags of the same name on pacto publish).
type PublishArgs struct {
	Path              string `json:"path"`
	Revision          string `json:"revision"`
	Image             string `json:"image"`
	Registry          string `json:"registry"`
	SignKey           string `json:"sign_key"`
	NoTransparencyLog bool   `json:"no_transparency_log"`
}

// PublishFunc runs `pacto publish` with a; plan decides and writes nothing.
// The command layer adapts app.Service.Publish to it.
type PublishFunc func(ctx context.Context, a PublishArgs, plan bool) (*publish.Result, error)

const publishInstructions = "pacto_publish_plan shows what publishing a contract's version would write (each artifact " +
	"absent, identical, adopt, conflict or unreadable) and which of Pacto's checks refuse it, such as a breaking change " +
	"published as a minor. pacto_publish publishes it the same way `pacto publish` does in CI: never over an existing " +
	"tag, signed, the deploy artifact last. Running it again changes nothing."

// publishArgs are the publish tools' arguments.
var publishArgs = []string{"path", "revision", "image", "registry", "sign_key", "no_transparency_log"}

// publishChecksAt is checks as an MCP caller reads them, by the rule every
// refusal follows (sameCall): a failed check at a flag of pacto publish the
// call left out is at the tool's argument, its next step the same call
// with that argument added.
func publishChecksAt(checks []publish.Check, args map[string]any) []publish.Check {
	out := slices.Clone(checks)
	for i, ch := range out {
		if arg := argOf(ch.Path); !ch.Passed && strings.HasPrefix(ch.Path, "--") && slices.Contains(publishArgs, arg) && args[arg] == nil {
			out[i].Path, out[i].Next = arg, callWith("pacto_publish_plan", args, arg, "")
		}
	}
	return out
}

// NewPublishServer builds a server with the authoring tools, the two publish
// tools and pacto_capabilities. It serves stdio only.
func NewPublishServer(version string, run PublishFunc, a Authoring) *mcpsdk.Server {
	m := Modes{Transport: "stdio", publish: true}
	server := newBareServer(version, mcpsdk.ServerOptions{})
	registerTools(server, a, editOptions(a, m))
	registerCapabilitiesTool(server, a, m)
	registerAgentContext(server, "")
	schema := inputSchema(map[string]property{
		"path":                {Type: "string", Description: "Contract directory (default: the server's working directory)"},
		"revision":            {Type: "string", Description: "Source revision to stamp (default: the git commit of path, whose checkout must have no uncommitted changes)"},
		"image":               {Type: "string", Description: "With no publish section: the image to deploy, pinned by digest (repo@sha256:...); Pacto builds, signs and copies none"},
		"registry":            {Type: "string", Description: "With no publish section: the registry to publish to (default: what the workload image names)"},
		"sign_key":            {Type: "string", Description: "With no publish section: sign with this cosign key file instead of keyless"},
		"no_transparency_log": {Type: "boolean", Description: "With sign_key: keep the signatures out of the transparency log"},
	}, nil)
	type args = PublishArgs
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_publish_plan",
		Annotations: readOnly(true),
		Description: "Plan publishing the contract's version: what is missing, what conflicts and which checks refuse it. Writes nothing.",
		InputSchema: schema,
	}, func(ctx context.Context, req *mcpsdk.CallToolRequest, a args) (*mcpsdk.CallToolResult, any, error) {
		res, err := run(ctx, a, true)
		if err != nil {
			return resultOrError(nil, err)
		}
		rs := res.Plan.Refusals()
		res.Plan.Checks = publishChecksAt(res.Plan.Checks, callArgs(req))
		// The plan with the notes pacto publish --plan prints (a Secret
		// left out, not reproducible, ...), so an agent sees them too. A
		// refused plan answers its first refusal, the plan beside it.
		plan := struct {
			publish.Plan
			Notes []string `json:"notes,omitempty"`
		}{res.Plan, res.Notes}
		if len(rs) > 0 {
			return refusedWith(rs[0], "plan", plan, plan)
		}
		return resultOrError(plan, nil)
	})
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_publish",
		Annotations: writes(false, true, true),
		Description: "Publish the contract's version: build, push by digest, sign, attach SBOMs and tag, the deploy " +
			"artifact last. Never overwrites a tag; a second call publishes nothing new. " +
			"Run pacto_impact first; the pacto_promote prompt follows.",
		InputSchema: schema,
	}, func(ctx context.Context, _ *mcpsdk.CallToolRequest, a args) (*mcpsdk.CallToolResult, any, error) {
		res, err := run(ctx, a, false)
		if err != nil && res != nil {
			r, ok := asRefusal(err)
			if !ok {
				r = failed("pacto_publish", refusal.Cause(ctx, err))
			}
			return refusedWith(r, "result", res, struct {
				Error  string          `json:"error"`
				Result *publish.Result `json:"result"`
			}{refusal.Cause(ctx, err), res})
		}
		return resultOrError(res, err)
	})
	server.AddReceivingMiddleware(sessionInstructions)
	return server
}
