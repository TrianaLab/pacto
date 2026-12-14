package main

import (
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// A person's request from Offerings is created by the adapter: each
// configuration the revision claims an offering with and the dependency on
// its provider read Ready in each environment the revision declares, on the
// revision's digest; a plain service dependency the request did not add
// reports nothing.
func TestRequestReadyReportsEachAddedUse(t *testing.T) {
	ct := &contract.Contract{Service: contract.Service{Name: "payments-webhooks"}, Environments: []contract.Environment{{Name: "test"}, {Name: "prod"}},
		Dependencies:   []contract.Dependency{{Name: "postgresql", Ref: "oci://x/postgresql:1.0.0"}, {Name: "payments-worker", Ref: "oci://x/payments-worker"}},
		Configurations: []contract.Configuration{{Name: "app"}, {Name: "database", Ref: "oci://x/postgresql:1.0.0"}}}
	rev := fleet.RawRevision{Bundle: &contract.Bundle{Contract: ct}, Digest: "sha256:ab"}
	c := block.Change{Edit: &block.Edit{Set: map[string]any{
		"add_dependencies":       []any{map[string]any{"name": "postgresql"}},
		"add_configuration_refs": []any{map[string]any{"name": "database", "ref": "oci://x/postgresql:1.0.0"}},
	}}}
	got := requestReady(nil, rev, c)
	if len(got) != 4 {
		t.Fatalf("want 2 uses x 2 environments, got %d: %+v", len(got), got)
	}
	for _, p := range got {
		if p.Phase != "Ready" || p.Digest != "sha256:ab" || p.Service != "payments-webhooks" || p.ExternalRef == "" || p.ConnectionSecret == "" {
			t.Errorf("not a Ready report on the revision: %+v", p)
		}
	}
	if got[0].Kind != "dependency" || got[0].Name != "postgresql" || got[0].Environment != "test" || got[3].Kind != "configuration" || got[3].Environment != "prod" {
		t.Errorf("uses or environments out of order: %+v", got)
	}
}

// A revision with no environments gets one report per use, and one with no
// contract reports nothing.
func TestRequestReadyWithoutEnvironmentsOrContract(t *testing.T) {
	ct := &contract.Contract{Service: contract.Service{Name: "payments-webhooks"}, Dependencies: []contract.Dependency{{Name: "postgresql"}},
		Configurations: []contract.Configuration{{Name: "database", Ref: "oci://x/postgresql:1.0.0"}}}
	rev := fleet.RawRevision{Bundle: &contract.Bundle{Contract: ct}, Digest: "sha256:ab"}
	c := block.Change{Edit: &block.Edit{Set: map[string]any{
		"add_dependencies":       []any{map[string]any{"name": "postgresql"}},
		"add_configuration_refs": []any{map[string]any{"name": "database", "ref": "oci://x/postgresql:1.0.0"}},
	}}}
	if got := requestReady(nil, rev, c); len(got) != 2 || got[0].Environment != "" {
		t.Errorf("a revision with no environments gets one report per use: %+v", got)
	}
	if requestReady(nil, fleet.RawRevision{}, c) != nil {
		t.Error("a revision with no contract reports nothing")
	}
}
