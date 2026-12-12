package deliveryrecord

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"testing"

	"github.com/trianalab/pacto/v4/internal/testutil"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/ociindex"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// TestPushOutsidePlan: in either form, a signed outside-plan record lands
// on its cluster's stream with the index annotations the Audit log reads,
// and opens under the cluster's key.
func TestPushOutsidePlan(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	kp, _ := signing.FromPrivateKey(priv)
	pub, _ := delivery.PublicKeyPEM(kp.GetPublicKey())
	verify, err := signing.OpenKey(delivery.TrustedKey{PublicKey: pub})
	if err != nil {
		t.Fatal(err)
	}
	p := delivery.OutsidePlan{Cluster: joinUID, ClusterName: "kind-member", Environment: "staging", Outcome: delivery.OutsidePlanAttempted,
		At: "2026-12-11T10:00:00Z", User: "system:serviceaccount:agents:claude", Agent: true, OnBehalfOf: "alice@acme.com",
		Operation: "UPDATE", Group: "apps", Kind: "Deployment", Namespace: "payments", Name: "api", Fields: []string{"spec.replicas"}}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			_, path := setup(t, testutil.ReferrersOptions{Unsupported: mode == capabilities.ReferrersWriteOnceTags})
			repo, _ := ocireferrer.Open(path, ocireferrer.Options{})
			caps, err := EnsureAnchor(t.Context(), repo, delivery.OutsidePlanStream(joinUID))
			if err != nil {
				t.Fatal(err)
			}
			bundle, err := delivery.SignOutsidePlan(t.Context(), signing.Keyed(kp, ""), p)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := PushOutsidePlan(t.Context(), repo, caps.Referrers, bundle, p); err != nil {
				t.Fatal(err)
			}
			got, _, err := (&Reader{}).ListPredicate(t.Context(), repo, delivery.OutsidePlanStream(joinUID), delivery.PredicateOutsidePlan, "", 10)
			if err != nil || len(got) != 1 {
				t.Fatalf("got %d, %v", len(got), err)
			}
			back, err := openOutsidePlan(got[0].Bundle, verify)
			if err != nil || back.Actor() != "system:serviceaccount:agents:claude for alice@acme.com" || back.Where() != "staging/kind-member" {
				t.Fatalf("%+v, %v", back, err)
			}
			_, raw, err := repo.FetchReference(t.Context(), got[0].Manifest)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = raw.Close() }()
			body, _ := io.ReadAll(raw)
			var m struct{ Annotations map[string]string }
			_ = json.Unmarshal(body, &m)
			for k, want := range map[string]string{ociindex.AnnAction: "outsidePlanAttempted", ociindex.AnnActor: back.Actor(),
				ociindex.AnnObject: "Deployment payments/api", ociindex.AnnCreated: p.At, AnnEnvironment: "staging", AnnCluster: "kind-member"} {
				if m.Annotations[k] != want {
					t.Errorf("%s = %q, want %q", k, m.Annotations[k], want)
				}
			}
		})
	}
}

// openOutsidePlan verifies bundle with verify and decodes the record it
// signs, as a reader of the registry does.
func openOutsidePlan(bundle []byte, verify func([]byte) error) (delivery.OutsidePlan, error) {
	if err := verify(bundle); err != nil {
		return delivery.OutsidePlan{}, err
	}
	var b struct {
		DSSEEnvelope struct {
			Payload []byte `json:"payload"`
		} `json:"dsseEnvelope"`
	}
	var st delivery.OutsidePlanStatement
	if err := json.Unmarshal(bundle, &b); err != nil {
		return delivery.OutsidePlan{}, err
	}
	if err := json.Unmarshal(b.DSSEEnvelope.Payload, &st); err != nil {
		return delivery.OutsidePlan{}, err
	}
	return st.Predicate, st.Predicate.Check()
}

// TestOutsidePlanAnnotationsLeaveOutWhatIsUnknown: a record that names no
// environment carries no environment annotation, and one with no display
// name names its cluster by id.
func TestOutsidePlanAnnotationsLeaveOutWhatIsUnknown(t *testing.T) {
	a := OutsidePlanAnnotations(delivery.OutsidePlan{Cluster: "9f1c", Outcome: delivery.OutsidePlanDelayed, Count: 1, At: "2026-12-11T10:00:00Z"})
	if _, ok := a[AnnEnvironment]; ok || a[AnnCluster] != "9f1c" || a[ociindex.AnnObject] != "cluster 9f1c" {
		t.Fatalf("%v", a)
	}
}
