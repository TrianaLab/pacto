package producer

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// costToday is the date the cost tests read prices as of.
var costToday = time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)

const a1Cost = `classes: {small: a1-small}
cost:
  classes:
    small:
      monthly: 0
      currency: USD
      allowance: {provider: oracle, metric: a1-gb-hours, limit: 18000, uses: 4464, source: "https://www.oracle.com/cloud/free/", checked: "2026-12-20"}
`

// refusedAt asserts ParseBinding refuses data with ContractInvalid at a
// path that starts with prefix.
func refusedAt(t *testing.T, data, prefix string) {
	t.Helper()
	_, err := ParseBinding([]byte(data))
	r, ok := refusal.As(err)
	if !ok || r.Code != refusal.ContractInvalid || !strings.HasPrefix(r.Path, prefix) {
		t.Fatalf("want ContractInvalid at %s, got %v", prefix, err)
	}
}

// roundTrip marshals b and parses it back.
func roundTrip(t *testing.T, b Binding) Binding {
	t.Helper()
	out, err := yaml.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	return binding(t, string(out))
}

func TestCostScalarNoneRoundTrips(t *testing.T) {
	b := binding(t, "producers: {dev: r@sha256:d}\ncost: none\n")
	if !b.Cost.None || b.Cost.Scalar(costToday) != "none" {
		t.Fatalf("%+v", b.Cost)
	}
	out, _ := yaml.Marshal(b)
	if !strings.Contains(string(out), "cost: none\n") {
		t.Fatalf("%s", out)
	}
	if got := roundTrip(t, b); !reflect.DeepEqual(got.Cost, b.Cost) {
		t.Fatalf("%+v", got.Cost)
	}
	if out, _ := yaml.Marshal(binding(t, "producers: {dev: r@sha256:d}\n")); strings.Contains(string(out), "cost") {
		t.Fatalf("unset cost is written: %s", out)
	}
}

func TestCostMappingRoundTrips(t *testing.T) {
	b := binding(t, a1Cost)
	p := b.Cost.Classes["small"]
	if b.Cost.None || p.Currency != "USD" || p.Allowance == nil || p.Allowance.Limit != 18000 || p.Allowance.Checked != "2026-12-20" {
		t.Fatalf("%+v", b.Cost)
	}
	if got := roundTrip(t, b); !reflect.DeepEqual(got.Cost, b.Cost) {
		t.Fatalf("%+v", got.Cost)
	}
}

func TestCostScalarOtherThanNoneIsRefused(t *testing.T) {
	if _, err := ParseBinding([]byte("cost: cheap\n")); err == nil {
		t.Fatal("cost: cheap parsed")
	}
}

func TestCostClassNotInClassesIsRefused(t *testing.T) {
	refusedAt(t, "classes: {small: a1-small}\ncost: {classes: {large: {monthly: 5, currency: USD}}}\n", "cost.classes.large")
	// an interface with no class prices its default class only
	binding(t, "producers: {dev: r@sha256:d}\ncost: {classes: {default: {monthly: 5, currency: USD}}}\n")
	refusedAt(t, "producers: {dev: r@sha256:d}\ncost: {classes: {small: {monthly: 5, currency: USD}}}\n", "cost.classes.small")
}

func TestCostNegativeMonthlyIsRefused(t *testing.T) {
	refusedAt(t, "classes: {small: a}\ncost: {classes: {small: {monthly: -1, currency: USD}}}\n", "cost.classes.small.monthly")
	refusedAt(t, "classes: {small: a}\ncost: {classes: {small: {monthly: 3}}}\n", "cost.classes.small.currency")
}

func TestCostHTTPSourceIsRefused(t *testing.T) {
	refusedAt(t, strings.Replace(a1Cost, "https://", "http://", 1), "cost.classes.small.allowance.source")
	refusedAt(t, strings.Replace(a1Cost, `"2026-12-20"`, `"last week"`, 1), "cost.classes.small.allowance.checked")
}

// TestCostScalarFreeOnlyWhenEveryClassFits: Scalar is none for none, or
// when every class costs 0 from an allowance that fits as of today
// (ClassPrice.Fits); none always fits as Summary says it. A stated 0 with
// no allowance fits but is no none; an allowance never checked or checked
// over a year ago, a stale price and a class with no price are unknown.
func TestCostScalarFreeOnlyWhenEveryClassFits(t *testing.T) {
	dated := &Allowance{Provider: "oracle", Metric: "m", Source: "https://x", Checked: "2026-12-20"}
	stale := &Allowance{Provider: "oracle", Metric: "m", Source: "https://x", Checked: "2025-12-29"}
	for _, tc := range []struct {
		cost Cost
		want string
		fits string
	}{
		{Cost{}, "", FitsUnknown},
		{Cost{None: true}, "none", FitsYes},
		{Cost{Classes: map[string]ClassPrice{}}, "", FitsUnknown},
		{Cost{Classes: map[string]ClassPrice{"small": {Currency: "USD", Allowance: dated}}}, "none", FitsYes},
		{Cost{Classes: map[string]ClassPrice{"small": {Currency: "USD", Allowance: dated}, "large": {Monthly: 5, Currency: "USD"}}}, "", FitsNo},
		{Cost{Classes: map[string]ClassPrice{"small": {Currency: "USD"}}}, "", FitsYes},
		{Cost{Classes: map[string]ClassPrice{"small": {Source: "https://x", Checked: "2026-12-20"}}}, "", FitsUnknown},
		{Cost{Classes: map[string]ClassPrice{"small": {Currency: "USD", Allowance: &Allowance{Source: "https://x"}}}}, "", FitsUnknown},
		{Cost{Classes: map[string]ClassPrice{"small": {Currency: "USD", Allowance: stale}}}, "", FitsUnknown},
		{Cost{Classes: map[string]ClassPrice{"small": {Currency: "USD", Source: "https://x", Checked: "2025-12-29", Allowance: dated}}}, "", FitsUnknown},
	} {
		if got := tc.cost.Scalar(costToday); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.cost, got, tc.want)
		}
		if got := tc.cost.Summary(costToday).FreeTier; got != tc.fits {
			t.Errorf("%+v: Summary fits %s, want %s", tc.cost, got, tc.fits)
		}
	}
}

// TestPriceStaysBelievedForAYear: a price or allowance checked exactly
// PriceMaxAge days ago is believed, a day older is unknown with its source.
func TestPriceStaysBelievedForAYear(t *testing.T) {
	edge := costToday.AddDate(0, 0, -PriceMaxAge)
	for _, checked := range []string{edge.Format(CheckedLayout), edge.AddDate(0, 0, -1).Format(CheckedLayout)} {
		old := checked < edge.Format(CheckedLayout)
		allowance := ClassPrice{Currency: "USD", Allowance: &Allowance{Source: "https://x/free", Checked: checked}}
		price := ClassPrice{Monthly: 3, Currency: "USD", Source: "https://x/price", Checked: checked}
		for _, p := range []ClassPrice{allowance, price} {
			why := p.Unknown(costToday)
			if (why != "") != old || old && !strings.Contains(why, "https://x/") {
				t.Errorf("checked %s: unknown %q", checked, why)
			}
		}
	}
}

// TestCostMappingEdges: an unknown key is refused, an empty mapping reads
// as no prices (never as none), a node that cannot be re-encoded is an
// error and more classes than a binding may hold are refused.
func TestCostMappingEdges(t *testing.T) {
	if _, err := ParseBinding([]byte("cost: {price: 3}\n")); err == nil || !strings.Contains(err.Error(), "cost:") {
		t.Fatalf("unknown key under cost: %v", err)
	}
	b := binding(t, "producers: {dev: r@sha256:d}\ncost: {}\n")
	if b.Cost.None || b.Cost.Classes == nil || len(b.Cost.Classes) != 0 {
		t.Fatalf("cost: {} read as %+v", b.Cost)
	}
	var c Cost
	if err := c.UnmarshalYAML(&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{{Kind: yaml.ScalarNode, Value: "k"}, {Kind: yaml.AliasNode, Value: "!"}}}); err == nil {
		t.Fatal("an alias with no anchor name decoded")
	}
	many := Cost{Classes: map[string]ClassPrice{}}
	for i := range maxBindingEntries + 1 {
		many.Classes[string(rune('a'+i%26))+string(rune('a'+i/26))] = ClassPrice{Currency: "USD"}
	}
	if r, ok := refusal.As(many.valid(nil)); !ok || r.Code != refusal.ContractInvalid || r.Path != "cost.classes" {
		t.Fatalf("too many classes: %v", r)
	}
}

// TestCostTargetsPriceARecipePerTarget: a recipe prices each bootstrap
// target under cost.targets, with the price's own source and date, which
// a non-https source or an undated checked refuses.
func TestCostTargetsPriceARecipePerTarget(t *testing.T) {
	const targets = "classes: {default: k3s}\ncost:\n  targets:\n    hetzner: {monthly: 16.99, currency: EUR, source: \"https://www.hetzner.com/cloud/\", checked: \"2026-12-20\"}\n"
	b := binding(t, targets)
	p := b.Cost.Targets["hetzner"]
	if p.Monthly != 16.99 || p.Source != "https://www.hetzner.com/cloud/" || p.Checked != "2026-12-20" || len(b.Cost.Classes) != 0 {
		t.Fatalf("%+v", b.Cost)
	}
	if got := roundTrip(t, b); !reflect.DeepEqual(got.Cost.Targets, b.Cost.Targets) {
		t.Fatalf("%+v", got.Cost)
	}
	refusedAt(t, strings.Replace(targets, "https://", "http://", 1), "cost.targets.hetzner.source")
	refusedAt(t, strings.Replace(targets, `"2026-12-20"`, `"today"`, 1), "cost.targets.hetzner.checked")
	refusedAt(t, strings.Replace(targets, "16.99", "-1", 1), "cost.targets.hetzner.monthly")
	refusedAt(t, strings.Replace(targets, "hetzner:", "Hetzner Cloud:", 1), "cost.targets.Hetzner Cloud")
	many := Cost{Targets: map[string]ClassPrice{}}
	for i := range maxBindingEntries + 1 {
		many.Targets["t"+string(rune('a'+i%26))+string(rune('a'+i/26))] = ClassPrice{Currency: "USD"}
	}
	if r, ok := refusal.As(many.valid(nil)); !ok || r.Code != refusal.ContractInvalid || r.Path != "cost.targets" {
		t.Fatalf("too many targets: %v", r)
	}
}

// TestCostSummary: the one read of a cost every surface draws: none runs
// in-cluster at 0 USD and fits; a class at 0 with a dated allowance fits;
// a priced class does not; a class with no price, or an unset cost, is
// unknown, and so is an allowance never checked and a summary with any
// unknown class.
func TestCostSummary(t *testing.T) {
	zero, seven := 0.0, 7.67
	free := ClassPrice{Monthly: 0, Currency: "USD", Allowance: &Allowance{Provider: "x", Metric: "m", Limit: 1, Uses: 1, Source: "https://x.example/free", Checked: "2026-12-30"}}
	priced := ClassPrice{Monthly: 7.67, Currency: "USD", Source: "https://x.example/price", Checked: "2026-12-30"}
	unpriced := ClassPrice{Source: "https://x.example/price", Checked: "2026-12-30"}
	perUse := ClassPrice{Currency: "USD", Usage: []UsagePrice{{3, "million input tokens"}, {15, "million output tokens"}}, Source: "https://x.example/price", Checked: "2026-12-30"}
	for _, c := range []struct {
		name string
		cost Cost
		want CostSummary
	}{
		{"none", Cost{None: true}, CostSummary{Runs: RunsInCluster, FreeTier: FitsYes, Said: "0 USD, runs on your own nodes"}},
		{"free allowance", Cost{Classes: map[string]ClassPrice{"default": free}},
			CostSummary{Runs: RunsProvider, FreeTier: FitsYes, Classes: []ClassCost{{Class: "default", Monthly: &zero, Currency: "USD", FreeTier: FitsYes, Link: "https://x.example/free", Price: "0 USD a month, from a free tier"}}, Said: "0 USD, fits a free tier"}},
		{"priced", Cost{Classes: map[string]ClassPrice{"small": priced}},
			CostSummary{Runs: RunsProvider, FreeTier: FitsNo, Classes: []ClassCost{{Class: "small", Monthly: &seven, Currency: "USD", FreeTier: FitsNo, Link: "https://x.example/price", Price: "7.67 USD a month"}}, Said: "7.67 USD a month, no free tier"}},
		{"billed per use", Cost{Classes: map[string]ClassPrice{"m": perUse}},
			CostSummary{Runs: RunsProvider, FreeTier: FitsNo, Classes: []ClassCost{{Class: "m", Currency: "USD", FreeTier: FitsNo, Link: "https://x.example/price", Usage: perUse.Usage, Price: "3 USD per million input tokens, 15 USD per million output tokens"}}, Said: "billed per use, no free tier"}},
		{"unpriced class", Cost{Classes: map[string]ClassPrice{"large": unpriced, "small": priced}},
			CostSummary{Runs: RunsProvider, FreeTier: FitsUnknown, Classes: []ClassCost{
				{Class: "large", FreeTier: FitsUnknown, Link: "https://x.example/price", Price: "no published price"},
				{Class: "small", Monthly: &seven, Currency: "USD", FreeTier: FitsNo, Link: "https://x.example/price", Price: "7.67 USD a month"}}, Said: "price unknown"}},
		{"undated allowance", Cost{Classes: map[string]ClassPrice{"default": {Currency: "USD", Allowance: &Allowance{Source: "https://x.example/free"}}}},
			CostSummary{Runs: RunsProvider, FreeTier: FitsUnknown, Classes: []ClassCost{{Class: "default", Monthly: &zero, Currency: "USD", FreeTier: FitsUnknown, Link: "https://x.example/free", Price: "no published price"}}, Said: "price unknown"}},
		{"stated zero, no allowance", Cost{Classes: map[string]ClassPrice{"default": {Currency: "USD"}}},
			CostSummary{Runs: RunsProvider, FreeTier: FitsYes, Classes: []ClassCost{{Class: "default", Monthly: &zero, Currency: "USD", FreeTier: FitsYes, Price: "0 USD a month, from a free tier"}}, Said: "0 USD, fits a free tier"}},
		{"unset", Cost{}, CostSummary{FreeTier: FitsUnknown, Said: "price unknown"}},
	} {
		if got := c.cost.Summary(costToday); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
	// A class a summary does not price reads as unknown; in-cluster reads 0 USD.
	if got := (Cost{Classes: map[string]ClassPrice{"small": priced}}).Summary(costToday).Class("large"); !reflect.DeepEqual(got, ClassCost{Class: "large", FreeTier: FitsUnknown, Price: "no published price"}) {
		t.Errorf("unpriced class: %+v", got)
	}
	if got := (Cost{None: true}).Summary(costToday).Class("large"); got.Class != "large" || got.Monthly == nil || *got.Monthly != 0 || got.FreeTier != FitsYes {
		t.Errorf("in-cluster class: %+v", got)
	}
}

// TestCostUsageIsBilled: a class billed per use names its currency, price
// page and date, each price is more than 0 per a named unit, and it never
// fits a free tier.
func TestCostUsageIsBilled(t *testing.T) {
	const ok = "classes: {m: x}\ncost:\n  classes:\n    m: {currency: USD, usage: [{price: 3, per: million input tokens}], source: \"https://x.example/p\", checked: \"2026-12-30\"}\n"
	b := binding(t, ok)
	if p := b.Cost.Classes["m"]; p.Fits(costToday) != FitsNo || PriceWords(p, costToday) != "3 USD per million input tokens" {
		t.Fatalf("%+v fits %s, said %q", p, p.Fits(costToday), PriceWords(p, costToday))
	}
	refusedAt(t, strings.Replace(ok, "currency: USD, ", "", 1), "cost.classes.m.usage")
	refusedAt(t, strings.Replace(ok, "price: 3", "price: 0", 1), "cost.classes.m.usage.0")
}
