/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/go-logr/logr/funcr"
	"oras.land/oras-go/v2/registry/remote"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	dv1 "github.com/trianalab/pacto/integrations/kubernetes/v7/api/delivery/v1"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

const jpOffering = "oci://reg.example/acme/environment-vcluster@sha256:4b2a"

// jpEnv is a recorder over the peer env's registry, signing with rec.
type jpEnv struct {
	*peerEnv
	rec     ed25519.PrivateKey
	ops     []client.Object
	reports []fleet.RawProvisioning
	why     string
}

func newJPEnv(t *testing.T) *jpEnv {
	_, rec, _ := ed25519.GenerateKey(rand.Reader)
	return &jpEnv{peerEnv: newPeerEnv(t), rec: rec}
}

// op is the operation of env that concluded action with outcome at seq.
func (e *jpEnv) op(name, env, action string, outcome delivery.Outcome, seq int64) {
	o := &dv1.Operation{}
	o.Namespace, o.Name = "pacto-delivery", name
	o.Labels = map[string]string{delivery.EnvironmentOperationLabel: env}
	o.Spec.Environment, o.Spec.Type = env, delivery.TypeProvision
	o.Status.Outcome, o.Status.Seq = outcome, seq
	o.Status.Environment = &delivery.EnvironmentApplied{Action: action, Offering: jpOffering, OfferingDigest: "sha256:4b2a"}
	o.Status.Record = &delivery.RecordRef{Digest: "sha256:rec" + name, Seq: seq, Kind: "operation"}
	e.ops = append(e.ops, o)
}

func (e *jpEnv) report(env, phase string, p peer, key string) {
	r := fleet.RawProvisioning{Kind: "configuration", Name: fleet.EnvironmentUse, Environment: env, Phase: phase, Verified: true, ObservedAt: e.now}
	if key != "" {
		r.Cluster = &evidence.ProducedCluster{UID: p.uid, MemberKeyID: key, OIDCIssuer: "https://" + env, KubeconfigSecret: delivery.EnvironmentNamespaceOf(env) + "/" + env + "-kubeconfig"}
	}
	e.reports = append(e.reports, r)
}

func (e *jpEnv) provisioner(t *testing.T) *JoinProvisioner {
	t.Helper()
	der, _ := x509.MarshalPKIXPublicKey(e.rec.Public())
	verify, err := signing.TrustVerifier(delivery.TrustConfig{Keys: []delivery.TrustedKey{{Name: "recorder",
		PublicKey: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))}}})
	if err != nil {
		t.Fatal(err)
	}
	kp, _ := signing.FromPrivateKey(e.rec)
	return &JoinProvisioner{Client: fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(e.ops...).Build(), ClusterID: peerHub,
		Repository: e.path, Signer: signing.Keyed(kp, ""), Verify: verify, Policy: e.policy,
		Provisioned: func(context.Context) ([]fleet.RawProvisioning, string) { return e.reports, e.why },
		Now:         func() time.Time { return e.now }, Log: logr.Discard()}
}

// records are the join records of uid, opened unverified.
func (e *jpEnv) records(t *testing.T, uid string) []delivery.ClusterJoin {
	t.Helper()
	repo, _ := ocireferrer.Open(e.path, ocireferrer.Options{})
	fetched, _, _, err := (&deliveryrecord.Reader{}).ListClusterJoins(t.Context(), repo, uid)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]delivery.ClusterJoin, 0, len(fetched))
	for _, f := range fetched {
		st, _ := delivery.OpenClusterJoin(f.Bundle, func([]byte) error { return nil })
		out = append(out, st.Predicate)
	}
	return out
}

func pass(t *testing.T, j *JoinProvisioner) {
	t.Helper()
	if err := j.Pass(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// TestJoinProvisionerPushesOnMatch: once the newest create of pr-482
// concluded and its Ready report binds the self-signed candidate's key, the
// recorder approves it, naming the operation, environment and offering, and
// a later pass writes nothing more.
func TestJoinProvisionerPushesOnMatch(t *testing.T) {
	e := newJPEnv(t)
	p := newPeer(peerEU, "vcluster")
	e.publish(t, p, e.now)
	e.op("pr-482-provision-a", "pr-482", delivery.ProvisionCreate, delivery.Succeeded, 1)
	e.op("pr-482-provision-old", "pr-482", delivery.ProvisionCreate, delivery.Rejected, 0)
	e.report("pr-482", string(evidence.PhaseReady), p, p.join().KeyID)
	forger := &jpEnv{peerEnv: e.peerEnv, rec: newPeer(peerUS, "x").key, ops: e.ops}
	forged := forger.provisioner(t)
	forged.Now = func() time.Time { return e.now.Add(-time.Hour) }
	if err := forged.push(t.Context(), mustOpen(t, e.path), dv1.Operation{Spec: delivery.OperationSpec{Environment: "pr-482"}, Status: delivery.OperationStatus{Environment: &delivery.EnvironmentApplied{}}},
		delivery.ClusterJoin{Cluster: p.uid, KeyID: p.join().KeyID, PublicKey: p.join().PublicKey, Decision: delivery.JoinApprove}); err != nil {
		t.Fatal(err)
	}
	j := e.provisioner(t)
	pass(t, j)
	pass(t, j)
	recs := e.records(t, p.uid)
	if len(recs) != 2 {
		t.Fatalf("%d records: %+v", len(recs), recs)
	}
	r := recs[0]
	if r.Approver == "provision:/" {
		r = recs[1]
	}
	if r.Decision != delivery.JoinApprove || r.Approver != "provision:pacto-delivery/pr-482-provision-a" || r.Name != "pr-482" || r.KeyID != p.join().KeyID ||
		r.Provision.Environment != "pr-482" || r.Provision.Offering != jpOffering || r.Provision.Record != "sha256:recpr-482-provision-a" || r.Hub != peerHub {
		t.Fatalf("%+v %+v", r, r.Provision)
	}
}

// TestJoinProvisionerIgnoresUnsignedCandidate: a candidate its own key did
// not sign, one whose key is not the reported one, one with no snapshot,
// one a person decided and a report that is not Ready join nothing.
func TestJoinProvisionerIgnoresUnsignedCandidate(t *testing.T) {
	cases := map[string]func(t *testing.T, e *jpEnv, p peer){
		"another key signed it": func(t *testing.T, e *jpEnv, p peer) {
			e.publishWith(t, p, newPeer(peerUS, "x").key)
			e.report("pr-482", string(evidence.PhaseReady), p, p.join().KeyID)
		},
		"reported key differs": func(t *testing.T, e *jpEnv, p peer) {
			e.publish(t, p, e.now)
			e.report("pr-482", string(evidence.PhaseReady), p, newPeer(peerUS, "x").join().KeyID)
		},
		"no snapshot": func(t *testing.T, e *jpEnv, p peer) {
			e.publish(t, newPeer(peerUS, "other"), e.now)
			e.report("pr-482", string(evidence.PhaseReady), p, p.join().KeyID)
		},
		"a person decided": func(t *testing.T, e *jpEnv, p peer) {
			e.publish(t, p, e.now)
			e.decide(t, p, delivery.JoinRemove, "alice@acme.com")
			e.report("pr-482", string(evidence.PhaseReady), p, p.join().KeyID)
		},
		"not ready": func(t *testing.T, e *jpEnv, p peer) {
			e.publish(t, p, e.now)
			e.report("pr-482", "Provisioning", p, p.join().KeyID)
		},
		"reports unread": func(t *testing.T, e *jpEnv, p peer) {
			e.publish(t, p, e.now)
			e.report("pr-482", string(evidence.PhaseReady), p, p.join().KeyID)
			e.why = "the Evidence Server is down"
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			e := newJPEnv(t)
			p := newPeer(peerEU, "vcluster")
			e.op("pr-482-provision-a", "pr-482", delivery.ProvisionCreate, delivery.Succeeded, 1)
			setup(t, e, p)
			pass(t, e.provisioner(t))
			for _, r := range e.records(t, p.uid) {
				if r.Provision != nil {
					t.Fatalf("joined: %+v", r)
				}
			}
		})
	}
}

// TestJoinProvisionerSaysWhyItWaits: a create whose newest report is
// missing, not Ready or names no cluster joins nothing, and each pass says
// why, so a member that never joins is never silent.
func TestJoinProvisionerSaysWhyItWaits(t *testing.T) {
	for name, tc := range map[string]struct {
		phase string
		key   bool
		want  string
	}{
		"no report":  {want: "no verified provisioning report of environment pr-482"},
		"not ready":  {phase: "Provisioning", key: true, want: "the newest report of environment pr-482 is Provisioning, not Ready"},
		"no cluster": {phase: string(evidence.PhaseReady), want: "the newest report of environment pr-482 names no cluster"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newJPEnv(t)
			p := newPeer(peerEU, "vcluster")
			e.publish(t, p, e.now)
			e.op("pr-482-provision-a", "pr-482", delivery.ProvisionCreate, delivery.Succeeded, 1)
			if tc.phase != "" {
				key := ""
				if tc.key {
					key = p.join().KeyID
				}
				e.report("pr-482", tc.phase, p, key)
			}
			var logged []string
			j := e.provisioner(t)
			j.Log = funcr.New(func(_, args string) { logged = append(logged, args) }, funcr.Options{})
			pass(t, j)
			if len(logged) != 1 || !strings.Contains(logged[0], "automatic join waits") || !strings.Contains(logged[0], tc.want) {
				t.Fatalf("logged %q; want why %q", logged, tc.want)
			}
			if len(e.records(t, p.uid)) != 0 {
				t.Fatal("joined")
			}
		})
	}
}

// publishWith tags p's snapshot signed by key.
func (e *jpEnv) publishWith(t *testing.T, p peer, key ed25519.PrivateKey) {
	t.Helper()
	s := delivery.TargetSnapshot{Cluster: p.uid, AsOf: e.now.Format(time.RFC3339), Completeness: fleet.CompletenessComplete,
		Publisher: "pacto-system/pacto-operator-delivery-recorder", Join: p.join()}
	kp, _ := signing.FromPrivateKey(key)
	b, err := delivery.SignTargetSnapshot(t.Context(), signing.Keyed(kp, ""), delivery.NewTargetSnapshotStatement(s))
	if err != nil {
		t.Fatal(err)
	}
	repo, _ := ocireferrer.Open(e.path, ocireferrer.Options{})
	if _, err := deliveryrecord.PushTargetSnapshot(t.Context(), repo, p.uid, b); err != nil {
		t.Fatal(err)
	}
}

// TestJoinProvisionerRemovesAfterRetire: once the newest operation of the
// environment is a concluded delete and its report is Deleting, the member
// the recorder joined is removed, once.
func TestJoinProvisionerRemovesAfterRetire(t *testing.T) {
	e := newJPEnv(t)
	p := newPeer(peerEU, "vcluster")
	e.publish(t, p, e.now)
	e.publish(t, newPeer(peerHub, "hub"), e.now)
	e.op("pr-482-provision-a", "pr-482", delivery.ProvisionCreate, delivery.Succeeded, 1)
	e.report("pr-482", string(evidence.PhaseReady), p, p.join().KeyID)
	pass(t, e.provisioner(t))
	e.op("pr-482-provision-b", "pr-482", delivery.ProvisionDelete, delivery.Succeeded, 2)
	e.reports = nil
	e.report("pr-482", string(evidence.PhaseDeleting), p, "")
	j := e.provisioner(t)
	pass(t, j)
	pass(t, j)
	recs := e.records(t, p.uid)
	removes := 0
	for _, r := range recs {
		if r.Decision == delivery.JoinRemove {
			removes++
			if r.Approver != "provision:pacto-delivery/pr-482-provision-b" || r.KeyID != p.join().KeyID {
				t.Fatalf("%+v", r)
			}
		}
	}
	if len(recs) != 2 || removes != 1 {
		t.Fatalf("%+v", recs)
	}
}

// TestJoinProvisionerFailures: a list, registry or signer that fails is the
// pass's error; with no environment operation nothing is read.
func TestJoinProvisionerFailures(t *testing.T) {
	e := newJPEnv(t)
	j := e.provisioner(t)
	e.down.Store(true)
	if err := j.Pass(t.Context()); err != nil {
		t.Fatalf("no operation reads no registry: %v", err)
	}
	e.op("pr-482-provision-a", "pr-482", delivery.ProvisionCreate, delivery.Succeeded, 1)
	if err := e.provisioner(t).Pass(t.Context()); err == nil {
		t.Fatal("a registry that is down passed")
	}
	j.Client = interceptor.NewClient(fake.NewClientBuilder().WithScheme(newScheme()).Build(), interceptor.Funcs{
		List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
			return errors.New("apiserver down")
		}})
	if err := j.Pass(t.Context()); err == nil {
		t.Fatal("a failed list passed")
	}
	e.down.Store(false)
	p := newPeer(peerEU, "vcluster")
	e.publish(t, p, e.now)
	e.report("pr-482", string(evidence.PhaseReady), p, p.join().KeyID)
	j = e.provisioner(t)
	j.Signer = failingSigner{}
	if err := j.Pass(t.Context()); err == nil {
		t.Fatal("a signer that fails passed")
	}
	j.Repository = "127.0.0.1:1/x/../y"
	if err := j.Pass(t.Context()); err == nil {
		t.Fatal("a repository that cannot open passed")
	}
}

// TestJoinProvisionerStartStops: Start runs a pass and returns once its
// context ends, logging a failed pass.
func TestJoinProvisionerStartStops(t *testing.T) {
	e := newJPEnv(t)
	j := e.provisioner(t)
	j.Client = interceptor.NewClient(fake.NewClientBuilder().WithScheme(newScheme()).Build(), interceptor.Funcs{
		List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
			return errors.New("apiserver down")
		}})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := j.Start(ctx); err != nil {
		t.Fatal(err)
	}
}

// TestJoinProvisionerRegistryFaults: a join stream that cannot be listed or
// a record that cannot be pushed is the pass's error.
func TestJoinProvisionerRegistryFaults(t *testing.T) {
	for name, fault := range map[string]func(*http.Request) bool{
		"listing": func(r *http.Request) bool { return strings.Contains(r.URL.Path, "/referrers/") },
		"push":    func(r *http.Request) bool { return r.Method == http.MethodPut || r.Method == http.MethodPost },
	} {
		t.Run(name, func(t *testing.T) {
			e := newJPEnv(t)
			p := newPeer(peerEU, "vcluster")
			e.publish(t, p, e.now)
			e.op("pr-482-provision-a", "pr-482", delivery.ProvisionCreate, delivery.Succeeded, 1)
			e.report("pr-482", string(evidence.PhaseReady), p, p.join().KeyID)
			e.reg.fault = fault
			if err := e.provisioner(t).Pass(t.Context()); err == nil {
				t.Fatal("passed")
			}
		})
	}
}

func mustOpen(t *testing.T, path string) *remote.Repository {
	t.Helper()
	repo, err := ocireferrer.Open(path, ocireferrer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return repo
}
