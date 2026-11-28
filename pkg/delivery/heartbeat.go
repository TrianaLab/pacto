package delivery

import (
	"time"
)

// HeartbeatLease is the coordination.k8s.io Lease the promoter renews in its
// namespace whether or not it elects a leader. Readers age it with
// PromoterSeen: the writer's leaseDurationSeconds is the threshold, so no
// reader constant can drift from it.
const HeartbeatLease = "pacto-delivery"

// heartbeatSkew is how far in the reader's future a renewTime may be before
// the reader stops trusting its own clock.
const heartbeatSkew = 5 * time.Second

// PromoterSeen says whether the heartbeat renewed at renew for durationSeconds
// shows a promoter that has stopped, why, and as of when it was last seen. A
// missing renew or duration reads PromoterNotSeen with a zero asOf. A renew
// more than heartbeatSkew after now reads PromoterUnknown, so a reader whose
// clock runs behind never sees a dead promoter as fresh. Unknown is never
// running.
func PromoterSeen(renew *time.Time, durationSeconds *int32, now time.Time) (paused bool, reason string, asOf time.Time) {
	if renew == nil || durationSeconds == nil {
		return true, PausedPromoterNotSeen, time.Time{}
	}
	switch {
	case renew.Sub(now) > heartbeatSkew:
		return true, PausedPromoterUnknown, *renew
	case now.After(renew.Add(time.Duration(*durationSeconds) * time.Second)):
		return true, PausedPromoterNotSeen, *renew
	}
	return false, PausedRunning, *renew
}

// PausedOf is the pause the promoter reported on the Stage (DeliveryPaused
// True), nil when it reported none.
func PausedOf(st StageStatus) *Paused {
	c := conditionOf(st, ConditionDeliveryPaused)
	if c == nil || c.Status != "True" {
		return nil
	}
	return &Paused{Reason: c.Reason, Message: c.Message, AsOf: c.LastTransitionTime}
}

// RowPaused is the pause a row shows, nil while the promoter acts: the
// heartbeat (renew, duration, aged at now) first, because a promoter that is
// down cannot write its own status, then the condition it reported. A
// heartbeat that could not be read (readErr) is PromoterUnknown, never
// running. The app and the dashboard share it.
func RowPaused(renew *time.Time, durationSeconds *int32, now time.Time, status StageStatus, readErr error) *Paused {
	if readErr != nil {
		return &Paused{Reason: PausedPromoterUnknown, Message: "Pacto cannot read the promoter heartbeat"}
	}
	paused, reason, asOf := PromoterSeen(renew, durationSeconds, now)
	if !paused {
		return PausedOf(status)
	}
	p := &Paused{Reason: reason}
	switch {
	case reason == PausedPromoterUnknown:
		p.Message = "the heartbeat is in the future: check this machine's clock"
	case asOf.IsZero():
		// ponytail: NotFound cannot tell a stopped promoter from an older one or
		// another namespace, so the message names all three.
		p.Message = "no heartbeat Lease " + HeartbeatLease + " in the delivery namespace read: the promoter is down, predates the heartbeat or runs in another namespace (--delivery-namespace)"
	default:
		p.Message = "promoter not seen for " + now.Sub(asOf).Round(time.Second).String()
	}
	if !asOf.IsZero() {
		p.AsOf = asOf.UTC().Format(time.RFC3339)
	}
	return p
}

// ReportedPaused is the pause a Stage of another cluster shows: only what
// that cluster's promoter reported on it (DeliveryPaused), never the reader's
// own heartbeat, which says nothing about that promoter. A Stage that reports
// no DeliveryPaused is PromoterUnknown, never running.
func ReportedPaused(status StageStatus, cluster string) *Paused {
	if conditionOf(status, ConditionDeliveryPaused) == nil {
		return &Paused{Reason: PausedPromoterUnknown, Message: "paused state not reported by " + cluster}
	}
	return PausedOf(status)
}

// RemotePaused is the pause a Stage of another cluster shows, judged by when
// Pacto last heard from that cluster's promoter (lastSeen, held for
// durationSeconds, the same threshold PromoterSeen ages the local heartbeat
// by): past it, or never heard, it is PromoterUnknown whatever the Stage
// last reported, because a promoter that is down cannot clear its own
// "running". Within it, the Stage reads what it reported (ReportedPaused).
func RemotePaused(status StageStatus, cluster string, lastSeen *time.Time, durationSeconds *int32, now time.Time) *Paused {
	paused, _, asOf := PromoterSeen(lastSeen, durationSeconds, now)
	if !paused {
		return ReportedPaused(status, cluster)
	}
	if asOf.IsZero() {
		return &Paused{Reason: PausedPromoterUnknown, Message: "not heard from " + cluster}
	}
	at := asOf.UTC().Format(time.RFC3339)
	return &Paused{Reason: PausedPromoterUnknown, Message: "not heard from " + cluster + " since " + at, AsOf: at}
}
