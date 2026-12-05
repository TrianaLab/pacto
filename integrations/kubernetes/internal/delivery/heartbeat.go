package delivery

import (
	"context"
	"time"

	coordinationv1 "k8s.io/api/coordination/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/component"
	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// Heartbeat renews the Lease delivery.HeartbeatLease in Namespace every
// Every, for Duration, so readers can tell the promoter stopped
// (delivery.PromoterSeen). It reads through Reader, the manager's API reader:
// a typed Lease Get on the cached client would start a cluster-wide Lease
// informer the promoter's Role forbids, the Get would never return and every
// reader would see a running promoter as paused. It writes through Writer.
// It defines no NeedLeaderElection, so the manager runs it on the elected
// promoter only, and on every promoter under leaderElect=false.
type Heartbeat struct {
	Reader          client.Reader
	Writer          client.Writer
	Namespace       string
	Holder          string
	Every, Duration time.Duration
	Now             func() time.Time
}

// Start renews the heartbeat until ctx ends. A failed write is logged and
// retried on the next tick: it never stops the promoter.
func (h *Heartbeat) Start(ctx context.Context) error {
	beat := func(ctx context.Context) {
		if err := h.beat(ctx); err != nil {
			log.FromContext(ctx).Error(err, "renewing the delivery heartbeat failed; retrying", "lease", h.Namespace+"/"+delivery.HeartbeatLease)
		}
	}
	beat(ctx)
	component.Every(ctx, h.Every, nil, nil, beat)
	return nil
}

// beat creates the Lease when it is missing and renews it otherwise.
func (h *Heartbeat) beat(ctx context.Context) error {
	now, secs := metav1.NewMicroTime(h.Now()), int32(h.Duration/time.Second)
	lease := &coordinationv1.Lease{}
	err := h.Reader.Get(ctx, types.NamespacedName{Namespace: h.Namespace, Name: delivery.HeartbeatLease}, lease)
	if apierrors.IsNotFound(err) {
		lease = &coordinationv1.Lease{ObjectMeta: metav1.ObjectMeta{Namespace: h.Namespace, Name: delivery.HeartbeatLease}}
		lease.Spec = coordinationv1.LeaseSpec{HolderIdentity: &h.Holder, LeaseDurationSeconds: &secs, RenewTime: &now}
		return h.Writer.Create(ctx, lease)
	}
	if err != nil {
		return err
	}
	lease.Spec.HolderIdentity, lease.Spec.LeaseDurationSeconds, lease.Spec.RenewTime = &h.Holder, &secs, &now
	return h.Writer.Update(ctx, lease)
}
