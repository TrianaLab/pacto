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
	"errors"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/trianalab/pacto/v4/pkg/tick"
)

// DefaultInterval is the periodic re-sync period when the caller sets none.
const DefaultInterval = tick.DefaultInterval

// cycleDeadlines is how many intervals one periodic sync may take before
// its context is cancelled.
const cycleDeadlines = 2

// Run is the manager.Runnable body: sync once, then re-sync every interval
// while the component is enabled. A failed FIRST sync stops the manager,
// because a misconfigured component must not come up looking healthy; every
// later failure is logged and retried on the next tick. Each periodic sync
// has cycleDeadlines intervals: one that hangs is cancelled, logged even when
// it swallows the cancellation, and retried on the next tick, so a stalled
// call never stops the loop. A disabled component syncs exactly once (that
// sync is its cleanup) and then has nothing to poll.
func Run(ctx context.Context, name string, enabled bool, interval time.Duration, sync func(context.Context) error) error {
	if err := sync(ctx); err != nil {
		return fmt.Errorf("initial %s reconciliation failed: %w", name, err)
	}
	if !enabled {
		return nil
	}
	if interval <= 0 {
		interval = DefaultInterval
	}
	budget := cycleDeadlines * interval
	log := logf.FromContext(ctx).WithName(name)
	tick.Every(ctx, interval, nil, nil, func(ctx context.Context) {
		cycle, cancel := context.WithTimeout(ctx, budget)
		defer cancel()
		err := sync(cycle)
		if errors.Is(cycle.Err(), context.DeadlineExceeded) {
			err = errors.Join(fmt.Errorf("%s cycle passed its %s deadline", name, budget), err)
		}
		if err != nil {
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
