package impact

import (
	"cmp"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// Refusals are the catalog refusals behind a blocked answer, each with cli
// as the command that shows it again: one per consumer that holds the gate
// and reason it holds it for, then the --policy fail rule that holds it when
// no consumer does. It is the one emitter pacto ci, the PR comment, the
// dashboard and the demo read, so they never disagree. It does not read the
// gate: a caller asks only for an answer it treats as blocked, since an
// unverified consumer is unknown, never a refusal.
func (r *Result) Refusals(cli string) []refusal.Refusal {
	changed := r.Service + " " + r.NewVersion
	var out []refusal.Refusal
	add := func(code refusal.Code, consumer, p, msg string) {
		out = append(out, *refusal.New(code, p, msg).WithSubject(consumer).WithCLI(cli))
	}
	dep := "dependencies[" + r.Service + "]"
	for _, c := range r.Consumers {
		rangeBroken, unmet, policy := r.BlockReasons(c)
		if rangeBroken {
			add(refusal.DependencyRangeBroken, c.Service, dep+".compatibility", "The consumer "+c.Service+" runs, and its range "+cmp.Or(c.Compatibility, "unknown")+" rejects "+changed)
		}
		if unmet {
			for _, m := range c.Unmet {
				add(refusal.GuaranteeUnmet, c.Service, dep, "The consumer "+c.Service+" runs and requires "+guaranteeText(m)+", which "+changed+" does not meet")
			}
		}
		if policy {
			add(refusal.ConsumerPolicyFailed, c.Service, "policies", "The consumer "+c.Service+" runs, and its contract fails the new policy of "+changed)
		}
	}
	if code := r.GateCode(); code == GateCodePolicyUnknownRange || code == GateCodePolicyUncontracted {
		add(refusal.RangePolicyFailed, r.Service, "--policy", r.GateReason)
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
