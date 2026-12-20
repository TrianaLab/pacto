package main

import (
	"context"
	"fmt"
	"time"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// Logs is what the simulated pod of service writes in ns (cold test 13
// C16): it started, listens on its port and answers its health check every
// 30 s up to now, the newest tail lines, so a temporary environment and a
// service are tried from the dashboard.
func (d *demoDelivery) Logs(_ context.Context, ns, service string, tail int) ([]delivery.PodLog, error) {
	now := d.now().UTC()
	start := now.Add(-10 * time.Minute)
	at := func(t time.Time) string { return t.Format(time.RFC3339) }
	lines := []string{
		at(start) + " INFO starting " + service + " in namespace " + ns,
		at(start.Add(2*time.Second)) + " INFO read its connection details from the environment",
		at(start.Add(3*time.Second)) + " INFO listening on :8080",
	}
	for t := start.Add(30 * time.Second); !t.After(now); t = t.Add(30 * time.Second) {
		lines = append(lines, at(t)+" INFO GET /healthz 200")
	}
	lines = lines[max(0, len(lines)-tail):]
	return []delivery.PodLog{{Pod: fmt.Sprintf("%s-7d9f8-0", service), Lines: lines}}, nil
}
