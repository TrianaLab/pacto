package dashboard

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// The gate types a gate block of the platform map shows as that no Stage
// field sets: a policy bundle, a change window, an external verdict and the
// runtime match.
const (
	GateTypePolicy   = delivery.StepGatePolicy
	GateTypeWindow   = delivery.StepGateWindow
	GateTypeExternal = delivery.StepGateExternal
	GateTypeRuntime  = delivery.StepGateRuntime
)

// mapGateOrder is gateTypeOrder with the types only a gate block sets.
var mapGateOrder = append(slices.Clone(gateTypeOrder), GateTypePolicy, GateTypeWindow, GateTypeExternal, GateTypeRuntime)

// mapGates is the newest published platform map and the values of each gate
// block (kind policy) by name, as the viewer may see them; ok is false when
// either could not be read, so no step names a gate block.
func (s *Server) mapGates(ctx context.Context) (m *block.PlatformMap, gates map[string]map[string]any, ok bool) {
	k := s.opts.Blocks
	if k == nil {
		return nil, nil, false
	}
	scope, err := s.blockScope(ctx)
	if err != nil {
		return nil, nil, false
	}
	// R6-02 (RC03): only published versions: a proposal waiting for its owners (a draft) is pending, never the map
	ladders, err := k.List(ctx, block.ListQuery{Kind: block.KindLadder, State: block.StateBuilt, Visible: scope, Limit: 10})
	if err != nil {
		return nil, nil, false
	}
	// ponytail: one page of gate blocks (the kernel's most); a gate block past it shows by its name as its type
	policies, err := k.List(ctx, block.ListQuery{Kind: block.KindPolicy, State: block.StateBuilt, Visible: scope, Limit: 100})
	if err != nil {
		return nil, nil, false
	}
	gates = map[string]map[string]any{}
	for _, b := range policies.Blocks {
		if _, seen := gates[b.Name]; !seen {
			gates[b.Name] = b.Values()
		}
	}
	for _, b := range ladders.Blocks {
		if b.Name == "platform-map" {
			pm, err := block.ParsePlatformMap(b.Values())
			if err != nil {
				return nil, nil, false
			}
			return &pm, gates, true
		}
	}
	return nil, gates, true // no platform map is published: no step names a gate block
}

// namedGates names on ladders the gate blocks the published platform map
// lists (withMapGates) and reports whether the map and its gate blocks were
// read.
func (s *Server) namedGates(ctx context.Context, ladders []DeliveryLadder) bool {
	m, gates, ok := s.mapGates(ctx)
	if ok {
		withMapGates(ladders, m, gates)
	}
	return ok
}

// withMapGates names, on each step of ladders, the gate blocks the platform
// map m lists for the ladder of the same path: a gate the Stages already run
// takes the block's name, and a block no Stage runs is added, said so. A
// gate with no Block is a Stage's own (its delivery declaration sets it).
// The ladder takes the map's name for it (main), never its station list.
func withMapGates(ladders []DeliveryLadder, m *block.PlatformMap, gates map[string]map[string]any) {
	if m == nil {
		return
	}
	for i := range ladders {
		l := &ladders[i]
		j := slices.IndexFunc(m.Ladders, func(x block.MapLadder) bool { return slices.Equal(x.Path, l.Stations) })
		if j < 0 {
			continue
		}
		l.Name = m.Ladders[j].Name
		for k := range l.Segments {
			seg := &l.Segments[k]
			for _, name := range m.Ladders[j].Gates[seg.From+">"+seg.To] {
				nameGate(seg, name, gates[name])
			}
			slices.SortStableFunc(seg.Gates, func(a, b SegmentGate) int {
				return cmp.Compare(slices.Index(mapGateOrder, a.Type), slices.Index(mapGateOrder, b.Type))
			})
		}
	}
}

// nameGate gives seg's gate of the type of the gate block name (values, nil
// when the block was not read: delivery.GateBlockKind types it by its name) the block's name,
// or adds the gate when no Stage on seg runs it. A block of a type no gate
// shows is skipped.
func nameGate(seg *LadderSegment, name string, values map[string]any) {
	t, _ := values["type"].(string)
	t = delivery.GateBlockKind(name, t)
	if !slices.Contains(mapGateOrder, t) {
		return
	}
	if i := slices.IndexFunc(seg.Gates, func(g SegmentGate) bool { return g.Type == t }); i >= 0 {
		if seg.Gates[i].Block == "" {
			seg.Gates[i].Block = name
			if r := blockRule(t, values); r != "" {
				seg.Gates[i].Rule = r + "; " + seg.Gates[i].Rule
			}
			if th := blockThreshold(t, values); th != nil {
				seg.Gates[i].Threshold = th
			}
		}
		return
	}
	rule := cmp.Or(blockRule(t, values), "Set by the gate block "+name)
	// on is empty, never nil: no Stage on the step runs it, so a Stage's step reads it as not run here
	seg.Gates = append(seg.Gates, SegmentGate{Type: t, Rule: rule + " (the platform map's; no Stage runs it yet)", State: GateClear, Block: name, Threshold: blockThreshold(t, values), on: map[string]bool{}})
}

// blockRule is the rule a gate block's values say in words, for the gate
// types whose block carries one (waves, an approval); "" otherwise.
func blockRule(t string, v map[string]any) string {
	switch {
	case v == nil:
		return ""
	case t == GateTypeWaves:
		return wavesRule(v)
	case t == GateTypePerson:
		who, _ := v["approvers"].([]any)
		names := make([]string, 0, len(who))
		for _, w := range who {
			names = append(names, strings.Replace(fmt.Sprint(w), ":", " ", 1))
		}
		if len(names) > 0 {
			return "A person of " + strings.Join(names, " or ") + " approves"
		}
	}
	return ""
}

// blockThreshold is what a gate block's values set, as fields (RC10): a
// progressive block's waves, sizes, wait and error budget, an approval
// block's approvers, a vulnerability block's minSeverity and maxScanAge
// (the tuning its promote judges by), the figures blockRule says; nil for
// any other block, or one that was not read.
func blockThreshold(t string, v map[string]any) *facts.GateThreshold {
	if v == nil {
		return nil
	}
	if t == GateTypeVuln {
		g := delivery.VulnerabilityGateOf(v)
		return &facts.GateThreshold{Severity: g.MinSeverity, MaxScanAge: g.MaxScanAge}
	}
	if t == GateTypePerson {
		who, _ := v["approvers"].([]any)
		if len(who) == 0 {
			return nil
		}
		th := &facts.GateThreshold{}
		for _, w := range who {
			th.Approvers = append(th.Approvers, fmt.Sprint(w))
		}
		return th
	}
	if facts.GateGroup(t) != facts.GateGroup(GateTypeWaves) {
		return nil
	}
	num := func(k string) *int {
		switch n := v[k].(type) {
		case float64:
			i := int(n)
			return &i
		case int:
			return &n
		}
		return nil
	}
	th := &facts.GateThreshold{Waves: num("waves"), BudgetMin: num("budget")}
	th.Wait, _ = v["wait"].(string)
	sizes, _ := v["sizes"].([]any)
	for _, s := range sizes {
		th.Sizes = append(th.Sizes, fmt.Sprint(s))
	}
	return th
}

// wavesRule is a progressive gate block's rule in words: its waves, the
// cumulative sizes of each but the last, the wait between them and the error
// budget that must remain.
func wavesRule(v map[string]any) string {
	n, _ := v["waves"].(float64)
	if i, ok := v["waves"].(int); ok {
		n = float64(i)
	}
	rule := fmt.Sprintf("Moves in %s", words.Count(int(n), "wave", "waves"))
	if sizes, _ := v["sizes"].([]any); len(sizes) > 0 {
		sizeNames := make([]string, len(sizes))
		for i, s := range sizes {
			sizeNames[i] = fmt.Sprint(s)
		}
		rule += " of " + strings.Join(sizeNames, ", ") + ", 100%"
	}
	if w, _ := v["wait"].(string); w != "" {
		rule += ", waiting " + w + " between waves"
	}
	if b, ok := v["budget"]; ok {
		rule += fmt.Sprintf(", waiting while less than %v%% of the error budget remains", b)
	}
	return rule
}
