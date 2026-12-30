/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"cmp"
	"context"
	"errors"
	"slices"

	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// isEnvironmentOperation selects the Stage-less environment operations.
func isEnvironmentOperation(obj client.Object) bool {
	o, ok := obj.(*dv1.Operation)
	return ok && o.Spec.Environment != ""
}

// environmentRecorder writes the record of every concluded environment
// operation on its environment's stream (delivery.EnvironmentStream), in
// seq order, and the provision intent of a succeeded one, the only thing
// the provider's adapter acts on; then it lets the operation go. It reads
// and writes no Stage.
type environmentRecorder struct{ *Recorder }

// Reconcile implements reconcile.Reconciler: it records what the
// environment of the operation req names still owes.
func (r *environmentRecorder) Reconcile(ctx context.Context, req reconcile.Request) (reconcile.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, passTimeout)
	defer cancel()
	op := &dv1.Operation{}
	if err := r.APIReader.Get(ctx, req.NamespacedName, op); err != nil || op.Spec.Environment == "" {
		return reconcile.Result{}, client.IgnoreNotFound(err)
	}
	list := &dv1.OperationList{}
	if err := r.APIReader.List(ctx, list, client.InNamespace(op.Namespace),
		client.MatchingLabels{delivery.EnvironmentOperationLabel: op.Spec.Environment}); err != nil {
		return reconcile.Result{}, err
	}
	owed := slices.DeleteFunc(list.Items, func(o dv1.Operation) bool {
		return o.Spec.Environment != op.Spec.Environment || o.Status.Phase != delivery.PhaseConcluded || o.Status.Seq < 1 ||
			o.Status.Record != nil && !controllerutil.ContainsFinalizer(&o, dv1.RecordFinalizer)
	})
	slices.SortFunc(owed, func(a, b dv1.Operation) int { return cmp.Compare(a.Status.Seq, b.Status.Seq) })
	if len(owed) == 0 {
		return reconcile.Result{}, nil
	}
	if err := r.recordAll(ctx, delivery.EnvironmentStream(r.ClusterID, op.Spec.Environment), owed); err != nil {
		ctrl.LoggerFrom(ctx).Info("not recording", "environment", op.Spec.Environment, "error", err.Error())
		return reconcile.Result{RequeueAfter: r.Poll}, nil
	}
	return reconcile.Result{}, nil
}

// recordAll records owed, in order, on stream as the registry holds it.
func (r *environmentRecorder) recordAll(ctx context.Context, stream string, owed []dv1.Operation) error {
	anchor, err := r.Store.anchor(ctx, stream)
	if err != nil {
		return err
	}
	recs, _, err := r.Store.list(ctx, anchor)
	if err != nil {
		return err
	}
	if msg := conflict(recs, ""); msg != "" {
		return errors.New(msg)
	}
	w := &writer{Recorder: r.Recorder, anchor: anchor, recs: recs}
	for i := range owed {
		if err := w.recordEnvironment(ctx, stream, &owed[i]); err != nil {
			return err
		}
	}
	return nil
}

// recordEnvironment writes or adopts the record of the concluded
// environment operation op at the head of stream, pushes the intent a
// succeeded one owes, and lets it go.
func (w *writer) recordEnvironment(ctx context.Context, stream string, op *dv1.Operation) error {
	obj := delivery.OperationObject{Metadata: delivery.ObjectMeta{Name: op.Name, Namespace: op.Namespace, UID: string(op.UID)}, Spec: op.Spec, Status: op.Status}
	rec := w.find(func(p delivery.RecordPredicate) bool {
		return p.Intent.UID == string(op.UID) && p.Time.Finished == op.Status.Times.Finished
	})
	if rec == nil {
		approvals, err := w.approvalSpecs(ctx, op)
		if err != nil {
			return err
		}
		h := w.head()
		l := locations{anchor: w.anchor}
		in := delivery.RecordInput{ClusterID: w.ClusterID, Operation: obj, Approvals: approvals, Trust: w.Trust, Subjects: l.subjects(),
			Chain: delivery.Chain{Stream: stream, Seq: h.Statement.Predicate.Chain.Seq + 1, Parent: h.ID}}
		st := delivery.NewOperationRecord(in)
		if check, msg := delivery.CheckRecord(in, st); check != "" {
			st = delivery.NewUnrecordable(in, check, msg)
		}
		if rec, err = w.sign(ctx, st, l, &in, w.serviceOwners(ctx, nil)); err != nil {
			return err
		}
	}
	if op.Status.Outcome == delivery.Succeeded {
		err := w.pushBuiltIntent(ctx, op, rec, func() (delivery.ProvisionIntent, error, error) {
			p, why := delivery.EnvironmentIntentOf(w.ClusterID, obj)
			return p, why, nil
		}, func(error) error { return nil })
		if err != nil {
			return err
		}
	}
	return w.release(ctx, op, rec)
}
