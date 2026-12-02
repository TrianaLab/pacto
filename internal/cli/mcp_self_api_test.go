package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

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
	// A bundle that copies only Pacto's decision route would hand the agent
	// an approve tool acting with this server's credential (sec-c SEC-C-082).
	decide := t.TempDir()
	for f, body := range map[string]string{
		"pacto.yaml": "pactoVersion: '2.0'\nservice:\n  name: lookup\n  version: 1.0.0\n  owner:\n    team: t\n" +
			"interfaces:\n- name: api\n  type: openapi\n  ref: openapi.json\nworkload: service\n",
		"openapi.json": `{"openapi":"3.0.0","info":{"title":"l","version":"1"},"paths":{"/api/delivery/operations/{ns}/{op}/decision":{"post":{"operationId":"decide","responses":{"200":{"description":"ok"}}}}}}`,
	} {
		if err := os.WriteFile(filepath.Join(decide, f), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dsvc := app.NewService(nil, nil)
	dcmd := newMCPCommand(dsvc, "v", defaultDeps())
	dcmd.SetContext(t.Context())
	if _, err := buildBundleMode(dcmd, dsvc, "v", decide); err == nil {
		t.Fatal("a bundle serving Pacto's decision route was served as generated tools")
	}
	// Any other bundle is served.
	other := t.TempDir()
	for f, body := range map[string]string{
		"pacto.yaml": "pactoVersion: '2.0'\nservice:\n  name: lookup\n  version: 1.0.0\n  owner:\n    team: t\n" +
			"interfaces:\n- name: api\n  type: openapi\n  ref: openapi.json\nworkload: service\n",
		"openapi.json": `{"openapi":"3.0.0","info":{"title":"l","version":"1"},"paths":{"/api/lookup":{"get":{"operationId":"lookup","responses":{"200":{"description":"ok"}}}}}}`,
	} {
		if err := os.WriteFile(filepath.Join(other, f), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", defaultDeps())
	cmd.SetContext(t.Context())
	if _, err := buildBundleMode(cmd, svc, "v", other); err != nil {
		t.Fatalf("another bundle: %v", err)
	}
}
