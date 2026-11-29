package mcp

import (
	"context"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// ExportProvider renders what Pacto installed and governs in the format a
// asks for, read with this process's own credentials.
type ExportProvider func(ctx context.Context, a ExportArgs) (any, error)

// ExportArgs mirror pacto_export's declared schema.
type ExportArgs struct {
	Format       string   `json:"format"`
	Context      []string `json:"context,omitempty"`
	Cluster      string   `json:"cluster,omitempty"`
	AllowPartial bool     `json:"allow_partial,omitempty"`
	Name         string   `json:"name,omitempty"`
	Version      string   `json:"version,omitempty"`
}

func exportTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_export",
		Description: "Render what Pacto installed and governs on the hub (this process's current kubeconfig context) and on each member context " +
			"as one umbrella Helm chart with one subchart per cluster, and return its files. Pacto lists objects only through its ownership labels " +
			"and strips what the cluster assigned; Secret values are never exported: each key becomes a required value the installer supplies " +
			"(secretValues). Read-only: it writes no file and pushes nothing; a person pushes and signs the chart with `pacto export helm --push`. " +
			"A cluster these credentials may not read in full refuses with ExportNeedsPerson; one that cannot be read refuses with " +
			"ExportClusterUnreachable unless allow_partial, which lists it in missing and in NOTES.txt. The answer carries asOf, completeness and " +
			"the actor the hub says read it.",
		Annotations: readOnly(true),
		InputSchema: inputSchema(map[string]property{
			"format":        {Type: "string", Description: "The export format", Enum: []string{"helm"}},
			"context":       {Type: "array", Items: "string", Description: "Kubeconfig contexts of member clusters to export beside the hub"},
			"cluster":       {Type: "string", Description: "Export only the cluster of this name or context"},
			"allow_partial": {Type: "boolean", Description: "Render without the clusters that could not be read, listed in missing and NOTES.txt"},
			"name":          {Type: "string", Description: "The umbrella chart's name (default pacto-installation)"},
			"version":       {Type: "string", Description: "The chart's version (default: the installation revision)"},
		}, []string{"format"}),
	}
}

// exportHandler answers pacto_export from p.
func exportHandler(p ExportProvider) mcpsdk.ToolHandlerFor[ExportArgs, any] {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, a ExportArgs) (*mcpsdk.CallToolResult, any, error) {
		v, err := p(ctx, a)
		if err != nil {
			return nil, nil, err
		}
		r, err := jsonResult(v)
		return r, nil, err
	}
}
