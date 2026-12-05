package delivery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// budgetSource is a Prometheus answering every query with the share left
// in *left, counting the queries.
func budgetSource(t *testing.T, left *atomic.Value, asked *atomic.Int32) *delivery.Budgets {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		_, _ = w.Write([]byte(`{"data":{"resultType":"scalar","result":[1,"` + left.Load().(string) + `"]}}`))
	}))
	t.Cleanup(srv.Close)
	b, err := delivery.NewBudgets([]delivery.ProviderConfig{{Name: "prom", Type: delivery.ProviderPrometheus, URL: srv.URL, Query: "budget", AllowPrivate: true}}, srv.Client())
	must(t, err)
	return b
}

// budgetedEnv is baseEnv whose Stage sets gates.errorBudget min 20, on a
// promoter reading the budget from budgetSource.
func budgetedEnv(t *testing.T, left *atomic.Value, asked *atomic.Int32) *env {
	t.Helper()
	e := baseEnv(t, nil)
	e.op.Cluster.Budgets = budgetSource(t, left, asked)
	e.st.Cluster.Budgets = e.op.Cluster.Budgets
	s := e.getStage()
	s.Spec.Gates.ErrorBudget = &delivery.ErrorBudgetGate{Min: 20}
	must(t, e.c.Update(context.Background(), s))
	return e
}

// TestStageCarriesTheErrorBudget: the Stage carries the budget the
// promoter read, read again only once the recheck interval passed.
func TestStageCarriesTheErrorBudget(t *testing.T) {
	var left atomic.Value
	var asked atomic.Int32
	left.Store("0.1")
	e := budgetedEnv(t, &left, &asked)
	must(t, e.st.readBudget(context.Background(), e.getStage()))
	b := e.getStage().Status.ErrorBudget
	if b == nil || b.Remaining == nil || *b.Remaining != 10 || b.Source != "prom" || b.AsOf != ts(e.now) {
		t.Fatalf("the Stage carries the budget read: %+v", b)
	}
	must(t, e.st.readBudget(context.Background(), e.getStage()))
	if asked.Load() != 1 {
		t.Fatalf("a budget is read again only after the recheck interval: %d reads", asked.Load())
	}
	left.Store("0.5")
	e.now = e.now.Add(delivery.RecheckInterval(e.getStage().Spec) + time.Second)
	must(t, e.st.readBudget(context.Background(), e.getStage()))
	if b := e.getStage().Status.ErrorBudget; b == nil || *b.Remaining != 50 || asked.Load() != 2 {
		t.Fatalf("the budget is read again after the recheck interval: %+v", b)
	}
}

// TestPromoterHoldsALowErrorBudget: a promote into a Stage with
// gates.errorBudget holds for a person while less budget remains than the
// gate's min, and the operation records the verdict.
func TestPromoterHoldsALowErrorBudget(t *testing.T) {
	var left atomic.Value
	var asked atomic.Int32
	left.Store("0.1")
	e := budgetedEnv(t, &left, &asked)
	op := opObj("p1", delivery.TypePromote, dA, dB, bot)
	op.Spec.IntentDigest = delivery.IntentDigest(op.Spec, e.getStage().Spec)
	e.create(op)
	o := e.drive("p1")
	if o.Status.Phase != delivery.PhaseHeld || o.Status.Plan.Floor.Decision != delivery.Approve || o.Status.Applied ||
		o.Status.Plan.ErrorBudget == nil || !strings.Contains(o.Status.Plan.Question, "10% of the error budget remains, below the 20%") {
		t.Fatalf("a low budget holds for a person: %s %+v", o.Status.Phase, o.Status.Plan)
	}
	if v := verdictOf(o.Status.Verdicts, delivery.GateErrorBudget); v.Citation["code"] != string(refusal.ErrorBudgetLow) {
		t.Fatalf("the operation records the budget verdict: %+v", v)
	}
}

// TestStageBudgetUnknownWithoutSource: a Stage that opts into the gate on
// a promoter with no source carries an unknown budget with why, and one
// that does not opt in carries none.
func TestStageBudgetUnknownWithoutSource(t *testing.T) {
	e := baseEnv(t, nil)
	must(t, e.st.readBudget(context.Background(), e.getStage()))
	if b := e.getStage().Status.ErrorBudget; b != nil {
		t.Fatalf("no gate and no source: no budget: %+v", b)
	}
	s := e.getStage()
	s.Spec.Gates.ErrorBudget = &delivery.ErrorBudgetGate{Min: 10}
	must(t, e.c.Update(context.Background(), s))
	must(t, e.st.readBudget(context.Background(), e.getStage()))
	if b := e.getStage().Status.ErrorBudget; b == nil || b.Remaining != nil || b.Completeness != delivery.BudgetUnknown || !strings.Contains(b.Why, "no SLO source") {
		t.Fatalf("an unknown budget says why: %+v", b)
	}
}
