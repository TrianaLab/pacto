package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/viper"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/authn"
	"github.com/trianalab/pacto/v5/internal/k8sclient"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/kubecluster"
	"github.com/trianalab/pacto/v5/pkg/oci"
)

// TestBuildMCPServer_WithFleet covers the --fleet branch of buildMCPServer: no
// bundle ref, fleet enabled, so a fleet-backed server is returned.
func TestBuildMCPServer_WithFleet(t *testing.T) {
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", defaultDeps())
	cmd.SetContext(context.Background())
	if err := cmd.Flags().Set("fleet", "true"); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Flags().Set("local", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	server, err := buildMCPServer(cmd, svc, "v", nil, defaultDeps())
	if err != nil {
		t.Fatalf("buildMCPServer --fleet: %v", err)
	}
	if server == nil {
		t.Fatal("expected a fleet MCP server")
	}

	// A cancelled context makes the fleet snapshot build fail, exercising the
	// error branch of the --fleet path.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cmd.SetContext(ctx)
	if _, err := buildMCPServer(cmd, svc, "v", nil, defaultDeps()); err == nil {
		t.Fatal("buildMCPServer --fleet with a cancelled context: expected an error")
	}
}

// TestMCPImpactProvider exercises the pacto_impact provider closure wired into
// the MCP fleet server: a nonexistent old revision makes svc.Impact fail, which
// covers the closure body and its fleet-options capture.
func TestMCPImpactProvider(t *testing.T) {
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", defaultDeps())
	cmd.SetContext(context.Background())
	provide := mcpImpactProvider(cmd, svc, defaultDeps(), true, true)
	if _, err := provide(context.Background(), &fleet.FleetSnapshot{}, pactomcp.ImpactRequest{OldRef: "/nonexistent/old", NewRef: "/nonexistent/new", IncludeObserved: true}); err == nil {
		t.Fatal("expected an error resolving nonexistent revisions")
	}
	// A nonexistent traces path is a read error before any resolution.
	if _, err := provide(context.Background(), &fleet.FleetSnapshot{}, pactomcp.ImpactRequest{OldRef: "/old", NewRef: "/new", TracesPath: "/nonexistent/traces.json"}); err == nil {
		t.Fatal("expected a traces read error")
	}
	// A readable traces file is consumed (implying include-observed), then the
	// nonexistent revisions make Impact fail — covering the read-success path.
	tf := filepath.Join(t.TempDir(), "traces.json")
	if err := os.WriteFile(tf, []byte(`{"resourceSpans":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := provide(context.Background(), &fleet.FleetSnapshot{}, pactomcp.ImpactRequest{OldRef: "/nonexistent/old", NewRef: "/nonexistent/new", TracesPath: tf}); err == nil {
		t.Fatal("expected a resolution error after reading traces")
	}
}

// TestMCPFleetView: only an HTTP server whose callers sign in narrows the
// fleet tools, and a caller whose permissions cannot be checked gets an error.
func TestMCPFleetView(t *testing.T) {
	svc := app.NewService(nil, nil)
	d := defaultDeps()
	d.clusterConfig = func() (*rest.Config, error) { return nil, errors.New("no kubeconfig") }
	cmd := newMCPCommand(svc, "v", d)
	if view, _ := mcpFleetView(cmd, app.NewService(nil, nil), d); view != nil {
		t.Fatal("a stdio server narrows nothing")
	}
	_ = cmd.Flags().Set("transport", "http")
	if view, _ := mcpFleetView(cmd, app.NewService(nil, nil), d); view != nil {
		t.Fatal("an HTTP server without sign-in narrows nothing")
	}
	_ = cmd.Flags().Set("auth-issuer", "https://idp.example")
	view, _ := mcpFleetView(cmd, app.NewService(nil, nil), d)
	// Even a snapshot with no namespace asks whether the caller reads the whole
	// cluster: that decides the services known only from a registry.
	if _, err := view(context.Background(), nil, fleet.NewQuery(&fleet.FleetSnapshot{})); !errors.Is(err, errNobodyReviewed) {
		t.Fatalf("a request nobody reviewed gets no view: %v", err)
	}
	alice := context.WithValue(context.Background(), reviewedKey{}, reviewed{person: authn.Person{User: "alice"}})
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("k8s", "kubernetes", &fleet.Collection{
		Targets: []fleet.RawTarget{{Scope: "shop", Kind: fleet.SourceKindKubernetes, Name: "web", Service: "web"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	// No cluster to ask: nothing shows, and the answer says it is partial.
	got, err := view(alice, nil, fleet.NewQuery(snap))
	if err != nil || len(got.SnapshotForSerialization().Services) != 0 || got.SnapshotForSerialization().Completeness != fleet.CompletenessPartial {
		t.Fatalf("no cluster to ask: %v", err)
	}
}

// writeCLIBundle writes a minimal valid bundle so old/new/fleet revisions resolve
// as local paths in the wiring tests.
func writeCLIBundle(t *testing.T, dir, name, version string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "pactoVersion: \"2.0\"\nservice:\n  name: " + name + "\n  version: \"" + version + "\"\n"
	if err := os.WriteFile(filepath.Join(dir, "pacto.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestImpactProviderForFleet exercises the dashboard /api/fleet/impact provider
// closure: the resolve-error branch, and that an answer is bound to the
// snapshot it is handed (same snapshotId), never a rebuilt one.
func TestImpactProviderForFleet(t *testing.T) {
	svc := app.NewService(nil, nil)
	fleetRoot := t.TempDir()
	writeCLIBundle(t, filepath.Join(fleetRoot, "orders"), "orders", "2.0.0")
	snap, err := svc.Fleet(context.Background(), app.FleetOptions{LocalRoots: []string{fleetRoot}})
	if err != nil {
		t.Fatal(err)
	}
	provide := impactProviderForFleet(svc, true, nil)

	if _, err := provide(context.Background(), snap, "/nonexistent/old", "/nonexistent/new", false); err == nil {
		t.Fatal("expected an error resolving nonexistent revisions")
	}

	oldDir, newDir := t.TempDir(), t.TempDir()
	writeCLIBundle(t, oldDir, "orders", "1.0.0")
	writeCLIBundle(t, newDir, "orders", "2.0.0")
	res, err := provide(context.Background(), snap, oldDir, newDir, false)
	if err != nil {
		t.Fatalf("impact against the handed snapshot: %v", err)
	}
	if res.SnapshotID == "" || res.SnapshotID != snap.SnapshotID {
		t.Errorf("impact snapshotId %q must equal the handed snapshot %q", res.SnapshotID, snap.SnapshotID)
	}
}

// TestDashboardFleetOptions maps detected sources onto fleet options.
func TestDashboardFleetOptions(t *testing.T) {
	// Unset (empty) env → no evidence source added, unconfigured stays disabled.
	t.Setenv("PACTO_EVIDENCE_SOURCE_URL", "")
	// Nothing detected -> nothing configured, and configuredSources says so.
	if got := configuredSources(dashboardFleetOptions("", nil, nil, nil, dashboardSources{})); len(got) != 0 {
		t.Errorf("configuredSources with nothing detected = %v, want none", got)
	}
	// Every source active.
	det := dashboardSources{local: true, cache: true, cluster: &fakeClusterClient{}}
	fopts := dashboardFleetOptions("./svc", []string{"ghcr.io/x/a"}, []string{"prod"}, nil, det)
	if len(fopts.LocalRoots) != 1 || fopts.LocalRoots[0] != "./svc" {
		t.Errorf("LocalRoots = %v", fopts.LocalRoots)
	}
	if len(fopts.OCIRefs) != 1 || fopts.OCIRefs[0] != "ghcr.io/x/a" {
		t.Errorf("OCIRefs = %v", fopts.OCIRefs)
	}
	if !fopts.IncludeCache || !fopts.IncludeK8s || !slices.Equal(fopts.K8sNamespaces, []string{"prod"}) {
		t.Errorf("cache/k8s wiring wrong: %+v", fopts)
	}
	if fopts.Provenance == nil {
		t.Error("dashboard fleet options carry no provenance checker")
	}
	if withClusterContractRefs(context.Background(), fopts, nil, cacheUnfilled()).Provenance != fopts.Provenance {
		t.Error("a refresh does not keep the dashboard's provenance checker")
	}
	if len(fopts.EvidenceURLs) != 0 {
		t.Errorf("expected no evidence URLs with env unset, got %v", fopts.EvidenceURLs)
	}
	want := []string{"local", "oci", "cache", "k8s"}
	if got := configuredSources(fopts); !slices.Equal(got, want) {
		t.Errorf("configuredSources = %v, want %v", got, want)
	}
	// A registry is discovered under, and named as its own source.
	reg := dashboardFleetOptions("", nil, nil, nil, dashboardSources{registry: "ghcr.io/acme"})
	if got := fmt.Sprint(reg.Discover, configuredSources(reg)); got != "[ghcr.io/acme] [registry]" {
		t.Errorf("Discover and configuredSources with a registry = %s", got)
	}
	// A detected local root the caller cannot name is not a local source.
	if got := dashboardFleetOptions("", nil, nil, nil, dashboardSources{local: true}); len(got.LocalRoots) != 0 {
		t.Errorf("LocalRoots = %v, want none without a directory", got.LocalRoots)
	}
}

// TestDashboardFleetOptions_EvidenceURL proves the operator-wired env var adds a
// read-only evidence source even when nothing else was detected.
func TestDashboardFleetOptions_EvidenceURL(t *testing.T) {
	fopts := dashboardFleetOptions("", nil, nil, nil, dashboardSources{evidenceURL: "http://evidence.internal:8080"})
	if len(fopts.EvidenceURLs) != 1 || fopts.EvidenceURLs[0] != "http://evidence.internal:8080" {
		t.Errorf("EvidenceURLs = %v", fopts.EvidenceURLs)
	}
	if got := configuredSources(fopts); !slices.Equal(got, []string{"evidence"}) {
		t.Errorf("configuredSources = %v, want [evidence]", got)
	}
}

// TestDashboardFleetOptions_EvaluatesFreshness is the contradiction one overview
// payload must not contain. The product model decides what counts as recent with
// [fleet.RecentEvidenceWindow] (the overview's recent-evidence list, and an
// observed edge's last-seen), while a target's Stale bit is decided by the build's
// FreshnessWindow -- and a zero window disables staleness classification outright.
// The dashboard set no window, so evidence the very same payload was already too
// old to call recent still rendered as green "Fresh evidence", and the documented
// rule that a target goes stale as its evidence ages past the window never fired
// in the one deployment that consumes an Evidence Server.
func TestDashboardFleetOptions_EvaluatesFreshness(t *testing.T) {
	fopts := dashboardFleetOptions("", nil, nil, nil, dashboardSources{evidenceURL: "http://evidence.internal:8080"})
	if fopts.FreshnessWindow != fleet.RecentEvidenceWindow {
		t.Errorf("FreshnessWindow = %v, want the product recency horizon %v",
			fopts.FreshnessWindow, fleet.RecentEvidenceWindow)
	}
}

// TestDashboardFleetOptionsSetsLiveEdges: only the dashboard turns detected
// trace backends into live edge sources, through one holder for its life.
func TestDashboardFleetOptionsSetsLiveEdges(t *testing.T) {
	if fopts := dashboardFleetOptions("", nil, nil, nil, dashboardSources{}); fopts.LiveEdges == nil {
		t.Fatal("the dashboard set no LiveEdges")
	}
}

// TestDashboardFleetOptions_Traces proves --traces / PACTO_DASHBOARD_TRACES wires
// an observation source into the normal dashboard and enables the fleet alone.
// The path-only form keeps its ad-hoc positional ids — that compatibility is the
// point, so a one-off command line never has to invent persistent identities.
func TestDashboardFleetOptions_Traces(t *testing.T) {
	t.Setenv("PACTO_EVIDENCE_SOURCE_URL", "")
	obs, err := observationSources([]string{"/tmp/a.json", "/tmp/b.json"}, nil)
	if err != nil {
		t.Fatalf("observationSources: %v", err)
	}
	fopts := dashboardFleetOptions("", nil, nil, obs, dashboardSources{})
	if got := configuredSources(fopts); !slices.Equal(got, []string{"observation"}) {
		t.Errorf("configuredSources = %v, want [observation]", got)
	}
	want := []app.ObservationSourceSpec{
		{ID: "observation-1", Path: "/tmp/a.json"},
		{ID: "observation-2", Path: "/tmp/b.json"},
	}
	if !reflect.DeepEqual(fopts.ObservationSources, want) {
		t.Errorf("ObservationSources = %+v, want %+v", fopts.ObservationSources, want)
	}
}

// TestObservationSources_IdentitySurvivesReordering is the identity counterexample
// a declarative configuration must not fail: two named trace sources swap places
// and keep their ids, because the id is declared, not derived from list position.
func TestObservationSources_IdentitySurvivesReordering(t *testing.T) {
	forward, err := observationSources(nil, []string{"a=/mnt/a/traces.json", "b=/mnt/b/traces.json"})
	if err != nil {
		t.Fatalf("observationSources: %v", err)
	}
	reversed, err := observationSources(nil, []string{"b=/mnt/b/traces.json", "a=/mnt/a/traces.json"})
	if err != nil {
		t.Fatalf("observationSources reversed: %v", err)
	}
	byID := func(specs []app.ObservationSourceSpec) map[string]string {
		m := map[string]string{}
		for _, s := range specs {
			m[s.ID] = filepath.Join(s.Root, s.Path)
		}
		return m
	}
	if !reflect.DeepEqual(byID(forward), byID(reversed)) {
		t.Errorf("reordering rewrote identity: %+v vs %+v", forward, reversed)
	}
	if got := byID(forward)["a"]; got != "/mnt/a/traces.json" {
		t.Errorf("source a = %q", got)
	}
}

// TestObservationSources_SameBasenameStaysTwoSources proves identity does not come
// from the filesystem: two sources whose files share a basename are two Data
// Sources, not one.
func TestObservationSources_SameBasenameStaysTwoSources(t *testing.T) {
	got, err := observationSources(nil, []string{"eu=/mnt/eu/traces.json", "us=/mnt/us/traces.json"})
	if err != nil {
		t.Fatalf("observationSources: %v", err)
	}
	// Each source reads inside its own mount, so the two identical file names stay
	// two sources rather than one path shared by both.
	want := []app.ObservationSourceSpec{
		{ID: "eu", Root: "/mnt/eu", Path: "traces.json"},
		{ID: "us", Root: "/mnt/us", Path: "traces.json"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sources = %+v, want %+v", got, want)
	}
}

// TestObservationSources_DeclaresTheFilesOwnDirectoryAsItsRoot pins the rule the
// operator's mount layout depends on: a named source may read inside the
// directory its file sits in, and the root plus the file recompose exactly the
// path that was configured. Nothing else in the container is reachable, whatever
// the mounted volume happens to contain.
func TestObservationSources_DeclaresTheFilesOwnDirectoryAsItsRoot(t *testing.T) {
	const path = "/var/lib/pacto/observation/orders/traces.json"
	got, err := observationSources(nil, []string{"orders=" + path})
	if err != nil {
		t.Fatalf("observationSources: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("sources = %+v, want 1", got)
	}
	if got[0].Root != "/var/lib/pacto/observation/orders" {
		t.Errorf("root = %q, want the file's own mount directory", got[0].Root)
	}
	if joined := filepath.Join(got[0].Root, got[0].Path); joined != path {
		t.Errorf("root+path = %q, want the configured %q", joined, path)
	}
}

// TestObservationSources_AdHocTracesDeclareNoRoot keeps the command line working
// as a command line: a path a person typed names whatever it names, including a
// symlink, because there is no declared mount for it to escape from.
func TestObservationSources_AdHocTracesDeclareNoRoot(t *testing.T) {
	got, err := observationSources([]string{"/tmp/a.json"}, nil)
	if err != nil {
		t.Fatalf("observationSources: %v", err)
	}
	if len(got) != 1 || got[0].Root != "" || got[0].Path != "/tmp/a.json" {
		t.Errorf("sources = %+v, want an unrooted /tmp/a.json", got)
	}
}

// TestObservationSources_Rejects covers the configuration counterexamples: a
// duplicate identity (including one colliding with a positional --traces id) and
// the malformed NAME=PATH forms. None of them may be silently repaired.
func TestObservationSources_Rejects(t *testing.T) {
	for _, tc := range []struct {
		name   string
		traces []string
		named  []string
		want   string
	}{
		{"duplicate named", nil, []string{"a=/x.json", "a=/y.json"}, `duplicate observation source name "a"`},
		{"collides with positional", []string{"/x.json"}, []string{"observation=/y.json"}, `duplicate observation source name "observation"`},
		{"no separator", nil, []string{"/x.json"}, `invalid --trace-source "/x.json"`},
		{"empty name", nil, []string{"=/x.json"}, `invalid --trace-source "=/x.json"`},
		{"empty path", nil, []string{"a="}, `invalid --trace-source "a="`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := observationSources(tc.traces, tc.named)
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want it to contain %q", err, tc.want)
			}
		})
	}
}

// TestObservationSources_PathMayContainEquals proves the NAME=PATH split is on the
// FIRST separator, so a path carrying an "=" is configuration, not a parse error.
func TestObservationSources_PathMayContainEquals(t *testing.T) {
	got, err := observationSources(nil, []string{"a=/mnt/x=y/traces.json"})
	if err != nil {
		t.Fatalf("observationSources: %v", err)
	}
	if len(got) != 1 || got[0].Root != "/mnt/x=y" || got[0].Path != "traces.json" {
		t.Errorf("sources = %+v", got)
	}
}

// TestManagerFleetProvider covers the dashboard's Manager-backed fleet provider:
// the lazy first build (ErrNoSnapshot -> refresh -> query) and the served-cached
// path, plus the refresh-error path on a cancelled context.
func TestManagerFleetProvider(t *testing.T) {
	svc := app.NewService(nil, nil)
	dir := t.TempDir()
	mgr := fleet.NewManager(func(ctx context.Context) (*fleet.FleetSnapshot, error) {
		return svc.Fleet(ctx, app.FleetOptions{LocalRoots: []string{dir}})
	})
	provider := managerFleetProvider(mgr)

	// First call: no snapshot yet -> coalesced build then query.
	q, err := provider(context.Background())
	if err != nil || q == nil {
		t.Fatalf("first call: q=%v err=%v", q, err)
	}
	// Second call: served from the published snapshot.
	q2, err := provider(context.Background())
	if err != nil || q2 != q {
		t.Fatalf("second call should serve the same query: %v", err)
	}
	// A new snapshot reads a new query.
	if err := mgr.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if q3, err := provider(context.Background()); err != nil || q3 == q {
		t.Fatalf("a new snapshot should read a new query: %v", err)
	}

	// A fresh manager whose first build is triggered with a cancelled context
	// returns the refresh error.
	mgr2 := fleet.NewManager(func(ctx context.Context) (*fleet.FleetSnapshot, error) {
		return svc.Fleet(ctx, app.FleetOptions{LocalRoots: []string{dir}})
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := managerFleetProvider(mgr2)(ctx); err == nil {
		t.Fatal("cancelled first build should return an error")
	}
}

// fakeClusterClient is a k8sclient.K8sClient the cluster-discovery tests drive
// directly: listJSON is the CR list the operator would have written, and listErr
// stands in for a cluster that cannot be read.
type fakeClusterClient struct {
	listJSON string
	listErr  error
	asked    []string
	// workloads is the list body of a workload resource, by resource name.
	workloads map[string]string
}

func (c *fakeClusterClient) PreferredVersions(context.Context, ...string) (map[string]string, error) {
	return nil, nil
}

func (c *fakeClusterClient) DiscoverCRD(context.Context) (*k8sclient.CRDDiscovery, error) {
	return &k8sclient.CRDDiscovery{Found: true, ResourceName: "pactos"}, nil
}
func (c *fakeClusterClient) ClusterIdentity(context.Context, string) (kubecluster.Identity, error) {
	return kubecluster.Identity{}, errors.New("reading the cluster id: forbidden")
}

// ListPage reads the workloads of a resource, by default none.
func (c *fakeClusterClient) ListPage(_ context.Context, gvr schema.GroupVersionResource, _, _ string) ([]byte, string, error) {
	return []byte(cmp.Or(c.workloads[gvr.Resource], `{"items":[]}`)), "", nil
}

func (c *fakeClusterClient) ListJSON(_ context.Context, _ k8sclient.CRDDiscovery, ns string) ([]byte, error) {
	c.asked = append(c.asked, ns)
	if c.listErr != nil {
		return nil, c.listErr
	}
	return []byte(c.listJSON), nil
}

// TestClusterContractRefs proves the callback exists only when a cluster client
// was built, and that an unreadable cluster DEGRADES to no references rather
// than failing the refresh: the Kubernetes source reports its own unavailability,
// and failing here would take the local, OCI and cache baselines down with it.
func TestClusterContractRefs(t *testing.T) {
	if got := clusterContractRefs(nil, nil); got != nil {
		t.Error("expected no callback without a cluster client")
	}
	unreadable := clusterContractRefs([]k8sclient.K8sClient{&fakeClusterClient{listErr: errors.New("cluster unreachable")}}, nil)
	if unreadable == nil {
		t.Fatal("expected a callback when a cluster client was built")
	}
	if got := unreadable(context.Background()); got != nil {
		t.Errorf("an unreadable cluster contributed %v, want no references", got)
	}
	listed := &fakeClusterClient{listJSON: `{"items":[]}`}
	other := &fakeClusterClient{listJSON: `{"items":[]}`}
	clusterContractRefs([]k8sclient.K8sClient{listed, other}, []string{"ledger", "payments"})(context.Background())
	if !slices.Equal(listed.asked, []string{"ledger", "payments"}) || !slices.Equal(other.asked, listed.asked) {
		t.Errorf("asked %q and %q, want each namespace of the list in every context", listed.asked, other.asked)
	}
}

// TestClusterContractRefs_ExactRefsPrecedeTheirRepository is the ordering
// counterexample. [fleetsrc.ContractRefs] emits both the exact ref a target runs
// and the repository that ref names, sorted ASCENDING — and a bare repository is
// a prefix of its own tagged form, so it sorts first. Both fold into one revision
// key and the merge keeps the FIRST arrival's requested ref, so ascending order
// records every pinned target as having requested a bare repository. The exact
// ref has to arrive first.
func TestClusterContractRefs_ExactRefsPrecedeTheirRepository(t *testing.T) {
	client := &fakeClusterClient{listJSON: `{"items":[
		{"metadata":{"name":"orders","namespace":"prod"},
		 "status":{"contract":{"serviceName":"orders","resolvedRef":"reg.svc:5000/demo/orders:1.0.0"}}},
		{"metadata":{"name":"checkout","namespace":"prod"},
		 "status":{"contract":{"serviceName":"checkout","resolvedRef":"reg.svc:5000/demo/checkout@sha256:abc"}}}
	]}`}
	got := clusterContractRefs([]k8sclient.K8sClient{client}, nil)(context.Background())
	for exact, repo := range map[string]string{
		"reg.svc:5000/demo/orders:1.0.0":        "reg.svc:5000/demo/orders",
		"reg.svc:5000/demo/checkout@sha256:abc": "reg.svc:5000/demo/checkout",
	} {
		at, repoAt := slices.Index(got, exact), slices.Index(got, repo)
		if at < 0 || repoAt < 0 {
			t.Fatalf("expected both %q and %q in %v", exact, repo, got)
		}
		if at > repoAt {
			t.Errorf("%q must precede its repository %q in %v", exact, repo, got)
		}
	}
}

// TestClusterContractRefs_ExactRefsPrecedeAcrossClusters: one cluster runs
// pay:1.0.0 and another pay:1.2.0; the bare repository comes after both exact
// refs, so neither cluster's pinned target reads as a bare request.
func TestClusterContractRefs_ExactRefsPrecedeAcrossClusters(t *testing.T) {
	pacto := func(ref string) *fakeClusterClient {
		return &fakeClusterClient{listJSON: `{"items":[{"metadata":{"name":"pay","namespace":"prod"},
		 "status":{"contract":{"serviceName":"pay","resolvedRef":"` + ref + `"}}}]}`}
	}
	got := clusterContractRefs([]k8sclient.K8sClient{pacto("r/pay:1.0.0"), pacto("r/pay:1.2.0")}, nil)(context.Background())
	if !slices.Equal(got, []string{"r/pay:1.2.0", "r/pay:1.0.0", "r/pay"}) {
		t.Errorf("refs %v, want every exact ref before the bare repository, once", got)
	}
}

// TestWithClusterContractRefs proves each refresh asks the cluster again and
// merges what it reports behind the explicitly configured refs, without
// duplicating a ref both already name.
func TestWithClusterContractRefs(t *testing.T) {
	base := app.FleetOptions{OCIRefs: []string{"ghcr.io/x/a", "reg.svc:5000/demo/orders"}}
	ctx := context.Background()

	// No callback at all, and a cluster that reports nothing, both leave the
	// configured refs exactly as they are.
	for name, discover := range map[string]func(context.Context) []string{
		"no cluster":    nil,
		"empty cluster": func(context.Context) []string { return nil },
	} {
		t.Run(name, func(t *testing.T) {
			got := withClusterContractRefs(ctx, base, discover, cacheUnfilled())
			if !reflect.DeepEqual(got.OCIRefs, base.OCIRefs) {
				t.Errorf("OCIRefs = %v, want %v", got.OCIRefs, base.OCIRefs)
			}
		})
	}

	calls := 0
	discover := func(context.Context) []string {
		calls++
		return []string{"reg.svc:5000/demo/orders", "reg.svc:5000/demo/checkout@sha256:abc"}
	}
	got := withClusterContractRefs(ctx, base, discover, cacheUnfilled())
	want := []string{
		"ghcr.io/x/a",
		"reg.svc:5000/demo/orders",
		"reg.svc:5000/demo/checkout@sha256:abc",
	}
	if !reflect.DeepEqual(got.OCIRefs, want) {
		t.Errorf("OCIRefs = %v, want %v", got.OCIRefs, want)
	}
	if base.OCIRefs[0] != "ghcr.io/x/a" || len(base.OCIRefs) != 2 {
		t.Errorf("the configured options were mutated: %v", base.OCIRefs)
	}
	// A second refresh re-asks rather than reusing the first answer.
	withClusterContractRefs(ctx, base, discover, cacheUnfilled())
	if calls != 2 {
		t.Errorf("discover called %d times, want 2", calls)
	}
}

// cacheUnfilled is the lifecycle of a run that may use the cache, started with
// nothing in it and has pulled nothing into it yet.
func cacheUnfilled() cacheLifecycle {
	return cacheLifecycle{permitted: true, materialized: func() bool { return false }}
}

// TestCacheLifecycle_Contributes pins the three dimensions apart. Discovery is
// deliberately absent from all of them: whether a ref happened to be readable in
// this refresh says nothing about whether the cache holds a baseline.
func TestCacheLifecycle_Contributes(t *testing.T) {
	filled, empty := func() bool { return true }, func() bool { return false }
	for name, tc := range map[string]struct {
		lifecycle cacheLifecycle
		want      bool
	}{
		"nothing to read yet":      {cacheLifecycle{permitted: true, materialized: empty}, false},
		"startup found a cache":    {cacheLifecycle{permitted: true, baseline: true, materialized: empty}, true},
		"this session filled it":   {cacheLifecycle{permitted: true, materialized: filled}, true},
		"--no-cache over a full 1": {cacheLifecycle{baseline: true, materialized: filled}, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := tc.lifecycle.contributes(); got != tc.want {
				t.Errorf("contributes() = %v, want %v", got, tc.want)
			}
		})
	}
}

// cacheHarness points the OCI disk cache at a private directory and returns a
// service over a REAL CachedStore in front of a registry the test controls.
func cacheHarness(t *testing.T) (*app.Service, *oci.CachedStore, *testutil.MockBundleStore) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	reg := &testutil.MockBundleStore{}
	store := oci.NewCachedStore(reg)
	return app.NewService(store, nil), store, reg
}

// offline makes every registry call fail, leaving the disk cache as the only
// thing that can answer.
func offline(reg *testutil.MockBundleStore) {
	down := errors.New("registry unreachable")
	reg.PullFn = func(context.Context, string) (*contract.Bundle, error) { return nil, down }
	reg.ResolveFn = func(context.Context, string) (string, error) { return "", down }
	reg.ListTagsFn = func(context.Context, string) ([]string, error) { return nil, down }
}

// sourceOfKind returns the snapshot's source of the given kind, or nil.
func sourceOfKind(snap *fleet.FleetSnapshot, kind string) *fleet.SourceState {
	for i, s := range snap.Sources {
		if s.Kind == kind {
			return &snap.Sources[i]
		}
	}
	return nil
}

// TestCacheLifecycle_TheCacheThisSessionFilledOutlivesDiscovery walks the
// operator-startup sequence. The pod's cache is an emptyDir, so startup finds
// nothing; refs appear once the operator has reconciled a Pacto CR; the pulls
// fill the cache. A later Kubernetes read that fails or returns nothing must not
// take that baseline away — it is the only thing left that can answer.
func TestCacheLifecycle_TheCacheThisSessionFilledOutlivesDiscovery(t *testing.T) {
	ctx := context.Background()
	svc, store, reg := cacheHarness(t)
	const ref = "reg.svc:5000/demo/orders:1.0.0"
	cache := cacheLifecycle{permitted: true, materialized: cacheMaterialization(store)}

	// Refresh 1: no cluster references yet, and nothing in the cache to read.
	first := withClusterContractRefs(ctx, app.FleetOptions{}, func(context.Context) []string { return nil }, cache)
	if first.IncludeCache {
		t.Error("nothing has been pulled and startup found nothing: there is no baseline to publish")
	}

	// Refresh 2: the operator has resolved a contract, so the refresh pulls it —
	// and that pull is what materializes the cache.
	second := withClusterContractRefs(ctx, app.FleetOptions{}, func(context.Context) []string { return []string{ref} }, cache)
	if _, err := svc.Fleet(ctx, second); err != nil {
		t.Fatalf("Fleet() error: %v", err)
	}
	if !store.Materialized() {
		t.Fatal("the pull did not fill the disk cache")
	}

	// Refresh 3: the cluster read comes back empty (or failed). The baseline the
	// session just wrote must still be read, and must still answer with the
	// registry gone.
	offline(reg)
	third := withClusterContractRefs(ctx, app.FleetOptions{}, func(context.Context) []string { return nil }, cache)
	if !third.IncludeCache {
		t.Fatal("a cache this session filled must survive a refresh that discovers nothing")
	}
	snap, err := svc.Fleet(ctx, third)
	if err != nil {
		t.Fatalf("offline Fleet() error: %v", err)
	}
	got := sourceOfKind(snap, "cache")
	if got == nil {
		t.Fatal("no cache source in the snapshot")
	}
	if got.Status != fleet.SourceAvailable || got.RevisionCount == 0 {
		t.Fatalf("cache source = %s with %d revisions, want an available baseline", got.Status, got.RevisionCount)
	}

	// And it is on DISK, not merely in this store's memory: a second process over
	// the same cache directory, with the registry down, reads the same baseline.
	cold := app.NewService(oci.NewCachedStore(reg), nil)
	coldSnap, err := cold.Fleet(ctx, app.FleetOptions{IncludeCache: true})
	if err != nil {
		t.Fatalf("cold Fleet() error: %v", err)
	}
	if s := sourceOfKind(coldSnap, "cache"); s == nil || s.RevisionCount != got.RevisionCount {
		t.Fatalf("a cold store read %v from the same cache directory, want %d revisions", s, got.RevisionCount)
	}
}

// TestCacheLifecycle_NoCacheNeverPublishesWhatWasAlreadyThere holds the
// documented cold start: --no-cache excludes the entries that were on disk
// before the process started. The walk behind a cache source cannot tell those
// from this session's, and the store refuses to read them, so publishing the
// source at all yields a baseline made of limitations.
func TestCacheLifecycle_NoCacheNeverPublishesWhatWasAlreadyThere(t *testing.T) {
	ctx := context.Background()
	svc, store, reg := cacheHarness(t)
	const preexisting = "reg.svc:5000/demo/orders:9.9.9"
	const session = "reg.svc:5000/demo/orders:1.0.0"

	// Something was already in the cache when the process started.
	if _, err := oci.NewCachedStore(reg).Pull(ctx, preexisting); err != nil {
		t.Fatalf("seeding the cache: %v", err)
	}
	store.DisableCache() // --no-cache
	cache := cacheLifecycle{permitted: false, materialized: cacheMaterialization(store)}

	opts := withClusterContractRefs(ctx, app.FleetOptions{}, func(context.Context) []string { return []string{session} }, cache)
	if opts.IncludeCache {
		t.Fatal("--no-cache must not publish a cache source over pre-existing entries")
	}
	snap, err := svc.Fleet(ctx, opts)
	if err != nil {
		t.Fatalf("Fleet() error: %v", err)
	}
	if s := sourceOfKind(snap, "cache"); s != nil {
		t.Fatalf("cold start published a cache source: %+v", s)
	}
	for key := range snap.Revisions {
		if strings.Contains(string(key), "9.9.9") {
			t.Fatalf("a pre-existing cache entry reached the snapshot: %s", key)
		}
	}
	// Same-session materialization keeps its documented behavior: the pull
	// happened, it was persisted, and its revision is in the snapshot — via the
	// registry source, not by re-opening the cold cache.
	if !store.Materialized() {
		t.Error("--no-cache must still persist this session's pulls")
	}
	if len(snap.Revisions) != 1 {
		t.Errorf("revisions = %d, want only the one this session pulled", len(snap.Revisions))
	}
	// A later refresh does not change its mind once the cache has content.
	if again := withClusterContractRefs(ctx, app.FleetOptions{}, nil, cache); again.IncludeCache {
		t.Error("--no-cache is a promise about pre-existing state, not a first-refresh rule")
	}
}

// TestCacheLifecycle_NoCapabilityInventsNoSource: a dashboard whose store cannot
// cache anything has no baseline to offer. Deriving the cache from "there are
// OCI refs" published an unavailable cache source that never existed.
func TestCacheLifecycle_NoCapabilityInventsNoSource(t *testing.T) {
	ctx := context.Background()
	svc := app.NewService(nil, nil)
	cache := cacheLifecycle{permitted: true, materialized: cacheMaterialization(nil)}

	opts := withClusterContractRefs(ctx, app.FleetOptions{}, func(context.Context) []string {
		return []string{"reg.svc:5000/demo/orders:1.0.0"}
	}, cache)
	if opts.IncludeCache {
		t.Fatal("a store that cannot cache has nothing to contribute")
	}
	snap, err := svc.Fleet(ctx, opts)
	if err != nil {
		t.Fatalf("Fleet() error: %v", err)
	}
	if s := sourceOfKind(snap, "cache"); s != nil {
		t.Fatalf("invented a cache source: %+v", s)
	}
}

// TestFleetSearch_StatusFlagNamesEveryStatus is the CLI half of the same promise
// the MCP enum makes (TestFleetSearch_StatusEnumIsTheWholeVocabulary): the
// parenthesised list in `--status` help is the only place a human learns what is
// askable, and it had drifted to five values while the filter accepted seven. A
// reader sweeping the documented list reported a fleet with no Warning and no
// Reference services in it.
func TestFleetSearch_StatusFlagNamesEveryStatus(t *testing.T) {
	search, _, err := newFleetCommand(app.NewService(nil, nil), viper.New(), deps{}, &runRecorder{}).Find([]string{"search"})
	if err != nil {
		t.Fatalf("find search subcommand: %v", err)
	}
	usage := search.Flags().Lookup("status").Usage
	lo, hi := strings.Index(usage, "("), strings.LastIndex(usage, ")")
	if lo < 0 || hi < lo {
		t.Fatalf("--status help names no vocabulary: %q", usage)
	}
	got := strings.Split(usage[lo+1:hi], ", ")
	slices.Sort(got)
	if want := fleet.CanonicalStatuses(); !slices.Equal(got, want) {
		t.Errorf("--status help advertises %v, want the canonical vocabulary %v", got, want)
	}
}

// TestManagerPublishedNeverBuilds: the published-only provider answers nil
// at once while the first build is still running, and the snapshot after.
func TestManagerPublishedNeverBuilds(t *testing.T) {
	release := make(chan struct{})
	mgr := fleet.NewManager(func(context.Context) (*fleet.FleetSnapshot, error) {
		<-release
		return &fleet.FleetSnapshot{}, nil
	})
	go func() { _ = mgr.Refresh(context.Background()) }()
	published := managerPublished(mgr)
	done := make(chan *fleet.Query, 1)
	go func() { done <- published() }()
	select {
	case q := <-done:
		if q != nil {
			t.Fatalf("nothing is published yet, got %v", q)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the published-only provider waited on the build")
	}
	close(release)
	deadline := time.Now().Add(3 * time.Second)
	for published() == nil {
		if time.Now().After(deadline) {
			t.Fatal("the finished build was never served")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestMCPFleetSourceRefreshesAfterInterval: calls inside the refresh interval
// share one snapshot; a call after it rebuilds; a failed rebuild keeps the last
// good snapshot and is not retried until the interval passes again; a
// cancelled request never reaches the build, which runs on the lifetime
// context; a failed first build fails startup.
func TestMCPFleetSourceRefreshesAfterInterval(t *testing.T) {
	life := context.Background()
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	now := func() time.Time { return clock }
	builds, fail := 0, false
	build := func(ctx context.Context) (*fleet.FleetSnapshot, error) {
		if ctx.Err() != nil {
			t.Error("the build must run on the lifetime context, not the request's")
		}
		builds++
		if fail {
			return nil, errors.New("source down")
		}
		return &fleet.FleetSnapshot{SnapshotID: "s" + strconv.Itoa(builds)}, nil
	}
	src, err := mcpFleetSource(life, build, 30*time.Second, now)
	if err != nil || builds != 1 {
		t.Fatalf("startup: builds=%d err=%v", builds, err)
	}
	call := func(at time.Duration, wantID string, wantBuilds int) {
		t.Helper()
		clock = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(at)
		q, err := src(context.Background())
		if err != nil || q.SnapshotID() != wantID || builds != wantBuilds {
			t.Errorf("+%s: snapshot %v builds %d err %v, want %s and %d builds", at, q, builds, err, wantID, wantBuilds)
		}
	}
	call(0, "s1", 1)
	call(29*time.Second, "s1", 1)
	call(30*time.Second, "s2", 2)
	fail = true
	call(60*time.Second, "s2", 3) // failed: last good stays
	call(61*time.Second, "s2", 3) // not retried inside the interval
	fail = false
	call(90*time.Second, "s4", 4)

	if _, err := mcpFleetSource(life, func(context.Context) (*fleet.FleetSnapshot, error) {
		return nil, errors.New("broken source")
	}, time.Second, now); err == nil {
		t.Error("a failed first build must fail startup")
	}
}

// TestMCPFleetSourceCancelledCallDoesNotWait: a cancelled call that triggers a
// rebuild answers from the last good snapshot without waiting for the build,
// and the build, on the lifetime context, still publishes.
func TestMCPFleetSourceCancelledCallDoesNotWait(t *testing.T) {
	// The background build reads the clock while the test advances it.
	var clock atomic.Int64
	clock.Store(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).UnixNano())
	advance := func(d time.Duration) { clock.Add(int64(d)) }
	release := make(chan struct{})
	var builds atomic.Int32
	src, err := mcpFleetSource(context.Background(), func(ctx context.Context) (*fleet.FleetSnapshot, error) {
		if n := builds.Add(1); n > 1 {
			<-release
		}
		return &fleet.FleetSnapshot{SnapshotID: "s" + strconv.Itoa(int(builds.Load()))}, ctx.Err()
	}, 30*time.Second, func() time.Time { return time.Unix(0, clock.Load()).UTC() })
	if err != nil {
		t.Fatal(err)
	}
	advance(time.Minute)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if q, err := src(cancelled); err != nil || q.SnapshotID() != "s1" {
		t.Errorf("cancelled call = %v, %v; want s1 at once", q, err)
	}
	close(release)
	advance(time.Second) // not due: no new build
	for range 100 {
		if q, _ := src(context.Background()); q.SnapshotID() == "s2" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the rebuild never published")
}

// TestMCPDashboardURL: --dashboard-url reaches the fleet server, and without
// --fleet it is an error naming both flags.
func TestMCPDashboardURL(t *testing.T) {
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", defaultDeps())
	cmd.SetContext(context.Background())
	local := t.TempDir()
	if err := os.MkdirAll(filepath.Join(local, "orders"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(local, "orders", "pacto.yaml"), []byte("pactoVersion: \"2.0\"\nservice:\n  name: orders\n  version: \"1.0.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"fleet": "true", "local": local, "dashboard-url": "https://dash.example/"} {
		if err := cmd.Flags().Set(k, v); err != nil {
			t.Fatal(err)
		}
	}
	server, err := buildMCPServer(cmd, svc, "v", nil, defaultDeps())
	if err != nil {
		t.Fatal(err)
	}
	ct, st := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(context.Background(), st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "c", Version: "1"}, nil).Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_fleet_search", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if text := res.Content[0].(*mcpsdk.TextContent).Text; !strings.Contains(text, "https://dash.example/#/fleet/services/") {
		t.Errorf("search answer carries no dashboard href:\n%s", text)
	}

	root := NewRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"})
	root.SetArgs([]string{"mcp", "--dashboard-url", "https://dash.example/"})
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	if err := root.Execute(); err == nil || !strings.Contains(err.Error(), "--dashboard-url") || !strings.Contains(err.Error(), "--fleet") {
		t.Errorf("--dashboard-url without --fleet: %v", err)
	}
}

// TestMCPStatsRegistryNeedsFleet: pacto_stats is a fleet tool, so the flag
// that serves it is refused without --fleet instead of silently ignored.
func TestMCPStatsRegistryNeedsFleet(t *testing.T) {
	root := NewRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"})
	root.SetArgs([]string{"mcp", "--stats-read-registry", "r.example/s"})
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	if err := root.Execute(); !errors.Is(err, errStatsRegistryNeedsFleet) {
		t.Errorf("--stats-read-registry without --fleet: %v", err)
	}
}

// TestMCPFleetSourceServesTheFleet (cold test 6, B5): a fleet source or a
// registry turns the fleet reads on without --fleet, so the server an agent
// is given with one never answers that pacto_fleet_get is not served.
func TestMCPFleetSourceServesTheFleet(t *testing.T) {
	for _, args := range [][]string{{"--detected", "k8s:pacto/pacto-detected"}, {"--registry", "ghcr.io/acme"}, {"--target-state", "x.yaml"}} {
		cmd := NewRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"})
		mcp, _, err := cmd.Find([]string{"mcp"})
		if err != nil {
			t.Fatal(err)
		}
		if err := mcp.ParseFlags(args); err != nil {
			t.Fatal(err)
		}
		impliedFleet(mcp, false)
		if on, _ := mcp.Flags().GetBool("fleet"); !on || mcp.Annotations[fleetTurnedOnBy] != args[0] {
			t.Errorf("%v: --fleet stays off, or the flag that turned it on is not recorded: %v", args, mcp.Annotations)
		}
	}
	cmd := NewRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"})
	mcp, _, _ := cmd.Find([]string{"mcp"})
	_ = mcp.ParseFlags([]string{"--registry", "ghcr.io/acme"})
	impliedFleet(mcp, true)
	if on, _ := mcp.Flags().GetBool("fleet"); on {
		t.Error("the publish server keeps its own tools")
	}
	// The registry feeds the fleet through its organization index (cold
	// test r14 C19), unless --index names another.
	for args, want := range map[string]string{"--registry ghcr.io/acme": "ghcr.io/acme/pacto-index", "--fleet --registry ghcr.io/acme": "ghcr.io/acme/pacto-index",
		"--registry ghcr.io/acme --index ghcr.io/other/pacto-index": "ghcr.io/other/pacto-index", "--detected k8s:pacto/pacto-detected": ""} {
		m, _, _ := NewRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}).Find([]string{"mcp"})
		if err := m.ParseFlags(strings.Fields(args)); err != nil {
			t.Fatal(err)
		}
		impliedFleet(m, false)
		if got, _ := m.Flags().GetString("index"); got != want {
			t.Errorf("%s: --index = %q, want %q", args, got, want)
		}
	}
	mcp2, _, _ := NewRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}).Find([]string{"mcp"})
	impliedFleet(mcp2, false)
	if on, _ := mcp2.Flags().GetBool("fleet"); on {
		t.Error("no source: --fleet stays off")
	}
}

// TestDashboardFleetOptions_Mira proves --mira-source / PACTO_DASHBOARD_MIRA_SOURCES
// adds Mira sources and names them in the startup banner.
func TestDashboardFleetOptions_Mira(t *testing.T) {
	fopts := dashboardFleetOptions("", nil, nil, nil, dashboardSources{miraURLs: []string{"http://mira:4318"}})
	if !slices.Equal(fopts.MiraURLs, []string{"http://mira:4318"}) {
		t.Errorf("MiraURLs = %v", fopts.MiraURLs)
	}
	if got := configuredSources(app.FleetOptions{MiraURLs: []string{"x"}}); !slices.Equal(got, []string{"mira"}) {
		t.Errorf("configuredSources = %v, want [mira]", got)
	}
}

// TestConfiguredSourcesNamesDetection: --detected is a configured source the
// startup banner names.
func TestConfiguredSourcesNamesDetection(t *testing.T) {
	fopts := dashboardFleetOptions("./svc", nil, nil, nil, dashboardSources{local: true, detected: "k8s:pacto-system/pacto-operator-detected"})
	if fopts.Detected != "k8s:pacto-system/pacto-operator-detected" {
		t.Errorf("Detected = %q", fopts.Detected)
	}
	if got := configuredSources(fopts); !slices.Equal(got, []string{"local", "detection"}) {
		t.Errorf("configuredSources = %v, want [local detection]", got)
	}
}

// TestDetectionAloneIsNoDataSource: detection only adds hints to a fleet, so
// a dashboard with nothing else still refuses to start.
func TestDetectionAloneIsNoDataSource(t *testing.T) {
	isolateHost(t)
	_, err := runDashboard(t, app.NewService(nil, nil), viper.New(), t.TempDir(), "--port", "0", "--detected", "/tmp/detected.json")
	if err == nil || !strings.Contains(err.Error(), "no data sources detected") {
		t.Fatalf("err = %v, want the no data sources refusal", err)
	}
}

// TestFleetAndDashboardSetRegistryProbe: both surfaces probe the registries
// their OCI refs read, so each shows a Registry row per host.
func TestFleetAndDashboardSetRegistryProbe(t *testing.T) {
	if fleetOptions(newFleetCommand(app.NewService(nil, nil), viper.New(), deps{}, &runRecorder{})).RegistryProbe == nil {
		t.Error("the fleet CLI sets no registry probe")
	}
	if dashboardFleetOptions("", nil, nil, nil, dashboardSources{}).RegistryProbe == nil {
		t.Error("the dashboard sets no registry probe")
	}
}

// TestMCPSignInLine: an MCP server signs callers in against the current
// context and warns when --context leaves it unread.
func TestMCPSignInLine(t *testing.T) {
	if got := mcpSignInLine(app.FleetOptions{IncludeK8s: true, K8sContexts: []string{"eu"}}); !strings.HasPrefix(got, "Sign-in cluster: the current context") || strings.Contains(got, "--k8s") {
		t.Errorf("read: %q", got)
	}
	if got := mcpSignInLine(app.FleetOptions{K8sContexts: []string{"eu"}}); !strings.Contains(got, "add --k8s") {
		t.Errorf("unread: %q", got)
	}
}
