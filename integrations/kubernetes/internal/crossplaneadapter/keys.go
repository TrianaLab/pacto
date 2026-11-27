/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/installkey"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// ProducerID is the producer the adapter signs its reports as.
const ProducerID = "crossplane-adapter"

// The files of the --records-trust directory: the recorder's own published
// identity and the installation's extra record keys (delivery.recorder.trust),
// of which only those scoped to this cluster's intent stream count.
const (
	SignerFile      = "provision-signer.yaml"
	RecordTrustFile = "records-trust.yaml"
)

// LoadKey reads the adapter's signing key from Secret namespace/name and
// returns it with its key id. The operator creates the Secret; the adapter
// only reads it, so it never needs to create Secrets.
func LoadKey(ctx context.Context, r client.Reader, namespace, name string) (ed25519.PrivateKey, string, error) {
	k, err := installkey.Read(ctx, r, namespace, name)
	if err != nil {
		return nil, "", err
	}
	return k, KeyID(k), nil
}

// KeyID is the key id of the adapter key k in the Evidence Server's trust:
// crossplane-adapter-<first 8 hex of the sha256 of its DER public key>.
func KeyID(k ed25519.PrivateKey) string {
	der, _ := x509.MarshalPKIXPublicKey(k.Public()) // an Ed25519 key always marshals
	sum := sha256.Sum256(der)
	return ProducerID + "-" + hex.EncodeToString(sum[:4])
}

// LoadVerifier is the verifier of the provision intents of cluster from the
// trust files in dir (SignerFile and RecordTrustFile, either may be absent,
// not both): delivery.ProvisionTrust keeps only keys scoped to the cluster's
// intent stream.
func LoadVerifier(dir, cluster string) (delivery.Verifier, error) {
	var files [2][]byte
	for i, name := range []string{SignerFile, RecordTrustFile} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		files[i] = b
	}
	t, err := delivery.ProvisionTrust(files[0], files[1], cluster)
	if err != nil {
		return nil, err
	}
	return signing.TrustVerifier(t)
}
