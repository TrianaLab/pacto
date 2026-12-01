package fleet

import (
	"context"
	"fmt"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/contract"
)

// explainReadinessFleet is one service, pay, declaring r and the environments envs,
// running in a target labelled label (no target when label is "-").
func explainReadinessFleet(t *testing.T, r *contract.Readiness, label string, envs ...string) *Query {
	t.Helper()
	c := &contract.Contract{PactoVersion: "2.0", Service: contract.Service{Name: "pay", Version: "1.0.0", Owner: contract.Owner{Team: "team-pay"}}, Readiness: r}
	for _, e := range envs {
		c.Environments = append(c.Environments, contract.Environment{Name: e})
	}
	col := &Collection{Revisions: []RawRevision{{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Digest: "sha256:pay1"}}}
	if label != "-" {
		col.Targets = []RawTarget{{Scope: "prod", Kind: "k8s", Name: "pay", Service: "pay", Digest: "sha256:pay1", Compliance: StatusCompliant,
			EvidenceAt: ptrTime(fixedNow()), Labels: map[string]string{TargetEnvironmentLabel: label}}}
	}
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow}, NewMemorySource("oci", "oci", col))
	if err != nil {
		t.Fatal(err)
	}
	return NewQuery(snap)
}

func explainReadiness(t *testing.T, q *Query, subject string) *ExplainReadiness {
	t.Helper()
	res, err := q.Explain(subject)
	if err != nil {
		t.Fatal(err)
	}
	return res.Readiness
}

func TestExplainReadinessPassing(t *testing.T) {
	r := explainReadiness(t, explainReadinessFleet(t, readyContract(), "production"), "pay")
	if r == nil || !r.Declared || !r.Passing || r.Score != 100 || r.MinScore != 100 || r.Revision == "" || r.Contract == nil {
		t.Fatalf("readiness = %+v", r)
	}
	if len(r.Checks) != 1 || r.Checks[0] != (ReadinessEvidence{ID: "dash", Status: contract.StatusDone, Evidence: "https://x"}) || len(r.Missing) != 0 {
		t.Errorf("checks = %+v, missing = %+v", r.Checks, r.Missing)
	}
	if r.Code != "" || len(r.Blocks) != 0 {
		t.Errorf("pkg/fleet fills facts only: %+v", r)
	}
}

func TestExplainReadinessBelowMinimumNamesMissing(t *testing.T) {
	ready := &contract.Readiness{Expires: "2099-12-31", Claims: []contract.ReadinessClaim{
		{ID: "dash", Type: "url", Status: contract.StatusDone, Evidence: "https://x", Weight: 10},
		{ID: "load-test", Type: "url", Status: contract.StatusNotDone, Evidence: "https://lt", Weight: 10},
		{ID: "later", Type: "url", Status: contract.StatusDeferred, Evidence: "https://d", Weight: 10},
	}}
	r := explainReadiness(t, explainReadinessFleet(t, ready, "production"), "pay")
	if r.Passing || r.Score != 50 || r.Expired {
		t.Fatalf("readiness = %+v", r)
	}
	if len(r.Missing) != 1 || r.Missing[0].ID != "load-test" || r.Missing[0].Evidence != "https://lt" {
		t.Errorf("missing = %+v", r.Missing)
	}
	if len(r.Checks) != 3 || r.ChecksTotal != 3 {
		t.Errorf("checks = %+v (%d)", r.Checks, r.ChecksTotal)
	}
}

func TestExplainReadinessExpiredEvidence(t *testing.T) {
	ready := readyContract()
	ready.Expires = "2020-01-01"
	r := explainReadiness(t, explainReadinessFleet(t, ready, "production"), "pay")
	if !r.Expired || r.Passing || r.Expires != "2020-01-01" {
		t.Fatalf("readiness = %+v", r)
	}
	if len(r.Missing) != 1 || r.Missing[0].ID != "dash" {
		t.Errorf("an expired assessment misses every claim: %+v", r.Missing)
	}
}

func TestExplainReadinessUnreadableIsUnknown(t *testing.T) {
	r := explainReadiness(t, explainReadinessFleet(t, nil, "production"), "pay")
	if r == nil || r.Declared || r.Passing || r.Contract == nil {
		t.Fatalf("an undeclared readiness never reads passing: %+v", r)
	}
	tr, err := explainReadinessFleet(t, readyContract(), "production").Explain("prod/k8s/pay")
	if err != nil || tr.Readiness != nil {
		t.Errorf("a target explains no readiness: %+v %v", tr, err)
	}
}

func TestExplainReadinessBlocksProduction(t *testing.T) {
	r := explainReadiness(t, explainReadinessFleet(t, readyContract(), "prod-eu", "staging", "production", "staging"), "pay")
	if fmt.Sprint(r.Environments) != "[prod-eu production staging]" {
		t.Errorf("environments = %v", r.Environments)
	}
	if r := explainReadiness(t, explainReadinessFleet(t, readyContract(), "-"), "pay"); len(r.Environments) != 0 {
		t.Errorf("no target and none declared = %v", r.Environments)
	}
}

func TestExplainReadinessChecksBounded(t *testing.T) {
	ready := &contract.Readiness{Expires: "2099-12-31"}
	for i := range MaxDetailPreview + 1 {
		ready.Claims = append(ready.Claims, contract.ReadinessClaim{ID: fmt.Sprintf("c%03d", i), Type: "url", Status: contract.StatusNotDone, Evidence: "e", Weight: 1})
	}
	r := explainReadiness(t, explainReadinessFleet(t, ready, "production"), "pay")
	if len(r.Checks) != MaxDetailPreview || r.ChecksTotal != MaxDetailPreview+1 || len(r.Missing) != MaxDetailPreview || r.MissingTotal != MaxDetailPreview+1 {
		t.Errorf("checks %d/%d missing %d/%d", len(r.Checks), r.ChecksTotal, len(r.Missing), r.MissingTotal)
	}
}
