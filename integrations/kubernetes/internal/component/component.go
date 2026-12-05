/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package component holds the lifecycle shared by the operator's optional
// sub-components (the dashboard, the Evidence Server and the node agent).
//
// Each is registered with mgr.Add as a plain manager.Runnable, not as a
// controller: nothing ever calls them through reconcile.Reconciler and nothing
// reads a ctrl.Result back, so a sync either succeeds or returns an error the
// loop below logs. Each had written that loop and the ownership-checked delete
// for itself, in copies already drifted in their log lines. None creates a
// namespace: the dashboard and the Evidence Server run in the operator's own,
// and the chart creates the node agent's.
package component

import (
	"context"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
)

// DefaultInterval is the periodic re-sync period when the caller sets none.
const DefaultInterval = 5 * time.Minute

// Ticker is a loop's tick seam: it returns the channel that ticks every
// interval. Nil is a real ticker; a test passes its own channel.
type Ticker func(interval time.Duration) <-chan time.Time

// Every runs fn on every tick of interval until ctx ends, and whenever wake
// fires (a nil wake never does). It does not run fn first: a loop that acts
// at start calls fn once itself. A zero or negative interval is
// DefaultInterval, where a bare ticker would panic.
func Every(ctx context.Context, interval time.Duration, tick Ticker, wake <-chan struct{}, fn func(context.Context)) {
	if interval <= 0 {
		interval = DefaultInterval
	}
	if tick == nil {
		t := time.NewTicker(interval)
		defer t.Stop()
		tick = func(time.Duration) <-chan time.Time { return t.C }
	}
	c := tick(interval)
	for {
		select {
		case <-ctx.Done():
			return
		case <-c:
		case <-wake:
		}
		fn(ctx)
	}
}

// Run is the manager.Runnable body: sync once, then re-sync every interval
// while the component is enabled. A failed FIRST sync stops the manager,
// because a misconfigured component must not come up looking healthy; every
// later failure is logged and retried on the next tick. A disabled component
// syncs exactly once (that sync is its cleanup) and then has nothing to poll.
func Run(ctx context.Context, name string, enabled bool, interval time.Duration, sync func(context.Context) error) error {
	if err := sync(ctx); err != nil {
		return fmt.Errorf("initial %s reconciliation failed: %w", name, err)
	}
	if !enabled {
		return nil
	}
	log := logf.FromContext(ctx).WithName(name)
	Every(ctx, interval, nil, nil, func(ctx context.Context) {
		if err := sync(ctx); err != nil {
			log.Error(err, "Periodic reconciliation failed")
		}
	})
	return nil
}

// Resource is one object Prune considers, with a Kind used only for messages.
type Resource struct {
	Kind string
	Obj  client.Object
	Key  client.ObjectKey
}

// Prune deletes the listed resources whose labels owned matches, in the
// order given (callers list them in reverse order of creation).
//
// reader must be UNCACHED: a component that was never enabled was never granted
// list/watch on these kinds, so a cached read would start an informer that can
// never sync and would crashloop the manager. A Forbidden result is skipped for
// the same reason — no RBAC means nothing was ever created here to delete.
func Prune(ctx context.Context, name string, reader client.Reader, deleter client.Writer, owned labels.Selector, resources []Resource) error {
	log := logf.FromContext(ctx).WithName(name)
	for _, res := range resources {
		if err := reader.Get(ctx, res.Key, res.Obj); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			if apierrors.IsForbidden(err) {
				log.V(1).Info("Skipping cleanup; permission not granted (component likely never enabled)",
					"kind", res.Kind, "name", res.Key.Name)
				continue
			}
			return fmt.Errorf("failed to get %s: %w", res.Kind, err)
		}
		if !owned.Matches(labels.Set(res.Obj.GetLabels())) {
			log.V(1).Info("Skipping resource not managed by us", "kind", res.Kind, "name", res.Key.Name)
			continue
		}
		if err := deleter.Delete(ctx, res.Obj, client.PropagationPolicy(metav1.DeletePropagationForeground)); err != nil &&
			!apierrors.IsNotFound(err) {
			return fmt.Errorf("failed to delete %s: %w", res.Kind, err)
		}
		log.Info("Deleted resource", "kind", res.Kind, "name", res.Key.Name)
	}
	return nil
}
