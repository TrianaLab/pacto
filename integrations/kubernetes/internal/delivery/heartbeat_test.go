package delivery

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	coordinationv1 "k8s.io/api/coordination/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/trianalab/pacto/v4/pkg/delivery"
)

func heartbeatOf(c client.Client, now *time.Time) *Heartbeat {
	return &Heartbeat{Reader: c, Writer: c, Namespace: "pacto-delivery", Holder: "promoter-0", Every: time.Millisecond,
		Duration: 90 * time.Second, Now: func() time.Time { return *now }}
}

func leaseOf(t *testing.T, c client.Client) *coordinationv1.Lease {
	t.Helper()
	l := &coordinationv1.Lease{}
	must(t, c.Get(context.Background(), types.NamespacedName{Namespace: "pacto-delivery", Name: delivery.HeartbeatLease}, l))
	return l
}

// TestHeartbeatRenews: the first beat creates the Lease, the next renews it,
// and readers age it with the writer's duration.
func TestHeartbeatRenews(t *testing.T) {
	c := fake.NewClientBuilder().WithScheme(newScheme()).Build()
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	h := heartbeatOf(c, &now)
	must(t, h.beat(context.Background()))
	l := leaseOf(t, c)
	if *l.Spec.HolderIdentity != "promoter-0" || *l.Spec.LeaseDurationSeconds != 90 || !l.Spec.RenewTime.Time.Equal(now) {
		t.Fatalf("created %+v", l.Spec)
	}
	now = now.Add(30 * time.Second)
	must(t, h.beat(context.Background()))
	l = leaseOf(t, c)
	if !l.Spec.RenewTime.Time.Equal(now) {
		t.Fatalf("renewed %+v", l.Spec)
	}
	if paused, _, _ := delivery.PromoterSeen(&l.Spec.RenewTime.Time, l.Spec.LeaseDurationSeconds, now.Add(time.Minute)); paused {
		t.Fatal("a renewed heartbeat reads running")
	}
}

// recordingReader records every Get; the heartbeat reads only through it.
type recordingReader struct {
	client.Reader
	mu   sync.Mutex
	gets int
	err  error
}

func (r *recordingReader) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	r.mu.Lock()
	r.gets++
	r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	return r.Reader.Get(ctx, key, obj, opts...)
}

// cachedWriter is the manager client: a Get on it would start a Lease
// informer, so the test fails on any.
type cachedWriter struct {
	client.Client
	t      *testing.T
	cancel context.CancelFunc
	writes int
	fail   bool
}

func (w *cachedWriter) Get(context.Context, client.ObjectKey, client.Object, ...client.GetOption) error {
	w.t.Fatal("the heartbeat read the cached client")
	return nil
}

func (w *cachedWriter) Update(ctx context.Context, obj client.Object, opts ...client.UpdateOption) error {
	w.writes++
	if w.writes >= 2 {
		w.cancel()
	}
	if w.fail {
		return errors.New("forbidden")
	}
	return w.Client.Update(ctx, obj, opts...)
}

// TestHeartbeatReadsThroughAPIReader: Start reads through the API reader,
// never the cached client, and a failed write is retried without stopping.
func TestHeartbeatReadsThroughAPIReader(t *testing.T) {
	base := fake.NewClientBuilder().WithScheme(newScheme()).Build()
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reader := &recordingReader{Reader: base}
	w := &cachedWriter{Client: base, t: t, cancel: cancel, fail: true}
	h := heartbeatOf(base, &now)
	h.Reader, h.Writer = reader, w
	must(t, h.beat(ctx)) // creates
	if err := h.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if reader.gets < 3 || w.writes < 2 {
		t.Fatalf("gets %d writes %d", reader.gets, w.writes)
	}
	reader.err = errors.New("unreachable")
	if h.beat(context.Background()) == nil {
		t.Fatal("a failed read surfaces")
	}
}
