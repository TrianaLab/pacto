package main

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
)

// TestDemoTemporaryEnvironmentPublishes (audit r2 V05, RC47): the intent New
// environment sends for a temporary environment, with its expiry and owner,
// plans and publishes in the demo as on a live host, and its Change (a new
// expiry) plans on the revision that declares it: every form sends an
// intent the planner accepts, never "Do it from a terminal".
func TestDemoTemporaryEnvironmentPublishes(t *testing.T) {
	h, _ := reachDemo(t)
	const svc = "payments-webhooks"
	add := dashboard.BlockChangeInput{Kind: "service", Name: svc, Edit: map[string]any{"add_environments": []any{map[string]any{
		"name": "pr-7", "noFile": true, "lifetime": "temporary", "expires": "2099-01-01T00:00:00Z", "owner": map[string]any{"team": "payments"}}}}}
	var plan struct{ Declarations string }
	post(t, h, "/api/block/plan", add, &plan)
	if !strings.Contains(plan.Declarations, "name: pr-7") || !strings.Contains(plan.Declarations, "lifetime: temporary") || !strings.Contains(plan.Declarations, "team: payments") {
		t.Fatalf("the planned environments: %s", plan.Declarations)
	}
	if v := publishChange(t, h, add); v == "" {
		t.Fatal("published no version")
	}
	publishChange(t, h, dashboard.BlockChangeInput{Kind: "service", Name: svc, Edit: map[string]any{"set_environment_expires": []any{map[string]any{"name": "pr-7", "expires": "2099-02-01T00:00:00Z"}}}})
}
