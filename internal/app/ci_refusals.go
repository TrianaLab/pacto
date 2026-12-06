package app

import (
	"cmp"
	"path"

	"github.com/trianalab/pacto/v4/internal/ci"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/impact"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// rowFixes sets the row's refusals from its impact answer res (nil when
// impact did not run) and the suggestions Pacto knows for its pacto.yaml,
// each bounded with its total.
func (f *ciFolder) rowFixes(res *impact.Result) {
	refusals := rowRefusals(f.row, res)
	f.row.Refusals, f.row.RefusalsTotal = refusals[:min(len(refusals), ci.MaxRefusals)], len(refusals)
	if f.asWritten == nil {
		return
	}
	raw, _ := f.asWritten.Raw() // ponytail: an unreadable file locates nothing, so it suggests nothing
	s := rowSuggestions(raw, path.Join(f.row.Dir, "pacto.yaml"), f.proposed, refusals)
	f.row.Suggestions, f.row.SuggestionsTotal = s[:min(len(s), ci.MaxSuggestions)], len(s)
}

// rowRefusals are the catalog refusals behind a blocked row: one per
// consumer that holds the gate and reason it holds it for, or the --policy
// fail rule that holds it when no consumer does. An unverified or
// clear row, or one impact never answered, has none: an unverified consumer
// is unknown, never a refusal.
func rowRefusals(row ci.Row, res *impact.Result) []refusal.Refusal {
	if res == nil || row.Impact.Gate != impact.GateBlocked {
		return nil
	}
	cli := "pacto impact oci://" + row.Repository + "@" + row.BaselineDigest + " " + row.Dir
	changed := res.Service + " " + res.NewVersion
	var out []refusal.Refusal
	add := func(code refusal.Code, consumer, p, msg string) {
		out = append(out, *refusal.New(code, p, msg).WithSubject(consumer).WithCLI(cli))
	}
	for _, c := range res.Consumers {
		rangeBroken, unmet, policy := res.BlockReasons(c)
		dep := "dependencies[" + res.Service + "]"
		if rangeBroken {
			add(refusal.DependencyRangeBroken, c.Service, dep+".compatibility", c.Service+" runs and its range "+cmp.Or(c.Compatibility, "unknown")+" rejects "+changed)
		}
		if unmet {
			for _, m := range c.Unmet {
				add(refusal.GuaranteeUnmet, c.Service, dep, c.Service+" runs and requires "+guaranteeText(m)+", which "+changed+" does not meet")
			}
		}
		if policy {
			add(refusal.ConsumerPolicyFailed, c.Service, "policies", c.Service+" runs and its contract fails the new policy of "+changed)
		}
	}
	if code := res.GateCode(); code == impact.GateCodePolicyUnknownRange || code == impact.GateCodePolicyUncontracted {
		add(refusal.RangePolicyFailed, res.Service, "--policy", res.GateReason)
	}
	return out
}

// guaranteeText is "<guarantee> <required> on <interface>".
func guaranteeText(m contract.Mismatch) string {
	s := m.Guarantee + " " + m.Required
	if m.Interface != "" {
		s += " on " + m.Interface
	}
	return s
}
