/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// SeenKey is the state ConfigMap key that holds the objects the adapter
// reports on, so a restart still finds the ones deleted while it was down.
// ponytail: one JSON value of about 300 bytes an object, so a ConfigMap's
// 1 MiB holds some 3000; a failed write is logged, never dropped silently.
const SeenKey = "seen"

// GoneReason is the reason of the Deleting report about an object deleted
// outside Pacto.
const GoneReason = "the resource no longer exists on the cluster"

// seenObject is an object observeApplied reports on, as much of it as
// reporting it gone needs: where to read it and what its reports are about.
type seenObject struct {
	Group         string `json:"group,omitempty"`
	Version       string `json:"version"`
	Resource      string `json:"resource"`
	Kind          string `json:"kind"`
	Seq           int64  `json:"seq,omitempty"`
	Revision      string `json:"revision"`
	Environment   string `json:"environment,omitempty"`
	Configuration string `json:"configuration"`
	Provider      string `json:"provider"`
}

// seenOf is what the adapter keeps of obj, an object of f it reports on.
func seenOf(f form, obj *unstructured.Unstructured) seenObject {
	p, c := wrapContext(obj)
	return seenObject{Group: f.gvr.Group, Version: f.gvr.Version, Resource: f.gvr.Resource, Kind: f.kind,
		Seq: p.Seq, Revision: p.Revision, Environment: p.Environment, Configuration: c.Configuration, Provider: provider(c)}
}

// loadSeen reads the objects the adapter reports on from its state, once:
// nil, and false, while the state cannot be read, so nothing is remembered
// or found gone that tick. An unreadable value is logged and starts afresh.
func (r *Runner) loadSeen(ctx context.Context) bool {
	if r.seen != nil {
		return true
	}
	cm, err := r.state(ctx)
	if err != nil {
		r.Log.Error(err, "objects deleted outside Pacto not looked for; retrying on the next tick")
		return false
	}
	seen := map[string]seenObject{}
	if v, ok := cm.Data[SeenKey]; ok && json.Unmarshal([]byte(v), &seen) != nil {
		r.Log.Error(nil, "the adapter state holds no readable list of the objects it reports on; it starts afresh, so an object deleted before now is not reported gone")
		seen = map[string]seenObject{}
	}
	r.seen, r.seenSaved = seen, maps.Clone(seen)
	return true
}

// forget stops reporting the object at key gone: Pacto deletes it and
// reports Deleting itself.
func (r *Runner) forget(ctx context.Context, key string) {
	if r.loadSeen(ctx) {
		delete(r.seen, key)
	}
}

// reportGone reports Deleting, about the revision it served, every object
// the adapter reports on that listed left out and the cluster no longer
// has: deleted outside Pacto (a Pacto delete forgets it first). One that
// still exists, unlabelled, or that cannot be read is never called gone:
// what the adapter cannot observe it does not contradict.
func (r *Runner) reportGone(ctx context.Context, listed map[string]bool) {
	for _, key := range slices.Sorted(maps.Keys(r.seen)) {
		if listed[key] {
			continue
		}
		s := r.seen[key]
		ns, name, _ := strings.Cut(key, "/")
		gvr := schema.GroupVersionResource{Group: s.Group, Version: s.Version, Resource: s.Resource}
		_, err := r.Dynamic.Resource(gvr).Namespace(ns).Get(ctx, name, metav1.GetOptions{})
		if !apierrors.IsNotFound(err) {
			if err != nil {
				r.Log.Error(err, "whether an object still exists is unknown; reading it again on the next tick", "resource", key)
			}
			continue
		}
		delete(r.seen, key)
		delete(r.applied, key)
		p := delivery.ProvisionIntent{Seq: s.Seq, Revision: s.Revision, Environment: s.Environment}
		c := delivery.ProvisionIntentChange{ProvisionChange: delivery.ProvisionChange{Configuration: s.Configuration,
			Offering: s.Provider, Namespace: ns, Name: name}}
		r.Log.Info("an object the adapter reported on was deleted outside Pacto", "resource", key)
		r.report(p, c, outcome{phase: evidence.PhaseDeleting, ref: fleet.ManagedObjectRef(s.Kind, ns, name), reason: GoneReason})
	}
}

// saveSeen records the objects the adapter reports on in its state when they
// changed. A failure is logged and recorded on the next tick.
func (r *Runner) saveSeen(ctx context.Context) {
	if maps.Equal(r.seen, r.seenSaved) {
		return
	}
	cm, err := r.state(ctx)
	if err != nil {
		r.Log.Error(err, "the objects the adapter reports on not recorded; retrying on the next tick")
		return
	}
	if cm.Data == nil {
		cm.Data = map[string]string{}
	}
	b, _ := json.Marshal(r.seen) // strings and ints always encode
	cm.Data[SeenKey] = string(b)
	if err := r.Client.Update(ctx, cm); err != nil {
		r.Log.Error(err, "the objects the adapter reports on not recorded; retrying on the next tick")
		return
	}
	r.seenSaved = maps.Clone(r.seen)
}
