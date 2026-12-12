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
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidence"
)

// namespaceRetireBound is how long the namespace of a retired temporary
// environment may stay terminating before each pass reports it.
const namespaceRetireBound = 10 * time.Minute

// retiresNamespace reports whether op, the newest succeeded operation of
// its environment, handed off the person-approved retire whose plan deletes
// the environment's namespace: its one change says so and hashes to the
// plan digest it was approved for.
func retiresNamespace(op dv1.Operation) bool {
	p := op.Status.Plan
	if p == nil || p.Provision == nil || len(p.Provision.Changes) != 1 {
		return false
	}
	c := p.Provision.Changes
	return c[0].Action == delivery.ProvisionDelete && c[0].DeletesNamespace && delivery.ProvisionPlanDigest(c) == op.Spec.Params.PlanDigest
}

// claimNames reads the names of the volume claims in the namespace of
// environment name, for the plan of its retire, or why they could not be
// read.
func (r *EnvironmentReconciler) claimNames(ctx context.Context, name string) ([]string, string) {
	list := &corev1.PersistentVolumeClaimList{}
	if err := r.APIReader.List(ctx, list, client.InNamespace(delivery.EnvironmentNamespaceOf(name))); err != nil {
		return nil, err.Error()
	}
	out := make([]string, 0, len(list.Items))
	for _, c := range list.Items {
		out = append(out, c.Name)
	}
	slices.Sort(out)
	return out, ""
}

// retireNamespace deletes the namespace of environment name that Pacto
// created for it, after op, the retire that deletes it, handed the
// composite's delete to the adapter and the adapter reports it deleting:
// the namespace then terminates once the composite and every object in it,
// volume claims included, are gone. Only the namespace whose UID the
// private state records is deleted, with that UID as a precondition. One
// still terminating past namespaceRetireBound is reported on every pass,
// in the pass's missed objects, as a Warning event on op and in the log;
// nothing waits on it.
func (r *EnvironmentReconciler) retireNamespace(ctx context.Context, st *placementState, name string, op *dv1.Operation) {
	ns := delivery.EnvironmentNamespaceOf(name)
	o, ok := recordedNamespace(st, name)
	if !ok {
		return // Pacto did not create it, or it is gone
	}
	cur := &corev1.Namespace{}
	err := r.APIReader.Get(ctx, client.ObjectKey{Name: ns}, cur)
	switch {
	case apierrors.IsNotFound(err) || err == nil && cur.UID != o.UID:
		forgetNamespace(st, ns)
		event(r.Events, op, false, "NamespaceDeleted", "namespace "+ns+" of retired environment "+name+" is gone")
		return
	case err != nil:
		r.namespaceNotRetired(ctx, st, op, "namespace "+ns+" of retired environment "+name+" could not be read: "+err.Error())
		return
	case cur.DeletionTimestamp != nil:
		if since := r.Now().Sub(cur.DeletionTimestamp.Time); since > namespaceRetireBound {
			r.namespaceNotRetired(ctx, st, op, fmt.Sprintf("namespace %s of retired environment %s is still terminating %s after its delete%s",
				ns, name, since.Round(time.Second), terminatingWhy(cur)))
		}
		return
	}
	if why := r.compositeDeleting(ctx, name); why != "" {
		st.missed = append(st.missed, "namespace "+ns+" of retired environment "+name+" waits: "+why)
		return
	}
	uid := o.UID
	if err := r.Client.Delete(ctx, cur, client.Preconditions{UID: &uid}); err != nil && !apierrors.IsNotFound(err) {
		r.namespaceNotRetired(ctx, st, op, "namespace "+ns+" of retired environment "+name+" could not be deleted: "+err.Error())
		return
	}
	event(r.Events, op, false, "NamespaceDeleting", "deleting namespace "+ns+" of retired environment "+name+" with every volume claim in it")
}

// recordedNamespace is the namespace of environment name the private state
// records Pacto created, and false when it records none.
func recordedNamespace(st *placementState, name string) (managedObject, bool) {
	ns := delivery.EnvironmentNamespaceOf(name)
	i := slices.IndexFunc(st.state.Objects, func(o managedObject) bool {
		return o.Kind == kindNamespace && o.Name == ns && o.Environment == name && o.Service == ""
	})
	if i < 0 {
		return managedObject{}, false
	}
	return st.state.Objects[i], true
}

// forgetNamespace drops namespace ns, and every object recorded in it, from
// the private state.
func forgetNamespace(st *placementState, ns string) {
	st.state.Objects = slices.DeleteFunc(st.state.Objects, func(m managedObject) bool { return m.Name == ns && m.Kind == kindNamespace || m.Namespace == ns })
}

// compositeDeleting is "" once the adapter reports the composite of
// environment name deleting or reports it no more, else why the namespace
// waits.
func (r *EnvironmentReconciler) compositeDeleting(ctx context.Context, name string) string {
	if r.Cluster.Provisioned == nil {
		return "the provisioning reports are not read here, so Pacto cannot tell the composite is deleting"
	}
	reports, why := r.Cluster.Provisioned(ctx)
	if why != "" {
		return "the provisioning reports could not be read: " + why
	}
	if rep := delivery.NewestEnvironmentReport(reports, name); rep != nil && rep.Phase != string(evidence.PhaseDeleting) {
		return "the adapter has not reported the composite deleting yet (" + rep.Phase + ")"
	}
	return ""
}

// namespaceNotRetired reports why the namespace of a retired environment
// is not gone: in the pass's missed objects, as a Warning event on op and
// in the log.
func (r *EnvironmentReconciler) namespaceNotRetired(ctx context.Context, st *placementState, op *dv1.Operation, msg string) {
	st.missed = append(st.missed, msg)
	event(r.Events, op, true, "NamespaceNotRetired", msg)
	log.FromContext(ctx).Info(msg, "operation", op.Name)
}

// terminatingWhy is what the namespace's conditions say still holds it.
func terminatingWhy(ns *corev1.Namespace) string {
	var why []string
	for _, c := range ns.Status.Conditions {
		if c.Status == corev1.ConditionTrue && c.Message != "" {
			why = append(why, c.Message)
		}
	}
	if len(why) == 0 {
		return ""
	}
	return ": " + strings.Join(why, "; ")
}
