package delivery

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// Parts are the parts and heads (block.PartsOf) of rev's configurations in
// env, from the needs each one's offering schema and bound adapter's
// extensions schema declare (schemax.Slots): a need whose value names no
// sibling configuration is left out. unread says why Pacto could not read
// the revision or some configuration of it, "" when it read them all.
func Parts(rev Revision, env string) (block.PartIndex, string) {
	reqs, unknown := provisionRequests(rev, env)
	return partsOf(reqs), strings.Join(unknown, ", ")
}

// partsOf is the part index of reqs, by configuration name.
func partsOf(reqs map[string]*request) block.PartIndex {
	needs, claims := map[string][]string{}, []contract.Configuration(nil)
	for _, name := range slices.Sorted(maps.Keys(reqs)) {
		r := reqs[name]
		if r == nil {
			continue
		}
		claims = append(claims, contract.Configuration{Name: name, PartOf: r.partOf})
		ext, _ := r.values[schemax.ExtensionsProperty].(map[string]any)
		mine, _ := ext[r.extKey].(map[string]any)
		for _, s := range schemax.Slots(r.doc) {
			needs[name] = appendNeed(needs[name], s, r.values, reqs)
		}
		for _, s := range schemax.ExtensionSlots(r.extKey, r.ext) {
			needs[name] = appendNeed(needs[name], s, mine, reqs)
		}
	}
	return block.PartsOf(needs, claims)
}

// appendNeed is to with the sibling configuration of reqs the need s names
// in values; to itself for a use or a value that names no sibling.
func appendNeed(to []string, s schemax.Slot, values map[string]any, reqs map[string]*request) []string {
	v, _ := s.Value(values).(string)
	if _, ok := reqs[v]; s.Kind != schemax.SlotNeed || !ok {
		return to
	}
	return append(to, v)
}

// isPart reports whether the configuration name is a part in idx, of one
// head or shared by several.
func isPart(idx block.PartIndex, name string) bool {
	_, one := idx.Head[name]
	_, shared := idx.Shared[name]
	return one || shared
}

// nowPartNotes are the ConnectionNowPart notes of a plan: one per
// configuration whose connection the running revision (from, parts
// fromParts) gives the workload and whose configuration the new revision
// makes a part (toParts), naming the variables the workload stops
// receiving and the heads that now read them.
func nowPartNotes(in ProvisionInput, from map[string]*request, fromParts, toParts block.PartIndex) []ProvisionNote {
	e, _ := refusal.Lookup(refusal.ConnectionNowPart)
	var notes []ProvisionNote
	for _, name := range slices.Sorted(maps.Keys(from)) {
		r := from[name]
		if r == nil || isPart(fromParts, name) || !isPart(toParts, name) {
			continue
		}
		c := connectionOf(r.binding, ResourceName(in.Service.Domain, in.Service.Name, name, in.Environment), name, r.env)
		if c == nil || len(c.Keys) == 0 {
			continue
		}
		lost := c.Keys[0].Env
		switch n := len(c.Keys) - 1; n {
		case 0:
		case 1:
			lost += " and 1 more key"
		default:
			lost += fmt.Sprintf(" and %d more keys", n)
		}
		heads, reads := toParts.Shared[name], "the adapters of "+strings.Join(toParts.Shared[name], " and ")+" read them"
		if h, ok := toParts.Head[name]; ok {
			heads, reads = []string{h}, h+"'s adapter reads them"
		}
		msg := "The workload of " + in.Service.Name + " stops receiving " + lost + ": " + name + " is now a part of " + strings.Join(heads, " and ") + ", and only " + reads + "."
		notes = append(notes, ProvisionNote{Code: string(e.Code), Configuration: name, Message: msg, Next: e.Next})
	}
	return notes
}
