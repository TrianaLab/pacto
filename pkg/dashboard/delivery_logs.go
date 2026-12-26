package dashboard

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// LogsReader reads, as the caller, the newest lines each pod of a service
// writes in a namespace (the pods labelled app.kubernetes.io/name=service).
type LogsReader interface {
	Logs(ctx context.Context, namespace, service string, tail int) ([]delivery.PodLog, error)
}

type deliveryLogsInput struct {
	Namespace string `query:"namespace" required:"true" minLength:"1" maxLength:"63" doc:"The namespace the service runs in: a temporary environment's or an environment's, as its target reports it"`
	Service   string `query:"service" required:"true" minLength:"1" maxLength:"63" doc:"The service, the app.kubernetes.io/name label of its pods"`
	Tail      int    `query:"tail" minimum:"1" maximum:"1000" doc:"How many of each pod's newest lines to read, 100 when absent"`
}

type deliveryLogsOutput struct {
	Body struct {
		Namespace string            `json:"namespace" doc:"The namespace read"`
		Service   string            `json:"service" doc:"The service read"`
		Pods      []delivery.PodLog `json:"pods" doc:"Each pod of the service with its newest lines; none when no pod runs"`
		Why       string            `json:"why,omitempty" doc:"Why no pod could be read"`
	}
}

func (s *Server) registerDeliveryLogs(api huma.API, reg func(huma.Operation) huma.Operation) {
	huma.Register(api, reg(huma.Operation{OperationID: "delivery-logs", Method: http.MethodGet, Path: "/api/delivery/logs",
		Summary: "Read the newest log lines of a service",
		Description: "The newest lines each pod of a service writes in a namespace (the pods labelled app.kubernetes.io/name=<service>), read as the caller, " +
			"so a temporary environment or an environment is tried from the dashboard. Unread pods say why."}), s.deliveryLogs)
}

func (s *Server) deliveryLogs(ctx context.Context, in *deliveryLogsInput) (*deliveryLogsOutput, error) {
	if err := s.inScope(in.Namespace); err != nil {
		return nil, err
	}
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, err
	}
	out := &deliveryLogsOutput{}
	out.Body.Namespace, out.Body.Service, out.Body.Pods = in.Namespace, in.Service, []delivery.PodLog{}
	r, ok := deliveryAs[LogsReader](api)
	if !ok {
		out.Body.Why = "this dashboard reads no logs"
		return out, nil
	}
	tail := in.Tail
	if tail == 0 {
		tail = delivery.LogTail
	}
	pods, err := r.Logs(ctx, in.Namespace, in.Service, tail)
	if err != nil {
		out.Body.Why = refusal.Cause(ctx, err)
		return out, nil
	}
	out.Body.Pods = append(out.Body.Pods, pods...)
	return out, nil
}
