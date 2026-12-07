package cli

import (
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
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// budgetedDeps are read deps whose payments-prod Stage opts into
// gates.errorBudget with min 20 and carries the budget the promoter read:
// remaining percent left from prom, or unknown when remaining is nil.
func budgetedDeps(t *testing.T, remaining *int64) deps {
	t.Helper()
	return readDeps(func(f *dynamicfake.FakeDynamicClient) {
		stages := f.Resource(schema.GroupVersionResource{Group: "delivery.pacto.trianalab.io", Version: "v1", Resource: "stages"}).Namespace("prod")
		s, err := stages.Get(context.Background(), "payments-prod", metav1.GetOptions{})
		expect(t, err == nil, "stage: %v", err)
		_ = unstructured.SetNestedField(s.Object, map[string]any{"min": int64(20)}, "spec", "gates", "errorBudget")
		b := map[string]any{"completeness": "unknown", "provenance": "observed", "asOf": "2026-12-04T12:00:00Z", "why": "prom (prometheus): answered 502"}
		if remaining != nil {
			b = map[string]any{"remaining": *remaining, "completeness": "complete", "provenance": "observed", "source": "prom",
				"sourceType": "prometheus", "query": "slo:budget", "asOf": "2026-12-04T12:00:00Z"}
		}
		_ = unstructured.SetNestedField(s.Object, b, "status", "errorBudget")
		_, err = stages.Update(context.Background(), s, metav1.UpdateOptions{})
		expect(t, err == nil, "stage: %v", err)
	})
}

// budgetAnswers plans the promote to cliB and reads the service's Stages
// through the CLI, MCP and the dashboard API.
func budgetAnswers(t *testing.T, d deps) (plans [3]delivery.PlanAnswer, rows [3]*delivery.ErrorBudget) {
	t.Helper()
	out, err := runDelivery(t, d, "json", "plan", "-n", "prod", "--stage", "payments-prod", "--to", cliB)
	expect(t, err == nil, "cli: %v\n%s", err, out)
	srv := mcpReadServer(t, d, nil)
	text, isErr := callText(t, srv, "pacto_delivery_operation_plan", map[string]any{"namespace": "prod", "stage": "payments-prod", "to": cliB})
	expect(t, !isErr, "mcp: %s", text)
	id := baseDashboardIdentity(&rest.Config{Host: "https://k"}, d, nil, delivery.PolicyNamespace)
	h := dashboard.NewServer(dashboard.Options{Delivery: func(*http.Request) (dashboard.DeliveryAPI, error) {
		return newDashDelivery(id, actFor(t, d), ""), nil
	}}).APIHandler()
	body, _ := json.Marshal(delivery.Request{Namespace: "prod", Stage: "payments-prod", To: cliB})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/delivery/plan", strings.NewReader(string(body))))
	expect(t, rec.Code == http.StatusOK, "route: %d %s", rec.Code, rec.Body.String())
	for i, b := range []string{out, text, rec.Body.String()} {
		expect(t, json.Unmarshal([]byte(b), &plans[i]) == nil, "not a plan: %s", b)
	}

	out, err = runDelivery(t, d, "json", "status", "--service", "payments")
	expect(t, err == nil, "cli status: %v\n%s", err, out)
	text, isErr = callText(t, srv, "pacto_delivery_status", map[string]any{"service": "payments"})
	expect(t, !isErr, "mcp status: %s", text)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/delivery/environments?service=payments", nil))
	expect(t, rec.Code == http.StatusOK, "route status: %d %s", rec.Code, rec.Body.String())
	var cliStatus, mcpStatus delivery.ServiceStatus
	var board struct {
		Environments []delivery.StageRow `json:"environments"`
	}
	expect(t, json.Unmarshal([]byte(out), &cliStatus) == nil && json.Unmarshal([]byte(text), &mcpStatus) == nil &&
		json.Unmarshal(rec.Body.Bytes(), &board) == nil, "not status answers")
	for i, rs := range [][]delivery.StageRow{cliStatus.Stages, mcpStatus.Stages, board.Environments} {
		j := slices.IndexFunc(rs, func(r delivery.StageRow) bool { return r.Stage == "payments-prod" })
		expect(t, j >= 0, "no payments-prod row in answer %d: %+v", i, rs)
		rows[i] = rs[j].ErrorBudget
	}
	return plans, rows
}

// TestErrorBudgetParity: the plan of a promote into a Stage with
// gates.errorBudget judges the same budget with the same verdict on the
// CLI, over MCP and over the dashboard API, and every Stage read carries
// the budget the promoter read; the plan tool and the catalog name both
// codes with their next step.
func TestErrorBudgetParity(t *testing.T) {
	low, enough := int64(12), int64(64)
	for _, tc := range []struct {
		name      string
		remaining *int64
		code      string
		result    delivery.Result
	}{
		{"low", &low, string(refusal.ErrorBudgetLow), delivery.Unknown},
		{"enough", &enough, "", delivery.Pass},
		{"unknown", nil, string(refusal.ErrorBudgetUnknown), delivery.Unknown},
	} {
		plans, rows := budgetAnswers(t, budgetedDeps(t, tc.remaining))
		c := plans[0]
		i := slices.IndexFunc(c.Verdicts, func(v delivery.Verdict) bool { return v.Gate == delivery.GateErrorBudget })
		expect(t, i >= 0, "%s: no budget verdict: %+v", tc.name, c.Verdicts)
		v := c.Verdicts[i]
		expect(t, v.Result == tc.result && v.Citation["code"] == tc.code, "%s cli verdict: %+v", tc.name, v)
		expect(t, c.ErrorBudget != nil && c.ErrorBudget.AsOf == "2026-12-04T12:00:00Z" && (tc.remaining == nil) == (c.ErrorBudget.Remaining == nil),
			"%s: the plan shows the budget: %+v", tc.name, c.ErrorBudget)
		for k, p := range plans[1:] {
			j := slices.IndexFunc(p.Verdicts, func(v delivery.Verdict) bool { return v.Gate == delivery.GateErrorBudget })
			expect(t, j >= 0 && reflect.DeepEqual(v, p.Verdicts[j]) && reflect.DeepEqual(c.ErrorBudget, p.ErrorBudget), "%s answer %d differs: %+v", tc.name, k+1, p)
		}
		expect(t, rows[0] != nil && reflect.DeepEqual(rows[0], c.ErrorBudget), "%s: the Stage row carries the budget: %+v", tc.name, rows[0])
		expect(t, reflect.DeepEqual(rows[0], rows[1]) && reflect.DeepEqual(rows[0], rows[2]), "%s rows differ:\ncli:   %+v\nmcp:   %+v\nroute: %+v", tc.name, rows[0], rows[1], rows[2])
	}
	var b strings.Builder
	pct := 12
	printBudgets(&b, []delivery.StageRow{{Namespace: "prod", Stage: "payments-prod", ErrorBudget: &delivery.ErrorBudget{Remaining: &pct, Source: "prom", SourceType: "prometheus", AsOf: "t"}},
		{Namespace: "prod", Stage: "orders"}, {Namespace: "dev", Stage: "payments-dev", ErrorBudget: &delivery.ErrorBudget{AsOf: "t", Why: "no source"}}})
	expect(t, b.String() == "error budget:\n  prod/payments-prod: 12% left, from prom (prometheus) as of t\n  dev/payments-dev: unknown as of t: no source\n", "cli budgets:\n%s", b.String())
	tools, err := mcpReadServer(t, budgetedDeps(t, nil), nil).ListTools(context.Background(), nil)
	expect(t, err == nil, "tools: %v", err)
	i := slices.IndexFunc(tools.Tools, func(x *mcpsdk.Tool) bool { return x.Name == "pacto_delivery_operation_plan" })
	expect(t, i >= 0, "no plan tool")
	for _, code := range []refusal.Code{refusal.ErrorBudgetLow, refusal.ErrorBudgetUnknown} {
		expect(t, strings.Contains(tools.Tools[i].Description, string(code)), "the plan tool does not name %s", code)
		e, ok := refusal.Lookup(code)
		expect(t, ok && e.Next != "" && e.MCP != "", "%s has no next step in the catalog: %+v", code, e)
	}
}
