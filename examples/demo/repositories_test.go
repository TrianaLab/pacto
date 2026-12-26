package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestDemoRepositories: the demo's API lists a repository on the retired
// pacto-actions, one whose own workflow publishes, and one adoption gap,
// joins the story's CI runs to their repositories, and serves a badge for
// the service its opt-in covers.
func TestDemoRepositories(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	runs, err := demoStats(time.Now(), nil)
	if err != nil {
		t.Fatal(err)
	}
	h := demoHandler(dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }, Stats: runs, Badges: demoBadges})
	byKey, gaps := demoRepositories(t, h)
	checkDemoCallers(t, byKey)
	if f := byKey["github.com/trianalab/ledger-export"]; f == nil || !f.Gap || f.Provenance != "inferred" || gaps < 1 {
		t.Errorf("ledger-export is not an inferred gap (%d gaps): %+v", gaps, f)
	}
	if f := byKey["github.com/trianalab/payments"]; f == nil || f.Plan.State != fleet.PlanBlocked || f.Plan.Ref != story.CIRef || f.Plan.JoinedBy != "repository" {
		t.Errorf("story payments plan = %+v, want blocked on %s joined by repository", f, story.CIRef)
	}
	if code, body := demoBadge(h, "fraud-service"); code != http.StatusOK || (!strings.Contains(body, ">checked<") && !strings.Contains(body, ">unknown<")) {
		t.Errorf("opted-in badge = %d %s", code, body)
	}
	if code, _ := demoBadge(h, "ledger-export"); code != http.StatusNotFound {
		t.Errorf("a service no entry opts in got %d, want 404", code)
	}
}

// checkDemoCallers: the demo shows each caller a repository can have.
func checkDemoCallers(t *testing.T, byKey map[string]*fleet.RepositoryFacts) {
	t.Helper()
	for key, want := range map[string]string{
		"github.com/trianalab/payments-service": fleet.CallerOld,
		"github.com/trianalab/orders-service":   fleet.CallerWorkflow,
		"github.com/trianalab/ledger-export":    fleet.CallerNone,
	} {
		if f := byKey[key]; f == nil || f.Caller != want {
			t.Errorf("%s facts = %+v, want caller %s", key, f, want)
		}
	}
}

// demoRepositories is every repository h lists, by key, and how many are
// adoption gaps (the served todo.repositories).
func demoRepositories(t *testing.T, h http.Handler) (map[string]*fleet.RepositoryFacts, int) {
	t.Helper()
	var list fleet.EntityList
	if code := call(t, h, http.MethodGet, "/api/fleet/entities?kinds=repository&limit=100", "", &list); code != http.StatusOK || list.Aggregate.Repositories == nil {
		t.Fatalf("entities: %d", code)
	}
	byKey := map[string]*fleet.RepositoryFacts{}
	for _, e := range list.Entities {
		byKey[e.Key] = e.RepositoryFacts
	}
	var ans struct {
		Facts []struct {
			Total int `json:"total"`
		} `json:"facts"`
	}
	if code := call(t, h, http.MethodGet, "/api/facts?keys=todo.repositories", "", &ans); code != http.StatusOK || len(ans.Facts) != 1 {
		t.Fatalf("facts: %d", code)
	}
	return byKey, ans.Facts[0].Total
}

// demoBadge is h's completeness badge of service: its status, and its SVG
// when it serves one.
func demoBadge(h http.Handler, service string) (int, string) {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/badge/"+service+"/completeness.svg", nil))
	if rec.Header().Get("Content-Type") != "image/svg+xml" {
		return rec.Code, ""
	}
	return rec.Code, rec.Body.String()
}
