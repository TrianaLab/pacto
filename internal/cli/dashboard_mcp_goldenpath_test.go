package cli

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
)

// ed25519Pair writes an Ed25519 key pair as dir/name.key and dir/name.pub,
// as ed25519_key in idp-catalog-lib.sh does with openssl, and returns the
// public half's PEM.
func ed25519Pair(t *testing.T, dir, name string) string {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(priv)
	pder, _ := x509.MarshalPKIXPublicKey(pub)
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pder}))
	if os.WriteFile(filepath.Join(dir, name+".key"), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600) != nil ||
		os.WriteFile(filepath.Join(dir, name+".pub"), []byte(pubPEM), 0o600) != nil {
		t.Fatal("writing the key pair " + name)
	}
	return pubPEM
}

// renderDashboardTrust is fixtures/agent-eval/dashboard-trust.json with its
// ${VAR}s set as dashboard_trust in agent-eval.sh sets them (jq, each value
// a JSON string), written to dir/dashboard-trust.yaml.
func renderDashboardTrust(t *testing.T, dir string, vars map[string]string) string {
	t.Helper()
	raw, err := os.ReadFile("../../tests/acceptance/kind/fixtures/agent-eval/dashboard-trust.json")
	expect(t, err == nil, "%v", err)
	out := os.Expand(string(raw), func(v string) string {
		quoted, _ := json.Marshal(vars[v])
		return string(quoted[1 : len(quoted)-1])
	})
	path := filepath.Join(dir, "dashboard-trust.yaml")
	expect(t, os.WriteFile(path, []byte(out), 0o600) == nil, "writing the trust config")
	return path
}

// writeAgentServicePath writes agent-service 2.0.1 as path_copy leaves it,
// cut to what plans offline: the starter's Go skeleton and its
// requestsPerMinute variable, with no configuration that names a registry
// the test cannot reach.
func writeAgentServicePath(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "agent-service")
	starter := "../../catalog/starter/templates/agent-service/skeletons/go/"
	files := map[string]string{
		"pacto.yaml": "pactoVersion: \"2.6\"\nservice:\n  name: agent-service\n  version: 2.0.1\n  owner: {team: platform}\n" +
			"  template:\n    ladder: web\n    skeletons:\n      - {id: go, name: Go, ref: skeletons/go}\n",
		"template/variables.schema.json": `{"type":"object","additionalProperties":false,"properties":{"requestsPerMinute":{"type":"integer","minimum":1,"maximum":600,` +
			`"x-pacto-tier":"tunable","x-pacto-renders":["deploy/values.yaml#/requestsPerMinute"]}}}`,
		"deploy/values.yaml": "requestsPerMinute: 60\n",
	}
	for _, name := range []string{"go.mod", "main.go"} {
		raw, err := os.ReadFile(starter + name)
		expect(t, err == nil, "%v", err)
		files["skeletons/go/"+name] = string(raw)
	}
	for name, data := range files {
		p := filepath.Join(dir, name)
		if os.MkdirAll(filepath.Dir(p), 0o755) != nil || os.WriteFile(p, []byte(data), 0o644) != nil {
			t.Fatal("writing " + name)
		}
	}
	return dir
}

// TestDashboardMCPGoldenPathReadsDashboardTrust is the agent eval's
// golden_path_check without kind: the dashboard runs with the trust config
// dashboard_trust renders (dashboard.delivery.trust.configMap, mounted at
// --delivery-trust), agent-service is pushed signed with the organization's
// key as path_push does, and the agent's pacto_block_plan over the
// dashboard's /mcp verifies the golden path with that trust config's
// template keys and plans: the trust the dashboard was started with is the
// one its MCP server verifies golden paths with.
func TestDashboardMCPGoldenPathReadsDashboardTrust(t *testing.T) {
	noKube(t)
	t.Setenv(app.TrustEnv, "") // the dashboard pod sets no PACTO_DELIVERY_TRUST
	t.Setenv("PACTO_AGENT", "")
	t.Setenv("SIGSTORE_ID_TOKEN", "")
	reg, _ := draftsRegistry(t, nil)
	host := strings.SplitN(reg, "/", 2)[0]
	t.Setenv("PACTO_INSECURE_REGISTRIES", host)
	keys := t.TempDir()
	vars := map[string]string{"REG_HOST": host, "RECORDER_PUB": ed25519Pair(t, keys, "recorder"),
		"UPSTREAM_PUB": ed25519Pair(t, keys, "upstream"), "ORG_PUB": ed25519Pair(t, keys, "org")}
	trust := renderDashboardTrust(t, keys, vars)

	svc := app.NewService(oci.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), oci.WithInsecureRegistries(host)), nil)
	root := newRootCommand(svc, VersionInfo{Version: "dev"}, defaultDeps())
	root.SetOut(&strings.Builder{})
	root.SetErr(&strings.Builder{})
	ref := "oci://" + reg + "/agent-service:2.0.1"
	err := Execute(context.Background(), root, []string{"push", ref, "-p", writeAgentServicePath(t), "--sign-key", filepath.Join(keys, "org.key")})
	expect(t, err == nil, "path_push: %v", err)
	digest, err := svc.BundleStore.Resolve(t.Context(), strings.TrimPrefix(ref, "oci://"))
	expect(t, err == nil, "%v", err)

	w := newDashMCPWorld(t, func(v *viper.Viper) {
		v.Set("dashboard.delivery-trust", trust)
		v.Set("dashboard.registry", reg)
	})
	// The fleet the dashboard reads lists agent-service, as the kind run's does.
	q := fleet.NewQuery(&fleet.FleetSnapshot{Revisions: map[fleet.RevisionKey]*fleet.ContractRevision{
		fleet.RevisionKey(reg + "/agent-service"): {ResolvedRef: ref + "@" + digest}}})
	outside, err := newDashboardMCP(w.v, svc, "v", nil, w.id, func(context.Context) (*fleet.Query, error) { return q, nil }, nil, nil, w.d, nil)
	expect(t, err == nil, "dashboard mcp: %v", err)
	args, _ := json.Marshal(map[string]any{"kind": "golden-path", "name": "triage-agent", "owner": "team-a", "language": "go",
		"start": map[string]any{"golden_path": ref + "@" + digest}, "variables": map[string]any{"requestsPerMinute": 120}})
	body := post(t, outside["/mcp"].Handler, "agent", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"pacto_block_plan","arguments":`+string(args)+`}}`).Body.String()
	expect(t, !strings.Contains(body, "BlockSignatureUnverified") && !strings.Contains(body, `"isError":true`), "the golden path does not plan: %s", body)
	// A capped answer leaves the declarations out before its notes (cold test
	// r14 C20); the notes name the golden path the service came from.
	expect(t, strings.Contains(body, `golden path oci://`+reg+`/agent-service:2.0.1@`+digest) && strings.Contains(body, `"waitsFor":"person"`),
		"the plan is no draft created from the verified golden path: %s", body)
}
