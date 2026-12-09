// Package tick is the one periodic loop the operator's runnables, the
// Crossplane adapter and the producer installer share.
package tick

import (
	"context"
	"time"
)

// DefaultInterval is the period of a loop whose caller sets none.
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
