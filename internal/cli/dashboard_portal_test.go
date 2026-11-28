package cli

import (
	"strings"
	"testing"

	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
)

// A portal template the frontend could not fill stops the start, from the flag
// or the env, before any source is read.
func TestDashboardRefusesUnknownPortalPlaceholder(t *testing.T) {
	isolateHost(t)
	if _, err := runDashboard(t, app.NewService(nil, nil), viper.New(), t.TempDir(), "--port", "0",
		"--portal-name", "Catalog", "--portal-entity-url", "https://catalog.example/{team}"); err == nil || !strings.Contains(err.Error(), "{team}") {
		t.Errorf("an unknown placeholder: %v", err)
	}
	t.Setenv("PACTO_DASHBOARD_PORTAL_ENTITY_URL", "https://catalog.example/{name}")
	if _, err := runDashboard(t, app.NewService(nil, nil), envViper(), t.TempDir(), "--port", "0"); err == nil || !strings.Contains(err.Error(), "--portal-name") {
		t.Errorf("a template without a name through the env: %v", err)
	}
}

func TestDashboardPortalOption(t *testing.T) {
	if got := dashboardPortal(dashboard.Portal{}); got != nil {
		t.Errorf("no portal = %+v", got)
	}
	p := dashboard.Portal{Name: "Catalog", EntityURL: "https://catalog.example/{name}"}
	if got := dashboardPortal(p); got == nil || *got != p {
		t.Errorf("portal = %+v", got)
	}
}
