package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// outboundFetches names every production Go file that builds an outbound HTTP
// request, with the guard that keeps it where a person pointed it: the dialer
// that refuses internal addresses (pkg/netguard), a fixed endpoint, or the
// setting a person sets that names the address, plus its timeout and read cap.
// A file that starts building requests fails TestOutboundFetchesAreListed until
// it is listed here with its guard; the release-C security ledger (SEC-C-037)
// points here. Registry traffic goes through the ORAS client (pkg/oci,
// pkg/publish, pkg/ocireferrer) to registries a person configures: it is the
// plan's listed registry exception and builds no request of its own beyond the
// probes listed below.
var outboundFetches = map[string]string{
	"catalog/starter/golden-paths/agent-service/skeletons/go/main.go": "golden-path skeleton copied into the person's own service; it is that service's code, never run by Pacto",

	"integrations/kubernetes/internal/crossplaneadapter/runner.go": "posts evidence to the adapter's --evidence-url the installer sets; 30 s client timeout, error body capped at 512 B",
	"integrations/kubernetes/internal/delivery/cdevents.go":        "posts a CDEvent to the --cdevents-sink the installer sets; eventPostDeadline bounds every post",
	"integrations/kubernetes/internal/targetsnapshot/publisher.go": "reads the Evidence Server the operator is installed with; body capped at MaxTargetsBodyBytes",

	"internal/app/block_producer_helm.go":      "the Helm https repository the person names for a producer import; https only, public addresses only (netguard, every hop), redirects only to https (10 hops), 1 min client timeout, every read capped by its limit",
	"internal/app/ci_scan.go":                  "reads /api/fleet/snapshot from the --running-from dashboard the person passes; evidenceClient 30 s timeout, body capped at maxSnapshotBytes",
	"internal/app/evidence.go":                 "posts an envelope to the ingestion URL the person passes; 30 s client timeout, answer capped at maxSendResponse",
	"internal/authn/authn.go":                  "OIDC discovery and token exchange, the plan's listed exception: issuer, internal URL and CA file are dashboard settings a person sets; 30 s client timeout",
	"internal/ci/comment.go":                   "reads /api/capabilities from the --dashboard-url the person passes; body capped at 1 MiB",
	"internal/cli/dashboard_logs.go":           "reads a pod's log from the API server of the caller's own kubeconfig (an endpoint the person sets); logTimeout 30 s, body capped at maxLogBytes",
	"internal/ci/github.go":                    "GitHub REST API at GITHUB_API_URL, set by the runner (default api.github.com); 30 s client timeout, error body capped at 4 KiB",
	"internal/cli/mcp_delivery_reads.go":       "in-process request served by the dashboard's delivery handler; nothing leaves the process",
	"internal/fleetsrc/backstage.go":           "the Backstage URL a source setting names; redirects refused, 10 s timeout, body capped; dial-time guard is S-01's re-check after 515-S14",
	"internal/fleetsrc/evidencehttp.go":        "the Evidence Server URL a source setting names; 10 s timeout, body capped at MaxTargetsBodyBytes; dial-time guard is S-01's re-check after 515-S14",
	"internal/fleetsrc/federation.go":          "the child installation URL a source setting names; sourceClient refuses redirects with a 10 s timeout, body capped at maxFederationBytes",
	"internal/fleetsrc/jaeger.go":              "the Jaeger URL a source setting names; redirects refused, no proxy, 10 s timeout, body capped; dial-time guard is S-01's re-check after 515-S14",
	"internal/fleetsrc/mesh_prom.go":           "the in-cluster Prometheus Service the mesh source finds by name (.svc only, no proxy); meshTimeout, body capped at maxPromBody",
	"internal/fleetsrc/mira.go":                "the Mira URL a source setting names; redirects refused, 10 s timeout, body capped; dial-time guard is S-01's re-check after 515-S14",
	"internal/fleetsrc/opencost.go":            "the OpenCost URL a source setting names; sourceClient refuses redirects with a 10 s timeout, body capped at maxOpenCostBytes",
	"internal/gitexport/gitexport.go":          "the Git host of the repository the person names for block publish --pr; redirects refused, plain HTTP refused off loopback, requestTimeout per request",
	"internal/runtimewatch/evalsink/docker.go": "the local Docker Engine over its unix socket (fixed base http://docker); dockerTimeout, body capped at maxDockerBody",
	"internal/update/update.go":                "fixed github.com and api.github.com endpoints; 5 s API timeout, JSON capped at maxGitHubJSON, download length checked",

	"pkg/capability/invoke.go":              "a contract-declared server: redirects refused, 30 s timeout; the MCP caller dials through netguard (internal/mcp bundleServerClient)",
	"pkg/delivery/budget.go":                "error budget sources dial through providerClient (netguard.Transport, as gate providers), redirects refused, 1 MiB answer cap, budgetTimeout",
	"pkg/delivery/mira.go":                  "Mira gate and budget pages dial through the gate provider's client (netguard.Transport, as gate providers), asked uncompressed, rows counted as they stream, miraMaxPageBytes answer cap, the provider's CheckTimeout",
	"pkg/delivery/gate.go":                  "gate providers dial through netguard.Transport, redirects re-checked at dial, 1 MiB answer cap, CheckTimeout",
	"pkg/doc/swaggerproxy.go":               "the Try-it proxy forwards only to the --target URLs the person names (allowlist rebuilt from them) and hands redirects back to the browser",
	"pkg/evidenceingest/provisioned.go":     "reads the provisioning reports of the Evidence Servers the installer (--evidence-url) or the person (--evidence-url, $PACTO_EVIDENCE_SOURCE_URL) names; every caller passes a 10 s client, body capped at MaxTargetsBodyBytes",
	"pkg/managedres/cloud/identity.go":      "fixed cloud-provider endpoints and the GCP metadata server for the operator's own workload identity; 30 s client timeout, answers capped",
	"pkg/managedres/cloud/inventory_aws.go": "the fixed AWS Resource Explorer endpoint; the region is checked by regionRE",
	"pkg/managedres/cloud/remote.go":        "fixed cloud storage endpoints; bucket and region are checked by hostRE and regionRE, so the address stays inside the provider's domain",
	"pkg/oci/credentials_cloud.go":          "the ACR token exchange on the registry host the person names (registry exception); 10 s client timeout, answer capped at 1 MiB",
	"pkg/ocireferrer/probe.go":              "the /v2/ challenge of the registry the person names (registry exception), through the registry's own client",
	"pkg/probe/probe.go":                    "host:port from a trusted binding (Service, container address, bindings file), contract text only in the path; redirects refused, timeout, 4 KiB read",
	"pkg/signing/fulcio.go":                 "the Fulcio URL the person sets (--fulcio-url); the caller's client",
	"pkg/signing/signing.go":                "the runner's ACTIONS_ID_TOKEN_REQUEST_URL; redirects refused, Timeout, answer capped at 1 MiB",
}

// defaultClientAllowed names the production files that may use http.DefaultClient or
// the package-level http.Get/Post/Head/PostForm, with the reason. Those share
// one process-wide client with no timeout that follows any redirect, so every
// other fetch uses a client of its own.
var defaultClientAllowed = map[string]string{
	"catalog/starter/golden-paths/agent-service/skeletons/go/main.go": "golden-path skeleton copied into the person's own service, never run by Pacto",
	"pkg/ocireferrer/probe.go":                                        "mirrors the ORAS auth.Client fallback for a nil Client, so the /v2/ probe sends what the registry client sends (registry exception)",
}

// outboundUses parses one Go file and reports whether it builds an outbound
// request and which shared-client calls it makes.
func outboundUses(rel string, src []byte) (builds bool, shared []string, err error) {
	f, err := parser.ParseFile(token.NewFileSet(), rel, src, parser.SkipObjectResolution)
	if err != nil {
		return false, nil, err
	}
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if x, ok := sel.X.(*ast.Ident); !ok || x.Name != "http" {
			return true
		}
		switch sel.Sel.Name {
		case "NewRequest", "NewRequestWithContext":
			builds = true
		case "DefaultClient", "Get", "Post", "Head", "PostForm":
			shared = append(shared, "http."+sel.Sel.Name)
		}
		return true
	})
	return builds, shared, nil
}

// productionGoFiles walks the repository's shipped Go sources: tests, test
// harnesses, examples and fixtures are skipped.
func productionGoFiles(t *testing.T, visit func(rel string, src []byte)) {
	t.Helper()
	root := repoRoot(t)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := filepath.ToSlash(strings.TrimPrefix(path, root+string(filepath.Separator)))
		if d.IsDir() {
			switch d.Name() {
			case ".claude", ".git", "vendor", "node_modules", "testdata":
				return filepath.SkipDir
			}
			if slices.Contains([]string{"tests", "examples", "internal/testutil"}, rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path) //nolint:gosec // a path under the repository root
		if err != nil {
			return err
		}
		visit(rel, src)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestOutboundFetchesAreListed: every production file that builds an outbound
// request is in outboundFetches with its guard, no file uses the shared
// http.DefaultClient or http.Get family unless defaultClientAllowed names it,
// and neither list keeps a file that no longer does what it was listed for.
func TestOutboundFetchesAreListed(t *testing.T) {
	builders, sharers := map[string]bool{}, map[string]bool{}
	productionGoFiles(t, func(rel string, src []byte) {
		builds, shared, err := outboundUses(rel, src)
		if err != nil {
			t.Error(err)
			return
		}
		if builds {
			builders[rel] = true
			if strings.TrimSpace(outboundFetches[rel]) == "" {
				t.Errorf("%s builds an outbound request: list it in outboundFetches with the guard that keeps it off internal addresses (netguard, a fixed endpoint or the setting a person sets), its timeout and its read cap", rel)
			}
		}
		if len(shared) > 0 {
			sharers[rel] = true
			if strings.TrimSpace(defaultClientAllowed[rel]) == "" {
				t.Errorf("%s uses %s: give the fetch a client of its own with a timeout and a redirect policy", rel, strings.Join(shared, ", "))
			}
		}
	})
	for _, list := range []struct {
		name  string
		files map[string]string
		seen  map[string]bool
	}{{"outboundFetches", outboundFetches, builders}, {"defaultClientAllowed", defaultClientAllowed, sharers}} {
		var stale []string
		for f := range list.files {
			if !list.seen[f] {
				stale = append(stale, f)
			}
		}
		sort.Strings(stale)
		for _, f := range stale {
			t.Errorf("%s lists %s, which no longer does what it was listed for: drop the entry", list.name, f)
		}
	}
}

func TestOutboundScannerFlags(t *testing.T) {
	cases := []struct {
		name, src string
		builds    bool
		shared    []string
	}{
		{"a request with a context", "package p\nimport \"net/http\"\nfunc f() { _, _ = http.NewRequestWithContext(nil, \"GET\", \"u\", nil) }\n", true, nil},
		{"the default client", "package p\nimport \"net/http\"\nfunc f(r *http.Request) { _, _ = http.DefaultClient.Do(r) }\n", false, []string{"http.DefaultClient"}},
		{"package-level Get", "package p\nimport \"net/http\"\nfunc f() { _, _ = http.Get(\"u\") }\n", false, []string{"http.Get"}},
		{"a comment naming the default client", "package p\n// http.DefaultClient has no timeout.\nvar x = 1\n", false, nil},
		{"an own client", "package p\nimport \"net/http\"\nvar c = &http.Client{}\n", false, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			builds, shared, err := outboundUses("p.go", []byte(tc.src))
			if err != nil || builds != tc.builds || !slices.Equal(shared, tc.shared) {
				t.Fatalf("got builds=%v shared=%v err=%v, want builds=%v shared=%v", builds, shared, err, tc.builds, tc.shared)
			}
		})
	}
}
