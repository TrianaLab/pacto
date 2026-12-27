package dashboard

import (
	"net/http"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// TestFieldCheckRoute (R15-forms): POST /api/field-check answers the field
// rule's refusal at the path the request names (value when it names none),
// and none for a value that holds.
func TestFieldCheckRoute(t *testing.T) {
	base := blockHost(t, true)
	var bad, good, at FieldCheck
	postJSON(t, base+"/api/field-check", map[string]any{"rule": "name", "what": "cluster", "value": "EU West"}, http.StatusOK, &bad)
	if len(bad.Refusals) != 1 || bad.Refusals[0].Code != "NameInvalid" || bad.Refusals[0].Path != "value" {
		t.Fatalf("an invalid name: %+v", bad)
	}
	postJSON(t, base+"/api/field-check", map[string]any{"rule": "reason", "what": "why you reject it", "value": " ", "path": "reason"}, http.StatusOK, &at)
	if len(at.Refusals) != 1 || at.Refusals[0].Code != "ReasonRequired" || at.Refusals[0].Path != "reason" {
		t.Fatalf("an empty reason at its path: %+v", at)
	}
	postJSON(t, base+"/api/field-check", map[string]any{"rule": "selector", "what": "the clusters", "value": "region=eu"}, http.StatusOK, &good)
	if good.Refusals == nil || len(good.Refusals) != 0 {
		t.Fatalf("a selector that holds: %+v", good)
	}
}

// TestPlanViewCarriesSourceScopes (R15-forms): a source plan's answer to the
// scopes a form offers reaches the plan the routes answer, refused or not.
func TestPlanViewCarriesSourceScopes(t *testing.T) {
	sc := &block.SourceScopes{Held: []block.SourceHold{{Cluster: "hub", Namespace: "*", By: "argo", Type: "argocd"}}, Free: &block.SourceScope{Cluster: "eu", Namespace: "*"}}
	out := planView(block.Plan{Kind: block.KindSource, Detail: block.SourceDetail{Scopes: sc}}, "")
	if out.Scopes == nil || out.Scopes.Held[0].By != "argo" || out.Scopes.Free.Cluster != "eu" {
		t.Fatalf("scopes: %+v", out.Scopes)
	}
	if c, _ := (BlockChangeInput{Kind: "source", Name: "flux", Scopes: &block.ScopeQuery{Clusters: []string{"hub"}}}).change(); c.Scopes == nil || c.Scopes.Clusters[0] != "hub" {
		t.Fatalf("the change carries the scopes: %+v", c.Scopes)
	}
}
