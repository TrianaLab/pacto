/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// finish concludes op: one Stage compare-and-swap releases the lock (only if
// this operation holds it), assigns the stream seq and applies the freeze,
// auto-hold and digest memories; then the operation's status is written. A
// failed promote raises its one bound rollback first, so nothing can slip in
// between the failure and the rollback.
func (r *OperationReconciler) finish(ctx context.Context, op *dv1.Operation, stage *dv1.Stage, c conclusion) (reconcile.Result, error) {
	code, msg, _ := strings.Cut(c.reason, ": ")
	at := r.now()
	// A stale cached read can show an operation that already concluded as
	// still running: concluding it again would take a second seq. Decide on
	// the stored operation only.
	fresh := &dv1.Operation{}
	if err := r.APIReader.Get(ctx, client.ObjectKeyFromObject(op), fresh); err != nil {
		return reconcile.Result{}, err
	}
	if fresh.ResourceVersion != op.ResourceVersion {
		return reconcile.Result{RequeueAfter: immediately}, nil
	}
	if stage != nil {
		squat, err := r.raiseOnFailure(ctx, op, stage, c, code+": "+msg)
		if err != nil {
			return reconcile.Result{}, err
		}
		if err := r.casStage(ctx, stage, func(s *dv1.Stage) error {
			c = concludeOn(s, op, c, squat, at)
			return nil
		}); err != nil {
			return reconcile.Result{}, err
		}
		code, msg, _ = strings.Cut(c.reason, ": ")
	} else if op.Spec.Environment != "" {
		seq, err := r.environmentSeq(ctx, op)
		if err != nil {
			return reconcile.Result{}, err
		}
		op.Status.Seq = seq
	}
	op.Status.Phase, op.Status.Outcome, op.Status.Verification = delivery.PhaseConcluded, c.outcome, c.verification
	op.Status.Reason, op.Status.Message, op.Status.Question = code, msg, ""
	op.Status.Times.Finished = ts(at)
	if err := r.writeConcluded(ctx, op); err != nil {
		return reconcile.Result{}, err
	}
	countConcluded(op)
	if r.Stats != nil {
		r.Stats(op)
	}
	event(r.Events, op, c.outcome != delivery.Succeeded && c.outcome != delivery.Cancelled, string(c.outcome), c.reason)
	r.heldChecks.Delete(op.UID)
	return reconcile.Result{RequeueAfter: immediately}, nil
}

// concludeOn concludes op on the fresh Stage s and returns the conclusion
// it took: it releases op's lock, assigns the stream seq and applies the
// freeze, auto-hold and digest memories. An operation that took its seq
// already keeps the conclusion it had; one a rollback or override took over
// concludes Preempted; a level change the Stage no longer allows is refused.
func concludeOn(s *dv1.Stage, op *dv1.Operation, c conclusion, squat string, at time.Time) conclusion {
	// Decided on the fresh Stage: a verdict reached on a cached one
	// never concludes an operation whose lock was taken meanwhile.
	taken := op.Status.Applied && preempted(op, s)
	if s.Status.Locks[op.Spec.Facet] == string(op.UID) {
		delete(s.Status.Locks, op.Spec.Facet)
	}
	// ponytail: a re-conclusion snapshots the policy again, so a Stage
	// edit inside the seconds between a failed write and its retry
	// lands in the record; store the spec in Concluded if that matters.
	spec := s.Spec
	op.Status.Policy, op.Status.StageUID = &spec, string(s.UID)
	if done := concludedOn(s.Status, op.UID); done != nil {
		// This operation took its seq and its status write failed.
		op.Status.Seq, c = done.Seq, conclusion{outcome: done.Outcome, verification: done.Verification, reason: done.Reason}
		return c
	}
	if taken && !c.preempted {
		c = preemptedBy
	}
	if op.Spec.Type == delivery.TypeAutonomy && c.outcome == delivery.Succeeded {
		if why := delivery.LevelRefusal(op.Spec, s.Spec, s.Status); why != "" {
			c = conclusion{outcome: delivery.Rejected, reason: why}
		}
	}
	before := s.Status.Pointer
	s.Status.Stream.Seq++
	op.Status.Seq = s.Status.Stream.Seq
	done := delivery.Concluded{UID: string(op.UID), Seq: op.Status.Seq, Outcome: c.outcome, Verification: c.verification, Reason: c.reason,
		Type: op.Spec.Type, Person: len(op.Status.Approvals) > 0 || op.Status.ActorClass == delivery.ClassHuman,
		ClearedBreaking: delivery.ClearedBreaking(op.Status.Plan)}
	if op.Status.ActorClass == delivery.ClassController {
		done.Cause = causeOp(op) // only the promoter's own cause excuses what follows
	}
	s.Status.Stream.Concluded = append(s.Status.Stream.Concluded, done)
	s.Status.Stream.Concluded = s.Status.Stream.Concluded[max(0, len(s.Status.Stream.Concluded)-delivery.MaxConcluded):]
	delivery.ApplyEffects(&s.Status, op.Name, string(op.UID), op.Spec, op.Status,
		delivery.Conclusion{Outcome: c.outcome, Verification: c.verification, Reason: c.reason, Freeze: c.freeze, At: at})
	if op.Spec.Type == delivery.TypeAutonomy {
		// Leaving observe adopts the pointer; the record shows it.
		op.Status.Pointer = delivery.PointerChange{}
		if s.Status.Pointer != before {
			op.Status.Pointer = delivery.PointerChange{Before: before, After: s.Status.Pointer}
		}
	}
	if squat != "" {
		s.Status.Frozen, s.Status.FrozenReason = true, op.Name+": "+squat
	}
	return c
}

// raiseOnFailure raises what a failed promote owes before it concludes: its
// step-down and its one bound rollback. A non-empty squat says someone took
// the name of one, and the caller freezes the Stage. Anything else raises
// nothing.
func (r *OperationReconciler) raiseOnFailure(ctx context.Context, op *dv1.Operation, stage *dv1.Stage, c conclusion, why string) (string, error) {
	if c.outcome != delivery.Failed || op.Spec.Type != delivery.TypePromote {
		return "", nil
	}
	// Never on a stale decision: an operation the Stage already concluded,
	// maybe as a success, raises no rollback or step-down.
	cur := &dv1.Stage{}
	if err := r.APIReader.Get(ctx, client.ObjectKeyFromObject(stage), cur); err != nil {
		return "", err
	}
	// Nor when a rollback or override took the Stage while the gates ran:
	// the compare-and-swap concludes it Preempted.
	// ponytail: a lock taken between this read and that swap still gets the
	// rollback raised, which is then refused and freezes.
	open := concludedOn(cur.Status, op.UID) == nil
	live := open && !preempted(op, cur)
	squat := ""
	if live || open && c.preempted { // a preempting rollback already ran: only the step-down is owed
		var err error
		if squat, err = raiseStepDown(ctx, r.Client, r.Policy, op, cur, why, c.cause); err != nil {
			return "", err
		}
	}
	if !live || op.Status.Pointer.Before == "" || slices.Contains(cur.Status.FailedDigests, op.Status.Pointer.Before) {
		return squat, nil
	}
	rb, err := raiseRollback(ctx, r.Client, r.Policy, op, stage, why, c.cause)
	if err != nil {
		return "", err
	}
	if rb == "" {
		event(r.Events, stage, true, "RollbackRaised", op.Name+" failed ("+why+"), so it is rolled back to "+op.Status.Pointer.Before)
	}
	return strings.Join(slices.DeleteFunc([]string{squat, rb}, func(x string) bool { return x == "" }), "; "), nil
}

// concludedOn is the seq and conclusion the Stage gave uid, or nil.
func concludedOn(s delivery.StageStatus, uid types.UID) *delivery.Concluded {
	i := slices.IndexFunc(s.Stream.Concluded, func(c delivery.Concluded) bool { return c.UID == string(uid) })
	if i < 0 {
		return nil
	}
	return &s.Stream.Concluded[i]
}

// writeConcluded writes op's conclusion, retrying a conflict on a fresh read:
// the seq is already taken on the Stage, so running finish again would take
// another and leave a gap in the stream. Only this reconciler writes the
// status of an operation that has not concluded, so ours is the one to keep,
// except the recorder's own fields.
func (r *OperationReconciler) writeConcluded(ctx context.Context, op *dv1.Operation) error {
	status := op.Status
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		err := r.Status().Update(ctx, op)
		if !apierrors.IsConflict(err) {
			return err
		}
		if gerr := r.APIReader.Get(ctx, client.ObjectKeyFromObject(op), op); gerr != nil {
			return gerr
		}
		// status.record and status.intentRecord belong to the recorder (the
		// delivery-records policy refuses anyone else changing them): keep
		// what it wrote meanwhile, or the retry erases it, is refused and
		// the plan is lost with it.
		record, intent := op.Status.Record, op.Status.IntentRecord
		op.Status = status
		op.Status.Record, op.Status.IntentRecord = record, intent
		return err
	})
}

// raiseRollback creates the one rollback bound to a failed promote, citing
// the failed operation and, when a gate failed it, that verdict. Its name is
// derived from the failed operation, so raising it twice is a no-op: at most
// one automatic rollback per cause. A non-empty squat says someone else took
// that name, and the caller freezes the Stage.
func raiseRollback(ctx context.Context, c client.Client, policy delivery.ClassPolicy, failed *dv1.Operation, stage *dv1.Stage, why string, cause *delivery.Verdict) (squat string, _ error) {
	return raiseCaused(ctx, c, policy, failed, stage, causeRollback, cause, delivery.OperationSpec{
		Type: delivery.TypeRollback, Facet: delivery.FacetPointer,
		Params: delivery.Params{From: failed.Spec.Params.To, To: failed.Status.Pointer.Before, Undoes: string(failed.UID)},
		Reason: "automatic rollback: " + failed.Name + " failed (" + why + ")",
	})
}

// raiseFreeze creates the freeze a failed re-check raises when it cannot roll
// back. The Stage is already frozen; the freeze is how that failure reaches
// the records, naming the version the Stage stays on and the failed verdict,
// so a Stage in another cluster that follows these records never takes it.
// Its name is derived from the operation that shipped the version, so raising
// it twice is a no-op. A non-empty squat says someone else took that name.
func raiseFreeze(ctx context.Context, c client.Client, policy delivery.ClassPolicy, shipped *dv1.Operation, stage *dv1.Stage, why string, cause *delivery.Verdict) (squat string, _ error) {
	return raiseCaused(ctx, c, policy, shipped, stage, causeFreeze, cause, delivery.OperationSpec{
		Type: delivery.TypeFreeze, Facet: delivery.FacetFreeze,
		Params: delivery.Params{From: shipped.Spec.Params.To},
		Reason: shipped.Name + " failed after release (" + why + ")",
	})
}

// The suffixes of the operations raised for a cause.
const (
	causeRollback = "rollback"
	causeFreeze   = "freeze"
	causeStepDown = "stepdown"
)

// causedName is the name of the operation of kind (a cause suffix) raised
// for the operation cause, so raising it twice is a no-op.
func causedName(cause *dv1.Operation, kind string) string { return cause.Name + "-" + kind }

// raiseCaused raises spec on stage as the controller, for the operation
// cause (and the gate verdict, when one failed it), named causedName(cause,
// kind) and carrying cause's correlation id.
func raiseCaused(ctx context.Context, c client.Client, policy delivery.ClassPolicy, cause *dv1.Operation, stage *dv1.Stage,
	kind string, verdict *delivery.Verdict, spec delivery.OperationSpec) (squat string, _ error) {
	spec.Stage, spec.Actor, spec.CorrelationID = stage.Name, delivery.Actor{User: policy.ControllerUser}, cause.Spec.CorrelationID
	spec.Cause = &delivery.Cause{Operation: string(cause.UID), Verdict: verdict}
	return raiseOperation(ctx, c, stage, causedName(cause, kind), spec)
}

// createRaised creates an operation the promoter raises under a name derived
// from its cause, so raising it twice is a no-op. Anyone who may create
// operations can take that name first, so an operation found under it counts
// only if the promoter raised it for the same intent. Otherwise squat says
// why, and the caller freezes the Stage: a rollback, freeze or promote
// silently skipped would leave nobody deciding.
func createRaised(ctx context.Context, c client.Client, op *dv1.Operation) (squat string, _ error) {
	err := c.Create(ctx, op)
	if !apierrors.IsAlreadyExists(err) {
		return "", err
	}
	got := &dv1.Operation{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(op), got); err != nil {
		return "", err
	}
	if got.Spec.Actor.User == op.Spec.Actor.User && got.Spec.Type == op.Spec.Type &&
		paramsEqual(got.Spec.Params, op.Spec.Params, op.Spec.Type) && causeOp(got) == causeOp(op) {
		return "", nil
	}
	return "the name " + op.Name + " is taken by a " + got.Spec.Type + " " + got.Spec.Actor.User +
		" created, so the promoter cannot raise its " + op.Spec.Type + "; a person must decide", nil
}

// paramsEqual reports whether a raised operation's params say what the
// promoter would raise again. A trust operation is keyed by the identity it
// asks about, so only the publisher counts: the digest that brought it and
// the version running then may have moved on.
func paramsEqual(a, b delivery.Params, typ string) bool {
	// Stages compare by value: nil and empty name the same ramp.
	if !slices.Equal(a.Stages, b.Stages) {
		return false
	}
	a.Stages, b.Stages = nil, nil
	if a.Publisher == nil || b.Publisher == nil {
		return reflect.DeepEqual(a, b)
	}
	// The class is how the signer reads, not who it is: a policy that
	// classifies it anew names the same trust operation.
	pa, pb := *a.Publisher, *b.Publisher
	pa.Class, pa.ClassifiedBy, pb.Class, pb.ClassifiedBy = "", "", "", ""
	same := pa == pb
	if typ == delivery.TypeTrust {
		return same
	}
	a.Publisher, b.Publisher = nil, nil
	return same && reflect.DeepEqual(a, b)
}

func causeOp(o *dv1.Operation) string {
	if o.Spec.Cause == nil {
		return ""
	}
	return o.Spec.Cause.Operation
}

// releaseFinalizer lets a concluded, deleted operation go when no record is
// owed for it: records are off, or the operation never got a seq (no Stage,
// so no stream). Otherwise the recorder removes the finalizer once the record
// is in the registry.
func (r *OperationReconciler) releaseFinalizer(ctx context.Context, op *dv1.Operation) error {
	if op.DeletionTimestamp.IsZero() || (r.Records && op.Status.Seq > 0) || !controllerutil.RemoveFinalizer(op, dv1.RecordFinalizer) {
		return nil
	}
	return r.Update(ctx, op)
}

// expire deletes a recorded operation once RecordedTTL has passed since it
// concluded: its record holds what happened, and history reads the record.
// The operation the Stage runs is kept, because a rollback must cite it, and
// so is the Stage's last succeeded provision, because the next provision
// plans from what it handed off (lastProvisioned): without it every resource
// would read as a create and a dropped one would never be deleted.
func (r *OperationReconciler) expire(ctx context.Context, op *dv1.Operation) (reconcile.Result, error) {
	// ponytail: an environment operation is kept, since the next plan of
	// its environment reads what it handed off; prune them by environment
	// if one environment changes thousands of times.
	if r.RecordedTTL <= 0 || op.Status.Record == nil || !op.DeletionTimestamp.IsZero() || op.Spec.Environment != "" {
		return reconcile.Result{}, nil
	}
	finished, err := time.Parse(time.RFC3339, op.Status.Times.Finished)
	if err != nil {
		return reconcile.Result{}, nil
	}
	if wait := finished.Add(r.RecordedTTL).Sub(r.now()); wait > 0 {
		return reconcile.Result{RequeueAfter: wait}, nil
	}
	stage := &dv1.Stage{}
	switch err := r.Get(ctx, types.NamespacedName{Namespace: op.Namespace, Name: op.Spec.Stage}, stage); {
	case err == nil && stage.Status.LastOp == string(op.UID):
		return reconcile.Result{}, nil
	case err != nil && !apierrors.IsNotFound(err):
		return reconcile.Result{}, err
	case err == nil:
		if keep, err := r.lastProvision(ctx, op); err != nil || keep {
			return reconcile.Result{}, err
		}
	}
	return reconcile.Result{}, client.IgnoreNotFound(r.Delete(ctx, op))
}

// lastProvision reports whether op is its Stage's last succeeded provision,
// or its newest concluded provision other than superseded: a person's reject
// or a gate's refusal stands (raisedBefore) only while that operation is
// there to say so.
func (r *OperationReconciler) lastProvision(ctx context.Context, op *dv1.Operation) (bool, error) {
	if !consumerProvision(*op) || op.Status.Outcome == delivery.Superseded {
		return false, nil
	}
	ops, err := stageOps(ctx, r.Client, op.Namespace, op.Spec.Stage)
	if err != nil {
		return false, err
	}
	if last := lastSucceededProvision(ops); last != nil && last.UID == op.UID {
		return true, nil
	}
	return !slices.ContainsFunc(ops, func(o dv1.Operation) bool {
		return consumerProvision(o) && o.Status.Phase == delivery.PhaseConcluded &&
			o.Status.Outcome != delivery.Superseded && o.Status.Seq > op.Status.Seq
	}), nil
}
