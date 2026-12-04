package delivery_test

import (
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

var provision = &delivery.JoinProvision{Environment: "pr-482", Offering: "oci://ghcr.io/acme/environment-vcluster@sha256:4b2a",
	OfferingDigest: "sha256:4b2a", Operation: "pacto-delivery/pr-482-provision-x"}

// TestClusterJoinProvisionCheck: a record names a provision exactly when
// its approver is provision:<operation>, and the provision names a DNS
// label environment and an operation.
func TestClusterJoinProvisionCheck(t *testing.T) {
	cases := []struct {
		name   string
		edit   func(*delivery.ClusterJoin)
		reject string
	}{
		{"provision", func(j *delivery.ClusterJoin) { j.Approver, j.Provision = "provision:pacto-delivery/op", provision }, ""},
		{"provision approver without provision", func(j *delivery.ClusterJoin) { j.Approver = "provision:pacto-delivery/op" }, "exactly when"},
		{"provision with a person approver", func(j *delivery.ClusterJoin) { j.Provision = provision }, "exactly when"},
		{"environment not a label", func(j *delivery.ClusterJoin) {
			j.Approver, j.Provision = "provision:op", &delivery.JoinProvision{Environment: "PR_482", Operation: "op"}
		}, "DNS label"},
		{"no operation", func(j *delivery.ClusterJoin) {
			j.Approver, j.Provision = "provision:op", &delivery.JoinProvision{Environment: "pr-482"}
		}, "DNS label and an operation"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			j := goodJoin(t)
			tc.edit(&j)
			err := j.Check()
			if (tc.reject == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), tc.reject)) {
				t.Fatalf("Check = %v, want %q", err, tc.reject)
			}
		})
	}
}

func envReport(env, phase, uid, key string, verified bool, at time.Time) fleet.RawProvisioning {
	r := fleet.RawProvisioning{Kind: "configuration", Name: fleet.EnvironmentUse, Environment: env, Phase: phase, Verified: verified, ObservedAt: at}
	if uid != "" {
		r.Cluster = &evidence.ProducedCluster{UID: uid, MemberKeyID: key, OIDCIssuer: "https://pr-482", KubeconfigSecret: "pacto-environments/pr-482-kubeconfig"}
	}
	return r
}

// TestProducedClusterWhy: only the newest verified Ready report of the
// environment naming the cluster and its key binds it.
func TestProducedClusterWhy(t *testing.T) {
	t0 := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	ready := string(evidence.PhaseReady)
	accepted := envReport("pr-482", ready, memberUID, "abc", true, t0)
	at := t0.Add(-time.Hour)
	accepted.AcceptedAt = &at
	cases := []struct {
		name    string
		reports []fleet.RawProvisioning
		want    string
	}{
		{"binds", []fleet.RawProvisioning{envReport("pr-482", ready, memberUID, "sha256:abc", true, t0)}, ""},
		{"none", nil, "no verified provisioning report"},
		{"unverified", []fleet.RawProvisioning{envReport("pr-482", ready, memberUID, "abc", false, t0)}, "no verified"},
		{"other environment", []fleet.RawProvisioning{envReport("pr-1", ready, memberUID, "abc", true, t0)}, "no verified"},
		{"not ready", []fleet.RawProvisioning{envReport("pr-482", "Provisioning", memberUID, "abc", true, t0)}, "not Ready"},
		{"no cluster", []fleet.RawProvisioning{envReport("pr-482", ready, "", "", true, t0)}, "names no cluster"},
		{"other cluster", []fleet.RawProvisioning{envReport("pr-482", ready, "other", "abc", true, t0)}, "names cluster other"},
		{"other key", []fleet.RawProvisioning{envReport("pr-482", ready, memberUID, "def", true, t0)}, "another member key"},
		{"newest decides", []fleet.RawProvisioning{accepted, envReport("pr-482", string(evidence.PhaseDeleting), memberUID, "abc", true, t0.Add(-time.Minute))}, "Deleting"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := delivery.ProducedClusterWhy(tc.reports, "pr-482", memberUID, "abc")
			if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
				t.Fatalf("ProducedClusterWhy = %q, want %q", got, tc.want)
			}
		})
	}
}

func producedMember(env string) delivery.ClusterJoinState {
	m := approvedMember(euUID, env)
	m.Approver, m.Provision = "provision:pacto-delivery/"+env+"-provision-x", &delivery.JoinProvision{Environment: env, Offering: "oci://o@sha256:1", Operation: "pacto-delivery/op"}
	return m
}

// TestMemberPlacementProvisioned: an environment the recorder joined a
// produced cluster for is placed on that member only, confirmed by its
// provision operation, even before it takes requests; a placement rule
// still wins, and the environment is read for even when the member
// advertises none.
func TestMemberPlacementProvisioned(t *testing.T) {
	states := append(members(), producedMember("pr-482"))
	p := delivery.MemberPlacement(nil, states, billing, "pr-482", nil)
	if placedUIDs(p) != "pr-482" || p.Source != delivery.PlacementProvisioned || p.ConfirmedBy != "provision:pacto-delivery/pr-482-provision-x" ||
		!strings.Contains(p.Placed[0].Evidence, "produced for environment pr-482 by oci://o@sha256:1") {
		t.Fatalf("%+v", p)
	}
	if p := delivery.MemberPlacement(nil, states, billing, "prod", nil); p.Source == delivery.PlacementProvisioned || strings.Contains(placedUIDs(p), "pr-482") {
		t.Fatalf("a produced member hosts only its environment: %+v", p)
	}
	noRequests := producedMember("pr-482")
	noRequests.Requests = nil
	// Placed before it takes requests: its environment's readiness holds it
	// (TestEnvironmentReadiness).
	if p := delivery.MemberPlacement(nil, []delivery.ClusterJoinState{noRequests}, billing, "pr-482", nil); len(p.Placed) != 1 || len(p.Unplaced) != 0 {
		t.Fatalf("a produced member that takes no requests yet is not placed: %+v", p)
	}
	policy := &delivery.PlacementPolicy{Rules: []delivery.PlacementRule{{Name: "r", Environments: []string{"*"}, ClusterUIDs: []string{euUID}}}}
	if p := delivery.MemberPlacement(policy, states, billing, "pr-482", nil); p.Source != delivery.PlacementFromPolicy {
		t.Fatalf("a placement rule wins: %+v", p)
	}
	if envs := delivery.MemberEnvironments(nil, []delivery.ClusterJoinState{producedMember("pr-482")}); strings.Join(envs, ",") != "pr-482" {
		t.Fatalf("environments to plan = %v", envs)
	}
}

// TestReadinessBelowMinimumNamesChecks: an environment is ready only once
// its member joined, its snapshot is fresh, it takes requests and its
// offering's readiness, if
// declared, passes; below the minimum names the checks, and anything not
// known is READINESS_UNKNOWN.
func TestReadinessBelowMinimumNamesChecks(t *testing.T) {
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	m := producedMember("pr-482")
	stale := m
	stale.Status = fleet.SourceStale
	noRequests := m
	noRequests.Requests = nil
	plain := &contract.Contract{}
	below := &contract.Contract{Readiness: &contract.Readiness{Expires: "2030-01-01", Claims: []contract.ReadinessClaim{
		{ID: "backups", Status: contract.StatusDone, Weight: 1}, {ID: "dr-drill", Status: contract.StatusNotDone, Weight: 1}}}}
	cases := []struct {
		name     string
		s        delivery.ClusterJoinState
		offering *contract.Contract
		result   delivery.Result
		code     string
		says     string
	}{
		{"ready", m, plain, delivery.Pass, "", "is ready"},
		{"not joined", approvedMember(euUID, "x"), plain, delivery.Unknown, delivery.CodeReadinessUnknown, "has not joined"},
		{"stale", stale, plain, delivery.Unknown, delivery.CodeReadinessUnknown, "not fresh"},
		{"no requests yet", noRequests, plain, delivery.Unknown, delivery.CodeReadinessUnknown, "does not take requests yet"},
		{"offering unread", m, nil, delivery.Unknown, delivery.CodeReadinessUnknown, "could not be read: down"},
		{"below minimum", m, below, delivery.Fail, delivery.CodeReadinessBelowMinimum, "dr-drill"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := delivery.EnvironmentReadiness(tc.s, tc.offering, "down", now)
			if v.Result != tc.result || v.Citation["code"] != tc.code || !strings.Contains(v.Message, tc.says) {
				t.Fatalf("%+v", v)
			}
		})
	}
}
