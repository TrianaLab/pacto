/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"errors"
	"io"
	"log"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/sigstore/sigstore-go/pkg/root"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/detect"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/publish"
)

// detectionCM is the operator's detection ConfigMap holding res, its
// detected.json key owned by manager.
func detectionCM(t *testing.T, res detect.Result, manager string) *corev1.ConfigMap {
	t.Helper()
	data, err := detect.Encode(res)
	must(t, err)
	return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "pacto-system", Name: "p-detected",
		Labels: map[string]string{detect.ManagedByLabel: detect.ManagedBy},
		ManagedFields: []metav1.ManagedFieldsEntry{{Manager: manager, APIVersion: "v1", Operation: metav1.ManagedFieldsOperationApply,
			FieldsType: "FieldsV1", FieldsV1: metav1.NewFieldsV1(`{"f:data":{"f:detected.json":{}}}`)}}},
		Data: map[string]string{detect.ConfigMapKey: string(data)}}
}

// TestDetectedAdapterProofs: the promoter reads an adapter's conformance
// proof under the attesters the operator's detection advertises, with the
// brownfield targets it detected (so drift is judged); a detection that is
// absent, foreign or advertises no trust list leaves every adapter unknown.
func TestDetectedAdapterProofs(t *testing.T) {
	w := newWatch(t, registryAt("-"))
	srv := httptest.NewServer(registry.New(registry.WithReferrersSupport(true), registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	w.host = strings.TrimPrefix(srv.URL, "http://")
	w.reg.Registry = publish.NewClient(authn.DefaultKeychain, w.host)
	repo := w.host + "/payments"
	d := w.push("0.1.0", "")
	must(t, publish.AttachConformance(t.Context(), w.reg, w.ci(acmeSubject, acmeRepo), repo, d, adapterkit.Proof{Adapter: "sha256:ad", Kit: adapterkit.KitVersion}))
	ref := "oci://" + repo + "@" + d
	now := adapterkit.Brownfield{XRD: "sha256:x", Compositions: map[string]string{"xpostgres-dev": "sha256:s"}, Cluster: "c1"}
	trusted := detect.Result{SchemaVersion: detect.SchemaVersion,
		Installation: &detect.Installation{Blocks: &block.Trust{Publishers: []block.Publisher{
			{Identity: acmeSubject, Issuer: ghIssuer, Attests: []block.Kind{block.KindAdapter}}}}},
		Brownfield: []fleet.BrownfieldTarget{{Target: "platform.acme.io/XPostgres", Brownfield: now}}}
	at := types.NamespacedName{Namespace: "pacto-system", Name: "p-detected"}
	read := func(objs ...*corev1.ConfigMap) adapterkit.Proofs {
		b := fake.NewClientBuilder().WithReturnManagedFields()
		for _, o := range objs {
			b = b.WithObjects(o)
		}
		got := DetectedAdapterProofs(b.Build(), at, w.p)(t.Context(), []string{ref})
		if len(got) != 1 || got[0].Ref != ref {
			t.Fatalf("%+v", got)
		}
		return got[0]
	}
	got := read(detectionCM(t, trusted, detect.FieldManager))
	if got.Err != "" || len(got.Proofs) != 1 || !got.Proofs[0].Attests || got.Proofs[0].Signer == "" {
		t.Fatalf("a proof the advertised attester signed: %+v", got)
	}
	if b := got.On("platform.acme.io/XPostgres").Cluster; b == nil || b.Compositions["xpostgres-dev"] != "sha256:s" {
		t.Fatalf("the detected brownfield target: %+v", got.Targets)
	}
	noTrust := trusted
	noTrust.Installation = &detect.Installation{}
	for name, cms := range map[string][]*corev1.ConfigMap{
		"absent":   nil,
		"foreign":  {detectionCM(t, trusted, "kubectl-edit")},
		"no trust": {detectionCM(t, noTrust, detect.FieldManager)},
	} {
		if got := read(cms...); got.Err == "" || len(got.Proofs) > 0 {
			t.Errorf("%s: read %+v, want unknown", name, got)
		}
	}
}

// TestDetectedAdapterProofsEmptyTrust: an operator with no --blocks-file
// advertises an empty trust list, not none, so it trusts no attester: the
// proof is read unsigned and refused, never left to a person. A member
// cluster the hub produces is such an operator until its values list the
// adapters' attester.
func TestDetectedAdapterProofsEmptyTrust(t *testing.T) {
	w := newWatch(t, registryAt("-"))
	srv := httptest.NewServer(registry.New(registry.WithReferrersSupport(true),
		registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	w.host = strings.TrimPrefix(srv.URL, "http://")
	w.reg.Registry = publish.NewClient(authn.DefaultKeychain, w.host)
	repo := w.host + "/payments"
	d := w.push("0.1.0", "")
	proof := adapterkit.Proof{Adapter: "sha256:ad", Kit: adapterkit.KitVersion}
	must(t, publish.AttachConformance(t.Context(), w.reg, w.ci(acmeSubject, acmeRepo), repo, d, proof))
	empty := detect.Result{SchemaVersion: detect.SchemaVersion, Installation: &detect.Installation{Blocks: &block.Trust{}}}
	cl := fake.NewClientBuilder().WithReturnManagedFields().WithObjects(detectionCM(t, empty, detect.FieldManager)).Build()
	got := DetectedAdapterProofs(cl, types.NamespacedName{Namespace: "pacto-system", Name: "p-detected"}, w.p)(
		t.Context(), []string{"oci://" + repo + "@" + d})
	if len(got) != 1 || got[0].Err != "" || len(got[0].Proofs) != 1 || got[0].Proofs[0].Attests {
		t.Fatalf("an empty trust list: read %+v", got)
	}
	if _, unknown, refused := got[0].Judge(adapterkit.Report{Adapter: "sha256:ad"}, false); unknown != "" ||
		!strings.Contains(refused, "signed by no identity the trust lists") {
		t.Errorf("an empty trust list: unknown %q, refused %q", unknown, refused)
	}
}

// TestDetectedAdapterProofsUnreadDetection: a detection that does not decode,
// or whose keyless attesters have no trusted root to verify under, leaves
// every adapter unknown and says why.
func TestDetectedAdapterProofsUnreadDetection(t *testing.T) {
	trusted := detect.Result{SchemaVersion: detect.SchemaVersion,
		Installation: &detect.Installation{Blocks: &block.Trust{Publishers: []block.Publisher{
			{Identity: acmeSubject, Issuer: ghIssuer, Attests: []block.Kind{block.KindAdapter}}}}}}
	at := types.NamespacedName{Namespace: "pacto-system", Name: "p-detected"}
	undecodable := detectionCM(t, trusted, detect.FieldManager)
	undecodable.Data[detect.ConfigMapKey] = "{"
	offline := &Publishers{Now: time.Now, Root: func() (root.TrustedMaterial, error) { return nil, errors.New("offline") }}
	for name, c := range map[string]struct {
		cm   *corev1.ConfigMap
		want string
	}{
		"an undecodable detection": {undecodable, "does not read"},
		"no trusted root":          {detectionCM(t, trusted, detect.FieldManager), "offline"},
	} {
		cl := fake.NewClientBuilder().WithReturnManagedFields().WithObjects(c.cm).Build()
		got := DetectedAdapterProofs(cl, at, offline)(t.Context(), []string{"oci://reg/payments@sha256:ad"})
		if len(got) != 1 || !strings.Contains(got[0].Err, c.want) || len(got[0].Proofs) > 0 {
			t.Errorf("%s: read %+v, want unknown naming %q", name, got, c.want)
		}
	}
}
