package mcp

import (
	"context"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/internal/ci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// ciInitArgs are pacto_ci_init's arguments: pacto ci init's, without
// --force, since an agent never replaces a person's caller.
type ciInitArgs struct {
	Path     string `json:"path"`
	DryRun   bool   `json:"dry_run"`
	Platform string `json:"platform"`
}

// ciInitTool is the Add Pacto to CI task over MCP: the caller pacto ci init
// writes (ci.Init), written only when it changes the file.
func ciInitTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name:        "pacto_ci_init",
		Annotations: writes(false, true, false),
		Description: "Write the CI caller that runs pacto ci into the repository at path, as pacto ci init does: with a .github folder " +
			".github/workflows/pacto.yml, a plan job on pull requests and a publish job on the default branch, pinned to a published action; with .gitlab-ci.yml " +
			"the Pacto include entry, leaving every other byte as it was. It writes only when the file changes (written false otherwise), never replaces a GitHub " +
			"caller with other content and never commits: the person reviews and commits the file. dry_run answers the file without writing it. " +
			"The caller runs on every pull request the check pacto_impact answers here, and fails one that breaks a declared consumer.",
		InputSchema: inputSchema(map[string]property{
			"path":     {Type: "string", Description: "The repository folder (default '.')"},
			"dry_run":  {Type: "boolean", Description: "Answer the caller without writing it"},
			"platform": {Type: "string", Enum: []string{"github", "gitlab"}, Description: "The CI platform, when the repository has both a .github folder and .gitlab-ci.yml or neither"},
		}, nil),
	}
}

// ciInitHandler runs ci.Init for the CLI build version.
func ciInitHandler(b ci.Build) mcpsdk.ToolHandlerFor[ciInitArgs, any] {
	return func(_ context.Context, _ *mcpsdk.CallToolRequest, a ciInitArgs) (*mcpsdk.CallToolResult, any, error) {
		res, err := ci.Init(cmpPath(a.Path), ci.InitOptions{Platform: a.Platform, DryRun: a.DryRun}, b)
		if err != nil {
			return nil, nil, refusal.New(refusal.ArgumentInvalid, "path", err.Error())
		}
		r, err := jsonResult(res)
		return r, nil, err
	}
}

// cmpPath is path, or the working directory when empty.
func cmpPath(path string) string {
	if path == "" {
		return "."
	}
	return path
}
