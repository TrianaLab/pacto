/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/delivery"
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

// sweep deletes u when the adapter itself wrote its LabelExpires and its
// deletion policy, the label is not after now and u composes no wrapped
// workload. Anyone with patch on u can add or change a label; the field
// manager that owns it is what says the adapter marked u a sandbox. A live
// test composite of the Pacto catalog (liveTest) is deleted too, at its
// expires or adapterkit.LiveTTL after it was created, whichever is first.
func (r *Runner) sweep(ctx context.Context, ri dynamic.NamespaceableResourceInterface, u *unstructured.Unstructured, now time.Time) {
	log := r.Log.WithValues("resource", u.GetNamespace()+"/"+u.GetName())
	live := liveTest(u)
	if !live && (!ownsField(u, "f:labels", "f:"+LabelExpires) || !ownsField(u, "f:annotations", "f:"+AnnotationDeletionPolicy)) {
		return // another writer's label or policy: never ours to delete
	}
	at, err := time.Parse(expiresLayout, u.GetLabels()[LabelExpires])
	if err != nil {
		log.Info("sandbox instance not deleted: its expires label is unreadable", "expires", u.GetLabels()[LabelExpires])
		return
	}
	if limit := u.GetCreationTimestamp().Add(adapterkit.LiveTTL); live && limit.Before(at) {
		at = limit // a person's expires never outlives the live test's lifetime
	}
	if at.After(now) {
		return
	}
	var opts metav1.DeleteOptions
	if !live {
		var refuse string
		if opts, refuse = DeleteOptions(u, delivery.ProvisionChange{DeletionPolicy: u.GetAnnotations()[AnnotationDeletionPolicy]}); refuse != "" {
			log.Info("expired sandbox instance not deleted", "why", refuse)
			return
		}
	}
	// A sandbox is never a wrap: a wrapped workload ran before Pacto and
	// outlives it, so the sweep leaves it alone.
	if wrapped, err := r.wrapped(ctx, u); err != nil || wrapped {
		log.Info("expired instance not deleted: it composes a wrapped workload or its composed resources are unreadable", "error", err)
		return
	}
	if err := ri.Namespace(u.GetNamespace()).Delete(ctx, u.GetName(), opts); err != nil && !apierrors.IsNotFound(err) {
		log.Error(err, "expired sandbox instance not deleted; retrying on the next tick")
		return
	}
	log.Info("deleted an expired sandbox instance", "expired", at)
}

// liveTest reports whether u is the composite of a person's pacto block test
// --live in the Pacto catalog group: there the composite-writes admission
// policy lets only a live tester create one, labelled so, and nobody change
// one, so the labels say what it is. Outside the group anyone may label an
// object so, and the sweep leaves it to the live leg's own delete.
func liveTest(u *unstructured.Unstructured) bool {
	group, _, _ := strings.Cut(u.GetAPIVersion(), "/")
	return group == pactoInstallationGroup && strings.HasPrefix(u.GetName(), adapterkit.LiveNamePrefix) && u.GetLabels()[adapterkit.LabelLiveTest] == "true"
}

// ownsField reports whether the adapter's own managedFields entry owns the
// metadata field at path (fieldsV1 keys under f:metadata).
func ownsField(u *unstructured.Unstructured, path ...string) bool {
	for _, f := range u.GetManagedFields() {
		if f.Manager != FieldManager || f.FieldsV1 == nil {
			continue
		}
		var node map[string]any
		if json.Unmarshal(f.FieldsV1.GetRawBytes(), &node) != nil {
			continue
		}
		if _, ok, _ := unstructured.NestedFieldNoCopy(node, append([]string{"f:metadata"}, path...)...); ok {
			return true
		}
	}
	return false
}
