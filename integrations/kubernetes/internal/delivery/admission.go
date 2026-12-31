/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// admit validates the intent once. Everything checked here is a property of
// the request, so a refusal is final.
func (r *OperationReconciler) admit(ctx context.Context, op *dv1.Operation) (reconcile.Result, error) {
	if res, done, err := r.unguarded(ctx, op); done {
		return res, err
	}
	// A refusal is final, so admission never judges a cached Stage that may
	// lag a pointer move or a policy edit: it reads the Stage uncached, once.
	// An environment operation has no Stage, and the type's deadlines.
	var stage *dv1.Stage
	var deadlines delivery.Deadlines
	if op.Spec.Environment == "" {
		stage = &dv1.Stage{}
		if err := r.APIReader.Get(ctx, types.NamespacedName{Namespace: op.Namespace, Name: op.Spec.Stage}, stage); err != nil {
			return reconcile.Result{}, err
		}
		deadlines = stage.Spec.Deadlines
	}
	now := r.now()
	class, by := r.Policy.ClassifyBy(delivery.Identity{User: op.Spec.Actor.User, Groups: op.Spec.Actor.Groups})
	op.Status.ActorClass, op.Status.ActorClassifiedBy = class, by
	op.Status.Guarded = true // unguarded() just found every policy enforcing
	op.Status.Times.Admitted = ts(now)
	t, known := delivery.TypeByID(op.Spec.Type)
	approval, _ := t.Deadlines(deadlines)
	op.Status.Times.ApprovalDeadline = ts(now.Add(approval))
	reason, err := r.refusal(ctx, op, stage, t, known)
	if err != nil {
		return reconcile.Result{}, err
	}
	if reason != "" {
		return r.finish(ctx, op, stage, conclusion{outcome: delivery.Rejected, reason: reason})
	}
	op.Status.Phase = delivery.PhasePending
	if err := r.Status().Update(ctx, op); err != nil {
		return reconcile.Result{}, err
	}
	return reconcile.Result{RequeueAfter: immediately}, nil
}

// refusal returns why op is refused, or "". An error is a read that failed:
// the reconcile retries rather than judge on missing operations.
func (r *OperationReconciler) refusal(ctx context.Context, op *dv1.Operation, stage *dv1.Stage, t delivery.OperationType, known bool) (string, error) {
	s := op.Spec
	switch {
	case !known:
		return string(refusal.UnknownType) + ": " + s.Type + " is not an operation type", nil
	case s.Facet != t.Facet:
		return fmt.Sprintf(string(refusal.WrongFacet)+": %s changes the %s facet, not %s", s.Type, t.Facet, s.Facet), nil
	case !delivery.MayRaise(s.Type, op.Status.ActorClass, s.Witnessed):
		return fmt.Sprintf(string(refusal.NotPermitted)+": %s may not raise %s: ask a person to propose it", delivery.ClassPhrase(op.Status.ActorClass), s.Type), nil
	}
	if code, why := delivery.AdmitPrincipal(s, op.Status.ActorClass, r.Policy); code != "" {
		return string(code) + ": " + why.String(), nil
	}
	if s.Environment != "" {
		return environmentRefusal(op), nil
	}
	if s.RequestedBy != nil {
		return string(refusal.NotPermitted) + ": only the promoter names who requested an environment operation", nil
	}
	if s.IntentDigest != delivery.IntentDigest(s, stage.Spec) {
		return string(refusal.PlanStale) + ": the intent digest does not match this Stage's policy; plan again", nil
	}
	if reason, err := r.causeRefusal(ctx, op, stage); reason != "" || err != nil {
		return reason, err
	}
	if reason := delivery.AdmitDay2(s, stage.Namespace, r.now(), r.Policy.BreakGlassMinutes); reason != "" {
		return reason, nil
	}
	if reason := delivery.AdmitAcknowledge(s, stage.Spec); reason != "" {
		return reason, nil
	}
	if reason, err := r.unfreezeRefusal(ctx, op, stage); reason != "" || err != nil {
		return reason, err
	}
	return r.pointerRefusal(ctx, op, stage)
}

// pointerRefusal returns why op's pointer move is refused, or "": a freeze or
// a pointer operation must start from the version the Stage runs, and a
// rollback must undo an operation it cites. An error is a read that failed.
func (r *OperationReconciler) pointerRefusal(ctx context.Context, op *dv1.Operation, stage *dv1.Stage) (string, error) {
	s := op.Spec
	if s.Type == delivery.TypeFreeze && s.Params.From != stage.Status.Pointer {
		return fmt.Sprintf(string(refusal.PointerMoved)+": a freeze stays on %q but the Stage runs %q", s.Params.From, stage.Status.Pointer), nil
	}
	if s.Facet != delivery.FacetPointer {
		return "", nil
	}
	if _, err := delivery.ParseDigest(s.Params.To); err != nil {
		return string(refusal.InvalidDigest) + ": to must be an OCI manifest digest, not " + strconv.Quote(s.Params.To), nil
	}
	if _, err := delivery.ParseDigest(s.Params.From); s.Params.From != "" && err != nil {
		return string(refusal.InvalidDigest) + ": from must be an OCI manifest digest, not " + strconv.Quote(s.Params.From), nil
	}
	if s.Params.From != stage.Status.Pointer {
		return fmt.Sprintf(string(refusal.PointerMoved)+": from is %q but the Stage runs %q", s.Params.From, stage.Status.Pointer), nil
	}
	if s.Type != delivery.TypeRollback {
		return "", nil
	}
	cited, err := r.cited(ctx, op)
	if err != nil {
		return "", err
	}
	if code, why := delivery.AdmitRollback(s, stage.Status, cited, op.Status.ActorClass); code != "" {
		return string(code) + ": " + why.String(), nil
	}
	return "", nil
}

// causeRefusal re-runs a verdict an actor cites as its cause, against this
// Stage's own gates and the version the Stage runs now. An agent's word counts
// for nothing until it is checked: a re-run that comes back Unknown (an empty
// one included) or with another result is refused as a cause. The promoter's
// own operations cite verdicts it has just computed.
func (r *OperationReconciler) causeRefusal(ctx context.Context, op *dv1.Operation, stage *dv1.Stage) (string, error) {
	c := op.Spec.Cause
	if c == nil || c.Verdict == nil || op.Status.ActorClass == delivery.ClassController {
		return "", nil
	}
	// The cited window must fall in the time the running version has run. With
	// no applied time for it (its operation is gone, or Flux never confirmed it)
	// no window can be about it, so nothing is confirmed.
	now, from := r.now(), time.Time{}
	shipped, err := r.opByUID(ctx, op.Namespace, stage.Status.LastOp)
	if err != nil {
		return "", err
	}
	if shipped != nil {
		from = parseOr(shipped.Status.Times.Applied)
	}
	if from.IsZero() {
		return string(refusal.CauseUnconfirmed) + ": the running version has no applied time, so no cited " + c.Verdict.Gate + " window can be about it", nil
	}
	// The re-run is about the running version, so its contract version comes
	// from the operation that shipped it, never from op's own plan.
	base := inProduction(gateInput(shipped, stage, from, now), stage, r.Environments.withProduction(ctx, r.Policy))
	base.OperationUID = string(op.UID)
	if base.Subjects[0] != stage.Status.Pointer {
		base.Subjects, base.Version = []string{stage.Status.Pointer}, ""
	}
	v := delivery.Rerun(ctx, r.Gates, stage.Spec.Gates.Verify.Checks, base, *c.Verdict)
	if v.Result == delivery.Unknown || v.Result != c.Verdict.Result {
		return fmt.Sprintf(string(refusal.CauseUnconfirmed)+": the cited %s verdict says %s, re-running it now says %s: %s",
			c.Verdict.Gate, c.Verdict.Result, v.Result, v.Message), nil
	}
	v.Phase, v.Message = "pre", "the cited cause re-ran: "+v.Message
	op.Status.Verdicts = append(op.Status.Verdicts, v)
	return "", nil
}

// unfreezeRefusal says why a person may not unfreeze the Stage, or
// acknowledge an upstream stand-in on it, or "": a person does either only on
// a Stage of their own team's service, the team the contract running there
// declares, since both take effect at once and can let automation offer a
// version again. Break-glass may on any Stage. With no team declared, or none
// readable, any person may unfreeze, or nobody with RequireOwnerTeam. Nobody
// but break-glass may acknowledge then: the stand-in it waves through may be
// a failed version, and the type promises that only the service's team does.
// A person who passes the team rule also needs update rights on the Stage's
// workload (access), the default approver rule. An error is a review that
// failed: the reconcile retries rather than reject on it.
func (r *OperationReconciler) unfreezeRefusal(ctx context.Context, op *dv1.Operation, stage *dv1.Stage) (string, error) {
	if op.Spec.Type != delivery.TypeUnfreeze && op.Spec.Type != delivery.TypeAcknowledge || op.Status.ActorClass != delivery.ClassHuman {
		return "", nil
	}
	verb := "unfreeze it"
	if op.Spec.Type == delivery.TypeAcknowledge {
		verb = "acknowledge its upstream stand-ins"
	}
	var team []string
	running := delivery.Revision{Err: "nothing runs on it"}
	if stage.Status.Pointer != "" {
		running.Err = ""
		if a, err := r.Cluster.applier(ctx, stage.Namespace, stage.Spec.ApplyRef); err != nil {
			running.Err = err.Error()
		} else {
			running = delivery.ResolveRevision(ctx, r.Cluster.registryFor(a.src()), a.src().repo, stage.Status.Pointer)
		}
	}
	if running.Bundle != nil && running.Bundle.Contract != nil {
		if t := running.Bundle.Contract.Service.Owner.DisplayString(); t != "" {
			team = []string{t}
		}
	}
	if (len(team) > 0 || op.Spec.Type != delivery.TypeAcknowledge) && r.Policy.InTeams(op.Spec.Actor.Groups, team) {
		return r.updateRefusal(ctx, op, stage, verb)
	}
	if len(team) == 0 {
		return string(refusal.NoOwnerTeam) + ": the contract running on " + stage.Name + " declares no team or cannot be read (" + running.Err +
			"), and only an owner team may " + verb + "; break-glass can", nil
	}
	return string(refusal.NotYourTeam) + ": " + op.Spec.Actor.User + " is not in " + team[0] + ", the team of the service " + stage.Name +
		" runs, so they may not " + verb + "; that team or break-glass can", nil
}

// updateRefusal says why the person who raised op may not verb on the
// Stage for want of update rights on its workload, or "". A review that
// failed is an error, so a brief apiserver fault is retried, never final; an
// unverified answer the apiserver gave (a kind with no resource, an
// evaluation error) refuses.
func (r *OperationReconciler) updateRefusal(ctx context.Context, op *dv1.Operation, stage *dv1.Stage, verb string) (string, error) {
	a, err := r.access(ctx, delivery.Identity{User: op.Spec.Actor.User, Groups: op.Spec.Actor.Groups}, stage)
	switch {
	case err != nil:
		return "", err
	case a.Unverified != "":
		return string(refusal.ApproverUnverified) + ": Pacto could not ask whether " + op.Spec.Actor.User + " may " + a.Phrase() + " (" + a.Unverified +
			"), so they may not " + verb + "; someone who may, or break-glass, can", nil
	case !a.Allowed:
		return string(refusal.CannotUpdateWorkload) + ": " + op.Spec.Actor.User + " cannot " + a.Phrase() + ", so they may not " + verb + "; someone who may, or break-glass, can", nil
	}
	return "", nil
}

// cited finds the operation a rollback undoes, by uid, on the same Stage.
// A failed list is an error, never "not found": that would reject a valid
// rollback as unbound.
func (r *OperationReconciler) cited(ctx context.Context, op *dv1.Operation) (*delivery.CitedOp, error) {
	ops, err := stageOps(ctx, r.Client, op.Namespace, op.Spec.Stage)
	if err != nil {
		return nil, err
	}
	for _, o := range ops {
		if string(o.UID) == op.Spec.Params.Undoes {
			return &delivery.CitedOp{UID: string(o.UID), Type: o.Spec.Type, Applied: o.Status.Applied, Pointer: o.Status.Pointer}, nil
		}
	}
	return nil, nil
}

// stageOps lists the operations on a Stage.
func stageOps(ctx context.Context, c client.Reader, ns, stage string) ([]dv1.Operation, error) {
	list := &dv1.OperationList{}
	if err := c.List(ctx, list, client.InNamespace(ns)); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(list.Items, func(o dv1.Operation) bool { return o.Spec.Environment != "" || o.Spec.Stage != stage }), nil
}

// ReasonUnguarded holds an operation while an admission policy is missing.
const ReasonUnguarded = delivery.ReadyReasonUnguarded

// unguarded parks op while the admission policies in r.AdmissionPolicies do
// not guard (unguardedBy). A failed read is an error, so an unreadable policy
// never reads as installed.
func (r *OperationReconciler) unguarded(ctx context.Context, op *dv1.Operation) (reconcile.Result, bool, error) {
	why, err := unguardedBy(ctx, r.Client, r.AdmissionPolicies)
	if err != nil || why == "" {
		return reconcile.Result{}, err != nil, err
	}
	op.Status.Reason = ReasonUnguarded
	op.Status.Message = why + ", so who wrote an operation or approval cannot be trusted; waiting for it"
	res, err := r.save(ctx, op)
	return res, true, err
}
