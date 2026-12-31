package producer

import (
	"bytes"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/words"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// CheckedLayout is the date layout of Allowance.Checked.
const CheckedLayout = time.DateOnly

// PriceMaxAge is how many days a checked price or allowance stays
// believable: one read longer ago is an unknown cost (ClassPrice.Unknown).
const PriceMaxAge = 365

// Cost is what an adapter's instances cost: the scalar "none", or a price
// per class, and a recipe's price per bootstrap target. The zero Cost is
// unset, which is a cost.
type Cost struct {
	None    bool                  // `cost: none`
	Classes map[string]ClassPrice // `cost: {classes: {small: {...}}}`; "default" for an interface with no class
	// Targets is a recipe adapter's price per bootstrap target, the setup
	// provider pacto bootstrap runs it on (`cost: {targets: {oracle: {...}}}`):
	// the host a target creates is no class a consumer picks.
	Targets map[string]ClassPrice
}

// ClassPrice is what one instance of a class costs per month, and the free
// allowance it draws from.
type ClassPrice struct {
	Monthly   float64    `yaml:"monthly"`             // estimate per instance per month
	Currency  string     `yaml:"currency"`            // ISO 4217, required with monthly
	Allowance *Allowance `yaml:"allowance,omitempty"` // the free tier the instance draws from
	Source    string     `yaml:"source,omitempty"`    // https URL of the provider's price page
	Checked   string     `yaml:"checked,omitempty"`   // YYYY-MM-DD the price was read
	// Usage is what a provider bills per unit of use (a model's tokens), in
	// Currency, for a class whose instance has no monthly price of its own:
	// it is billed, so it never fits a free tier and never reads as 0.
	Usage []UsagePrice `yaml:"usage,omitempty"`
}

// UsagePrice is one price a provider bills per unit of use.
type UsagePrice struct {
	Price float64 `yaml:"price" json:"price"` // in the class's currency, per Per
	Per   string  `yaml:"per" json:"per"`     // the unit, such as "million input tokens"
}

// Allowance is a provider's free monthly allowance, what one instance draws
// from it and where and when it was read.
type Allowance struct {
	Provider string  `yaml:"provider"` // free text, such as "oracle"
	Metric   string  `yaml:"metric"`   // such as "a1-gb-hours"
	Limit    float64 `yaml:"limit"`    // per month
	Uses     float64 `yaml:"uses"`     // what one instance draws per month, same unit
	Source   string  `yaml:"source"`   // https URL of the provider's page
	Checked  string  `yaml:"checked"`  // YYYY-MM-DD
}

// costMapping is the mapping form of Cost.
type costMapping struct {
	Classes map[string]ClassPrice `yaml:"classes"`
	Targets map[string]ClassPrice `yaml:"targets,omitempty"`
}

// IsZero is whether c is unset, so omitempty leaves it out.
func (c Cost) IsZero() bool { return !c.None && c.Classes == nil }

// Scalar is "none" when c is none, or when every class it prices costs 0
// from an allowance that fits a free tier as of today (ClassPrice.Fits);
// "" otherwise, which is a cost. A stated 0 with no allowance fits as
// Summary says it but is no none: a producer that runs with no approval
// (costsNothing) shows the free tier it draws from.
func (c Cost) Scalar(today time.Time) string {
	if c.None {
		return "none"
	}
	if len(c.Classes) == 0 {
		return ""
	}
	for _, p := range c.Classes {
		if p.Allowance == nil || p.Fits(today) != FitsYes {
			return ""
		}
	}
	return "none"
}

// UnmarshalYAML reads the scalar none or the mapping {classes: ...},
// strictly: any other scalar and any unknown key are errors.
func (c *Cost) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		if n.Value != "none" {
			return fmt.Errorf("cost is %q: none, or a price per class under cost.classes", n.Value)
		}
		*c = Cost{None: true}
		return nil
	}
	// ponytail: re-encode the node so the mapping decodes with KnownFields,
	// which a custom unmarshaler's n.Decode does not inherit.
	raw, err := yaml.Marshal(n)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	var m costMapping
	if err := dec.Decode(&m); err != nil {
		return fmt.Errorf("cost: %w", err)
	}
	*c = Cost{Classes: m.Classes, Targets: m.Targets}
	if c.Classes == nil {
		c.Classes = map[string]ClassPrice{}
	}
	return nil
}

// MarshalYAML writes the form c was read from.
func (c Cost) MarshalYAML() (any, error) {
	if c.None {
		return "none", nil
	}
	return costMapping{Classes: c.Classes, Targets: c.Targets}, nil
}

// valid is what the decoder cannot say about c: each class is one the
// adapter serves (classes; DefaultClass alone when it names none), a price
// is not negative and names its currency, and an allowance cites an https
// source and a date.
func (c Cost) valid(classes map[string]string) error {
	if len(c.Classes) > maxBindingEntries {
		return refusal.New(refusal.ContractInvalid, "cost.classes", "cost prices "+words.Count(len(c.Classes), "class", "classes")+fmt.Sprintf(", at most %d", maxBindingEntries))
	}
	for _, class := range slices.Sorted(maps.Keys(c.Classes)) {
		_, served := classes[class]
		if !served && (len(classes) > 0 || class != DefaultClass) {
			return refusal.New(refusal.ContractInvalid, "cost.classes."+class, "cost prices class "+class+", which is not in classes")
		}
		if err := c.Classes[class].valid("cost.classes." + class); err != nil {
			return err
		}
	}
	if len(c.Targets) > maxBindingEntries {
		return refusal.New(refusal.ContractInvalid, "cost.targets", "cost prices "+words.Count(len(c.Targets), "target", "targets")+fmt.Sprintf(", at most %d", maxBindingEntries))
	}
	for _, target := range slices.Sorted(maps.Keys(c.Targets)) {
		if !targetRE.MatchString(target) {
			return refusal.New(refusal.ContractInvalid, "cost.targets."+target, "target "+target+" is no setup provider name, such as oracle")
		}
		if err := c.Targets[target].valid("cost.targets." + target); err != nil {
			return err
		}
	}
	return nil
}

// targetRE is a setup provider's name.
var targetRE = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

// valid is what the decoder cannot say about p, at path at.
func (p ClassPrice) valid(at string) error {
	switch {
	case p.Monthly < 0:
		return refusal.New(refusal.ContractInvalid, at+".monthly", fmt.Sprintf("monthly is %v, at least 0", p.Monthly))
	case p.Monthly > 0 && p.Currency == "":
		return refusal.New(refusal.ContractInvalid, at+".currency", "a monthly price names its ISO 4217 currency")
	case len(p.Usage) > 0 && (p.Currency == "" || p.Source == "" || p.Checked == ""):
		return refusal.New(refusal.ContractInvalid, at+".usage", "a price per use names its ISO 4217 currency, the provider's price page (source) and the date it was read (checked)")
	case p.Source != "" || p.Checked != "":
		if err := provenance(at, p.Source, p.Checked); err != nil {
			return err
		}
	}
	for i, u := range p.Usage {
		if !(u.Price > 0) || u.Per == "" {
			return refusal.New(refusal.ContractInvalid, fmt.Sprintf("%s.usage.%d", at, i), "a price per use is more than 0 per a named unit, such as per: million input tokens")
		}
	}
	if p.Allowance == nil {
		return nil
	}
	return provenance(at+".allowance", p.Allowance.Source, p.Allowance.Checked)
}

// provenance refuses a source that is no https page and a checked that is
// no date, at path at.
func provenance(at, source, checked string) error {
	u, err := url.Parse(source)
	switch {
	case err != nil || u.Scheme != "https" || u.Host == "":
		return refusal.New(refusal.ContractInvalid, at+".source", fmt.Sprintf("source %q is no https URL of the provider's page", source))
	case checked != "" && !dated(checked):
		return refusal.New(refusal.ContractInvalid, at+".checked", fmt.Sprintf("checked %q is no date as YYYY-MM-DD", checked))
	}
	return nil
}

// dated is whether checked parses as a CheckedLayout date.
func dated(checked string) bool {
	_, err := time.Parse(CheckedLayout, checked)
	return err == nil
}

// Where an adapter's instances run and whether they fit a free tier, as
// CostSummary says them.
const (
	RunsInCluster = "in-cluster" // on the installation's own nodes: cost none
	RunsProvider  = "provider"   // billed by a provider
	FitsYes       = "yes"
	FitsNo        = "no"
	FitsUnknown   = "unknown"
)

// CostSummary is a cost as every surface draws it (Cost.Summary): where
// the instances run, whether they fit a free tier and each class's price.
type CostSummary struct {
	Runs     string      `json:"runs,omitempty" doc:"in-cluster (the installation's own nodes, 0 USD) or provider (billed by a provider); absent when the cost is unset"`
	FreeTier string      `json:"freeTier" enum:"yes,no,unknown" doc:"yes when every class fits a free tier, unknown when any class has no known price, no otherwise"`
	Classes  []ClassCost `json:"classes,omitempty" doc:"Each priced class, in name order"`
	// Said is the summary in a few words, the one every list and card shows
	// (an offering's card, the catalog, pacto block list): never worked out
	// again by a surface.
	Said string `json:"said" doc:"The price in a few words, as a list or card says it: 0 USD on your own nodes, fits a free tier, from <price> a month, billed per use or price unknown"`
}

// ClassCost is one class's price as a CostSummary says it.
type ClassCost struct {
	Class    string   `json:"class" doc:"The class, default for an interface with no class"`
	Monthly  *float64 `json:"monthly,omitempty" doc:"Per instance per month; absent when the provider's page shows no price"`
	Currency string   `json:"currency,omitempty" doc:"ISO 4217"`
	FreeTier string   `json:"freeTier" enum:"yes,no,unknown" doc:"yes when the class costs 0, no when it is priced, unknown when it has no price or its price or allowance was never checked or checked over a year ago"`
	Link     string   `json:"link,omitempty" doc:"The provider's price page, else its allowance page"`
	// Usage is what the provider bills per unit of use, for a class billed by use
	Usage []UsagePrice `json:"usage,omitempty" doc:"What the provider bills per unit of use, for a class billed by use (a model's tokens); monthly is then absent"`
	// Price is the class's price in words (PriceWords), the one sentence every surface shows
	Price string `json:"price" doc:"The class's price in words: 12 USD a month, 3 USD per million input tokens, 0 USD (free tier) or no published price"`
}

// Summary is c as every surface draws it as of today: none runs
// in-cluster at 0 USD and fits; each class fits as ClassPrice.Fits says
// it; an unset c is unknown. Targets are a recipe's, which pacto
// bootstrap reads, never a class a consumer picks.
func (c Cost) Summary(today time.Time) CostSummary {
	switch {
	case c.None:
		return CostSummary{Runs: RunsInCluster, FreeTier: FitsYes}.said()
	case c.IsZero():
		return CostSummary{FreeTier: FitsUnknown}.said()
	}
	s := CostSummary{Runs: RunsProvider, FreeTier: FitsYes}
	if len(c.Classes) == 0 {
		s.FreeTier = FitsUnknown
	}
	for _, class := range slices.Sorted(maps.Keys(c.Classes)) {
		cc := classCost(class, c.Classes[class], today)
		s.Classes = append(s.Classes, cc)
		s.FreeTier = worse(s.FreeTier, cc.FreeTier)
	}
	return s.said()
}

// said is s with its Said: in-cluster is 0 USD on your own nodes; a
// summary that fits is a free tier; one any class of which is unknown is
// price unknown; else the cheapest monthly class ("from"), or billed per
// use when a class is billed by use.
func (s CostSummary) said() CostSummary {
	switch {
	case s.Runs == RunsInCluster:
		s.Said = "0 USD, runs on your own nodes"
	case s.FreeTier == FitsUnknown:
		s.Said = "price unknown"
	case s.FreeTier == FitsYes:
		s.Said = "0 USD, fits a free tier"
	default:
		var low *ClassCost
		for i, cc := range s.Classes {
			if len(cc.Usage) > 0 {
				s.Said = "billed per use, no free tier"
				return s
			}
			if cc.Monthly != nil && (low == nil || *cc.Monthly < *low.Monthly) {
				low = &s.Classes[i]
			}
		}
		s.Said = "price unknown"
		if low != nil {
			s.Said = "from " + num(*low.Monthly) + " " + low.Currency + " a month, no free tier"
			if len(s.Classes) == 1 {
				s.Said = low.Price + ", no free tier"
			}
		}
	}
	return s
}

// PriceWords is p, the price of one class, in words as of today: its
// monthly price, its prices per use, 0 USD from a free tier, or no
// published price when it is unknown (Unknown). The one wording every
// surface says a class's price with.
func PriceWords(p ClassPrice, today time.Time) string {
	switch {
	case p.Unknown(today) != "":
		return "no published price"
	case len(p.Usage) > 0:
		said := make([]string, len(p.Usage))
		for i, u := range p.Usage {
			said[i] = num(u.Price) + " " + p.Currency + " per " + u.Per
		}
		return strings.Join(said, ", ")
	case p.Monthly > 0:
		return num(p.Monthly) + " " + p.Currency + " a month"
	}
	return "0 USD a month, from a free tier"
}

// num is n with no trailing zeros: 3, 0.5, 12.75.
func num(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

// Class is the price of class as s says it: 0 USD in-cluster, the class s
// prices, else unknown.
func (s CostSummary) Class(class string) ClassCost {
	if s.Runs == RunsInCluster {
		zero := 0.0
		return ClassCost{Class: class, Monthly: &zero, Currency: "USD", FreeTier: FitsYes, Price: "0 USD, on your own nodes"}
	}
	for _, cc := range s.Classes {
		if cc.Class == class {
			return cc
		}
	}
	return ClassCost{Class: class, FreeTier: FitsUnknown, Price: "no published price"}
}

// ByClass is the summary of classes each priced by its own summary (an
// offering whose classes bind different adapters): each class as its own
// summary says it, in name order, the worst fit of them, and the runs they
// share, provider when any is and "" when any is unset.
func ByClass(by map[string]CostSummary) CostSummary {
	s := CostSummary{Runs: RunsInCluster, FreeTier: FitsYes}
	for _, class := range slices.Sorted(maps.Keys(by)) {
		cc := by[class].Class(class)
		s.Classes = append(s.Classes, cc)
		s.FreeTier = worse(s.FreeTier, cc.FreeTier)
		switch r := by[class].Runs; {
		case r == "" || s.Runs == "":
			s.Runs = ""
		case r == RunsProvider:
			s.Runs = RunsProvider
		}
	}
	return s.said()
}

// worse is the fit of two fits together: unknown over no over yes.
func worse(a, b string) string {
	for _, f := range []string{FitsUnknown, FitsNo} {
		if a == f || b == f {
			return f
		}
	}
	return FitsYes
}

// Priced is whether p states a price: a monthly amount, its currency or
// an allowance. The one rule every reader of a class's price uses.
func (p ClassPrice) Priced() bool {
	return p.Monthly != 0 || p.Currency != "" || p.Allowance != nil || len(p.Usage) > 0
}

// Unknown is why p, a class's price, is unknown as of today, "" when it
// is known: no price, a price checked over PriceMaxAge days ago, or an
// allowance never checked or checked over PriceMaxAge days ago. The one
// rule whether a price is believed: Fits, Summary, Scalar and the
// budget's estimate (block.EstimateClaims) all ask it.
func (p ClassPrice) Unknown(today time.Time) string {
	cutoff := today.AddDate(0, 0, -PriceMaxAge).Format(CheckedLayout)
	a := p.Allowance
	switch {
	case !p.Priced():
		return "no price"
	case p.Checked != "" && p.Checked < cutoff: // ponytail: YYYY-MM-DD compares as a string
		return "the price was last checked on " + p.Checked + ", over a year ago, see " + p.Source
	case a == nil:
		return ""
	case !dated(a.Checked):
		return "the allowance was never checked, see " + a.Source
	case a.Checked < cutoff:
		return "the allowance was last checked on " + a.Checked + ", over a year ago, see " + a.Source
	}
	return ""
}

// Fits is whether p fits a free tier as of today: unknown when its price
// is (Unknown), no when it costs more than 0, yes otherwise.
func (p ClassPrice) Fits(today time.Time) string {
	switch {
	case p.Unknown(today) != "":
		return FitsUnknown
	case p.Monthly > 0 || len(p.Usage) > 0: // a class billed by use is billed: no free tier
		return FitsNo
	}
	return FitsYes
}

// classCost is p, the price of class, as a ClassCost as of today.
func classCost(class string, p ClassPrice, today time.Time) ClassCost {
	cc := ClassCost{Class: class, Currency: p.Currency, Link: p.Source, FreeTier: p.Fits(today), Usage: p.Usage, Price: PriceWords(p, today)}
	if cc.Link == "" && p.Allowance != nil {
		cc.Link = p.Allowance.Source
	}
	if p.Priced() && len(p.Usage) == 0 { // a class billed by use has no monthly price: never 0 USD a month
		monthly := p.Monthly
		cc.Monthly = &monthly
	}
	return cc
}
