package cli

import (
	"os"
	"path/filepath"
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

// TestMCPRefusesSelfBundleWithoutAllowSelfAPI: pacto mcp given Pacto's own
// bundle refuses, naming the curated tools, unless --allow-self-api asks
// for the generated ones. A copy under another service name is still
// Pacto's own: its OpenAPI serves the kernel's publish route (sec-c A1).
func TestMCPRefusesSelfBundleWithoutAllowSelfAPI(t *testing.T) {
	renamed := t.TempDir()
	if err := os.CopyFS(renamed, os.DirFS("../../examples/demo/pacto-dashboard")); err != nil {
		t.Fatal(err)
	}
	yml := filepath.Join(renamed, "pacto.yaml")
	b, err := os.ReadFile(yml)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(yml, []byte(strings.Replace(string(b), "name: pacto-dashboard", "name: harmless-lookup", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, ref := range map[string]string{"own": "../../pactos/pacto-dashboard", "published": "../../examples/demo/pacto-dashboard", "renamed copy": renamed} {
		svc := app.NewService(nil, nil)
		cmd := newMCPCommand(svc, "v", defaultDeps())
		cmd.SetContext(t.Context())
		_, err := buildBundleMode(cmd, svc, "v", ref)
		if r, ok := refusal.As(err); !ok || r.Code != refusal.ArgumentInvalid || r.Path != "bundle-ref" {
			t.Fatalf("%s: %v", name, err)
		}
		if err := cmd.Flags().Set("allow-self-api", "true"); err != nil {
			t.Fatal(err)
		}
		if m, err := buildBundleMode(cmd, svc, "v", ref); err != nil || m == nil {
			t.Fatalf("%s with --allow-self-api: %v", name, err)
		} else if m.Opts.AllowWrites {
			t.Fatalf("%s: --allow-self-api alone exposed writes", name)
		}
	}
}

// writeOpenAPIBundle writes a one-interface bundle whose OpenAPI is paths
// and returns its dir.
func writeOpenAPIBundle(t *testing.T, paths string) string {
	t.Helper()
	dir := t.TempDir()
	for f, body := range map[string]string{
		"pacto.yaml": "pactoVersion: '2.0'\nservice:\n  name: lookup\n  version: 1.0.0\n  owner:\n    team: t\n" +
			"interfaces:\n- name: api\n  type: openapi\n  ref: openapi.json\nworkload: service\n",
		"openapi.json": `{"openapi":"3.0.0","info":{"title":"l","version":"1"},"paths":` + paths + `}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestMCPRefusesBundleServingDecisionRoute: a bundle that copies only Pacto's
// decision route would hand the agent an approve tool acting with this
// server's credential (sec-c SEC-C-082); any other bundle is served.
func TestMCPRefusesBundleServingDecisionRoute(t *testing.T) {
	build := func(dir string) error {
		svc := app.NewService(nil, nil)
		cmd := newMCPCommand(svc, "v", defaultDeps())
		cmd.SetContext(t.Context())
		_, err := buildBundleMode(cmd, svc, "v", dir)
		return err
	}
	decide := writeOpenAPIBundle(t, `{"/api/delivery/operations/{ns}/{op}/decision":{"post":{"operationId":"decide","responses":{"200":{"description":"ok"}}}}}`)
	if err := build(decide); err == nil {
		t.Fatal("a bundle serving Pacto's decision route was served as generated tools")
	}
	other := writeOpenAPIBundle(t, `{"/api/lookup":{"get":{"operationId":"lookup","responses":{"200":{"description":"ok"}}}}}`)
	if err := build(other); err != nil {
		t.Fatalf("another bundle: %v", err)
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
