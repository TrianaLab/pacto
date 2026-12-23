package producer

import (
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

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
	if !b.Cost.None || b.Cost.Scalar() != "none" {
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

func TestCostScalarFreeOnlyWhenEveryClassIsZeroAndDated(t *testing.T) {
	dated := &Allowance{Provider: "oracle", Metric: "m", Source: "https://x", Checked: "2026-12-20"}
	for _, tc := range []struct {
		cost Cost
		want string
	}{
		{Cost{}, ""},
		{Cost{None: true}, "none"},
		{Cost{Classes: map[string]ClassPrice{}}, ""},
		{Cost{Classes: map[string]ClassPrice{"small": {Currency: "USD", Allowance: dated}}}, "none"},
		{Cost{Classes: map[string]ClassPrice{"small": {Currency: "USD", Allowance: dated}, "large": {Monthly: 5, Currency: "USD"}}}, ""},
		{Cost{Classes: map[string]ClassPrice{"small": {Currency: "USD"}}}, ""},
		{Cost{Classes: map[string]ClassPrice{"small": {Currency: "USD", Allowance: &Allowance{Source: "https://x"}}}}, ""},
	} {
		if got := tc.cost.Scalar(); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.cost, got, tc.want)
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
