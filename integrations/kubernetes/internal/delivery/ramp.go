/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// ownedBy says which objects the private state of envs records as Pacto's:
// none when the installation ladder does not run. A state that cannot be
// read is an error, so a service-wide raise is never judged or applied on a
// guess. What Pacto owns is that UID list, never a label.
func ownedBy(ctx context.Context, envs *EnvironmentReconciler) (func(types.UID) bool, error) {
	if envs == nil || envs.Off {
		return func(types.UID) bool { return false }, nil
	}
	s, err := envs.store().readState(ctx)
	if err != nil {
		return nil, fmt.Errorf("which Stages Pacto created could not be read: %w", err)
	}
	return s.owns, nil
}

// maybeRaiseRamp raises the one service-wide raise of stage's service once
// it earned it (delivery.ProposeRamp): only on the service's first Stage,
// only when the private state owns every Stage of the service and only when
// no raise of the service is open. Its name hashes each Stage it lifts with
// its generation, so raising it again in the same state is a no-op. A raise
// a person rejected, or that expired, keeps its name, so it is not asked
// again until a person changes one of those Stages (a new generation).
// ponytail: an expired or recheck-rejected raise waits for a Stage edit too;
// add a retry window if people miss raises they meant to answer.
func (r *StageReconciler) maybeRaiseRamp(ctx context.Context, stage *dv1.Stage) error {
	if r.Environments == nil || r.Environments.Off || stage.Labels[delivery.ManagedLabel] != delivery.ManagedBy {
		return nil
	}
	list := &dv1.StageList{}
	if err := r.List(ctx, list); err != nil {
		return err
	}
	p, err := r.earnedRamp(ctx, stage, list.Items)
	if err != nil || p == nil {
		return err
	}
	ops, err := stageOps(ctx, r.Client, stage.Namespace, stage.Name)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(ops, func(o dv1.Operation) bool {
		return o.Spec.Type == delivery.TypeAutonomyRamp && o.Status.Phase != delivery.PhaseConcluded
	}) {
		return nil
	}
	spec := delivery.OperationSpec{
		Type: delivery.TypeAutonomyRamp, Stage: stage.Name, Facet: delivery.FacetRamp,
		Params: delivery.Params{Stages: p.Stages},
		Reason: delivery.RampQuestion(stage.Spec.Service.Name, *p),
		Actor:  delivery.Actor{User: r.Policy.ControllerUser},
	}
	return r.raiseNamed(ctx, stage, rampName(stage.Name, list.Items, p.Stages), spec)
}

// earnedRamp is the raise stage's service earned, nil when stage is not
// its anchor or the service has not earned one. The anchor is told by the
// ladder alone, so only it reads the private state, and only a raise the
// readiness alone holds back pulls the production contract.
func (r *StageReconciler) earnedRamp(ctx context.Context, stage *dv1.Stage, items []dv1.Stage) (*delivery.RampProposal, error) {
	stages := make([]delivery.StageObject, len(items))
	for i := range items {
		stages[i] = stageObject(&items[i])
	}
	svc, production, now := stage.Spec.Service, r.Environments.withProduction(ctx, r.Policy).ProductionEnvironments, r.Now()
	if a := delivery.ProposeRamp(svc, stages, nil, production, nil, now).Anchor; a.Name != stage.Name || a.Namespace != stage.Namespace {
		return nil, nil
	}
	owns, err := ownedBy(ctx, r.Environments)
	if err != nil {
		return nil, err
	}
	owned := func(s delivery.StageObject) bool { return owns(types.UID(s.Metadata.UID)) }
	p := delivery.ProposeRamp(svc, stages, owned, production, nil, now)
	prod := delivery.RampProductionStage(svc, stages, production)
	if len(p.Blockers) != 1 || p.Blockers[0].Kind != delivery.BlockerReadiness || prod == nil || prod.Status.Pointer == "" {
		return nil, nil
	}
	running := r.Cluster.describe(ctx, *prod, prod.Status.Pointer)
	if running.Bundle == nil {
		return nil, nil
	}
	if p = delivery.ProposeRamp(svc, stages, owned, production, running.Bundle.Contract, now); len(p.Blockers) > 0 {
		return nil, nil
	}
	return &p, nil
}

// rampName is <anchor>-ramp-<first 10 hex of the sha256 of each listed
// Stage as namespace/name@generation>. The stream seq stays out: every
// conclusion bumps the anchor's, and a declined raise must keep its name.
func rampName(anchor string, stages []dv1.Stage, listed []string) string {
	var b strings.Builder
	for _, key := range listed {
		for _, s := range stages {
			if s.Namespace+"/"+s.Name == key {
				fmt.Fprintf(&b, "%s@%d\n", key, s.Generation)
			}
		}
	}
	sum := sha256.Sum256([]byte(b.String()))
	return anchor + "-ramp-" + hex.EncodeToString(sum[:])[:10]
}

// concludeRamp lifts what the service-wide raise op lists and concludes it,
// naming the Stages it lifted. Like a level change it takes no lock: the
// recheck just judged it on the live Stages, and it lifts only what the
// private state owns.
func (r *OperationReconciler) concludeRamp(ctx context.Context, op *dv1.Operation, stage *dv1.Stage) (reconcile.Result, error) {
	owns, err := ownedBy(ctx, r.Environments)
	if err != nil {
		return reconcile.Result{}, err
	}
	lifted, err := applyRamp(ctx, r.Client, r.APIReader, owns, op)
	if err != nil {
		return reconcile.Result{}, err
	}
	return r.finish(ctx, op, stage, conclusion{outcome: delivery.Succeeded, verification: delivery.Unverified,
		reason: "AutonomyRaised: " + stage.Spec.Service.Name + " automatic on " + strings.Join(lifted, ", ") + "; production keeps approval"})
}

// applyRamp lifts approval.always on each Stage op lists that owned still
// reports as Pacto's, each with a resourceVersion precondition (a conflict
// reads it again and checks ownership again), and returns the Stages it
// lifted. A Stage that is gone or no longer Pacto's is left as is and
// logged. It reads through read, uncached, so a lagging cache never spends
// the retries.
func applyRamp(ctx context.Context, c client.Client, read client.Reader, owned func(types.UID) bool, op *dv1.Operation) ([]string, error) {
	var lifted []string
	for _, key := range op.Spec.Params.Stages {
		ns, name, _ := strings.Cut(key, "/")
		mine := false
		err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
			mine = false
			s := &dv1.Stage{}
			if err := read.Get(ctx, types.NamespacedName{Namespace: ns, Name: name}, s); err != nil {
				return client.IgnoreNotFound(err)
			}
			if mine = owned(s.UID); !mine || !s.Spec.Approval.Always {
				return nil
			}
			patch := fmt.Sprintf(`{"metadata":{"resourceVersion":%q},"spec":{"approval":{"always":false}}}`, s.ResourceVersion)
			return c.Patch(ctx, s, client.RawPatch(types.MergePatchType, []byte(patch)))
		})
		if err != nil {
			return nil, err
		}
		if !mine {
			ctrl.LoggerFrom(ctx).Info("autonomy ramp " + op.Name + ": " + key + " is no longer Pacto's; left as is")
			continue
		}
		lifted = append(lifted, key)
	}
	return lifted, nil
}
