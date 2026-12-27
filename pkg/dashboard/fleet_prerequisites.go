package dashboard

import (
	"context"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// registerPrerequisitesOperation registers the prerequisites of a published
// revision: the one rule the plan of a service change answers too
// (pkg/prereq), read by the service page, the approve dialog, the decision
// page and the builder's Review.
func (s *Server) registerPrerequisitesOperation(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "fleet-prerequisites", Method: http.MethodGet, Path: "/api/fleet/prerequisites",
		Summary: "Prerequisites of a published revision", Tags: []string{"Fleet"},
		Description: "What a published revision's blocks need that Pacto does not make: a DNS record (HostNeedsDnsRecord), the gateway a route goes through running " +
			"where the service runs (GatewayNotRunning), a gateway certificate that covers a route's address (GatewayCertMissing) and the workload change a " +
			"certificate on a block the app connects to needs (WorkloadNeedsTls). Each finding carries its words, its owning team, the request to send them " +
			"and a stable id. The plan of a service change (POST /api/block/plan, pacto_block_plan) answers the same rule as its prerequisites.",
	}, fleetGet(s, s.fleetPrerequisites))
}

type fleetPrerequisitesInput struct {
	Service      string   `query:"service" required:"true" doc:"The service, by name or domain/name"`
	Revision     string   `query:"revision" doc:"The revision's digest; empty is the service's newest"`
	Environments []string `query:"environments" doc:"Where the revision runs or will run, comma-separated; empty is every environment a target reports the service in"`
	Delivered    bool     `query:"delivered" doc:"The revision already runs there, so each finding says what fails now"`
}

// fleetPrerequisites answers in from the caller's view q, each gateway's
// Stages read as GET /api/delivery/environments lists them.
func (s *Server) fleetPrerequisites(ctx context.Context, q *fleet.Query, in *fleetPrerequisitesInput) (*fleet.PrerequisitesView, error) {
	pq := fleet.PrerequisitesQuery{Service: in.Service, Revision: in.Revision, Environments: in.Environments, Delivered: in.Delivered}
	if s.opts.Delivery != nil {
		pq.Stages = func(service string) []string {
			stages, err := s.factStages(ctx, service)
			if err != nil {
				return nil
			}
			out := []string{}
			for _, st := range stages {
				if st.Environment != "" && !slices.Contains(out, st.Environment) {
					out = append(out, st.Environment)
				}
			}
			return out
		}
	}
	v, err := q.Prerequisites(pq)
	if err != nil {
		return nil, fleetLookupError(err)
	}
	return v, nil
}
