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
	v, err := q.Backups(ctx, fleet.BackupsQuery{Service: in.Service, Configuration: in.Configuration, Environment: in.Environment, StageNamespace: s.stageNamespace(ctx, in.Service, in.Environment)}, s.backupReader, s.now())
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
				mine := opsOfBox(stages, ops, v.Service, v.Environment, v.Namespace)
				v.Pending, v.Ended = pendingDataOps(mine, confs...), endedDataOps(mine, confs...)
			}
		}
	}
	return v, nil
}

// stageNamespace is the namespace of service's Stage in env, "" when env is
// empty, no delivery API answers or no Stage delivers it there (R5-17: a
// box a Stage delivers that no snapshot observed read as "runs in no
// namespace", so the backup Back up now took there never showed).
func (s *Server) stageNamespace(ctx context.Context, service, env string) string {
	if env == "" {
		return ""
	}
	api, err := s.deliveryFor(ctx)
	if err != nil {
		return ""
	}
	stages, _, _, err := s.lists(ctx, api, true)
	if err != nil {
		return ""
	}
	name := service[strings.LastIndex(service, "/")+1:]
	for _, st := range stages {
		if st.Spec.Service.Name == name && st.Spec.Environment == env && s.inScope(st.Metadata.Namespace) == nil {
			return st.Metadata.Namespace
		}
	}
	return ""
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
	return dataOps(ops, configurations, func(o delivery.OperationObject) bool { return o.Status.Phase != delivery.PhaseConcluded })
}

// maxEndedDataOps bounds the ended requests a data page lists.
const maxEndedDataOps = 5

// endedDataOps is the restores and backups of the box that concluded
// without succeeding (superseded, expired, withdrawn, refused, failed),
// newest first, at most maxEndedDataOps, each with how and why it ended
// (cold test 12 B3): a request never vanishes from its data page.
func endedDataOps(ops []delivery.OperationObject, configurations ...string) []fleet.PendingOperation {
	out := dataOps(ops, configurations, func(o delivery.OperationObject) bool {
		return o.Status.Phase == delivery.PhaseConcluded && o.Status.Outcome != delivery.Succeeded
	})
	return out[:min(len(out), maxEndedDataOps)]
}

// dataOps is the restores and backups in ops of the box's configurations
// that keep holds, newest first.
func dataOps(ops []delivery.OperationObject, configurations []string, keep func(delivery.OperationObject) bool) []fleet.PendingOperation {
	var out []fleet.PendingOperation
	for _, o := range ops {
		t := strings.TrimPrefix(o.Spec.Type, "delivery.pacto.trianalab.io/")
		if o.Spec.Type != delivery.TypeRestore && o.Spec.Type != delivery.TypeBackup || !keep(o) {
			continue
		}
		if r := o.Spec.Params.Restore; r != nil && r.Configuration != "" && !slices.Contains(configurations, r.Configuration) {
			continue
		}
		p := fleet.PendingOperation{Namespace: o.Metadata.Namespace, Name: o.Metadata.Name, Type: t, Phase: string(o.Status.Phase),
			Question: o.Status.Question, By: o.Spec.Actor.User, Created: o.Metadata.CreationTimestamp}
		if o.Status.Plan != nil {
			p.Owners = o.Status.Plan.Floor.Owners
		}
		if o.Status.Phase == delivery.PhaseConcluded {
			p.Question, p.Owners, p.Outcome, p.Reason, p.Finished = "", nil, string(o.Status.Outcome), cmp.Or(o.Status.Message, o.Status.Reason), o.Status.Times.Finished
		}
		out = append(out, p)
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
