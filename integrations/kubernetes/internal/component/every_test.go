package component

import (
	"context"
	"testing"
	"time"
)

// TestEvery (452-R1, operator-06) is the one loop seam's tick test: fn runs
// on each tick and each wake, never first, and stops with ctx.
func TestEvery(t *testing.T) {
	ticks, wake, ran := make(chan time.Time), make(chan struct{}), make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	var asked time.Duration
	done := make(chan struct{})
	go func() {
		Every(ctx, time.Minute, func(d time.Duration) <-chan time.Time { asked = d; return ticks }, wake,
			func(context.Context) { ran <- struct{}{} })
		close(done)
	}()
	select {
	case <-ran:
		t.Fatal("fn ran before the first tick")
	case <-time.After(20 * time.Millisecond):
	}
	ticks <- time.Now()
	<-ran
	wake <- struct{}{}
	<-ran
	cancel()
	<-done
	if asked != time.Minute {
		t.Fatalf("ticker asked for %v", asked)
	}
}

// TestEveryZeroInterval: a zero interval ticks at DefaultInterval, where
// time.NewTicker would panic.
func TestEveryZeroInterval(t *testing.T) {
	var asked time.Duration
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	Every(ctx, 0, func(d time.Duration) <-chan time.Time { asked = d; return nil }, nil, func(context.Context) {})
	if asked != DefaultInterval {
		t.Fatalf("asked %v", asked)
	}
	Every(ctx, 0, nil, nil, func(context.Context) {}) // the real ticker: no panic
}
