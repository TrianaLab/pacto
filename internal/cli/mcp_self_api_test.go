package cli

import (
	"os"
	"slices"
	"strings"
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
	for _, name := range selfComponents[1:] {
		if _, err := buildBundleMode(cmd, svc, "v", "../../pactos/"+name); err == nil || !strings.Contains(err.Error(), "curated tools") {
			t.Errorf("%s: %v", name, err)
		}
	}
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

// TestSelfComponentsAreThePactosContracts: every contract under pactos/ is
// a self component, and every self component has one there.
func TestSelfComponentsAreThePactosContracts(t *testing.T) {
	entries, err := os.ReadDir("../../pactos")
	if err != nil {
		t.Fatal(err)
	}
	var dirs []string
	for _, e := range entries {
		dirs = append(dirs, e.Name())
	}
	if want := slices.Sorted(slices.Values(selfComponents)); !slices.Equal(dirs, want) {
		t.Errorf("pactos/ holds %v, selfComponents %v", dirs, want)
	}
}
