package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v4/internal/app"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// wavedDeps are read deps whose payments-prod Stage opts into gates.waves
// with two waves, beside payments-canary, the first wave, whose status
// verified the given digests.
func wavedDeps(t *testing.T, verified ...any) deps {
	t.Helper()
	return readDeps(func(f *dynamicfake.FakeDynamicClient) {
		stages := f.Resource(schema.GroupVersionResource{Group: "delivery.pacto.trianalab.io", Version: "v1", Resource: "stages"}).Namespace("prod")
		s, err := stages.Get(context.Background(), "payments-prod", metav1.GetOptions{})
		expect(t, err == nil, "stage: %v", err)
		_ = unstructured.SetNestedField(s.Object, map[string]any{"waves": int64(2)}, "spec", "gates", "waves")
		_, err = stages.Update(context.Background(), s, metav1.UpdateOptions{})
		expect(t, err == nil, "stage: %v", err)
		canary := s.DeepCopy()
		canary.SetName("payments-canary")
		canary.SetResourceVersion("")
		_ = unstructured.SetNestedField(canary.Object, map[string]any{"verified": verified}, "status")
		_, err = stages.Create(context.Background(), canary, metav1.CreateOptions{})
		expect(t, err == nil, "canary: %v", err)
	})
}

// wavesAnswers plans the promote to cliB through pacto delivery plan,
// pacto_delivery_operation_plan and POST /api/delivery/plan; with the hub's
// detection file detected each reads the members' Stages as it is served.
func wavesAnswers(t *testing.T, d deps, detected string) (cli, mcp, route delivery.PlanAnswer) {
	t.Helper()
	args, flags := []string{"plan", "-n", "prod", "--stage", "payments-prod", "--to", cliB}, map[string]string(nil)
	act := actFor(t, d)
	if detected != "" {
		args, flags = append(args, "--detected", detected), map[string]string{"detected": detected}
		d.dynamicFor = func(*rest.Config) (dynamic.Interface, error) { return d.newDynamic() }
		act.PeerStages = app.NewService(nil, nil).PlanPeerStages(dashboardJoins(d, &rest.Config{}, detected, delivery.PolicyNamespace))
	}
	out, err := runDelivery(t, d, "json", args...)
	expect(t, err == nil, "cli: %v\n%s", err, out)
	text, isErr := callText(t, mcpReadServer(t, d, flags), "pacto_delivery_operation_plan",
		map[string]any{"namespace": "prod", "stage": "payments-prod", "to": cliB})
	expect(t, !isErr, "mcp: %s", text)
	id := baseDashboardIdentity(&rest.Config{Host: "https://k"}, d, nil, delivery.PolicyNamespace)
	h := dashboard.NewServer(dashboard.Options{Delivery: func(*http.Request) (dashboard.DeliveryAPI, error) {
		return newDashDelivery(id, act, ""), nil
	}}).APIHandler()
	body, _ := json.Marshal(delivery.Request{Namespace: "prod", Stage: "payments-prod", To: cliB})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/delivery/plan", bytes.NewReader(body)))
	expect(t, rec.Code == http.StatusOK, "route: %d %s", rec.Code, rec.Body.String())
	for i, b := range []string{out, text, rec.Body.String()} {
		p := []*delivery.PlanAnswer{&cli, &mcp, &route}[i]
		expect(t, json.Unmarshal([]byte(b), p) == nil, "not a plan: %s", b)
	}
	return cli, mcp, route
}

// TestWavesGateParity: a Stage of the second wave plans the same waves and
// the same pacto.waves verdict on the CLI, over MCP and over the dashboard
// API: WavePending while the first wave's Stage has not verified the
// version, Pass once it has. The CLI prints the waves, and the plan tool
// and the catalog name every code with its next step.
func TestWavesGateParity(t *testing.T) {
	for _, tc := range []struct {
		name     string
		verified []any
		code     string
		result   delivery.Result
	}{
		{"pending", nil, string(refusal.WavePending), delivery.Unknown},
		{"verified", []any{cliB}, "", delivery.Pass},
	} {
		c, m, r := wavesAnswers(t, wavedDeps(t, tc.verified...), "")
		i := slices.IndexFunc(c.Verdicts, func(v delivery.Verdict) bool { return v.Gate == delivery.GateWaves })
		expect(t, i >= 0, "%s: no waves verdict: %+v", tc.name, c.Verdicts)
		v := c.Verdicts[i]
		expect(t, v.Result == tc.result && v.Citation["code"] == tc.code && v.Citation["wave"] == "2", "%s cli verdict: %+v", tc.name, v)
		expect(t, c.Waves != nil && c.Waves.Current == 2 && len(c.Waves.Waves) == 2 && c.Waves.Waves[0].Stages[0].Stage == "prod/payments-canary",
			"%s: the plan shows the waves: %+v", tc.name, c.Waves)
		expect(t, reflect.DeepEqual(c.Waves, m.Waves) && reflect.DeepEqual(c.Waves, r.Waves), "%s waves differ:\ncli:   %+v\nmcp:   %+v\nroute: %+v", tc.name, c.Waves, m.Waves, r.Waves)
		expect(t, reflect.DeepEqual(v, m.Verdicts[slices.IndexFunc(m.Verdicts, func(v delivery.Verdict) bool { return v.Gate == delivery.GateWaves })]), "%s mcp verdict differs", tc.name)
		expect(t, reflect.DeepEqual(v, r.Verdicts[slices.IndexFunc(r.Verdicts, func(v delivery.Verdict) bool { return v.Gate == delivery.GateWaves })]), "%s route verdict differs", tc.name)
	}
	var b strings.Builder
	printPlan(&b, delivery.PlanAnswer{Plan: delivery.Plan{Waves: &delivery.WavePlan{Current: 2, Waves: []delivery.Wave{
		{Number: 1, State: delivery.WaveStateVerified, Stages: []delivery.WaveTarget{{Stage: "prod/a", State: delivery.WaveStateVerified}}},
		{Number: 2, State: delivery.WaveStatePending, Stages: []delivery.WaveTarget{{Stage: "prod/b", State: delivery.WaveStatePending}}}}}}})
	expect(t, strings.Contains(b.String(), "waves:     this Stage is in wave 2 of 2\n  wave 1 verified: prod/a verified\n  wave 2 pending: prod/b pending\n"), "cli waves:\n%s", b.String())
	tools, err := mcpReadServer(t, wavedDeps(t), nil).ListTools(context.Background(), nil)
	expect(t, err == nil, "tools: %v", err)
	i := slices.IndexFunc(tools.Tools, func(x *mcpsdk.Tool) bool { return x.Name == "pacto_delivery_operation_plan" })
	expect(t, i >= 0, "no plan tool")
	for _, code := range []refusal.Code{refusal.WavePending, refusal.WaveFailed, refusal.WavesUnknown} {
		expect(t, strings.Contains(tools.Tools[i].Description, string(code)), "the plan tool does not name %s", code)
		e, ok := refusal.Lookup(code)
		expect(t, ok && e.Next != "" && e.MCP != "", "%s has no next step in the catalog: %+v", code, e)
	}
}
