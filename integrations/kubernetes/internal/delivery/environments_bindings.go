/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"cmp"
	"context"
	"slices"
	"strconv"

	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// kindPacto is the Pacto resource the promoter writes, from the service
// block's bindings.yaml, for a service that publishes no deploy artifact.
const kindPacto = "Pacto"

var gvkPacto = schema.GroupVersionKind{Group: gvkPactoList.Group, Version: gvkPactoList.Version, Kind: kindPacto}

// checkOnly is the pass of svc, whose accepted revision ref publishes no
// deploy artifact but ships bindings b: Pacto delivers nothing for it, so it
// creates no Stage, and writes the Pacto resource of each environment of envs
// it is placed in, so what runs there is checked against the accepted
// contract. A Pacto resource it wrote for a placement svc no longer has goes.
func (r *EnvironmentReconciler) checkOnly(ctx context.Context, st *placementState, svc delivery.ServiceRef, ref string, b *contract.Bindings, envs []placedEnv) {
	keep := map[string]bool{}
	for _, e := range envs {
		p := e.row.Placement
		if p == nil || !p.Placed() {
			continue // the row says why
		}
		keep[p.Namespace] = true // a write that fails keeps the one there
		why := r.ensurePacto(ctx, st, svc, e.row.Environment, p, ref, b)
		e.row.Reason = cmp.Or(e.row.Reason, why, "checked only: "+svc.Name+" publishes no deploy artifact, so Pacto delivers nothing; "+
			"the Pacto resource "+p.Namespace+"/"+svc.Name+" checks it against "+ref+" from its bindings.yaml")
	}
	r.prunePactos(ctx, st, svc, keep)
}

// ensurePacto writes the Pacto resource of svc in environment, placed by p:
// created when missing, its spec and labels set back when they drifted. It
// writes none in a namespace that does not exist or that a person has not
// confirmed while p needs one, nor over a Pacto resource it did not create.
// It returns why it wrote none.
func (r *EnvironmentReconciler) ensurePacto(ctx context.Context, st *placementState, svc delivery.ServiceRef, environment string, p *delivery.Placement, ref string, b *contract.Bindings) string {
	ns := p.Namespace
	switch {
	case !st.namespaces[ns]:
		return "waiting: namespace " + ns + " does not exist, so no Pacto resource checks " + svc.Name + " there"
	case p.Confirm && !slices.Contains(st.state.AllowedNamespaces, ns):
		return "waiting: confirm namespace " + ns + " with pacto delivery ladder confirm before Pacto writes the Pacto resource of " + svc.Name + " there"
	}
	want := pactoObject(svc, environment, ns, ref, b)
	cur := &unstructured.Unstructured{}
	cur.SetGroupVersionKind(gvkPacto)
	err := r.APIReader.Get(ctx, client.ObjectKeyFromObject(want), cur)
	switch {
	case apierrors.IsNotFound(err):
		return r.store().createOwned(ctx, &st.state, want, kindPacto, svc, environment)
	case err != nil:
		return "the Pacto resource " + ns + "/" + svc.Name + " could not be read: " + err.Error()
	case !st.state.owns(cur.GetUID()):
		return "a Pacto resource " + svc.Name + " not created by Pacto exists in " + ns + ": it checks " + svc.Name +
			" there until it is removed, then Pacto writes one from bindings.yaml"
	}
	next := cur.DeepCopy()
	next.Object["spec"] = want.Object["spec"]
	next.SetLabels(merged(merged(next.GetLabels(), pactoLabels(svc, environment)), want.GetLabels()))
	if equality.Semantic.DeepEqual(next, cur) {
		return ""
	}
	if err := r.Client.Update(ctx, next); err != nil {
		return "the Pacto resource " + ns + "/" + svc.Name + " could not be updated: " + err.Error()
	}
	return ""
}

// prunePactos deletes each Pacto resource the private state records for
// svc in a namespace keep does not hold, and forgets it once it is gone.
func (r *EnvironmentReconciler) prunePactos(ctx context.Context, st *placementState, svc delivery.ServiceRef, keep map[string]bool) {
	for _, o := range slices.Clone(st.state.Objects) {
		if o.Kind != kindPacto || o.Service != svc.Name || o.Domain != svc.Domain || keep[o.Namespace] {
			continue
		}
		if err := r.store().deleteOwned(ctx, o); err != nil {
			st.missed = append(st.missed, "the Pacto resource "+o.Namespace+"/"+o.Name+" could not be deleted: "+err.Error())
			continue
		}
		st.state.drop(o)
	}
}

// pactoObject is the Pacto resource of svc in environment, in namespace ns:
// it checks the workload b names against the contract at ref, through the
// Service, ports and configuration objects b names. Its environment label
// tells the operator which environment's values apply; its managed-by label
// is the one admission (pacto-writes) lets the promoter write.
func pactoObject(svc delivery.ServiceRef, environment, ns, ref string, b *contract.Bindings) *unstructured.Unstructured {
	target := map[string]any{"serviceName": cmp.Or(b.Service, svc.Name)}
	if b.Workload != nil {
		w := map[string]any{"name": b.Workload.Name}
		if b.Workload.Kind != "" {
			w["kind"] = b.Workload.Kind
		}
		target["workloadRef"] = w
	}
	if len(b.Interfaces) > 0 {
		out := make([]any, 0, len(b.Interfaces))
		for _, i := range b.Interfaces {
			var port any = i.ServicePort
			if n, err := strconv.ParseInt(i.ServicePort, 10, 64); err == nil {
				port = n
			}
			out = append(out, map[string]any{"interface": i.Interface, "servicePort": port})
		}
		target["interfaceBindings"] = out
	}
	if len(b.Configurations) > 0 {
		out := make([]any, 0, len(b.Configurations))
		for _, c := range b.Configurations {
			m := map[string]any{"configuration": c.Configuration, "kind": c.Kind, "name": c.Name}
			if c.Key != "" {
				m["key"] = c.Key
			}
			if c.Format != "" {
				m["format"] = c.Format
			}
			out = append(out, m)
		}
		target["configBindings"] = out
	}
	u := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"contractRef": map[string]any{"oci": ref}, "target": target}}}
	u.SetGroupVersionKind(gvkPacto)
	u.SetNamespace(ns)
	u.SetName(svc.Name)
	u.SetLabels(map[string]string{fleet.TargetEnvironmentLabel: environment, delivery.ManagedLabel: delivery.ManagedBy})
	return u
}
