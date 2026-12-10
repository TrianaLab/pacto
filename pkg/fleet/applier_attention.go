package fleet

import (
	"cmp"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// applierOverlapAttention is one item per pair of applier sources that
// claim one namespace: the ApplierOverlap limitation a data-sources row
// carries, which both rows of the pair carry with the same message. Two
// writers race on what the namespace runs, so a person gives each applier
// its own namespaces or retires one source.
func (q *Query) applierOverlapAttention() []AttentionItem {
	seen := map[string]bool{}
	var out []AttentionItem
	for _, p := range q.snap.Providers {
		for _, l := range p.Limitations {
			if l.Code != string(refusal.ApplierOverlap) || seen[l.Message] {
				continue
			}
			seen[l.Message] = true
			label, _, _ := strings.Cut(l.Message, ":")
			out = append(out, AttentionItem{
				Entity: EntityRef{Kind: KindSource, Key: p.Source, Label: p.Source}, Severity: severityWarning,
				Code: string(refusal.ApplierOverlap), Category: categoryAdoption, Source: p.Source, Label: label,
				Summary: "Two appliers claim one namespace",
				Reason:  l.Message + "; both write what the namespace runs, so each can undo the other's change",
				NextStep: "Give each applier its own namespaces, or retire one of the two sources with pacto_block_plan " +
					"(kind source, action retire) or pacto block plan source/<name> --action retire; a person publishes it",
			})
		}
	}
	slices.SortFunc(out, func(a, b AttentionItem) int { return cmp.Compare(a.Label, b.Label) })
	return out
}
