package cli

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	ggcrauthn "github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/modelcontextprotocol/go-sdk/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/viper"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/authn"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/detect"
	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// parityPlanner plans a change as the change itself: its declarations are
// the change as JSON and its intent their digest, so two surfaces answer
// the same plan only when they hand the kernel the same change.
type parityPlanner struct{}

func (parityPlanner) Plan(_ context.Context, c block.Change) (block.Plan, error) {
	data, _ := json.Marshal(c) // plain data
	sum := sha256.Sum256(data)
	p := block.Plan{Declarations: data, IntentDigest: "sha256:" + hex.EncodeToString(sum[:])}
	if c.Start != nil && c.Start.Import != nil { // an import grades against the copy the registry holds
		p.Diff = diff.Result{Classification: diff.Breaking, Changes: []diff.Change{{Path: "service.version"}}}
	}
	return p, nil
}

func (parityPlanner) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return block.Ref{}, nil
}

// parityBlock is the offering an edit's values fill: one bounded size.
var parityBlock = block.Block{Ref: block.Ref{Repo: "reg.io/acme/offerings/pg", Version: "1.0.0", Digest: "sha256:pg"}, Kind: block.KindOffering, Name: "pg",
	Params: map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{"storageGi": map[string]any{"type": "integer", "maximum": 500, "x-pacto-tier": "tunable"}}}}

const parityRef = "oci://reg.io/acme/offerings/pg:1.0.0@sha256:pg"

type parityRegistry struct{}

func (parityRegistry) Resolve(context.Context, block.Ref) (block.Block, error) {
	return parityBlock, nil
}

func (parityRegistry) Head(context.Context, string) (string, error) { return "", nil }

func (parityRegistry) Previous(context.Context, block.Ref) (block.Ref, error) {
	return block.Ref{}, nil
}

func (parityRegistry) List(context.Context, block.ListQuery) (block.ListPage, error) {
	return block.ListPage{}, nil
}

// planAnswer is a plan as every surface answers it.
type planAnswer struct {
	Declarations string            `json:"declarations"`
	IntentDigest string            `json:"intentDigest"`
	Refusals     []refusal.Refusal `json:"refusals"`
	Grade        string            `json:"grade"`
}

// blockSurfaces are pacto block plan, a stdio pacto_block_plan and a
// local dashboard's POST /api/block/plan, each over one kernel whose
// planner of every kind is parityPlanner.
type blockSurfaces struct {
	d       deps
	session *mcpsdk.ClientSession
	http    http.Handler
	// remote is pacto_block_plan as an HTTP server answers it (the
	// dashboard's /mcp and pacto mcp --transport http), over a view that
	// holds a revision of every block the rows name. It plans a change
	// that names no registry under the installation's own.
	remote *mcpsdk.ClientSession
	// bare is remote on a server with no installation registry, where an
	// installation's own platform document plans with no registry, as on
	// the other surfaces.
	bare *mcpsdk.ClientSession
}

func newBlockSurfaces(t *testing.T) *blockSurfaces {
	t.Helper()
	return newBlockSurfacesOver(t, block.Options{Registry: parityRegistry{}})
}

// newBlockSurfacesOver is blockSurfaces over a kernel with o's ports, its
// pacto mcp started with mcpArgs; every kind plans with o.Planners when set,
// else parityPlanner.
func newBlockSurfacesOver(t *testing.T, o block.Options, mcpArgs ...string) *blockSurfaces {
	t.Helper()
	planners := map[block.Kind]block.Planner{}
	for _, s := range block.Kinds() {
		planners[s.Kind] = cmp.Or[block.Planner](o.Planners[s.Kind], parityPlanner{})
	}
	o.Planners = planners
	return newBlockSurfacesAt(t, app.NewService(nil, nil), block.NewKernel(o), "reg.io/acme", mcpArgs...)
}

// newBlockSurfacesAt is the three surfaces over kernel k of svc, the
// dashboard on registry and pacto mcp started with mcpArgs.
func newBlockSurfacesAt(t *testing.T, svc *app.Service, k *block.Kernel, registry string, mcpArgs ...string) *blockSurfaces {
	t.Helper()
	old := initDynamic
	t.Cleanup(func() { initDynamic = old })
	initDynamic = func() (dynamic.Interface, error) { return dynamicfake.NewSimpleDynamicClient(runtime.NewScheme()), nil }
	d := defaultDeps()
	d.blockKernel = func(*app.Service) *block.Kernel { return k }

	cmd := newMCPCommand(svc, "v", d)
	cmd.SetContext(t.Context())
	if err := cmd.ParseFlags(mcpArgs); err != nil {
		t.Fatal(err)
	}
	server, err := buildMCPServer(cmd, svc, "v", nil, d)
	if err != nil {
		t.Fatal(err)
	}
	ct, st := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "c", Version: "1"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	remote := remoteBlockSession(t, svc, k, registry, registry, flagString(cmd)("detected"))
	bare := remoteBlockSession(t, svc, k, registry, "", flagString(cmd)("detected"))

	v := viper.New()
	v.Set("dashboard.registry", registry)
	v.Set("dashboard.detected", flagString(cmd)("detected"))
	id := identityFor(t, v, "127.0.0.1", nil)
	id.state = func(context.Context) authn.State { return authn.State{Person: authn.Person{User: "ana"}} }
	declarer, err := newDashboardDeclarer(v, svc, id, nil)
	if err != nil {
		t.Fatal(err)
	}
	var do dashboard.Options
	id.options(&do)
	do.Blocks, do.BlockWrites = k, newDashboardBlocks(declarer, k)
	return &blockSurfaces{d: d, session: session, http: dashboard.NewServer(do).APIHandler(), remote: remote, bare: bare}
}

// remoteBlockSession is a client of an HTTP server's block tools over
// kernel k, whose caller's view holds a revision of the repositories under
// registry and reg.io the parity rows name; installation is the server's
// own registry ("" for none).
func remoteBlockSession(t *testing.T, svc *app.Service, k *block.Kernel, registry, installation, detected string) *mcpsdk.ClientSession {
	t.Helper()
	revs := map[fleet.RevisionKey]*fleet.ContractRevision{}
	for _, repo := range []string{registry + "/orders", registry + "/release", registry + "/acme", "reg.io/acme/orders", "reg.io/acme/offerings/pg",
		"reg.io/acme/paths/http", "reg.io/acme/catalog/pg", "reg.io/other/pg", "reg.io/acme/pacto-inferred/orders"} {
		revs[fleet.RevisionKey(repo)] = &fleet.ContractRevision{ResolvedRef: "oci://" + repo + ":1.0.0@sha256:x"}
	}
	q := fleet.NewQuery(&fleet.FleetSnapshot{Revisions: revs})
	f := &pactomcp.FleetMode{Src: func(context.Context) (*fleet.Query, error) { return q, nil }, Opts: pactomcp.FleetOptions{
		View: func(_ context.Context, _ *auth.TokenInfo, q *fleet.Query) (*fleet.Query, error) { return q, nil }}}
	server, err := pactomcp.New("v", pactomcp.Authoring{}, pactomcp.Modes{Transport: "http", Fleet: f, Blocks: remoteBlocks(svc, k, f, detected, installation, "", nil)})
	if err != nil {
		t.Fatal(err)
	}
	ct, st := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "c", Version: "1"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// draftAnswer is a plan as an HTTP server answers it: the plan, the
// change it drafts and who it waits for.
type draftAnswer struct {
	planAnswer
	// Refusal is the refusal that stopped the plan before it ran.
	Refusal *refusal.Refusal `json:"refusal"`
	Change  *block.Change    `json:"change"`
	Draft   *struct {
		Author     string `json:"author"`
		ActorClass string `json:"actorClass"`
		WaitsFor   string `json:"waitsFor"`
		Accept     string `json:"accept"`
	} `json:"draft"`
}

// http is pacto_block_plan over the HTTP server: the plan, or its refusal.
func (s *blockSurfaces) httpMCP(t *testing.T, args map[string]any) draftAnswer {
	t.Helper()
	return httpMCPOn(t, s.remote, args)
}

// httpMCPOn is pacto_block_plan with args over the HTTP session.
func httpMCPOn(t *testing.T, session *mcpsdk.ClientSession, args map[string]any) draftAnswer {
	t.Helper()
	res, err := session.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_block_plan", Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	data := []byte(res.Content[0].(*mcpsdk.TextContent).Text)
	if res.IsError {
		data, _ = json.Marshal(res.StructuredContent)
	}
	var a draftAnswer
	if err := json.Unmarshal(data, &a); err != nil {
		t.Fatalf("pacto_block_plan over HTTP %v: %v\n%s", args, err, data)
	}
	return a
}

// sameOverHTTP fails unless the HTTP server answered the CLI's service plan, as a
// draft that waits for a person when it planned one.
func sameOverHTTP(t *testing.T, what string, cli planAnswer, got draftAnswer) {
	t.Helper()
	if !reflect.DeepEqual(cli, got.planAnswer) {
		t.Errorf("%s:\n cli  %+v\n http %+v", what, cli, got.planAnswer)
	}
	if planned := cli.IntentDigest != "" && len(cli.Refusals) == 0; planned && !waitsForPerson(got, block.KindService) {
		t.Errorf("%s: no draft that waits for a person: %+v", what, got)
	}
}

func (s *blockSurfaces) cli(t *testing.T, args ...string) planAnswer {
	t.Helper()
	out, stderr, _ := runRoot(t, s.d, nil, append(append([]string{"block", "plan"}, args...), "-o", "json")...)
	var a planAnswer
	if err := json.Unmarshal([]byte(out), &a); err != nil {
		t.Fatalf("pacto block plan %v: %v\n%s%s", args, err, out, stderr)
	}
	return a
}

func (s *blockSurfaces) mcp(t *testing.T, args map[string]any) planAnswer {
	t.Helper()
	res, err := s.session.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_block_plan", Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	data := []byte(res.Content[0].(*mcpsdk.TextContent).Text)
	if res.IsError {
		data, _ = json.Marshal(res.StructuredContent)
	}
	var a planAnswer
	if err := json.Unmarshal(data, &a); err != nil {
		t.Fatalf("pacto_block_plan %v: %v\n%s", args, err, data)
	}
	return a
}

func (s *blockSurfaces) route(t *testing.T, body map[string]any) planAnswer {
	t.Helper()
	data, _ := json.Marshal(body)
	r := httptest.NewRequest(http.MethodPost, "/api/block/plan", bytes.NewReader(data))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.http.ServeHTTP(w, r)
	var a planAnswer
	if (w.Code != http.StatusOK && w.Code != http.StatusUnprocessableEntity) || json.Unmarshal(w.Body.Bytes(), &a) != nil {
		t.Fatalf("POST /api/block/plan %s: %d %s", data, w.Code, w.Body)
	}
	return a
}

// same fails unless the three surfaces answered one plan.
func same(t *testing.T, what string, cli, mcp, route planAnswer) {
	t.Helper()
	if cli.Declarations == "" && len(cli.Refusals) == 0 {
		t.Fatalf("%s: the CLI planned nothing", what)
	}
	if !reflect.DeepEqual(cli, mcp) || !reflect.DeepEqual(cli, route) {
		t.Errorf("%s:\n cli   %+v\n mcp   %+v\n route %+v", what, cli, mcp, route)
	}
}

// TestBlockStartParity: every start the kernel takes gives byte-identical
// declarations and intent digest from pacto block plan, pacto_block_plan
// and POST /api/block/plan.
func TestBlockStartParity(t *testing.T) {
	s := newBlockSurfaces(t)
	wrap := writeFile(t, "wrap.yaml", "kind: helm\nname: pg\nchart: bitnami/postgresql\nchoices:\n  - {path: primary.persistence.size, tier: tunable}\n")
	starts := map[string]struct {
		cli         []string
		args, extra map[string]any
	}{
		"Scratch":       {[]string{"scratch:/tmp/orders"}, map[string]any{"scratch": map[string]any{"dir": "/tmp/orders"}}, nil},
		"Workload":      {[]string{"workload:billing/orders"}, map[string]any{"workload": "billing/orders"}, nil},
		"Inferred":      {[]string{"inferred:reg.io/acme/pacto-inferred/orders:g1"}, map[string]any{"inferred": "reg.io/acme/pacto-inferred/orders:g1"}, nil},
		"Wrap":          {[]string{"wrap:" + wrap}, map[string]any{"wrap": map[string]any{"kind": "helm", "name": "pg", "chart": "bitnami/postgresql", "choices": []any{map[string]any{"path": "primary.persistence.size", "tier": "tunable"}}}}, nil},
		"GoldenPath":    {[]string{"golden-path:reg.io/acme/paths/http:1.0.0@sha256:p"}, map[string]any{"golden_path": "reg.io/acme/paths/http:1.0.0@sha256:p"}, nil},
		"Catalog":       {[]string{"catalog:reg.io/acme/catalog/pg:1.0.0@sha256:c"}, map[string]any{"catalog": "reg.io/acme/catalog/pg:1.0.0@sha256:c"}, nil},
		"Import":        {[]string{"import:reg.io/other/pg:1.0.0@sha256:i"}, map[string]any{"import": "reg.io/other/pg:1.0.0@sha256:i"}, nil},
		"External":      {[]string{"external:stripe", "--offering", "payments"}, map[string]any{"external": map[string]any{"identity": "stripe", "offering": "payments"}}, nil},
		"UpgradeOrigin": {[]string{"upgrade-origin:reg.io/acme/paths/http:2.0.0@sha256:q"}, map[string]any{"upgrade_origin": map[string]any{"to": "reg.io/acme/paths/http:2.0.0@sha256:q"}}, nil},
		"Revision":      {[]string{"revision:sha256:r"}, map[string]any{"revision": map[string]any{"digest": "sha256:r"}}, nil},
		// No kind reads what runs yet, so every surface refuses adopt-live alike: TestAdoptLiveRefusalParity.
		"AdoptLive": {},
		// Variables are no start of their own: they set a golden-path start's template variables.
		"Variables": {[]string{"golden-path:reg.io/acme/paths/http:1.0.0@sha256:p", "--variables", writeFile(t, "variables.yaml", "replicas: 3\n")},
			map[string]any{"golden_path": "reg.io/acme/paths/http:1.0.0@sha256:p"}, map[string]any{"variables": map[string]any{"replicas": 3}}},
		// Skeleton is no start of its own: language picks it on a golden-path start.
		"Skeleton": {[]string{"golden-path:reg.io/acme/paths/http:1.0.0@sha256:p", "--language", "go"}, map[string]any{"golden_path": "reg.io/acme/paths/http:1.0.0@sha256:p"},
			map[string]any{"language": "go"}},
		// Without is no start of its own: it leaves offerings out of a golden-path start.
		"Without": {[]string{"golden-path:reg.io/acme/paths/http:1.0.0@sha256:p", "--without", "postgresql"}, map[string]any{"golden_path": "reg.io/acme/paths/http:1.0.0@sha256:p"},
			map[string]any{"without": []any{"postgresql"}}},
	}
	for f := range reflect.TypeFor[block.Start]().Fields() {
		if _, ok := starts[f.Name]; !ok {
			t.Errorf("start %s has no parity row", f.Name)
		}
	}
	delete(starts, "AdoptLive")
	for name, st := range starts {
		cli := s.cli(t, append([]string{"service/orders", "--registry", "reg.io/acme", "--owner", "team-a", "--version", "1.2.0", "--start"}, st.cli...)...)
		args := map[string]any{"kind": "service", "name": "orders", "registry": "reg.io/acme", "owner": "team-a", "version": "1.2.0", "start": st.args}
		maps.Copy(args, st.extra)
		same(t, name, cli, s.mcp(t, args), s.route(t, args))
		if cli.IntentDigest == "" {
			t.Errorf("%s: no intent digest: %+v", name, cli)
		}
		// A folder on this server (an upgrade merges over the service's
		// folder), or another registry read with its credentials, is never
		// read over HTTP.
		if path, stdioOnly := map[string]string{"Scratch": "start.scratch.dir", "Import": "start", "Catalog": "start", "UpgradeOrigin": "start.upgrade_origin"}[name]; stdioOnly {
			if r := s.httpMCP(t, args).Refusal; r == nil || r.Code != refusal.ExecuteNeedsStdio || r.Path != path || r.CLI == "" {
				t.Errorf("%s over HTTP: %+v", name, r)
			}
			continue
		}
		sameOverHTTP(t, name, cli, s.httpMCP(t, args))
	}
}

// TestAdoptLiveRefusalParity: an adopt-live start on a kind that reads
// nothing running is refused with one code, path and message by pacto
// block plan, pacto_block_plan and POST /api/block/plan.
func TestAdoptLiveRefusalParity(t *testing.T) {
	s := newBlockSurfaces(t)
	type refused struct {
		Refusal refusal.Refusal `json:"refusal"`
	}
	var cli, mcp refused
	out, _, _ := runRoot(t, s.d, nil, "block", "plan", "service/orders", "--registry", "reg.io/acme", "--owner", "team-a", "--version", "1.2.0", "--start", "adopt-live", "-o", "json")
	if err := json.Unmarshal([]byte(out), &cli); err != nil {
		t.Fatal(err, out)
	}
	args := map[string]any{"kind": "service", "name": "orders", "registry": "reg.io/acme", "owner": "team-a", "version": "1.2.0", "start": map[string]any{"adopt_live": true}}
	res, err := s.session.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_block_plan", Arguments: args})
	if err != nil || !res.IsError {
		t.Fatal(err, res)
	}
	data, _ := json.Marshal(res.StructuredContent)
	_ = json.Unmarshal(data, &mcp)
	body, _ := json.Marshal(args)
	r := httptest.NewRequest(http.MethodPost, "/api/block/plan", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.http.ServeHTTP(w, r)
	var route refusal.Refusal
	_ = json.Unmarshal(w.Body.Bytes(), &route)
	for what, got := range map[string]refusal.Refusal{"cli": cli.Refusal, "mcp": mcp.Refusal, "route": route} {
		if got.Code != refusal.ArgumentInvalid || got.Path != "start.adopt_live" || got.Message != cli.Refusal.Message || got.Message == "" {
			t.Errorf("%s: %+v", what, got)
		}
	}
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("route status %d", w.Code)
	}
}

// TestBlockPlanParity: an edit (values once and per environment against
// the block they fill, accepted ranges, an action) gives the same plan
// digest on every surface, and a refused one the same refusals.
func TestBlockPlanParity(t *testing.T) {
	s := newBlockSurfaces(t)
	prod := writeFile(t, "production.yaml", "storageGi: 30\n")
	bad := writeFile(t, "bad.yaml", "storageGi: 900\n")
	for _, tc := range []struct {
		name string
		cli  []string
		args map[string]any
		ok   bool
	}{
		{"edit", []string{"--values-json", `{"storageGi": 20}`, "--environment-values", "production=" + prod, "--proposed", "--accept", "ledger=^2.0.0", "--action", "edit"},
			map[string]any{"values": map[string]any{"storageGi": 20}, "environments": map[string]any{"production": map[string]any{"storageGi": 30}},
				"accept": []any{map[string]any{"field": "", "range": ""}, map[string]any{"field": "ledger", "range": "^2.0.0"}}, "action": "edit"}, true},
		{"refused values", []string{"--values-json", `{"storageGi": 900, "storegeGi": 1}`, "--environment-values", "production=" + bad},
			map[string]any{"values": map[string]any{"storageGi": 900, "storegeGi": 1}, "environments": map[string]any{"production": map[string]any{"storageGi": 900}}}, false},
		{"delete", []string{"--action", "delete"}, map[string]any{"action": "delete"}, false},
	} {
		cli := s.cli(t, append([]string{"service/orders", "--registry", "reg.io/acme", "--block", parityRef}, tc.cli...)...)
		args := map[string]any{"kind": "service", "name": "orders", "registry": "reg.io/acme", "block": parityRef}
		for k, v := range tc.args {
			args[k] = v
		}
		same(t, tc.name, cli, s.mcp(t, args), s.route(t, args))
		sameOverHTTP(t, tc.name, cli, s.httpMCP(t, args))
		if refused := len(cli.Refusals) > 0; refused == tc.ok || (tc.ok && cli.IntentDigest == "") {
			t.Errorf("%s: %+v", tc.name, cli)
		}
	}
}

// TestBlockToolsCoverEveryKind: every registered kind but a pending one
// reaches its planner through pacto_block_plan on the CLI's own kernel, and
// has at least one row in the conformance table.
func TestBlockToolsCoverEveryKind(t *testing.T) {
	svc := app.NewService(nil, nil)
	d := defaultDeps()
	cmd := newMCPCommand(svc, "v", d)
	cmd.SetContext(t.Context())
	server, err := buildMCPServer(cmd, svc, "v", nil, d)
	if err != nil {
		t.Fatal(err)
	}
	ct, st := mcpsdk.NewInMemoryTransports()
	if _, err := server.Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "c", Version: "1"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	noPlanner := func(kind block.Kind) bool {
		res, err := session.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_block_plan", Arguments: map[string]any{"kind": string(kind), "name": "x"}})
		if err != nil {
			t.Fatal(err)
		}
		text := res.Content[0].(*mcpsdk.TextContent).Text
		return res.IsError && strings.Contains(text, "no planner is registered for kind")
	}
	if !noPlanner("nope") {
		t.Fatal("an unknown kind reached a planner")
	}
	rows := conformanceKinds(t)
	for _, spec := range block.Kinds() {
		if spec.Pending != "" {
			continue // a pending row is planned by the story it names
		}
		if noPlanner(spec.Kind) {
			t.Errorf("pacto_block_plan reaches no planner for kind %s", spec.Kind)
		}
		if !slices.Contains(rows, string(spec.Kind)) {
			t.Errorf("kind %s has no row in pkg/block/testdata/conformance.yaml", spec.Kind)
		}
	}
}

// conformanceKinds are the block kinds the conformance table's rows name.
func conformanceKinds(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("../../pkg/block/testdata/conformance.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Rows []struct {
			Kinds []string `yaml:"kinds"`
		} `yaml:"rows"`
	}
	if err := contract.DecodeYAML(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, r := range doc.Rows {
		kinds = append(kinds, r.Kinds...)
	}
	return kinds
}

// TestExceptionParity: accepting a vulnerability until a date gives the same
// change, so the same intent digest, from pacto block plan,
// pacto_block_plan and POST /api/block/plan.
func TestExceptionParity(t *testing.T) {
	s := newBlockSurfaces(t)
	until := time.Now().UTC().AddDate(0, 0, 7).Format(time.DateOnly) // within delivery.MaxExceptionDays
	v := map[string]any{"id": "CVE-2026-0001", "until": until, "reason": "not reachable"}
	cli := s.cli(t, "service/reg.io/acme/reports", "--registry", "reg.io/acme", "--accept-vulnerability", "CVE-2026-0001", "--until", until, "--reason", "not reachable")
	args := map[string]any{"kind": "service", "name": "reg.io/acme/reports", "registry": "reg.io/acme"}
	route := map[string]any{"kind": "service", "name": "reg.io/acme/reports", "registry": "reg.io/acme", "acceptVulnerability": v}
	args["accept_vulnerability"] = v
	same(t, "exception", cli, s.mcp(t, args), s.route(t, route))
	if cli.IntentDigest == "" || !strings.Contains(cli.Declarations, `"until":"`+until+`"`) {
		t.Fatalf("%+v", cli)
	}
	// A withdrawal is the same change from each surface too.
	w := map[string]any{"id": "CVE-2026-0001", "reason": "fixed", "withdraw": true}
	wcli := s.cli(t, "service/reg.io/acme/reports", "--registry", "reg.io/acme", "--withdraw-vulnerability", "CVE-2026-0001", "--reason", "fixed")
	args["accept_vulnerability"], route["acceptVulnerability"] = w, w
	same(t, "withdrawal", wcli, s.mcp(t, args), s.route(t, route))
	if !strings.Contains(wcli.Declarations, `"withdraw":true`) {
		t.Fatalf("%+v", wcli)
	}
	// With ranges too, the CLI sends both, and the accept engine refuses the pair.
	both := s.cli(t, "service/reg.io/acme/reports", "--registry", "reg.io/acme", "--accept-vulnerability", "CVE-2026-0001", "--proposed")
	if !strings.Contains(both.Declarations, `"accept":[{`) || !strings.Contains(both.Declarations, `"id":"CVE-2026-0001"`) {
		t.Fatalf("%+v", both)
	}
}

// TestImportParity: an import with an overlay hands the kernel the same
// change from pacto block plan, pacto_block_plan and POST /api/block/plan,
// to the intent digest, and an overlay with no import start the same
// refusal.
func TestImportParity(t *testing.T) {
	s := newBlockSurfaces(t)
	overlay := writeFile(t, "overlay.json", `{"properties":{"storageGi":{"maximum":100}}}`)
	narrow := map[string]any{"properties": map[string]any{"storageGi": map[string]any{"maximum": 100}}}
	for _, tc := range []struct {
		name  string
		start []string
		args  map[string]any
		ok    bool
	}{
		{"import", []string{"--start", "import:reg.io/other/pg:1.0.0@sha256:i"}, map[string]any{"start": map[string]any{"import": "reg.io/other/pg:1.0.0@sha256:i"}}, true},
		{"overlay without import", []string{"--start", "catalog:reg.io/other/catalog:1.0.0"}, map[string]any{"start": map[string]any{"catalog": "reg.io/other/catalog:1.0.0"}}, false},
	} {
		cli := s.cli(t, append([]string{"offering/pg", "--registry", "reg.io/acme", "--overlay", overlay}, tc.start...)...)
		args := map[string]any{"kind": "offering", "name": "pg", "registry": "reg.io/acme", "overlay": narrow}
		for k, v := range tc.args {
			args[k] = v
		}
		same(t, tc.name, cli, s.mcp(t, args), s.route(t, args))
		if refused := len(cli.Refusals) > 0; refused == tc.ok || (tc.ok && (cli.IntentDigest == "" || cli.Grade != "BREAKING")) {
			t.Errorf("%s: %+v", tc.name, cli)
		}
	}
	text, _, _ := runRoot(t, s.d, nil, "block", "plan", "offering/pg", "--registry", "reg.io/acme", "--start", "import:reg.io/other/pg:2.0.0@sha256:i")
	if !strings.Contains(text, "grade: BREAKING\n") {
		t.Error(text)
	}
}

// TestImportTrustFlagsNotOnMCP: no block tool takes whom to trust; a
// publisher is trusted through the installation's settings, or for one
// run on the CLI.
func TestImportTrustFlagsNotOnMCP(t *testing.T) {
	s := newBlockSurfaces(t)
	tools, err := s.session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, tool := range tools.Tools {
		if !strings.HasPrefix(tool.Name, "pacto_block_") {
			continue
		}
		n++
		schema, _ := json.Marshal(tool.InputSchema)
		if strings.Contains(strings.ToLower(string(schema)), `"trust`) {
			t.Errorf("%s takes a trust argument: %s", tool.Name, schema)
		}
	}
	if n == 0 {
		t.Fatal("no block tool listed")
	}
}

// parityCatalogs serves catalog a, two offerings of which one is trusted,
// and fails catalog b.
type parityCatalogs struct{}

func (parityCatalogs) Entries(_ context.Context, c block.Catalog) ([]block.Block, error) {
	if c.Name == "b" {
		return nil, refusal.New(refusal.BlockSignatureUnverified, "catalog:b", "no signature by b@x verifies")
	}
	var out []block.Block
	for _, n := range []string{"pg", "redis"} {
		out = append(out, block.Block{Kind: block.KindOffering, Name: n, Ref: block.Ref{Repo: "vendor.io/a/" + n, Version: "1.0.0", Digest: "sha256:" + n},
			Provenance: block.Provenance{Origin: block.OriginCatalog, Catalog: c.Name}})
	}
	return out, nil
}

func (parityCatalogs) Judge(_ context.Context, b *block.Block) {
	b.Provenance.Publisher, b.Provenance.Trust, b.Provenance.Verdict = "pub@a", string(refusal.BlockPublisherNotTrusted), "none"
	if b.Name == "pg" {
		b.Provenance.Signer, b.Provenance.Trust = "pub@a", block.TrustTrusted
	}
}

// listAnswer is a catalog listing as every surface answers it.
type listAnswer struct {
	Blocks []struct {
		Kind, Name, Ref, Origin, Signer, Catalog, Publisher, Trust string
		Verdict                                                    string `json:"publisherVerdict"`
	} `json:"blocks"`
	Partial     string   `json:"partial"`
	Limitations []string `json:"limitations"`
}

// TestCatalogListParity: pacto block list --source catalogs,
// pacto_block_list {source: catalogs} and GET /api/block/list?source=catalogs
// answer the same entries, trust, partial and limitations; the text output
// names each entry's catalog and trust and each limitation.
func TestCatalogListParity(t *testing.T) {
	trust := &block.Trust{Catalogs: []block.Catalog{{Name: "a", Ref: "vendor.io/catalogs/a:1.0.0"}, {Name: "b", Ref: "vendor.io/catalogs/b:1.0.0"}}}
	s := newBlockSurfacesOver(t, block.Options{Registry: parityRegistry{}, Catalogs: parityCatalogs{},
		Facts: func(context.Context) block.Facts { return block.Facts{Read: true, Trust: trust} }})
	cli, mcp, route := s.catalogAnswers(t)
	if len(cli.Blocks) != 2 || cli.Blocks[0].Trust != block.TrustTrusted || cli.Blocks[1].Trust != string(refusal.BlockPublisherNotTrusted) || cli.Partial == "" || len(cli.Limitations) != 1 {
		t.Fatalf("%+v", cli)
	}
	if !reflect.DeepEqual(cli, mcp) || !reflect.DeepEqual(cli, route) {
		t.Errorf("\n cli   %+v\n mcp   %+v\n route %+v", cli, mcp, route)
	}
	text, _, _ := runRoot(t, s.d, nil, "block", "list", "--source", "catalogs")
	if !strings.Contains(text, "catalog a\ttrusted") || !strings.Contains(text, "limitation: catalog b: BlockSignatureUnverified") || !strings.Contains(text, "partial: ") {
		t.Fatal(text)
	}
}

// catalogAnswers is the catalog listing from the CLI, MCP and HTTP.
func (s *blockSurfaces) catalogAnswers(t *testing.T) (cli, mcp, route listAnswer) {
	t.Helper()
	out, stderr, _ := runRoot(t, s.d, nil, "block", "list", "--source", "catalogs", "-o", "json")
	if err := json.Unmarshal([]byte(out), &cli); err != nil || !strings.Contains(out, `"asOf"`) {
		t.Fatalf("%v\n%s%s", err, out, stderr)
	}
	res, err := s.session.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_block_list", Arguments: map[string]any{"source": "catalogs"}})
	if err != nil || json.Unmarshal([]byte(res.Content[0].(*mcpsdk.TextContent).Text), &mcp) != nil {
		t.Fatal(err, res)
	}
	w := httptest.NewRecorder()
	s.http.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/block/list?source=catalogs", nil))
	if err := json.Unmarshal(w.Body.Bytes(), &route); err != nil {
		t.Fatal(err, w.Body)
	}
	return cli, mcp, route
}

// rootCatalogs records the trusted root the caller verifies catalogs with.
type rootCatalogs struct{ root *string }

func (c rootCatalogs) Entries(ctx context.Context, _ block.Catalog) ([]block.Block, error) {
	*c.root = app.BlockCallerOf(ctx).Declare.Signing.TrustedRoot
	return nil, nil
}

func (rootCatalogs) Judge(context.Context, *block.Block) {}

// TestCatalogListTrustedRoot: pacto block list --trusted-root verifies the
// catalogs with that Sigstore trusted root, as an installation on a private
// Sigstore needs.
func TestCatalogListTrustedRoot(t *testing.T) {
	var root string
	trust := &block.Trust{Catalogs: []block.Catalog{{Name: "a", Ref: "vendor.io/catalogs/a:1.0.0"}}}
	s := newBlockSurfacesOver(t, block.Options{Registry: parityRegistry{}, Catalogs: rootCatalogs{&root},
		Facts: func(context.Context) block.Facts { return block.Facts{Read: true, Trust: trust} }})
	if _, stderr, err := runRoot(t, s.d, nil, "block", "list", "--source", "catalogs", "--trusted-root", "/etc/sigstore/root.json"); err != nil || root != "/etc/sigstore/root.json" {
		t.Fatalf("root %q: %v %s", root, err, stderr)
	}
}

// rootPlanner is parityPlanner with the trusted root the caller verifies
// imports with folded into the change, so the intent digest moves with it.
type rootPlanner struct{ parityPlanner }

func (p rootPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	c.Name += "@" + app.BlockCallerOf(ctx).Declare.Signing.TrustedRoot
	return p.parityPlanner.Plan(ctx, c)
}

// TestImportTrustedRootParity: pacto mcp --trusted-root reaches the import
// path as pacto block plan --trusted-root does, so an agent and a person
// get the same intent digest for an import signed under a private root.
func TestImportTrustedRootParity(t *testing.T) {
	const root = "/etc/sigstore/root.json"
	s := newBlockSurfacesOver(t, block.Options{Registry: parityRegistry{}, Planners: map[block.Kind]block.Planner{block.KindService: rootPlanner{}}},
		"--trusted-root", root)
	const ref = "reg.io/other/pg:1.0.0@sha256:i"
	cli := s.cli(t, "service/orders", "--registry", "reg.io/acme", "--owner", "team-a", "--version", "1.2.0", "--start", "import:"+ref, "--trusted-root", root)
	mcp := s.mcp(t, map[string]any{"kind": "service", "name": "orders", "registry": "reg.io/acme", "owner": "team-a", "version": "1.2.0", "start": map[string]any{"import": ref}})
	if cli.IntentDigest == "" || !reflect.DeepEqual(cli, mcp) || !strings.Contains(cli.Declarations, "orders@"+root) {
		t.Fatalf("\n cli %+v\n mcp %+v", cli, mcp)
	}
	if plain := s.cli(t, "service/orders", "--registry", "reg.io/acme", "--owner", "team-a", "--version", "1.2.0", "--start", "import:"+ref); plain.IntentDigest == cli.IntentDigest {
		t.Fatal("the trusted root did not reach the planner")
	}
}

// TestSourcePlanParity: a source plans with its document as its values,
// with no --block, and the CLI, MCP and HTTP hand the kernel the same
// change.
func TestSourcePlanParity(t *testing.T) {
	s := newBlockSurfaces(t)
	doc := map[string]any{"type": "grafana", "url": "https://g.acme.io", "datasource": "prom"}
	raw, _ := json.Marshal(doc)
	cli := s.cli(t, "source/prom", "--registry", "reg.io/acme", "--values-json", string(raw))
	args := map[string]any{"kind": "source", "name": "prom", "registry": "reg.io/acme", "values": doc}
	same(t, "source", cli, s.mcp(t, args), s.route(t, args))
	if len(cli.Refusals) != 0 || !strings.Contains(string(cli.Declarations), `"values":{"datasource":"prom","type":"grafana"`) {
		t.Fatalf("%+v", cli)
	}
}

// secretProducerRef is the pinned producer the binding parity offering names.
var secretProducerRef = block.Ref{Repo: "reg.io/acme/platform/producers/kube-secret", Version: "1.0.0", Digest: "sha256:ks"}

// secretRegistry holds the producer at secretProducerRef, whose Composition
// composes a connection Secret named from the composite holding endpoint.
type secretRegistry struct{ parityRegistry }

func (secretRegistry) Resolve(_ context.Context, r block.Ref) (block.Block, error) {
	if r.Repo != secretProducerRef.Repo {
		return parityBlock, nil
	}
	return block.Block{Ref: secretProducerRef, Kind: block.KindProducer, Name: "kube-secret", Files: map[string][]byte{"composition.yaml": []byte(
		"apiVersion: apiextensions.crossplane.io/v1\nkind: Composition\nspec:\n  resources:\n" +
			"    - base:\n        apiVersion: kubernetes.crossplane.io/v1alpha2\n        kind: Object\n" +
			"        spec: {forProvider: {manifest: {apiVersion: v1, kind: Secret, metadata: {name: x}, stringData: {endpoint: x}}}}\n" +
			"      patches: [{fromFieldPath: metadata.name, toFieldPath: spec.forProvider.manifest.metadata.name}]\n")}}, nil
}

// bindingPlanner drafts an offering whose producers file pins the producer
// at secretProducerRef and declares keys as its outputs.
type bindingPlanner struct{ keys string }

func (b bindingPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	p, err := parityPlanner{}.Plan(ctx, c)
	p.Files = map[string][]byte{block.ProducersFile: []byte("producers: {staging: oci://" + secretProducerRef.Repo + ":1.0.0@" + secretProducerRef.Digest + "}\n" +
		"creates: [{group: kubernetes.crossplane.io, kind: Object}]\n" +
		"outputs: {keys: [" + b.keys + "], secret: \"{name}\"}\n")}
	return p, err
}

func (bindingPlanner) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return block.Ref{}, nil
}

// TestOfferingSecretBindingParity: pacto block plan, pacto_block_plan and
// POST /api/block/plan, over the kernel publish checks again, accept an
// offering whose pinned producer composes only the connection Secret its
// outputs declare, and refuse any other Secret with ProducerResourceNotAllowed
// and its next step.
func TestOfferingSecretBindingParity(t *testing.T) {
	for keys, refused := range map[string]bool{"endpoint": false, "password": true} {
		s := newBlockSurfacesOver(t, block.Options{Registry: secretRegistry{}, Planners: map[block.Kind]block.Planner{block.KindOffering: bindingPlanner{keys}}})
		args := map[string]any{"kind": "offering", "name": "pg", "registry": "reg.io/acme"}
		cli := s.cli(t, "offering/pg", "--registry", "reg.io/acme")
		mcp, route := s.mcp(t, args), s.route(t, args)
		if !reflect.DeepEqual(cli.Refusals, mcp.Refusals) || !reflect.DeepEqual(cli.Refusals, route.Refusals) {
			t.Errorf("outputs %s:\n cli   %+v\n mcp   %+v\n route %+v", keys, cli.Refusals, mcp.Refusals, route.Refusals)
		}
		got := slices.ContainsFunc(cli.Refusals, func(r refusal.Refusal) bool {
			return r.Code == refusal.ProducerResourceNotAllowed && strings.Contains(r.CLI, "outputs.keys")
		})
		if got != refused {
			t.Errorf("outputs %s: refused %v, want %v: %+v", keys, got, refused, cli.Refusals)
		}
	}
}

// TestLadderRefusalParity: the platform map's own codes, and
// GateAlreadyOnStep by the gates the installation published, reach pacto
// block plan, pacto_block_plan and POST /api/block/plan from the service's
// own ladder planner as the same refusals.
func TestLadderRefusalParity(t *testing.T) {
	noKube(t)
	srv := testutil.NewServer(t, registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	host := strings.TrimPrefix(srv.URL, "http://")
	t.Setenv("PACTO_INSECURE_REGISTRIES", host)
	reg := host + "/acme"
	svc := app.NewService(nil, nil)
	publishGates(t, reg)
	s := newBlockSurfacesAt(t, svc, svc.BlockKernel(), reg)
	for name, m := range map[string]string{
		"EnvironmentSelfUpstream": `{"environments":[{"name":"dev","upstreams":["dev"]}],"ladders":[{"name":"web","path":["dev"]}]}`,
		"LadderNotLinear":         `{"environments":[{"name":"dev"}],"ladders":[{"name":"web","path":["dev","qa"]}]}`,
		"LadderCycle":             `{"environments":[{"name":"dev"},{"name":"prod"}],"ladders":[{"name":"a","path":["dev","prod"]},{"name":"b","path":["prod","dev"]}]}`,
		"GateAlreadyOnStep":       `{"environments":[{"name":"dev"},{"name":"prod"}],"ladders":[{"name":"web","path":["dev","prod"],"gates":{"dev>prod":["release","cab"]}}]}`,
		// a step twice in one path is the mistake it makes, never the shape's ParameterOutOfRange
		"LadderCycle/step twice":                   `{"environments":[{"name":"dev"},{"name":"prod"}],"ladders":[{"name":"web","path":["dev","prod","dev"]}]}`,
		"EnvironmentSelfUpstream/step into itself": `{"environments":[{"name":"dev"},{"name":"prod"}],"ladders":[{"name":"web","path":["dev","dev","prod"]}]}`,
	} {
		code, _, _ := strings.Cut(name, "/")
		var values map[string]any
		_ = json.Unmarshal([]byte(m), &values)
		args := map[string]any{"kind": "ladder", "name": "acme", "registry": reg, "values": values}
		cli := s.cli(t, "ladder/acme", "--registry", reg, "--values-json", m)
		// A refused plan over HTTP (422) answers its draft and intent digest beside its refusals.
		same(t, name, cli, s.mcp(t, args), s.route(t, args))
		if len(cli.Refusals) != 1 || string(cli.Refusals[0].Code) != code {
			t.Errorf("%s: %+v", name, cli.Refusals)
		}
	}
}

// publishGates writes two approval gates, release and cab, under reg as
// the gate publish does, signed by a key: readers take the gate types
// unverified.
func publishGates(t *testing.T, reg string) {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	kp, _ := signing.FromPrivateKey(priv)
	r, err := remote.NewRepository(reg + "/" + oci.GatesRepository)
	if err != nil {
		t.Fatal(err)
	}
	r.PlainHTTP = true
	for _, name := range []string{"release", "cab"} {
		bundle, err := delivery.SignSettings(t.Context(), signing.Keyed(kp, ""), delivery.SettingsDeclaration{Values: "type: approval\napprovers: [" + contract.Owner{Team: name}.KeyString() + "]\n", Kind: "policy", Tag: name + "-1"})
		if err == nil {
			err = ocireferrer.PushWriteOnce(t.Context(), r, ocireferrer.Build(delivery.SettingsArtifactType, delivery.BundleMediaType, bundle, nil, nil), name+"-1")
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// TestGateInUseParity: deleting a gate a step of the published platform
// map references is BlockInUse naming that step on pacto block plan,
// pacto_block_plan and POST /api/block/plan; with no map published no
// step references it.
func TestGateInUseParity(t *testing.T) {
	noKube(t)
	srv := testutil.NewServer(t, registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	host := strings.TrimPrefix(srv.URL, "http://")
	t.Setenv("PACTO_INSECURE_REGISTRIES", host)
	reg := host + "/acme"
	svc := app.NewService(nil, nil)
	publishGates(t, reg)
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	kp, _ := signing.FromPrivateKey(priv)
	r, err := remote.NewRepository(reg + "/" + oci.LadderRepository)
	if err != nil {
		t.Fatal(err)
	}
	r.PlainHTTP = true
	m := "environments: [{name: dev}, {name: prod}]\nladders: [{name: web, path: [dev, prod], gates: {dev>prod: [release]}}]\n"
	bundle, err := delivery.SignSettings(t.Context(), signing.Keyed(kp, ""), delivery.SettingsDeclaration{Values: m, Kind: "ladder", Tag: delivery.LadderTagPrefix + "1"})
	if err == nil {
		err = ocireferrer.PushWriteOnce(t.Context(), r, ocireferrer.Build(delivery.SettingsArtifactType, delivery.BundleMediaType, bundle, nil, nil), delivery.LadderTagPrefix+"1")
	}
	if err != nil {
		t.Fatal(err)
	}
	s := newBlockSurfacesAt(t, svc, svc.BlockKernel(), reg)
	args := map[string]any{"kind": "policy", "name": "release", "registry": reg, "action": "delete"}
	cli := s.cli(t, "policy/release", "--registry", reg, "--action", "delete")
	if mcp, route := s.mcp(t, args), s.route(t, args); !reflect.DeepEqual(cli.Refusals, mcp.Refusals) || !reflect.DeepEqual(cli.Refusals, route.Refusals) {
		t.Errorf("\n cli   %+v\n mcp   %+v\n route %+v", cli, mcp, route)
	}
	if len(cli.Refusals) != 1 || cli.Refusals[0].Code != refusal.BlockInUse || !strings.Contains(cli.Refusals[0].Message, "in use by ladders.web.gates.dev>prod") {
		t.Fatalf("%+v", cli.Refusals)
	}
	other := host + "/other"
	if a := s.cli(t, "policy/release", "--registry", other, "--action", "delete"); slices.ContainsFunc(a.Refusals, func(r refusal.Refusal) bool { return r.Code == refusal.BlockInUse }) {
		t.Fatalf("no map published: %+v", a.Refusals)
	}
}

// TestBlockKindParityOverHTTP: every registered kind plans on pacto block
// plan, a stdio pacto_block_plan, POST /api/block/plan and an HTTP
// pacto_block_plan with one plan, which the HTTP server answers as the
// caller's draft that waits for a person; it serves no publish.
func TestBlockKindParityOverHTTP(t *testing.T) {
	s := newBlockSurfaces(t)
	for _, spec := range block.Kinds() {
		if spec.Pending == "" { // a pending row is planned by the story it names
			kindParityOverHTTP(t, s, spec.Kind)
		}
	}
	tools, err := s.remote.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if (tool.Name == "pacto_block_publish" || strings.Contains(tool.Name, "approve")) && !pactomcp.IsStub(tool) {
			t.Errorf("the HTTP server serves %s", tool.Name)
		}
		if tool.Name == "pacto_block_plan" && !strings.Contains(tool.Description, "waits for a person") {
			t.Errorf("pacto_block_plan does not say a plan waits for a person: %s", tool.Description)
		}
	}
}

// kindParityOverHTTP plans a change of kind on every surface. An
// installation's own platform documents are planned with no registry here:
// under one they read the published platform map (TestLadderRefusalParity),
// and the dashboard, and an HTTP server with an installation registry,
// always plan under its own, so they are planned over HTTP on a server with
// none (bare).
func kindParityOverHTTP(t *testing.T, s *blockSurfaces, kind block.Kind) {
	t.Helper()
	cliArgs, args := []string{string(kind) + "/orders"}, map[string]any{"kind": string(kind), "name": "orders"}
	installed := slices.Contains([]block.Kind{block.KindLadder, block.KindPolicy, block.KindPlacement}, kind)
	if !installed {
		cliArgs, args["registry"] = append(cliArgs, "--registry", "reg.io/acme"), "reg.io/acme"
	}
	var stdio planAnswer
	if kind == block.KindAdoption { // pacto block plan and stdio read a cluster for an adoption, which this test has none of
		stdio = s.route(t, args)
	} else {
		stdio = s.mcp(t, args)
		sameRefusals(t, string(kind)+" cli", stdio, s.cli(t, cliArgs...))
	}
	remote := s.remote
	if installed {
		remote = s.bare
	}
	got := httpMCPOn(t, remote, args)
	sameRefusals(t, string(kind)+" http", stdio, got.planAnswer)
	if len(stdio.Refusals) == 0 && !waitsForPerson(got, kind) {
		t.Errorf("%s: no draft of the change that waits for a person: %+v", kind, got)
	}
	if !installed {
		sameRefusals(t, string(kind)+" route", stdio, s.route(t, args))
	}
}

// waitsForPerson is whether a is a draft of a kind change, by an author,
// that waits for a person and names how they accept it.
func waitsForPerson(a draftAnswer, kind block.Kind) bool {
	d := a.Draft
	return d != nil && d.ActorClass == "agent" && d.WaitsFor == "person" && d.Author != "" && strings.Contains(d.Accept, "pacto block publish --plan") &&
		a.Change != nil && a.Change.Kind == kind
}

// sameRefusals fails unless got is want's plan: the same intent digest
// when it planned, else the same codes at the same paths (a schema's
// message lists its fields in no fixed order).
func sameRefusals(t *testing.T, what string, want, got planAnswer) {
	t.Helper()
	keys := func(a planAnswer) []string {
		out := []string{a.IntentDigest}
		if len(a.Refusals) > 0 {
			out = nil
		}
		for _, r := range a.Refusals {
			out = append(out, string(r.Code)+"@"+r.Path)
		}
		return out
	}
	if !slices.Equal(keys(want), keys(got)) {
		t.Errorf("%s:\n want %+v\n got  %+v", what, want, got)
	}
}

// TestBlockPlanOutsideViewOverHTTP: over HTTP a change that pins a block,
// or changes a published block, outside the caller's view is refused as a
// missing one, and nothing is planned.
func TestBlockPlanOutsideViewOverHTTP(t *testing.T) {
	s := newBlockSurfaces(t)
	for name, args := range map[string]map[string]any{
		"block":   {"kind": "service", "name": "orders", "registry": "reg.io/acme", "block": "oci://reg.io/hidden/pg:1.0.0@sha256:h"},
		"subject": {"kind": "offering", "name": "hidden", "registry": "reg.io/acme", "action": "delete"},
		"start":   {"kind": "service", "name": "x", "registry": "reg.io/acme", "start": map[string]any{"golden_path": "reg.io/hidden/p:1.0.0@sha256:p"}},
	} {
		if got := s.httpMCP(t, args); got.Refusal == nil || got.Refusal.Code != refusal.NotFound || got.IntentDigest != "" {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// An installation's own document is no one's block; planned with no
	// registry on a server with none, as one with a registry plans it under
	// its own (TestRemoteBlockCallerPlansAgainstTheInstallationRegistry).
	args := map[string]any{"kind": "ladder", "name": "acme"}
	if got := httpMCPOn(t, s.bare, args); got.Refusal != nil || got.Draft == nil {
		t.Errorf("ladder: %+v", got)
	}
}

// TestEnvironmentNeedsPlatformParity: an environment offering planned
// against an installation at scope namespace is EnvironmentNeedsPlatform,
// with one path, message and next step, on pacto block plan, a stdio
// pacto_block_plan, an HTTP pacto_block_plan and POST /api/block/plan.
func TestEnvironmentNeedsPlatformParity(t *testing.T) {
	noKube(t)
	b, _ := json.Marshal(detect.Result{SchemaVersion: detect.SchemaVersion, AsOf: time.Now(), Cluster: "c1",
		Installation: &detect.Installation{Profile: []string{"platform", "namespace"}, Registry: "reg.example/acme"}})
	file := writeFile(t, "detected.json", string(b))
	svc := app.NewService(nil, nil)
	s := newBlockSurfacesAt(t, svc, svc.BlockKernel(), "reg.example/acme", "--detected", file)
	var cli struct {
		Refusal refusal.Refusal `json:"refusal"`
	}
	out, _, _ := runRoot(t, s.d, nil, "block", "plan", "environment-offering/pr-482", "--registry", "reg.example/acme", "--detected", file, "-o", "json")
	if err := json.Unmarshal([]byte(out), &cli); err != nil {
		t.Fatal(err, out)
	}
	args := map[string]any{"kind": "environment-offering", "name": "pr-482", "registry": "reg.example/acme"}
	var mcp struct {
		Refusal refusal.Refusal `json:"refusal"`
	}
	res, err := s.session.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_block_plan", Arguments: args})
	if err != nil || !res.IsError {
		t.Fatal(err, res)
	}
	data, _ := json.Marshal(res.StructuredContent)
	_ = json.Unmarshal(data, &mcp)
	body, _ := json.Marshal(args)
	r := httptest.NewRequest(http.MethodPost, "/api/block/plan", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.http.ServeHTTP(w, r)
	var route refusal.Refusal
	_ = json.Unmarshal(w.Body.Bytes(), &route)
	remote := s.httpMCP(t, args).Refusal
	if remote == nil {
		t.Fatal("the HTTP server planned an environment at scope namespace")
	}
	want := cli.Refusal
	if want.Code != refusal.EnvironmentNeedsPlatform || want.Path != "environments[pr-482]" || !strings.Contains(want.CLI, "need profile platform") {
		t.Fatalf("cli: %+v\n%s", want, out)
	}
	for what, got := range map[string]refusal.Refusal{"stdio": mcp.Refusal, "http": *remote, "route": route} {
		if got.Code != want.Code || got.Path != want.Path || got.Message != want.Message || got.CLI != want.CLI {
			t.Errorf("%s: %+v, want %+v", what, got, want)
		}
	}
}

// TestClusterMemberDraftWaitsForPerson (E74): an agent's cluster-member
// change is a draft that waits for a person on every MCP surface: over
// HTTP the plan is the draft, and over stdio a publish writes nothing and
// hands the decision to a person.
func TestClusterMemberDraftWaitsForPerson(t *testing.T) {
	noUses := func(context.Context, block.Kind, block.Ref) ([]block.Use, error) { return nil, nil }
	s := newBlockSurfacesOver(t, block.Options{Registry: parityRegistry{}, Uses: noUses})
	args := map[string]any{"kind": "cluster-member", "name": "eu-1", "registry": "reg.io/acme", "action": "delete"}
	got := s.httpMCP(t, args)
	if got.Draft == nil || got.Draft.WaitsFor != "person" || got.Draft.ActorClass != "agent" || got.Change == nil || got.Change.Action != block.ActionDelete {
		t.Fatalf("http: %+v", got)
	}
	plan := s.mcp(t, args)
	res, err := s.session.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_block_publish", Arguments: map[string]any{"intent_digest": plan.IntentDigest, "on_behalf_of": "ana"}})
	if err != nil || res.IsError {
		t.Fatal(err, res)
	}
	var pub struct {
		Written         bool           `json:"written"`
		NeedsPerson     []refusal.Code `json:"needsPerson"`
		PrepareDecision string         `json:"prepareDecision"`
	}
	_ = json.Unmarshal([]byte(res.Content[0].(*mcpsdk.TextContent).Text), &pub)
	if pub.Written || !slices.Contains(pub.NeedsPerson, refusal.DestructiveNeedsPerson) || !strings.Contains(pub.PrepareDecision, "do not perform it") {
		t.Errorf("stdio publish: %+v", pub)
	}
}

// kindRegistry lists one published block of each registered kind, filtered
// by the listing's kind.
type kindRegistry struct{ parityRegistry }

func (kindRegistry) List(_ context.Context, q block.ListQuery) (block.ListPage, error) {
	var page block.ListPage
	for _, s := range block.Kinds() {
		if q.Kind == "" || q.Kind == s.Kind {
			name := "a-" + string(s.Kind)
			page.Blocks = append(page.Blocks, block.Block{Kind: s.Kind, Name: name, Ref: block.Ref{Repo: "reg.io/acme/" + name, Version: "1.0.0", Digest: "sha256:" + name}})
		}
	}
	return page, nil
}

// TestBlockListParityEveryKind: pacto block list --kind, pacto_block_list
// {kind} and GET /api/block/list?kind= list the same blocks for each of the
// seventeen kinds, canonical interfaces, adapters and Stages included.
func TestBlockListParityEveryKind(t *testing.T) {
	s := newBlockSurfacesOver(t, block.Options{Registry: kindRegistry{}})
	kinds := block.Kinds()
	if len(kinds) != 17 || !slices.ContainsFunc(kinds, func(k block.KindSpec) bool { return k.Kind == block.KindInterface }) ||
		!slices.ContainsFunc(kinds, func(k block.KindSpec) bool { return k.Kind == block.KindAdapter }) {
		t.Fatalf("%d kinds", len(kinds))
	}
	for _, spec := range kinds {
		k := string(spec.Kind)
		var cli, mcp, route listAnswer
		out, stderr, _ := runRoot(t, s.d, nil, "block", "list", "--kind", k, "-o", "json")
		if err := json.Unmarshal([]byte(out), &cli); err != nil {
			t.Fatalf("%s: %v\n%s%s", k, err, out, stderr)
		}
		res, err := s.session.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_block_list", Arguments: map[string]any{"kind": k}})
		if err != nil || json.Unmarshal([]byte(res.Content[0].(*mcpsdk.TextContent).Text), &mcp) != nil {
			t.Fatal(k, err, res)
		}
		w := httptest.NewRecorder()
		s.http.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/block/list?kind="+k, nil))
		if err := json.Unmarshal(w.Body.Bytes(), &route); err != nil {
			t.Fatal(k, err, w.Body)
		}
		if len(cli.Blocks) != 1 || cli.Blocks[0].Kind != k || !reflect.DeepEqual(cli, mcp) || !reflect.DeepEqual(cli, route) {
			t.Errorf("%s:\n cli   %+v\n mcp   %+v\n route %+v", k, cli, mcp, route)
		}
	}
}

// TestOfferingBindingParity: an offering binding plan (--implements and the
// binding paths of --set) reaches the kernel as the same change, so the
// same plan and intent digest, from the CLI, pacto_block_plan and POST
// /api/block/plan.
func TestOfferingBindingParity(t *testing.T) {
	s := newBlockSurfacesOver(t, block.Options{Registry: parityRegistry{}, Planners: map[block.Kind]block.Planner{block.KindOffering: observedPlanner{}}})
	iface := "oci://reg.io/acme/interfaces/postgresql:1.0.0@sha256:" + strings.Repeat("a", 64)
	rds := "oci://reg.io/acme/adapters/postgresql/aws-rds:1.0.0@sha256:" + strings.Repeat("b", 64)
	cli := s.cli(t, "offering/postgresql", "--registry", "reg.io/acme", "--implements", iface, "--set", "adapters.production.ref="+rds,
		"--set", `adapters.production.values.securityGroups=["sg-1"]`)
	args := map[string]any{"kind": "offering", "name": "postgresql", "registry": "reg.io/acme",
		"edit": map[string]any{"implements": iface, "adapters.production.ref": rds, "adapters.production.values.securityGroups": []any{"sg-1"}}}
	same(t, "binding", cli, s.mcp(t, args), s.route(t, args))
	if !strings.Contains(cli.Declarations, `"adapters.production.ref":"`+rds+`"`) || !strings.Contains(cli.Declarations, `"implements":"`+iface+`"`) {
		t.Errorf("the plan carries no binding: %s", cli.Declarations)
	}
}

// observedPlanner is parityPlanner with a producers file naming what a
// detection observed, so the kernel's producer rules pass the plan through.
type observedPlanner struct{ parityPlanner }

func (pl observedPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	p, err := pl.parityPlanner.Plan(ctx, c)
	p.Files = map[string][]byte{block.ProducersFile: []byte("observed:\n  name: pg\n  detection: d\n")}
	return p, err
}

// TestAdapterDraftParity: a brownfield adapter draft (--start inferred:
// with --implements) reaches the kernel as the same change, so the same
// plan and intent digest, from the CLI, pacto_block_plan and POST
// /api/block/plan.
func TestAdapterDraftParity(t *testing.T) {
	s := newBlockSurfacesOver(t, block.Options{Registry: parityRegistry{}, Planners: map[block.Kind]block.Planner{block.KindAdapter: parityPlanner{}}})
	iface := "oci://reg.io/acme/interfaces/postgresql:1.0.0@sha256:" + strings.Repeat("a", 64)
	from := "reg.io/acme/pacto-inferred/idp-x/contributions:g1"
	cli := s.cli(t, "adapter/acme-xpostgres", "--registry", "reg.io/acme", "--start", "inferred:"+from, "--implements", iface)
	args := map[string]any{"kind": "adapter", "name": "acme-xpostgres", "registry": "reg.io/acme",
		"start": map[string]any{"inferred": from}, "edit": map[string]any{"implements": iface}}
	same(t, "adapter draft", cli, s.mcp(t, args), s.route(t, args))
	if !strings.Contains(cli.Declarations, `"implements":"`+iface+`"`) {
		t.Errorf("the plan carries no implements: %s", cli.Declarations)
	}
}

// TestOfferingBindingParityThroughThePlanner: an offering binding planned
// by the real binding planner (the interface's core copied from the
// registry, the binding written to producers.yaml and judged by the
// kernel) gives the same answer from the CLI, pacto_block_plan and POST
// /api/block/plan.
func TestOfferingBindingParityThroughThePlanner(t *testing.T) {
	srv := testutil.NewServer(t, registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	host := strings.TrimPrefix(srv.URL, "http://")
	t.Setenv("PACTO_INSECURE_REGISTRIES", host)
	dir := filepath.Join("..", "..", "catalog", "starter", "interfaces", "postgresql")
	raw, err := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := contract.Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	b := &contract.Bundle{Contract: c, RawYAML: raw, FS: os.DirFS(dir)}
	digest, _ := oci.BundleDigest(b)
	img, _ := oci.BundleImage(b)
	h, _ := v1.NewHash(digest)
	reg := publish.NewClient(ggcrauthn.NewMultiKeychain(), host)
	if _, err := reg.Write(t.Context(), host+"/acme/interfaces/postgresql", digestImage{img, h}); err != nil {
		t.Fatal(err)
	}
	if err := reg.Tag(t.Context(), host+"/acme/interfaces/postgresql", digest, "1.0.0"); err != nil {
		t.Fatal(err)
	}
	svc := app.NewService(oci.NewClient(ggcrauthn.NewMultiKeychain(), oci.WithInsecureRegistries(host)), nil)
	s := newBlockSurfacesAt(t, svc, svc.BlockKernel(), host+"/acme")
	iface := "oci://" + host + "/acme/interfaces/postgresql:1.0.0@" + digest
	// An adapter named by tag only: the kernel judges the drafted binding
	// and refuses it, OfferingRefNotPinned, with nothing read off the network.
	rds := "oci://" + host + "/acme/adapters/postgresql/aws-rds:1.0.0"
	// A new offering's first version names its owner.
	cli := s.cli(t, "offering/postgresql", "--registry", host+"/acme", "--owner", "platform", "--implements", iface, "--set", "adapter="+rds)
	args := map[string]any{"kind": "offering", "name": "postgresql", "registry": host + "/acme", "owner": "platform", "edit": map[string]any{"implements": iface, "adapter": rds}}
	same(t, "binding", cli, s.mcp(t, args), s.route(t, args))
	if !strings.Contains(cli.Declarations, "implements:") || !strings.Contains(cli.Declarations, iface) ||
		len(cli.Refusals) != 1 || cli.Refusals[0].Code != refusal.OfferingRefNotPinned || cli.Refusals[0].Path != "adapter" {
		t.Errorf("the binding planner did not draft the implementing offering the kernel then judges: %+v", cli)
	}
}

// TestCatalogKindParity: a catalog document hands the kernel the same
// change, to the intent digest, from pacto block plan, pacto_block_plan and
// POST /api/block/plan.
func TestCatalogKindParity(t *testing.T) {
	s := newBlockSurfaces(t)
	v := map[string]any{"name": "starter", "ref": "reg.io/acme/catalog:1.0.0", "identity": "a@x", "issuer": "https://issuer"}
	file := writeFile(t, "catalog.json", `{"name":"starter","ref":"reg.io/acme/catalog:1.0.0","identity":"a@x","issuer":"https://issuer"}`)
	cli := s.cli(t, "catalog/starter", "--registry", "reg.io/acme", "--values", file)
	args := map[string]any{"kind": "catalog", "name": "starter", "registry": "reg.io/acme", "values": v}
	same(t, "catalog", cli, s.mcp(t, args), s.route(t, args))
	if !strings.Contains(cli.Declarations, `"kind":"catalog"`) {
		t.Fatalf("%+v", cli)
	}
}
