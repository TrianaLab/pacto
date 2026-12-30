package producer

import (
	"bytes"
	"fmt"
	"github.com/trianalab/pacto/v5/pkg/words"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// CheckedLayout is the date layout of Allowance.Checked.
const CheckedLayout = time.DateOnly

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

// Scalar is "none" when c fits a free tier as Summary says it (none, or
// every class it prices fits); "" otherwise, which is a cost.
func (c Cost) Scalar() string {
	if c.Summary().FreeTier == FitsYes {
		return "none"
	}
	return ""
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
	case p.Source != "" || p.Checked != "":
		if err := provenance(at, p.Source, p.Checked); err != nil {
			return err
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
}

// ClassCost is one class's price as a CostSummary says it.
type ClassCost struct {
	Class    string   `json:"class" doc:"The class, default for an interface with no class"`
	Monthly  *float64 `json:"monthly,omitempty" doc:"Per instance per month; absent when the provider's page shows no price"`
	Currency string   `json:"currency,omitempty" doc:"ISO 4217"`
	FreeTier string   `json:"freeTier" enum:"yes,no,unknown" doc:"yes when the class costs 0 or draws from a dated free allowance, no when it is priced, unknown when it has no price"`
	Link     string   `json:"link,omitempty" doc:"The provider's price page, else its allowance page"`
}

// Summary is c as every surface draws it, read from c alone: none runs
// in-cluster at 0 USD and fits; a class at 0 fits, unless the allowance
// it draws from was never checked; a priced class does not; a class with
// no price, or an unset c, is unknown. Targets are a recipe's, which
// pacto bootstrap reads, never a class a consumer picks.
func (c Cost) Summary() CostSummary {
	switch {
	case c.None:
		return CostSummary{Runs: RunsInCluster, FreeTier: FitsYes}
	case c.IsZero():
		return CostSummary{FreeTier: FitsUnknown}
	}
	s := CostSummary{Runs: RunsProvider, FreeTier: FitsYes}
	if len(c.Classes) == 0 {
		s.FreeTier = FitsUnknown
	}
	for _, class := range slices.Sorted(maps.Keys(c.Classes)) {
		cc := classCost(class, c.Classes[class])
		s.Classes = append(s.Classes, cc)
		s.FreeTier = worse(s.FreeTier, cc.FreeTier)
	}
	return s
}

// Class is the price of class as s says it: 0 USD in-cluster, the class s
// prices, else unknown.
func (s CostSummary) Class(class string) ClassCost {
	if s.Runs == RunsInCluster {
		zero := 0.0
		return ClassCost{Class: class, Monthly: &zero, Currency: "USD", FreeTier: FitsYes}
	}
	for _, cc := range s.Classes {
		if cc.Class == class {
			return cc
		}
	}
	return ClassCost{Class: class, FreeTier: FitsUnknown}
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
	return s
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
func (p ClassPrice) Priced() bool { return p.Monthly != 0 || p.Currency != "" || p.Allowance != nil }

// Fits is whether p fits a free tier: unknown with no price or an
// allowance never dated, no when it costs more than 0, yes otherwise.
func (p ClassPrice) Fits() string {
	switch {
	case !p.Priced() || p.Allowance != nil && !dated(p.Allowance.Checked):
		return FitsUnknown
	case p.Monthly > 0:
		return FitsNo
	}
	return FitsYes
}

// classCost is p, the price of class, as a ClassCost.
func classCost(class string, p ClassPrice) ClassCost {
	cc := ClassCost{Class: class, Currency: p.Currency, Link: p.Source, FreeTier: p.Fits()}
	if cc.Link == "" && p.Allowance != nil {
		cc.Link = p.Allowance.Source
	}
	if p.Priced() {
		monthly := p.Monthly
		cc.Monthly = &monthly
	}
	return cc
}
