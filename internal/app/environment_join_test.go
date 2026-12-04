package app

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/runtime"
	dynfake "k8s.io/client-go/dynamic/fake"

	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/detect"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/evidenceingest"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

const offeringRef = "oci://reg.example/acme/environment-vcluster@sha256:4b2a000000000000000000000000000000000000000000000000000000000000"

// readyReport is the adapter's verified Ready report of env naming m.
func readyReport(env string, m member) fleet.RawProvisioning {
	return fleet.RawProvisioning{Kind: "configuration", Name: fleet.EnvironmentUse, Environment: env, Phase: string(evidence.PhaseReady), Verified: true,
		ObservedAt: snapNow, Cluster: &evidence.ProducedCluster{UID: m.uid, MemberKeyID: m.join().KeyID, OIDCIssuer: "https://" + env,
			KubeconfigSecret: "pacto-environments/" + env + "-kubeconfig"}}
}

// provisionJoin pushes the record rec, the hub recorder, signs approving m
// for env.
func (e *joinEnv) provisionJoin(t *testing.T, m member, env string, rec ed25519.PrivateKey) {
	t.Helper()
	j := m.record(delivery.JoinApprove)
	j.Approver = delivery.ProvisionApprover + "pacto-delivery/" + env + "-provision-x"
	j.Provision = &delivery.JoinProvision{Environment: env, Offering: offeringRef, OfferingDigest: "sha256:4b2a", Operation: "pacto-delivery/" + env + "-provision-x"}
	kp, _ := signing.FromPrivateKey(rec)
	b, err := delivery.SignClusterJoin(t.Context(), signing.Keyed(kp, ""), delivery.NewClusterJoinStatement(j))
	if err != nil {
		t.Fatal(err)
	}
	e.pushRecord(t, m.uid, b, nil)
}

// producedEnv is a hub with no approver signer whose recorder joined m for
// pr-482, the env's reader judging that join with rec and the report.
func producedEnv(t *testing.T, m member) (*joinEnv, ProvisionedReader) {
	t.Helper()
	e := newPlanEnv(t)
	_, rec, _ := ed25519.GenerateKey(rand.Reader)
	e.publishTaking(t, m, e.clock, "prod")
	e.provisionJoin(t, m, "pr-482", rec)
	trust := &delivery.TrustConfig{Keys: []delivery.TrustedKey{{Name: "recorder", PublicKey: pemOf(t, rec)}}}
	return e, func(context.Context) (*delivery.TrustConfig, []fleet.RawProvisioning, string) {
		return trust, []fleet.RawProvisioning{readyReport("pr-482", m)}, ""
	}
}

// TestClusterJoinsCallersCarryRecordsTrust: the reader set on the options
// reaches the join read, through a resolve too, and the fleet's member
// carries the environment that produced it.
func TestClusterJoinsCallersCarryRecordsTrust(t *testing.T) {
	m := newMember(memberA, "vcluster")
	e, read := producedEnv(t, m)
	opts := e.opts()
	if st := stateOfUID(t, e.svc.ClusterJoins(t.Context(), opts), m.uid); st.State != delivery.JoinPending {
		t.Fatalf("with no reader the automatic join counted: %+v", st)
	}
	opts.Provisioned = read
	resolved := JoinOptions{Resolve: func(context.Context) (JoinOptions, error) { return opts, nil }}
	st := stateOfUID(t, e.svc.ClusterJoins(t.Context(), resolved), m.uid)
	if st.State != delivery.JoinApproved || st.Provision == nil || st.Provision.Environment != "pr-482" {
		t.Fatalf("%+v", st)
	}
	snap, err := e.svc.Fleet(t.Context(), FleetOptions{ClusterJoins: &opts, Now: func() time.Time { return e.clock }})
	if err != nil {
		t.Fatal(err)
	}
	var got *fleet.EnvironmentRef
	for _, c := range snap.Clusters {
		if c.ID == m.uid {
			got = c.ProducedBy
		}
	}
	if got == nil || got.Name != "pr-482" || got.Offering != offeringRef || got.Revision != "sha256:4b2a" {
		t.Fatalf("producedBy = %+v", got)
	}
	if mp := e.planOpts(); mp.Provisioned != nil || (MemberPlanOptions{Provisioned: read}).joins().Provisioned == nil {
		t.Fatal("member plan options do not carry the reader to their join read")
	}
}

// TestReadinessUnknownHoldsMemberRequest: a member produced for an
// environment whose offering cannot be read is held with
// READINESS_UNKNOWN, and no request is written to it.
func TestReadinessUnknownHoldsMemberRequest(t *testing.T) {
	m := newMember(memberA, "vcluster")
	e, read := producedEnv(t, m)
	e.svc.BundleStore = &testutil.MockBundleStore{PullFn: func(context.Context, string) (*contract.Bundle, error) { return nil, errors.New("registry down") }}
	opts := e.planOpts()
	opts.Provisioned = read
	req := delivery.Request{Service: "billing", Environment: "pr-482", To: planDigest}
	p := e.memberPlan(t, req, opts)
	got := memberOf(t, p, m.uid)
	if p.Placement.Source != delivery.PlacementProvisioned || got.State != delivery.MemberHeld || !strings.HasPrefix(got.Reason, delivery.CodeReadinessUnknown+": ") ||
		!strings.Contains(got.Reason, "registry down") {
		t.Fatalf("%+v %+v", p.Placement, got)
	}
	r := opRequest(m.uid, "alice@acme.com", planDigest)
	r.Environment = "pr-482"
	if _, _, err := e.svc.WriteOperationRequests(t.Context(), []delivery.OperationRequest{r}, e.keyless(t, "alice@acme.com"), opts); err == nil ||
		!strings.Contains(err.Error(), "is held: "+delivery.CodeReadinessUnknown) {
		t.Fatalf("a request was written to a held member: %v", err)
	}
	repo, _ := ocireferrer.Open(e.repo, ocireferrer.Options{})
	if recs, _, _ := (&deliveryrecord.Reader{}).ListOperationRequests(t.Context(), repo, m.uid); len(recs) != 0 {
		t.Fatalf("%d requests written", len(recs))
	}
}

// TestEnvironmentReadinessReadsOffering: the offering the provision names
// is pulled from the registry; one with no readiness lets the member take
// requests, one with no contract or no offering named holds it.
func TestEnvironmentReadinessReadsOffering(t *testing.T) {
	st := delivery.ClusterJoinState{UID: memberA, State: delivery.JoinApproved, Status: fleet.SourceAvailable,
		Provision: &delivery.JoinProvision{Environment: "pr-482", Offering: offeringRef, Operation: "op"}}
	cases := []struct {
		name   string
		pull   func(context.Context, string) (*contract.Bundle, error)
		edit   func(*delivery.ClusterJoinState)
		result delivery.Result
		says   string
	}{
		{"ready", func(_ context.Context, ref string) (*contract.Bundle, error) {
			if strings.HasPrefix(ref, "oci://") {
				return nil, errors.New("asked with the scheme")
			}
			return &contract.Bundle{Contract: &contract.Contract{}}, nil
		}, nil, delivery.Pass, "is ready"},
		{"no contract", func(context.Context, string) (*contract.Bundle, error) { return &contract.Bundle{}, nil }, nil, delivery.Unknown, "holds no contract"},
		{"no offering", nil, func(s *delivery.ClusterJoinState) {
			s.Provision = &delivery.JoinProvision{Environment: "pr-482", Operation: "op"}
		},
			delivery.Unknown, "names no offering"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := &Service{BundleStore: &testutil.MockBundleStore{PullFn: tc.pull}}
			in := st
			if tc.edit != nil {
				tc.edit(&in)
			}
			if v := s.environmentReadiness(t.Context(), in, snapNow); v.Result != tc.result || !strings.Contains(v.Message, tc.says) {
				t.Fatalf("%+v", v)
			}
		})
	}
}

// hubSnapshot is the hub's own snapshot: its recorder key and, when set,
// an evidence section of body.
func hubSnapshot(t *testing.T, hub member, rec ed25519.PrivateKey, body []byte) delivery.TargetSnapshot {
	s := ledgerSnapshot(joinHub, snapNow)
	s.Join = hub.join()
	s.Join.RecorderKey = &delivery.TrustedKey{Name: "recorder", PublicKey: pemOf(t, rec), Streams: []string{"*/*/*"}}
	s.Evidence = body
	return s
}

func provisioningBody(t *testing.T, m member) []byte {
	t.Helper()
	b, err := json.Marshal(evidenceingest.TargetsResponse{SchemaVersion: evidenceingest.TargetsSchemaVersionCluster, GeneratedAt: snapNow,
		Health: evidenceingest.SourceHealth{Status: evidenceingest.HealthReady}, Targets: []evidenceingest.TargetDTO{},
		Provisioning: []evidenceingest.ProvisioningDTO{{Subject: "s", Service: "payments", ContractRef: "oci://reg.example/acme/payments@sha256:" + strings.Repeat("c", 64),
			Producer: "adapter", Kind: "configuration", Name: fleet.EnvironmentUse, Environment: "pr-482", Phase: string(evidence.PhaseReady), Outcome: "Observed",
			EvidenceAt: snapNow, AcceptedAt: snapNow, Cluster: readyReport("pr-482", m).Cluster}}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestHubProvisioned: the hub's own snapshot, verified under the key its
// detection advertises, gives the recorder key scoped to the hub's
// environment streams and the reports its evidence section carries; any
// gap says why.
func TestHubProvisioned(t *testing.T) {
	e := newJoinEnv(t, capabilities.ReferrersNative)
	m := newMember(memberA, "vcluster")
	hub := newMember(joinHub, "hub")
	_, rec, _ := ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(hub.key.Public())
	key := base64.StdEncoding.EncodeToString(der)
	pushAt(t, e.repo, hub.key, joinHub, hubSnapshot(t, hub, rec, provisioningBody(t, m)))
	now := func() time.Time { return detectedNow }
	dyn := func(inst *detect.Installation) *dynfake.FakeDynamicClient {
		cm := detectedTargets(t, "", detectedNow)
		b, _ := json.Marshal(detect.Result{SchemaVersion: detect.SchemaVersion, AsOf: detectedNow, Cluster: joinHub, Installation: inst})
		cm.Object["data"] = map[string]any{detect.ConfigMapKey: string(b)}
		return dynfake.NewSimpleDynamicClient(runtime.NewScheme(), cm)
	}
	trust, reports, why := HubProvisioned(dyn(&detect.Installation{Registry: "r", SnapshotKey: key}), "k8s:pacto/det", joinHub, e.repo, now)(t.Context())
	if why != "" || len(trust.Keys) != 1 || trust.Keys[0].Streams[0] != "environments/"+joinHub+"/*" || len(reports) != 1 || reports[0].Cluster.UID != m.uid {
		t.Fatalf("%+v %+v %q", trust, reports, why)
	}
	// The recorder key keeps the delivery trust config's requirePostQuantum
	// rule, and a trust config that cannot be read uses nothing.
	pq := filepath.Join(t.TempDir(), "trust.yaml")
	pqKey, _ := delivery.PublicKeyPEM(rec.Public())
	pqRaw, _ := json.Marshal(delivery.TrustConfig{RequirePostQuantum: []string{delivery.KindRecord}, Keys: []delivery.TrustedKey{{PublicKey: pqKey}}})
	if err := os.WriteFile(pq, pqRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(TrustEnv, pq)
	if trust, _, why := HubProvisioned(dyn(&detect.Installation{Registry: "r", SnapshotKey: key}), "k8s:pacto/det", joinHub, e.repo, now)(t.Context()); why != "" || !slices.Equal(trust.RequirePostQuantum, []string{delivery.KindRecord}) {
		t.Fatalf("the hub recorder key dropped the requirePostQuantum rule: %+v %q", trust, why)
	}
	t.Setenv(TrustEnv, pq+"-gone")
	if _, _, why := HubProvisioned(dyn(&detect.Installation{Registry: "r", SnapshotKey: key}), "k8s:pacto/det", joinHub, e.repo, now)(t.Context()); !strings.Contains(why, "delivery trust config could not be read") {
		t.Fatalf("an unreadable trust config: %q", why)
	}
	t.Setenv(TrustEnv, "")
	for name, c := range map[string]struct {
		dyn  *dynfake.FakeDynamicClient
		repo string
		want string
	}{
		"no installation key": {dyn(&detect.Installation{Registry: "r"}), e.repo, "names no installation key"},
		"no detection":        {dynfake.NewSimpleDynamicClient(runtime.NewScheme()), e.repo, "detection could not be read"},
		"no snapshot":         {dyn(&detect.Installation{Registry: "r", SnapshotKey: key}), e.repo + "-gone", "snapshot could not be read"},
	} {
		if _, _, why := HubProvisioned(c.dyn, "k8s:pacto/det", joinHub, c.repo, now)(t.Context()); !strings.Contains(why, c.want) {
			t.Errorf("%s: %q", name, why)
		}
	}
}

// TestHubProvisionedOfRefuses: a snapshot another key signed, one with no
// recorder key, no evidence or evidence Pacto cannot read is not used.
func TestHubProvisionedOfRefuses(t *testing.T) {
	e := newJoinEnv(t, capabilities.ReferrersNative)
	hub, other := newMember(joinHub, "hub"), newMember(memberB, "x")
	_, rec, _ := ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(hub.key.Public())
	key := base64.StdEncoding.EncodeToString(der)
	bundle := func(signer ed25519.PrivateKey, s delivery.TargetSnapshot) []byte {
		pushAt(t, e.repo, signer, joinHub, s)
		repo, _ := ocireferrer.Open(e.repo, ocireferrer.Options{})
		b, _, err := deliveryrecord.FetchTargetSnapshot(t.Context(), repo, delivery.TargetSnapshotTagPrefix+joinHub)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	noKey := hubSnapshot(t, hub, rec, []byte("{}"))
	noKey.Join.RecorderKey = nil
	for name, c := range map[string]struct {
		b    []byte
		want string
	}{
		"another key":  {bundle(other.key, hubSnapshot(t, hub, rec, []byte("{}"))), "was not used"},
		"no recorder":  {bundle(hub.key, noKey), "names no recorder key"},
		"no evidence":  {bundle(hub.key, hubSnapshot(t, hub, rec, nil)), "carries no provisioning reports"},
		"bad evidence": {bundle(hub.key, hubSnapshot(t, hub, rec, []byte(`{"schemaVersion":"0"}`))), "were not used"},
	} {
		if _, _, why := hubProvisionedOf(c.b, joinHub, key, nil); !strings.Contains(why, c.want) {
			t.Errorf("%s: %q", name, why)
		}
	}
}
