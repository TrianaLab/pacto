package delivery

import (
	"context"
	"io"
	"sync"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	toolscache "k8s.io/client-go/tools/cache"
)

// WatchHealth remembers when each watched kind last dropped its watch with
// an error, so a Stage whose applier kind is not watched reads DeliveryPaused
// WatchFailed. Its Handler is the manager cache's DefaultWatchErrorHandler.
type WatchHealth struct {
	Now func() time.Time

	mu     sync.Mutex
	failed map[string]time.Time
}

// Handler records a failed watch by the reflector's type (the GVK string of
// an unstructured watch), then logs it as client-go does. A normal close or
// an expired resource version is no failure: the informer relists.
func (w *WatchHealth) Handler() toolscache.WatchErrorHandlerWithContext {
	return func(ctx context.Context, r *toolscache.Reflector, err error) {
		if err != io.EOF && !apierrors.IsResourceExpired(err) && !apierrors.IsGone(err) {
			w.mu.Lock()
			if w.failed == nil {
				w.failed = map[string]time.Time{}
			}
			w.failed[r.TypeDescription()] = w.Now()
			w.mu.Unlock()
		}
		toolscache.DefaultWatchErrorHandler(ctx, r, err)
	}
}

// FailedSince says whether the watch of gvk failed at or after since. A nil
// WatchHealth knows of no failure.
func (w *WatchHealth) FailedSince(gvk schema.GroupVersionKind, since time.Time) bool {
	if w == nil {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	at, ok := w.failed[gvk.String()]
	return ok && !at.Before(since)
}
