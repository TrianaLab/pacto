package fleet

import (
	"cmp"
	"maps"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
)

// AnyEnvironment stands, in an AttachPair's environments, for every
// environment the target's producers file names no adapter for: its
// default adapter. No environment name holds it.
const AnyEnvironment = "*"

// AttachPair is one attachment the view's catalog allows: the attachable
// offering, the target (an offering, or service or environment), the input
// it lands on (block.Attach) and, when only some environments' adapters
// take it, those environments. Hint marks the target the attachable's
// interface recommends.
type AttachPair struct {
	Attachable   string   `json:"attachable" doc:"The attachable offering, such as certificate"`
	Target       string   `json:"target" doc:"The target offering, or service (the consuming service itself) or environment"`
	Input        string   `json:"input" doc:"The dotted path of the target configuration's values the attachable's configuration name lands on; configurations on the service itself, environments.<env>.offerings on an environment"`
	Environments []string `json:"environments,omitempty" doc:"The environments whose adapter takes the input, when only some do; * stands for every environment the target's producers file names no adapter for. Absent: every environment takes it"`
	Hint         bool     `json:"hint,omitempty" doc:"The target the attachable's interface recommends (interface.attaches.hint): offered first, never the only target"`
}

// Attachments are the AttachPairs of the view: every implementing offering
// whose interface declares interface.attaches, against every implementing
// offering, the service itself and an environment, judged by block.Attach,
// the one attach rule the plan applies. A pair no environment takes is
// absent; one only some take lists them. Ordered by attachable, target and
// input.
//
// It is one answer per snapshot (memoized on the query): every plan of a draft asks for it, and judging every pair
// writes a refusal per pair it refuses (refusal.Redact over its message), which a planner asking once per field
// typed repeated over the whole catalog (TestADraftsOwnPreviewNeverHoldsItsHost: 64% of its time here).
func (q *Query) Attachments() []AttachPair {
	return slices.Clone(q.Memo("attachments", func() any { return q.attachments() }).([]AttachPair))
}

func (q *Query) attachments() []AttachPair {
	sides := map[string]block.AttachSide{}
	for _, s := range q.snap.Services {
		if _, done := sides[s.Offering]; done || q.implementingRevision(s) == nil {
			continue
		}
		im := q.implementationOf(s.Offering, q.offeringProviders(s.Offering))
		side := block.AttachSide{Offering: s.Offering, Adapters: im.adapters}
		if im.iface != nil {
			b := kitBundle(im.iface)
			side.Interface = &b
		}
		sides[s.Offering] = side
	}
	reserved := []block.AttachSide{{Offering: contract.AttachService}, {Offering: contract.AttachEnvironment}}
	out := []AttachPair{}
	for _, a := range slices.Sorted(maps.Keys(sides)) {
		for _, t := range slices.Sorted(maps.Keys(sides)) {
			out = append(out, pairs(sides[a], sides[t])...)
		}
		for _, t := range reserved {
			out = append(out, pairs(sides[a], t)...)
		}
	}
	return out
}

// pairs is where a lands on t in every environment t's producers file
// names, its default adapter included (as AnyEnvironment).
func pairs(a, t block.AttachSide) []AttachPair {
	envs := append([]string{""}, slices.Sorted(maps.Keys(t.Adapters.Binding.Adapters))...)
	at, refused := block.Attach(a, t, envs)
	var out []AttachPair
	for _, in := range at {
		p := AttachPair{Attachable: a.Offering, Target: t.Offering, Input: in.Input, Hint: block.AttachHint(a, t)}
		if refused != nil {
			for _, env := range in.Environments {
				p.Environments = append(p.Environments, cmp.Or(env, AnyEnvironment))
			}
		}
		out = append(out, p)
	}
	return out
}
