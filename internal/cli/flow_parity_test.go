package cli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v5/internal/app"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// Flow parity (coherence C4): each journey runs end to end on the CLI, over
// MCP and through the dashboard API the dashboard's pages call, and answers
// the same result, or the same refusal code for the same bad input.
// testdata/flow_parity.yaml lists the seven journeys and the test that
// drives each on each surface; TestFlowParityLedger keeps that list honest.

// flowOutcome is what one surface answered: the catalog code it refused
// with, or its answer normalised for comparison.
type flowOutcome struct {
	Code   string
	Answer any
}

func (o flowOutcome) String() string {
	if o.Code != "" {
		return "refused " + o.Code
	}
	b, _ := json.Marshal(o.Answer)
	return string(b)
}

// leadingCode is the catalog code an error text starts with ("Code: ..."),
// "" when it starts with none.
var leadingCode = regexp.MustCompile(`^([A-Za-z][A-Za-z_]+): `)

// codeOfText is the catalog code text names first: a refusal document's
// code, else the code it starts with; "uncoded" when it names none, which
// no refusal may be.
func codeOfText(text string) string {
	var doc struct {
		Code    string           `json:"code"`
		Refusal *refusal.Refusal `json:"refusal"`
		Exit    struct {
			Refusal *refusal.Refusal `json:"refusal"`
		} `json:"exit"`
		Refusals []refusal.Refusal `json:"refusals"`
		Detail   string            `json:"detail"`
	}
	if json.Unmarshal([]byte(text), &doc) == nil {
		switch {
		case doc.Exit.Refusal != nil:
			return string(doc.Exit.Refusal.Code)
		case doc.Refusal != nil:
			return string(doc.Refusal.Code)
		case doc.Code != "":
			return doc.Code
		case len(doc.Refusals) > 0:
			return string(doc.Refusals[0].Code)
		case doc.Detail != "":
			text = doc.Detail
		}
	}
	if m := leadingCode.FindStringSubmatch(strings.TrimSpace(text)); m != nil {
		if c, ok := refusal.Parse(m[1]); ok {
			return string(c)
		}
	}
	return "uncoded"
}

// cliOutcome is a command's outcome: its refusal's code, or its JSON.
func cliOutcome(t *testing.T, what, out string, err error, drop ...string) flowOutcome {
	t.Helper()
	if err != nil {
		if r, ok := refusal.As(err); ok {
			return flowOutcome{Code: string(r.Code)}
		}
		if c := codeOfText(out); c != "uncoded" {
			return flowOutcome{Code: c}
		}
		return flowOutcome{Code: codeOfText(err.Error())}
	}
	return flowOutcome{Answer: flowNormalise(t, what, out, drop)}
}

// toolOutcome is a tool result's outcome: its refusal's code, or its JSON.
func toolOutcome(t *testing.T, what string, res *mcpsdk.CallToolResult, drop ...string) flowOutcome {
	t.Helper()
	text := res.Content[0].(*mcpsdk.TextContent).Text
	if res.IsError {
		if res.StructuredContent != nil {
			raw, _ := json.Marshal(res.StructuredContent)
			if c := codeOfText(string(raw)); c != "uncoded" {
				return flowOutcome{Code: c}
			}
		}
		return flowOutcome{Code: codeOfText(text)}
	}
	return flowOutcome{Answer: flowNormalise(t, what, text, drop)}
}

// routeOutcome is an HTTP answer's outcome: its refusal's code, or its JSON.
func routeOutcome(t *testing.T, what string, rec *httptest.ResponseRecorder, drop ...string) flowOutcome {
	t.Helper()
	if rec.Code >= http.StatusBadRequest {
		return flowOutcome{Code: codeOfText(rec.Body.String())}
	}
	return flowOutcome{Answer: flowNormalise(t, what, rec.Body.String(), drop)}
}

// flowNormalise is normalise without the keys drop names, each with the
// reason the caller records beside it.
func flowNormalise(t *testing.T, what, body string, drop []string) any {
	t.Helper()
	v := normalise(t, what, body)
	strip(v, drop)
	stamp(v, impactVolatile)
	return v
}

// impactVolatile are the digests of the snapshot each surface builds for
// its impact gate: like buildVolatile, stamped with each build's clock, so
// compared for being present only. The intent digest stays compared.
var impactVolatile = []string{"impactDigest", "impact", "snapshot"}

// stamp replaces every non-empty value of keys in v with "<build>".
func stamp(v any, keys []string) {
	switch v := v.(type) {
	case map[string]any:
		for _, k := range keys {
			if x, ok := v[k]; ok && x != "" {
				v[k] = "<build>"
			}
		}
		for _, e := range v {
			stamp(e, keys)
		}
	case []any:
		for _, e := range v {
			stamp(e, keys)
		}
	}
}

// sameFlow fails unless every surface answered alike, naming where the
// first two that differ part.
func sameFlow(t *testing.T, what string, cli, mcp, route flowOutcome) {
	t.Helper()
	for name, o := range map[string]flowOutcome{"mcp": mcp, "route": route} {
		if o.Code != cli.Code {
			t.Errorf("%s: the CLI %s, %s %s", what, cli, name, o)
			continue
		}
		if d := firstDifference("", cli.Answer, o.Answer); cli.Code == "" && d != "" {
			t.Errorf("%s: the CLI and %s differ at %s\ncli: %s\n%s: %s", what, name, d, cli, name, o)
		}
	}
	if cli.Code == "uncoded" {
		t.Errorf("%s: refused with no catalog code on every surface", what)
	}
}

// deliveryFlow is one delivery request as a person or an agent makes it.
type deliveryFlow struct {
	name string
	req  delivery.Request
	// refused is the code the request must be refused with, "" for a plan.
	refused refusal.Code
}

// shortType is a type id as the CLI's --type takes it.
func shortType(id string) string { return strings.TrimPrefix(id, "delivery.pacto.trianalab.io/") }

// deliveryCLIArgs are r as pacto delivery plan's flags.
func deliveryCLIArgs(r delivery.Request) []string {
	args := []string{"plan", "-n", r.Namespace, "--stage", r.Stage, "--type", shortType(r.Type)}
	for flag, v := range map[string]string{"to": r.To, "from": r.From, "undoes": r.Undoes, "reason": r.Reason,
		"on-behalf-of": r.OnBehalfOf, "correlation-id": r.CorrelationID, "idempotency-key": r.IdempotencyKey} {
		if v != "" {
			args = append(args, "--"+flag, v)
		}
	}
	if p := r.Params; p != nil {
		for flag, v := range map[string]string{"expires-at": p.ExpiresAt, "claim": p.Claim, "key": p.Key, "role": p.Role} {
			if v != "" {
				args = append(args, "--"+flag, v)
			}
		}
		if p.Replicas != nil {
			args = append(args, "--replicas", strconv.Itoa(int(*p.Replicas)))
		}
		if p.Minutes != 0 {
			args = append(args, "--minutes", strconv.Itoa(int(p.Minutes)))
		}
	}
	return args
}

// deliveryToolArgs are r as pacto_delivery_operation_plan's arguments.
func deliveryToolArgs(r delivery.Request) map[string]any {
	args := map[string]any{"namespace": r.Namespace, "stage": r.Stage, "type": r.Type}
	for k, v := range map[string]string{"to": r.To, "from": r.From, "undoes": r.Undoes, "reason": r.Reason,
		"on_behalf_of": r.OnBehalfOf, "correlation_id": r.CorrelationID, "idempotency_key": r.IdempotencyKey} {
		if v != "" {
			args[k] = v
		}
	}
	if p := r.Params; p != nil {
		for k, v := range map[string]string{"expires_at": p.ExpiresAt, "claim": p.Claim, "key": p.Key, "role": p.Role} {
			if v != "" {
				args[k] = v
			}
		}
		if p.Replicas != nil {
			args["replicas"] = *p.Replicas
		}
		if p.Minutes != 0 {
			args["minutes"] = p.Minutes
		}
	}
	return args
}

// planDrop are the keys of a plan answer that name a surface's own next
// step; testdata/flow_parity.yaml records why they differ on purpose.
var planDrop = []string{"next", "cli", "mcp", "command", "tool"}

// planOnSurfaces plans r through pacto delivery plan,
// pacto_delivery_operation_plan and POST /api/delivery/plan over one
// cluster.
func planOnSurfaces(t *testing.T, d deps, r delivery.Request) (cli, mcp, route flowOutcome) {
	t.Helper()
	out, err := runDelivery(t, d, "json", deliveryCLIArgs(r)...)
	cli = cliOutcome(t, "cli", out, err, planDrop...)
	res, cerr := mcpReadServer(t, d, nil).CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_delivery_operation_plan", Arguments: deliveryToolArgs(r)})
	expect(t, cerr == nil, "mcp: %v", cerr)
	mcp = toolOutcome(t, "mcp", res, planDrop...)
	id := baseDashboardIdentity(&rest.Config{Host: "https://k"}, d, nil, delivery.PolicyNamespace)
	api := newDashDelivery(id, actFor(t, d), "")
	h := dashboard.NewServer(dashboard.Options{Delivery: func(*http.Request) (dashboard.DeliveryAPI, error) { return api, nil }}).APIHandler()
	body, _ := json.Marshal(r)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/delivery/plan", bytes.NewReader(body)))
	return cli, mcp, routeOutcome(t, "route", rec, planDrop...)
}

func int32p(n int32) *int32 { return &n }

// deliveryFlows are the promote, day-2 and break-glass journeys: every
// operation type a caller raises, as a plan the Stage answers, and the bad
// inputs each refuses with the code it names.
func deliveryFlows() []deliveryFlow {
	stage := func(typ string) delivery.Request {
		return delivery.Request{Namespace: "prod", Stage: "payments-prod", Type: typ, Reason: "flow parity"}
	}
	with := func(r delivery.Request, f func(*delivery.Request)) delivery.Request { f(&r); return r }
	day2 := func(typ string, p delivery.Params) delivery.Request {
		return with(stage(typ), func(r *delivery.Request) { r.Params = &p })
	}
	expires := time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)
	return []deliveryFlow{
		{"promote", with(stage(delivery.TypePromote), func(r *delivery.Request) { r.To = cliB }), ""},
		{"promote by version", with(stage(delivery.TypePromote), func(r *delivery.Request) { r.To = "1.0.0" }), ""},
		{"promote to nothing published", with(stage(delivery.TypePromote), func(r *delivery.Request) { r.To = "9.9.9" }), refusal.NotPublished},
		{"promote to nothing", stage(delivery.TypePromote), refusal.ParameterRequired},
		{"rollback", with(stage(delivery.TypeRollback), func(r *delivery.Request) { r.To = cliA; r.From = cliA; r.Undoes = "held" }), ""},
		{"rollback from another pointer", with(stage(delivery.TypeRollback), func(r *delivery.Request) { r.To = cliA; r.Undoes = "held" }), refusal.PointerMoved},
		{"freeze", stage(delivery.TypeFreeze), ""},
		{"unfreeze", stage(delivery.TypeUnfreeze), ""},
		{"autonomy", with(stage(delivery.TypeAutonomy), func(r *delivery.Request) { r.To = "advise" }), ""},
		{"autonomy to no level", with(stage(delivery.TypeAutonomy), func(r *delivery.Request) { r.To = "reckless" }), ""},
		{"restart", stage(delivery.TypeRestart), ""},
		{"restart with replicas", day2(delivery.TypeRestart, delivery.Params{Replicas: int32p(2)}), refusal.ParameterNotDeclared},
		{"scale-override", day2(delivery.TypeScaleOverride, delivery.Params{Replicas: int32p(3), ExpiresAt: expires}), ""},
		{"scale-override out of range", day2(delivery.TypeScaleOverride, delivery.Params{Replicas: int32p(5000), ExpiresAt: expires}), refusal.ParameterOutOfRange},
		{"scale-override for good", day2(delivery.TypeScaleOverride, delivery.Params{Replicas: int32p(3), ExpiresAt: "2099-01-01T00:00:00Z"}), refusal.ParameterOutOfRange},
		{"rotate-secret", day2(delivery.TypeRotateSecret, delivery.Params{Claim: "payments-secrets", Key: "api-key"}), ""},
		{"rotate-secret every key of a claim", day2(delivery.TypeRotateSecret, delivery.Params{Claim: "payments-secrets"}), ""},
		{"pause", stage(delivery.TypePause), ""},
		{"resume", stage(delivery.TypeResume), ""},
		{"break-glass while off", day2(delivery.TypeBreakGlass, delivery.Params{Role: "view", Minutes: 15}), refusal.NotPermitted},
		{"unknown type", stage("delivery.pacto.trianalab.io/teleport"), refusal.UnknownType},
	}
}

// breakGlassFlows run where the installation publishes a break-glass
// window of 60 minutes.
func breakGlassFlows() []deliveryFlow {
	bg := func(name string, p delivery.Params, want refusal.Code) deliveryFlow {
		return deliveryFlow{name, delivery.Request{Namespace: "prod", Stage: "payments-prod", Type: delivery.TypeBreakGlass, Reason: "incident 42", Params: &p}, want}
	}
	return []deliveryFlow{
		bg("break-glass", delivery.Params{Role: "view", Minutes: 15}, ""),
		bg("break-glass to an unknown role", delivery.Params{Role: "cluster-admin", Minutes: 15}, refusal.ParameterOutOfRange),
		bg("break-glass past the window", delivery.Params{Role: "edit", Minutes: 600}, refusal.ParameterOutOfRange),
		bg("break-glass with no minutes", delivery.Params{Role: "edit"}, refusal.ParameterRequired),
	}
}

// breakGlassDeps are readDeps whose installation publishes a break-glass
// window.
func breakGlassDeps(t *testing.T) deps {
	t.Helper()
	return readDeps(func(f *dynamicfake.FakeDynamicClient) {
		cm := u("v1", "ConfigMap", delivery.PolicyConfigMap, map[string]any{"data": map[string]any{
			delivery.PolicyKey: `{"agentGroups":["pacto:agents"],"breakGlassGroups":["pacto:break-glass"],"breakGlassMinutes":60}`}})
		cm.SetNamespace(delivery.PolicyNamespace)
		_, err := f.Resource(schema.GroupVersionResource{Version: "v1", Resource: "configmaps"}).Namespace(delivery.PolicyNamespace).
			Create(t.Context(), cm, metav1.CreateOptions{})
		expect(t, err == nil, "policy: %v", err)
	})
}

// codeOf is the code an outcome refused with, else the code its plan's
// first conflict names; "" for a plan with none.
func codeOf(o flowOutcome) string {
	if o.Code != "" {
		return o.Code
	}
	m, _ := o.Answer.(map[string]any)
	if c, _ := m["conflicts"].([]any); len(c) > 0 {
		return codeOfText(fmt.Sprint(c[0]))
	}
	return ""
}

// TestFlowParityDelivery (C4): the promote, day-2 and break-glass journeys
// plan the same on pacto delivery plan, pacto_delivery_operation_plan and
// POST /api/delivery/plan, and a bad input is refused with one code.
func TestFlowParityDelivery(t *testing.T) {
	run := func(flows []deliveryFlow, d func(*testing.T) deps) {
		for _, f := range flows {
			t.Run(f.name, func(t *testing.T) {
				cli, mcp, route := planOnSurfaces(t, d(t), f.req)
				sameFlow(t, f.name, cli, mcp, route)
				if got := codeOf(cli); f.refused != "" && got != string(f.refused) {
					t.Errorf("%s: answered %s, want %s", f.name, cli, f.refused)
				}
			})
		}
	}
	run(deliveryFlows(), func(*testing.T) deps { return readDeps(nil) })
	run(breakGlassFlows(), breakGlassDeps)
}

// conformanceRow is one mistake of pkg/block/testdata/conformance.yaml.
type conformanceRow struct {
	Name, Fixture, Input, Form, MCP string
}

const flowConformanceDir = "../../pkg/block/testdata"

func conformanceRows(t *testing.T) []conformanceRow {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(flowConformanceDir, "conformance.yaml"))
	expect(t, err == nil, "read: %v", err)
	var doc struct{ Rows []conformanceRow }
	expect(t, contract.DecodeYAML(raw, &doc) == nil, "parse conformance.yaml")
	return doc.Rows
}

// flowRegistry resolves every ref to its one block.
type flowRegistry struct{ b block.Block }

func (r flowRegistry) Resolve(context.Context, block.Ref) (block.Block, error) { return r.b, nil }
func (flowRegistry) List(context.Context, block.ListQuery) (block.ListPage, error) {
	return block.ListPage{}, nil
}
func (flowRegistry) Head(context.Context, string) (string, error)               { return "", nil }
func (flowRegistry) Previous(_ context.Context, r block.Ref) (block.Ref, error) { return r, nil }

const flowOfferingRef = "oci://reg.example/offerings/postgresql:16.1.0@sha256:pg"

// conformanceOffering is the offering a row's consumer fills: the row's own
// schema when its mistake is in it, else the pg fixture, narrowed by the
// row's overlay, as internal/mcp TestConformanceMCP resolves it.
func conformanceOffering(t *testing.T, fixture string) block.Block {
	t.Helper()
	dir := filepath.Join(flowConformanceDir, "conformance", fixture)
	path := filepath.Join(dir, "schema.json")
	if _, err := os.Stat(path); fixture == "" || err != nil {
		path = filepath.Join(flowConformanceDir, "conformance", "pg", "schema.json")
	}
	raw, err := os.ReadFile(path)
	expect(t, err == nil, "read %s: %v", path, err)
	b := block.Block{Ref: block.ParseRef(flowOfferingRef), Kind: block.KindOffering, Name: "postgresql"}
	expect(t, json.Unmarshal(raw, &b.Params) == nil, "schema %s", path)
	if raw, err := os.ReadFile(filepath.Join(dir, "overlay.json")); fixture != "" && err == nil {
		expect(t, json.Unmarshal(raw, &b.Overlay) == nil, "overlay %s", fixture)
	}
	return b
}

// conformanceValues are the values a row's fixture sets inline and, when it
// has one, in its production file; ok is false for a row whose fixture is
// no consumer (its mistake is read by check, admission or the observer).
func conformanceValues(t *testing.T, fixture string) (values, production map[string]any, ok bool) {
	t.Helper()
	if fixture == "" {
		return map[string]any{"region": "eu"}, nil, true
	}
	dir := filepath.Join(flowConformanceDir, "conformance", fixture)
	raw, err := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
	if err != nil {
		return nil, nil, false
	}
	var c struct {
		Configurations []struct {
			Values map[string]any `yaml:"values"`
		} `yaml:"configurations"`
	}
	if contract.DecodeYAML(raw, &c) != nil || len(c.Configurations) == 0 {
		return nil, nil, false
	}
	if raw, err = os.ReadFile(filepath.Join(dir, "environments", "production.yaml")); err == nil {
		var env struct {
			Database map[string]any `yaml:"database"`
		}
		expect(t, contract.DecodeYAML(raw, &env) == nil, "production values of %s", fixture)
		production = env.Database
	}
	return c.Configurations[0].Values, production, true
}

// refusalCodes are the codes and paths of a block plan's refusals, sorted.
func refusalCodes(a planAnswer) []string {
	var out []string
	for _, r := range a.Refusals {
		out = append(out, string(r.Code)+" at "+r.Path)
	}
	slices.Sort(out)
	return out
}

// conformanceFacts and conformanceRefs are the installation facts and the
// offering refs of the rows whose mistake is in them, not in the values.
var (
	flowConformanceFacts = map[string]block.Facts{
		"offering not accepted":       {Consumable: []string{"redis"}, Read: true},
		"offering acceptance unknown": {Consumable: []string{"redis"}},
	}
	flowConformanceRefs = map[string]string{
		"offering reference not pinned": "oci://reg.example/offerings/postgresql:16.1.0",
	}
)

// refusingPlanner is a kind's planner that refuses every change with r, as
// the golden-path, producer, settings, source and member planners answer
// the rows a consumer's values do not make.
type refusingPlanner struct{ r refusal.Refusal }

func (p refusingPlanner) Plan(context.Context, block.Change) (block.Plan, error) {
	r := p.r
	return block.Plan{}, &r
}

func (refusingPlanner) Publish(context.Context, block.Plan, block.Approval) (block.Ref, error) {
	return block.Ref{}, nil
}

// blockOutcomes plans one change on the three surfaces of s and answers
// each one's outcome.
func blockOutcomes(t *testing.T, s *blockSurfaces, cliArgs []string, args map[string]any) (cli, mcp, route flowOutcome) {
	t.Helper()
	out, _, err := runRoot(t, s.d, nil, append(append([]string{"block", "plan"}, cliArgs...), "-o", "json")...)
	cli = cliOutcome(t, "cli", out, err)
	if c := codeOfText(out); cli.Code == "" && c != "uncoded" {
		cli = flowOutcome{Code: c}
	}
	res, cerr := s.session.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_block_plan", Arguments: args})
	expect(t, cerr == nil, "mcp: %v", cerr)
	mcp = toolOutcome(t, "mcp", res)
	body, _ := json.Marshal(args)
	r := httptest.NewRequest(http.MethodPost, "/api/block/plan", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.http.ServeHTTP(rec, r)
	route = routeOutcome(t, "route", rec)
	if c := codeOfText(rec.Body.String()); route.Code == "" && c != "uncoded" {
		route = flowOutcome{Code: c}
	}
	return cli, mcp, route
}

// TestFlowParityBlockPlan (C4): the create-offering, golden-path and claim
// journeys plan a consumer's values through pacto block plan,
// pacto_block_plan and POST /api/block/plan (the dashboard's form). Every
// row of the conformance table that a consumer's values make answers the
// same refusals at the same fields on all three, and the code the table
// gives the dashboard form is the one the MCP column gives.
func TestFlowParityBlockPlan(t *testing.T) {
	coded := 0
	for _, row := range conformanceRows(t) {
		if row.MCP == "n/a" {
			continue // no tool sees the mistake (admission or the observer alone)
		}
		coded++
		t.Run(row.Name, func(t *testing.T) { planConformanceRow(t, row) })
	}
	expect(t, coded > 0, "no conformance row has an MCP code")
}

// planConformanceRow plans row's consumer values on the three surfaces, and
// when they do not make its mistake, has the kind's planner answer it.
func planConformanceRow(t *testing.T, row conformanceRow) {
	t.Helper()
	if row.Form != "n/a" && !strings.HasPrefix(row.Form, "pending: ") && row.Form != row.MCP {
		t.Errorf("the table gives the form %s and MCP %s for one mistake", row.Form, row.MCP)
	}
	values, production, ok := conformanceValues(t, row.Fixture)
	if !ok {
		// The fixture is no consumer: the planner fallback below makes the mistake.
		values, production = map[string]any{"region": "eu"}, nil
	}
	facts := flowConformanceFacts[row.Name]
	o := block.Options{Registry: flowRegistry{conformanceOffering(t, row.Fixture)}, Facts: func(context.Context) block.Facts { return facts }}
	s := newBlockSurfacesOver(t, o)
	ref := cmp.Or(flowConformanceRefs[row.Name], flowOfferingRef)
	raw, _ := json.Marshal(values)
	cliArgs := []string{"service/orders", "--registry", "reg.io/acme", "--block", ref, "--values-json", string(raw)}
	args := map[string]any{"kind": "service", "name": "orders", "registry": "reg.io/acme", "block": ref, "values": values}
	if production != nil {
		body, _ := yaml.Marshal(production)
		cliArgs = append(cliArgs, "--environment-values", "production="+writeFile(t, "production.yaml", string(body)))
		args["environments"] = map[string]any{"production": production}
	}
	cli, mcp, route := s.cli(t, cliArgs...), s.mcp(t, args), s.route(t, args)
	c, m, r := refusalCodes(cli), refusalCodes(mcp), refusalCodes(route)
	if !slices.Equal(c, m) || !slices.Equal(c, r) {
		t.Errorf("refusals differ:\n cli   %v\n mcp   %v\n route %v", c, m, r)
	}
	if cli.IntentDigest != mcp.IntentDigest || cli.IntentDigest != route.IntentDigest {
		t.Errorf("intent digests differ: %s %s %s", cli.IntentDigest, mcp.IntentDigest, route.IntentDigest)
	}
	for _, x := range cli.Refusals {
		if string(x.Code) != row.MCP {
			t.Errorf("answered %s, the table says %s", x.Code, row.MCP)
		}
	}
	if len(cli.Refusals) > 0 {
		return
	}
	// A consumer's values do not make this mistake: the kind's own planner
	// answers it. Each surface reaches the planner through one kernel and
	// must render its refusal alike.
	code, ok := refusal.Parse(row.MCP)
	expect(t, ok, "%s is no catalog code", row.MCP)
	o.Planners = map[block.Kind]block.Planner{block.KindService: refusingPlanner{*refusal.New(code, "values", row.Input)}}
	c2, m2, r2 := blockOutcomes(t, newBlockSurfacesOver(t, o), cliArgs, args)
	sameFlow(t, row.Name, c2, m2, r2)
	expect(t, c2.Code == row.MCP, "the planner's %s reached the CLI as %s", row.MCP, c2)
}

// federatedQuery is a fleet that reads two child installations: eu answers
// two services, us refused the read as a cycle.
func federatedQuery(t *testing.T) *fleet.Query {
	t.Helper()
	answer := &fleet.FederationAnswer{Installation: "key-eu", Completeness: fleet.CompletenessComplete, Total: 2,
		Services: []fleet.FederatedService{{Name: "orders"}, {Domain: "pay", Name: "api", Status: "Compliant"}}}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{Now: func() time.Time { return time.Unix(0, 0) }},
		fleet.NewMemorySource("pacto-installation:eu", fleet.SourceKindInstallation, &fleet.Collection{Installation: answer}),
		fleet.NewMemorySource("pacto-installation:us", fleet.SourceKindInstallation, &fleet.Collection{State: &fleet.SourceState{Status: fleet.SourceUnavailable,
			Error: &fleet.SourceError{Code: string(refusal.FederationCycle), Message: "installation us answered 409 FederationCycle"}}}))
	expect(t, err == nil, "snapshot: %v", err)
	return fleet.NewQuery(snap)
}

// fleetFlow is one read of the federation journey on every surface.
type fleetFlow struct {
	name  string
	cli   []string
	tool  string
	args  map[string]any
	route string
	code  refusal.Code
}

// pageDrop are the paging keys only the CLI's JSON page and the route's
// cursor carry; each surface pages with its own (flags, cursor, query).
var pageDrop = []string{"nextCursor", "nextOffset", "hasMore", "more", "offset", "limit"}

// TestFlowParityFederation (C4): a child installation reads the same on
// pacto fleet search --installation, pacto_fleet_search and GET
// /api/fleet/installations, an unread child answers its own code on every
// surface, and an installation this one does not read is ArgumentInvalid.
func TestFlowParityFederation(t *testing.T) {
	q := federatedQuery(t)
	orig := buildQuery
	t.Cleanup(func() { buildQuery = orig })
	buildQuery = func(*cobra.Command, *app.Service) (*fleet.Query, error) { return q, nil }
	server, err := pactomcp.New("v", pactomcp.Authoring{}, pactomcp.Modes{Fleet: &pactomcp.FleetMode{Src: func(context.Context) (*fleet.Query, error) { return q, nil }}})
	expect(t, err == nil, "mcp: %v", err)
	session := sessionOn(t, server)
	h := dashboard.NewServer(dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }}).APIHandler()
	for _, f := range []fleetFlow{
		{"child installation", []string{"fleet", "search", "--installation", "eu"}, "pacto_fleet_search", map[string]any{"installation": "eu"}, "/api/fleet/installations?installation=eu", ""},
		{"child service", []string{"fleet", "get", "pay/api", "--installation", "eu"}, "pacto_fleet_get", map[string]any{"service": "pay/api", "installation": "eu"}, "/api/fleet/installations?installation=eu&service=pay/api", ""},
		{"unread child", []string{"fleet", "search", "--installation", "us"}, "pacto_fleet_search", map[string]any{"installation": "us"}, "/api/fleet/installations?installation=us", ""},
		{"unknown child", []string{"fleet", "search", "--installation", "nope"}, "pacto_fleet_search", map[string]any{"installation": "nope"}, "/api/fleet/installations?installation=nope", refusal.ArgumentInvalid},
		{"absent child service", []string{"fleet", "get", "nope", "--installation", "eu"}, "pacto_fleet_get", map[string]any{"service": "nope", "installation": "eu"}, "/api/fleet/installations?installation=eu&service=nope", refusal.NotFound},
	} {
		t.Run(f.name, func(t *testing.T) {
			out, _, err := runRoot(t, defaultDeps(), nil, append(f.cli, "--output-format", "json")...)
			cli := cliOutcome(t, "cli", out, err, pageDrop...)
			res, cerr := session.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: f.tool, Arguments: full(f.args)})
			expect(t, cerr == nil, "mcp: %v", cerr)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, f.route, nil))
			sameFlow(t, f.name, cli, toolOutcome(t, "mcp", res, pageDrop...), routeOutcome(t, "route", rec, pageDrop...))
			expect(t, cli.Code == string(f.code), "%s: answered %s, want %q", f.name, cli, f.code)
		})
	}
}

// TestFlowParityGoldenPathInit (C4): creating a service from a golden path
// with a value its offering refuses is ParameterOutOfRange on pacto init
// --from and on the dashboard's create page (POST /api/fleet/services), and
// the same create within range plans on both. Over pacto_block_plan an
// agent creates from a golden path no template key verifies only through
// a person: the plan holds with BlockSignatureUnverified, a person code,
// whatever the values.
func TestFlowParityGoldenPathInit(t *testing.T) {
	h := newCreateHost(t, true, true)
	pin := h.path.Ref
	registry := h.w.host + "/acme"
	s := newBlockSurfacesAt(t, h.d.svc, defaultDeps().blockKernel(h.d.svc), registry)
	for _, tc := range []struct {
		name    string
		storage int
		want    refusal.Code
	}{{"within range", 40, ""}, {"out of range", 900, refusal.ParameterOutOfRange}} {
		t.Run(tc.name, func(t *testing.T) {
			root := newRootCommand(h.d.svc, VersionInfo{Version: "test"}, s.d)
			var out bytes.Buffer
			root.SetOut(&out)
			root.SetErr(&bytes.Buffer{})
			err := Execute(t.Context(), root, []string{"init", filepath.Join(t.TempDir(), "invoices"), "--from", pin, "--owner", "billing",
				"--registry", registry, "--set", fmt.Sprintf("configurations[0].values.storageGB=%d", tc.storage), "--output-format", "json"})
			cli := codeOf(cliOutcome(t, "cli", out.String(), err))
			in := createIn
			in.Offerings = []dashboard.CreateServiceOffering{{Offering: "postgresql", Values: map[string]any{"storageGB": tc.storage}}}
			dash := ""
			if ans := h.plan(t, in); ans.Refusal != nil {
				dash = string(ans.Refusal.Code)
			}
			if cli != string(tc.want) || dash != cli {
				t.Errorf("cli %q, dashboard %q, want %q\ncli: %s %v", cli, dash, tc.want, out.String(), err)
			}
			res, cerr := s.session.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_block_plan", Arguments: map[string]any{
				"kind": "golden-path", "name": "invoices", "owner": "billing", "registry": registry,
				"start": map[string]any{"golden_path": strings.TrimPrefix(pin, "oci://")}, "values": map[string]any{"postgresql": map[string]any{"storageGB": tc.storage}}}})
			expect(t, cerr == nil, "mcp: %v", cerr)
			mcp := toolOutcome(t, "mcp", res).Code
			e, _ := refusal.Lookup(refusal.Code(mcp))
			expect(t, mcp == string(refusal.BlockSignatureUnverified) && e.Person, "an agent created from an unverified golden path: %s", mcp)
		})
	}
}

// TestFlowParityAuditHistory (C4): the audit trail a person exports reads
// the same on pacto delivery history, pacto_delivery_history and GET
// /api/delivery/history, and a time window that is no time is one code.
func TestFlowParityAuditHistory(t *testing.T) {
	for _, tc := range []struct {
		name  string
		since string
		code  refusal.Code
	}{{"one Stage", "", ""}, {"since a duration", "2h", ""}, {"since no time", "yesterday-ish", refusal.ArgumentInvalid}} {
		t.Run(tc.name, func(t *testing.T) {
			d := readDeps(nil)
			args := []string{"history", "-n", "prod", "--stage", "payments-prod"}
			tool := map[string]any{"namespace": "prod", "stage": "payments-prod"}
			route := "/api/delivery/history?namespace=prod&stage=payments-prod"
			if tc.since != "" {
				args, tool["since"], route = append(args, "--since", tc.since), tc.since, route+"&since="+tc.since
			}
			out, err := runDelivery(t, d, "json", args...)
			// A timeline bucket's start and end are cut from each read's own
			// clock, to the second, so two reads may straddle one.
			drop := append([]string{"revisions", "start", "end"}, buildVolatile...)
			cli := cliOutcome(t, "cli", out, err, drop...)
			res, cerr := mcpReadServer(t, d, nil).CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_delivery_history", Arguments: tool})
			expect(t, cerr == nil, "mcp: %v", cerr)
			id := baseDashboardIdentity(&rest.Config{Host: "https://k"}, d, nil, delivery.PolicyNamespace)
			api := newDashDelivery(id, actFor(t, d), "")
			h := dashboard.NewServer(dashboard.Options{Delivery: func(*http.Request) (dashboard.DeliveryAPI, error) { return api, nil }}).APIHandler()
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, route, nil))
			sameFlow(t, tc.name, cli, toolOutcome(t, "mcp", res, drop...), oneHistory(routeOutcome(t, "route", rec, drop...)))
			expect(t, cli.Code == string(tc.code), "%s: answered %s, want %q", tc.name, cli, tc.code)
		})
	}
}

// oneHistory is the dashboard's history answer as the CLI and MCP answer one
// Stage: the route lists histories (its page shows many Stages), each with
// its namespace and its own page of entries. Revisions differ on purpose:
// the CLI and MCP derive each digest's revision key from its contract, the
// dashboard links only the revisions its fleet holds; the test drops them.
func oneHistory(o flowOutcome) flowOutcome {
	m, _ := o.Answer.(map[string]any)
	hs, _ := m["histories"].([]any)
	if len(hs) != 1 {
		return o
	}
	h := hs[0].(map[string]any)
	delete(h, "entriesPage")
	delete(h, "namespace")
	return flowOutcome{Answer: h}
}

// flowJourney is one journey of testdata/flow_parity.yaml.
type flowJourney struct {
	What    string            `yaml:"what"`
	Tests   []string          `yaml:"tests"`
	Browser inventoryCell     `yaml:"browser"`
	Differs map[string]string `yaml:"differs"`
}

// flowJourneys are the seven journeys the coherence plan names.
var flowJourneys = []string{"create-offering", "golden-path", "promote", "day-2-operation", "break-glass", "federation", "audit-export"}

func flowLedger(t *testing.T) map[string]flowJourney {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "flow_parity.yaml"))
	expect(t, err == nil, "read: %v", err)
	var doc struct {
		Journeys map[string]flowJourney `yaml:"journeys"`
	}
	expect(t, yaml.Unmarshal(raw, &doc) == nil, "parse flow_parity.yaml")
	return doc.Journeys
}

// TestFlowParityLedger: every journey of the plan has its row, every test a
// row names is a test of this package, every browser cell names spec files
// or a story still merging, and every difference says why.
func TestFlowParityLedger(t *testing.T) {
	ledger := flowLedger(t)
	expect(t, slices.Equal(slices.Sorted(maps.Keys(ledger)), slices.Sorted(slices.Values(flowJourneys))), "journeys %v, the plan names %v", slices.Sorted(maps.Keys(ledger)), flowJourneys)
	files, _ := filepath.Glob("*_test.go")
	var src strings.Builder
	for _, f := range files {
		raw, _ := os.ReadFile(f)
		src.Write(raw)
	}
	mk, err := os.ReadFile(filepath.Join("..", "..", "ci.mk"))
	expect(t, err == nil, "read ci.mk: %v", err)
	m := regexp.MustCompile(`(?m)^FLOW_PARITY_TESTS := (.+)$`).FindSubmatch(mk)
	expect(t, m != nil, "ci.mk sets no FLOW_PARITY_TESTS")
	run := regexp.MustCompile(strings.ReplaceAll(string(m[1]), "$$", "$"))
	for id, j := range ledger {
		expect(t, strings.TrimSpace(j.What) != "" && len(j.Tests) > 0, "%s: no what or no test", id)
		for _, name := range j.Tests {
			expect(t, strings.HasPrefix(name, "Test") && strings.Contains(src.String(), "\nfunc "+name+"(t *testing.T) {"), "%s: %s is no test of internal/cli", id, name)
			expect(t, run.MatchString(name), "%s: make flow-parity does not run %s", id, name)
		}
		if p := noteProblem(j.Browser.Note); len(j.Browser.Names) == 0 && p != "" {
			t.Errorf("%s browser: %s", id, p)
		}
		for _, spec := range j.Browser.Names {
			_, err := os.Stat(filepath.Join("..", "..", "pkg", "dashboard", "frontend", spec))
			expect(t, err == nil, "%s browser: no spec %s", id, spec)
		}
		for k, why := range j.Differs {
			expect(t, strings.TrimSpace(why) != "", "%s differs %s: no reason", id, k)
		}
	}
}

// TestFlowParityNothingPending: the release's final gate runs every journey
// on the dashboard too.
func TestFlowParityNothingPending(t *testing.T) {
	var owed []string
	for id, j := range flowLedger(t) {
		if strings.HasPrefix(j.Browser.Note, "pending: ") {
			owed = append(owed, id+" browser ("+strings.TrimPrefix(j.Browser.Note, "pending: ")+")")
		}
	}
	slices.Sort(owed)
	if os.Getenv("PACTO_WAVE_FINAL") != "1" {
		t.Skip("pending until the release's final gate: " + strings.Join(owed, ", "))
	}
	for _, o := range owed {
		t.Error(o)
	}
}

// TestRecommendSameAnswerOnCLIMCPAndAPI (C.1 door): "I have nothing yet"
// answers the same on pacto bootstrap, on pacto_capabilities of a server
// that reaches no installation and on GET /api/door, all from door.Answers.
// pacto_capabilities takes no input, so it answers the default (every
// Where, a 0 USD budget) and the other rows compare the CLI and the route.
func TestRecommendSameAnswerOnCLIMCPAndAPI(t *testing.T) {
	d := defaultDeps()
	d.bootstrapRecipe = func(*app.Service, context.Context, string) (block.Block, error) { return pactoK3s(t), nil }
	svc := app.NewService(nil, nil)
	api := dashboard.NewServer(dashboard.Options{Recipes: doorRecipes(svc, d)}).APIHandler()
	cmd := newMCPCommand(svc, "v", d)
	cmd.SetContext(context.Background())
	cmd.SetErr(io.Discard)
	server, err := buildMCPServer(cmd, svc, "v", nil, d)
	expect(t, err == nil, "server: %v", err)
	res, err := sessionOn(t, server).CallTool(t.Context(), &mcpsdk.CallToolParams{Name: "pacto_capabilities"})
	expect(t, err == nil && !res.IsError, "mcp: %v", err)
	var caps struct {
		Door json.RawMessage `json:"door"`
	}
	expect(t, json.Unmarshal([]byte(res.Content[0].(*mcpsdk.TextContent).Text), &caps) == nil && len(caps.Door) > 0, "pacto_capabilities has no door")
	for _, tc := range []struct {
		name, where, budget string
		code                refusal.Code
	}{{"default", "", "", ""}, {"free cloud under 20 USD", "free-cloud", "20", ""}, {"nowhere", "moon", "", refusal.ArgumentInvalid}} {
		args, query := []string{"bootstrap", "-o", "json"}, "/api/door?where="+tc.where+"&budget="+tc.budget
		if tc.where != "" {
			args = append(args, "--where", tc.where)
		}
		if tc.budget != "" {
			args = append(args, "--budget", tc.budget)
		}
		root := newRootCommand(svc, VersionInfo{Version: "test"}, d)
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetErr(&bytes.Buffer{})
		err := Execute(t.Context(), root, args)
		cli := cliOutcome(t, "cli", out.String(), err)
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, query, nil))
		mcp := cli
		if tc.name == "default" {
			mcp = flowOutcome{Answer: flowNormalise(t, "mcp", string(caps.Door), nil)}
		}
		sameFlow(t, tc.name, cli, mcp, routeOutcome(t, "route", rec))
		expect(t, cli.Code == string(tc.code), "%s: answered %s, want %q", tc.name, cli, tc.code)
	}
}
