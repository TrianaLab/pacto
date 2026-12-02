/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"strings"
	"time"

	authorizationv1 "k8s.io/api/authorization/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// accessTimeout bounds one SubjectAccessReview.
const accessTimeout = 5 * time.Second

// access asks the apiserver of the Stage's cluster whether id may update the
// Stage's workload: the default approver rule. The review names the user and
// groups admission bound to the approval, unfreeze or acknowledge, and no
// extra, which they do not record. A review that fails, one the authorizers
// could not evaluate, or a kind with no resource, is unverified, never
// allowed. err is the failed request, apart from the unverified answer, so a
// caller that concludes can retry rather than judge on it.
// ponytail: no cache, one review per approval that would count on each
// reconcile; cache by user and workload for a few seconds if reviews load the
// apiserver.
func (r *OperationReconciler) access(ctx context.Context, id delivery.Identity, stage *dv1.Stage) (delivery.WorkloadAccess, error) {
	return reviewAccess(ctx, r.Client, r.now(), id, stage)
}

// reviewRampAccess is reviewAccess over the anchor and every Stage the
// service-wide raise op lists: an approver counts only when the apiserver of
// this cluster lets them update every one of those workloads. The first
// answer that does not allow is the answer, so the record names the
// workload they lack; a listed Stage that cannot be read is unverified.
// Allowed everywhere, it is the anchor's answer.
func reviewRampAccess(ctx context.Context, c client.Client, now time.Time, id delivery.Identity, op *dv1.Operation, anchor *dv1.Stage) (delivery.WorkloadAccess, error) {
	first, err := reviewAccess(ctx, c, now, id, anchor)
	if err != nil || !first.Allowed {
		return first, err
	}
	for _, key := range op.Spec.Params.Stages {
		ns, name, _ := strings.Cut(key, "/")
		s := &dv1.Stage{}
		if err := c.Get(ctx, types.NamespacedName{Namespace: ns, Name: name}, s); err != nil {
			return delivery.WorkloadAccess{Namespace: ns, Unverified: "the Stage " + key + " cannot be read: " + err.Error()}, err
		}
		if a, err := reviewAccess(ctx, c, now, id, s); err != nil || !a.Allowed {
			return a, err
		}
	}
	return first, nil
}

// reviewAccess is access asked through c, answered as of now: the recorder
// asks it too before it creates a view the promoter would not count.
func reviewAccess(ctx context.Context, c client.Client, now time.Time, id delivery.Identity, stage *dv1.Stage) (delivery.WorkloadAccess, error) {
	a, group := delivery.AccessFor(stage.Spec, stage.Namespace)
	if a.Unverified != "" {
		return a, nil
	}
	return askUpdate(ctx, c, now, id, a, group)
}

// askUpdate asks whether id may update a.Resource/a.Name of group in
// a.Namespace and answers in a, as of now.
func askUpdate(ctx context.Context, c client.Client, now time.Time, id delivery.Identity, a delivery.WorkloadAccess, group string) (delivery.WorkloadAccess, error) {
	a.Source = delivery.AccessBySubjectReview
	sar := &authorizationv1.SubjectAccessReview{Spec: authorizationv1.SubjectAccessReviewSpec{
		User: id.User, Groups: id.Groups,
		ResourceAttributes: &authorizationv1.ResourceAttributes{Namespace: a.Namespace, Verb: "update", Group: group, Resource: a.Resource, Name: a.Name},
	}}
	ctx, cancel := context.WithTimeout(ctx, accessTimeout)
	defer cancel()
	if err := c.Create(ctx, sar); err != nil {
		a.Unverified = "the SubjectAccessReview failed: " + err.Error()
		return a, err
	}
	// An authorizer that errored may have allowed: a refusal that carries an
	// evaluation error is no answer.
	if !sar.Status.Allowed && sar.Status.EvaluationError != "" {
		a.Unverified = "the SubjectAccessReview could not be evaluated: " + sar.Status.EvaluationError
		return a, nil
	}
	a.Allowed, a.At = sar.Status.Allowed, ts(now)
	return a, nil
}
