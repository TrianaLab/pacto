package deliveryrecord

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer/capabilities"
)

// provisionEnv is a hub whose recorder signs automatic joins with rec and
// whose adapter reports reports.
type provisionEnv struct {
	*joinsEnv
	rec     ed25519.PrivateKey
	reports []fleet.RawProvisioning
	why     string
}

func newProvisionEnv(t *testing.T) *provisionEnv {
	_, rec, _ := ed25519.GenerateKey(rand.Reader)
	return &provisionEnv{joinsEnv: newJoinsEnv(t, capabilities.ReferrersNative), rec: rec}
}

func (e *provisionEnv) in() JoinRead {
	in := e.joinsEnv.in()
	der, _ := x509.MarshalPKIXPublicKey(e.rec.Public())
	trust := &delivery.TrustConfig{Keys: []delivery.TrustedKey{{Name: "recorder", PublicKey: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))}}}
	in.Provisioned = func(context.Context) (*delivery.TrustConfig, []fleet.RawProvisioning, string) {
		return trust, e.reports, e.why
	}
	return in
}

// report is the adapter's Ready report of env naming m's cluster and key.
func report(env string, m jMember, key string) fleet.RawProvisioning {
	return fleet.RawProvisioning{Kind: "configuration", Name: fleet.EnvironmentUse, Environment: env, Phase: string(evidence.PhaseReady), Verified: true, ObservedAt: jNow,
		Cluster: &evidence.ProducedCluster{UID: m.uid, MemberKeyID: key, OIDCIssuer: "https://" + env, KubeconfigSecret: "pacto-environments/" + env + "-kubeconfig"}}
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

// TestProvisionJoinCountedOnHubWithoutSigners: the recorder's join of the
// cluster the report binds counts with no approver signer and no review,
// names provision:<operation> and the environment.
func TestProvisionJoinCountedOnHubWithoutSigners(t *testing.T) {
	e := newProvisionEnv(t)
	m := newJMember(jA, "vcluster")
	e.reports = []fleet.RawProvisioning{report("pr-482", m, m.join().KeyID)}
	in := e.in()
	in.PolicyWhy, in.Authorize = "this hub accepts no signed approvals", nil
	st := e.joined(t, m, in)
	if st.State != delivery.JoinApproved || st.Approver != "provision:pacto-delivery/pr-482-provision-x" || st.Provision == nil ||
		st.Provision.Environment != "pr-482" || st.Name != "vcluster" {
		t.Fatalf("%+v", st)
	}
}

// TestProvisionJoinNeedsReportedKey: a candidate with the reported uid but
// another key, a report that is not verified, and a record another key
// signed are never joined.
func TestProvisionJoinNeedsReportedKey(t *testing.T) {
	m := newJMember(jA, "vcluster")
	other := newJMember(jA, "vcluster")
	cases := map[string]func(*provisionEnv){
		"other key": func(e *provisionEnv) { e.reports = []fleet.RawProvisioning{report("pr-482", m, other.join().KeyID)} },
		"unverified": func(e *provisionEnv) {
			r := report("pr-482", m, m.join().KeyID)
			r.Verified = false
			e.reports = []fleet.RawProvisioning{r}
		},
		"no trust": func(e *provisionEnv) { e.why = "the hub's snapshot names no recorder key" },
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			e := newProvisionEnv(t)
			edit(e)
			if st := e.joined(t, m, e.in()); st.State != delivery.JoinPending || !strings.Contains(st.Reason, "an automatic join was not counted") {
				t.Fatalf("%+v", st)
			}
		})
	}
	t.Run("signed by another key", func(t *testing.T) {
		e := newProvisionEnv(t)
		e.reports = []fleet.RawProvisioning{report("pr-482", m, m.join().KeyID)}
		e.publish(t, m, m.uid, m.uid, m.key, jNow)
		e.provisionJoin(t, m, "pr-482", delivery.JoinApprove, 0, other.key)
		if st := jState(t, e.read(t, e.in()), m.uid); st.State != delivery.JoinPending {
			t.Fatalf("%+v", st)
		}
	})
	t.Run("no reader", func(t *testing.T) {
		e := newProvisionEnv(t)
		l := func() delivery.ClusterJoinList {
			e.publish(t, m, m.uid, m.uid, m.key, jNow)
			e.provisionJoin(t, m, "pr-482", delivery.JoinApprove, 0, e.rec)
			return e.read(t, e.joinsEnv.in())
		}()
		if st := jState(t, l, m.uid); st.State != delivery.JoinPending || !says(l, "automatic joins of 1 cluster") || l.Completeness != fleet.CompletenessPartial {
			t.Fatalf("%+v %+v", st, l)
		}
	})
}

// TestProvisionJoinRejectsOtherEnvironment: a join naming pr-2 is not
// counted when the report naming the cluster is about pr-482.
func TestProvisionJoinRejectsOtherEnvironment(t *testing.T) {
	e := newProvisionEnv(t)
	m := newJMember(jA, "vcluster")
	e.reports = []fleet.RawProvisioning{report("pr-482", m, m.join().KeyID)}
	e.publish(t, m, m.uid, m.uid, m.key, jNow)
	e.provisionJoin(t, m, "pr-2", delivery.JoinApprove, 0, e.rec)
	if st := jState(t, e.read(t, e.in()), m.uid); st.State != delivery.JoinPending || !strings.Contains(st.Reason, "environment pr-2") {
		t.Fatalf("%+v", st)
	}
}

// TestProvisionJoinNotCountedWithoutProvisionRecord: with no report of the
// environment the recorder's join is not counted; once its retirement
// removes the member, the removal counts with no report.
func TestProvisionJoinNotCountedWithoutProvisionRecord(t *testing.T) {
	e := newProvisionEnv(t)
	m := newJMember(jA, "vcluster")
	if st := e.joined(t, m, e.in()); st.State != delivery.JoinPending || !strings.Contains(st.Reason, "no verified provisioning report") {
		t.Fatalf("%+v", st)
	}
	e.provisionJoin(t, m, "pr-482", delivery.JoinRemove, 1, e.rec)
	if st := jState(t, e.read(t, e.in()), m.uid); st.State != delivery.JoinRemoved || st.Provision == nil {
		t.Fatalf("%+v", st)
	}
}

// TestPersonRemoveWinsOverProvisionJoin: a person's later removal wins over
// the recorder's join, and another hub's automatic join counts there only.
func TestPersonRemoveWinsOverProvisionJoin(t *testing.T) {
	e := newProvisionEnv(t)
	m := newJMember(jA, "vcluster")
	e.reports = []fleet.RawProvisioning{report("pr-482", m, m.join().KeyID)}
	if st := e.joined(t, m, e.in()); st.State != delivery.JoinApproved {
		t.Fatalf("%+v", st)
	}
	e.decide(t, m.record(jHub, "alice", delivery.JoinRemove, 5))
	if st := jState(t, e.read(t, e.in()), m.uid); st.State != delivery.JoinRemoved || st.Approver != "oidc:alice@acme.com" {
		t.Fatalf("%+v", st)
	}
	o := newProvisionEnv(t)
	o.reports = e.reports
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
	in.Provisioned = func(context.Context) (*delivery.TrustConfig, []fleet.RawProvisioning, string) {
		calls++
		return &delivery.TrustConfig{Keys: []delivery.TrustedKey{{Name: "bad", PublicKey: "not pem"}}}, nil, ""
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
	in.Provisioned = func(context.Context) (*delivery.TrustConfig, []fleet.RawProvisioning, string) { return nil, nil, "" }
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
