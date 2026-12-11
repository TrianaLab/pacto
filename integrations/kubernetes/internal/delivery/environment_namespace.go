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
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/fleet"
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
// composite's delete to the adapter, the adapter reports it deleting and
// the composite and any HelmRelease in the namespace are gone (lingers):
// deleting it sooner takes the virtual cluster's Service away while Flux
// still uninstalls the member release through it. The wait is bounded by
// namespaceRetireBound from the retire's end, after which the namespace is
// deleted with a Warning event naming what was left. Every pass that waits
// says why in the pass's missed objects. Only the namespace whose UID the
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
	rep, why := r.compositeDeleting(ctx, name)
	if why != "" {
		st.missed = append(st.missed, "namespace "+ns+" of retired environment "+name+" waits: "+why)
		return
	}
	if why := r.lingers(ctx, ns, rep); why != "" {
		since := r.Now().Sub(finishedAt(op))
		if since <= namespaceRetireBound {
			st.missed = append(st.missed, "namespace "+ns+" of retired environment "+name+" waits: "+why)
			return
		}
		event(r.Events, op, true, "NamespaceWaitEnded", fmt.Sprintf("deleting namespace %s of retired environment %s %s after its retire although %s",
			ns, name, since.Round(time.Second), why))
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

// compositeDeleting is the newest report on the composite of environment
// name, and "" once the adapter reports it deleting or reports it no more,
// else why the namespace waits.
func (r *EnvironmentReconciler) compositeDeleting(ctx context.Context, name string) (*fleet.RawProvisioning, string) {
	if r.Cluster.Provisioned == nil {
		return nil, "the provisioning reports are not read here, so Pacto cannot tell the composite is deleting"
	}
	reports, why := r.Cluster.Provisioned(ctx)
	if why != "" {
		return nil, "the provisioning reports could not be read: " + why
	}
	rep := delivery.NewestEnvironmentReport(reports, name)
	if rep != nil && rep.Phase != string(evidence.PhaseDeleting) {
		return nil, "the adapter has not reported the composite deleting yet (" + rep.Phase + ")"
	}
	return rep, ""
}

// lingers is why namespace ns still waits once the adapter reports its
// composite deleting: the composite rep names (its ExternalRef, "<kind>
// <namespace>/<name>") still exists, or a Flux HelmRelease in ns is still
// there, uninstalling the member release through the virtual cluster's
// Service that deleting the namespace would take away. "" once neither
// is left.
func (r *EnvironmentReconciler) lingers(ctx context.Context, ns string, rep *fleet.RawProvisioning) string {
	var why []string
	if rep != nil {
		if kind, ref, ok := strings.Cut(rep.ExternalRef, " "); ok {
			if w := r.compositeLeft(ctx, kind, ref); w != "" {
				why = append(why, w)
			}
		}
	}
	hrs := &metav1.PartialObjectMetadataList{}
	hrs.SetGroupVersionKind(gvkHelmRelease.GroupVersion().WithKind(gvkHelmRelease.Kind + "List"))
	switch err := r.APIReader.List(ctx, hrs, client.InNamespace(ns)); {
	case meta.IsNoMatchError(err): // the cluster serves no HelmRelease, so no release is left
	case err != nil:
		why = append(why, "its HelmReleases could not be read: "+err.Error())
	case len(hrs.Items) > 0:
		names := make([]string, 0, len(hrs.Items))
		for _, h := range hrs.Items {
			names = append(names, h.Name)
		}
		slices.Sort(names)
		why = append(why, "HelmRelease "+strings.Join(names, ", ")+" is still uninstalling the member release")
	}
	return strings.Join(why, "; ")
}

// compositeLeft is why the composite of kind at ref (<namespace>/<name>)
// is not gone, "" once no API that serves kind holds it.
func (r *EnvironmentReconciler) compositeLeft(ctx context.Context, kind, ref string) string {
	ns, name, ok := strings.Cut(ref, "/")
	if !ok {
		return ""
	}
	gvs, known := r.Cluster.Discovery.Kind(kind)
	if !known {
		return "Pacto cannot tell whether composite " + kind + " " + ref + " is gone: the cluster's APIs could not be listed"
	}
	for _, gv := range gvs {
		o := &metav1.PartialObjectMetadata{}
		o.SetGroupVersionKind(gv.WithKind(kind))
		switch err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, o); {
		case err == nil:
			return "composite " + kind + " " + ref + " is still deleting"
		case !apierrors.IsNotFound(err) && !meta.IsNoMatchError(err):
			return "composite " + kind + " " + ref + " could not be read: " + err.Error()
		}
	}
	return ""
}

// finishedAt is when op concluded, else when it was created.
func finishedAt(op *dv1.Operation) time.Time {
	if t, err := time.Parse(time.RFC3339, op.Status.Times.Finished); err == nil {
		return t
	}
	return op.CreationTimestamp.Time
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
