/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/sigstore/sigstore-go/pkg/root"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// SigningConfig is how the recorder signs, with sigstore-go: exactly one of a
// private key file (kind), a KMS key or keyless signing.
type SigningConfig struct {
	// KeyFile is a PEM private key: ML-DSA, Ed25519, ECDSA P-256 or RSA.
	KeyFile string
	// KMSKey is a KMS key URI (awskms://, gcpkms://, azurekms://, hashivault://).
	KMSKey string
	// Keyless signs with a Fulcio certificate for the pod's workload identity.
	Keyless bool
	// Identity and Issuer are the certificate identity and OIDC issuer keyless
	// signing produces, so the recorder can tell its own records apart.
	Identity, Issuer string
	// FulcioURL issues the certificate; TimestampURL is the timestamp
	// authority whose signed time a short-lived certificate verifies at.
	FulcioURL, TimestampURL string
	// TokenFile holds the OIDC token Fulcio checks: a projected service
	// account token for the sigstore audience.
	TokenFile string
	// TrustedRootFile is the Sigstore trusted root (trusted_root.json) naming
	// that Fulcio and timestamp authority. Every keyless record must verify
	// under it: without it a self-signed certificate could name the
	// recorder's identity.
	TrustedRootFile string
}

// NewSigner builds the recorder's signer and the trust config entry for the
// records it writes. The entry is built from the configuration, apart from the
// signer it describes, so every signature is checked against it before it is
// returned, and one probe is signed here: a keyless identity that is not the
// one Fulcio certifies, or a key that signs with another scheme, stops the
// recorder at startup and never writes a record its own stream would reject.
func NewSigner(ctx context.Context, cfg SigningConfig) (delivery.Signer, delivery.TrustedKey, error) {
	s, own, err := newSigner(ctx, cfg)
	if err != nil {
		return nil, own, err
	}
	v, _ := signing.TrustVerifier(delivery.TrustConfig{Keys: []delivery.TrustedKey{own}}) // newSigner built own from a loaded key or root
	checked := selfChecked{Signer: s, verify: v}
	probe := delivery.NewGap("probe", delivery.ObjectMeta{Name: "probe"}, 0, delivery.Chain{Stream: "probe", Seq: 1}, "", "probe")
	if _, _, err := delivery.SignRecord(ctx, checked, probe); err != nil {
		return nil, own, fmt.Errorf("signing a probe record: %w", err)
	}
	return checked, own, nil
}

// selfChecked refuses a signature the recorder's own trust entry does not
// verify, so the operation is retried rather than recorded.
type selfChecked struct {
	delivery.Signer
	verify delivery.Verifier
}

func (s selfChecked) Sign(ctx context.Context, payloadType string, payload []byte) ([]byte, error) {
	b, err := s.Signer.Sign(ctx, payloadType, payload)
	if err != nil {
		return nil, err
	}
	if err := s.verify("", 0, b); err != nil {
		return nil, fmt.Errorf("the recorder's own trust entry rejects its signature: %w", err)
	}
	return b, nil
}

func newSigner(ctx context.Context, cfg SigningConfig) (delivery.Signer, delivery.TrustedKey, error) {
	own := delivery.TrustedKey{Name: "recorder"}
	set := 0
	for _, on := range []bool{cfg.KeyFile != "", cfg.KMSKey != "", cfg.Keyless} {
		if on {
			set++
		}
	}
	if set != 1 {
		return nil, own, errors.New("configure exactly one of a key file, a KMS key or keyless signing")
	}
	var (
		kp  *signing.Keypair
		err error
	)
	switch {
	case cfg.KeyFile != "":
		kp, err = signing.LoadKey(cfg.KeyFile)
	case cfg.KMSKey != "":
		kp, err = signing.KMS(ctx, cfg.KMSKey)
	default:
		return keyless(cfg, own)
	}
	if err != nil {
		return nil, own, err
	}
	own.PublicKey, _ = delivery.PublicKeyPEM(kp.GetPublicKey()) // a key sigstore loaded always marshals
	return signing.Keyed(kp, ""), own, nil
}

func keyless(cfg SigningConfig, own delivery.TrustedKey) (delivery.Signer, delivery.TrustedKey, error) {
	if cfg.Identity == "" || cfg.Issuer == "" || cfg.TrustedRootFile == "" || cfg.FulcioURL == "" || cfg.TokenFile == "" {
		return nil, own, errors.New("keyless signing needs the certificate identity, issuer, trusted root, Fulcio URL and token file")
	}
	raw, err := os.ReadFile(cfg.TrustedRootFile)
	if err != nil {
		return nil, own, err
	}
	tr, err := root.NewTrustedRootFromJSON(raw)
	if err != nil {
		return nil, own, err
	}
	s, err := signing.Keyless(cfg.FulcioURL, cfg.TimestampURL, "", signing.IDToken(cfg.TokenFile), tr)
	if err != nil {
		return nil, own, err
	}
	own.Identity, own.Issuer, own.TrustedRoot = cfg.Identity, cfg.Issuer, string(raw)
	return s, own, nil
}

// RecorderTrust is the trust config the recorder verifies a stream with before
// it extends it: its own key for every stream, plus the keys file lists for
// the streams it names, such as the old key during a rotation, under the
// file's requirePostQuantum rule. A record signed by any other key stops the
// stream, and a rule that lists records stops a recorder whose own key is
// classical at startup rather than at its first record.
func RecorderTrust(own delivery.TrustedKey, file string) (delivery.TrustConfig, error) {
	t := delivery.TrustConfig{Keys: []delivery.TrustedKey{own}}
	if file != "" {
		raw, err := os.ReadFile(file)
		if err != nil {
			return t, err
		}
		extra, err := delivery.ParseTrust(raw)
		if err != nil {
			return t, err
		}
		t.Keys, t.RequirePostQuantum = append(t.Keys, extra.Keys...), extra.RequirePostQuantum
	}
	if slices.Contains(t.RequirePostQuantum, delivery.KindRecord) && !delivery.PostQuantumKey(own) {
		return t, errors.New("the trust config's requirePostQuantum lists record and the recorder signs with a classical key: " +
			"give the recorder an ML-DSA key (pacto key generate recorder --algorithm mlDsa65)")
	}
	_, err := signing.TrustVerifier(t)
	return t, err
}

// ProvisionIntentVerifier verifies the provision intents of cluster
// clusterUID as the provider's adapter does (delivery.ProvisionTrust): own,
// the recorder's key, and the keys file lists for that cluster's intent
// stream by name. The recorder counts only the intents an adapter would act
// on, so the seq it pushes next leaves the adapter no gap.
func ProvisionIntentVerifier(own delivery.TrustedKey, file, clusterUID string) (delivery.Verifier, error) {
	signer, _ := json.Marshal(delivery.TrustConfig{Keys: []delivery.TrustedKey{own}}) // strings only; marshalling cannot fail
	var extra []byte
	if file != "" {
		var err error
		if extra, err = os.ReadFile(file); err != nil {
			return nil, err
		}
	}
	t, err := delivery.ProvisionTrust(signer, extra, clusterUID)
	if err != nil {
		return nil, err
	}
	return signing.TrustVerifier(t)
}

// The keys of the ConfigMap the recorder publishes its identity in, which
// the operator copies to the provider adapter's --records-trust directory.
const (
	ProvisionSignerFile      = "provision-signer.yaml"
	ProvisionRecordTrustFile = "records-trust.yaml"
	// ProvisionHandoffTrustFile is written by the hub's promoter, not the
	// recorder (PublishMemberHandoff); the recorder keeps it.
	ProvisionHandoffTrustFile = "member-handoff.yaml"
	// ProvisionHandoffPlacementFile is the hub's verified placement policy,
	// written by its promoter (PublishMemberPlacement): the adapter creates a
	// member's hand-off only where it places it. The recorder keeps it.
	ProvisionHandoffPlacementFile = "member-handoff-placement.yaml"
)

// PublishProvisionSigner writes the recorder's own public identity (own: its
// public key, or its keyless identity and trusted root) as
// ProvisionSignerFile, and the extra record keys of trustFile (when set) as
// ProvisionRecordTrustFile, into ConfigMap namespace/name, creating it when
// absent and updating it only when it differs. Public data only: a provider
// adapter verifies the provision intents of its cluster with it.
func PublishProvisionSigner(ctx context.Context, c client.Client, namespace, name string, own delivery.TrustedKey, trustFile string) error {
	signer, _ := json.Marshal(delivery.TrustConfig{Keys: []delivery.TrustedKey{own}}) // strings only; marshalling cannot fail
	data := map[string]string{ProvisionSignerFile: string(signer)}
	if trustFile != "" {
		raw, err := os.ReadFile(trustFile)
		if err != nil {
			return err
		}
		data[ProvisionRecordTrustFile] = string(raw)
	}
	cm := &corev1.ConfigMap{}
	switch err := c.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, cm); {
	case apierrors.IsNotFound(err):
		cm = &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: name,
			Labels: map[string]string{"app.kubernetes.io/part-of": "pacto", "app.kubernetes.io/managed-by": "pacto-delivery-recorder"}},
			Data: data}
		return c.Create(ctx, cm)
	case err != nil:
		return err
	}
	for _, k := range []string{ProvisionHandoffTrustFile, ProvisionHandoffPlacementFile} {
		if v, ok := cm.Data[k]; ok {
			data[k] = v
		}
	}
	if maps.Equal(cm.Data, data) {
		return nil
	}
	cm.Data = data
	return c.Update(ctx, cm)
}

// PublishMemberHandoff writes keys, the recorder keys of the members a hub
// approved scoped to their hand-off streams (delivery.MemberHandoffKeys), as
// ProvisionHandoffTrustFile into the recorder's ConfigMap namespace/name, and
// only that entry, only when it differs; with no key the entry is removed.
// The entry carries rule, the record trust's requirePostQuantum, so an
// adapter that reads it alone still refuses a classical member signature.
// An absent ConfigMap is left for the recorder to create: there is no
// adapter to tell yet.
func PublishMemberHandoff(ctx context.Context, c client.Client, namespace, name string, keys []delivery.TrustedKey, rule []string) error {
	raw := ""
	if len(keys) > 0 {
		b, _ := json.Marshal(delivery.TrustConfig{Keys: keys, RequirePostQuantum: rule}) // strings only; marshalling cannot fail
		raw = string(b)
	}
	return publishRecorderEntry(ctx, c, namespace, name, ProvisionHandoffTrustFile, raw)
}

// PublishMemberPlacement writes pol, the hub's verified placement policy, as
// ProvisionHandoffPlacementFile into the recorder's ConfigMap
// namespace/name, as PublishMemberHandoff writes the keys; nil removes the
// entry, so the adapter creates no member's hand-off (sec-c p12 F14).
func PublishMemberPlacement(ctx context.Context, c client.Client, namespace, name string, pol *delivery.PlacementPolicy) error {
	raw := ""
	if pol != nil {
		b, _ := json.Marshal(pol) // strings only; marshalling cannot fail
		raw = string(b)
	}
	return publishRecorderEntry(ctx, c, namespace, name, ProvisionHandoffPlacementFile, raw)
}

// publishRecorderEntry sets key of ConfigMap namespace/name to raw, removing
// it when raw is empty, and updates the ConfigMap only when that changes it.
// An absent ConfigMap is left for the recorder to create.
func publishRecorderEntry(ctx context.Context, c client.Client, namespace, name, key, raw string) error {
	cm := &corev1.ConfigMap{}
	if err := c.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, cm); err != nil {
		return client.IgnoreNotFound(err)
	}
	old, had := cm.Data[key]
	switch {
	case raw == "" && !had, had && old == raw:
		return nil
	case raw == "":
		delete(cm.Data, key)
	default:
		if cm.Data == nil {
			cm.Data = map[string]string{}
		}
		cm.Data[key] = raw
	}
	return c.Update(ctx, cm)
}
