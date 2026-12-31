package main

import (
	"strings"
	"testing"
	"time"
)

// TestDemoLogs: the simulated pod's newest lines, cut to the tail asked for.
func TestDemoLogs(t *testing.T) {
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := d.Logs(t.Context(), "preview-1", "web", 2)
	if err != nil || len(got) != 1 || len(got[0].Lines) != 2 || !strings.HasSuffix(got[0].Lines[1], "GET /healthz 200") {
		t.Fatalf("Logs = %+v, %v", got, err)
	}
	if got, _ = d.Logs(t.Context(), "preview-1", "web", 1000); !strings.Contains(got[0].Lines[0], "starting web in namespace preview-1") {
		t.Fatalf("all: %+v", got)
	}
}
