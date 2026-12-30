package block

import (
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/producer"
)

var budgetToday = time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)

func priced(monthly float64, currency string) producer.Cost {
	return producer.Cost{Classes: map[string]producer.ClassPrice{"small": {Monthly: monthly, Currency: currency}}}
}

func a1(checked string) producer.Cost {
	return producer.Cost{Classes: map[string]producer.ClassPrice{"small": {Allowance: &producer.Allowance{
		Provider: "oracle", Metric: "a1-gb", Limit: 12, Uses: 6,
		Source: "https://www.oracle.com/cloud/free/", Checked: checked,
	}}}}
}

func TestEstimateSumsKnownClaims(t *testing.T) {
	e := EstimateClaims([]Claim{
		{Adapter: "neon", Class: "small", Cost: priced(5, "USD")},
		{Adapter: "rds", Class: "small", Cost: priced(15.5, "USD")},
		{Adapter: "noop", Class: "small", Cost: producer.Cost{None: true}},
	}, "USD", budgetToday)
	if e.Monthly != 20.5 || e.Currency != "USD" || len(e.Unknown) != 0 {
		t.Fatalf("estimate = %+v, want 20.5 USD and nothing unknown", e)
	}
	if e.Over(20.5) || !e.Over(20) {
		t.Fatalf("Over: 20.5 against 20.5 is within, against 20 is over")
	}
}

func TestEstimateUnsetCostIsUnknown(t *testing.T) {
	e := EstimateClaims([]Claim{{Adapter: "neon", Class: "small"}}, "USD", budgetToday)
	if len(e.Unknown) != 1 || !strings.HasPrefix(e.Unknown[0], "neon/small: ") {
		t.Fatalf("unknown = %v, want neon/small", e.Unknown)
	}
	// A class the adapter does not price is unknown too.
	e = EstimateClaims([]Claim{{Adapter: "neon", Class: "large", Cost: priced(5, "USD")}}, "USD", budgetToday)
	if len(e.Unknown) != 1 || e.Monthly != 0 {
		t.Fatalf("estimate = %+v, want large unknown", e)
	}
	// A class entry with no price at all is unknown, never a known 0.
	e = EstimateClaims([]Claim{{Adapter: "neon", Class: "small", Cost: producer.Cost{Classes: map[string]producer.ClassPrice{"small": {}}}}}, "USD", budgetToday)
	if len(e.Unknown) != 1 || !strings.Contains(e.Unknown[0], "no price") || !e.Over(0) {
		t.Fatalf("estimate = %+v, want small unknown and over a 0 ceiling", e)
	}
}

func TestEstimateCurrencyMismatchIsUnknown(t *testing.T) {
	e := EstimateClaims([]Claim{{Adapter: "hetzner", Class: "small", Cost: priced(4.5, "EUR")}}, "USD", budgetToday)
	if e.Monthly != 0 || len(e.Unknown) != 1 || !strings.Contains(e.Unknown[0], "EUR") {
		t.Fatalf("estimate = %+v, want the EUR price unknown and never 0 known", e)
	}
	if !e.Over(100) {
		t.Fatal("an unknown cost is over any ceiling")
	}
}

func TestAllowanceWithoutCheckedDateIsUnknown(t *testing.T) {
	e := EstimateClaims([]Claim{{Adapter: "oracle-a1", Class: "small", Cost: a1("")}}, "USD", budgetToday)
	if len(e.Unknown) != 1 || !strings.Contains(e.Unknown[0], "https://www.oracle.com/cloud/free/") {
		t.Fatalf("unknown = %v, want the undated allowance with its source", e.Unknown)
	}
}

func TestAllowanceCheckedOverAYearAgoIsUnknown(t *testing.T) {
	e := EstimateClaims([]Claim{{Adapter: "oracle-a1", Class: "small", Cost: a1("2025-12-19")}}, "USD", budgetToday)
	if len(e.Unknown) != 1 || !strings.Contains(e.Unknown[0], "https://www.oracle.com/cloud/free/") {
		t.Fatalf("unknown = %v, want the stale allowance with its source", e.Unknown)
	}
	e = EstimateClaims([]Claim{{Adapter: "oracle-a1", Class: "small", Cost: a1("2025-12-20")}}, "USD", budgetToday)
	if len(e.Unknown) != 0 {
		t.Fatalf("unknown = %v, an allowance checked exactly 365 days ago is still dated", e.Unknown)
	}
}

func TestEstimateAddsAllowanceUseAcrossClaims(t *testing.T) {
	two := []Claim{
		{Adapter: "oracle-a1", Class: "small", Environment: "dev", Cost: a1("2026-06-01")},
		{Adapter: "oracle-a1", Class: "small", Environment: "prod", Cost: a1("2026-06-01")},
	}
	e := EstimateClaims(two, "USD", budgetToday)
	if e.Monthly != 0 || len(e.Unknown) != 0 || len(e.Allowances) != 1 || e.Allowances[0].Used != 12 {
		t.Fatalf("estimate = %+v, want one allowance at 12 used", e)
	}
	if got := e.LeavesAllowance(); len(got) != 0 {
		t.Fatalf("LeavesAllowance = %v, 12 of 12 stays within", got)
	}
	e = EstimateClaims(append(two, Claim{Adapter: "oracle-a1", Class: "small", Environment: "stage", Cost: a1("2026-06-01")}), "USD", budgetToday)
	got := e.LeavesAllowance()
	if len(got) != 1 || got[0].Provider != "oracle" || got[0].Metric != "a1-gb" || got[0].Used != 18 || got[0].Limit != 12 {
		t.Fatalf("LeavesAllowance = %+v, want oracle/a1-gb at 18 of 12", got)
	}
}

func TestOverIsTrueWithUnknownEvenAtZeroMonthly(t *testing.T) {
	e := EstimateClaims([]Claim{{Adapter: "neon", Class: "small"}}, "USD", budgetToday)
	if e.Monthly != 0 || !e.Over(0) {
		t.Fatalf("estimate = %+v, an unknown cost is over a 0 ceiling", e)
	}
	if (Estimate{}).Over(0) {
		t.Fatal("nothing claimed is within a 0 ceiling")
	}
}

func TestPriceCheckedOverAYearAgoIsUnknown(t *testing.T) {
	stale := producer.Cost{Classes: map[string]producer.ClassPrice{"small": {Monthly: 5, Currency: "USD", Source: "https://x.test/pricing", Checked: "2025-12-19"}}}
	e := EstimateClaims([]Claim{{Adapter: "vm", Class: "small", Cost: stale}}, "USD", budgetToday)
	if e.Monthly != 0 || len(e.Unknown) != 1 || !strings.Contains(e.Unknown[0], "https://x.test/pricing") {
		t.Fatalf("estimate = %+v, want the stale price unknown with its source", e)
	}
}

// TestEstimateAndSummaryShareOneRule: the budget's estimate and the block
// summary read one price the same way: a class's cost is unknown in the
// estimate exactly when its summary says its free tier is unknown, a stale
// price or allowance included.
func TestEstimateAndSummaryShareOneRule(t *testing.T) {
	old, fresh := budgetToday.AddDate(-2, 0, 0).Format(producer.CheckedLayout), budgetToday.Format(producer.CheckedLayout)
	for _, p := range []producer.ClassPrice{
		{},
		{Currency: "USD"},
		{Monthly: 5, Currency: "USD"},
		{Monthly: 5, Currency: "USD", Source: "https://x/p", Checked: fresh},
		{Monthly: 5, Currency: "USD", Source: "https://x/p", Checked: old},
		{Currency: "USD", Allowance: &producer.Allowance{Source: "https://x/f"}},
		{Currency: "USD", Allowance: &producer.Allowance{Source: "https://x/f", Checked: fresh}},
		{Currency: "USD", Allowance: &producer.Allowance{Source: "https://x/f", Checked: old}},
		{Currency: "USD", Source: "https://x/p", Checked: old, Allowance: &producer.Allowance{Source: "https://x/f", Checked: fresh}},
	} {
		c := producer.Cost{Classes: map[string]producer.ClassPrice{"small": p}}
		unknown := len(EstimateClaims([]Claim{{Adapter: "a", Class: "small", Cost: c}}, "USD", budgetToday).Unknown) > 0
		if summary := c.Summary(budgetToday).FreeTier == producer.FitsUnknown; unknown != summary {
			t.Errorf("%+v: estimate unknown %v, summary unknown %v", p, unknown, summary)
		}
	}
}
