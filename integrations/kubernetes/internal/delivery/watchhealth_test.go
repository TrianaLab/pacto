package delivery

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	toolscache "k8s.io/client-go/tools/cache"
)

// TestWatchHealthWindow: a failed watch counts from when it failed; a normal
// close or an expired resource version is no failure.
func TestWatchHealthWindow(t *testing.T) {
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	w := &WatchHealth{Now: func() time.Time { return now }}
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvkOCIRepository)
	refl := toolscache.NewReflector(&toolscache.ListWatch{}, u, toolscache.NewStore(toolscache.MetaNamespaceKeyFunc), 0)
	h := w.Handler()
	gone := &apierrors.StatusError{ErrStatus: metav1.Status{Status: metav1.StatusFailure, Reason: metav1.StatusReasonGone}}
	for _, err := range []error{io.EOF, apierrors.NewResourceExpired("too old"), gone} {
		h(context.Background(), refl, err)
	}
	if w.FailedSince(gvkOCIRepository, now.Add(-time.Hour)) {
		t.Fatal("a normal close is no failure")
	}
	h(context.Background(), refl, errors.New("forbidden"))
	if !w.FailedSince(gvkOCIRepository, now) || !w.FailedSince(gvkOCIRepository, now.Add(-time.Minute)) {
		t.Fatal("the failure is within the window")
	}
	if w.FailedSince(gvkOCIRepository, now.Add(time.Second)) {
		t.Fatal("a failure before the window is over")
	}
	if w.FailedSince(schema.GroupVersionKind{Group: "argoproj.io", Version: "v1alpha1", Kind: "Application"}, now.Add(-time.Hour)) {
		t.Fatal("another kind did not fail")
	}
	var none *WatchHealth
	if none.FailedSince(gvkOCIRepository, time.Time{}) {
		t.Fatal("a nil WatchHealth knows of no failure")
	}
}
