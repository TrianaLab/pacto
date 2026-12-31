/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// Uninstall is the helm uninstall hook. It waits up to Wait for the recorder
// to record every concluded operation, then releases the record finalizers
// left so no Operation outlives the release, and logs each one it released.
// With DeleteNamespaces it also deletes the namespaces Pacto created, as the
// promoter's private state in Namespace records them with their UIDs: a
// label or an annotation never decides ownership. It never touches a
// workload otherwise.
type Uninstall struct {
	Client           client.Client
	Namespace        string
	Wait, Poll       time.Duration
	DeleteNamespaces bool
	Log              logr.Logger
	Now              func() time.Time
}

// UninstallReport is what an Uninstall did: the operations whose finalizer it
// released (namespace/name), the released ones that concluded unrecorded,
// the Stages a Stage block created that it deleted and the namespaces it
// deleted.
type UninstallReport struct {
	Released, Unrecorded, DeletedStages, DeletedNamespaces []string
}

// Run waits, releases and deletes. A failed list or release is returned;
// a namespace it cannot delete is logged and kept.
func (u *Uninstall) Run(ctx context.Context) (UninstallReport, error) {
	var rep UninstallReport
	left, err := u.awaitRecorder(ctx)
	if err != nil {
		return rep, err
	}
	for _, op := range left {
		if err := u.release(ctx, op); err != nil {
			return rep, err
		}
		name := op.Namespace + "/" + op.Name
		state := "not concluded"
		if op.Status.Phase == delivery.PhaseConcluded {
			state = "concluded unrecorded"
			rep.Unrecorded = append(rep.Unrecorded, name)
		}
		rep.Released = append(rep.Released, name)
		u.Log.Info(fmt.Sprintf("uninstall: released %s (%s, seq %d): %s", name, path.Base(op.Spec.Type), op.Status.Seq, state))
	}
	if len(left) > 0 {
		u.Log.Info(fmt.Sprintf("uninstall: %s concluded but unrecorded (%s); finalizers released",
			words.Count(len(rep.Unrecorded), "operation", "operations"), strings.Join(rep.Unrecorded, ", ")))
	}
	rep.DeletedStages = u.deleteStageBlocks(ctx)
	if u.DeleteNamespaces {
		rep.DeletedNamespaces = u.deleteNamespaces(ctx)
	}
	return rep, nil
}

// deleteStageBlocks deletes every Stage a Stage block created, as the
// private state records it with its UID (a declaration in OCI outlives the
// release; the Stage it applied does not), with that UID as a delete
// precondition, and returns those it deleted. An unreadable state deletes
// nothing.
func (u *Uninstall) deleteStageBlocks(ctx context.Context) []string {
	s, _, err := readPlacements(ctx, u.Client, u.Namespace)
	if err != nil {
		u.Log.Info("uninstall: deleted no Stage block: the private state could not be read: " + err.Error())
		return nil
	}
	var deleted []string
	for _, b := range s.StageBlocks {
		at, uid := b.Namespace+"/"+b.Name, b.UID
		st := &dv1.Stage{}
		err := u.Client.Get(ctx, client.ObjectKey{Namespace: b.Namespace, Name: b.Name}, st)
		switch {
		case apierrors.IsNotFound(err):
			continue
		case err == nil && st.UID != uid:
			u.Log.Info("uninstall: kept the Stage " + at + ": it was created again since the Stage block " + b.Block + " created it")
			continue
		case err == nil:
			err = u.Client.Delete(ctx, st, client.Preconditions{UID: &uid})
		}
		if err != nil {
			u.Log.Info("uninstall: kept the Stage " + at + ": " + err.Error())
			continue
		}
		deleted = append(deleted, at)
		u.Log.Info("uninstall: deleted the Stage " + at + " the Stage block " + b.Block + " created")
	}
	return deleted
}

// awaitRecorder lists the operations that still carry the record finalizer
// every Poll until none of them can still be recorded or Wait passed, and
// returns the last list. A Held operation waits on a person, not on the
// recorder, so it alone never holds the wait open; a Pending or Running one
// may conclude and be recorded within it, so it does.
func (u *Uninstall) awaitRecorder(ctx context.Context) ([]dv1.Operation, error) {
	deadline := u.Now().Add(u.Wait)
	for {
		var ops dv1.OperationList
		if err := u.Client.List(ctx, &ops); err != nil {
			return nil, err
		}
		left := slices.DeleteFunc(ops.Items, func(op dv1.Operation) bool { return !slices.Contains(op.Finalizers, dv1.RecordFinalizer) })
		recordable := slices.ContainsFunc(left, func(op dv1.Operation) bool { return op.Status.Phase != delivery.PhaseHeld })
		if !recordable || !u.Now().Before(deadline) {
			return left, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(u.Poll):
		}
	}
}

// release removes the record finalizer of op, and only it, under the
// resourceVersion it read, retrying on a fresh read after a conflict.
func (u *Uninstall) release(ctx context.Context, op dv1.Operation) error {
	cur := op.DeepCopy()
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		if err := u.Client.Get(ctx, client.ObjectKeyFromObject(cur), cur); err != nil {
			return client.IgnoreNotFound(err)
		}
		patch := client.MergeFromWithOptions(cur.DeepCopy(), client.MergeFromWithOptimisticLock{})
		cur.Finalizers = slices.DeleteFunc(cur.Finalizers, func(f string) bool { return f == dv1.RecordFinalizer })
		return u.Client.Patch(ctx, cur, patch)
	})
}

// deleteNamespaces deletes every namespace the private state records whose
// live UID is the recorded one, with that UID as a delete precondition, and
// returns those it deleted. An unreadable state deletes nothing.
func (u *Uninstall) deleteNamespaces(ctx context.Context) []string {
	s, _, err := readPlacements(ctx, u.Client, u.Namespace)
	if err != nil {
		u.Log.Info("uninstall: deleted no namespace: the private state could not be read: " + err.Error())
		return nil
	}
	var deleted []string
	for _, o := range s.Objects {
		if o.Kind != kindNamespace {
			continue
		}
		ns := &corev1.Namespace{}
		err := u.Client.Get(ctx, client.ObjectKey{Name: o.Name}, ns)
		switch {
		case apierrors.IsNotFound(err):
			continue
		case err == nil && ns.UID != o.UID:
			u.Log.Info("uninstall: kept namespace " + o.Name + ": it was created again since Pacto created it")
			continue
		case err == nil:
			uid := o.UID
			err = u.Client.Delete(ctx, ns, client.Preconditions{UID: &uid})
		}
		if err != nil {
			u.Log.Info("uninstall: kept namespace " + o.Name + ": " + err.Error())
			continue
		}
		deleted = append(deleted, o.Name)
		u.Log.Info("uninstall: deleted namespace " + o.Name + " with every workload in it")
	}
	return deleted
}
