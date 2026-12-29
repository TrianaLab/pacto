package dashboard

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/blockdraft"
	"github.com/trianalab/pacto/v5/pkg/facts"
)

// MapStepGate is one gate kind on one step of a ladder the planned platform
// map writes, and where it stands against the published map: what a page
// says of a kind already on the step (published, in the caller's draft, or
// sent for review in their open ask), never worked out from its own draft.
type MapStepGate struct {
	Ladder string `json:"ladder" doc:"The ladder, by its name in the map"`
	Step   string `json:"step" doc:"The step, <from>><to> by environment name in the map"`
	Kind   string `json:"kind" doc:"The gate kind as a step draws it"`
	State  string `json:"state" enum:"published,added,asked" doc:"published: the published map sets it; added: only this plan adds it; asked: your open ask holds it too"`
}

// platformMapName is the ladder block that holds the platform map.
const platformMapName = "platform-map"

// mapGatesDoc is the part of a platform map document the step gates read.
type mapGatesDoc struct {
	Ladders []struct {
		Name  string              `yaml:"name"`
		Gates map[string][]string `yaml:"gates"`
	} `yaml:"ladders"`
}

// stepKinds are the gate kinds each step of doc sets, keyed ladder, step
// and kind; kindOf resolves a gate block name to its kind.
func stepKinds(doc []byte, kindOf func(string) string) map[[3]string]bool {
	var d mapGatesDoc
	_ = yaml.Unmarshal(doc, &d) // a document that does not parse sets no gate
	out := map[[3]string]bool{}
	for _, l := range d.Ladders {
		for step, names := range l.Gates {
			for _, n := range names {
				out[[3]string{l.Name, step, kindOf(n)}] = true
			}
		}
	}
	return out
}

// mapStepGates are the gates of planned (a platform map's declarations)
// against base (the published map) and asked (the caller's open ask on
// the map, nil for none), sorted by ladder, step and kind.
func mapStepGates(planned, base, asked []byte, kindOf func(string) string) []MapStepGate {
	head, ask := stepKinds(base, kindOf), stepKinds(asked, kindOf)
	var out []MapStepGate
	for k := range stepKinds(planned, kindOf) {
		state := "added"
		switch {
		case head[k]:
			state = "published"
		case ask[k]:
			state = "asked"
		}
		out = append(out, MapStepGate{Ladder: k[0], Step: k[1], Kind: k[2], State: state})
	}
	slices.SortFunc(out, func(a, b MapStepGate) int {
		return cmp.Or(strings.Compare(a.Ladder, b.Ladder), strings.Compare(a.Step, b.Step), strings.Compare(a.Kind, b.Kind))
	})
	return out
}

// planMapGates sets out.StepGates for a plan of the platform map: the gate
// blocks it names resolved by the published gate blocks' types, else by the
// name a form makes (facts.GateKindOf), against the published map and the
// caller's open ask on it.
func (s *Server) planMapGates(ctx context.Context, c block.Change, out *BlockPlan) {
	if c.Kind != block.KindLadder || c.Name != platformMapName || out.Declarations == "" {
		return
	}
	types := map[string]string{}
	if s.opts.Blocks != nil {
		if l, err := s.opts.Blocks.List(ctx, block.ListQuery{Kind: block.KindPolicy, State: block.StateBuilt, Limit: 200}); err == nil {
			for _, b := range l.Blocks {
				if t, ok := b.Values()["type"].(string); ok {
					types[b.Name] = facts.GateDrawnAs(t)
				}
			}
		}
	}
	kindOf := func(n string) string { return cmp.Or(types[n], facts.GateKindOf(n)) }
	var asked []byte
	if s.opts.Drafts != nil {
		if all, err := s.opts.Drafts.List(ctx); err == nil {
			if d := blockdraft.Open(all, s.draftPerson(ctx), c.Kind, c.Name); d != nil && d.Change.Edit != nil {
				asked, _ = yaml.Marshal(d.Change.Edit.Values) // values decoded from JSON always marshal
			}
		}
	}
	out.StepGates = mapStepGates([]byte(out.Declarations), []byte(cmp.Or(out.Base, s.wholeBase(ctx, c.Kind, c.Name))), asked, kindOf)
}
