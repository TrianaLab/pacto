/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package adapterworkload

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"

	corev1 "k8s.io/api/core/v1"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/evidence"
	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// MemberBaselineName is the one EnvironmentConfig the operator writes: what
// a composition that produces a cluster reads to install the member
// baseline in it.
const MemberBaselineName = "pacto-member-baseline"

// MemberTrustedRootSecretName is the Secret the organization provisions a
// joining member's Sigstore trusted root in, beside the composite. It is
// not delivery.TrustedRootSecretName: in a namespace Pacto manages only the
// promoter or break-glass writes that one, so the organization could never
// provision it there.
const MemberTrustedRootSecretName = "member-trusted-root"

// EnvironmentConfigGVK is the kind of the member baseline, the only
// Crossplane kind the operator writes.
var EnvironmentConfigGVK = schema.GroupVersionKind{Group: "apiextensions.crossplane.io", Version: "v1beta1", Kind: "EnvironmentConfig"}

// MemberBaseline is what a produced cluster's member Pacto needs from its
// hub: where the hub is, its registry and chart version, and the names (never
// the data) of what the organization provisions in the produced cluster: the
// hub's CA ConfigMap, the registry pull Secret and the Sigstore trusted root
// Secret. PublisherIdentities are the hub's publisher trust inputs, public,
// so the member accepts the same publishers.
type MemberBaseline struct {
	HubURL, Registry, CAConfigMap, ChartVersion, RegistryPullSecret string
	// PublishersRegistry, PublishersDefaultBranch, PublishersPolicy and
	// PublishersPolicySigners are delivery.publishers.registry,
	// defaultBranch, policy and policySigners (public keys only).
	PublishersRegistry, PublishersDefaultBranch, PublishersPolicy, PublishersPolicySigners string
	// TrustedRoot is whether the hub verifies publishers against a private
	// Sigstore root; the member then reads it from MemberTrustedRootSecretName.
	TrustedRoot bool
	// RecorderKeySecret and EvidenceTrustSecret name the Secrets the
	// organization provisions in the produced cluster's namespace for its own
	// provider adapter: the member recorder's Ed25519 key (key key.pem) and
	// the member Evidence Server's trusted producer keys. Empty, the member
	// runs no recorder key or Evidence Server of its own, so it provisions
	// nothing.
	RecorderKeySecret, EvidenceTrustSecret string
	// HubEvidenceURL is where a produced cluster reads this hub's Evidence
	// Server, and HubEvidenceTrustSecret the Secret the organization
	// provisions next to each produced cluster holding the hub provider
	// adapter's trust (a copy of <release>-evidence-managed-trust: trust.yaml
	// and the key it names). With both, the member's promoter fills a part's
	// needs from the hub's signed provisioning reports, each verified there
	// under that trust; without, such fills hold for a person.
	HubEvidenceURL, HubEvidenceTrustSecret string
}

// data is the EnvironmentConfig's data: names and public values only.
// recorderPublicKey is the PEM public key of the member recorder's key, ""
// when it was not read: the composition sets it as the member's
// delivery.recorder.signing.publicKey, so the member advertises the key
// its intent records verify under.
func (b MemberBaseline) data(recorderPublicKey string) map[string]any {
	recorder := secretRef(b.RecorderKeySecret != "", b.RecorderKeySecret)
	if recorderPublicKey != "" {
		recorder["publicKey"] = recorderPublicKey
	}
	d := map[string]any{"hubURL": b.HubURL, "registry": b.Registry, "caConfigMap": b.CAConfigMap,
		"chartVersion": b.ChartVersion, "registryPullSecret": b.RegistryPullSecret,
		"publisherIdentities": map[string]any{"registry": b.PublishersRegistry, "defaultBranch": b.PublishersDefaultBranch,
			"policy": b.PublishersPolicy, "policySigners": b.PublishersPolicySigners},
		"trustedRootRef":   secretRef(b.TrustedRoot, MemberTrustedRootSecretName),
		"recorderKeyRef":   recorder,
		"evidenceTrustRef": secretRef(b.EvidenceTrustSecret != "", b.EvidenceTrustSecret)}
	hub := secretRef(b.HubEvidenceURL != "" && b.HubEvidenceTrustSecret != "", b.HubEvidenceTrustSecret)
	if len(hub) > 0 {
		hub["url"] = b.HubEvidenceURL
	}
	d["hubEvidence"] = hub
	return d
}

// secretRef is {secret: name} when named, else empty.
func secretRef(named bool, name string) map[string]any {
	if !named {
		return map[string]any{}
	}
	return map[string]any{"secret": name}
}

// syncMemberBaseline writes the member baseline while the adapter is on and
// the cluster serves EnvironmentConfig, and deletes it otherwise. It touches
// only an EnvironmentConfig it labelled: one someone else wrote under the
// name is left alone. It returns the note the provisioner row carries: a
// failure is a note, never an error, so it holds back nothing else; the next
// sync tries again.
func (a *Adapter) syncMemberBaseline(ctx context.Context, on bool) string {
	if a.Baseline == nil {
		return ""
	}
	failed := func(err error) string { return "the member baseline could not be synced: " + evidence.APIReason(err) }
	cur := &unstructured.Unstructured{}
	cur.SetGroupVersionKind(EnvironmentConfigGVK)
	served, err := a.Served(EnvironmentConfigGVK.GroupVersion().String())
	switch {
	case err != nil:
		return failed(err)
	case !served:
		return "" // nothing to write or delete
	}
	err = a.Reader.Get(ctx, client.ObjectKey{Name: MemberBaselineName}, cur)
	switch {
	case err != nil && !apierrors.IsNotFound(err):
		return failed(err)
	case err == nil && cur.GetLabels()[delivery.ManagedLabel] != delivery.ManagedBy:
		return "the EnvironmentConfig " + MemberBaselineName + " was not written by Pacto, so the member baseline is left as it is"
	case !on && err == nil:
		if err := a.Client.Delete(ctx, cur); client.IgnoreNotFound(err) != nil {
			return failed(err)
		}
		return ""
	case !on:
		return ""
	}
	pub, note := a.memberRecorderPublicKey(ctx, a.Baseline.RecorderKeySecret)
	want := &unstructured.Unstructured{Object: map[string]any{"data": a.Baseline.data(pub)}}
	want.SetGroupVersionKind(EnvironmentConfigGVK)
	want.SetName(MemberBaselineName)
	want.SetLabels(map[string]string{delivery.ManagedLabel: delivery.ManagedBy})
	if err := a.apply(ctx, client.ApplyConfigurationFromUnstructured(want)); err != nil {
		return failed(err)
	}
	return joinNotes("member baseline written to EnvironmentConfig "+MemberBaselineName, note)
}

// joinNotes is a and b, b after a when set.
func joinNotes(a, b string) string {
	if b == "" {
		return a
	}
	return a + "; " + b
}

// memberRecorderPublicKey is the PEM public key of the member recorder's
// key the organization provisions in delivery.EnvironmentNamespace as the
// Secret name (key key.pem), and the note to show when it cannot be read.
// Only the public half leaves this function: the private key stays in the
// Secret, which the produced cluster reads by reference.
func (a *Adapter) memberRecorderPublicKey(ctx context.Context, name string) (string, string) {
	if name == "" {
		return "", ""
	}
	sec := &corev1.Secret{}
	if err := a.Reader.Get(ctx, client.ObjectKey{Namespace: delivery.EnvironmentNamespace, Name: name}, sec); err != nil {
		return "", "the member recorder key " + delivery.EnvironmentNamespace + "/" + name + " could not be read (" + evidence.APIReason(err) +
			"), so a produced member advertises no recorder key and its intent records do not verify on the hub"
	}
	pub, err := ed25519PublicPEM(sec.Data["key.pem"])
	if err != nil {
		return "", "the member recorder key " + delivery.EnvironmentNamespace + "/" + name + ": " + err.Error()
	}
	return pub, ""
}

// ed25519PublicPEM is the PKIX PEM public key of the PKCS#8 PEM Ed25519
// private key priv.
func ed25519PublicPEM(priv []byte) (string, error) {
	block, _ := pem.Decode(priv)
	if block == nil {
		return "", errors.New("key.pem holds no PEM block")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return "", fmt.Errorf("key.pem: %w", err)
	}
	ed, ok := k.(ed25519.PrivateKey)
	if !ok {
		return "", fmt.Errorf("key.pem holds a %T key, want Ed25519", k)
	}
	der, _ := x509.MarshalPKIXPublicKey(ed.Public()) // an Ed25519 public key always marshals
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})), nil
}
