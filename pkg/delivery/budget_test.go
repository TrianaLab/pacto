package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// promServer answers every instant query with answer(query) as a one-series
// vector, recording the paths and queries it was asked.
func promServer(t *testing.T, answer func(q string) string, seen *[]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		if seen != nil {
			*seen = append(*seen, r.URL.Path+" "+q+" "+r.Header.Get("Authorization"))
		}
		v := answer(q)
		if v == "" {
			_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"metric":{},"value":[1733300000,"` + v + `"]}]}}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func budgets(t *testing.T, cs ...ProviderConfig) *Budgets {
	t.Helper()
	// The test sources answer on loopback, which only allowPrivate dials.
	for i := range cs {
		cs[i].AllowPrivate = true
	}
	b, err := NewBudgets(cs, nil)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func remaining(t *testing.T, b ErrorBudget) int {
	t.Helper()
	if b.Remaining == nil || b.Completeness != BudgetComplete || b.Provenance != "observed" || b.AsOf == "" {
		t.Fatalf("no budget read: %+v", b)
	}
	return *b.Remaining
}

func TestBudgetPrometheusFillsTheQueryAndRoundsDown(t *testing.T) {
	var seen []string
	srv := promServer(t, func(string) string { return "0.4271" }, &seen)
	b := budgets(t, ProviderConfig{Name: "prom", Type: ProviderPrometheus, URL: srv.URL,
		Query: `slo:budget_remaining{service="{{service}}",env="{{environment}}"}`}).Read(t.Context(), `pay"ments`, "prod", "", now)
	if remaining(t, b) != 42 || b.Source != "prom" || b.SourceType != ProviderPrometheus {
		t.Fatalf("prometheus: %+v", b)
	}
	if want := `/api/v1/query slo:budget_remaining{service="pay\"ments",env="prod"} `; len(seen) != 1 || seen[0] != want || b.Query != strings.Fields(want)[1] {
		t.Fatalf("asked %q, cited %q", seen, b.Query)
	}
	srv = promServer(t, func(string) string { return "-0.005" }, nil)
	b = budgets(t, ProviderConfig{Name: "prom", Type: ProviderPrometheus, URL: srv.URL, Query: "x"}).Read(t.Context(), "payments", "prod", "", now)
	if remaining(t, b) != -1 {
		t.Fatalf("an overspent budget rounds down below zero: %+v", b)
	}
}

func TestBudgetPrometheusUnknownAnswers(t *testing.T) {
	for _, tc := range []struct{ name, body, why string }{
		{"no series", `{"data":{"resultType":"vector","result":[]}}`, "answered 0 series"},
		{"two series", `{"data":{"resultType":"vector","result":[{"value":[1,"1"]},{"value":[1,"1"]}]}}`, "answered 2 series"},
		{"NaN", `{"data":{"resultType":"scalar","result":[1,"NaN"]}}`, `answered "NaN", not a number`},
		{"matrix", `{"data":{"resultType":"matrix","result":[]}}`, `a "matrix"`},
		{"above one", `{"data":{"resultType":"scalar","result":[1,"1.5"]}}`, "at most 1"},
		{"not json", `<html>`, "not the expected JSON"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(tc.body)) }))
		b := budgets(t, ProviderConfig{Name: "prom", Type: ProviderPrometheus, URL: srv.URL, Query: "x"}).Read(t.Context(), "payments", "prod", "", now)
		srv.Close()
		if b.Remaining != nil || b.Completeness != BudgetUnknown || !strings.Contains(b.Why, "prom (prometheus): ") || !strings.Contains(b.Why, tc.why) {
			t.Errorf("%s: never a value: %+v", tc.name, b)
		}
	}
	// A restricted remote caller reads the source's failure in fixed words
	// (sec-c p12 fixH).
	b := budgets(t, ProviderConfig{Name: "prom", Type: ProviderPrometheus, URL: "http://127.0.0.1:1", Query: "x"}).Read(refusal.Remote(t.Context()), "payments", "prod", "", now)
	if strings.Contains(b.Why, "127.0.0.1") || !strings.Contains(b.Why, "prom (prometheus): "+refusal.CauseHidden) {
		t.Errorf("remote: %+v", b)
	}
}

func TestBudgetGrafanaQueriesThroughTheDataSourceProxyWithItsToken(t *testing.T) {
	var seen []string
	srv := promServer(t, func(string) string { return "0.9" }, &seen)
	b, err := NewBudgets([]ProviderConfig{{Name: "grafana", Type: ProviderGrafana, URL: srv.URL + "/", Datasource: "prom-1", Query: "q", Token: "t0k", AllowPrivate: true}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := b.Read(t.Context(), "payments", "prod", "", now)
	if remaining(t, got) != 90 || got.SourceType != ProviderGrafana || len(seen) != 1 || seen[0] != "/api/datasources/proxy/uid/prom-1/api/v1/query q Bearer t0k" {
		t.Fatalf("grafana: %+v %q", got, seen)
	}
}

const openSLODoc = `apiVersion: openslo/v1
kind: SLI
metadata: {name: payments-good}
spec:
  ratioMetric:
    counter: true
    good: {metricSource: {type: Prometheus, spec: {query: 'good{service="{{service}}"}'}}}
    total: {metricSource: {type: Prometheus, spec: {query: 'total{service="{{service}}"}'}}}
---
apiVersion: openslo/v1
kind: SLO
metadata: {name: payments-availability, labels: {environment: prod}}
spec:
  service: payments
  indicatorRef: payments-good
  objectives: [{target: 0.99}]
---
apiVersion: openslo/v1
kind: SLO
metadata: {name: payments-latency}
spec:
  service: payments
  indicator:
    metadata: {name: slow}
    spec:
      ratioMetric:
        bad: {metricSource: {type: prometheus, spec: {query: slow}}}
        total: {metricSource: {type: prometheus, spec: {query: all}}}
  objectives: [{targetPercent: 90}]
---
apiVersion: openslo/v1
kind: SLO
metadata: {name: payments-staging, labels: {environment: staging}}
spec:
  service: payments
  indicatorRef: payments-good
  objectives: [{target: 0.5}]
`

func TestBudgetOpenSLOTakesTheSLOClosestToRunningOut(t *testing.T) {
	counts := map[string]string{`good{service="payments"}`: "995", `total{service="payments"}`: "1000", "slow": "2", "all": "100"}
	srv := promServer(t, func(q string) string { return counts[q] }, nil)
	b := budgets(t, ProviderConfig{Name: "slos", Type: ProviderOpenSLO, URL: srv.URL, SLOs: openSLODoc})
	// availability: 0.5% bad of a 1% budget leaves 50%; latency: 2% bad of 10% leaves 80%.
	got := b.Read(t.Context(), "payments", "prod", "", now)
	if remaining(t, got) != 50 || got.Query != `good{service="payments"} / total{service="payments"}` {
		t.Fatalf("openslo: %+v", got)
	}
	counts["slow"] = "9" // latency leaves 10%
	if got := b.Read(t.Context(), "payments", "prod", "", now); remaining(t, got) != 10 || got.Query != "slow / all" {
		t.Fatalf("the SLO closest to running out decides: %+v", got)
	}
	if got := b.Read(t.Context(), "orders", "prod", "", now); got.Remaining != nil || !strings.Contains(got.Why, "no OpenSLO SLO is about the service orders in prod") {
		t.Fatalf("a service no SLO is about is unknown: %+v", got)
	}
	counts["all"] = "0"
	if got := b.Read(t.Context(), "payments", "prod", "", now); got.Remaining != nil || !strings.Contains(got.Why, "the SLO payments-latency: its total counts no events") {
		t.Fatalf("no traffic is unknown: %+v", got)
	}
}

func TestBudgetOpenSLORefusesWhatItCannotRead(t *testing.T) {
	for doc, why := range map[string]string{
		"kind: [":                                  "not OpenSLO YAML",
		"kind: SLI\nmetadata: {name: x}\n":         "holds no OpenSLO SLO",
		"kind: SLO\nmetadata: {name: x}\nspec: {}": "no ratio of good or bad events",
		"kind: SLO\nmetadata: {name: x}\nspec: {indicator: {spec: {ratioMetric: {good: {metricSource: {type: datadog}}, total: {metricSource: {type: datadog}}}}}}":                                           `reads "datadog" metrics`,
		"kind: SLO\nmetadata: {name: x}\nspec: {indicator: {spec: {ratioMetric: {good: {metricSource: {type: prometheus, spec: {query: a}}}, total: {metricSource: {type: prometheus, spec: {query: b}}}}}}}": "no objective target",
	} {
		if _, err := NewBudgets([]ProviderConfig{{Name: "slos", Type: ProviderOpenSLO, URL: "https://p", SLOs: doc}}, nil); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%q: %v", doc, err)
		}
	}
}

// miraSpans answers Mira's query API with total server spans of which errs
// failed.
func miraSpans(t *testing.T, total, errs int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q miraQuery
		_ = json.NewDecoder(r.Body).Decode(&q)
		n := total
		if len(q.Where) == 3 {
			n = errs
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"rows": make([]struct{}, n)})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestBudgetMiraIsTheFallbackOnlyWhenNoSLOSourceIsConfigured(t *testing.T) {
	mira := ProviderConfig{Name: "mira", Type: ProviderMira, URL: miraSpans(t, 1000, 5).URL, Objective: 0.99, Window: "30m"}
	// 0.5% failed of a 1% budget leaves 50%.
	got := budgets(t, mira).Read(t.Context(), "payments", "prod", "", now)
	if remaining(t, got) != 50 || got.SourceType != ProviderMira || !strings.Contains(got.Query, `"status_code"`) {
		t.Fatalf("mira: %+v", got)
	}
	var asked atomic.Int32
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer down.Close()
	prom := ProviderConfig{Name: "prom", Type: ProviderPrometheus, URL: down.URL, Query: "x"}
	got = budgets(t, mira, prom).Read(t.Context(), "payments", "prod", "", now)
	if got.Remaining != nil || !strings.Contains(got.Why, "prom (prometheus): ") || !strings.Contains(got.Why, "answered 502") || strings.Contains(got.Why, "mira") {
		t.Fatalf("a configured SLO source that does not answer leaves the budget unknown, never Mira's: %+v", got)
	}
	up := ProviderConfig{Name: "prom2", Type: ProviderPrometheus, URL: promServer(t, func(string) string { return "0.7" }, nil).URL, Query: "x"}
	if got := budgets(t, prom, up, mira).Read(t.Context(), "payments", "prod", "", now); remaining(t, got) != 70 || got.Source != "prom2" {
		t.Fatalf("the SLO sources are read in order, the first that answers: %+v", got)
	}
	if got := budgets(t, prom, mira).Read(t.Context(), "payments", "prod", "mira", now); remaining(t, got) != 50 {
		t.Fatalf("a named source is read on its own: %+v", got)
	}
	if got := budgets(t, prom).Read(t.Context(), "payments", "prod", "nope", now); got.Remaining != nil || !strings.Contains(got.Why, `no error budget source named "nope"`) {
		t.Fatalf("a named source that is not configured: %+v", got)
	}
	few := ProviderConfig{Name: "mira", Type: ProviderMira, URL: miraSpans(t, 3, 0).URL, Objective: 0.99}
	if got := budgets(t, few).Read(t.Context(), "payments", "prod", "", now); got.Remaining != nil || !strings.Contains(got.Why, "only 3 spans in the last 1h0m0s") {
		t.Fatalf("too few spans is unknown: %+v", got)
	}
}

func TestBudgetUnknownWithNoSource(t *testing.T) {
	plain := ProviderConfig{Name: "mira", Type: ProviderMira, URL: "https://mira"} // no objective: no budget
	for _, b := range []*Budgets{nil, budgets(t), budgets(t, plain)} {
		got := b.Read(t.Context(), "payments", "prod", "", now)
		if b.Configured() || got.Remaining != nil || got.Completeness != BudgetUnknown || got.Why != noBudgetSource || got.AsOf == "" {
			t.Fatalf("no source: %+v", got)
		}
	}
}

func TestNewBudgetsRefusesASourceThatCannotAnswer(t *testing.T) {
	for _, tc := range []struct {
		c   ProviderConfig
		why string
	}{
		{ProviderConfig{Name: "p", Type: ProviderPrometheus, URL: "https://p"}, "needs query"},
		{ProviderConfig{Name: "g", Type: ProviderGrafana, URL: "https://g", Query: "q"}, "needs datasource"},
		{ProviderConfig{Name: "m", Type: ProviderMira, URL: "https://m", Objective: 2}, "objective 2"},
		{ProviderConfig{Name: "m", Type: ProviderMira, URL: "https://m", Objective: 0.9, Window: "soon"}, "window"},
		{ProviderConfig{Name: "p", Type: ProviderPrometheus, URL: "http://prom.example", Query: "q"}, "plain http"},
	} {
		if _, err := NewBudgets([]ProviderConfig{tc.c}, nil); err == nil || !strings.Contains(err.Error(), tc.why) {
			t.Errorf("%+v: %v", tc.c, err)
		}
	}
	gates, err := NewGates([]ProviderConfig{{Name: "prom", Type: ProviderPrometheus, URL: "https://p", Query: "q"}, {Name: "mira", Type: ProviderMira, URL: "https://m", Objective: 0.99}}, nil, nil)
	if err != nil || len(gates) != 1 || gates["mira"] == nil {
		t.Fatalf("an error budget source is no verify gate, and a mira provider stays one: %v %v", gates, err)
	}
	if _, err := NewGates([]ProviderConfig{{Name: "x", Type: ProviderPrometheus, URL: "https://p"}, {Name: "x", Type: ProviderMira, URL: "https://m"}}, nil, nil); err == nil {
		t.Fatal("a name taken by a budget source is configured twice")
	}
}

// budgetIn is a promote of dB into payments in prod whose error budget
// reads b, recording the source asked.
func budgetIn(t *testing.T, g *ErrorBudgetGate, b ErrorBudget, asked *[]string) PlanInput {
	t.Helper()
	from, to := minorSides()
	in := planIn(t, from, to)
	in.Stage.Gates.ErrorBudget = g
	in.ErrorBudget = func(_ context.Context, source string) ErrorBudget {
		*asked = append(*asked, source)
		return b
	}
	return in
}

func known(pct int) ErrorBudget {
	return ErrorBudget{Remaining: &pct, Completeness: BudgetComplete, Provenance: "observed", Source: "prom", SourceType: ProviderPrometheus, Query: "q", AsOf: "2026-12-04T12:00:00Z"}
}

func TestErrorBudgetGatePasses(t *testing.T) {
	var asked []string
	p := PlanFor(context.Background(), budgetIn(t, nil, known(5), &asked))
	if p.ErrorBudget != nil || len(asked) != 0 || p.Predicted != PredictProceeds {
		t.Fatalf("an ungated Stage reads no budget: %+v %v", p, asked)
	}
	p = PlanFor(context.Background(), budgetIn(t, &ErrorBudgetGate{Min: 20, Source: "prom"}, known(42), &asked))
	v := verdict(t, p, GateErrorBudget)
	if v.Result != Pass || v.Citation["remaining"] != "42" || v.Citation["source"] != "prom" || v.Citation["query"] != "q" ||
		p.Predicted != PredictProceeds || p.ErrorBudget == nil || *p.ErrorBudget.Remaining != 42 || asked[0] != "prom" {
		t.Fatalf("enough budget passes: %+v %+v", v, p)
	}
}

func TestErrorBudgetGateHoldsALowOrUnknownBudget(t *testing.T) {
	var asked []string
	p := PlanFor(context.Background(), budgetIn(t, &ErrorBudgetGate{Min: 20}, known(19), &asked))
	v := verdict(t, p, GateErrorBudget)
	if v.Result != Fail || v.Citation["code"] != string(refusal.ErrorBudgetLow) || p.Floor.Decision != Approve || p.Predicted != PredictHeld ||
		!strings.Contains(p.Question, "19% of the error budget remains, below the 20%") {
		t.Fatalf("a known budget below the gate fails, and a person may approve past it: %+v %+v", v, p.Floor)
	}
	// a budget Fail refuses nothing on its own: a declared gate after it is still judged
	in := budgetIn(t, &ErrorBudgetGate{Min: 20}, known(19), &asked)
	in.DeclaredGates = []DeclaredGate{{Name: "window", Ref: gatesRef, Values: map[string]any{"type": "approval", "approvers": []any{"team:payments"}}}}
	if p := PlanFor(context.Background(), in); slices.IndexFunc(p.Verdicts, func(v Verdict) bool { return v.Gate == "window" }) < 0 || p.Predicted != PredictHeld {
		t.Fatalf("a held budget Fail still judges the declared gates: %+v", p.Verdicts)
	}
	unknown := ErrorBudget{Completeness: BudgetUnknown, Why: noBudgetSource}
	p = PlanFor(context.Background(), budgetIn(t, &ErrorBudgetGate{Min: 0}, unknown, &asked))
	v = verdict(t, p, GateErrorBudget)
	if v.Result != Unknown || v.Citation["code"] != string(refusal.ErrorBudgetUnknown) || p.Floor.Decision != AcceptUnknown || p.Predicted != PredictHeld ||
		!strings.Contains(v.Message, noBudgetSource) {
		t.Fatalf("an unknown budget holds even at min 0, never passes: %+v %+v", v, p.Floor)
	}
	in = budgetIn(t, &ErrorBudgetGate{Min: 20}, known(42), &asked)
	in.ErrorBudget = nil
	if v := verdict(t, PlanFor(context.Background(), in), GateErrorBudget); v.Citation["code"] != string(refusal.ErrorBudgetUnknown) {
		t.Fatalf("a budget nobody read is unknown: %+v", v)
	}
}

func TestDeclaredProgressiveGateReadsTheBudget(t *testing.T) {
	var asked []string
	in := budgetIn(t, nil, known(12), &asked)
	in.DeclaredGates = []DeclaredGate{{Name: "careful", Ref: gatesRef, Values: map[string]any{"type": "progressive", "waves": 1, "budget": 20, "budgetSource": "prom"}}}
	p := PlanFor(context.Background(), in)
	v := verdict(t, p, "careful")
	if v.Result != Fail || v.Citation["code"] != string(refusal.ErrorBudgetLow) || v.Citation["wave"] != "1" || p.Predicted != PredictHeld || p.Floor.Decision != Approve || p.ErrorBudget == nil || asked[0] != "prom" ||
		!strings.Contains(v.Message, "wave 1 of 1 goes first; 12% of the error budget remains") {
		t.Fatalf("a progressive gate holds a low budget once its waves pass: %+v %+v", v, p.Floor)
	}
	in = budgetIn(t, nil, known(60), &asked)
	in.DeclaredGates = []DeclaredGate{{Name: "careful", Values: map[string]any{"type": "progressive", "waves": 1.0, "budget": 20.0}}}
	if v := verdict(t, PlanFor(context.Background(), in), "careful"); v.Result != Pass || asked[len(asked)-1] != "" {
		t.Fatalf("enough budget passes the progressive gate: %+v", v)
	}
}

func TestErrorBudgetCodesAreCatalogCodes(t *testing.T) {
	for _, c := range []refusal.Code{refusal.ErrorBudgetLow, refusal.ErrorBudgetUnknown} {
		if e, ok := refusal.Lookup(c); !ok || e.Next == "" || e.MCP == "" || !e.Person {
			t.Errorf("%s: %+v", c, e)
		}
	}
}

// A service's Stages carry the budget the promoter last read, by
// environment then Stage; one it never read is unknown with why, and a
// Stage of another service is left out.
func TestStageBudgets(t *testing.T) {
	pct := 40
	st := func(ns, name, svc, env string, b *ErrorBudget) StageObject {
		return StageObject{Metadata: ObjectMeta{Namespace: ns, Name: name}, Spec: StageSpec{Service: ServiceRef{Name: svc}, Environment: env}, Status: StageStatus{ErrorBudget: b}}
	}
	got := StageBudgets([]StageObject{
		st("prod", "payments", "payments", "prod", &ErrorBudget{Remaining: &pct, Completeness: BudgetComplete, Provenance: "observed", Source: "prom", SourceType: "prometheus", AsOf: "t"}),
		st("dev", "payments", "payments", "dev", nil),
		st("prod", "orders", "orders", "prod", nil),
	}, "payments", "")
	if len(got) != 2 || got[0].Stage != "dev/payments" || got[0].Completeness != BudgetUnknown || got[0].Why == "" || got[0].Remaining != nil ||
		got[1].Stage != "prod/payments" || got[1].Remaining == nil || *got[1].Remaining != 40 || got[1].Source != "prom" {
		t.Fatalf("got %+v", got)
	}
}

// TestBudgetSourceOnAnInternalAddressNeedsAllowPrivate: an error budget
// source is dialed like a gate provider, so one on loopback without
// allowPrivate gets no request and the budget reads unknown.
func TestBudgetSourceOnAnInternalAddressNeedsAllowPrivate(t *testing.T) {
	var asked atomic.Int32
	srv := promServer(t, func(string) string { asked.Add(1); return "0.7" }, nil)
	b, err := NewBudgets([]ProviderConfig{{Name: "prom", Type: ProviderPrometheus, URL: srv.URL, Query: "x"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := b.Read(t.Context(), "payments", "prod", "", now); got.Remaining != nil || !strings.Contains(got.Why, "allowPrivate") || asked.Load() != 0 {
		t.Fatalf("a loopback budget source without allowPrivate was read: %+v", got)
	}
}

// TestBudgetSourceReadErrors: a client the promoter cannot keep off internal
// addresses is refused, a base that does not parse is no query, and an
// OpenSLO or Mira count that does not answer leaves the budget unknown.
func TestBudgetSourceReadErrors(t *testing.T) {
	custom := &http.Client{Transport: roundTripperFunc(func(*http.Request) (*http.Response, error) { return nil, nil })}
	if _, err := NewBudgets([]ProviderConfig{{Name: "p", Type: ProviderPrometheus, URL: "https://p", Query: "q"}}, custom); err == nil ||
		!strings.Contains(err.Error(), "set allowPrivate") {
		t.Fatalf("custom transport: %v", err)
	}
	if _, err := promValue(t.Context(), http.DefaultClient, "http://a b", "q"); err == nil || !strings.Contains(err.Error(), "does not parse") {
		t.Fatalf("bad base: %v", err)
	}
	for _, missing := range []string{`good{service="payments"}`, `total{service="payments"}`} {
		counts := map[string]string{`good{service="payments"}`: "995", `total{service="payments"}`: "1000", "slow": "2", "all": "100"}
		delete(counts, missing)
		srv := promServer(t, func(q string) string { return counts[q] }, nil)
		b := budgets(t, ProviderConfig{Name: "slos", Type: ProviderOpenSLO, URL: srv.URL, SLOs: openSLODoc})
		if got := b.Read(t.Context(), "payments", "prod", "", now); got.Remaining != nil {
			t.Fatalf("%s unanswered: %+v", missing, got)
		}
	}
	for _, failErrs := range []bool{false, true} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var q miraQuery
			_ = json.NewDecoder(r.Body).Decode(&q)
			if failErrs == (len(q.Where) == 3) {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"rows": make([]struct{}, 100)})
		}))
		t.Cleanup(srv.Close)
		mira := ProviderConfig{Name: "mira", Type: ProviderMira, URL: srv.URL, Objective: 0.99}
		if got := budgets(t, mira).Read(t.Context(), "payments", "prod", "", now); got.Remaining != nil || !strings.Contains(got.Why, "502") {
			t.Fatalf("mira errors %v: %+v", failErrs, got)
		}
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestPlanPreGateKeepsItsCause (sec-c p12 fixK): a pre-gate whose read
// failed keeps the error in its own verdict's cause, apart from its message,
// on every context: the person running Pacto and the promoter's status read
// why, a remote caller reads fixed words, and no other verdict carries it.
func TestPlanPreGateKeepsItsCause(t *testing.T) {
	const raw = "dial tcp 10.9.8.7:9090: connection refused"
	var asked []string
	in := budgetIn(t, &ErrorBudgetGate{Min: 20}, ErrorBudget{}, &asked)
	in.ErrorBudget = func(ctx context.Context, _ string) ErrorBudget {
		return ErrorBudget{Completeness: BudgetUnknown, Why: "prom: " + refusal.Cause(ctx, errors.New(raw))}
	}
	for name, c := range map[string]struct {
		ctx   context.Context
		cause string
	}{
		"local":    {context.Background(), raw},
		"promoter": {refusal.LogCauses(context.Background()), raw},
		"remote":   {refusal.Remote(context.Background()), refusal.CauseHidden},
	} {
		p := PlanFor(c.ctx, in)
		v := verdict(t, p, GateErrorBudget)
		if v.Cause != c.cause || strings.Contains(v.Message, raw) || !strings.Contains(v.Message, refusal.CauseInVerdict) ||
			strings.Contains(p.Question, raw) {
			t.Errorf("%s: the budget verdict keeps its own cause: %+v, question %q", name, v, p.Question)
		}
		for _, o := range p.Verdicts {
			if o.Gate != GateErrorBudget && o.Cause != "" {
				t.Errorf("%s: %s carries a cause it never met: %+v", name, o.Gate, o)
			}
		}
	}
}
