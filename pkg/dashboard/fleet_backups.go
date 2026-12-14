package dashboard

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// registerBackupsOperation registers the Backups of one data box: the
// answer pacto_fleet_get gives with backups.
func (s *Server) registerBackupsOperation(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "fleet-backups", Method: http.MethodGet, Path: "/api/fleet/backups",
		Summary: "Backups of a data box", Tags: []string{"Fleet"},
		Description: "The Backups of one data box, a configuration of a service that claims PostgreSQL, a bucket or a volume, from the service's newest revision: " +
			"the backup policy attached to it (null for none), what its offering restores (x-pacto-restore), the backup runs that completed or failed in the namespace it runs in, " +
			"read as the caller, and the range a restore can return to. Runs Pacto cannot read are never listed: unread says why.",
	}, fleetGet(s, s.fleetBackups))
}

type fleetBackupsInput struct {
	Service       string `query:"service" required:"true" doc:"The service, by name or domain/name"`
	Configuration string `query:"configuration" required:"true" doc:"The configuration that claims the data offering"`
	Environment   string `query:"environment" doc:"The environment to read the runs in; empty is the one the service runs in"`
}

func (s *Server) fleetBackups(ctx context.Context, q *fleet.Query, in *fleetBackupsInput) (*fleet.BackupsView, error) {
	v, err := q.Backups(ctx, fleet.BackupsQuery{Service: in.Service, Configuration: in.Configuration, Environment: in.Environment}, s.backupReader, s.now())
	if err != nil {
		return nil, fleetLookupError(err)
	}
	return v, nil
}

// backupReader reads the backups of ns as the caller, through the delivery
// API's day-2 facts.
func (s *Server) backupReader(ctx context.Context, ns string) ([]fleet.BackupRun, int32, error) {
	if err := s.inScope(ns); err != nil {
		return nil, 0, err
	}
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, 0, err
	}
	r, ok := deliveryAs[Day2FactsReader](api)
	if !ok {
		return nil, 0, errors.New("this dashboard reads no backups")
	}
	return delivery.BackupReader(r.Day2Facts)(ctx, ns)
}
