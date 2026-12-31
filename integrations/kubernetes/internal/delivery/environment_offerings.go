/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"cmp"
	"context"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// declared is what the last pass read the environments declared on an
// offering from: the newest accepted revision of each service it read and
// what it could not read (none when it read every service). read is false
// until a pass ran.
type declared struct {
	accepted []delivery.AcceptedRevision
	partial  []string
	read     bool
}

// keepDeclared keeps what this pass read the declarations from, for the
// operation reconciler to plan environment operations with.
func (r *EnvironmentReconciler) keepDeclared(st *placementState) {
	r.declMu.Lock()
	defer r.declMu.Unlock()
	partial := st.partial
	if !st.complete && len(partial) == 0 {
		partial = []string{"the declarations were read in part"}
	}
	r.declared = declared{accepted: st.accepted, partial: partial, read: true}
}

// lastDeclared is what the last pass read the declarations from; false
// before a pass ran or with no reconciler.
func (r *EnvironmentReconciler) lastDeclared() ([]delivery.AcceptedRevision, bool) {
	if r == nil {
		return nil, false
	}
	r.declMu.Lock()
	defer r.declMu.Unlock()
	return r.declared.accepted, r.declared.read
}

// acceptedRevision is the newest accepted revision v of svc, whose bundle
// repository is repo, as an environment declaration reads it.
func acceptedRevision(svc delivery.ServiceRef, repo string, v *delivery.PublisherVerdict, c *contract.Contract) delivery.AcceptedRevision {
	a := delivery.AcceptedRevision{Service: svc, Revision: "oci://" + repo + "@" + v.Digest, Digest: v.Digest, Contract: c}
	if v.Identity != nil {
		a.Publisher, a.ActorKind, a.Issuer = v.Identity.Subject, string(v.Identity.Class), v.Identity.Issuer
	}
	a.Accepted, _ = time.Parse(time.RFC3339, v.At) // no time accepts it first
	return a
}

// raiseEnvironments raises, for each environment the newest accepted
// revisions or the installation ladder declare on an offering, and each
// one Pacto created, the provision operation that brings it to what is
// declared: create, update, or delete once it expired or nothing declares
// it. One open operation per environment; an inferred rung or an
// advertised environment never raises one. The namespace of an environment
// whose retire deletes it is retired, never created again while nothing
// declares the environment. Off unless ProvisionEnvironments.
func (r *EnvironmentReconciler) raiseEnvironments(ctx context.Context, st *placementState) {
	r.keepDeclared(st)
	if !r.ProvisionEnvironments {
		return
	}
	ops, err := r.environmentOps(ctx)
	if err != nil {
		st.unread = append(st.unread, "the environment operations: "+err.Error())
		return
	}
	names, over := environmentNames(st.accepted, r.EnvironmentOfferings, ops)
	st.unread = append(st.unread, over...)
	for _, name := range names {
		if op, retired := newestConcluded(ops[name])[name]; retired && retiresNamespace(op) &&
			len(delivery.Declarations(st.accepted, r.EnvironmentOfferings, name)) == 0 {
			r.retireNamespace(ctx, st, name, &op)
		} else {
			r.ensureEnvironmentNamespace(ctx, st, name)
		}
		if err := r.raiseEnvironment(ctx, name, st, ops[name]); err != nil {
			st.missed = append(st.missed, "the provision operation of environment "+name+": "+err.Error())
		}
	}
}

// ensureEnvironmentNamespace creates the namespace of environment name
// (delivery.EnvironmentNamespaceOf), where the adapter writes its
// composite, labelled as a namespace Pacto manages so the namespace guard
// covers it, and in it, with InstallerRole, the composition's installer
// account bound to that ClusterRole: the account reaches that environment
// alone, never another one's admin kubeconfig (S-18). Pacto deletes the
// namespace only on a person's retire of an environment created temporary
// (retireNamespace).
func (r *EnvironmentReconciler) ensureEnvironmentNamespace(ctx context.Context, st *placementState, name string) {
	ns := delivery.EnvironmentNamespaceOf(name)
	if !st.namespaces[ns] {
		n := &corev1.Namespace{}
		n.SetName(ns)
		n.SetLabels(map[string]string{delivery.ManagedLabel: delivery.ManagedBy})
		n.SetAnnotations(map[string]string{delivery.KeepAnnotation: "true"})
		if why := r.store().createOwned(ctx, &st.state, n, kindNamespace, delivery.ServiceRef{}, name); why != "" {
			st.missed = append(st.missed, why)
			return
		}
		st.namespaces[ns] = true
	}
	if r.InstallerRole == "" {
		return
	}
	for _, o := range delivery.InstallerObjects(name, r.InstallerRole) {
		if why := r.store().createOwned(ctx, &st.state, &unstructured.Unstructured{Object: o}, o["kind"].(string), delivery.ServiceRef{}, name); why != "" {
			st.missed = append(st.missed, why)
			return
		}
	}
}

// environmentNames are the environments to look at: declared on an
// offering by an accepted revision, at most
// delivery.MaxRevisionEnvironments of each (over says which revisions
// declared more), or by a rung, or changed by an operation.
func environmentNames(accepted []delivery.AcceptedRevision, rungs map[string]contract.EnvironmentOffering, ops map[string][]dv1.Operation) (names []string, over []string) {
	set := map[string]bool{}
	for _, a := range accepted {
		n := 0
		for _, e := range a.Contract.Environments {
			if e.Offering == nil {
				continue
			}
			if n++; n <= delivery.MaxRevisionEnvironments {
				set[e.Name] = true
			}
		}
		if n > delivery.MaxRevisionEnvironments {
			over = append(over, fmt.Sprintf("%s declares %s with an offering; only the first %d are provisioned", a.Revision, words.Count(n, "environment", "environments"), delivery.MaxRevisionEnvironments))
		}
	}
	for n := range rungs {
		set[n] = true
	}
	for n := range ops {
		set[n] = true
	}
	return slices.Sorted(maps.Keys(set)), over
}

// environmentOps are the environment operations in the delivery
// namespace, by environment.
func (r *EnvironmentReconciler) environmentOps(ctx context.Context) (map[string][]dv1.Operation, error) {
	list := &dv1.OperationList{}
	if err := r.Client.List(ctx, list, client.InNamespace(r.Namespace), client.HasLabels{delivery.EnvironmentOperationLabel}); err != nil {
		return nil, err
	}
	out := map[string][]dv1.Operation{}
	for _, o := range list.Items {
		name := o.Labels[delivery.EnvironmentOperationLabel]
		out[name] = append(out[name], o)
	}
	return out, nil
}

// raiseEnvironment raises the operation environment name needs, when no
// operation of it is open and none for the same declaration and change
// concluded other than superseded: a person's reject and a gate's refusal
// stand. The delete of an environment nothing read declares, from a pass
// that did not read every service, names what it could not read as unknown
// for the person who decides it, never staying silent.
func (r *EnvironmentReconciler) raiseEnvironment(ctx context.Context, name string, st *placementState, ops []dv1.Operation) error {
	if slices.ContainsFunc(ops, func(o dv1.Operation) bool { return o.Status.Phase != delivery.PhaseConcluded }) {
		return nil
	}
	in := r.environmentInput(ctx, name, st.accepted, ops)
	spec := delivery.OperationSpec{Type: delivery.TypeProvision, Environment: name, Facet: delivery.FacetProvision,
		Actor: delivery.Actor{User: r.Policy.ControllerUser}}
	owner := firstDeclaration(in.Declarations)
	if owner != nil {
		spec.Params.To, spec.RequestedBy = owner.Revision, declarer(*owner)
	}
	plan := delivery.PlanFor(ctx, delivery.PlanInput{Spec: spec, Class: delivery.ClassController, Environment: &in, Now: in.Now})
	if plan.Provision == nil || len(plan.Provision.Changes) != 1 {
		return nil
	}
	spec.Params.PlanDigest = delivery.ProvisionPlanDigest(plan.Provision.Changes)
	if raisedBefore(ops, spec.Params) {
		return nil
	}
	spec.Reason = plan.Provision.Changes[0].Action + " environment " + name
	if why := plan.Provision.Changes[0].Reason; why != "" {
		spec.Reason += ": " + why
	}
	spec.IntentDigest = delivery.IntentDigest(spec, delivery.StageSpec{})
	op := &dv1.Operation{Spec: spec}
	op.Namespace, op.GenerateName = r.Namespace, name+"-provision-"
	op.Labels = map[string]string{delivery.EnvironmentOperationLabel: name}
	controllerutil.AddFinalizer(op, dv1.RecordFinalizer)
	return r.Client.Create(ctx, op)
}

// declarer is who caused an environment d declares: its revision's
// verified publisher and actor kind; nil for a rung or an unsigned one.
func declarer(d delivery.EnvironmentDeclaration) *delivery.PublisherIdentity {
	if d.Publisher == "" {
		return nil
	}
	return &delivery.PublisherIdentity{Issuer: d.Issuer, Subject: d.Publisher, Class: delivery.ActorClass(d.ActorKind)}
}

// firstDeclaration is the declaration that owns the name, nil for none.
func firstDeclaration(ds []delivery.EnvironmentDeclaration) *delivery.EnvironmentDeclaration {
	if len(ds) == 0 {
		return nil
	}
	return &ds[0]
}

// environmentInput is what planning environment name reads: its
// declarations, what its succeeded operations ops created, the offering
// the owner names, the ladder and the installation's floor. Targets are
// not read here, so a target with a ProviderConfig is unknown and waits
// for a person.
// ponytail: the promoter reads no ProviderConfig evidence; read the
// operator's detected ConfigMap if targets must pass with no person.
func (r *EnvironmentReconciler) environmentInput(ctx context.Context, name string, accepted []delivery.AcceptedRevision, ops []dv1.Operation) delivery.EnvironmentInput {
	in := delivery.EnvironmentInput{Name: name, Declarations: delivery.Declarations(accepted, r.EnvironmentOfferings, name), Now: r.Now().UTC(),
		Created: delivery.EnvironmentCreated(appliedHistory(ops)), Floor: r.Policy.EnvironmentFloor(delivery.OpenUnattended(accepted, name)),
		Allowed: r.Cluster.Allowed}
	r.declMu.Lock()
	in.Unread = r.declared.partial
	r.declMu.Unlock()
	production, rungs := r.ladder(ctx)
	in.Production = slices.Concat(r.Policy.ProductionEnvironments, production)
	in.Ladder = slices.Concat(rungs, slices.Sorted(maps.Keys(r.EnvironmentOfferings)))
	ref := ""
	if o := firstDeclaration(in.Declarations); o != nil {
		ref = o.Offering.Ref
	} else if in.Created != nil {
		ref = in.Created.Offering // the delete of an environment nothing declares names the kind it made
	}
	if ref != "" {
		in.Offering = r.environmentOffering(ctx, ref)
	}
	if len(in.Declarations) == 0 && in.Created != nil && in.Created.Lifetime == contract.EnvironmentTemporary {
		in.Claims, in.ClaimsWhy = r.claimNames(ctx, name) // its retire deletes the namespace: the plan names its claims
	}
	return in
}

// appliedHistory is what the succeeded operations of ops that handed off an
// intent planned from, in seq order.
func appliedHistory(ops []dv1.Operation) []delivery.EnvironmentApplied {
	done := slices.DeleteFunc(slices.Clone(ops), func(o dv1.Operation) bool {
		return o.Status.Outcome != delivery.Succeeded || o.Status.Environment == nil || o.Annotations[delivery.NoIntentAnnotation] != ""
	})
	slices.SortFunc(done, func(a, b dv1.Operation) int { return cmp.Compare(a.Status.Seq, b.Status.Seq) })
	out := make([]delivery.EnvironmentApplied, 0, len(done))
	for _, o := range done {
		out = append(out, *o.Status.Environment)
	}
	return out
}

// environmentOffering reads the offering ref names: its bundle, its
// parameters and whether the publisher check accepted its signature.
func (r *EnvironmentReconciler) environmentOffering(ctx context.Context, ref string) delivery.EnvironmentOfferingRevision {
	out := delivery.EnvironmentOfferingRevision{Ref: ref}
	b, err := r.Cluster.Registry().Pull(ctx, contract.TrimOCIScheme(ref))
	switch {
	case err != nil:
		out.Err = err.Error()
		return out
	case b.Contract == nil:
		out.Err = "its bundle holds no contract"
		return out
	}
	files := map[string][]byte{}
	if b.FS != nil {
		_ = fs.WalkDir(b.FS, ".", func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				files[p], _ = fs.ReadFile(b.FS, p)
			}
			return nil
		})
	}
	out.Record, _ = contract.ReadInferredRecord(b.FS) // an unreadable record reads Inferred
	out.Contract, out.Block, out.Inferred = b.Contract, block.FromBundle(block.ParseRef(ref), b.Contract, files), validation.UnacceptedOffering(b.FS)
	if r.Cluster.Offerings != nil {
		for _, o := range r.Cluster.Offerings(ctx, []string{ref}) {
			out.Signature, out.Declarers, out.Marks = o.Signature, o.Declarers, o.Marks
		}
	}
	return out
}
