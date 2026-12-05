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

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// environmentStep carries a Stage-less environment operation one step:
// admit, plan and hold or hand off. It never reads or writes a Stage: it
// concludes once its plan is handed to the provider's adapter, so it never
// runs or verifies.
func (r *OperationReconciler) environmentStep(ctx context.Context, op *dv1.Operation) (reconcile.Result, error) {
	switch op.Status.Phase {
	case "":
		return r.admit(ctx, op)
	case delivery.PhasePending:
		return r.pending(ctx, op, nil)
	}
	return r.held(ctx, op, nil)
}

// environmentRefusal says why the environment operation op is refused at
// admission, or "": only a provision changes an environment, its intent
// digest binds no Stage policy, and only the promoter names who requested
// it.
func environmentRefusal(op *dv1.Operation) string {
	s := op.Spec
	switch {
	case s.Type != delivery.TypeProvision:
		return string(refusal.WrongFacet) + ": only a provision changes an environment, not " + s.Type
	case s.RequestedBy != nil && op.Status.ActorClass != delivery.ClassController:
		return string(refusal.NotPermitted) + ": only the promoter names who requested an environment operation"
	case s.IntentDigest != delivery.IntentDigest(s, delivery.StageSpec{}):
		return string(refusal.PlanStale) + ": the intent digest does not match the operation; plan the environment again"
	}
	return ""
}

// environmentResource is the virtual resource whose update a person needs
// on an environment's name to approve its operation: no CRD serves it.
const environmentResource = "environments"

// environmentAccess is the unasked access an approver of op needs.
func environmentAccess(op *dv1.Operation) delivery.WorkloadAccess {
	return delivery.WorkloadAccess{Resource: environmentResource, Name: op.Spec.Environment, Namespace: op.Namespace}
}

// reviewEnvironmentAccess asks whether id may update the environment op
// changes, in op's namespace: the approver rule of an environment
// operation, which has no workload.
func reviewEnvironmentAccess(ctx context.Context, c client.Client, now time.Time, id delivery.Identity, op *dv1.Operation) (delivery.WorkloadAccess, error) {
	return askUpdate(ctx, c, now, id, environmentAccess(op), dv1.GroupVersion.Group)
}

// handOffEnvironment concludes an approved or unattended environment
// operation once no older operation of its environment is open: as a
// provision does, it hands its plan to the provider's adapter through the
// recorder's intent and moves nothing itself.
func (r *OperationReconciler) handOffEnvironment(ctx context.Context, op *dv1.Operation, recheck bool) (reconcile.Result, error) {
	if res, done, err := r.gateOnly(ctx, op, nil, recheck); done {
		return res, err
	}
	ops, err := r.sameEnvironment(ctx, op)
	if err != nil {
		return reconcile.Result{}, err
	}
	for _, o := range ops {
		if o.Status.Phase != delivery.PhaseConcluded && (o.CreationTimestamp.Before(&op.CreationTimestamp) ||
			o.CreationTimestamp.Equal(&op.CreationTimestamp) && o.UID < op.UID) {
			op.Status.Reason, op.Status.Message = reasonWaiting, unconsume(op, recheck)+"waiting for operation "+o.Name+" of environment "+op.Spec.Environment
			return r.save(ctx, op)
		}
	}
	return r.finish(ctx, op, nil, conclusion{outcome: delivery.Succeeded, verification: delivery.Unverified,
		reason: "HandedOff: handed to the provider adapter; see Resources for environment " + op.Spec.Environment})
}

// sameEnvironment lists the other operations of op's environment: the
// environment's lock and stream are its label, never a Stage.
func (r *OperationReconciler) sameEnvironment(ctx context.Context, op *dv1.Operation) ([]dv1.Operation, error) {
	list := &dv1.OperationList{}
	if err := r.List(ctx, list, client.InNamespace(op.Namespace), client.MatchingLabels{delivery.EnvironmentOperationLabel: op.Spec.Environment}); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(list.Items, func(o dv1.Operation) bool { return o.UID == op.UID || o.Spec.Environment != op.Spec.Environment }), nil
}

// environmentSeq is the seq op takes on its environment's stream: one past
// the highest of its environment's operations.
// ponytail: read from a list, so two operations of one environment that
// conclude at once can take one seq; the recorder chains its records from
// the registry's head, so only their order is at stake.
func (r *OperationReconciler) environmentSeq(ctx context.Context, op *dv1.Operation) (int64, error) {
	ops, err := r.sameEnvironment(ctx, op)
	if err != nil {
		return 0, err
	}
	var seq int64
	for _, o := range ops {
		seq = max(seq, o.Status.Seq)
	}
	return seq + 1, nil
}

// planEnvironment plans the environment operation op from what the last
// environment pass read: its declarations, what its succeeded operations
// created and the installation's floor. It keeps on op the declaration it
// planned from (status.environment), which a succeeded operation hands
// off. Before a pass read the declarations it waits.
func (r *OperationReconciler) planEnvironment(ctx context.Context, op *dv1.Operation) (delivery.Plan, error) {
	accepted, read := r.Environments.lastDeclared()
	if !read {
		return delivery.Plan{Type: op.Spec.Type, Predicted: delivery.PredictWaits,
			Conflicts: []string{"the promoter has not read the environments declared on an offering yet: the installation ladder must run"}}, nil
	}
	ops, err := r.sameEnvironment(ctx, op)
	if err != nil {
		return delivery.Plan{}, err
	}
	in := r.Environments.environmentInput(ctx, op.Spec.Environment, accepted, ops)
	p := delivery.PlanFor(ctx, delivery.PlanInput{Spec: op.Spec, Class: op.Status.ActorClass, Environment: &in, Now: r.now()})
	op.Status.Environment = nil
	if p.Provision != nil {
		if a, ok := delivery.EnvironmentAppliedOf(in, *p.Provision); ok {
			op.Status.Environment = &a
		}
	}
	return p, nil
}
