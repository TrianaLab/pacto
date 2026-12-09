package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestFleetErrorBudgetParity: asked for, a service read on the CLI (pacto
// fleet get --error-budget), over MCP (pacto_fleet_get errorBudget) and on
// the dashboard API (/api/fleet/service?errorBudget=true) carries the same
// error budget per Stage, as the promoter last read it; unasked, none.
func TestFleetErrorBudgetParity(t *testing.T) {
	pct := int64(64)
	d := budgetedDeps(t, &pct)
	local := t.TempDir()
	expect(t, os.MkdirAll(filepath.Join(local, "payments"), 0o755) == nil, "mkdir")
	expect(t, os.WriteFile(filepath.Join(local, "payments", "pacto.yaml"), []byte("pactoVersion: \"2.0\"\nservice:\n  name: payments\n  version: \"1.0.0\"\n"), 0o644) == nil, "write")

	cmd := newFleetCommand(app.NewService(nil, nil), viper.New(), d, nil)
	cmd.SetArgs([]string{"get", "payments", "--local", local, "--error-budget"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	expect(t, cmd.ExecuteContext(context.Background()) == nil, "cli: %s", out.String())
	expect(t, strings.Contains(out.String(), "Error budget (read):") && strings.Contains(out.String(), "prod/payments-prod: 64% left, from prom (prometheus)"), "cli text:\n%s", out.String())
	cli := stageErrorBudgets(d)(context.Background(), "payments")

	srv := mcpReadServer(t, d, map[string]string{"fleet": "true", "local": local})
	text, isErr := callText(t, srv, "pacto_fleet_get", map[string]any{"service": "payments", "errorBudget": true})
	expect(t, !isErr, "mcp: %s", text)
	var mcpView fleet.ServiceView
	expect(t, json.Unmarshal([]byte(text), &mcpView) == nil && mcpView.ErrorBudgets != nil, "mcp view: %s", text)
	text, _ = callText(t, srv, "pacto_fleet_get", map[string]any{"service": "payments"})
	expect(t, !strings.Contains(text, "errorBudgets"), "unasked, mcp reads none: %s", text)

	snap, err := app.NewService(nil, nil).Fleet(context.Background(), app.FleetOptions{LocalRoots: []string{local}})
	expect(t, err == nil, "snapshot: %v", err)
	id := baseDashboardIdentity(&rest.Config{Host: "https://k"}, d, nil, delivery.PolicyNamespace)
	h := dashboard.NewServer(dashboard.Options{
		Fleet:    func(context.Context) (*fleet.Query, error) { return fleet.NewQuery(snap), nil },
		Delivery: func(*http.Request) (dashboard.DeliveryAPI, error) { return newDashDelivery(id, actFor(t, d), ""), nil },
	}).APIHandler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/fleet/service?key=payments&errorBudget=true", nil))
	expect(t, rec.Code == http.StatusOK, "route: %d %s", rec.Code, rec.Body.String())
	var route fleet.ServiceView
	expect(t, json.Unmarshal(rec.Body.Bytes(), &route) == nil && route.ErrorBudgets != nil, "route view: %s", rec.Body.String())

	expect(t, cli.Read == fleet.BudgetsRead && len(cli.Items) > 0, "cli budgets: %+v", cli)
	i := 0
	for ; i < len(cli.Items) && cli.Items[i].Stage != "prod/payments-prod"; i++ {
	}
	expect(t, i < len(cli.Items) && cli.Items[i].Remaining != nil && *cli.Items[i].Remaining == 64 && cli.Items[i].Source == "prom", "the promoter's read: %+v", cli.Items)
	expect(t, reflect.DeepEqual(cli, *mcpView.ErrorBudgets) && reflect.DeepEqual(cli, *route.ErrorBudgets),
		"budgets differ:\ncli:   %+v\nmcp:   %+v\nroute: %+v", cli, *mcpView.ErrorBudgets, *route.ErrorBudgets)
}
