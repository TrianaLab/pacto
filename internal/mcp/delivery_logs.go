package mcp

import (
	"context"
	"errors"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// logsReader is the delivery client's log read (cold test 13 C16): the
// dashboard's GET /api/delivery/logs reads the same.
type logsReader interface {
	Logs(ctx context.Context, namespace, service string, tail int) ([]delivery.PodLog, error)
}

type logsArgs struct {
	Namespace string `json:"namespace"`
	Service   string `json:"service"`
	Tail      int    `json:"tail"`
}

// registerDeliveryLogs adds pacto_delivery_logs, the newest lines each pod
// of a service writes, read as the caller.
func registerDeliveryLogs(server *mcpsdk.Server, api DeliveryAPI) {
	addTool(server, &mcpsdk.Tool{
		Name:        "pacto_delivery_logs",
		Annotations: readOnly(true),
		Description: "Read the newest lines each pod of a service writes in a namespace (the pods labelled app.kubernetes.io/name=<service>, " +
			"at most 10), read as you: try a temporary environment or an environment without kubectl. tail is how many lines per pod, 100 " +
			"when absent, at most 1000. A pod whose lines cannot be read says why. Read-only." + noApprove,
		InputSchema: inputSchema(map[string]property{
			"namespace": {Type: "string", Description: "The namespace the service runs in, as its target reports it (a temporary environment's or an environment's)"},
			"service":   {Type: "string", Description: "The service, the app.kubernetes.io/name label of its pods"},
			"tail":      {Type: "integer", Description: "How many of each pod's newest lines to read: 1 to 1000, 100 when absent"},
		}, []string{"namespace", "service"}),
	}, func(ctx context.Context, _ *mcpsdk.CallToolRequest, a logsArgs) (*mcpsdk.CallToolResult, any, error) {
		r, ok := api.(logsReader)
		if !ok {
			return nil, nil, errors.New("this server reads no logs")
		}
		tail := a.Tail
		if tail <= 0 {
			tail = delivery.LogTail
		}
		return resultOrError(r.Logs(ctx, a.Namespace, a.Service, min(tail, delivery.MaxLogTail)))
	})
}
