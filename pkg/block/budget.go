package block

import (
	"fmt"
	"time"

	"github.com/trianalab/pacto/v5/pkg/producer"
)

// allowanceMaxAge is how many days a dated allowance stays believable.
const allowanceMaxAge = 365

// Claim is one live or planned instance of an adapter's class.
type Claim struct {
	Adapter, Class, Environment string
	Cost                        producer.Cost
}

// AllowanceUse is one provider allowance and how much of it the claims draw
// per month, the planned claim included.
type AllowanceUse struct {
	Provider string  `json:"provider"`
	Metric   string  `json:"metric"`
	Source   string  `json:"source"`
	Checked  string  `json:"checked"`
	Limit    float64 `json:"limit"`
	Used     float64 `json:"used"`
}

// Text is the allowance as a person reads it, the one wording the plan,
// the door and a budget refusal share: "oracle Always Free Ampere A1
// GB-hours: 8760 of 9000 a month (<source>, checked <date>)".
func (a AllowanceUse) Text() string {
	return fmt.Sprintf("%s %s: %s of %s a month (%s, checked %s)", a.Provider, a.Metric, num(a.Used), num(a.Limit), a.Source, a.Checked)
}

// Estimate is what an installation's claims cost per month: the known part
// in Currency, every claim whose cost is unknown, and each allowance's share.
type Estimate struct {
	Monthly    float64        `json:"monthly"`              // known part, in Currency
	Currency   string         `json:"currency"`             // the budget's currency
	Unknown    []string       `json:"unknown,omitempty"`    // "<adapter>/<class>: <why>" for every claim whose cost is unknown
	Allowances []AllowanceUse `json:"allowances,omitempty"` // each allowance's share
}

// EstimateClaims totals claims in currency as of today. An unknown cost is a
// cost: an unset cost, a class with no price, a price in another currency and
// an allowance checked never or over a year ago all land in Unknown, never in
// Monthly as 0. Allowances key by provider and metric, in first-seen order.
func EstimateClaims(claims []Claim, currency string, today time.Time) Estimate {
	e := Estimate{Currency: currency}
	cutoff := today.AddDate(0, 0, -allowanceMaxAge).Format(producer.CheckedLayout)
	seen := map[[2]string]int{}
	for _, c := range claims {
		p, why := claimPrice(c, currency, cutoff)
		if why != "" {
			e.Unknown = append(e.Unknown, c.Adapter+"/"+c.Class+": "+why)
			continue
		}
		e.Monthly += p.Monthly
		if a := p.Allowance; a != nil {
			key := [2]string{a.Provider, a.Metric}
			i, ok := seen[key]
			if !ok {
				i = len(e.Allowances)
				seen[key] = i
				e.Allowances = append(e.Allowances, AllowanceUse{Provider: a.Provider, Metric: a.Metric, Source: a.Source, Checked: a.Checked, Limit: a.Limit})
			}
			e.Allowances[i].Used += a.Uses
		}
	}
	return e
}

// claimPrice is the price of c's class, or why it is unknown. cutoff is the
// oldest Checked date still believed, as YYYY-MM-DD.
func claimPrice(c Claim, currency, cutoff string) (producer.ClassPrice, string) {
	if c.Cost.None {
		return producer.ClassPrice{}, ""
	}
	if c.Cost.IsZero() {
		return producer.ClassPrice{}, "the adapter declares no cost"
	}
	p, ok := c.Cost.Classes[c.Class]
	switch {
	case !ok:
		return p, "the adapter prices no class " + c.Class
	case p.Monthly > 0 && p.Currency != currency:
		return p, fmt.Sprintf("priced in %s, the budget is in %s", p.Currency, currency)
	case p.Monthly == 0 && p.Currency == "" && p.Allowance == nil:
		return p, "the adapter gives class " + c.Class + " no price"
	case p.Checked != "" && p.Checked < cutoff:
		return p, "the price was last checked on " + p.Checked + ", over a year ago, see " + p.Source
	case p.Allowance == nil:
		return p, ""
	case p.Allowance.Checked == "":
		return p, "the allowance was never checked, see " + p.Allowance.Source
	case p.Allowance.Checked < cutoff: // ponytail: YYYY-MM-DD compares as a string
		return p, "the allowance was last checked on " + p.Allowance.Checked + ", over a year ago, see " + p.Allowance.Source
	}
	return p, ""
}

// Over is whether e passes ceiling: a known total above it, or any unknown cost.
func (e Estimate) Over(ceiling float64) bool { return e.Monthly > ceiling || len(e.Unknown) > 0 }

// LeavesAllowance is every allowance the claims draw past its limit.
func (e Estimate) LeavesAllowance() []AllowanceUse {
	var out []AllowanceUse
	for _, a := range e.Allowances {
		if a.Used > a.Limit {
			out = append(out, a)
		}
	}
	return out
}
