package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v4/internal/app"
	pactomcp "github.com/trianalab/pacto/v4/internal/mcp"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

func TestDashboardBadgesFlagRejectsBadEntry(t *testing.T) {
	isolateHost(t)
	dir := t.TempDir()
	writeBundle(t, dir, "svc")
	_, err := runDashboard(t, app.NewService(nil, nil), viper.New(), dir, "--port", "0", "--badges", "team:billing,group:ops")
	if err == nil || !strings.Contains(err.Error(), `"group:ops"`) {
		t.Fatalf("err = %v", err)
	}
	if _, err := runDashboard(t, app.NewService(nil, nil), viper.New(), dir, "--port", "0", "--badges", "team:billing", "--badges", "service:svc"); err != nil {
		t.Fatalf("good entries: %v", err)
	}
}

// dashboardRepositories is the dashboard's repository listing over q with
// the run records read reads.
func dashboardRepositories(t *testing.T, q *fleet.Query, path string) fleet.EntityList {
	t.Helper()
	read, _ := dashboardStats(statsFlagCmd(t, "--stats-registry", path), app.NewService(nil, nil))
	srv := dashboard.NewServer(dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }, Stats: read, Now: statsNow})
	rec := httptest.NewRecorder()
	srv.APIHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/fleet/entities?kinds=repository", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	return decodeEntityList(t, rec.Body.String())
}

// planStates is each repository of l with its caller and plan.
func planStates(l fleet.EntityList) map[string]fleet.RepositoryFacts {
	out := map[string]fleet.RepositoryFacts{}
	for _, e := range l.Entities {
		out[e.Key] = fleet.RepositoryFacts{Caller: e.RepositoryFacts.Caller, Plan: e.RepositoryFacts.Plan, Gap: e.RepositoryFacts.Gap}
	}
	return out
}

// The dashboard lists the repositories, their callers and last plans that
// pacto fleet repositories lists from the same fleet and stats repository.
func TestDashboardRepositoriesMatchCLI(t *testing.T) {
	q := repoTestFleet(t)
	withRepoTestFleet(t, q)
	path := statsRegistryOf(t, true, paymentsRun())
	out, _, err := runRoot(t, defaultDeps(), nil, "fleet", "repositories", "--stats-read-registry", path, "--output-format", "json")
	if err != nil {
		t.Fatal(err)
	}
	cli, dash := decodeEntityList(t, out), dashboardRepositories(t, q, path)
	if cli.Total != dash.Total || !reflect.DeepEqual(planStates(cli), planStates(dash)) || planStates(dash)["github.com/acme/payments"].Plan.State != fleet.PlanClear {
		t.Fatalf("CLI and dashboard differ:\n%+v\n%+v", planStates(cli), planStates(dash))
	}
}

// The dashboard's /mcp, through its Runs hook over the dashboard's reader,
// and /api/fleet/entities?kinds=repository give the same plan states.
func TestDashboardMCPRepositoriesMatchAPI(t *testing.T) {
	q := repoTestFleet(t)
	path := statsRegistryOf(t, true, paymentsRun())
	read, _ := dashboardStats(statsFlagCmd(t, "--stats-registry", path), app.NewService(nil, nil))
	server, err := pactomcp.New("v", pactomcp.Authoring{Remote: true}, pactomcp.Modes{Fleet: &pactomcp.FleetMode{
		Src: func(context.Context) (*fleet.Query, error) { return q, nil }, Opts: pactomcp.FleetOptions{Runs: dashboardRuns(read)}}})
	if err != nil {
		t.Fatal(err)
	}
	text, _ := callText(t, sessionOn(t, server), "pacto_fleet_entities", map[string]any{"kind": "repository"})
	mcp, dash := decodeEntityList(t, text), dashboardRepositories(t, q, path)
	if len(dash.Entities) == 0 || !reflect.DeepEqual(planStates(mcp), planStates(dash)) {
		t.Fatalf("/mcp and the API differ:\n%+v\n%+v", planStates(mcp), planStates(dash))
	}
}
