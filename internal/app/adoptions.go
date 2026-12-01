package app

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// AdoptionsQuery narrows the adoption list: one namespace (every one when
// empty), and May, which says whether the reader may list kind in namespace
// (nil allows every one: the client's own RBAC already decides).
type AdoptionsQuery struct {
	Namespace string
	May       func(ctx context.Context, kind, namespace string) (bool, error)
}

// Adoptions lists the Applications, Kustomizations and HelmReleases that
// declare a step, read with d's client, and writes nothing. An object of a
// namespace q.May refuses is left out and the namespace named; so is a kind
// the client may not list. A kind the cluster does not serve holds none.
// The gate verdict stays empty: the operator judges it and signs it in the
// adoptions statement, so the list never reads a verdict it did not see.
// ponytail: the chart's gate selectors are not read, as in AdoptPlan; a
// gate they alone declare is absent here until the statement is read.
func (d *Delivery) Adoptions(ctx context.Context, q AdoptionsQuery) (*delivery.AdoptionList, error) {
	now := time.Now
	if d.Now != nil {
		now = d.Now
	}
	out := &delivery.AdoptionList{Adoptions: []delivery.AdoptionRow{}, AsOf: now().UTC().Format(time.RFC3339), Completeness: string(fleet.CompletenessComplete)}
	served := 0
	nsCache := map[string]*adoptionNamespace{}
	for _, k := range adoptableKinds {
		list, err := d.Dynamic.Resource(k.gvr).Namespace(q.Namespace).List(ctx, metav1.ListOptions{})
		switch {
		case apierrors.IsNotFound(err) || meta.IsNoMatchError(err):
			continue
		case apierrors.IsForbidden(err):
			served++
			out.Unlisted = append(out.Unlisted, k.kind+"s in "+cmp.Or(q.Namespace, "every namespace"))
			continue
		case err != nil:
			return nil, errors.New("reading the " + k.kind + "s: " + err.Error())
		}
		served++
		for i := range list.Items {
			u := &list.Items[i]
			u.SetKind(k.kind)
			row, err := d.adoptionRow(ctx, q, u, nsCache, out)
			if err != nil {
				return nil, err
			}
			if row != nil {
				out.Adoptions = append(out.Adoptions, *row)
			}
		}
	}
	if len(out.Unlisted) > 0 {
		out.Completeness = string(fleet.CompletenessPartial)
	}
	if served == 0 {
		out.Reason = "the cluster serves no Argo CD Application or Flux Kustomization or HelmRelease, so nothing declares a step"
	}
	slices.SortFunc(out.Adoptions, func(a, b delivery.AdoptionRow) int {
		return cmp.Or(cmp.Compare(a.Object.Namespace, b.Object.Namespace), cmp.Compare(a.Object.Kind, b.Object.Kind), cmp.Compare(a.Object.Name, b.Object.Name))
	})
	return out, nil
}

// adoptionNamespace is what the list reads once per namespace: whether the
// reader may list each kind there, and the Stages and Operations beside
// the objects (delivery off when the cluster serves none).
type adoptionNamespace struct {
	may        map[string]bool
	read       bool
	deliveryOn bool
	stages     []delivery.StageObject
	ops        []delivery.OperationObject
}

// adoptionRow is u as the list answers it, nil when it declares no step or
// the reader may not list its kind in its namespace (then named in out).
func (d *Delivery) adoptionRow(ctx context.Context, q AdoptionsQuery, u *unstructured.Unstructured, cache map[string]*adoptionNamespace, out *delivery.AdoptionList) (*delivery.AdoptionRow, error) {
	o := delivery.DeclaredObject{Kind: u.GetKind(), Namespace: u.GetNamespace(), Name: u.GetName()}
	step, by, rf := delivery.ParseDeclaration(o, u.GetAnnotations(), false, false)
	if step == delivery.AdoptionObserve && rf == nil {
		return nil, nil
	}
	ns := cache[o.Namespace]
	if ns == nil {
		ns = &adoptionNamespace{may: map[string]bool{}}
		cache[o.Namespace] = ns
	}
	if ok, err := ns.allowed(ctx, q, o, out); !ok || err != nil {
		return nil, err
	}
	if err := d.readAdoptionNamespace(ctx, o.Namespace, ns); err != nil {
		return nil, err
	}
	row := &delivery.AdoptionRow{Adoption: delivery.Adoption{Object: o, Step: step, DeclaredBy: by, Refusal: rf, AsOf: out.AsOf}, Revert: revertLine(step)}
	if ns.deliveryOn {
		ns.place(row, u)
	}
	return row, nil
}

// place fills row with what the operator placed beside its object: the
// Stage and its service, a refusal its Adopted condition names (unless the
// declaration already refused), the open source switch and the approval it
// waits for.
func (n *adoptionNamespace) place(row *delivery.AdoptionRow, u *unstructured.Unstructured) {
	o := row.Object
	var open *delivery.OperationObject
	for i := range n.ops {
		if op := &n.ops[i]; switches(op, o) && op.Status.Phase != delivery.PhaseConcluded {
			open = op
		}
	}
	if stage := placedStage(n.stages, o, u, open); stage != nil {
		row.Stage, row.Service = stage.Metadata.Name, stage.Spec.Service.Name
		if rs := operatorRefusal(o, stage); row.Refusal == nil && len(rs) > 0 {
			row.Refusal = rs[0]
		}
	}
	if open != nil {
		row.Operation = open.Metadata.Name
		if open.Status.Phase == delivery.PhaseHeld {
			row.Approval = "a person approves the source switch" // the floor of adopt and release is always a person
		}
	}
}

// allowed asks q.May once per kind of n whether the reader may list o's
// kind there, and names the kind and namespace in out when not.
func (n *adoptionNamespace) allowed(ctx context.Context, q AdoptionsQuery, o delivery.DeclaredObject, out *delivery.AdoptionList) (bool, error) {
	if ok, seen := n.may[o.Kind]; seen || q.May == nil {
		return ok || q.May == nil, nil
	}
	ok, err := q.May(ctx, o.Kind, o.Namespace)
	if err != nil {
		return false, err
	}
	n.may[o.Kind] = ok
	if !ok {
		out.Unlisted = append(out.Unlisted, o.Kind+"s in "+o.Namespace)
	}
	return ok, nil
}

// readAdoptionNamespace reads ns's Stages and Operations into n once.
func (d *Delivery) readAdoptionNamespace(ctx context.Context, ns string, n *adoptionNamespace) error {
	if n.read {
		return nil
	}
	n.read = true
	stages, err := d.Stages(ctx, ns)
	if apierrors.IsNotFound(err) || meta.IsNoMatchError(err) {
		return nil
	}
	if err != nil {
		return err
	}
	ops, err := listInto[delivery.OperationObject](ctx, d.Dynamic.Resource(d.gvr(DeliveryGroup, "operations")), ns, "Operations")
	if err != nil {
		return err
	}
	n.deliveryOn, n.stages, n.ops = true, stages, ops
	return nil
}

// revertLine is how to revert step, in the words of the adoption plan.
func revertLine(step delivery.AdoptionStep) string {
	if step == delivery.AdoptionOCI {
		return "remove the annotation; Pacto plans the return to the recorded source"
	}
	return "remove the annotation; the gate stops"
}
