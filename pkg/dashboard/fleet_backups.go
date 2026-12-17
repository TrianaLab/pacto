package dashboard

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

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
	// the restores and backups asked for and not done, from their operation records: the data page reads the record
	// To decide and the Audit log read (cold test 7, blocker 1); an unread list leaves the runs as they are
	if v.Namespace != "" && s.inScope(v.Namespace) == nil {
		if api, err := s.deliveryFor(ctx); err == nil {
			if ops, err := api.Operations(ctx, v.Namespace); err == nil {
				v.Pending = pendingDataOps(ops, in.Configuration)
			}
		}
	}
	return v, nil
}

// pendingDataOps is the restores and backups of configuration in ops that
// are not concluded, newest first. An operation that names no configuration
// is the namespace's one backed-up box, so it counts for any.
func pendingDataOps(ops []delivery.OperationObject, configuration string) []fleet.PendingOperation {
	var out []fleet.PendingOperation
	for _, o := range ops {
		t := strings.TrimPrefix(o.Spec.Type, "delivery.pacto.trianalab.io/")
		if o.Spec.Type != delivery.TypeRestore && o.Spec.Type != delivery.TypeBackup || o.Status.Phase == delivery.PhaseConcluded {
			continue
		}
		if r := o.Spec.Params.Restore; r != nil && r.Configuration != "" && r.Configuration != configuration {
			continue
		}
		out = append(out, fleet.PendingOperation{Namespace: o.Metadata.Namespace, Name: o.Metadata.Name, Type: t, Phase: string(o.Status.Phase),
			Question: o.Status.Question, By: o.Spec.Actor.User, Created: o.Metadata.CreationTimestamp})
	}
	slices.SortStableFunc(out, func(a, b fleet.PendingOperation) int { return cmp.Compare(b.Created, a.Created) })
	return out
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
