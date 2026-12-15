/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"slices"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// verifyOrWait starts the verify of an applied op at now, or, for a promote
// whose revision creates or updates resources, the wait for them to read
// Ready (provisionsSettled): verify judges the version with them.
func verifyOrWait(op *dv1.Operation, stage *dv1.Stage, now time.Time) {
	if op.Spec.Type == delivery.TypePromote && op.Status.Plan != nil && delivery.WaitsOnProvisions(op.Status.Plan.Provision) {
		op.Status.Times.ProvisionDeadline = ts(now.Add(delivery.ProvisionWait))
		return
	}
	startVerify(op, stage, now)
}

// startVerify opens op's verify window at now.
func startVerify(op *dv1.Operation, stage *dv1.Stage, now time.Time) {
	op.Status.Times.ProvisionDeadline = ""
	op.Status.Times.VerifyStarted = ts(now)
	op.Status.Times.VerifyDeadline = ts(now.Add(delivery.VerifyWindow(stage.Spec)))
}

// provisionsSettled holds an applied promote's verify window until the
// resources its revision asks for (its plan's provision changes) read Ready
// in the signed provisioning reports, or until the revision's provision
// concluded refused (by a person or a gate: nothing more comes), then opens
// it. A revision the Stage raised no provision for, its planning having
// found no resource change (ProvisionNoneAnnotation on op), has nothing to wait
// for. A resource that reads Failed concludes the promote ProvisionFailed;
// one still not Ready at ProvisionDeadline concludes it ProvisionTimeout.
func (r *OperationReconciler) provisionsSettled(ctx context.Context, op *dv1.Operation, stage *dv1.Stage) (reconcile.Result, error) {
	plan := op.Status.Plan.Provision
	ops, err := stageOps(ctx, r.Client, op.Namespace, op.Spec.Stage)
	if err != nil {
		return reconcile.Result{}, err
	}
	handedOff, refused := revisionProvisions(ops, plan.Revision)
	var failed, pending string
	switch {
	case r.Cluster.Provisioned != nil:
		reports, why := r.Cluster.Provisioned(ctx)
		failed, pending = delivery.ProvisionsSettled(plan, stage.Spec.Service.Name, reports, why)
	case !handedOff:
		// With no provisioning reports wired the adapter's hand-off is all
		// the promoter can see of the resources.
		pending = "waiting for the provision of the revision to be handed to the provider adapter (" + noProvisioningReports + ")"
	}
	if failed == "" && (refused || raisedNone(ops, op, plan.Revision)) {
		// The revision's provision concluded refused, or none was raised:
		// nothing more comes, so the verify judges the version as it runs
		// (a person reads a refusal on the provision; the promote fails only
		// on a resource that reads Failed).
		pending = ""
	}
	switch {
	case failed != "":
		return r.finish(ctx, op, stage, conclusion{outcome: delivery.Failed, reason: "ProvisionFailed: " + failed})
	case pending != "" && r.passed(op.Status.Times.ProvisionDeadline):
		return r.finish(ctx, op, stage, conclusion{outcome: delivery.Errored,
			reason: "ProvisionTimeout: the resources the revision asks for did not read Ready within " + delivery.ProvisionWait.String() + "; " + pending})
	case pending != "":
		op.Status.Message = pending
		return r.save(ctx, op)
	}
	startVerify(op, stage, r.now())
	op.Status.Message = ""
	if err := r.Status().Update(ctx, op); err != nil {
		return reconcile.Result{}, err
	}
	return reconcile.Result{RequeueAfter: immediately}, nil
}

// raisedNone reports whether the Stage's provision planning found no
// resource change for revision (op names it, ProvisionNoneAnnotation) and no
// provision of it is open or concluded other than superseded: there is
// nothing the promote could wait for.
func raisedNone(ops []dv1.Operation, op *dv1.Operation, revision string) bool {
	return op.Annotations[ProvisionNoneAnnotation] == revision && !slices.ContainsFunc(ops, func(o dv1.Operation) bool {
		return consumerProvision(o) && o.Spec.Params.To == revision && o.Status.Outcome != delivery.Superseded
	})
}

// revisionProvisions reads the concluded provisions of revision among ops:
// whether one was handed to the adapter, and whether one was refused. A
// superseded one says neither.
func revisionProvisions(ops []dv1.Operation, revision string) (handedOff, refused bool) {
	for _, o := range ops {
		if !consumerProvision(o) || o.Spec.Params.To != revision || o.Status.Phase != delivery.PhaseConcluded {
			continue
		}
		switch o.Status.Outcome {
		case delivery.Succeeded:
			handedOff = true
		case delivery.Superseded:
		default:
			refused = true
		}
	}
	return handedOff, refused
}
