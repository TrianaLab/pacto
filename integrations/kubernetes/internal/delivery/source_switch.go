/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// The source switch: an approved adopt moves the declared object's source to
// the signed bundle in one patch and labels it, so the existing pointer
// admission and applier take over; an approved release restores the source
// the private state recorded and removes only what Pacto created. Argo CD or
// Flux keep applying throughout. Each write is behind its own narrow
// admission exception for the promoter (delivery/admission.yaml).

// runSource carries an approved adopt or release holding the source lock:
// the switch, the Stage pointer that follows it and, for an adopt, the
// applier confirming the bundle.
func (r *OperationReconciler) runSource(ctx context.Context, op *dv1.Operation, stage *dv1.Stage) (reconcile.Result, error) {
	if !op.Status.Applied {
		why, err := r.Environments.switchSource(ctx, op, stage)
		switch {
		case err != nil:
			op.Status.Message = "switching the source: " + err.Error()
			return r.save(ctx, op)
		case why != "":
			return r.finish(ctx, op, stage, conclusion{outcome: delivery.Rejected, reason: why})
		}
		if res, done, err := r.markSwitched(ctx, op, stage); done {
			return res, err
		}
	}
	to := op.Spec.Source.To
	if op.Spec.Type == delivery.TypeRelease {
		return r.finish(ctx, op, stage, conclusion{outcome: delivery.Succeeded, verification: delivery.Unverified,
			reason: "Released: the applier reads " + to.URL + " again"})
	}
	a, err := r.Cluster.freshApplier(ctx, op.Namespace, stage.Spec.ApplyRef)
	if err != nil {
		op.Status.Message = "reading the applier: " + err.Error()
		return r.save(ctx, op)
	}
	ok, failed, msg, err := r.Cluster.applied(ctx, op.Namespace, a, to.Revision)
	switch {
	case err != nil:
		return reconcile.Result{}, err
	case failed:
		return r.finish(ctx, op, stage, conclusion{outcome: delivery.Failed, reason: "ApplyFailed: " + msg})
	case !ok:
		op.Status.Message = msg
		return r.save(ctx, op)
	}
	op.Status.Times.Applied = ts(r.now())
	return r.finish(ctx, op, stage, conclusion{outcome: delivery.Succeeded, verification: delivery.Unverified,
		reason: "Adopted: the applier applies " + to.Revision + " from " + to.URL})
}

// markSwitched moves the Stage pointer with the switch while op holds the
// source lock: an adopt points it at the bundle digest, so the next version
// is a normal promote from it; a release clears it and leaves the Stage at
// observe until the ladder pass retires it. done says it concluded op.
func (r *OperationReconciler) markSwitched(ctx context.Context, op *dv1.Operation, stage *dv1.Stage) (reconcile.Result, bool, error) {
	uid, before, after := string(op.UID), stage.Status.Pointer, ""
	if op.Spec.Type == delivery.TypeAdopt {
		after = op.Spec.Source.To.Revision
	}
	err := r.casStage(ctx, stage, func(s *dv1.Stage) error {
		if s.Status.Locks[delivery.FacetSource] != uid {
			return errLockLost
		}
		before = s.Status.Pointer
		s.Status.Pointer, s.Status.LastOp = after, uid
		if op.Spec.Type == delivery.TypeRelease {
			s.Status.Level = delivery.LevelObserve
		}
		return nil
	})
	if errors.Is(err, errLockLost) {
		res, err := r.finish(ctx, op, stage, conclusion{outcome: delivery.Errored, freeze: true, reason: "LockLost: the source lock was taken while running"})
		return res, true, err
	}
	if err != nil {
		return reconcile.Result{}, true, err
	}
	op.Status.Applied, op.Status.Pointer = true, delivery.PointerChange{Before: before, After: after}
	if err := r.Status().Update(ctx, op); err != nil {
		return reconcile.Result{}, true, err
	}
	return reconcile.Result{}, false, nil
}

// declaredGVK is the kind of a declared object.
func declaredGVK(kind string) schema.GroupVersionKind {
	if kind == delivery.KindApplication {
		return gvkApplication
	}
	return fluxGVK(kind)
}

// switchSource writes op's source switch to the declared object the private
// state records for stage: why ("Code: message") says why it must not, an
// error is a read or write to retry. It is idempotent, so a promoter that
// crashed half way through finishes on the next reconcile.
func (r *EnvironmentReconciler) switchSource(ctx context.Context, op *dv1.Operation, stage *dv1.Stage) (string, error) {
	switch {
	case r == nil || r.Off:
		return string(refusal.Unplannable) + ": the installation ladder is off, so no source is recorded to switch", nil
	case op.Spec.Source == nil:
		return string(refusal.Unplannable) + ": the operation names no source to switch", nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	s, err := r.store().readState(ctx)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(s.Sources, func(x recordedSource) bool { return x.Stage == stage.UID })
	if i < 0 {
		return string(refusal.Unplannable) + ": Pacto recorded no source for Stage " + stage.Name + ", so it switches nothing", nil
	}
	rec := &s.Sources[i]
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(declaredGVK(rec.Object.Kind))
	err = r.APIReader.Get(ctx, client.ObjectKey{Namespace: rec.Object.Namespace, Name: rec.Object.Name}, u)
	what := rec.Object.Kind + " " + rec.Object.Namespace + "/" + rec.Object.Name
	switch {
	case apierrors.IsNotFound(err):
		return string(refusal.Unplannable) + ": " + what + " is gone, so there is nothing to switch", nil
	case err != nil:
		return "", err
	}
	declares, _, _ := delivery.ParseDeclaration(rec.Object, u.GetAnnotations(), false, false)
	if op.Spec.Type == delivery.TypeAdopt {
		if declares != delivery.AdoptionOCI {
			return string(refusal.Unplannable) + ": " + what + " no longer declares " + delivery.AnnotationDelivery + ": " + delivery.DeliveryOCI + ", so Pacto switches nothing", nil
		}
		return "", r.sourceSwitch().adoptSource(ctx, &s, rec, u, op, stage)
	}
	switch {
	case declares == delivery.AdoptionOCI:
		return string(refusal.Unplannable) + ": " + what + " declares " + delivery.AnnotationDelivery + ": " + delivery.DeliveryOCI + " again, so Pacto keeps the signed bundle", nil
	case op.Spec.Source.To != rec.Source:
		return string(refusal.AdoptionSourceMismatch) + ": the release returns to " + op.Spec.Source.To.URL + " but Pacto recorded " + rec.Source.URL, nil
	}
	return "", r.sourceSwitch().releaseSource(ctx, &s, i, u, stage)
}

// sourceSwitch writes an approved adopt or release to the declared object: the switched source, the pointer and
// trusted root a Flux switch needs, and the private state recording them.
type sourceSwitch struct {
	client      client.Client
	reader      client.Reader
	store       stateStore
	trustedRoot []byte
	// insecure are the registry hosts a pointer reaches over plain HTTP.
	insecure []string
	// pointer is the pointer input the last adoption pass read for a Stage, nil when none did.
	pointer func(types.NamespacedName) *delivery.FluxApplierInput
}

// sourceSwitch is the reconciler's source switch, over its client, state store, trusted root and adoption reads.
func (r *EnvironmentReconciler) sourceSwitch() sourceSwitch {
	return sourceSwitch{client: r.Client, reader: r.APIReader, store: r.store(), trustedRoot: r.TrustedRoot,
		insecure: r.RecordOptions.Insecure, pointer: r.adopted.pointer}
}

// adoptSource switches u to the bundle: an Argo CD Application in one patch,
// a Flux object onto the pointer Pacto creates first, beside its trusted root.
func (r sourceSwitch) adoptSource(ctx context.Context, s *managedState, rec *recordedSource, u *unstructured.Unstructured, op *dv1.Operation, stage *dv1.Stage) error {
	to := op.Spec.Source.To
	meta := map[string]any{"labels": map[string]any{delivery.ApplyRefLabel: stage.Name}}
	if rec.Object.Kind == delivery.KindApplication {
		meta["annotations"] = map[string]any{"argocd.argoproj.io/refresh": "normal"}
		return mergePatch(ctx, r.client, u, map[string]any{"metadata": meta,
			"spec": map[string]any{"source": map[string]any{"repoURL": to.URL, "targetRevision": to.Revision, "path": to.Path}}})
	}
	if err := r.ensurePointer(ctx, s, rec, stage, to); err != nil {
		return err
	}
	ref := map[string]any{"kind": "OCIRepository", "name": stage.Spec.ApplyRef.Name, "namespace": nil}
	spec := map[string]any{"sourceRef": ref, "path": to.Path}
	if rec.Object.Kind == delivery.KindHelmRelease {
		spec = map[string]any{"chartRef": ref, "chart": nil}
	}
	return mergePatch(ctx, r.client, u, map[string]any{"metadata": meta, "spec": spec})
}

// ensurePointer creates the pointer OCIRepository of a Flux switch at the
// approved digest, verifying the accepted publisher against the trusted root
// when one is set, and records its UID; one Pacto created already is kept.
func (r sourceSwitch) ensurePointer(ctx context.Context, s *managedState, rec *recordedSource, stage *dv1.Stage, to delivery.SourceRef) error {
	in := r.pointer(client.ObjectKeyFromObject(stage))
	if in == nil {
		return errors.New("the adoption pass has not read the publisher the pointer of Stage " + stage.Name + " verifies yet")
	}
	// The adoption pass keeps the service's deploy input, shared by every
	// environment: the pointer lives in the Stage's namespace, for its
	// environment, as ensureAppliers places an applier.
	in.URL, in.Environment, in.Namespace = to.URL, stage.Spec.Environment, stage.Namespace
	host, _, _ := strings.Cut(delivery.RepoFromURL(in.URL), "/")
	in.Insecure = slices.Contains(r.insecure, host)
	if len(r.trustedRoot) > 0 {
		if why := r.store.ensureTrustedRoot(ctx, s, stage.Namespace); why != "" {
			return errors.New(why)
		}
		in.TrustedRootSecret = delivery.TrustedRootSecretName
		if err := r.store.writeState(ctx, *s); err != nil {
			return err
		}
	}
	ptr := &unstructured.Unstructured{Object: delivery.FluxApplierObjects(*in)[0]}
	_ = unstructured.SetNestedField(ptr.Object, to.Revision, "spec", "ref", "digest")
	unstructured.RemoveNestedField(ptr.Object, "spec", "suspend")
	cur := &unstructured.Unstructured{}
	cur.SetGroupVersionKind(gvkOCIRepository)
	err := r.reader.Get(ctx, client.ObjectKeyFromObject(ptr), cur)
	switch {
	case err == nil && rec.Pointer != "" && cur.GetUID() == rec.Pointer:
		return nil
	case err == nil:
		return fmt.Errorf("an OCIRepository %s not created by Pacto exists in %s", ptr.GetName(), ptr.GetNamespace())
	case !apierrors.IsNotFound(err):
		return err
	}
	if err := r.client.Create(ctx, ptr); err != nil {
		return err
	}
	rec.Pointer = ptr.GetUID()
	return r.store.writeState(ctx, *s)
}

// releaseSource restores the spec fields recorded for s.Sources[i] on u,
// drops the apply-ref label, deletes the pointer Pacto created and forgets
// the recorded source, so the pass raises no second release.
func (r sourceSwitch) releaseSource(ctx context.Context, s *managedState, i int, u *unstructured.Unstructured, stage *dv1.Stage) error {
	rec := s.Sources[i]
	meta := map[string]any{"labels": map[string]any{delivery.ApplyRefLabel: nil}}
	if rec.Object.Kind == delivery.KindApplication {
		meta["annotations"] = map[string]any{"argocd.argoproj.io/refresh": "normal"}
	}
	if u.GetLabels()[delivery.ApplyRefLabel] != "" || isSwitched(rec.Object.Kind, u) {
		if err := mergePatch(ctx, r.client, u, map[string]any{"metadata": meta, "spec": rec.Spec}); err != nil {
			return err
		}
	}
	if rec.Pointer != "" {
		if err := r.deletePointer(ctx, stage, rec.Pointer); err != nil {
			return err
		}
	}
	s.Sources = slices.Delete(s.Sources, i, i+1)
	return r.store.writeState(ctx, *s)
}

// deletePointer deletes the pointer of stage when it is still the one
// Pacto created (uid): one someone recreated under the name is left.
func (r sourceSwitch) deletePointer(ctx context.Context, stage *dv1.Stage, uid types.UID) error {
	ptr := &unstructured.Unstructured{}
	ptr.SetGroupVersionKind(gvkOCIRepository)
	err := r.reader.Get(ctx, client.ObjectKey{Namespace: stage.Namespace, Name: stage.Spec.ApplyRef.Name}, ptr)
	switch {
	case apierrors.IsNotFound(err):
		return nil
	case err != nil:
		return err
	case ptr.GetUID() != uid:
		return nil
	}
	return client.IgnoreNotFound(r.client.Delete(ctx, ptr, client.Preconditions{UID: &uid}))
}
