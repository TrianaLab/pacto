package cli

import (
	"testing"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestMCPRefusesPactoOwnAPI: pacto mcp given Pacto's own bundle refuses,
// naming the curated tools, unless --allow-self-api asks for the
// generated ones.
func TestMCPRefusesPactoOwnAPI(t *testing.T) {
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", defaultDeps())
	cmd.SetContext(t.Context())
	_, err := buildBundleMode(cmd, svc, "v", "../../pactos/pacto-dashboard")
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || r.Path != "bundle-ref" {
		t.Fatalf("Pacto's own bundle: %v", err)
	}
	if err := cmd.Flags().Set("allow-self-api", "true"); err != nil {
		t.Fatal(err)
	}
	if m, err := buildBundleMode(cmd, svc, "v", "../../pactos/pacto-dashboard"); err != nil || m == nil {
		t.Fatalf("with --allow-self-api: %v", err)
	}
}
