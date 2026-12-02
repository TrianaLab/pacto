package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/viper"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/internal/authn"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// parityPlanner plans a change as the change itself: its declarations are
// the change as JSON and its intent their digest, so two surfaces answer
// the same plan only when they hand the kernel the same change.
type parityPlanner struct{}

func (parityPlanner) Plan(_ context.Context, c block.Change) (block.Plan, error) {
	data, _ := json.Marshal(c) // plain data
	sum := sha256.Sum256(data)
	return block.Plan{Declarations: data, IntentDigest: "sha256:" + hex.EncodeToString(sum[:])}, nil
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

func (parityRegistry) List(context.Context, block.ListQuery) (block.ListPage, error) {
	return block.ListPage{}, nil
}

// planAnswer is a plan as every surface answers it.
type planAnswer struct {
	Declarations string            `json:"declarations"`
	IntentDigest string            `json:"intentDigest"`
	Refusals     []refusal.Refusal `json:"refusals"`
}

// blockSurfaces are pacto block plan, a stdio pacto_block_plan and a
// local dashboard's POST /api/block/plan, each over one kernel whose
// planner of every kind is parityPlanner.
type blockSurfaces struct {
	d       deps
	session *mcpsdk.ClientSession
	http    http.Handler
}

func newBlockSurfaces(t *testing.T) *blockSurfaces {
	t.Helper()
	old := initDynamic
	t.Cleanup(func() { initDynamic = old })
	initDynamic = func() (dynamic.Interface, error) { return dynamicfake.NewSimpleDynamicClient(runtime.NewScheme()), nil }
	planners := map[block.Kind]block.Planner{}
	for _, s := range block.Kinds() {
		planners[s.Kind] = parityPlanner{}
	}
	k := block.NewKernel(block.Options{Planners: planners, Registry: parityRegistry{}})
	d := defaultDeps()
	d.blockKernel = func(*app.Service) *block.Kernel { return k }
	svc := app.NewService(nil, nil)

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
	t.Cleanup(func() { _ = session.Close() })

	v := viper.New()
	v.Set("dashboard.registry", "reg.io/acme")
	id := identityFor(t, v, "127.0.0.1", nil)
	id.state = func(context.Context) authn.State { return authn.State{Person: authn.Person{User: "ana"}} }
	declarer, err := newDashboardDeclarer(v, svc, id, nil)
	if err != nil {
		t.Fatal(err)
	}
	var o dashboard.Options
	id.options(&o)
	o.Blocks, o.BlockWrites = k, newDashboardBlocks(declarer, k)
	return &blockSurfaces{d: d, session: session, http: dashboard.NewServer(o).APIHandler()}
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

// Head and Previous read no history: no version precedes another here.
func (parityRegistry) Head(context.Context, string) (string, error) { return "", nil }

func (parityRegistry) Previous(context.Context, block.Ref) (block.Ref, error) {
	return block.Ref{}, nil
}
