package deliveryrecord

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer/capabilities"
)

// provisionEnv is a hub whose recorder signs automatic joins with rec.
type provisionEnv struct {
	*joinsEnv
	rec ed25519.PrivateKey
	why string
}

func newProvisionEnv(t *testing.T) *provisionEnv {
	_, rec, _ := ed25519.GenerateKey(rand.Reader)
	return &provisionEnv{joinsEnv: newJoinsEnv(t, capabilities.ReferrersNative), rec: rec}
}

func (e *provisionEnv) in() JoinRead {
	in := e.joinsEnv.in()
	der, _ := x509.MarshalPKIXPublicKey(e.rec.Public())
	trust := &delivery.TrustConfig{Keys: []delivery.TrustedKey{{Name: "recorder", PublicKey: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))}}}
	in.Provisioned = func(context.Context) (*delivery.TrustConfig, string) { return trust, e.why }
	return in
}

// provisionJoin pushes the recorder's record deciding dec on m for env, at
// minute min, signed by key.
func (e *provisionEnv) provisionJoin(t *testing.T, m jMember, env string, dec delivery.JoinDecision, min int, key ed25519.PrivateKey) {
	t.Helper()
	j := m.record(jHub, "", dec, min)
	j.Approver = delivery.ProvisionApprover + "pacto-delivery/" + env + "-provision-x"
	j.Provision = &delivery.JoinProvision{Environment: env, Offering: "oci://o@sha256:1", OfferingDigest: "sha256:1", Operation: "pacto-delivery/" + env + "-provision-x"}
	b, err := delivery.SignClusterJoin(t.Context(), edSigner(key), delivery.NewClusterJoinStatement(j))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := PushClusterJoin(t.Context(), e.repo, b); err != nil {
		t.Fatal(err)
	}
}

// joined is m's state after the recorder approved it for pr-482.
func (e *provisionEnv) joined(t *testing.T, m jMember, in JoinRead) delivery.ClusterJoinState {
	t.Helper()
	e.publish(t, m, m.uid, m.uid, m.key, jNow)
	e.provisionJoin(t, m, "pr-482", delivery.JoinApprove, 0, e.rec)
	return jState(t, e.read(t, in), m.uid)
}

// TestProvisionJoinCountedOnHubWithoutSigners: the recorder's join counts
// with no approver signer, no review and no provisioning report, names
// provision:<operation> and the environment.
func TestProvisionJoinCountedOnHubWithoutSigners(t *testing.T) {
	e := newProvisionEnv(t)
	m := newJMember(jA, "vcluster")
	in := e.in()
	in.PolicyWhy, in.Authorize = "this hub accepts no signed approvals", nil
	st := e.joined(t, m, in)
	if st.State != delivery.JoinApproved || st.Approver != "provision:pacto-delivery/pr-482-provision-x" || st.Provision == nil ||
		st.Provision.Environment != "pr-482" || st.Name != "vcluster" {
		t.Fatalf("%+v", st)
	}
}

// TestProvisionJoinBindsKey: the recorder's approval binds the key
// fingerprint it approves, so a member whose snapshot now names another key
// is pending again until it is approved again; a record with no trust to
// read, another key's signature or no reader never joins.
func TestProvisionJoinBindsKey(t *testing.T) {
	m := newJMember(jA, "vcluster")
	other := newJMember(jA, "vcluster")
	t.Run("key changed", func(t *testing.T) {
		e := newProvisionEnv(t)
		if st := e.joined(t, m, e.in()); st.State != delivery.JoinApproved {
			t.Fatalf("%+v", st)
		}
		e.publish(t, other, m.uid, m.uid, other.key, jNow.Add(time.Minute))
		if st := jState(t, e.read(t, e.in()), m.uid); st.State != delivery.JoinPending || !strings.Contains(st.Reason, "the key changed") {
			t.Fatalf("%+v", st)
		}
	})
	t.Run("no trust", func(t *testing.T) {
		e := newProvisionEnv(t)
		e.why = "the installation names no recorder key"
		if st := e.joined(t, m, e.in()); st.State != delivery.JoinPending || !strings.Contains(st.Reason, "an automatic join was not counted") {
			t.Fatalf("%+v", st)
		}
	})
	t.Run("signed by another key", func(t *testing.T) {
		e := newProvisionEnv(t)
		e.publish(t, m, m.uid, m.uid, m.key, jNow)
		e.provisionJoin(t, m, "pr-482", delivery.JoinApprove, 0, other.key)
		if st := jState(t, e.read(t, e.in()), m.uid); st.State != delivery.JoinPending {
			t.Fatalf("%+v", st)
		}
	})
	t.Run("no reader", func(t *testing.T) {
		e := newProvisionEnv(t)
		e.publish(t, m, m.uid, m.uid, m.key, jNow)
		e.provisionJoin(t, m, "pr-482", delivery.JoinApprove, 0, e.rec)
		l := e.read(t, e.joinsEnv.in())
		if st := jState(t, l, m.uid); st.State != delivery.JoinPending || !says(l, "automatic joins of 1 cluster") || l.Completeness != fleet.CompletenessPartial {
			t.Fatalf("%+v %+v", st, l)
		}
	})
	t.Run("removal", func(t *testing.T) {
		e := newProvisionEnv(t)
		e.joined(t, m, e.in())
		e.provisionJoin(t, m, "pr-482", delivery.JoinRemove, 1, e.rec)
		if st := jState(t, e.read(t, e.in()), m.uid); st.State != delivery.JoinRemoved || st.Provision == nil {
			t.Fatalf("%+v", st)
		}
	})
}

// TestPersonRemoveWinsOverProvisionJoin: a person's later removal wins over
// the recorder's join, and another hub's automatic join counts there only.
func TestPersonRemoveWinsOverProvisionJoin(t *testing.T) {
	e := newProvisionEnv(t)
	m := newJMember(jA, "vcluster")
	if st := e.joined(t, m, e.in()); st.State != delivery.JoinApproved {
		t.Fatalf("%+v", st)
	}
	e.decide(t, m.record(jHub, "alice", delivery.JoinRemove, 5))
	if st := jState(t, e.read(t, e.in()), m.uid); st.State != delivery.JoinRemoved || st.Approver != "oidc:alice@acme.com" {
		t.Fatalf("%+v", st)
	}
	o := newProvisionEnv(t)
	j := m.record("other-hub", "", delivery.JoinApprove, 0)
	j.Approver, j.Provision = "provision:op", &delivery.JoinProvision{Environment: "pr-482", Operation: "op"}
	b, _ := delivery.SignClusterJoin(t.Context(), edSigner(o.rec), delivery.NewClusterJoinStatement(j))
	o.publish(t, m, m.uid, m.uid, m.key, jNow)
	if _, _, err := PushClusterJoin(t.Context(), o.repo, b); err != nil {
		t.Fatal(err)
	}
	if l := o.read(t, o.in()); jState(t, l, m.uid).State != delivery.JoinPending || l.OtherHubs != 1 {
		t.Fatalf("%+v", l)
	}
}

// TestProvisionedReadOnce: the reader is asked once per read, and a trust
// it cannot build says why.
func TestProvisionedReadOnce(t *testing.T) {
	e := newProvisionEnv(t)
	calls := 0
	in := e.in()
	in.Provisioned = func(context.Context) (*delivery.TrustConfig, string) {
		calls++
		return &delivery.TrustConfig{Keys: []delivery.TrustedKey{{Name: "bad", PublicKey: "not pem"}}}, ""
	}
	a, b := newJMember(jA, "a"), newJMember(jB, "b")
	for _, m := range []jMember{a, b} {
		e.publish(t, m, m.uid, m.uid, m.key, jNow)
		e.provisionJoin(t, m, "pr-482", delivery.JoinApprove, 0, e.rec)
	}
	l := e.read(t, in)
	if calls != 1 || !strings.Contains(jState(t, l, jA).Reason, "the recorder key cannot verify") {
		t.Fatalf("%d %+v", calls, l)
	}
	in.Provisioned = func(context.Context) (*delivery.TrustConfig, string) { return nil, "" }
	if l := e.read(t, in); !strings.Contains(jState(t, l, jA).Reason, "no recorder key is known") {
		t.Fatalf("%+v", l)
	}
}

// TestProvisionOfUnreadable: a bundle that is no join record names no
// provision, so it takes the person's path and is refused there.
func TestProvisionOfUnreadable(t *testing.T) {
	if provisionOf([]byte("not a bundle")) != nil {
		t.Fatal("an unreadable bundle named a provision")
	}
}
