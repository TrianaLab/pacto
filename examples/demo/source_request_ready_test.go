package main

import (
	"reflect"
	"testing"
	"time"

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
	at := demoNow().Add(7 * time.Minute) // a request a person made minutes after the tab loaded
	got := requestReady(nil, rev, c, at)
	if len(got) != 4 {
		t.Fatalf("want 2 uses x 2 environments, got %d: %+v", len(got), got)
	}
	for _, p := range got {
		if p.Phase != "Ready" || p.Digest != "sha256:ab" || p.Service != "payments-webhooks" || p.ExternalRef == "" || p.ConnectionSecret == "" || !p.ObservedAt.Equal(at) {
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
	if got := requestReady(nil, rev, c, demoNow()); len(got) != 2 || got[0].Environment != "" {
		t.Errorf("a revision with no environments gets one report per use: %+v", got)
	}
	if requestReady(nil, fleet.RawRevision{}, c, demoNow()) != nil {
		t.Error("a revision with no contract reports nothing")
	}
}

// TestRequestTurnReplacesTheEarlierReport: the adapter's report on a use
// replaces its report on the revision before, as a composite's status
// does, so a slot never holds two reports of one instant (the demo's clock)
// about two revisions, which the fleet would break by digest order and
// read as no report on the current one.
func TestRequestTurnReplacesTheEarlierReport(t *testing.T) {
	row := func(digest, name, env string) fleet.RawProvisioning {
		return fleet.RawProvisioning{Service: "payments-webhooks", Digest: digest, Kind: "configuration", Name: name, Environment: env, Phase: "Ready"}
	}
	ready := []fleet.RawProvisioning{row("sha256:1", "certificate-use", ""), row("sha256:1", "certificate-use", "prod"), {Service: "other", Digest: "sha256:9", Kind: "configuration", Name: "certificate-use"}}
	got := requestTurn(ready, []fleet.RawProvisioning{row("sha256:2", "certificate-use", ""), row("sha256:2", "backup-use", "")})
	want := []fleet.RawProvisioning{ready[1], ready[2], row("sha256:2", "certificate-use", ""), row("sha256:2", "backup-use", "")}
	if !reflect.DeepEqual(got, want) || ready[0].Digest != "sha256:1" {
		t.Fatalf("got %+v", got)
	}
}
