/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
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
// in the signed provisioning reports, then opens it. A resource that reads
// Failed, or a provision of the revision a person or a gate refused,
// concludes the promote ProvisionFailed; one still not Ready at
// ProvisionDeadline concludes it ProvisionTimeout.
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
		failed, pending = delivery.ProvisionsSettled(plan, reports, why)
	case !handedOff:
		// With no provisioning reports wired the adapter's hand-off is all
		// the promoter can see of the resources.
		pending = "waiting for the provision of the revision to be handed to the provider adapter (" + noProvisioningReports + ")"
	}
	if failed == "" && refused != "" && (pending != "" || r.Cluster.Provisioned == nil) {
		// A refused provision makes nothing: what the revision still lacks
		// never comes. When what it updates serves already, the version
		// runs on it and verifies.
		failed = refused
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

// revisionProvisions reads the concluded provisions of revision among ops:
// whether one was handed to the adapter, and why one was refused ("" for
// none). A superseded one says neither.
func revisionProvisions(ops []dv1.Operation, revision string) (handedOff bool, refused string) {
	for _, o := range ops {
		if !consumerProvision(o) || o.Spec.Params.To != revision || o.Status.Phase != delivery.PhaseConcluded {
			continue
		}
		switch o.Status.Outcome {
		case delivery.Succeeded:
			handedOff = true
		case delivery.Superseded:
		default:
			refused = "the provision " + o.Name + " of the revision concluded " + string(o.Status.Outcome) + ": " + o.Status.Reason
		}
	}
	return handedOff, refused
}
