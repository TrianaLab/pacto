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
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	authnv1 "k8s.io/api/authentication/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// restartedAtAnnotation is the pod template annotation kubectl rollout
// restart sets; a new value rolls the workload out again.
const restartedAtAnnotation = "kubectl.kubernetes.io/restartedAt"

// BreakGlassTokenKey is the key of the break-glass Secret holding the token.
const BreakGlassTokenKey = "token"

// day2 runs an approved day-2 operation. None moves the pointer, the source
// or a provision, and none takes a facet lock: each concludes here. A retry
// with an idempotency key another operation already used does nothing.
func (r *OperationReconciler) day2(ctx context.Context, op *dv1.Operation, stage *dv1.Stage) (reconcile.Result, error) {
	if done, err := r.idempotent(ctx, op); err != nil || done != "" {
		if err != nil {
			return reconcile.Result{}, err
		}
		return r.finish(ctx, op, stage, conclusion{outcome: delivery.Succeeded, verification: delivery.Unverified,
			reason: "Idempotent: operation " + done + " already did this with key " + op.Spec.IdempotencyKey})
	}
	p := op.Spec.Params
	var c conclusion
	var err error
	switch op.Spec.Type {
	case delivery.TypePause:
		c = conclusion{outcome: delivery.Succeeded, reason: "Paused: delivery on " + stage.Name + " stops until a resume"}
	case delivery.TypeResume:
		c = conclusion{outcome: delivery.Succeeded, reason: "Resumed: delivery on " + stage.Name + " moves again"}
	case delivery.TypeRotateSecret:
		// ponytail: the recorder's intent carries claim and key to the
		// secrets-store adapter, as a provision's plan; no value is ever here.
		c = conclusion{outcome: delivery.Succeeded, reason: "HandedOff: the rotation of " + delivery.RotationOf(p, stage.Spec.Service.Name) +
			" is handed to the secrets-store offering's adapter; no value is recorded"}
	case delivery.TypeRestart:
		c, err = r.restart(ctx, op, stage)
	case delivery.TypeScaleOverride:
		c, err = r.scaleOverride(ctx, op, stage)
	case delivery.TypeBreakGlass:
		c, err = r.breakGlass(ctx, op)
	case delivery.TypeUnplannedChange:
		c = conclusion{outcome: delivery.Witnessed, reason: "Recorded: " + op.Spec.Reason}
	}
	if err != nil {
		return reconcile.Result{}, err
	}
	if c.outcome == delivery.Succeeded || c.outcome == delivery.Witnessed {
		c.verification = delivery.Unverified
	}
	return r.finish(ctx, op, stage, c)
}

// idempotent names the operation that already did what op asks under the
// same idempotency key, or "": the earliest one of the same type on the
// same Stage that is not refused, cancelled or expired.
func (r *OperationReconciler) idempotent(ctx context.Context, op *dv1.Operation) (string, error) {
	if op.Spec.IdempotencyKey == "" {
		return "", nil
	}
	ops, err := stageOps(ctx, r.APIReader, op.Namespace, op.Spec.Stage)
	if err != nil {
		return "", err
	}
	for _, o := range ops {
		if o.UID == op.UID || o.Spec.Type != op.Spec.Type || o.Spec.IdempotencyKey != op.Spec.IdempotencyKey {
			continue
		}
		earlier := o.CreationTimestamp.Before(&op.CreationTimestamp) ||
			o.CreationTimestamp.Equal(&op.CreationTimestamp) && o.Name < op.Name
		if o.Status.Outcome == delivery.Succeeded || o.Status.Phase != delivery.PhaseConcluded && earlier {
			return o.Name, nil
		}
	}
	return "", nil
}

// kindDeployment is the default workload kind of a Stage.
const kindDeployment = "Deployment"

// workloadGVK is the GroupVersionKind of a Stage's workload kind; ok is
// false for a kind a day-2 operation does not touch.
func workloadGVK(kind string) (schema.GroupVersionKind, bool) {
	switch kind {
	case kindDeployment, "StatefulSet", "DaemonSet":
		return schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: kind}, true
	}
	return schema.GroupVersionKind{}, false
}

// liveWorkload reads the Stage's workload uncached, or says why it cannot.
func (r *OperationReconciler) liveWorkload(ctx context.Context, stage *dv1.Stage) (*unstructured.Unstructured, string, error) {
	return readWorkload(ctx, r.APIReader, stage)
}

func readWorkload(ctx context.Context, reader client.Reader, stage *dv1.Stage) (*unstructured.Unstructured, string, error) {
	w := stage.Spec.WorkloadOf()
	gvk, ok := workloadGVK(w.Kind)
	if !ok {
		return nil, "NotPermitted: a " + w.Kind + " is not restarted or scaled by a day-2 operation", nil
	}
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvk)
	err := reader.Get(ctx, types.NamespacedName{Namespace: stage.Namespace, Name: w.Name}, u)
	if apierrors.IsNotFound(err) {
		return nil, "NotFound: " + w.Kind + " " + w.Name + " does not exist in " + stage.Namespace, nil
	}
	return u, "", err
}

// restart sets the pod template's restartedAt to the operation's creation
// time: the same operation always writes the same value.
func (r *OperationReconciler) restart(ctx context.Context, op *dv1.Operation, stage *dv1.Stage) (conclusion, error) {
	u, why, err := r.liveWorkload(ctx, stage)
	if err != nil || why != "" {
		return conclusion{outcome: delivery.Rejected, reason: why}, err
	}
	at := op.CreationTimestamp.UTC().Format(time.RFC3339)
	patch := fmt.Sprintf(`{"spec":{"template":{"metadata":{"annotations":{%q:%q}}}}}`, restartedAtAnnotation, at)
	if err := r.Patch(ctx, u, client.RawPatch(types.MergePatchType, []byte(patch))); err != nil {
		return writeRefused(err, "kubectl rollout restart "+strings.ToLower(u.GetKind())+"/"+u.GetName()+" -n "+u.GetNamespace())
	}
	return conclusion{outcome: delivery.Succeeded, reason: "Restarted: " + u.GetKind() + " " + u.GetName() + " rolls out again (restartedAt " + at + ")"}, nil
}

// scaleOverride sets the temporary replica count and records, on the Stage,
// what to revert to and when: the record outlives a restarted promoter. An
// applier that owns spec.replicas would revert it, so it is refused with the
// snippet that hands the field over.
func (r *OperationReconciler) scaleOverride(ctx context.Context, op *dv1.Operation, stage *dv1.Stage) (conclusion, error) {
	u, why, err := r.liveWorkload(ctx, stage)
	if err != nil || why != "" {
		return conclusion{outcome: delivery.Rejected, reason: why}, err
	}
	if m := replicasOwner(u); m != "" {
		return conclusion{outcome: delivery.Rejected, reason: "ApplierConflict: " + m + " owns spec.replicas of " + u.GetKind() + " " + u.GetName() +
			" and would revert the override. " + ignoreReplicasSnippet}, nil
	}
	what := u.GetKind() + " " + u.GetName()
	var previous *int32
	if v, found, _ := unstructured.NestedInt64(u.Object, "spec", "replicas"); found {
		n := int32(v)
		previous = &n
	}
	n := *op.Spec.Params.Replicas
	// The record goes first, so the revert always knows the count to go back
	// to: a write whose record failed would be retried reading the override
	// as the declared count and never revert. A refused or failed write
	// clears the record again.
	if err := r.casStage(ctx, stage, func(s *dv1.Stage) error {
		if o := s.Status.ScaleOverride; o != nil && o.Workload == what {
			previous = o.Previous // a second override, or a retry, reverts to the declared count
		}
		s.Status.ScaleOverride = &delivery.ScaleOverride{Operation: string(op.UID), Workload: what, Replicas: n,
			Previous: previous, ExpiresAt: op.Spec.Params.ExpiresAt}
		return nil
	}); err != nil {
		return conclusion{}, err
	}
	if err := r.Patch(ctx, u, client.RawPatch(types.MergePatchType, []byte(`{"spec":{"replicas":`+strconv.Itoa(int(n))+`}}`))); err != nil {
		if cerr := r.casStage(ctx, stage, func(s *dv1.Stage) error {
			if o := s.Status.ScaleOverride; o != nil && o.Operation == string(op.UID) {
				s.Status.ScaleOverride = nil
			}
			return nil
		}); cerr != nil {
			return conclusion{}, cerr
		}
		return writeRefused(err, fmt.Sprintf("kubectl scale %s/%s -n %s --replicas=%d", strings.ToLower(u.GetKind()), u.GetName(), u.GetNamespace(), n))
	}
	return conclusion{outcome: delivery.Succeeded, reason: fmt.Sprintf("Scaled: %s runs %s until %s, then reverts", what, words.Count(n, "replica", "replicas"), op.Spec.Params.ExpiresAt)}, nil
}

// writeRefused turns a Forbidden workload write into the refusal that
// says why and what a person runs instead: under profile govern Pacto
// writes no workload (the chart grants the patch only under platform).
func writeRefused(err error, command string) (conclusion, error) {
	if apierrors.IsForbidden(err) {
		return conclusion{outcome: delivery.Rejected, reason: "NotPermitted: the write scale does not let Pacto write workloads here " +
			"(profile govern); run " + command + ", or move the installation to profile platform"}, nil
	}
	return conclusion{}, err
}

// ignoreReplicasSnippet is how each applier hands spec.replicas over.
const ignoreReplicasSnippet = "Hand the field over first: Argo CD, ignoreDifferences: [{group: apps, kind: Deployment, jsonPointers: [/spec/replicas]}] " +
	"with syncOptions RespectIgnoreDifferences=true; Flux, drop spec.replicas from the manifest it applies. Then propose again."

// replicasOwner names the applier that owns spec.replicas and corrects
// drift on it, or "": a server-side applier (Flux's kustomize-controller and
// any other Apply manager) or Argo CD. Pacto's own merge patches, the
// autoscaler's scale writes and a one-off kubectl edit are Update entries
// nothing re-applies.
func replicasOwner(u metav1.Object) string {
	for _, f := range u.GetManagedFields() {
		if f.Subresource != "" || f.FieldsV1 == nil ||
			f.Operation != metav1.ManagedFieldsOperationApply && !strings.HasPrefix(f.Manager, "argocd") {
			continue
		}
		var fields map[string]map[string]any
		if json.Unmarshal(f.FieldsV1.GetRawBytes(), &fields) != nil {
			continue
		}
		if _, ok := fields["f:spec"]["f:replicas"]; ok {
			return f.Manager
		}
	}
	return ""
}

// RevertScaleOverride puts the Stage's workload back to the replica count
// a scale-override found once it expired, and clears the record. It
// returns how long until the override expires (zero when there is none or
// it was reverted), so the caller looks again then.
func RevertScaleOverride(ctx context.Context, c client.Client, reader client.Reader, stage *dv1.Stage, now time.Time) (time.Duration, error) {
	o := stage.Status.ScaleOverride
	if o == nil {
		return 0, nil
	}
	exp, err := time.Parse(time.RFC3339, o.ExpiresAt)
	if err == nil && now.Before(exp) {
		return exp.Sub(now), nil
	}
	kind, name, _ := strings.Cut(o.Workload, " ")
	if gvk, ok := workloadGVK(kind); ok && o.Previous != nil {
		u := &unstructured.Unstructured{}
		u.SetGroupVersionKind(gvk)
		u.SetNamespace(stage.Namespace)
		u.SetName(name)
		patch := `{"spec":{"replicas":` + strconv.Itoa(int(*o.Previous)) + `}}`
		if err := c.Patch(ctx, u, client.RawPatch(types.MergePatchType, []byte(patch))); err != nil && !apierrors.IsNotFound(err) {
			return 0, err
		}
	}
	fresh := &dv1.Stage{}
	if err := reader.Get(ctx, client.ObjectKeyFromObject(stage), fresh); err != nil {
		return 0, err
	}
	if fresh.Status.ScaleOverride == nil || fresh.Status.ScaleOverride.Operation != o.Operation {
		return 0, nil
	}
	fresh.Status.ScaleOverride = nil
	if err := c.Status().Update(ctx, fresh); err != nil {
		return 0, err
	}
	stage.Status = fresh.Status
	return 0, nil
}

// breakGlassSecret is the Secret a break-glass hands its token over in.
func breakGlassSecret(op *dv1.Operation) string { return op.Name + "-break-glass" }

// breakGlass asks the apiserver for a token of the chart's break-glass
// ServiceAccount for the role, valid for the window, and hands it over in a
// Secret the Operation owns. The token expires on its own: nothing the
// operator does, or fails to do, keeps it alive. The record names the Secret
// and the expiry, never the token.
// ponytail: whoever may get that Secret reads the token, and a retry after
// the hand-over asks for a token it drops; an exchange that returns it only
// to the requester replaces the Secret if that matters.
func (r *OperationReconciler) breakGlass(ctx context.Context, op *dv1.Operation) (conclusion, error) {
	p := op.Spec.Params
	name := breakGlassSecret(op)
	sa := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: op.Namespace, Name: delivery.BreakGlassServiceAccount(p.Role)}}
	secs := int64(p.Minutes) * 60
	tr := &authnv1.TokenRequest{Spec: authnv1.TokenRequestSpec{ExpirationSeconds: &secs}}
	if err := r.SubResource("token").Create(ctx, sa, tr); err != nil {
		if apierrors.IsNotFound(err) || apierrors.IsForbidden(err) {
			return conclusion{outcome: delivery.Errored, reason: "BreakGlassUnavailable: the chart did not create " + sa.Name + " in " + op.Namespace +
				" (delivery.breakGlass.namespaces): " + err.Error()}, nil
		}
		return conclusion{}, err
	}
	exp := tr.Status.ExpirationTimestamp.UTC().Format(time.RFC3339)
	yes := true
	s := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: op.Namespace, Name: name, Annotations: map[string]string{expiresAtAnnotation: exp},
			Labels:          map[string]string{delivery.ManagedLabel: delivery.ManagedBy},
			OwnerReferences: []metav1.OwnerReference{{APIVersion: dv1.GroupVersion.String(), Kind: "Operation", Name: op.Name, UID: op.UID, Controller: &yes}}},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{BreakGlassTokenKey: []byte(tr.Status.Token)},
	}
	err := r.Create(ctx, s)
	switch {
	case apierrors.IsAlreadyExists(err):
		// A retry after the hand-over: the token just asked for is dropped
		// and expires on its own; the one in the Secret stands.
		return breakGlassDone(op, name, "the expiry it was handed over with"), nil
	case err != nil:
		return conclusion{}, err
	}
	return breakGlassDone(op, name, exp), nil
}

// expiresAtAnnotation marks when a break-glass token stops working.
const expiresAtAnnotation = "delivery.pacto.trianalab.io/expires-at"

func breakGlassDone(op *dv1.Operation, secret, exp string) conclusion {
	p := op.Spec.Params
	return conclusion{outcome: delivery.Succeeded, reason: "Elevated: " + op.Spec.Actor.User + " may act as " + p.Role + " in " + op.Namespace +
		" until " + exp + "; the token is in Secret " + secret + " and expires on its own"}
}

// witnessWorkload reports a change without a plan: a hand edit of the Stage's
// workload (kubectl edit, scale, rollout restart) newer than the Stage and
// than the last one reported, that no workload operation on the Stage was
// created for within delivery.PlannedWindow. It raises a witnessed
// unplanned-change operation, whose record is the Audit log entry, and sets
// status.unplannedChange, the finding. It never blocks or undoes anything.
// ponytail: one uncached GET of the workload per Stage resync; a watch on
// workloads needs list/watch the chart does not grant.
func (r *StageReconciler) witnessWorkload(ctx context.Context, stage *dv1.Stage) error {
	u, why, err := readWorkload(ctx, r.APIReader, stage)
	if apierrors.IsForbidden(err) {
		// Unknown, never "no change": a narrowed grant would otherwise hide
		// every hand edit behind an empty unplannedChange.
		w := stage.Spec.WorkloadOf()
		event(r.Events, stage, true, "WorkloadUnreadable", "Pacto may not read "+w.Kind+" "+w.Name+", so a change without a plan to it is not seen")
		return nil
	}
	if why != "" {
		return nil
	}
	if err != nil {
		return err
	}
	// Whole seconds, as managedFields times are, and no finer time of
	// either write is readable: a hand edit in the Stage's creation second is
	// reported as possible, for a person (delivery.SameSecondUnknown), and
	// status.unplannedChange.reported keeps every manager reported in the
	// newest second, so a second hand write in it is reported too.
	prev := stage.Status.UnplannedChange
	writes := make([]delivery.FieldWrite, 0, len(u.GetManagedFields()))
	for _, f := range u.GetManagedFields() {
		if f.Time != nil {
			writes = append(writes, delivery.FieldWrite{Manager: f.Manager, Subresource: f.Subresource, Time: f.Time.Time})
		}
	}
	created := stage.CreationTimestamp.Time
	if _, _, ok := delivery.UnplannedWrite(writes, created, prev, nil); !ok {
		return nil
	}
	ops, err := stageOps(ctx, r.Client, stage.Namespace, stage.Name)
	if err != nil {
		return err
	}
	var planned []time.Time
	for _, o := range ops {
		if o.Spec.Facet == delivery.FacetWorkload && o.Spec.Type != delivery.TypeUnplannedChange {
			planned = append(planned, o.CreationTimestamp.Time)
		}
	}
	w, possible, ok := delivery.UnplannedWrite(writes, created, prev, planned)
	if !ok {
		return nil
	}
	what, at := u.GetKind()+" "+u.GetName(), w.Time.UTC().Format(time.RFC3339)
	sum := sha256.Sum256([]byte(w.Manager + "@" + at))
	name := stage.Name + "-unplanned-" + hex.EncodeToString(sum[:])[:10]
	reason, unknown := unplannedReason(w.Manager+" edited "+what+" at "+at, possible)
	spec := delivery.OperationSpec{
		Type: delivery.TypeUnplannedChange, Stage: stage.Name, Facet: delivery.FacetWorkload,
		Reason:    reason,
		Actor:     delivery.Actor{User: r.Policy.ControllerUser},
		Cause:     &delivery.Cause{Reason: "a live edit no operation or promotion made (field manager " + w.Manager + ")"},
		Witnessed: true,
	}
	if err := r.raiseNamed(ctx, stage, name, spec); err != nil {
		return err
	}
	event(r.Events, stage, true, "ChangeWithoutPlan", spec.Reason)
	return r.updateStatus(ctx, stage, func(s *dv1.Stage) {
		s.Status.UnplannedChange = prev.Next(w, what, name, unknown)
	})
}

// unplannedReason is the operation reason of a change without a plan, and
// why it is unknown when it is only possible.
func unplannedReason(edit string, possible bool) (reason, unknown string) {
	if !possible {
		return "change without a plan: " + edit, ""
	}
	return "possible change without a plan: " + edit + "; " + delivery.SameSecondUnknown, delivery.SameSecondUnknown
}
