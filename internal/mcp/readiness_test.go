package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"testing/fstest"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// readinessQuery is pay declaring r, running in a target labelled env.
func readinessQuery(t *testing.T, r *contract.Readiness, env string) *fleet.Query {
	t.Helper()
	c := &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "pay", Version: "1.0.0", Owner: contract.Owner{Team: "team-pay"}}, Readiness: r,
		Environments: []contract.Environment{{Name: "staging"}}}
	col := &fleet.Collection{
		Revisions: []fleet.RawRevision{{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Digest: "sha256:pay1"}},
		Targets: []fleet.RawTarget{{Scope: "prod", Kind: "k8s", Name: "pay", Service: "pay", Digest: "sha256:pay1", Compliance: fleet.StatusCompliant,
			Labels: map[string]string{fleet.TargetEnvironmentLabel: env}}},
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return fixedNow }}, fleet.NewMemorySource("oci", "oci", col))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

func claims(expires string, statuses ...string) *contract.Readiness {
	r := &contract.Readiness{Expires: expires}
	for i, s := range statuses {
		r.Claims = append(r.Claims, contract.ReadinessClaim{ID: fmt.Sprintf("c%d", i), Type: "url", Status: s, Evidence: fmt.Sprintf("https://e/%d", i), Weight: 10})
	}
	return r
}

func explainedReadiness(t *testing.T, q *fleet.Query) *fleet.ExplainReadiness {
	t.Helper()
	res, err := q.Explain("pay")
	if err != nil {
		t.Fatal(err)
	}
	ExplainReadinessCode(res)
	return res.Readiness
}

func TestExplainReadinessCodes(t *testing.T) {
	for _, tc := range []struct {
		name, code, fix, blocks string
		r                       *contract.Readiness
	}{
		{"passing", "", "", "[]", claims("2099-12-31", contract.StatusDone)},
		{"below", delivery.CodeReadinessBelowMinimum, fixReadinessMissing, "[production]", claims("2099-12-31", contract.StatusDone, contract.StatusNotDone)},
		{"expired", delivery.CodeReadinessBelowMinimum, fixReadinessExpired, "[production]", claims("2020-01-01", contract.StatusDone)},
		{"undeclared", delivery.CodeReadinessUnknown, fixReadinessUnknown, "[production]", nil},
		{"only deferred", delivery.CodeReadinessUnknown, fixReadinessUnknown, "[production]", claims("2099-12-31", contract.StatusDeferred)},
	} {
		r := explainedReadiness(t, readinessQuery(t, tc.r, "production"))
		if r.Code != tc.code || r.Fix != tc.fix || fmt.Sprint(r.Blocks) != tc.blocks || r.Message == "" {
			t.Errorf("%s: code %q fix %q blocks %v message %q", tc.name, r.Code, r.Fix, r.Blocks, r.Message)
		}
	}
	// Staging is no production promotion: nothing blocked, the code stays.
	if r := explainedReadiness(t, readinessQuery(t, nil, "staging")); r.Code != delivery.CodeReadinessUnknown || len(r.Blocks) != 0 {
		t.Errorf("staging only = %+v", r)
	}
	target, _ := readinessQuery(t, nil, "production").Explain("prod/k8s/pay")
	ExplainReadinessCode(target)
	if target.Readiness != nil {
		t.Errorf("a target explains no readiness: %+v", target.Readiness)
	}
}

// TestExplainReadinessUnreadableIsUnknown: no contract or no clock reads
// READINESS_UNKNOWN, never passing.
func TestExplainReadinessUnreadableIsUnknown(t *testing.T) {
	for _, res := range []*fleet.ExplainResult{
		{Readiness: &fleet.ExplainReadiness{}, Meta: fleet.Meta{AsOf: fixedNow}},
		{Readiness: &fleet.ExplainReadiness{Contract: &contract.Contract{Readiness: claims("2099-12-31", contract.StatusDone)}}},
	} {
		ExplainReadinessCode(res)
		if res.Readiness.Code != delivery.CodeReadinessUnknown {
			t.Errorf("unreadable = %+v", res.Readiness)
		}
	}
}

func TestExplainReadinessOverMCP(t *testing.T) {
	q := readinessQuery(t, claims("2099-12-31", contract.StatusDone, contract.StatusNotDone), "production")
	session := connectFleetServer(t, q, nil)
	m := explainCall(t, session, map[string]any{"subject": "pay"})
	r := m["readiness"].(map[string]any)
	if r["code"] != delivery.CodeReadinessBelowMinimum || r["fix"] != fixReadinessMissing || fmt.Sprint(r["blocks"]) != "[production]" || r["checks"] != nil {
		t.Fatalf("summary readiness = %v", r)
	}
	if missing := r["missing"].([]any); len(missing) != 1 || missing[0].(map[string]any)["evidence"] != "https://e/1" {
		t.Errorf("missing = %v", missing)
	}
	full := explainCall(t, session, map[string]any{"subject": "pay", "detail": "full"})["readiness"].(map[string]any)
	if checks, _ := full["checks"].([]any); len(checks) != 2 {
		t.Errorf("detail full checks = %v", full["checks"])
	}
}

// TestReadinessAttentionFiguresOverMCP (R15-fields): an agent reads a
// readiness item's score and minimum as the dashboard does, from the
// item's served fields, never from its reason's words.
func TestReadinessAttentionFiguresOverMCP(t *testing.T) {
	session := connectFleetServer(t, readinessQuery(t, claims("2099-12-31", contract.StatusDone, contract.StatusNotDone), "production"), nil)
	res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "pacto_fleet_attention", Arguments: map[string]any{}})
	if err != nil || res.IsError {
		t.Fatalf("attention: %v %s", err, contentText(res))
	}
	var m struct {
		Items []fleet.AttentionItem `json:"items"`
	}
	if err := json.Unmarshal([]byte(contentText(res)), &m); err != nil {
		t.Fatal(err)
	}
	for _, it := range m.Items {
		if it.Code == delivery.CodeReadinessBelowMinimum {
			if it.Score == nil || it.MinScore == nil || *it.Score != 50 || *it.MinScore != 100 {
				t.Fatalf("figures %v of %v", it.Score, it.MinScore)
			}
			return
		}
	}
	t.Fatalf("no readiness item in %+v", m.Items)
}
