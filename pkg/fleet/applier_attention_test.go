package fleet

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestApplierOverlapIsAttention: the two-appliers run found no item under
// category adoption. A pair of applier sources claiming one namespace is one
// item, though both rows carry the limitation, naming both and how to fix it;
// another limitation is no item.
func TestApplierOverlapIsAttention(t *testing.T) {
	msg := "argocd argo-prod and flux flux-mirror both claim namespace payments of cluster eu-prod: give each applier its own namespaces"
	lim := Limitation{Code: string(refusal.ApplierOverlap), Message: msg}
	other := Limitation{Code: string(refusal.ApplierOverlap), Message: "argocd a and flux b both claim namespace web of cluster x: give each applier its own namespaces"}
	q := NewQuery(&FleetSnapshot{Providers: []Provider{
		{ID: "source:argo-prod", Source: "data-sources", Status: SourcePartial, Limitations: []Limitation{lim, other}},
		{ID: "source:flux-mirror", Source: "data-sources", Status: SourcePartial, Limitations: []Limitation{lim}},
		{ID: "source:cost", Source: "data-sources", Limitations: []Limitation{{Code: "SOURCES_UNREAD", Message: "x"}}},
	}})
	var items []AttentionItem
	for _, it := range attentionOf(t, q, AttentionFilter{Category: categoryAdoption}).Items {
		if it.Code == string(refusal.ApplierOverlap) {
			items = append(items, it)
		}
	}
	if len(items) != 2 {
		t.Fatalf("items = %+v", items)
	}
	it := items[1]
	if it.Label != "argocd argo-prod and flux flux-mirror both claim namespace payments of cluster eu-prod" || it.Severity != severityWarning ||
		it.Entity.Kind != KindSource || it.Source != "data-sources" || !strings.Contains(it.Reason, msg) || !strings.Contains(it.NextStep, "--action retire") {
		t.Errorf("item = %+v", it)
	}
	if !strings.HasPrefix(items[0].Label, "argocd a and flux b") {
		t.Errorf("sorted by label: %+v", items[0])
	}
}
