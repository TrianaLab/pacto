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
	Metric   string  `yaml:"metric"`   // the unit as a person reads it, such as "Always Free Ampere A1 GB-hours"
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
// a month and draws from a dated allowance; "" otherwise, which is a cost.
func (c Cost) Scalar() string {
	if c.None {
		return "none"
	}
	if len(c.Classes) == 0 {
		return ""
	}
	for _, p := range c.Classes {
		if p.Monthly != 0 || p.Allowance == nil || !dated(p.Allowance.Checked) {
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
