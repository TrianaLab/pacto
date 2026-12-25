package main

import (
	"testing"
	"time"
)

// TestStatusBookRunningDatesOnlyRunningReports (R11-04 item 4): a late
// approval of an older running version never re-dates it past the newer one.
func TestStatusBookRunningDatesOnlyRunningReports(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	var b statusBook
	b.advance(statusKey{"pay", "1.0.0", "prod"}, statusEvent{Phase: statusRunning, Ref: "r1", At: t0})
	b.advance(statusKey{"pay", "2.0.0", "prod"}, statusEvent{Phase: statusRunning, Ref: "r2", At: t0.Add(time.Hour)})
	// a late approval of 1.0.0 keeps its record running and appends its event
	b.advance(statusKey{"pay", "1.0.0", "prod"}, statusEvent{Phase: statusApproved, By: "alice", At: t0.Add(2 * time.Hour)})
	if got := b.running()["prod/pay"]; got != "r2" {
		t.Fatalf("prod runs %q after a late approval of 1.0.0, want r2 (the newest running report)", got)
	}
}

// TestStatusBookDropForgetsARetiredVersion: retire drops the version's records,
// so no environment still runs it.
func TestStatusBookDropForgetsARetiredVersion(t *testing.T) {
	var b statusBook
	b.advance(statusKey{"pay", "1.0.0", ""}, statusEvent{Phase: statusPublished, Ref: "r1", At: time.Now()})
	b.advance(statusKey{"pay", "1.0.0", "prod"}, statusEvent{Phase: statusRunning, Ref: "r1", At: time.Now()})
	b.drop("pay", "1.0.0")
	if _, ok := b.running()["prod/pay"]; ok {
		t.Fatal("prod still runs a retired version")
	}
	if _, ok := b.of("pay", "1.0.0", ""); ok {
		t.Fatal("the retired version keeps its publish record")
	}
}
