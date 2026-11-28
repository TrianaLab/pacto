package delivery

import (
	"errors"
	"testing"
	"time"
)

func TestPromoterSeen(t *testing.T) {
	now := time.Date(2026, 11, 25, 12, 10, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { r := now.Add(d); return &r }
	dur := int32(90)
	for _, c := range []struct {
		name   string
		renew  *time.Time
		dur    *int32
		paused bool
		reason string
	}{
		{"fresh", at(-30 * time.Second), &dur, false, PausedRunning},
		{"at the threshold", at(-90 * time.Second), &dur, false, PausedRunning},
		{"stale", at(-6 * time.Minute), &dur, true, PausedPromoterNotSeen},
		{"no renew", nil, &dur, true, PausedPromoterNotSeen},
		{"no duration", at(0), nil, true, PausedPromoterNotSeen},
		{"reader clock behind within the skew", at(4 * time.Second), &dur, false, PausedRunning},
		{"renew in the future", at(6 * time.Second), &dur, true, PausedPromoterUnknown},
	} {
		paused, reason, asOf := PromoterSeen(c.renew, c.dur, now)
		if paused != c.paused || reason != c.reason {
			t.Errorf("%s: paused=%v reason=%s, want %v %s", c.name, paused, reason, c.paused, c.reason)
		}
		if (c.renew == nil || c.dur == nil) != asOf.IsZero() {
			t.Errorf("%s: asOf %v", c.name, asOf)
		}
	}
}

func TestRowPausedReadErrorIsUnknown(t *testing.T) {
	now := time.Date(2026, 11, 25, 12, 10, 0, 0, time.UTC)
	dur := int32(90)
	fresh, stale, future := now.Add(-10*time.Second), now.Add(-6*time.Minute), now.Add(time.Minute)
	reported := StageStatus{Conditions: []Condition{{Type: ConditionDeliveryPaused, Status: "True", Reason: PausedRegistryUnreachable,
		Message: "registry down", LastTransitionTime: "2026-11-25T12:00:00Z"}}}
	running := StageStatus{Conditions: []Condition{{Type: ConditionDeliveryPaused, Status: "False", Reason: PausedRunning}}}
	for _, c := range []struct {
		name   string
		renew  *time.Time
		dur    *int32
		status StageStatus
		err    error
		want   *Paused
	}{
		{"read error", &fresh, &dur, running, errors.New("forbidden"), &Paused{Reason: PausedPromoterUnknown, Message: "Pacto cannot read the promoter heartbeat"}},
		{"stale", &stale, &dur, running, nil, &Paused{Reason: PausedPromoterNotSeen, Message: "promoter not seen for 6m0s", AsOf: "2026-11-25T12:04:00Z"}},
		{"missing", nil, nil, running, nil, &Paused{Reason: PausedPromoterNotSeen,
			Message: "no heartbeat Lease pacto-delivery in the delivery namespace read: the promoter is down, predates the heartbeat or runs in another namespace (--delivery-namespace)"}},
		{"future", &future, &dur, running, nil, &Paused{Reason: PausedPromoterUnknown,
			Message: "the heartbeat is in the future: check this machine's clock", AsOf: "2026-11-25T12:11:00Z"}},
		{"reported", &fresh, &dur, reported, nil, &Paused{Reason: PausedRegistryUnreachable, Message: "registry down", AsOf: "2026-11-25T12:00:00Z"}},
		{"running", &fresh, &dur, running, nil, nil},
		{"no condition", &fresh, &dur, StageStatus{}, nil, nil},
	} {
		got := RowPaused(c.renew, c.dur, now, c.status, c.err)
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestReportedPaused(t *testing.T) {
	if p := ReportedPaused(StageStatus{}, "eu-prod"); p == nil || p.Reason != PausedPromoterUnknown || p.Message != "paused state not reported by eu-prod" {
		t.Fatalf("nothing reported is unknown: %+v", p)
	}
	running := StageStatus{Conditions: []Condition{{Type: ConditionDeliveryPaused, Status: "False", Reason: PausedRunning}}}
	if p := ReportedPaused(running, "eu-prod"); p != nil {
		t.Fatalf("reported running: %+v", p)
	}
	down := StageStatus{Conditions: []Condition{{Type: ConditionDeliveryPaused, Status: "True", Reason: PausedWatchFailed}}}
	if p := ReportedPaused(down, "eu-prod"); p == nil || p.Reason != PausedWatchFailed {
		t.Fatalf("reported paused: %+v", p)
	}
}

func TestRemotePaused(t *testing.T) {
	now, dur := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC), int32(90)
	running := StageStatus{Conditions: []Condition{{Type: ConditionDeliveryPaused, Status: "False", Reason: PausedRunning}}}
	if p := RemotePaused(running, "eu-prod", new(now.Add(-time.Minute)), &dur, now); p != nil {
		t.Fatalf("a freshly heard remote that reports running: %+v", p)
	}
	p := RemotePaused(running, "eu-prod", new(now.Add(-6*time.Minute)), &dur, now)
	if p == nil || p.Reason != PausedPromoterUnknown || p.Message != "not heard from eu-prod since 2026-11-28T11:54:00Z" || p.AsOf != "2026-11-28T11:54:00Z" {
		t.Fatalf("a stale remote is unknown: %+v", p)
	}
	if p := RemotePaused(running, "eu-prod", nil, nil, now); p == nil || p.Message != "not heard from eu-prod" {
		t.Fatalf("a remote never heard from is unknown: %+v", p)
	}
}
