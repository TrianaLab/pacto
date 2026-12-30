package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/authn"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/detect"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

const parityState = "state:\n  type: stateless\n  persistence:\n    scope: local\n    durability: ephemeral\n  dataCriticality: low\n"

// parityFixture writes the inputs every surface reads: a bundle tree with an
// unowned service and an offering whose consumer has no provisioning report,
// targets in the prod, staging and secret namespaces, a trace file with an
// observed-only call and app and lonely calling the external api.stripe.com, an Evidence Server that is down and one whose evidence
// is old. It returns the fleet source flags.
func parityFixture(t *testing.T) []string {
	t.Helper()
	root := t.TempDir()
	write := func(dir, body string) {
		mustWriteFile(t, filepath.Join(root, dir, "pacto.yaml"), "pactoVersion: \"2.4\"\nservice:\n"+body+"workload: service\n"+parityState)
	}
	write("postgresql", "  name: postgresql\n  version: \"16.1.0\"\n  offering: postgresql\n  owner:\n    team: infra-data\n")
	write("app", "  name: app\n  version: \"1.0.0\"\n  owner:\n    team: shop\ndependencies:\n  - name: postgresql\n    ref: oci://ghcr.io/acme/postgresql\n    required: true\n    compatibility: ^16.0.0\n")
	// An older app revision with no dependency, so app's changes hold one
	// declared change every surface must carry.
	write("app-0.9", "  name: app\n  version: \"0.9.0\"\n  owner:\n    team: shop\n")
	write("lonely", "  name: lonely\n  version: \"1.0.0\"\n")
	traces := filepath.Join(t.TempDir(), "traces.json")
	mustWriteFile(t, traces, `{"resourceSpans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"app"}}]},"scopeSpans":[{"spans":[{"kind":3,"attributes":[{"key":"peer.service","value":{"stringValue":"lonely"}}]},`+
		`{"kind":3,"attributes":[{"key":"server.address","value":{"stringValue":"api.stripe.com"}}]}]}]},`+
		`{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"lonely"}}]},"scopeSpans":[{"spans":[{"kind":3,"attributes":[{"key":"server.address","value":{"stringValue":"api.stripe.com"}}]}]}]},`+
		`{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"k8s:prod/Deployment/worker"}}]},"scopeSpans":[{"spans":[{"kind":3,"attributes":[{"key":"peer.service","value":{"stringValue":"k8s:secret/StatefulSet/ledger"}}]}]}]}]}`)
	// The cluster: the checkout Pacto in prod took over the checkout
	// Deployment, which ran with no contract a month before it, and worker (in
	// prod) calls ledger (in secret), two workloads no contract describes.
	fakeKubeAPI(t, `{"metadata":{"name":"checkout","namespace":"prod","creationTimestamp":"2026-01-01T00:00:00Z"},"spec":{"target":{"serviceName":"checkout"}},"status":{"contract":{"serviceName":"checkout"}}}`,
		map[string]string{
			"deployments":  `{"metadata":{"name":"checkout","namespace":"prod","creationTimestamp":"2025-12-01T00:00:00Z"}},{"metadata":{"name":"worker","namespace":"prod"}}`,
			"statefulsets": `{"metadata":{"name":"ledger","namespace":"secret"}}`,
		})
	down := testutil.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	old := testutil.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"schemaVersion":"pacto.dev/evidence-source/v2","health":{"status":"ready","subjects":2},"targets":[{"subject":"app","service":"app","producer":"prod","compliance":"Compliant","coverage":{"evaluated":3,"required":3},"evidenceAt":"2026-01-01T00:00:00Z","acceptedAt":"2026-01-01T00:00:00Z"},{"subject":"lonely","service":"lonely","producer":"prod","compliance":"Unknown","coverage":{"evaluated":0,"required":3},"evidenceAt":"2026-01-01T00:00:00Z","acceptedAt":"2026-01-01T00:00:00Z"}]}`))
	}))
	t.Cleanup(down.Close)
	t.Cleanup(old.Close)
	targets := filepath.Join(t.TempDir(), "targets.yaml")
	mustWriteFile(t, targets, "schemaVersion: pacto.dev/fleet-targets/v1\ntargets:\n"+
		"  - {scope: prod, kind: kubernetes, name: app, service: app, compliance: Compliant}\n"+
		"  - {scope: staging, kind: kubernetes, name: postgresql, service: postgresql, compliance: Unknown}\n"+
		"  - {scope: secret, kind: kubernetes, name: lonely, service: lonely, compliance: NonCompliant}\n")
	return []string{"--local", root, "--target-state", targets, "--traces", traces, "--evidence-url", down.URL, "--evidence-url", old.URL, "--freshness", "1m", "--k8s"}
}

func mustWriteFile(t *testing.T, path, body string) {
	t.Helper()
	expect(t, os.MkdirAll(filepath.Dir(path), 0o755) == nil && os.WriteFile(path, []byte(body), 0o644) == nil, "write %s", path)
}

// cliJSON runs pacto args with the fixture flags and JSON output.
func cliJSON(t *testing.T, flags []string, args ...string) string {
	t.Helper()
	t.Setenv("PACTO_NO_UPDATE_CHECK", "1")
	root := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	root.SetArgs(append(append(args, flags...), "--output-format", "json"))
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&bytes.Buffer{})
	expect(t, root.Execute() == nil, "pacto %v", args)
	return out.String()
}

// parityWorker and parityCheckout are the fixture's inferred worker and the
// key of the inferred checkout the checkout Pacto replaced.
var (
	parityWorker   = string(fleet.NewServiceKey("k8s:prod/Deployment/worker"))
	parityCheckout = string(fleet.NewServiceKey("k8s:prod/Deployment/checkout"))
)

// parityQuery is one question asked of every surface.
type parityQuery struct {
	name  string
	cli   []string
	tool  string
	args  map[string]any
	route string
}

func parityQueries(revision string) []parityQuery {
	return []parityQuery{
		{"services", []string{"fleet", "entities", "--kind", "service"}, "pacto_fleet_entities", map[string]any{"kind": "service"}, "/api/fleet/entities?kinds=service"},
		{"offerings", []string{"fleet", "entities", "--kind", "offering"}, "pacto_fleet_entities", map[string]any{"kind": "offering"}, "/api/fleet/entities?kinds=offering"},
		{"owners", []string{"fleet", "entities", "--kind", "owner"}, "pacto_fleet_entities", map[string]any{"kind": "owner"}, "/api/fleet/entities?kinds=owner"},
		{"service app", []string{"fleet", "entity", "service", "app"}, "pacto_fleet_get", map[string]any{"entity": true, "kind": "service", "key": "app"}, "/api/fleet/entities/service?key=app"},
		{"revision", []string{"fleet", "entity", "revision", revision}, "pacto_fleet_get", map[string]any{"entity": true, "kind": "revision", "key": revision}, "/api/fleet/entities/revision?key=" + url.QueryEscape(revision)},
		{"offering postgresql", []string{"fleet", "entity", "offering", "postgresql"}, "pacto_fleet_get", map[string]any{"entity": true, "kind": "offering", "key": "postgresql"}, "/api/fleet/entities/offering?key=postgresql"},
		{"attention", []string{"fleet", "attention"}, "pacto_fleet_attention", map[string]any{}, "/api/fleet/attention"},
		{"overview", []string{"fleet", "overview"}, "pacto_fleet_attention", map[string]any{"summary": true}, "/api/fleet/overview"},
		// The dashboard route walks expected alone without views, while the CLI and
		// MCP walk expected and observed: every surface names its views here.
		{"neighborhood app", []string{"fleet", "neighborhood", "app", "--views", "expected,observed"}, "pacto_fleet_get", map[string]any{"depth": 1, "service": "app", "views": "expected,observed"}, "/api/fleet/neighborhood?kind=service&key=app&views=expected,observed"},
		{"sources unavailable", []string{"fleet", "entities", "--source-health", "unavailable"}, "pacto_fleet_entities", map[string]any{"source_health": "unavailable"}, "/api/fleet/entities?kinds=source&sourceHealth=unavailable"},
		{"sources incomplete", []string{"fleet", "entities", "--source-health", "incomplete"}, "pacto_fleet_entities", map[string]any{"source_health": "incomplete"}, "/api/fleet/entities?kinds=source&sourceHealth=incomplete"},
		{"revisions of app", []string{"fleet", "entities", "--kind", "revision", "--service", "app"}, "pacto_fleet_entities", map[string]any{"kind": "revision", "service": "app"}, "/api/fleet/entities?kinds=revision&service=app"},
		{"app with no kind", []string{"fleet", "entities", "--service", "app"}, "pacto_fleet_entities", map[string]any{"service": "app"}, "/api/fleet/entities?service=app"},
		{"stale attention", []string{"fleet", "attention", "--stale-only"}, "pacto_fleet_attention", map[string]any{"stale_only": true}, "/api/fleet/attention?staleOnly=true"},
		{"neighborhood bounded", []string{"fleet", "neighborhood", "app", "--max-edges", "1", "--views", "expected,observed"}, "pacto_fleet_get", map[string]any{"depth": 1, "service": "app", "max_edges": 1, "views": "expected,observed"}, "/api/fleet/neighborhood?kind=service&key=app&maxEdges=1&views=expected,observed"},
		{"offerings failed first", []string{"fleet", "entities", "--kind", "offering", "--sort", "failed"}, "pacto_fleet_entities", map[string]any{"kind": "offering", "sort": "failed"}, "/api/fleet/entities?kinds=offering&sort=failed"},
		{"offerings with a failed request", []string{"fleet", "entities", "--kind", "offering", "--failed"}, "pacto_fleet_entities", map[string]any{"kind": "offering", "failed": true}, "/api/fleet/entities?kinds=offering&failed=true"},
		{"deprecated offerings", []string{"fleet", "entities", "--kind", "offering", "--lifecycle", "deprecated"}, "pacto_fleet_entities", map[string]any{"kind": "offering", "lifecycle": "deprecated"}, "/api/fleet/entities?kinds=offering&lifecycle=deprecated"},
		{"external stripe", []string{"fleet", "entity", "external", "stripe"}, "pacto_fleet_get", map[string]any{"entity": true, "kind": "external", "key": "stripe"}, "/api/fleet/entities/external?key=stripe"},
		{"neighborhood inferred worker", []string{"fleet", "neighborhood", parityWorker, "--views", "expected,observed"}, "pacto_fleet_get", map[string]any{"depth": 1, "service": parityWorker, "views": "expected,observed"}, "/api/fleet/neighborhood?kind=service&key=" + url.QueryEscape(parityWorker) + "&views=expected,observed"},
		{"replaced checkout", []string{"fleet", "entity", "service", parityCheckout}, "pacto_fleet_get", map[string]any{"entity": true, "kind": "service", "key": parityCheckout}, "/api/fleet/entities/service?key=" + url.QueryEscape(parityCheckout)},
		{"versions postgresql", []string{"fleet", "versions", "postgresql"}, "pacto_fleet_versions", map[string]any{"offering": "postgresql"}, "/api/fleet/versions?offering=postgresql"},
		// No fixture revision carries an SBOM: every one reads unknown (noSbom).
		{"affected openssl", []string{"fleet", "affected", "openssl@<3.0.8"}, "pacto_fleet_affected", map[string]any{"query": "openssl@<3.0.8"}, "/api/fleet/affected?query=" + url.QueryEscape("openssl@<3.0.8")},
		{"affected page", []string{"fleet", "affected", "openssl@*", "--page-size", "1", "--running"}, "pacto_fleet_affected", map[string]any{"query": "openssl@*", "page_size": 1, "running": true}, "/api/fleet/affected?query=" + url.QueryEscape("openssl@*") + "&pageSize=1&running=true"},
	}
}

// buildVolatile are the values each build stamps with its own clock: the
// three surfaces build three snapshots from the same inputs, so these differ
// by when each ran and are compared only for being present on every side.
var buildVolatile = []string{"asOf", "snapshotId", "lastSuccessfulSync", "observedAt"}

// knownShapeDifferences are the fields a surface answers differently on
// purpose, by query name, with the reason. Empty: href (dashboard links the
// CLI does not print) is the only difference, and normalise drops it.
var knownShapeDifferences = map[string]string{}

// normalise decodes one answer, drops every href and stamps each
// build-volatile value it holds.
func normalise(t *testing.T, what, body string) any {
	t.Helper()
	var v any
	expect(t, json.Unmarshal([]byte(body), &v) == nil, "%s: not JSON: %s", what, body)
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			delete(v, "href")
			// A nextAction's tool is per server (#562): MCP names the tools
			// it registers, the CLI and the dashboard none.
			// TestSurfaceParityAnswers checks the MCP tool is listed.
			if a, ok := v["nextAction"].(map[string]any); ok {
				delete(a, "tool")
			}
			for _, k := range buildVolatile {
				if x, ok := v[k]; ok && x != "" {
					v[k] = "<build>"
				}
			}
			for _, e := range v {
				walk(e)
			}
		case []any:
			for _, e := range v {
				walk(e)
			}
		}
	}
	walk(v)
	return v
}

// firstDifference names the first path where a and b differ, or "".
func firstDifference(path string, a, b any) string {
	switch a := a.(type) {
	case map[string]any:
		bm, ok := b.(map[string]any)
		if !ok {
			return path
		}
		keys := map[string]bool{}
		for k := range a {
			keys[k] = true
		}
		for k := range bm {
			keys[k] = true
		}
		sorted := slices.Sorted(maps.Keys(keys))
		for _, k := range sorted {
			if d := firstDifference(path+"."+k, a[k], bm[k]); d != "" {
				return d
			}
		}
		return ""
	case []any:
		bs, ok := b.([]any)
		if !ok || len(a) != len(bs) {
			return path
		}
		for i := range a {
			if d := firstDifference(fmt.Sprintf("%s[%d]", path, i), a[i], bs[i]); d != "" {
				return d
			}
		}
		return ""
	}
	if !reflect.DeepEqual(a, b) {
		return path
	}
	return ""
}

// sameOnSurfaces fails naming the field where two surfaces' answers differ.
func sameOnSurfaces(t *testing.T, query string, answers map[string]string) {
	t.Helper()
	if _, ok := knownShapeDifferences[query]; ok {
		return
	}
	names := slices.Sorted(maps.Keys(answers))
	base := normalise(t, query+" "+names[0], answers[names[0]])
	for _, n := range names[1:] {
		if d := firstDifference("", base, normalise(t, query+" "+n, answers[n])); d != "" {
			t.Errorf("%s: %s and %s differ at %s\n%s: %s\n%s: %s", query, names[0], n, d, names[0], answers[names[0]], n, answers[n])
		}
	}
}

// paritySurfaces are the fixture's MCP sessions (without and with
// --dashboard-url) and its dashboard API, each built from flags as its
// command builds it.
func paritySurfaces(t *testing.T, flags []string) (plain, linked *mcpsdk.ClientSession, dash http.Handler) {
	t.Helper()
	svc := app.NewService(nil, nil)
	session := func(extra ...string) (*mcpsdk.ClientSession, *cobra.Command) {
		cmd := newMCPCommand(svc, "v", defaultDeps())
		cmd.SetContext(context.Background())
		cmd.SetErr(io.Discard)
		expect(t, cmd.ParseFlags(append(append([]string{"--fleet"}, flags...), extra...)) == nil, "flags")
		server, err := buildMCPServer(cmd, svc, "v", nil, defaultDeps())
		expect(t, err == nil, "server: %v", err)
		return sessionOn(t, server), cmd
	}
	plain, cmd := session()
	linked, _ = session("--dashboard-url", "https://dash.example")
	return plain, linked, dashboard.NewServer(dashboard.Options{Fleet: func(ctx context.Context) (*fleet.Query, error) {
		snap, err := svc.Fleet(ctx, fleetOptions(cmd))
		if err != nil {
			return nil, err
		}
		return fleet.NewQuery(snap), nil
	}}).APIHandler()
}

// full is args with detail full: parity compares whole answers, past an
// agent's summary cap.
func full(args map[string]any) map[string]any {
	out := map[string]any{"detail": "full"}
	for k, v := range args {
		out[k] = v
	}
	return out
}

// TestSurfaceParityAnswers: one fixture, read through the CLI, MCP and the
// dashboard, answers the same, completeness, limitations and unknown tallies
// included; only dashboard links differ.
func TestSurfaceParityAnswers(t *testing.T) {
	flags := parityFixture(t)
	plain, linked, dash := paritySurfaces(t, flags)
	text, _ := callText(t, plain, "pacto_fleet_get", withArg("entity", true, full(map[string]any{"kind": "service", "key": "app"})))
	revision := regexp.MustCompile(`app@sha256:[0-9a-f]{64}`).FindString(text)
	expect(t, revision != "", "app has no revision: %s", text)
	for _, q := range parityQueries(revision) {
		m, isErr := callText(t, plain, q.tool, full(q.args))
		expect(t, !isErr, "%s: %s", q.name, m)
		l, _ := callText(t, linked, q.tool, full(q.args))
		sameOnSurfaces(t, q.name, map[string]string{
			"cli": cliJSON(t, flags, q.cli...), "mcp": m, "mcp --dashboard-url": l,
			"dashboard": routeBody(t, dash, context.Background(), q.route),
		})
	}
	// The fixture is the hard case: a partial answer with its limitations and
	// unknowns, which every surface above had to carry.
	services := cliJSON(t, flags, "fleet", "entities", "--kind", "service")
	for _, want := range []string{`"completeness": "partial"`, `"SOURCE_UNAVAILABLE"`, `"unknown": 1`} {
		expect(t, strings.Contains(services, want), "the fixture lacks %s: %s", want, services)
	}
	// The service answer's changes are compared above: the fixture must hold
	// one beyond the oldest revision's present events.
	app := cliJSON(t, flags, "fleet", "entity", "service", "app")
	expect(t, strings.Contains(app, `"kind": "dependency"`) && strings.Contains(app, `"change": "added"`), "the fixture has no dependency change: %s", app)
	// The Resources answer (#468) and the offering's adapters and unresolved
	// uses (#463) are compared above: the fixture must hold them.
	// The owner's provenance is compared above: the service answer must carry it.
	var appDetail struct {
		Service struct {
			Ownership struct {
				Provenance string `json:"provenance"`
			} `json:"ownership"`
		} `json:"service"`
	}
	expect(t, json.Unmarshal([]byte(app), &appDetail) == nil && appDetail.Service.Ownership.Provenance == fleet.OwnerProvenanceDeclared,
		"the fixture's app answer lacks ownership.provenance: %s", app)
	for _, want := range []string{`"consumedOfferings"`, `"consumption"`, `"state": "not-reported"`, `"providerOwner"`} {
		expect(t, strings.Contains(app, want), "the fixture's app answer lacks %s: %s", want, app)
	}
	offering := cliJSON(t, flags, "fleet", "entity", "offering", "postgresql")
	for _, want := range []string{`"adapters"`, `"unresolvedUses"`} {
		expect(t, strings.Contains(offering, want), "the fixture's offering answer lacks %s: %s", want, offering)
	}
	// AttentionItem.nextAction is compared above with the rest of the answer:
	// the fixture must hold one for the comparison to mean anything.
	attention := cliJSON(t, flags, "fleet", "attention")
	expect(t, strings.Contains(attention, `"verb": "edit-contract"`), "the fixture has no attention item with a nextAction: %s", attention)
	// normalise drops the tool; the MCP answer's tool is one its server lists.
	listed, err := plain.ListTools(context.Background(), nil)
	expect(t, err == nil, "tools/list: %v", err)
	mcpAttention, _ := callText(t, plain, "pacto_fleet_attention", full(map[string]any{}))
	expect(t, strings.Contains(mcpAttention, `"tool":"pacto_edit"`), "the stdio answer names no tool: %s", mcpAttention)
	for _, m := range regexp.MustCompile(`"tool":"([a-z_]+)"`).FindAllStringSubmatch(mcpAttention, -1) {
		expect(t, slices.ContainsFunc(listed.Tools, func(x *mcpsdk.Tool) bool { return x.Name == m[1] }), "nextAction names %s, which the server does not list", m[1])
	}
	// The inferred edge and the replacement are compared above: the fixture
	// must hold worker's inferred call to ledger and checkout's replacement.
	worker := cliJSON(t, flags, "fleet", "neighborhood", parityWorker, "--views", "expected,observed")
	expect(t, strings.Contains(worker, `"provenance": "inferred"`) && strings.Contains(worker, `"inferred": true`) && strings.Contains(worker, "ledger"), "the fixture has no inferred edge: %s", worker)
	checkout := cliJSON(t, flags, "fleet", "entity", "service", parityCheckout)
	expect(t, strings.Contains(checkout, `"replacedFrom"`) && strings.Contains(checkout, `"link": "pacto-target"`), "the fixture has no replacement: %s", checkout)
	// The external answer is compared above: the fixture must hold an
	// observed external with its per-source evidence.
	stripe := cliJSON(t, flags, "fleet", "entity", "external", "stripe")
	for _, want := range []string{`"stripe"`, `"observedSources"`, `"consumersTotal": 2`} {
		expect(t, strings.Contains(stripe, want), "the fixture's external answer lacks %s: %s", want, stripe)
	}
}

// aliceView narrows a fleet to the prod and staging namespaces: one Viewer
// over a Review that lets alice read those two.
func aliceView() func(context.Context, *fleet.Query) (*fleet.Query, error) {
	viewer := authn.NewViewer(oneReview(func(_ context.Context, p authn.Person, ns string, _ authn.ResourceAttributes) (bool, error) {
		return p.User == "alice" && (ns == "prod" || ns == "staging"), nil
	}))

	return func(ctx context.Context, q *fleet.Query) (*fleet.Query, error) {
		return viewer.Query(ctx, authn.Person{User: "alice"}, q)
	}
}

// fixtureSource builds the fixture's snapshot once from flags, as the CLI
// builds it.
func fixtureSource(t *testing.T, flags []string) pactomcp.FleetQuerySource {
	t.Helper()
	svc := app.NewService(nil, nil)
	cmd := newMCPCommand(svc, "v", defaultDeps())
	expect(t, cmd.ParseFlags(flags) == nil, "flags")
	snap, err := svc.Fleet(context.Background(), fleetOptions(cmd))
	expect(t, err == nil, "fleet: %v", err)
	q := fleet.NewQuery(snap)
	return func(context.Context) (*fleet.Query, error) { return q, nil }
}

// TestSurfaceParityRestrictedView: the same caller's view narrows MCP and the
// dashboard identically, for fleet reads, delivery reads and impact refs. The
// CLI is the local user and is not narrowed.
func TestSurfaceParityRestrictedView(t *testing.T) {
	src, view := fixtureSource(t, parityFixture(t)), aliceView()
	fm := &pactomcp.FleetMode{Src: src, Opts: pactomcp.FleetOptions{View: func(ctx context.Context, _ *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) {
		return view(ctx, q)
	}}}
	d := blindDeps()
	id := baseDashboardIdentity(&rest.Config{Host: "https://k"}, d, nil, delivery.PolicyNamespace)
	act, who := actFor(t, d), remoteCallerKey(authn.Person{User: "alice"})
	// the caller's gate reader, as the remote server binds it per caller (remoteMCP.callerModes)
	fm.Opts.AffectedGates = mcpAffectedGates(id, fm, "")(act, who)
	server, err := pactomcp.New("v", pactomcp.Authoring{Remote: true}, pactomcp.Modes{Fleet: fm, Delivery: &pactomcp.DeliveryMode{Reads: mcpDeliveryReads(id, fm, "")(act, who)}})
	expect(t, err == nil, "server: %v", err)
	session := sessionOn(t, server)
	dash := dashboard.NewServer(dashboard.Options{Fleet: src, View: view, Delivery: func(*http.Request) (dashboard.DeliveryAPI, error) {
		return newDashDelivery(id, act, who), nil
	}}).APIHandler()

	text, _ := callText(t, session, "pacto_fleet_get", withArg("entity", true, full(map[string]any{"kind": "service", "key": "app"})))
	for _, q := range parityQueries(regexp.MustCompile(`app@sha256:[0-9a-f]{64}`).FindString(text)) {
		m, isErr := callText(t, session, q.tool, full(q.args))
		expect(t, !isErr, "%s: %s", q.name, m)
		dashBody := routeBody(t, dash, context.Background(), q.route)
		sameOnSurfaces(t, q.name+" for alice", map[string]string{"mcp": m, "dashboard": dashBody})
		expect(t, !strings.Contains(m, "lonely") && !strings.Contains(dashBody, "lonely"), "%s names the hidden service: %s", q.name, m)
	}
	// Changes are built from the revisions alice may read: app's survive the view.
	expect(t, strings.Contains(text, `"changes"`) && strings.Contains(text, `"kind":"dependency"`), "alice's app lacks its changes: %s", text)
	// Resources come from the restricted query: alice reads app's use of
	// postgresql, whose provider she may see, with its consumption.
	expect(t, strings.Contains(text, `"consumedOfferings"`) && strings.Contains(text, `"consumption"`), "alice's app lacks its resources: %s", text)
	// The view narrows nextAction with its item: alice still reads the actions
	// of what she sees, and lonely's unowned action is gone with lonely.
	attention, _ := callText(t, session, "pacto_fleet_attention", full(map[string]any{}))
	expect(t, strings.Contains(attention, `"edit-contract"`) && !strings.Contains(attention, "UNOWNED_SERVICE"), "alice's attention: %s", attention)
	services, _ := callText(t, session, "pacto_fleet_entities", full(map[string]any{"kind": "service"}))
	expect(t, strings.Contains(services, fleet.LimitationHiddenByPermissions), "the view says it hid something: %s", services)
	// ledger (in secret) is counted, never named, behind alice's worker; the
	// replacement in prod stays.
	worker, _ := callText(t, session, "pacto_fleet_get", withArg("depth", 1, full(map[string]any{"service": parityWorker, "views": "expected,observed"})))
	expect(t, !strings.Contains(worker, "ledger") && strings.Contains(worker, `"hiddenDependencies":1`), "alice's worker: %s", worker)
	checkout, _ := callText(t, session, "pacto_fleet_get", withArg("entity", true, full(map[string]any{"kind": "service", "key": parityCheckout})))
	expect(t, strings.Contains(checkout, `"replacedFrom"`), "alice's checkout: %s", checkout)
	// lonely's call to stripe is counted, never named, in alice's external answer.
	stripe, _ := callText(t, session, "pacto_fleet_get", withArg("entity", true, full(map[string]any{"kind": "external", "key": "stripe"})))
	expect(t, strings.Contains(stripe, `"hiddenConsumers":1`) && strings.Contains(stripe, `"observedSources"`), "alice's stripe: %s", stripe)

	for _, route := range []string{"inbox", "environments"} {
		tool, args := readTool(route, full(map[string]any{}))
		m, isErr := callText(t, session, tool, args)
		expect(t, !isErr, "%s: %s", route, m)
		sameOnSurfaces(t, route+" for alice", map[string]string{"mcp": m, "dashboard": routeBody(t, dash, context.Background(), "/api/delivery/"+route)})
		l := listingOf(t, m)
		expect(t, !slices.Contains(l.Unreadable, "secret") && !strings.Contains(m, "lonely"), "%s names the hidden namespace: %s", route, m)
	}
}

// impactViewFleet: orders runs in prod and vault in secret, each a pinned
// registry revision.
func impactViewFleet(t *testing.T) pactomcp.FleetQuerySource {
	t.Helper()
	rev := func(name, digest string) fleet.RawRevision {
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.4", Workload: contract.WorkloadService,
			Service: contract.Service{Name: name, Version: "1.0.0"}}, FS: fstest.MapFS{}},
			RequestedRef: "oci://reg.example/" + name + ":1", ResolvedRef: "oci://reg.example/" + name + "@" + digest, Digest: digest}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("k8s", "kubernetes", &fleet.Collection{
		Revisions: []fleet.RawRevision{rev("orders", "sha256:"+strings.Repeat("a", 64)), rev("vault", "sha256:"+strings.Repeat("b", 64))},
		Targets: []fleet.RawTarget{{Scope: "prod", Kind: fleet.SourceKindKubernetes, Name: "orders", Service: "orders"},
			{Scope: "secret", Kind: fleet.SourceKindKubernetes, Name: "vault", Service: "vault"}},
	}))
	expect(t, err == nil, "fleet: %v", err)
	q := fleet.NewQuery(snap)
	return func(context.Context) (*fleet.Query, error) { return q, nil }
}

// TestSurfaceParityImpactRefs: pacto_impact over HTTP and a shared
// dashboard's impact route refuse the ref of a revision the caller cannot see
// and resolve a visible one to the same pinned ref.
func TestSurfaceParityImpactRefs(t *testing.T) {
	src, view := impactViewFleet(t), aliceView()
	mcpSvc, mcpPulled := pullRecorder()
	dashSvc, dashPulled := pullRecorder()
	server, err := pactomcp.New("v", pactomcp.Authoring{Remote: true}, pactomcp.Modes{Fleet: &pactomcp.FleetMode{Src: src, Opts: pactomcp.FleetOptions{
		Impact: httpImpact(mcpSvc, false),
		View: func(ctx context.Context, _ *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) {
			return view(ctx, q)
		},
	}}})
	expect(t, err == nil, "server: %v", err)
	session := sessionOn(t, server)
	dash := dashboard.NewServer(dashboard.Options{Fleet: src, View: view, Impact: impactProviderForFleet(dashSvc, false, nil)}).APIHandler()
	ask := func(old string) (string, string) {
		m, _ := callText(t, session, "pacto_impact", map[string]any{"old_ref": old, "new_ref": "oci://reg.example/orders:1"})
		return m, routeBody(t, dash, context.Background(), "/api/fleet/impact?old="+url.QueryEscape(old)+"&new="+url.QueryEscape("oci://reg.example/orders:1"))
	}
	m, d := ask("oci://reg.example/vault:1")
	expect(t, strings.Contains(m, "is not a revision in your fleet view") && strings.Contains(d, "is not a revision in your fleet view"),
		"a hidden revision's ref is refused on both:\nmcp: %s\ndashboard: %s", m, d)
	expect(t, len(*mcpPulled) == 0 && len(*dashPulled) == 0, "a refused ref resolved: %v %v", *mcpPulled, *dashPulled)
	_, _ = ask("oci://attacker.example/x@sha256:" + strings.Repeat("a", 64))
	expect(t, len(*mcpPulled) == 1 && slices.Equal(*mcpPulled, *dashPulled) && strings.Contains((*mcpPulled)[0], "reg.example/orders@sha256:"),
		"a visible ref resolves to the same pinned ref: mcp %v, dashboard %v", *mcpPulled, *dashPulled)
}

// TestCapabilitiesKeysMatchDashboard: every key pacto_capabilities shares with
// GET /api/capabilities has the same JSON type and value on both, for a fleet
// server and for a fleet and delivery server, under profile default, hardened
// and platform. installation is equal once the host-own mcp part is dropped and
// every asOf (clusters.asOf is each host's own snapshot) is normalised; the
// request-time ones are checked separately.
func TestCapabilitiesKeysMatchDashboard(t *testing.T) {
	base := parityFixture(t)
	for _, profile := range []string{"default", "hardened", "platform"} {
		detected, asOf := profileDetection(t, profile)
		flags := append(slices.Clone(base), "--detected", detected)
		// installed is whether the cluster serves delivery; "" is no --delivery.
		for _, installed := range []string{"", "yes", "no"} {
			mcp, dash, before, after := capabilitiesOnBoth(t, flags, detected, installed)
			sameCapabilities(t, profile+"/"+installed, mcp, dash)
			for host, caps := range map[string]map[string]any{"mcp": mcp, "dashboard": dash} {
				inst := caps["installation"].(map[string]any)
				at, err := time.Parse(time.RFC3339Nano, inst["delivery"].(map[string]any)["asOf"].(string))
				expect(t, err == nil && !at.Before(before) && !at.After(after), "%s %s: delivery.asOf %v outside the call", profile, host, at)
				p := inst["profile"].(map[string]any)
				pAt, _ := time.Parse(time.RFC3339Nano, p["asOf"].(string))
				expect(t, pAt.Equal(asOf) && reflect.DeepEqual(p["value"], []any{profile}), "%s %s: profile %v", profile, host, p)
			}
			expect(t, mcp["delivery"] == (installed == "yes") && mcp["observed"] == true, "delivery=%q: %v", installed, mcp)
			caller, _ := mcp["caller"].(map[string]any)
			expect(t, (installed != "") == (caller["classAsOf"] != nil), "installed=%q: classAsOf says when the class was read: %v", installed, mcp)
		}
	}
}

// profileDetection writes a current detection whose installation names
// profile, and returns its path and asOf.
func profileDetection(t *testing.T, profile string) (string, time.Time) {
	t.Helper()
	asOf := time.Now().UTC().Truncate(time.Second)
	b, err := json.Marshal(detect.Result{SchemaVersion: detect.SchemaVersion, AsOf: asOf, Cluster: "uid-parity",
		Installation: &detect.Installation{Profile: []string{profile}}})
	expect(t, err == nil, "marshal: %v", err)
	path := filepath.Join(t.TempDir(), "detected.json")
	mustWriteFile(t, path, string(b))
	return path, asOf
}

// capabilitiesOnBoth reads pacto_capabilities and GET /api/capabilities over
// the same fixture and detection, and the time span around both calls.
func capabilitiesOnBoth(t *testing.T, flags []string, detected, installed string) (mcp, dash map[string]any, before, after time.Time) {
	t.Helper()
	withDelivery := installed == "yes"
	d, args := defaultDeps(), append([]string{"--fleet"}, flags...)
	svc := app.NewService(nil, nil)
	opts := dashboard.Options{Fleet: fixtureSource(t, flags), Impact: impactProviderForFleet(svc, true, nil), InstallationConfig: svc.InstallationConfig(detected)}
	if installed != "" {
		d, args = readDeps(nil), append(args, "--delivery")
		d.served = func(*rest.Config, string) (bool, error) { return withDelivery, nil }
		opts.Auth = &dashboard.Auth{Local: true, State: func(*http.Request) dashboard.AuthState { return dashboard.AuthState{} }}
		opts.Delivery = func(*http.Request) (dashboard.DeliveryAPI, error) { return nil, nil }
		opts.DeliveryInstalled = func(context.Context) (bool, error) { return withDelivery, nil }
	}
	cmd := newMCPCommand(svc, "v", d)
	cmd.SetContext(context.Background())
	cmd.SetErr(io.Discard)
	expect(t, cmd.ParseFlags(args) == nil, "flags")
	server, err := buildMCPServer(cmd, svc, "v", nil, d)
	expect(t, err == nil, "server: %v", err)
	before = time.Now()
	m, _ := callText(t, sessionOn(t, server), "pacto_capabilities", map[string]any{})
	body := routeBody(t, dashboard.NewServer(opts).APIHandler(), context.Background(), "/api/capabilities")
	after = time.Now()
	expect(t, json.Unmarshal([]byte(m), &mcp) == nil, "capabilities: %s", m)
	expect(t, json.Unmarshal([]byte(body), &dash) == nil, "route: %s", body)
	return mcp, dash, before, after
}

// sameCapabilities: the shared keys are exactly delivery, fleet, impact,
// installation and observed, each the same on both once installation is
// normalised.
func sameCapabilities(t *testing.T, name string, mcp, dash map[string]any) {
	t.Helper()
	var shared []string
	for k, v := range mcp {
		dv, ok := dash[k]
		if !ok {
			continue
		}
		shared = append(shared, k)
		if k == "installation" {
			v, dv = normalisedInstallation(v), normalisedInstallation(dv)
		}
		expect(t, reflect.TypeOf(v) == reflect.TypeOf(dv) && reflect.DeepEqual(v, dv), "%s: %s is %#v on MCP and %#v on the dashboard", name, k, v, dv)
	}
	slices.Sort(shared)
	expect(t, slices.Equal(shared, []string{"delivery", "fleet", "impact", "installation", "observed"}), "%s: shared keys: %v", name, shared)
}

// normalisedInstallation drops the host-own mcp part and every asOf, the
// request-time ones and clusters.asOf (each host's own snapshot) included.
func normalisedInstallation(v any) map[string]any {
	out := map[string]any{}
	for part, p := range v.(map[string]any) {
		if part == "mcp" {
			continue
		}
		fields := maps.Clone(p.(map[string]any))
		delete(fields, "asOf")
		out[part] = fields
	}
	return out
}

// TestSurfaceParityImpactInferredConsumer: CLI pacto impact and MCP
// pacto_impact read one local fleet whose newsletter names
// notification-worker only through its inferred record, and give the same
// consumer row: provenance and confidence inferred, verdict unknown.
func TestSurfaceParityImpactInferredConsumer(t *testing.T) {
	root := t.TempDir()
	contractFile := func(dir, body string) string {
		mustWriteFile(t, filepath.Join(dir, "pacto.yaml"), "pactoVersion: \"2.5\"\nservice:\n"+body+"workload: service\n"+parityState)
		return dir
	}
	contractFile(filepath.Join(root, "notification-worker"), "  name: notification-worker\n  version: \"1.0.0\"\n")
	contractFile(filepath.Join(root, "newsletter"), "  name: newsletter\n  version: \"1.0.0\"\n")
	mustWriteFile(t, filepath.Join(root, "newsletter", "deploy", "app.yaml"), "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: newsletter\nspec:\n  template:\n    spec:\n"+
		"      containers:\n        - name: app\n          env:\n            - name: WORKER_URL\n              value: http://notification-worker:8080\n")
	dep := "dependencies:\n  - name: mailer\n    ref: oci://ghcr.io/acme/mailer\n    compatibility: \"^1.0.0\"\n"
	oldDir := contractFile(filepath.Join(t.TempDir(), "notification-worker"), "  name: notification-worker\n  version: \"1.0.0\"\n"+dep)
	newDir := contractFile(filepath.Join(t.TempDir(), "notification-worker"), "  name: notification-worker\n  version: \"2.0.0\"\n")

	flags := []string{"--local", root}
	plain, _, _ := paritySurfaces(t, flags)
	m, isErr := callText(t, plain, "pacto_impact", map[string]any{"old_ref": oldDir, "new_ref": newDir})
	expect(t, !isErr, "pacto_impact: %s", m)
	row := func(what, body string) map[string]any {
		var res struct {
			Gate      string           `json:"gate"`
			Consumers []map[string]any `json:"consumers"`
		}
		expect(t, json.Unmarshal([]byte(body), &res) == nil, "%s: %s", what, body)
		expect(t, res.Gate == "unverified" && len(res.Consumers) == 1, "%s: gate %s consumers %v", what, res.Gate, res.Consumers)
		return res.Consumers[0]
	}
	t.Setenv("PACTO_NO_UPDATE_CHECK", "1")
	cmd := newRootCommand(app.NewService(nil, nil), VersionInfo{Version: "test"}, defaultDeps())
	cmd.SetArgs(append([]string{"impact", oldDir, newDir, "--output-format", "json"}, flags...))
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	var exit *ExitError
	err := cmd.Execute()
	expect(t, errors.As(err, &exit) && exit.Code == 2, "pacto impact: %v", err) // unverified exits 2
	cli, mcp := row("cli", out.String()), row("mcp", m)
	expect(t, reflect.DeepEqual(cli, mcp), "cli %v\nmcp %v", cli, mcp)
	expect(t, cli["service"] == "newsletter" && cli["provenance"] == "inferred" && cli["confidence"] == "inferred" && cli["compatibilityVerdict"] == "unknown",
		"newsletter row = %v", cli)
}
