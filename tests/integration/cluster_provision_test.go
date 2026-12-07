//go:build integration

package integration

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v4/pkg/detect"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/evidenceingest"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

const (
	provHub    = "11111111-2222-4333-8444-555555555555"
	provMember = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
	provEnv    = "pr-482"
	provOp     = "pacto-delivery/pr-482-provision-x"
	provOffer  = "oci://reg.example/acme/environment-vcluster@sha256:4b2a000000000000000000000000000000000000000000000000000000000000"
)

// TestClusterListShowsProvisionedMember: pacto cluster list, against a hub
// with no approver signer whose recorder, the pin signer its publishers.json
// names, pushed the join of the cluster an environment offering produced,
// shows that member approved by
// provision:<operation> and the environment it was produced for.
func TestClusterListShowsProvisionedMember(t *testing.T) {
	srv := httptest.NewServer(testutil.NewReferrersRegistry(testutil.ReferrersOptions{TagsLink: true}))
	t.Cleanup(srv.Close)
	registry := strings.TrimPrefix(srv.URL, "http://") + "/acme"
	repoPath := registry + "/" + delivery.TargetSnapshotRepository
	repo, err := ocireferrer.Open(repoPath, ocireferrer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	_, hubKey, _ := ed25519.GenerateKey(rand.Reader)
	_, memberKey, _ := ed25519.GenerateKey(rand.Reader)
	_, recKey, _ := ed25519.GenerateKey(rand.Reader)
	memberJoin := snapshotJoin(memberKey, "vcluster")

	// The member's own snapshot, and the hub's: its recorder key and the
	// adapter's Ready report naming the member's uid and key.
	pushSnapshot(t, repo, memberKey, delivery.TargetSnapshot{Cluster: provMember, AsOf: now.Format(time.RFC3339), Completeness: fleet.CompletenessComplete,
		Publisher: "pacto-system/pacto-operator-delivery-recorder", Join: memberJoin})
	recPEM, err := delivery.PublicKeyPEM(recKey.Public())
	if err != nil {
		t.Fatal(err)
	}
	hubJoin := snapshotJoin(hubKey, "hub")
	hubJoin.RecorderKey = &delivery.TrustedKey{Name: "recorder", PublicKey: recPEM, Streams: []string{"*/*/*"}}
	pushSnapshot(t, repo, hubKey, delivery.TargetSnapshot{Cluster: provHub, AsOf: now.Format(time.RFC3339), Completeness: fleet.CompletenessComplete,
		Publisher: "pacto-system/pacto-operator-delivery-recorder", Join: hubJoin, Evidence: provisioningEvidence(t, now, memberJoin.KeyID)})

	// The recorder's join record, as the operator's JoinProvisioner pushes it.
	rec := delivery.ClusterJoin{Cluster: provMember, Hub: provHub, KeyID: memberJoin.KeyID, PublicKey: memberJoin.PublicKey, Decision: delivery.JoinApprove,
		Approver: delivery.ProvisionApprover + provOp, At: now.Format(time.RFC3339),
		Provision: &delivery.JoinProvision{Environment: provEnv, Offering: provOffer, OfferingDigest: "sha256:4b2a", Operation: provOp}}
	kp, _ := signing.FromPrivateKey(recKey)
	b, err := delivery.SignClusterJoin(t.Context(), signing.Keyed(kp, ""), delivery.NewClusterJoinStatement(rec))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := deliveryrecord.PushClusterJoin(t.Context(), repo, b); err != nil {
		t.Fatal(err)
	}

	// The hub's detection, advertising its installation key.
	der, _ := x509.MarshalPKIXPublicKey(hubKey.Public())
	det, err := detect.Encode(detect.Result{AsOf: now, Cluster: provHub,
		Installation: &detect.Installation{Registry: registry, SnapshotKey: base64.StdEncoding.EncodeToString(der)}})
	if err != nil {
		t.Fatal(err)
	}
	detected := filepath.Join(t.TempDir(), "detected.json")
	writeFile(t, detected, string(det))
	publishers, _ := json.Marshal(delivery.PublisherConfig{PinSigner: recPEM})
	fakeHub(t, provHub, string(publishers))

	out, err := runCommand(t, nil, "cluster", "list", "--registry", registry, "--detected", detected)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	want := provMember + "  approved  key sha256:" + memberJoin.KeyID + "  by provision:" + provOp + " on " + now.Format(time.RFC3339) +
		"  environment " + provEnv + " from " + provOffer + "\n"
	if !strings.Contains(out, want) {
		t.Fatalf("no provisioned member row %q in\n%s", want, out)
	}
}

// snapshotJoin is the join block of a cluster publishing under key.
func snapshotJoin(key ed25519.PrivateKey, name string) *delivery.SnapshotJoin {
	der, _ := x509.MarshalPKIXPublicKey(key.Public())
	return &delivery.SnapshotJoin{Name: name, NameSource: fleet.ClusterNameFromNodeLabel, KeyID: signing.Hint(key.Public()),
		PublicKey: base64.StdEncoding.EncodeToString(der)}
}

// pushSnapshot signs s with key and tags it cluster-<s.Cluster>.
func pushSnapshot(t *testing.T, repo *remote.Repository, key ed25519.PrivateKey, s delivery.TargetSnapshot) {
	t.Helper()
	kp, _ := signing.FromPrivateKey(key)
	b, err := delivery.SignTargetSnapshot(t.Context(), signing.Keyed(kp, ""), delivery.NewTargetSnapshotStatement(s))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := deliveryrecord.PushTargetSnapshot(t.Context(), repo, s.Cluster, b); err != nil {
		t.Fatal(err)
	}
}

// provisioningEvidence is the hub's evidence section: the adapter's Ready
// report of pr-482 naming the member's uid and keyID.
func provisioningEvidence(t *testing.T, at time.Time, keyID string) []byte {
	t.Helper()
	b, err := json.Marshal(evidenceingest.TargetsResponse{SchemaVersion: evidenceingest.TargetsSchemaVersionCluster, GeneratedAt: at,
		Health: evidenceingest.SourceHealth{Status: evidenceingest.HealthReady}, Targets: []evidenceingest.TargetDTO{},
		Provisioning: []evidenceingest.ProvisioningDTO{{Subject: "s", Service: "payments", ContractRef: "oci://reg.example/acme/payments@sha256:" + strings.Repeat("c", 64),
			Producer: "adapter", Kind: "configuration", Name: fleet.EnvironmentUse, Environment: provEnv, Phase: string(evidence.PhaseReady), Outcome: "Observed",
			EvidenceAt: at, AcceptedAt: at, Cluster: &evidence.ProducedCluster{UID: provMember, MemberKeyID: keyID, OIDCIssuer: "https://" + provEnv,
				KubeconfigSecret: delivery.EnvironmentNamespaceOf(provEnv) + "/" + provEnv + "-kubeconfig"}}}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fakeHub points KUBECONFIG at a minimal API server of the hub uid: its
// kube-system namespace, every access review allowed, the delivery
// identities ConfigMap holding publishers as publishers.json and no
// policy.json (so no approver signers: only the recorder's join can count),
// and nothing else.
func fakeHub(t *testing.T, uid, publishers string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/namespaces/kube-system":
			_, _ = io.WriteString(w, `{"apiVersion":"v1","kind":"Namespace","metadata":{"name":"kube-system","uid":"`+uid+`"}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/namespaces/"+delivery.PolicyNamespace+"/configmaps/"+delivery.PolicyConfigMap:
			_ = json.NewEncoder(w).Encode(map[string]any{"apiVersion": "v1", "kind": "ConfigMap",
				"metadata": map[string]any{"name": delivery.PolicyConfigMap, "namespace": delivery.PolicyNamespace},
				"data":     map[string]any{delivery.PublishersKey: publishers}})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "accessreviews"):
			var review map[string]any
			_ = json.NewDecoder(r.Body).Decode(&review)
			review["status"] = map[string]any{"allowed": true}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(review)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"apiVersion":"v1","kind":"Status","status":"Failure","message":"not found","reason":"NotFound","code":404}`)
		}
	}))
	t.Cleanup(srv.Close)
	kubeconfig := filepath.Join(t.TempDir(), "kubeconfig")
	writeFile(t, kubeconfig, "apiVersion: v1\nkind: Config\ncurrent-context: hub\nclusters:\n- name: hub\n  cluster: {server: "+srv.URL+"}\n"+
		"contexts:\n- name: hub\n  context: {cluster: hub, user: hub}\nusers:\n- name: hub\n  user: {token: t}\n")
	t.Setenv("KUBECONFIG", kubeconfig)
}
