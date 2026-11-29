/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"context"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// sweepExpired deletes every sandbox instance object the adapter wrote whose
// LabelExpires is past, as its deletion policy says. It runs on the first
// tick and every one after; a failure is logged and retried on the next.
// ponytail: every expiring object is listed on every tick, like
// observeWraps; watch them if a cluster holds more than a few hundred.
func (r *Runner) sweepExpired(ctx context.Context) {
	xrds, err := r.xrds(ctx)
	if err != nil {
		r.Log.Error(err, "expired sandbox instances not deleted; retrying on the next tick")
		return
	}
	now := r.now()
	for i := range xrds {
		f, err := formOfXRD(&xrds[i])
		if err != nil {
			continue
		}
		ri := r.Dynamic.Resource(f.gvr)
		list, err := ri.List(ctx, metav1.ListOptions{LabelSelector: LabelExpires})
		if err != nil {
			r.Log.Error(err, "expired sandbox instances not deleted; retrying on the next tick", "kind", f.kind)
			continue
		}
		for j := range list.Items {
			r.sweep(ctx, ri, &list.Items[j], now)
		}
	}
}

// sweep deletes u when the adapter wrote it and its LabelExpires is not after
// now.
func (r *Runner) sweep(ctx context.Context, ri dynamic.NamespaceableResourceInterface, u *unstructured.Unstructured, now time.Time) {
	log := r.Log.WithValues("resource", u.GetNamespace()+"/"+u.GetName())
	if !ownManager(u) {
		return // another writer's label: never ours to delete
	}
	at, err := time.Parse(expiresLayout, u.GetLabels()[LabelExpires])
	if err != nil {
		log.Info("sandbox instance not deleted: its expires label is unreadable", "expires", u.GetLabels()[LabelExpires])
		return
	}
	if at.After(now) {
		return
	}
	opts, refuse := DeleteOptions(u, delivery.ProvisionChange{DeletionPolicy: u.GetAnnotations()[AnnotationDeletionPolicy]})
	if refuse != "" {
		log.Info("expired sandbox instance not deleted", "why", refuse)
		return
	}
	if err := ri.Namespace(u.GetNamespace()).Delete(ctx, u.GetName(), opts); err != nil && !apierrors.IsNotFound(err) {
		log.Error(err, "expired sandbox instance not deleted; retrying on the next tick")
		return
	}
	log.Info("deleted an expired sandbox instance", "expired", at)
}
