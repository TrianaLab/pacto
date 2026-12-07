/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"context"
	"crypto"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/installkey"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/signing"
	"github.com/trianalab/pacto/v4/pkg/strictjson"
)

// ProducerID is the producer the adapter signs its reports as.
const ProducerID = "crossplane-adapter"

// The files of the --records-trust directory: the recorder's own published
// identity, the installation's extra record keys (delivery.recorder.trust),
// of which only those scoped to this cluster's intent stream or to one
// member's hand-off stream of it count, and, on a hub, the recorder keys of
// the members it approved, each scoped to its hand-off stream.
const (
	SignerFile       = "provision-signer.yaml"
	RecordTrustFile  = "records-trust.yaml"
	HandoffTrustFile = "member-handoff.yaml"
	// HandoffPlacementFile is, on a hub, the placement policy its promoter
	// verified: a member's hand-off creates only what it places on that
	// member (sec-c p12 F14).
	HandoffPlacementFile = "member-handoff-placement.yaml"
)

// LoadKey reads the adapter's signing key from Secret namespace/name and
// returns it with its key id. The operator creates the Secret; the adapter
// only reads it, so it never needs to create Secrets.
func LoadKey(ctx context.Context, r client.Reader, namespace, name string) (crypto.Signer, string, error) {
	k, err := installkey.Read(ctx, r, namespace, name)
	if err != nil {
		return nil, "", err
	}
	return k, KeyID(k), nil
}

// KeyID is the key id of the adapter key k in the Evidence Server's trust:
// crossplane-adapter-<first 8 hex of the sha256 of its DER public key>.
func KeyID(k crypto.Signer) string {
	der, _ := x509.MarshalPKIXPublicKey(k.Public()) // an Ed25519 or ML-DSA key always marshals
	sum := sha256.Sum256(der)
	return ProducerID + "-" + hex.EncodeToString(sum[:4])
}

// LoadVerifier is the verifier of the provision intents of cluster from the
// trust files in dir (SignerFile and RecordTrustFile, either may be absent,
// not both; HandoffTrustFile is optional): delivery.ProvisionTrust keeps
// only keys scoped to the cluster's intent stream or to one member's
// hand-off stream of it, and the hand-off streams those keys verify.
func LoadVerifier(dir, cluster string) (delivery.Verifier, []string, error) {
	var files [3][]byte
	for i, name := range []string{SignerFile, RecordTrustFile, HandoffTrustFile} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, nil, err
		}
		files[i] = b
	}
	t, err := delivery.ProvisionTrust(files[0], files[1], cluster)
	if err != nil {
		return nil, nil, err
	}
	if len(files[2]) > 0 {
		members, err := delivery.ParseTrust(files[2])
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", HandoffTrustFile, err)
		}
		t.Keys = append(t.Keys, members.HandoffKeys(cluster).Keys...)
		// Either file's requirePostQuantum rule holds: the hand-off entry
		// carries the hub's record trust rule.
		for _, kind := range members.RequirePostQuantum {
			if !slices.Contains(t.RequirePostQuantum, kind) {
				t.RequirePostQuantum = append(t.RequirePostQuantum, kind)
			}
		}
	}
	v, err := signing.TrustVerifier(t)
	return v, t.HandoffKeys(cluster).HandoffStreams(), err
}

// LoadHandoffPlacement is the placement policy the hub's promoter verified
// and wrote as HandoffPlacementFile in dir; nil when the file is absent, so
// every hand-off create or update is refused.
func LoadHandoffPlacement(dir string) (*delivery.PlacementPolicy, error) {
	b, err := os.ReadFile(filepath.Join(dir, HandoffPlacementFile))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, err
	}
	var p delivery.PlacementPolicy
	if err := strictjson.Unmarshal(b, &p); err != nil {
		return nil, fmt.Errorf("%s: %w", HandoffPlacementFile, err)
	}
	return &p, nil
}
