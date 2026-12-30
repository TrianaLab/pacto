package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/logging"
	"github.com/trianalab/pacto/v5/pkg/oci"
)

// dummyStore satisfies oci.BundleStore for CLI tests.
type dummyStore struct{}

func (dummyStore) Push(context.Context, string, *contract.Bundle) (string, error) { return "", nil }
func (dummyStore) Pull(context.Context, string) (*contract.Bundle, error)         { return nil, nil }
func (dummyStore) Resolve(context.Context, string) (string, error)                { return "", nil }
func (dummyStore) ListTags(context.Context, string) ([]string, error)             { return nil, nil }

var _ oci.BundleStore = dummyStore{}

// dummyStoreWithCacheDir satisfies oci.BundleStore and implements CacheDir().
type dummyStoreWithCacheDir struct {
	dummyStore
	cacheDir string
}

func (d dummyStoreWithCacheDir) CacheDir() string { return d.cacheDir }

// isolateHost points every ambient lookup the dashboard makes — kubeconfig,
// home, cache — at an empty directory, so a developer's real cluster or bundle
// cache can never turn a "nothing detected" test green by accident.
func isolateHost(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("KUBECONFIG", filepath.Join(dir, "nonexistent"))
	t.Setenv("PACTO_DASHBOARD_REPO", "")
	t.Setenv("PACTO_EVIDENCE_SOURCE_URL", "")
	return dir
}

// writeBundle writes a minimal contract so a directory reads as a local source.
func writeBundle(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "pactoVersion: \"2.0\"\nservice:\n  name: " + name + "\n  version: 1.0.0\n"
	if err := os.WriteFile(filepath.Join(dir, "pacto.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// runDashboard executes the command with a pre-cancelled context, so the server
// returns immediately, and hands back what the user would have seen on stderr.
func runDashboard(t *testing.T, svc *app.Service, v *viper.Viper, args ...string) (string, error) {
	t.Helper()
	cmd := newDashboardCommand(svc, v, "test", defaultDeps())
	cmd.SetArgs(args)
	var errBuf bytes.Buffer
	cmd.SetErr(&errBuf)
	cmd.SetOut(&bytes.Buffer{})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cmd.SetContext(ctx)

	err := cmd.Execute()
	return errBuf.String(), err
}

func TestNewDashboardCommand_NoSources(t *testing.T) {
	isolateHost(t)

	stderr, err := runDashboard(t, app.NewService(nil, nil), viper.New(), "/nonexistent/empty/dir")
	if err == nil {
		t.Fatal("expected an error when no data sources are detected")
	}
	if !strings.Contains(err.Error(), "no data sources detected") {
		t.Errorf("error = %v, want it to say no data sources were detected", err)
	}
	if !strings.Contains(stderr, "no data sources detected") {
		t.Errorf("expected the reason on stderr, got:\n%s", stderr)
	}
}

// TestNewDashboardCommand_RejectsMalformedTraceSource proves an unusable
// observation configuration stops the command before anything is detected or
// served, rather than starting a dashboard that silently lacks a Data Source.
func TestNewDashboardCommand_RejectsMalformedTraceSource(t *testing.T) {
	isolateHost(t)

	_, err := runDashboard(t, app.NewService(nil, nil), viper.New(),
		t.TempDir(), "--port", "0", "--trace-source", "/no/name.json")
	if err == nil {
		t.Fatal("expected the malformed --trace-source to fail startup")
	}
	if !strings.Contains(err.Error(), `invalid --trace-source "/no/name.json"`) {
		t.Errorf("error = %v, want it to name the malformed value", err)
	}
}

func TestNewDashboardCommand_WithLocalSource(t *testing.T) {
	isolateHost(t)
	dir := t.TempDir()
	writeBundle(t, dir, "test-svc")

	svc := app.NewService(dummyStoreWithCacheDir{cacheDir: filepath.Join(dir, "cache")}, nil)
	stderr, _ := runDashboard(t, svc, viper.New(), dir, "--port", "0")

	if !strings.Contains(stderr, "Sources: local") {
		t.Errorf("expected the banner to report the local source, got:\n%s", stderr)
	}
}

// TestNewDashboardCommand_WithOCIAndCache proves an explicit repository and a
// non-empty bundle cache both reach the fleet options, and that the banner
// names them.
func TestNewDashboardCommand_WithOCIAndCache(t *testing.T) {
	dir := isolateHost(t)
	t.Setenv("PACTO_DASHBOARD_REPO", "ghcr.io/org/svc-a")

	cacheDir := filepath.Join(dir, "cache")
	if err := os.MkdirAll(filepath.Join(cacheDir, "_v2"), 0o755); err != nil {
		t.Fatal(err)
	}

	svc := app.NewService(dummyStoreWithCacheDir{cacheDir: cacheDir}, nil)
	stderr, _ := runDashboard(t, svc, viper.New(), dir, "--port", "0")

	if !strings.Contains(stderr, "Sources: oci, cache") {
		t.Errorf("expected the banner to report oci and cache, got:\n%s", stderr)
	}
}

// TestNewDashboardCommand_NoCacheExcludesTheCache pins --no-cache: entries on
// disk exist, but a cold start promises not to read them, so the cache is never
// published as a source.
func TestNewDashboardCommand_NoCacheExcludesTheCache(t *testing.T) {
	dir := isolateHost(t)
	cacheDir := filepath.Join(dir, "cache")
	if err := os.MkdirAll(filepath.Join(cacheDir, "_v2"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeBundle(t, dir, "nocache-svc")

	v := viper.New()
	v.Set("no-cache", true)
	v.Set("cache-dir", cacheDir)
	svc := app.NewService(dummyStore{}, nil)
	stderr, _ := runDashboard(t, svc, v, dir, "--port", "0")

	if strings.Contains(stderr, "cache") {
		t.Errorf("--no-cache must not publish a cache source, got:\n%s", stderr)
	}
	if !strings.Contains(stderr, "Sources: local") {
		t.Errorf("expected the local source to survive --no-cache, got:\n%s", stderr)
	}
}

func TestNewDashboardCommand_DefaultDir(t *testing.T) {
	dir := isolateHost(t)
	writeBundle(t, dir, "default-dir-svc")

	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })

	stderr, _ := runDashboard(t, app.NewService(nil, nil), viper.New(), "--port", "0")
	if !strings.Contains(stderr, "Sources: local") {
		t.Errorf("expected the working directory to be detected, got:\n%s", stderr)
	}
}

func TestNewDashboardCommand_OCIPositionalArgsOverrideEnv(t *testing.T) {
	dir := isolateHost(t)
	t.Setenv("PACTO_DASHBOARD_REPO", "ghcr.io/org/from-env")

	svc := app.NewService(dummyStore{}, nil)
	stderr, _ := runDashboard(t, svc, viper.New(), dir, "oci://ghcr.io/org/from-arg", "--port", "0")

	if !strings.Contains(stderr, "Sources: oci") {
		t.Errorf("expected an oci source, got:\n%s", stderr)
	}
}

func TestNewDashboardCommand_HostFlag(t *testing.T) {
	dir := isolateHost(t)
	writeBundle(t, dir, "host-test")

	svc := app.NewService(dummyStore{}, nil)
	stderr, _ := runDashboard(t, svc, viper.New(), dir, "--port", "0", "--host", "0.0.0.0", "--allow-anonymous")

	// When host is 0.0.0.0, display should show 127.0.0.1 for user-friendliness.
	if !strings.Contains(stderr, "127.0.0.1") {
		t.Errorf("expected display address 127.0.0.1 when host is 0.0.0.0, got:\n%s", stderr)
	}
}

func TestNewDashboardCommand_DefaultFlags(t *testing.T) {
	cmd := newDashboardCommand(app.NewService(nil, nil), viper.New(), "test", defaultDeps())

	host, _ := cmd.Flags().GetString("host")
	if host != "127.0.0.1" {
		t.Errorf("expected default host 127.0.0.1, got %q", host)
	}
	port, _ := cmd.Flags().GetInt("port")
	if port != 3000 {
		t.Errorf("expected default port 3000, got %d", port)
	}
	ns, _ := cmd.Flags().GetString("namespace")
	if ns != "" {
		t.Errorf("expected default namespace empty, got %q", ns)
	}
}

func TestNewDashboardCommand_InvalidArgs(t *testing.T) {
	isolateHost(t)
	if _, err := runDashboard(t, app.NewService(nil, nil), viper.New(), "./a", "./b"); err == nil {
		t.Error("expected an error for multiple local paths")
	}
}

func TestParseDashboardArgs_Empty(t *testing.T) {
	dir, repos, err := parseDashboardArgs(nil, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dir != "." {
		t.Errorf("expected default dir \".\", got %q", dir)
	}
	if len(repos) != 0 {
		t.Errorf("expected no repos, got %v", repos)
	}
}

func TestParseDashboardArgs_LocalOnly(t *testing.T) {
	dir, repos, err := parseDashboardArgs([]string{"./services"}, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dir != "./services" {
		t.Errorf("expected dir ./services, got %q", dir)
	}
	if len(repos) != 0 {
		t.Errorf("expected no repos, got %v", repos)
	}
}

func TestParseDashboardArgs_Mixed(t *testing.T) {
	dir, repos, err := parseDashboardArgs([]string{
		"./services",
		"oci://ghcr.io/org/svc-a",
		"oci://ghcr.io/org/svc-b",
	}, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dir != "./services" {
		t.Errorf("expected dir ./services, got %q", dir)
	}
	if len(repos) != 2 {
		t.Errorf("expected 2 repos, got %v", repos)
	}
}

func TestParseDashboardArgs_MultipleLocalPaths(t *testing.T) {
	_, _, err := parseDashboardArgs([]string{"./a", "./b"}, "")
	if err == nil {
		t.Fatal("expected an error for multiple local paths")
	}
	if !strings.Contains(err.Error(), "only one local path") {
		t.Errorf("expected 'only one local path' error, got: %v", err)
	}
}

func TestParseDashboardArgs_EnvVarFallback(t *testing.T) {
	dir, repos, err := parseDashboardArgs(nil, "ghcr.io/org/svc-a,ghcr.io/org/svc-b")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dir != "." {
		t.Errorf("expected default dir \".\", got %q", dir)
	}
	if len(repos) != 2 || repos[0] != "ghcr.io/org/svc-a" || repos[1] != "ghcr.io/org/svc-b" {
		t.Errorf("expected 2 repos from env, got %v", repos)
	}
}

func TestParseDashboardArgs_OCIArgsOverrideEnvVar(t *testing.T) {
	_, repos, err := parseDashboardArgs([]string{"oci://ghcr.io/org/from-arg"}, "ghcr.io/org/from-env")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(repos) != 1 || repos[0] != "ghcr.io/org/from-arg" {
		t.Errorf("expected the OCI arg to override the env var, got %v", repos)
	}
}

func TestParseDashboardArgs_EmptyOCIRef(t *testing.T) {
	_, _, err := parseDashboardArgs([]string{"oci://"}, "")
	if err == nil {
		t.Fatal("expected an error for an empty OCI reference")
	}
	if !strings.Contains(err.Error(), "empty OCI reference") {
		t.Errorf("expected 'empty OCI reference' error, got: %v", err)
	}
}

// TestLocalRootHasBundle pins the guard that keeps the fleet's recursive walk
// off a directory that holds no contracts at all: dir defaults to the working
// directory, which may be $HOME.
func TestLocalRootHasBundle(t *testing.T) {
	root := t.TempDir()
	writeBundle(t, root, "root-svc")

	nested := t.TempDir()
	writeBundle(t, filepath.Join(nested, "services", "orders"), "orders")

	// Only hidden, vendored and non-directory entries: nothing to walk.
	noisy := t.TempDir()
	writeBundle(t, filepath.Join(noisy, ".hidden"), "hidden")
	writeBundle(t, filepath.Join(noisy, "node_modules"), "vendored")
	writeBundle(t, filepath.Join(noisy, "vendor"), "vendored")
	if err := os.WriteFile(filepath.Join(noisy, "README.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	// A subdirectory with no contract of its own.
	bare := t.TempDir()
	if err := os.MkdirAll(filepath.Join(bare, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		dir  string
		want bool
	}{
		{"unnamed directory", "", false},
		{"contract in the root", root, true},
		{"contract one level down", filepath.Join(nested, "services"), true},
		{"only hidden and vendored contracts", noisy, false},
		{"no contract anywhere", bare, false},
		{"unreadable directory", filepath.Join(root, "nonexistent"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := localRootHasBundle(tc.dir); got != tc.want {
				t.Errorf("localRootHasBundle(%q) = %v, want %v", tc.dir, got, tc.want)
			}
		})
	}
}

// TestCacheHasEntries covers the three answers: an explicit cache with content,
// an explicit cache that is absent, and the default location derived from the
// home directory — including a host with no home to derive it from.
func TestCacheHasEntries(t *testing.T) {
	filled := t.TempDir()
	if err := os.MkdirAll(filepath.Join(filled, "_v2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := cacheHasEntries(filled); !got {
		t.Error("a cache directory with entries must count as a source")
	}
	if got := cacheHasEntries(filepath.Join(filled, "nonexistent")); got {
		t.Error("an absent cache directory must not count as a source")
	}

	t.Run("default location", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		if got := cacheHasEntries(""); got {
			t.Error("an empty default cache must not count as a source")
		}
		if err := os.MkdirAll(oci.CacheDirFor(home), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(oci.CacheDirFor(home), "_v2"), 0o755); err != nil {
			t.Fatal(err)
		}
		if got := cacheHasEntries(""); !got {
			t.Error("the default cache with entries must count as a source")
		}
	})

	t.Run("no home directory", func(t *testing.T) {
		t.Setenv("HOME", "")
		if got := cacheHasEntries(""); got {
			t.Error("a host with no resolvable home has no default cache")
		}
	})
}

// TestNewDashboardCommand_IdentityModes: a local dashboard prints its
// per-launch token in the URL; an incomplete OIDC configuration stops startup.
func TestNewDashboardCommand_IdentityModes(t *testing.T) {
	isolateHost(t)
	dir := t.TempDir()
	writeBundle(t, dir, "svc")
	stderr, _ := runDashboard(t, app.NewService(nil, nil), viper.New(), dir, "--port", "0")
	if !strings.Contains(stderr, "/?token=") {
		t.Errorf("a local dashboard prints its launch token:\n%s", stderr)
	}
	if _, err := runDashboard(t, app.NewService(nil, nil), viper.New(), dir, "--port", "0", "--oidc-issuer-url", "https://idp.example"); err == nil ||
		!strings.Contains(err.Error(), "client id") {
		t.Errorf("an incomplete OIDC configuration must fail: %v", err)
	}
	if _, err := runDashboard(t, app.NewService(nil, nil), viper.New(), dir, "--port", "0", "--host", "0.0.0.0"); !errors.Is(err, errOpenNeedsAllowAnonymous) {
		t.Errorf("an open bind without --allow-anonymous must fail: %v", err)
	}
	var logs bytes.Buffer
	cmd := newDashboardCommand(app.NewService(nil, nil), viper.New(), "test", defaultDeps())
	cmd.SetArgs([]string{dir, "--port", "0", "--host", "0.0.0.0", "--allow-anonymous"})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetOut(&bytes.Buffer{})
	ctx, cancel := context.WithCancel(logging.WithLogger(context.Background(), logging.New(&logs, true)))
	cancel()
	cmd.SetContext(ctx)
	_ = cmd.Execute()
	if !strings.Contains(logs.String(), "without sign-in") {
		t.Errorf("an open dashboard warns once:\n%s", logs.String())
	}
}

// TestDashboardMiraSourcesFromEnv reads PACTO_DASHBOARD_MIRA_SOURCES as a
// space-separated list, like the other repeatable dashboard settings.
func TestDashboardMiraSourcesFromEnv(t *testing.T) {
	t.Setenv("PACTO_DASHBOARD_MIRA_SOURCES", "http://a:4318 http://b:4318")
	v := viper.New()
	v.SetEnvPrefix("PACTO")
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_", ".", "_"))
	v.AutomaticEnv()
	newDashboardCommand(app.NewService(nil, nil), v, "test", defaultDeps())
	if got := v.GetStringSlice("dashboard.mira-sources"); len(got) != 2 || got[0] != "http://a:4318" || got[1] != "http://b:4318" {
		t.Errorf("dashboard.mira-sources = %v", got)
	}
}

// TestDashboardRejectsBadMiraSource proves a Mira URL the source would refuse
// stops the dashboard at startup, before any snapshot or server starts.
func TestDashboardRejectsBadMiraSource(t *testing.T) {
	isolateHost(t)
	_, err := runDashboard(t, app.NewService(nil, nil), viper.New(),
		t.TempDir(), "--port", "0", "--service-map-source", "ftp://x")
	if err == nil || !strings.Contains(err.Error(), `scheme "ftp" is not http or https`) {
		t.Fatalf("err = %v, want the CheckSourceURL refusal", err)
	}
}

// TestDashboardExternalCatalogEnv reads PACTO_DASHBOARD_EXTERNAL_CATALOG, the
// setting the operator configures, and refuses a tag at startup.
func TestDashboardExternalCatalogEnv(t *testing.T) {
	ref := "oci://r.example/c@sha256:" + strings.Repeat("a", 64)
	t.Setenv("PACTO_DASHBOARD_EXTERNAL_CATALOG", ref)
	v := viper.New()
	v.SetEnvPrefix("PACTO")
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_", ".", "_"))
	v.AutomaticEnv()
	newDashboardCommand(app.NewService(nil, nil), v, "test", defaultDeps())
	if got := v.GetString("dashboard.external-catalog"); got != ref {
		t.Errorf("dashboard.external-catalog = %q", got)
	}
	if got := dashboardFleetOptions("", nil, nil, nil, dashboardSources{externalCatalog: ref}).ExternalCatalogRef; got != ref {
		t.Errorf("ExternalCatalogRef = %q", got)
	}

	isolateHost(t)
	_, err := runDashboard(t, app.NewService(nil, nil), viper.New(), t.TempDir(), "--port", "0", "--external-catalog", "oci://r.example/c:1")
	if err == nil || !strings.Contains(err.Error(), "@sha256:") {
		t.Fatalf("err = %v, want the digest refusal", err)
	}
}

// TestDashboardRefusesMalformedDetected: a k8s: ref that names no single
// ConfigMap stops the dashboard before it serves.
func TestDashboardRefusesMalformedDetected(t *testing.T) {
	isolateHost(t)
	_, err := runDashboard(t, app.NewService(nil, nil), viper.New(), t.TempDir(), "--port", "0", "--detected", "k8s:pacto-system")
	if err == nil || !strings.Contains(err.Error(), "k8s:<namespace>/<name>") {
		t.Fatalf("err = %v, want the usage refusal", err)
	}
}

// TestDashboardDetectedEnv reads PACTO_DASHBOARD_DETECTED, the file the
// operator-managed dashboard mounts.
func TestDashboardDetectedEnv(t *testing.T) {
	t.Setenv("PACTO_DASHBOARD_DETECTED", "/etc/pacto/detected/detected.json")
	v := viper.New()
	v.SetEnvPrefix("PACTO")
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_", ".", "_"))
	v.AutomaticEnv()
	newDashboardCommand(app.NewService(nil, nil), v, "test", defaultDeps())
	if got := v.GetString("dashboard.detected"); got != "/etc/pacto/detected/detected.json" {
		t.Errorf("dashboard.detected = %q", got)
	}
}

// writeKubeconfig writes a kubeconfig whose current context is dev and that
// also holds eu and us, and points KUBECONFIG at it.
func writeKubeconfig(t *testing.T, dir string) {
	t.Helper()
	var b strings.Builder
	b.WriteString("apiVersion: v1\nkind: Config\ncurrent-context: dev\ncontexts:\n")
	for _, c := range []string{"dev", "eu", "us"} {
		b.WriteString("- context:\n    cluster: " + c + "\n  name: " + c + "\n")
	}
	b.WriteString("clusters:\n")
	for _, c := range []string{"dev", "eu", "us"} {
		b.WriteString("- cluster:\n    server: https://" + c + ".invalid:6443\n  name: " + c + "\n")
	}
	path := filepath.Join(dir, "kubeconfig")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KUBECONFIG", path)
}

// TestDashboardContextsReplaceCurrentContext: outside a pod, named contexts
// replace the kubeconfig's current one as a source and as the sign-in
// cluster; in a pod the in-cluster config stays both.
func TestDashboardContextsReplaceCurrentContext(t *testing.T) {
	dir := isolateHost(t)
	writeKubeconfig(t, dir)
	d := defaultDeps()
	d.inCluster = func() (*rest.Config, error) { return nil, errors.New("not in a pod") }
	include, home, err := dashboardClusters([]string{"eu", "us"}, d)
	if include || err != nil || home == nil || home.Host != "https://eu.invalid:6443" {
		t.Errorf("outside a pod: current %v, sign-in %+v", include, home)
	}
	if include, home, _ := dashboardClusters(nil, d); !include || home == nil || home.Host != "https://dev.invalid:6443" {
		t.Errorf("no contexts: current %v, sign-in %+v", include, home)
	}
	pod := &rest.Config{Host: "https://10.0.0.1:443"}
	d.inCluster = func() (*rest.Config, error) { return pod, nil }
	d.clusterConfig = func() (*rest.Config, error) { return pod, nil }
	if include, home, _ := dashboardClusters([]string{"eu"}, d); !include || home != pod {
		t.Errorf("in a pod: current %v, sign-in %+v", include, home)
	}
}

// TestDashboardSignInClusterThatCannotLoad: a mistyped first context fails
// start-up when people sign in, and the banner says it cannot be loaded
// otherwise.
func TestDashboardSignInClusterThatCannotLoad(t *testing.T) {
	writeKubeconfig(t, isolateHost(t))
	d := defaultDeps()
	d.inCluster = func() (*rest.Config, error) { return nil, errors.New("not in a pod") }
	v := viper.New()
	if _, cfg, err := signInCluster(v, []string{"eu-prd"}, d); err != nil || cfg != nil {
		t.Errorf("without sign-in: %v %v", cfg, err)
	}
	v.Set("dashboard.oidc-issuer-url", "https://issuer.invalid")
	if _, _, err := signInCluster(v, []string{"eu-prd"}, d); err == nil || !strings.Contains(err.Error(), "the sign-in cluster, context eu-prd, cannot be loaded") {
		t.Errorf("with sign-in: %v", err)
	}
	if got := signInLine(false, []string{"eu-prd"}, false); !strings.Contains(got, "context eu-prd cannot be loaded") {
		t.Errorf("banner %q", got)
	}
}

// TestDashboardContextsAreFleetSources: named contexts are read as sources
// beside (or instead of) the current context and named on the banner.
func TestDashboardContextsAreFleetSources(t *testing.T) {
	writeKubeconfig(t, isolateHost(t))
	fopts := dashboardFleetOptions("", nil, []string{"prod"}, nil, dashboardSources{contexts: []string{"eu", "us"}})
	if fopts.IncludeK8s || !slices.Equal(fopts.K8sContexts, []string{"eu", "us"}) || !slices.Equal(fopts.K8sNamespaces, []string{"prod"}) {
		t.Errorf("fleet options %+v", fopts)
	}
	if got := configuredSources(fopts); !slices.Equal(got, []string{"context eu, context us"}) {
		t.Errorf("configured %v", got)
	}
	if got := contractRefClients(&fakeClusterClient{}, []string{"eu", "nope"}); len(got) != 2 {
		t.Errorf("contract refs read through %d clients, want the current one and eu", len(got))
	}
	if signInLine(true, []string{"eu"}, true) != "" || signInLine(false, nil, true) != "" || signInLine(false, []string{"eu", "us"}, true) != "Sign-in cluster: context eu\n" {
		t.Error("the sign-in line")
	}
}

// TestDashboardContextFlagReachesFleetAndViewer: --context (repeatable, or
// PACTO_DASHBOARD_CONTEXT) reaches the banner's sources and the sign-in
// cluster, and the current context dev is no source.
func TestDashboardContextFlagReachesFleetAndViewer(t *testing.T) {
	dir := isolateHost(t)
	writeKubeconfig(t, dir)
	svcDir := filepath.Join(dir, "svc")
	writeBundle(t, svcDir, "svc")
	stderr, _ := runDashboard(t, app.NewService(nil, nil), viper.New(), svcDir, "--port", "0", "--context", "eu", "--context", "us")
	if !strings.Contains(stderr, "Sources: local, context eu, context us\n") || !strings.Contains(stderr, "Sign-in cluster: context eu\n") || strings.Contains(stderr, "k8s") {
		t.Errorf("banner:\n%s", stderr)
	}
	t.Setenv("PACTO_DASHBOARD_CONTEXT", "us")
	v := viper.New()
	v.SetEnvPrefix("PACTO")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))
	v.AutomaticEnv()
	stderr, _ = runDashboard(t, app.NewService(nil, nil), v, svcDir, "--port", "0")
	if !strings.Contains(stderr, "context us") {
		t.Errorf("from the environment:\n%s", stderr)
	}
}

// envViper is a viper reading PACTO_* as the root command does.
func envViper() *viper.Viper {
	v := viper.New()
	v.SetEnvPrefix("PACTO")
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_", ".", "_"))
	v.AutomaticEnv()
	return v
}

// TestDashboardIndexFlag: --index and PACTO_DASHBOARD_INDEX name the
// repository the dashboard reads every listed service of; none or unset
// reads none, and a tag is refused on both.
func TestDashboardIndexFlag(t *testing.T) {
	const repo = "r.example/acme/pacto-index"
	for name, c := range map[string]struct{ flag, env, want string }{
		"default":  {},
		"none":     {flag: "none"},
		"repo":     {flag: repo, want: repo},
		"oci repo": {flag: "oci://" + repo, want: "oci://" + repo},
		"env":      {env: repo, want: repo},
	} {
		t.Setenv("PACTO_DASHBOARD_INDEX", c.env)
		v := envViper()
		cmd := newDashboardCommand(app.NewService(nil, nil), v, "test", defaultDeps())
		if c.flag != "" {
			if err := cmd.Flags().Set("index", c.flag); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		fopts := dashboardFleetOptions("", nil, nil, nil, dashboardSources{index: v.GetString("dashboard.index")})
		if fopts.ReadIndex != c.want || fopts.Index != "" {
			t.Errorf("%s: ReadIndex %q, Index %q", name, fopts.ReadIndex, fopts.Index)
		}
	}
	t.Setenv("PACTO_DASHBOARD_INDEX", "")
	cmd := newDashboardCommand(app.NewService(nil, nil), viper.New(), "test", defaultDeps())
	if err := cmd.Flags().Set("index", repo+":1"); err == nil || !strings.Contains(err.Error(), "--index") {
		t.Errorf("a tag on the flag: %v", err)
	}
	isolateHost(t)
	t.Setenv("PACTO_DASHBOARD_INDEX", repo+":1")
	if _, err := runDashboard(t, app.NewService(nil, nil), envViper(), t.TempDir(), "--port", "0"); err == nil || !strings.Contains(err.Error(), "--index") {
		t.Errorf("a tag through PACTO_DASHBOARD_INDEX: %v", err)
	}
}

// TestDashboardTrustedRootReachesProvenance: the trusted root the operator
// mounts (PACTO_DASHBOARD_TRUSTED_ROOT, the installation's
// delivery.publishers.trustedRoot) verifies the fleet's registry signatures,
// as pacto fleet --trusted-root does, so the CLI and the UI read the same
// signature; unset is public-good Sigstore.
func TestDashboardTrustedRootReachesProvenance(t *testing.T) {
	for _, want := range []string{"/etc/pacto/trusted-root/trusted_root.json", ""} {
		t.Setenv("PACTO_DASHBOARD_TRUSTED_ROOT", want)
		v := envViper()
		newDashboardCommand(app.NewService(nil, nil), v, "test", defaultDeps())
		fopts := dashboardFleetOptions("", nil, nil, nil, dashboardSources{trustedRoot: v.GetString("dashboard.trusted-root")})
		if got := fopts.Provenance.TrustedRoot; got != want {
			t.Errorf("PACTO_DASHBOARD_TRUSTED_ROOT=%q: the provenance checker verifies with %q", want, got)
		}
	}
}

// TestDashboardIndexAloneStarts: an index is a data source of its own.
func TestDashboardIndexAloneStarts(t *testing.T) {
	isolateHost(t)
	if _, err := runDashboard(t, app.NewService(nil, nil), viper.New(), t.TempDir(), "--port", "0", "--index", "r.example/acme/pacto-index"); err != nil {
		t.Fatal(err)
	}
	if got := configuredSources(dashboardFleetOptions("", nil, nil, nil, dashboardSources{index: "r.example/acme/pacto-index"})); !slices.Equal(got, []string{"index"}) {
		t.Errorf("configuredSources = %v", got)
	}
}
