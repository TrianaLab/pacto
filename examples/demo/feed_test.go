package main

import (
	"context"
	"encoding/json"
	"regexp"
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

// TestDemoFeedNothingAfterNow: every event the demo's feed lists happened
// before the moment it is read, and so does every delivery record: a replayed
// story and the organization's week never stamp the future.
func TestDemoFeedNothingAfterNow(t *testing.T) {
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	d.orgDelivery(time.Now())
	d.rollout(func(func()) {})
	q := fleet.NewQuery(demoFleet(t))
	opts := dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }}
	d.wire(&opts)
	var feed dashboard.FeedAnswer
	if code := call(t, demoHandler(opts), "GET", "/api/fleet/feed?window=7d&limit=500", "", &feed); code != 200 {
		t.Fatalf("feed: %d", code)
	}
	now := time.Now()
	for _, path := range []string{"/api/delivery/history", "/api/delivery/inbox", "/api/delivery/inflight"} {
		var raw any
		if code := call(t, demoHandler(opts), "GET", path, "", &raw); code != 200 {
			t.Fatalf("%s: %d", path, code)
		}
		b, _ := json.Marshal(raw)
		for _, m := range stampRE.FindAllString(string(b), -1) {
			if at, err := time.Parse(time.RFC3339, m); err == nil && at.After(now.Add(time.Second)) {
				t.Errorf("%s: %s after now %s", path, m, now.UTC().Format(time.RFC3339))
			}
		}
	}
	for _, e := range feed.Events {
		if e.At.After(now) {
			t.Errorf("after now (%s): %s %s %s", now.Format(time.RFC3339), e.At.Format(time.RFC3339), e.Type, e.Text)
		}
	}
}

var stampRE = regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]\d\d:\d\d)`)
