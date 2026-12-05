package app

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/runtime"

	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

const offeringRef = "oci://reg.example/acme/environment-vcluster@sha256:4b2a000000000000000000000000000000000000000000000000000000000000"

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
// pr-482, the env's reader judging that join with rec.
func producedEnv(t *testing.T, m member) (*joinEnv, ProvisionedReader) {
	t.Helper()
	e := newPlanEnv(t)
	_, rec, _ := ed25519.GenerateKey(rand.Reader)
	e.publishTaking(t, m, e.clock, "prod")
	e.provisionJoin(t, m, "pr-482", rec)
	trust := &delivery.TrustConfig{Keys: []delivery.TrustedKey{{Name: "recorder", PublicKey: pemOf(t, rec)}}}
	return e, func(context.Context) (*delivery.TrustConfig, string) { return trust, "" }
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
	st := delivery.ClusterJoinState{UID: memberA, State: delivery.JoinApproved, Status: fleet.SourceAvailable, Requests: &delivery.JoinRequests{},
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

// TestHubProvisioned: the hub's publisher trust config gives the
// recorder's pin signer scoped to the hub's environment streams, read with
// no detection; a config with no pin signer, or none at all, says why.
func TestHubProvisioned(t *testing.T) {
	_, rec, _ := ed25519.GenerateKey(rand.Reader)
	read := func(data map[string]any) (*delivery.TrustConfig, string) {
		var objs []runtime.Object
		if data != nil {
			objs = append(objs, obj("v1", "ConfigMap", "pacto-delivery", delivery.PolicyConfigMap, map[string]any{"data": data}))
		}
		cluster, _, _ := deliveryFixture(t, "carol", nil, nil, objs...)
		return HubProvisioned(&Delivery{Dynamic: cluster.Dynamic, PolicyNamespace: "pacto-delivery"}, joinHub)(t.Context())
	}
	cfg, _ := json.Marshal(delivery.PublisherConfig{PinSigner: pemOf(t, rec)})
	trust, why := read(map[string]any{delivery.PublishersKey: string(cfg)})
	if why != "" || len(trust.Keys) != 1 || trust.Keys[0].Streams[0] != "environments/"+joinHub+"/*" || trust.Keys[0].Name != "hub-recorder" {
		t.Fatalf("%+v %q", trust, why)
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
	if trust, why := read(map[string]any{delivery.PublishersKey: string(cfg)}); why != "" || !slices.Equal(trust.RequirePostQuantum, []string{delivery.KindRecord}) {
		t.Fatalf("the hub recorder key dropped the requirePostQuantum rule: %+v %q", trust, why)
	}
	t.Setenv(TrustEnv, pq+"-gone")
	if _, why := read(map[string]any{delivery.PublishersKey: string(cfg)}); !strings.Contains(why, "delivery trust config could not be read") {
		t.Fatalf("an unreadable trust config: %q", why)
	}
	t.Setenv(TrustEnv, "")
	for name, c := range map[string]struct {
		data map[string]any
		want string
	}{
		"no pin signer": {map[string]any{delivery.PublishersKey: `{}`}, "names no recorder key"},
		"bad signer":    {map[string]any{delivery.PublishersKey: `{"pinSigner":"keys: []"}`}, "does not parse"},
		"no config map": {nil, "could not be read"},
	} {
		if _, why := read(c.data); !strings.Contains(why, c.want) {
			t.Errorf("%s: %q", name, why)
		}
	}
}
