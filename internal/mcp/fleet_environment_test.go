package mcp

import (
	"context"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// environmentFleet is pay declaring the temporary environment pr-482 on an
// offering no provider reported, with one target running there.
func environmentFleet(t *testing.T) *fleet.Query {
	t.Helper()
	c := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "pay", Version: "1.0.0"},
		Environments: []contract.Environment{{Name: "pr-482", Lifetime: contract.EnvironmentTemporary, Expires: "2099-01-01T00:00:00Z",
			Offering: &contract.EnvironmentOffering{Ref: "oci://ghcr.io/acme/env-vcluster", Compatibility: "^1.0.0"}}}}
	col := &fleet.Collection{
		Revisions: []fleet.RawRevision{{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Digest: "sha256:pay1"}},
		Targets: []fleet.RawTarget{{Scope: "pay", Kind: "k8s", Name: "pay", Service: "pay", Digest: "sha256:pay1", Compliance: fleet.StatusCompliant,
			Labels: map[string]string{fleet.TargetEnvironmentLabel: "pr-482"}}},
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return fixedNow }}, fleet.NewMemorySource("oci", "oci", col))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

func TestFleetEntityKindEnvironment(t *testing.T) {
	q := environmentFleet(t)
	var d fleet.EntityDetail
	decode(t, callHandler(t, fleetEntityTool(), fleetEntityHandler(q, false, nil, fleet.NoTools), map[string]any{"kind": "environment", "key": "pr-482"}), &d)
	if d.Environment == nil || d.Environment.Ready != fleet.EnvironmentUnknown || len(d.Environment.Declarations) != 1 {
		t.Errorf("detail = %+v", d.Environment)
	}
	var l fleet.EntityList
	decode(t, callHandler(t, fleetEntitiesTool(), fleetEntitiesHandler(q, false, nil, nil), map[string]any{"kind": "environment"}), &l)
	if l.Total != 1 || l.Entities[0].Key != "pr-482" || l.Entities[0].Secondary != "preview" {
		t.Errorf("list = %+v", l)
	}
	var ex fleet.ExplainResult
	decode(t, callHandler(t, fleetExplainTool(), fleetExplainHandler(q, nil), map[string]any{"subject": "pr-482", "kind": "environment"}), &ex)
	if ex.Environment == nil || ex.Related == nil || len(ex.Reasons) != 1 || ex.Reasons[0].Code != delivery.CodeReadinessUnknown {
		t.Errorf("explain = %+v", ex)
	}
}

// TestExplainEnvironmentReasonCodes: an environment held is READINESS_UNKNOWN,
// one known not ready READINESS_BELOW_MINIMUM, and a ready one gives none.
func TestExplainEnvironmentReasonCodes(t *testing.T) {
	for _, c := range []struct{ ready, reason, code string }{
		{fleet.EnvironmentNotReady, "failed", delivery.CodeReadinessBelowMinimum},
		{fleet.EnvironmentUnknown, "joining", delivery.CodeReadinessUnknown},
		{fleet.EnvironmentReady, "", ""},
	} {
		res := &fleet.ExplainResult{Environment: &fleet.EnvironmentDetailData{Ready: c.ready, ReadyReason: c.reason}}
		ExplainReadinessCode(res)
		var code, message string
		if len(res.Reasons) > 0 {
			code, message = res.Reasons[0].Code, res.Reasons[0].Message
		}
		if len(res.Reasons) > 1 || code != c.code || message != c.reason {
			t.Errorf("%s: %+v", c.ready, res.Reasons)
		}
	}
}
