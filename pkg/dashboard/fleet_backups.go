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
	// A restore is proposed on the service's Stage in the box's environment, whose namespace is often not the one the
	// box runs in (Stage prod/payments-webhooks, box in payments), so the records are read on both.
	if v.Namespace != "" && s.inScope(v.Namespace) == nil {
		if api, err := s.deliveryFor(ctx); err == nil {
			if stages, ops, _, err := s.lists(ctx, api, true); err == nil {
				confs := []string{in.Configuration}
				if v.Policy != nil { // Back up now runs the policy attached to the box (cold test 10 C9)
					confs = append(confs, v.Policy.Configuration)
				}
				v.Pending = pendingDataOps(opsOfBox(stages, ops, v.Service, v.Environment, v.Namespace), confs...)
			}
		}
	}
	return v, nil
}

// opsOfBox keeps the operations on service's Stages in env and those in
// namespace ns, where the box runs.
func opsOfBox(stages []delivery.StageObject, ops []delivery.OperationObject, service, env, ns string) []delivery.OperationObject {
	on := map[string]bool{}
	for _, st := range stages {
		if st.Spec.Service.Name == service && st.Spec.Environment == env {
			on[delivery.StageKey(st.Metadata, st.Metadata.Name)] = true
		}
	}
	return filter(ops, func(o delivery.OperationObject) bool {
		return o.Metadata.Namespace == ns || on[delivery.StageKey(o.Metadata, o.Spec.Stage)]
	})
}

// pendingDataOps is the restores and backups in ops of the box's
// configurations (the box and the backup policy attached to it, which Back
// up now names) that are not concluded, newest first. An operation that
// names no configuration is the namespace's one backed-up box, so it counts
// for any.
func pendingDataOps(ops []delivery.OperationObject, configurations ...string) []fleet.PendingOperation {
	var out []fleet.PendingOperation
	for _, o := range ops {
		t := strings.TrimPrefix(o.Spec.Type, "delivery.pacto.trianalab.io/")
		if o.Spec.Type != delivery.TypeRestore && o.Spec.Type != delivery.TypeBackup || o.Status.Phase == delivery.PhaseConcluded {
			continue
		}
		if r := o.Spec.Params.Restore; r != nil && r.Configuration != "" && !slices.Contains(configurations, r.Configuration) {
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
func (s *Server) backupReader(ctx context.Context, ns string) ([]fleet.BackupRun, []fleet.ContinuousLog, error) {
	if err := s.inScope(ns); err != nil {
		return nil, nil, err
	}
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return nil, nil, err
	}
	r, ok := deliveryAs[Day2FactsReader](api)
	if !ok {
		return nil, nil, errors.New("this dashboard reads no backups")
	}
	return delivery.BackupReader(r.Day2Facts)(ctx, ns)
}
