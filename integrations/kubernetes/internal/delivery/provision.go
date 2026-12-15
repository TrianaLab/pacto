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

	"sigs.k8s.io/controller-runtime/pkg/client"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// SupersededByAnnotation, on an open provision operation, names the
// revision now running in its environment: the promoter sets it when the
// running revision moved past the operation's, and the operation reconciler
// then concludes it Superseded.
const SupersededByAnnotation = "delivery.pacto.trianalab.io/superseded-by"

// ProvisionNoneAnnotation, on a promote waiting for its resources, names
// the running revision whose provision planning found no resource change, so
// none was raised: the promote has no resource to wait for before it
// verifies. The promoter writes it on the operation, never on the Stage: a
// hand-written Stage is not the promoter's to write.
const ProvisionNoneAnnotation = "delivery.pacto.trianalab.io/provision-none"

// raiseProvision raises one provision operation for the revision running in
// the Stage's environment when its plan holds a resource change: from the
// revision the last succeeded provision handed off, to the running one. It
// raises each (running revision, plan digest) pair once, again only after an
// earlier one was superseded, and marks an open one superseded once another
// revision runs. Nothing is raised while the running revision is unknown.
//
// ponytail: plans on every pass that finds a new revision running and no
// open provision for it, so a pair already refused is planned again each
// resync; remember refused pairs per Stage if registry reads add up.
func (r *StageReconciler) raiseProvision(ctx context.Context, stage *dv1.Stage) error {
	src := planSources{r.Cluster}
	obj := stageObject(stage)
	var pointer delivery.Revision
	if stage.Status.Pointer != "" {
		_, pointer = src.Revisions(ctx, obj, stage.Status.Pointer, stage.Status.Pointer)
	}
	pactos, _ := src.Pactos(ctx) // an unreadable list leaves the running revision unknown
	running, why := delivery.RunningRevision(obj, pointer, pactos)
	if why != "" {
		return nil
	}
	ops, err := stageOps(ctx, r.Client, stage.Namespace, stage.Name)
	if err != nil {
		return err
	}
	waiting := promotesWaitingOn(ops, running)
	provisions := slices.DeleteFunc(ops, func(o dv1.Operation) bool { return !consumerProvision(o) })
	open, err := r.supersede(ctx, provisions, running)
	if err != nil || open {
		return err
	}
	spec := delivery.OperationSpec{
		Type: delivery.TypeProvision, Stage: stage.Name, Facet: delivery.FacetProvision,
		Params: delivery.Params{From: lastProvisioned(provisions), To: running},
		Reason: "provision the resources " + running + " asks for in " + stage.Spec.Environment,
		Actor:  delivery.Actor{User: r.Policy.ControllerUser},
	}
	if spec.Params.From == spec.Params.To {
		return nil
	}
	if running == "" {
		spec.Reason = "remove the resources provisioned in " + stage.Spec.Environment + ", as the environment retires"
	}
	in, err := delivery.AssemblePlanInput(ctx, src, spec, obj, delivery.ClassController, r.Now(), false)
	if err != nil {
		return err
	}
	plan := delivery.PlanFor(ctx, in)
	if plan.Provision == nil || len(plan.Provision.Changes) == 0 {
		return markRaisedNone(ctx, r.Client, waiting, running)
	}
	spec.Params.PlanDigest = delivery.ProvisionPlanDigest(plan.Provision.Changes)
	if !producerMissing(plan.Verdicts) {
		// A refusal for a producer the render cluster lacked stands only
		// while it still lacks it: once it lands, the pair is raised again.
		provisions = slices.DeleteFunc(provisions, func(o dv1.Operation) bool {
			return o.Status.Outcome == delivery.Rejected && o.Status.Plan != nil && producerMissing(o.Status.Plan.Verdicts)
		})
	}
	if raisedBefore(provisions, spec.Params) {
		return nil
	}
	return r.raise(ctx, stage, "provision", spec)
}

// markRaisedNone names running on each promote of it waiting for its
// resources (ProvisionNoneAnnotation), once: its provision planning found no
// resource change, so none was raised.
func markRaisedNone(ctx context.Context, c client.Client, waiting []dv1.Operation, running string) error {
	for i := range waiting {
		o := &waiting[i]
		if o.Annotations[ProvisionNoneAnnotation] == running {
			continue
		}
		if err := mergePatch(ctx, c, o, map[string]any{"metadata": map[string]any{
			"annotations": map[string]any{ProvisionNoneAnnotation: running}}}); err != nil {
			return err
		}
	}
	return nil
}

// promotesWaitingOn are the promotes among ops waiting for the resources
// revision asks for before they verify (copies: ops is reused after).
func promotesWaitingOn(ops []dv1.Operation, revision string) []dv1.Operation {
	var out []dv1.Operation
	for _, o := range ops {
		if revision != "" && o.Spec.Type == delivery.TypePromote && o.Status.Times.ProvisionDeadline != "" &&
			o.Status.Times.VerifyDeadline == "" && o.Status.Plan != nil && o.Status.Plan.Provision != nil &&
			o.Status.Plan.Provision.Revision == revision {
			out = append(out, *o.DeepCopy())
		}
	}
	return out
}

// supersede marks every open provision operation for a revision other than
// running superseded, and reports whether one for running is still open:
// one provision per Stage and running revision at a time.
func (r *StageReconciler) supersede(ctx context.Context, provisions []dv1.Operation, running string) (open bool, _ error) {
	for i := range provisions {
		o := &provisions[i]
		switch {
		case o.Status.Phase == delivery.PhaseConcluded:
		case o.Spec.Params.To == running:
			open = true
		case o.Annotations[SupersededByAnnotation] == "":
			if err := mergePatch(ctx, r.Client, o, map[string]any{"metadata": map[string]any{
				"annotations": map[string]any{SupersededByAnnotation: cmp.Or(running, "nothing, as the environment retires")}}}); err != nil {
				return false, err
			}
		}
	}
	return open, nil
}

// lastProvisioned is the revision the last succeeded provision handed off,
// "" for none: what the adapter was last asked to make.
func lastProvisioned(provisions []dv1.Operation) string {
	if last := lastSucceededProvision(provisions); last != nil {
		return last.Spec.Params.To
	}
	return ""
}

// lastSucceededProvision is the succeeded provision of ops with the highest
// seq, nil for none.
func lastSucceededProvision(ops []dv1.Operation) *dv1.Operation {
	var last *dv1.Operation
	for i := range ops {
		o := &ops[i]
		if consumerProvision(*o) && o.Status.Outcome == delivery.Succeeded && o.Annotations[delivery.NoIntentAnnotation] == "" &&
			(last == nil || o.Status.Seq > last.Status.Seq) {
			last = o
		}
	}
	return last
}

// consumerProvision reports whether o provisions what the consumer's
// running revision asks for: a sandbox provision is apart from it, so it
// never supersedes, nor is superseded by, nor plans from the Stage's
// consumer provisions.
func consumerProvision(o dv1.Operation) bool {
	return o.Spec.Type == delivery.TypeProvision && o.Spec.Params.Sandbox == nil
}

// raisedBefore reports whether a provision for the same running revision and
// plan digest concluded already other than superseded: a person's reject, a
// gate's refusal and a hand-off all stand. A cancel does not: it deletes the
// operation, which is gone once its record is written, so the pair is raised
// again.
func raisedBefore(provisions []dv1.Operation, p delivery.Params) bool {
	return slices.ContainsFunc(provisions, func(o dv1.Operation) bool {
		return o.Status.Phase == delivery.PhaseConcluded && o.Status.Outcome != delivery.Superseded &&
			o.Spec.Params.To == p.To && o.Spec.Params.PlanDigest == p.PlanDigest
	})
}

// producerMissing reports whether a verdict refuses a change because its
// render cluster does not report the producer installed.
func producerMissing(vs []delivery.Verdict) bool {
	return slices.ContainsFunc(vs, func(v delivery.Verdict) bool {
		return v.Result == delivery.Fail && v.Citation["code"] == string(refusal.ProducerNotInstalled)
	})
}

// handedOff is the reason a provision concludes with: the adapter does the
// work, and Resources show what it reported.
func handedOff(stage *dv1.Stage) string {
	return "HandedOff: handed to the provider adapter; see Resources for " + stage.Spec.Service.Name + "/" + stage.Spec.Environment
}
