package block

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

func ceiling(v float64, mode string) Budget { return Budget{Monthly: &v, Currency: "USD", Mode: mode} }

var overEstimate = Estimate{Monthly: 8, Currency: "USD"}

var pastAllowance = Estimate{Currency: "USD", Allowances: []AllowanceUse{{Provider: "upstash", Metric: "commands", Limit: 500000, Used: 600000}}}

func TestAgentOverBudgetIsRefused(t *testing.T) {
	for _, mode := range []string{BudgetWarn, BudgetRefuse} {
		rs := budgetRefusals(overEstimate, ceiling(0, mode), true)
		if len(rs) != 1 || rs[0].Code != refusal.BudgetExceeded || confirmable(rs[0].Code, ceiling(0, mode), true) {
			t.Fatalf("%s: %v", mode, codesOf(rs))
		}
	}
}

func TestPersonOverBudgetUnderWarnIsHeldForConfirm(t *testing.T) {
	b := ceiling(0, BudgetWarn)
	rs := budgetRefusals(overEstimate, b, false)
	if len(rs) != 1 || rs[0].Code != refusal.BudgetExceeded || !confirmable(rs[0].Code, b, false) {
		t.Fatalf("%v", codesOf(rs))
	}
}

func TestPersonOverBudgetUnderRefuseIsRefused(t *testing.T) {
	b := ceiling(0, BudgetRefuse)
	rs := budgetRefusals(overEstimate, b, false)
	if len(rs) != 1 || rs[0].Code != refusal.BudgetExceeded || confirmable(rs[0].Code, b, false) {
		t.Fatalf("%v", codesOf(rs))
	}
}

func TestNoCeilingNeverRefuses(t *testing.T) {
	unknown := Estimate{Monthly: 1e6, Currency: "USD", Unknown: []string{"neon/small: the adapter declares no cost"}, Allowances: pastAllowance.Allowances}
	for _, agent := range []bool{true, false} {
		if rs := budgetRefusals(unknown, Budget{}, agent); len(rs) != 0 {
			t.Fatalf("agent %v: %v", agent, codesOf(rs))
		}
	}
	if within := budgetRefusals(Estimate{Monthly: 3, Currency: "USD"}, ceiling(5, BudgetRefuse), true); len(within) != 0 {
		t.Fatalf("within the ceiling: %v", codesOf(within))
	}
}

func TestLeavingAllowanceWarnsAPerson(t *testing.T) {
	for _, mode := range []string{BudgetWarn, BudgetRefuse} {
		b := ceiling(0, mode)
		rs := budgetRefusals(pastAllowance, b, false)
		if len(rs) != 1 || rs[0].Code != refusal.AllowanceExceeded || !confirmable(rs[0].Code, b, false) {
			t.Fatalf("%s: %v", mode, codesOf(rs))
		}
		if !strings.Contains(rs[0].Message, "upstash commands: 600000 of 500000") {
			t.Fatalf("%s", rs[0].Message)
		}
	}
}

func TestLeavingAllowanceRefusesAnAgent(t *testing.T) {
	b := ceiling(0, BudgetWarn)
	rs := budgetRefusals(pastAllowance, b, true)
	if len(rs) != 1 || rs[0].Code != refusal.AllowanceExceeded || confirmable(rs[0].Code, b, true) {
		t.Fatalf("%v", codesOf(rs))
	}
}

func TestMessageCarriesTheEstimate(t *testing.T) {
	e := Estimate{Monthly: 8, Currency: "USD", Unknown: []string{"neon/small: the adapter declares no cost", "r2/default: priced in EUR, the budget is in USD"}}
	rs := budgetRefusals(e, ceiling(5, BudgetWarn), false)
	want := "8 USD a month, ceiling 5; unknown: neon/small: the adapter declares no cost, r2/default: priced in EUR, the budget is in USD"
	if len(rs) != 1 || !strings.Contains(rs[0].Message, want) || !strings.Contains(rs[0].Message, "unknown cost") {
		t.Fatalf("%+v", rs)
	}
	if got := budgetRefusals(Estimate{Monthly: 8.5, Currency: "USD"}, ceiling(0, BudgetWarn), true)[0].Message; !strings.Contains(got, "8.5 USD a month, ceiling 0; unknown: none") || strings.Contains(got, "unknown cost") {
		t.Fatalf("%s", got)
	}
}

// TestAgentFromContext: a context marks its caller an agent only when
// WithAgent says so.
func TestAgentFromContext(t *testing.T) {
	if agentOf(context.Background()) || !agentOf(WithAgent(context.Background())) {
		t.Fatal("agentOf")
	}
}

// TestAdmitBudgetRefusesWhatNoOneConfirms: at admission an agent's plan
// past the ceiling is refused, a person's under mode warn passes (their
// approval confirmed it), and held claims nobody read count as unknown.
func TestAdmitBudgetRefusesWhatNoOneConfirms(t *testing.T) {
	small := []Claim{{Adapter: "pg", Class: "small", Cost: producer.Cost{Classes: map[string]producer.ClassPrice{"small": {Monthly: 8, Currency: "USD"}}}}}
	held := []Claim{}
	if rs, e := AdmitBudget(held, small, ceiling(0, BudgetWarn), true, time.Now()); len(rs) != 1 || rs[0].Code != refusal.BudgetExceeded || e.Monthly != 8 {
		t.Fatalf("agent: %v %+v", codesOf(rs), e)
	}
	if rs, _ := AdmitBudget(held, small, ceiling(0, BudgetWarn), false, time.Now()); len(rs) != 0 {
		t.Fatalf("person under warn: %v", codesOf(rs))
	}
	if rs, _ := AdmitBudget(held, small, ceiling(0, BudgetRefuse), false, time.Now()); len(rs) != 1 || rs[0].Code != refusal.BudgetExceeded {
		t.Fatalf("person under refuse: %v", codesOf(rs))
	}
	if rs, e := AdmitBudget(nil, small, ceiling(100, BudgetWarn), true, time.Now()); len(rs) != 1 || len(e.Unknown) != 1 {
		t.Fatalf("held claims not read: %v %+v", codesOf(rs), e)
	}
	if rs, _ := AdmitBudget(nil, small, Budget{}, true, time.Now()); len(rs) != 0 {
		t.Fatalf("no ceiling: %v", codesOf(rs))
	}
}

// TestBudgetRuleOnAConsumerEdit: no ceiling answers nothing; past it an
// agent is refused, a person's plan is held as a note, and the estimate
// counts the installation's claims plus the planned one.
func TestBudgetRuleOnAConsumerEdit(t *testing.T) {
	pg := Block{Name: "pg", Files: map[string][]byte{ProducersFile: []byte("classes: {small: pg-small}\ncost:\n  classes:\n    small: {monthly: 8, currency: USD}\n")}}
	edit := &Edit{Values: map[string]any{"class": "small"}}
	if r, n, e := budgetRule(context.Background(), Facts{}, pg, edit); r != nil || n != nil || e != nil {
		t.Fatalf("no trust policy: %v %v %v", r, n, e)
	}
	f := Facts{Trust: &Trust{Budget: ceiling(10, BudgetWarn)}, Claims: []Claim{{Adapter: "pg", Class: "small", Cost: producer.Cost{Classes: map[string]producer.ClassPrice{"small": {Monthly: 8, Currency: "USD"}}}}}}
	r, n, e := budgetRule(WithAgent(context.Background()), f, pg, edit)
	if len(r) != 1 || r[0].Code != refusal.BudgetExceeded || len(n) != 0 || e.Monthly != 16 {
		t.Fatalf("agent: %v %v %+v", codesOf(r), n, e)
	}
	r, n, _ = budgetRule(context.Background(), f, pg, edit)
	if len(r) != 0 || len(n) != 1 || n[0].Code != refusal.BudgetExceeded {
		t.Fatalf("person: %v %v", codesOf(r), n)
	}
}

// TestPlannedClaimsPerEnvironment: one claim per environment, its class
// from the environment, then the edit's values, then "default"; an offering
// with no producers file plans claims with no price.
func TestPlannedClaimsPerEnvironment(t *testing.T) {
	got := plannedClaims(Block{Name: "pg"}, &Edit{Environments: map[string]map[string]any{"prod": {"class": "large"}, "dev": {}}})
	if len(got) != 2 || got[0].Environment != "dev" || got[0].Class != "default" || got[1].Environment != "prod" || got[1].Class != "large" || got[0].Cost.Classes != nil {
		t.Fatalf("%+v", got)
	}
	if got := plannedClaims(Block{Name: "pg"}, &Edit{Values: map[string]any{"class": "small"}, Environments: map[string]map[string]any{"dev": {}}}); got[0].Class != "small" {
		t.Fatalf("%+v", got)
	}
}
