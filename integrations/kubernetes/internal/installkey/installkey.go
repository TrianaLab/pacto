/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package installkey holds the installation's key, Ed25519 by default or
// post-quantum ML-DSA when the chart opts in: the operator
// creates it once, at runtime, in a Secret in its own namespace, and signs the
// cluster's target snapshot with it. A chart-generated key would change on
// every GitOps render (lookup returns nothing there) and break every reader's
// trust entry, so the chart never renders it.
package installkey

import (
	"cmp"
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/evidenceenvelope"
)

// KeyName is the Secret key that holds the PKCS#8 PEM private key.
const KeyName = "key.pem"

// PublicKeyName is the Secret key that holds PublicKeyBase64 of the key, so
// the chart's NOTES print the trust entry from the Secret only the operator
// writes, never from the detection ConfigMap a ConfigMap writer can forge.
const PublicKeyName = "public.b64"

// algorithms are the keys Ensure creates, by the name the chart's
// installationKeyAlgorithm value and the --installation-key-algorithm flag
// take. ML-DSA (FIPS 204) is post-quantum and opt-in: Ed25519 is the default.
var algorithms = map[string]func() crypto.Signer{
	"ed25519": func() crypto.Signer {
		_, k, _ := ed25519.GenerateKey(rand.Reader) // crypto/rand never fails
		return k
	},
	"mlDsa44": func() crypto.Signer { k, _ := mldsa.GenerateKey(mldsa.MLDSA44()); return k },
	"mlDsa65": func() crypto.Signer { k, _ := mldsa.GenerateKey(mldsa.MLDSA65()); return k },
	"mlDsa87": func() crypto.Signer { k, _ := mldsa.GenerateKey(mldsa.MLDSA87()); return k },
}

// Algorithms are the algorithm names Ensure takes, sorted.
func Algorithms() []string { return slices.Sorted(maps.Keys(algorithms)) }

// algorithmNames are the names in algorithms by the envelope algorithm of
// their key.
var algorithmNames = map[string]string{
	evidenceenvelope.AlgorithmEd25519: "ed25519",
	evidenceenvelope.AlgorithmMLDSA44: "mlDsa44",
	evidenceenvelope.AlgorithmMLDSA65: "mlDsa65",
	evidenceenvelope.AlgorithmMLDSA87: "mlDsa87",
}

// algorithmOf is the name in algorithms of k's algorithm, or its envelope
// algorithm when algorithms holds none.
func algorithmOf(k crypto.Signer) string {
	alg := evidenceenvelope.Algorithm(k.Public())
	if name, ok := algorithmNames[alg]; ok {
		return name
	}
	return alg
}

// SecretName is the installation key Secret of the operator Deployment
// fullname.
func SecretName(fullname string) string { return fullname + "-installation-key" }

// Ensure returns the installation key in Secret namespace/name, creating the
// Secret with a fresh key of algorithm (one of Algorithms; empty is ed25519)
// when it is absent. A Secret holding a key of another algorithm is refused,
// so opting in to ML-DSA never leaves a classical key signing unnoticed. Two replicas starting together
// both read the one that won the create. A Secret whose key is missing or
// malformed is refused and never overwritten: the Secret is never updated or
// deleted, so rotation is a person deleting it and restarting the operator.
func Ensure(ctx context.Context, r client.Reader, w client.Client, namespace, name, algorithm string) (crypto.Signer, error) {
	if namespace == "" || name == "" || name == SecretName("") {
		return nil, errors.New("the installation key needs OPERATOR_DEPLOYMENT_NAME and the release namespace")
	}
	algorithm = cmp.Or(algorithm, "ed25519")
	gen, ok := algorithms[algorithm]
	if !ok {
		return nil, fmt.Errorf("installation key algorithm %q is not one of %s", algorithm, strings.Join(Algorithms(), ", "))
	}
	key := client.ObjectKey{Namespace: namespace, Name: name}
	k, err := read(ctx, r, key)
	if !apierrors.IsNotFound(err) {
		return checkAlgorithm(k, err, key, algorithm)
	}
	fresh := gen()
	der, _ := x509.MarshalPKCS8PrivateKey(fresh) // an Ed25519 or ML-DSA key always marshals
	s := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: name, Labels: map[string]string{
			"app.kubernetes.io/part-of":   "pacto",
			"app.kubernetes.io/component": "installation-key",
			block.LabelManagedBy:          block.ManagedBy,
		}},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{KeyName: pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), PublicKeyName: []byte(PublicKeyBase64(fresh))},
	}
	switch err := w.Create(ctx, s); {
	case err == nil:
		return fresh, nil
	case apierrors.IsAlreadyExists(err):
		k, err := read(ctx, r, key)
		return checkAlgorithm(k, err, key, algorithm)
	default:
		return nil, fmt.Errorf("create the installation key Secret %s: %w", key, err)
	}
}

// checkAlgorithm is k unless reading it failed or it is not an algorithm key.
func checkAlgorithm(k crypto.Signer, err error, key client.ObjectKey, algorithm string) (crypto.Signer, error) {
	if err != nil {
		return nil, err
	}
	if got := algorithmOf(k); got != algorithm {
		return nil, fmt.Errorf("the installation key Secret %s holds an %s key, not the %s key the installation key algorithm names: "+
			"delete it and restart the operator to create a new key, then give readers its new trust entry", key, got, algorithm)
	}
	return k, nil
}

// Read returns the key in Secret namespace/name, which Ensure created: a
// reader that may not create Secrets waits for the operator to.
func Read(ctx context.Context, r client.Reader, namespace, name string) (crypto.Signer, error) {
	key := client.ObjectKey{Namespace: namespace, Name: name}
	k, err := read(ctx, r, key)
	if apierrors.IsNotFound(err) {
		return nil, fmt.Errorf("the key Secret %s does not exist yet: the operator creates it", key)
	}
	return k, err
}

// read loads and parses the key in Secret key. A missing Secret returns the
// API's NotFound unwrapped, so Ensure can create it.
func read(ctx context.Context, r client.Reader, key client.ObjectKey) (crypto.Signer, error) {
	s := &corev1.Secret{}
	if err := r.Get(ctx, key, s); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, err
		}
		return nil, fmt.Errorf("read the installation key Secret %s: %w", key, err)
	}
	pemBlock, _ := pem.Decode(s.Data[KeyName])
	if pemBlock == nil {
		return nil, fmt.Errorf("the installation key Secret %s has no PEM %s: delete it and restart the operator to create a new key", key, KeyName)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(pemBlock.Bytes)
	k, ok := parsed.(crypto.Signer)
	if err != nil || !ok || algorithmOf(k) == "" {
		return nil, fmt.Errorf("the installation key Secret %s holds no PKCS#8 Ed25519 or ML-DSA key: delete it and restart the operator to create a new key", key)
	}
	return k, nil
}

// PublicKeyBase64 is the base64 of k's public key in DER (PKIX) form: the
// snapshot key the installation advertises, on one line.
func PublicKeyBase64(k crypto.Signer) string {
	der, _ := x509.MarshalPKIXPublicKey(k.Public()) // an Ed25519 or ML-DSA key always marshals
	return base64.StdEncoding.EncodeToString(der)
}
