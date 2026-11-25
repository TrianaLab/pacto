package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestDemoFeed: the demo's feed lists its delivery changes, each with a
// full date, and says it remembers snapshot changes only since it started.
func TestDemoFeed(t *testing.T) {
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(demoFleet(t))
	started := time.Now().Add(-time.Second)
	opts := dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }}
	d.wire(&opts)
	h := demoHandler(opts)
	var feed dashboard.FeedAnswer
	if code := call(t, h, "GET", "/api/fleet/feed?window=7d", "", &feed); code != 200 {
		t.Fatalf("feed: %d", code)
	}
	t.Logf("since %v complete %v counts %v", feed.Since, feed.Complete, feed.Counts)
	for _, e := range feed.Events {
		t.Logf("%s %s %s", e.At.Format(time.RFC3339), e.Type, e.Text)
	}
	if feed.Complete || feed.Since.Before(started) || feed.Counts[dashboard.FeedPromotion] == 0 {
		t.Fatalf("feed %+v", feed)
	}
	for _, e := range feed.Events {
		if e.At.IsZero() || !strings.Contains(e.At.Format(time.RFC3339), "T") {
			t.Errorf("undated %+v", e)
		}
	}
}
