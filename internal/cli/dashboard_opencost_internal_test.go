package cli

import (
	"strings"
	"testing"

	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v4/internal/app"
)

// TestDashboardOpenCostFlagAndEnv (amendment 2026-11-27l): --opencost and
// PACTO_DASHBOARD_OPENCOST reach the dashboard's fleet options with the
// token from PACTO_OPENCOST_TOKEN, and a value the fleet would refuse fails
// at startup.
func TestDashboardOpenCostFlagAndEnv(t *testing.T) {
	t.Setenv("PACTO_DASHBOARD_OPENCOST", "name=eu,url=https://cost.eu.example,currency=EUR name=us,url=https://cost.us.example")
	v := viper.New()
	v.SetEnvPrefix("PACTO")
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_", ".", "_"))
	v.AutomaticEnv()
	if newDashboardCommand(app.NewService(nil, nil), v, "test", defaultDeps()).Flag("opencost") == nil {
		t.Fatal("pacto dashboard does not declare --opencost")
	}
	specs, err := parseOpenCost(v.GetStringSlice("dashboard.opencost"))
	if err != nil || len(specs) != 2 || specs[0].Currency != "EUR" || specs[1].Name != "us" {
		t.Fatalf("%+v %v", specs, err)
	}
	t.Setenv(openCostTokenEnv, "tok")
	fopts := dashboardFleetOptions("", nil, nil, nil, dashboardSources{openCost: withOpenCostToken(specs)})
	if len(fopts.OpenCost) != 2 || fopts.OpenCost[1].Token != "tok" || specs[1].Token != "" {
		t.Fatalf("%+v", fopts.OpenCost)
	}

	isolateHost(t)
	t.Setenv("PACTO_DASHBOARD_OPENCOST", "")
	_, err = runDashboard(t, app.NewService(nil, nil), viper.New(), t.TempDir(), "--port", "0", "--opencost", "name=x,url=ftp://cost.example")
	if err == nil || !strings.Contains(err.Error(), "opencost source") {
		t.Fatalf("err = %v, want the URL refusal", err)
	}
}
