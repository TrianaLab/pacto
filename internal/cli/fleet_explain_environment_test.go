package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// environmentFleet is pay 1.0.0 declaring the temporary environment pr-482
// on an offering, running there with no provider report.
func environmentFleet(t *testing.T) *fleet.Query {
	t.Helper()
	now := time.Date(2026, 7, 29, 12, 0, 0, 0, time.UTC)
	c := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "pay", Version: "1.0.0"},
		Environments: []contract.Environment{{Name: "pr-482", Lifetime: contract.EnvironmentTemporary,
			Offering: &contract.EnvironmentOffering{Ref: "oci://x/env-vcluster", Compatibility: "^1.0.0"}}}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }}, fleet.NewMemorySource("oci", "oci", &fleet.Collection{
		Revisions: []fleet.RawRevision{{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Digest: "sha256:pay1"}},
		Targets: []fleet.RawTarget{{Scope: "pay", Kind: "k8s", Name: "pay", Service: "pay", Digest: "sha256:pay1", Compliance: fleet.StatusCompliant,
			Labels: map[string]string{fleet.TargetEnvironmentLabel: "pr-482"}}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

const explainEnvironmentGolden = `environment pr-482: unknown
  [READINESS_UNKNOWN] no provisioner reported this environment
  declared        pay 1.0.0, temporary, offering oci://x/env-vcluster ^1.0.0 by not checked
  provisioning    Unknown
  join            unknown, cluster -
  targets         1 visible, 0 hidden
`

func TestFleetExplainEnvironment(t *testing.T) {
	out, err := runExplain(t, environmentFleet(t), "environment/pr-482")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, explainEnvironmentGolden) || !strings.Contains(out, "services        1 (pay)") {
		t.Errorf("fleet explain environment/pr-482 =\n%s\nwant prefix\n%s", out, explainEnvironmentGolden)
	}
	raw, err := runExplain(t, environmentFleet(t), "pr-482", "--kind", "environment", "--output-format", "json")
	if err != nil {
		t.Fatal(err)
	}
	var res fleet.ExplainResult
	if err := json.Unmarshal([]byte(raw), &res); err != nil || res.Environment == nil || res.Related == nil || res.Meta.AsOf.IsZero() {
		t.Errorf("json = %v %s", err, raw)
	}
}

func TestPrintExplainEnvironmentJoined(t *testing.T) {
	var b strings.Builder
	printExplainEnvironment(&b, &fleet.EnvironmentDetailData{
		Offering: &fleet.EntityRef{Label: "environment-cluster"}, Join: fleet.JoinJoined, Cluster: &fleet.ClusterSummary{Name: "pr-482"},
		Provisioning: &fleet.ProvisioningStatus{Phase: "Ready"}, Running: 2, Hidden: 1,
	})
	want := "  offering        environment-cluster\n  provisioning    Ready\n  join            joined, cluster pr-482\n  targets         2 visible, 1 hidden\n"
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}
