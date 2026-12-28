package mcp

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// ExportProvider renders what Pacto installed and governs in the format a
// asks for, read with this process's own credentials.
type ExportProvider func(ctx context.Context, a ExportArgs) (any, error)

// ExportArgs mirror pacto_export's declared schema.
type ExportArgs struct {
	Format         string   `json:"format"`
	Context        []string `json:"context,omitempty"`
	Cluster        string   `json:"cluster,omitempty"`
	AllowPartial   bool     `json:"allow_partial,omitempty"`
	Name           string   `json:"name,omitempty"`
	Version        string   `json:"version,omitempty"`
	PactoNamespace []string `json:"pacto_namespace,omitempty"`
}

// maxExportAnswer caps the bytes of pacto_export's inline answer; a larger
// chart answers with its file list and the command that writes the files.
// ponytail: one cap for every client; a client-sized budget if one asks.
const maxExportAnswer = 256 << 10

func exportTool() *mcpsdk.Tool {
	return &mcpsdk.Tool{
		Name: "pacto_export",
		Description: "Render what Pacto installed and governs on the hub (this process's current kubeconfig context) and on each member context " +
			"as one umbrella Helm chart with one subchart per cluster, and return its files. Pacto lists objects only through its ownership labels " +
			"and strips what the cluster assigned; Secret values are never exported: each key becomes a required value the installer supplies " +
			"(secretValues). Read-only: it writes no file and pushes nothing; a person pushes and signs the chart with `pacto export helm --push`. " +
			"A namespace of Pacto's these credentials may not read refuses with ExportNeedsPerson; a cluster-scoped kind of Pacto's they may not list " +
			"refuses with ExportNeedsPerson and a cluster that cannot be read with ExportClusterUnreachable, each unless allow_partial, which lists " +
			"it in missing and in NOTES.txt. Members are the hub's approved clusters its operator's detection names, read automatically. The answer carries asOf, completeness and " +
			"the actor the hub says read it. A chart over 256 KiB answers with its file list (fileList, truncated) and the pacto export helm command " +
			"that writes the files.",
		Annotations: readOnly(true),
		InputSchema: inputSchema(map[string]property{
			"format":        {Type: "string", Description: "The export format: helm, the only one; any other refuses with ArgumentInvalid"},
			"context":       {Type: "array", Items: "string", Description: "Kubeconfig contexts of member clusters to export beside the hub"},
			"cluster":       {Type: "string", Description: "Export only the cluster of this name or context"},
			"allow_partial": {Type: "boolean", Description: "Render without the clusters that could not be read and the cluster-scoped kinds these credentials may not list, listed in missing and NOTES.txt"},
			"name":          {Type: "string", Description: "The umbrella chart's name (default pacto-installation)"},
			"version":       {Type: "string", Description: "The chart's version (default: the installation revision)"},
			"pacto_namespace": {Type: "array", Items: "string", Description: "Namespaces where Pacto's objects live, read one by one when these credentials " +
				"may not list a kind cluster-wide (the namespaces of the objects found are added)"},
		}, []string{"format"}),
	}
}

// exportHandler answers pacto_export from p, within maxExportAnswer.
func exportHandler(p ExportProvider) mcpsdk.ToolHandlerFor[ExportArgs, any] {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, a ExportArgs) (*mcpsdk.CallToolResult, any, error) {
		if a.Format != "helm" {
			return nil, nil, refusal.New(refusal.ArgumentInvalid, "format", fmt.Sprintf("unknown export format %q: pacto_export writes helm", a.Format))
		}
		v, err := p(ctx, a)
		if r, ok := refusal.As(err); ok && r.Code == refusal.ExportClusterUnreachable {
			// R17-29 (RC18): the step past a cluster no context reaches is runnable: the same export with allow_partial, as a
			// call and as the command that writes it, every argument kept (fixing the context is the person's other way)
			partial := a
			partial.AllowPartial = true
			raw, _ := json.Marshal(partial) //nolint:errchkjson // the decoded arguments always re-encode
			c := *r
			c.MCP, c.CLI = "pacto_export "+string(raw), exportCommand(partial)
			return nil, nil, &c
		}
		if err != nil {
			return nil, nil, err
		}
		b, err := json.Marshal(v)
		if err != nil || len(b) <= maxExportAnswer {
			r, err := jsonResult(v)
			return r, nil, err
		}
		var answer map[string]any
		if err := json.Unmarshal(b, &answer); err != nil {
			return nil, nil, err
		}
		files, _ := answer["files"].(map[string]any)
		delete(answer, "files")
		answer["fileList"] = slices.Sorted(maps.Keys(files))
		answer["truncated"] = true
		answer["command"] = exportCommand(a)
		answer["note"] = fmt.Sprintf("the chart is %s, over the %d this answer holds: run command to write its files", words.Count(len(b), "byte", "bytes"), maxExportAnswer)
		r, err := jsonResult(answer)
		return r, nil, err
	}
}

// exportCommand is the pacto export helm command that writes what a asks for.
func exportCommand(a ExportArgs) string {
	cmd := []string{"pacto", "export", "helm", "-o", cmp.Or(a.Name, "pacto-installation")}
	for _, c := range a.Context {
		cmd = append(cmd, "--context", c)
	}
	for _, n := range a.PactoNamespace {
		cmd = append(cmd, "--pacto-namespace", n)
	}
	for _, f := range [][2]string{{"--cluster", a.Cluster}, {"--name", a.Name}, {"--version", a.Version}} {
		if f[1] != "" {
			cmd = append(cmd, f[0], f[1])
		}
	}
	if a.AllowPartial {
		cmd = append(cmd, "--allow-partial")
	}
	return strings.Join(cmd, " ")
}
