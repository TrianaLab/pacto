// Package evidenceenvelope defines the transport-independent, versioned,
// signed (Ed25519 or post-quantum ML-DSA) envelope that carries a Pacto [evidence.EvidenceSet] from a
// remote or disconnected environment to a platform that ingests it. It is the
// wire contract of external evidence ingestion: a producer signs an envelope and
// reports it outbound; the platform verifies the signature against a trust store,
// checks freshness, and (at the ingestion layer) rejects replays before
// evaluating the evidence.
//
// The package is pure and framework independent — crypto, JSON and the evidence
// domain only, no HTTP, Kubernetes or persistence — so producers, the CLI and
// the ingestion host all share one definition and one canonicalization.
package evidenceenvelope

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"time"

	"github.com/trianalab/pacto/v4/pkg/strictjson"

	"github.com/trianalab/pacto/v4/pkg/evidence"
)

// Protocol constants.
const (
	APIVersionV1     = "pacto.dev/evidence/v1"
	KindEnvelope     = "EvidenceEnvelope"
	AlgorithmEd25519 = "Ed25519"
	// The ML-DSA (FIPS 204, post-quantum) algorithms carry their parameter
	// set's name.
	AlgorithmMLDSA44 = "ML-DSA-44"
	AlgorithmMLDSA65 = "ML-DSA-65"
	AlgorithmMLDSA87 = "ML-DSA-87"

	// MaxEnvelopeBytes bounds a decoded envelope so a producer cannot exhaust
	// memory at the ingestion boundary.
	MaxEnvelopeBytes = 1 << 20 // 1 MiB
	// MaxObservations bounds how many observations one envelope may carry.
	MaxObservations = 10000
)

// Producer identifies the environment that produced an envelope and the key that
// signed it. KeyID selects the public key in the verifier's trust store.
type Producer struct {
	ID      string `json:"id"`
	Version string `json:"version,omitempty"`
	KeyID   string `json:"keyId"`
}

// Signature carries the detached signature over the envelope's canonical bytes.
type Signature struct {
	Algorithm string `json:"algorithm"`
	Value     string `json:"value"` // base64 standard encoding
}

// Envelope is the signed wire form of an EvidenceSet.
type Envelope struct {
	APIVersion  string               `json:"apiVersion"`
	Kind        string               `json:"kind"`
	ID          string               `json:"id"`
	Producer    Producer             `json:"producer"`
	Sequence    uint64               `json:"sequence"`
	IssuedAt    time.Time            `json:"issuedAt"`
	ExpiresAt   time.Time            `json:"expiresAt"`
	EvidenceSet evidence.EvidenceSet `json:"evidenceSet"`
	Signature   *Signature           `json:"signature,omitempty"`
}

// canonicalError never echoes key material or raw signature bytes.
var (
	ErrUnsupportedVersion = errors.New("evidence envelope: unsupported apiVersion")
	ErrUnsupportedKind    = errors.New("evidence envelope: unsupported kind")
	ErrTooLarge           = errors.New("evidence envelope: payload exceeds the size limit")
	ErrTooManyObs         = errors.New("evidence envelope: too many observations")
	ErrMissingField       = errors.New("evidence envelope: required field is missing")
	ErrUnsignedEnvelope   = errors.New("evidence envelope: envelope is not signed")
	ErrUnknownKey         = errors.New("evidence envelope: producer key is not trusted")
	ErrBadAlgorithm       = errors.New("evidence envelope: unsupported signature algorithm")
	ErrBadSignature       = errors.New("evidence envelope: signature verification failed")
	ErrExpired            = errors.New("evidence envelope: envelope has expired")
	ErrNotYetValid        = errors.New("evidence envelope: envelope is not yet valid")
	ErrTrailingData       = errors.New("evidence envelope: unexpected trailing data after the envelope")
	ErrProducerMismatch   = errors.New("evidence envelope: producer id is not authorized for this key")
	ErrSubjectNotAllowed  = errors.New("evidence envelope: subject is outside the key's authorized scope")
	ErrKindNotAllowed     = errors.New("evidence envelope: observation kind is not authorized for this key")
	// ErrExtensionNotAllowed is an extension capability observation from a key
	// whose ExtensionRefs does not list its ref.
	ErrExtensionNotAllowed = errors.New("evidence envelope: extension capability is not authorized for this key")
)

// signingBytes returns the canonical bytes signed and verified. It normalizes to
// sorted-key JSON with the signature omitted, so a decode/re-encode round trip
// (or any transport whitespace change) reproduces identical bytes on both sides.
func (e Envelope) signingBytes() ([]byte, error) {
	c := e
	c.Signature = nil
	return canonicalJSON(c)
}

// canonicalJSON re-encodes v through a generic decode so map keys are sorted and
// formatting is normalized, giving deterministic bytes independent of struct
// field order changes or received whitespace.
func canonicalJSON(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	// Decode integers as json.Number, not float64, so a uint64 sequence above 2^53
	// is preserved exactly in the signing bytes rather than silently rounded — two
	// distinct large sequences must produce distinct signatures. raw is the output
	// of json.Marshal (always well-formed) and json.Number accepts any numeric
	// literal, so this decode cannot fail.
	dec.UseNumber()
	var generic any
	_ = dec.Decode(&generic)
	return json.Marshal(generic)
}

// Sign returns a copy of e signed with key, an Ed25519 or ML-DSA private key;
// any other key is ErrBadAlgorithm. ML-DSA signs deterministically, so
// re-signing the same envelope gives the same bytes with either algorithm.
// Filling Producer.KeyID is the caller's responsibility.
func Sign(e Envelope, key crypto.Signer) (Envelope, error) {
	alg := Algorithm(key.Public())
	if alg == "" {
		return Envelope{}, ErrBadAlgorithm
	}
	if e.APIVersion == "" {
		e.APIVersion = APIVersionV1
	}
	if e.Kind == "" {
		e.Kind = KindEnvelope
	}
	msg, err := e.signingBytes()
	if err != nil {
		return Envelope{}, err
	}
	sig, err := SignMessage(key, msg)
	if err != nil {
		return Envelope{}, err
	}
	e.Signature = &Signature{Algorithm: alg, Value: base64.StdEncoding.EncodeToString(sig)}
	return e, nil
}

// SignMessage signs msg itself (no pre-hash) with an Ed25519 or ML-DSA key;
// ML-DSA signs deterministically.
func SignMessage(key crypto.Signer, msg []byte) ([]byte, error) {
	if k, ok := key.(*mldsa.PrivateKey); ok {
		return k.SignDeterministic(msg, nil)
	}
	return key.Sign(rand.Reader, msg, crypto.Hash(0))
}

// Algorithm names pub's signature algorithm: AlgorithmEd25519 or one of the
// AlgorithmMLDSA names; "" for any other key.
func Algorithm(pub crypto.PublicKey) string {
	switch k := pub.(type) {
	case ed25519.PublicKey:
		if len(k) == ed25519.PublicKeySize {
			return AlgorithmEd25519
		}
	case *mldsa.PublicKey:
		return k.Parameters().String()
	}
	return ""
}

// VerifyMessage reports whether sig is pub's signature over msg itself, for an
// Ed25519 or ML-DSA key; any other key never verifies.
func VerifyMessage(pub crypto.PublicKey, msg, sig []byte) bool {
	switch k := pub.(type) {
	case ed25519.PublicKey:
		return len(k) == ed25519.PublicKeySize && ed25519.Verify(k, msg, sig)
	case *mldsa.PublicKey:
		return mldsa.Verify(k, msg, sig, nil) == nil
	}
	return false
}

// PublicKeyBytes is the wire form of pub in a trust store or contributor key:
// the raw 32 bytes of an Ed25519 key (the original format) and the PKIX DER of
// an ML-DSA key, which names its algorithm. nil for any other key.
func PublicKeyBytes(pub crypto.PublicKey) []byte {
	switch Algorithm(pub) {
	case "":
		return nil
	case AlgorithmEd25519:
		return pub.(ed25519.PublicKey)
	}
	der, _ := x509.MarshalPKIXPublicKey(pub) // an ML-DSA key always marshals
	return der
}

// ParsePublicKeyBytes reads PublicKeyBytes back: 32 bytes are an Ed25519 key,
// anything else must be the PKIX DER of an Ed25519 or ML-DSA key.
func ParsePublicKeyBytes(raw []byte) (crypto.PublicKey, error) {
	if len(raw) == ed25519.PublicKeySize {
		return ed25519.PublicKey(raw), nil
	}
	pub, err := x509.ParsePKIXPublicKey(raw)
	if err != nil || Algorithm(pub) == "" {
		return nil, fmt.Errorf("evidence envelope: public key is neither a %d-byte Ed25519 key nor the PKIX DER of an Ed25519 or ML-DSA key", ed25519.PublicKeySize)
	}
	return pub, nil
}

// TrustEntry binds a key id to its public key AND the identity and scope it is
// authorized to claim. Binding the producer id to the key is what stops one
// trusted key from impersonating another producer; the optional allowlists scope
// which subjects it may report, which contract repos its evidence may reference
// and which provider repos its provisioning and usage reports may be about.
// Rotation is adding a new entry and removing the old one, so a producer's
// identity survives a key change without any key being able to assume another
// producer's identity.
type TrustEntry struct {
	// PublicKey verifies the signature: an ed25519.PublicKey or an
	// *mldsa.PublicKey. The envelope's signature algorithm must be this key's.
	PublicKey crypto.PublicKey
	// ProducerID is the ONLY producer id an envelope signed by this key may claim.
	// Empty means unbound (permitted only for a deliberately single-tenant store).
	ProducerID string
	// Subjects, when non-empty, is an allowlist of subject-name patterns
	// (path.Match globs) this key may report. Empty means any subject.
	Subjects []string
	// ContractRepos, when non-empty, is the allowlist of immutable contract-repo
	// prefixes evidence from this key may reference. Enforced at the ingestion seam.
	ContractRepos []string
	// AllowedObservationKinds, when non-empty, is the allowlist of observation
	// kinds this key may report. Empty means every kind except the
	// provider-reported ones (ResourceProvisioned and ResourceUsage), which a key
	// reports only when it lists them, so a team's runtime-evidence key cannot
	// certify its own resources as Ready or report their usage and cost.
	AllowedObservationKinds []string
	// ProviderRepos, when non-empty, is the allowlist of provider-contract
	// repository prefixes a provisioning or usage report from this key may be about: the
	// consumer's declared configuration or dependency ref must name a repository
	// under one of them. Empty means any provider. Enforced at the ingestion
	// seam, which holds the consumer contract.
	ProviderRepos []string
	// ExtensionRefs lists the extension capability refs this key may report
	// CapabilityObserved for; empty means none, whatever AllowedObservationKinds
	// says. A key with refs is an extension verifier and nothing else: it may
	// send only extension CapabilityObserved observations, never a runtime or
	// provider observation and never an empty set.
	ExtensionRefs []string
}

// KindAllowed reports whether this key may report observations of kind k.
func (t TrustEntry) KindAllowed(k evidence.ObservationKind) bool {
	if len(t.AllowedObservationKinds) == 0 {
		return !k.ProviderReported()
	}
	return slices.Contains(t.AllowedObservationKinds, string(k))
}

// TrustStore resolves a producer key id to its trust entry.
type TrustStore interface {
	Entry(keyID string) (TrustEntry, bool)
}

// MapTrustStore is an in-memory trust store keyed by key id.
type MapTrustStore map[string]TrustEntry

// Entry implements [TrustStore].
func (m MapTrustStore) Entry(keyID string) (TrustEntry, bool) {
	e, ok := m[keyID]
	return e, ok
}

// subjectAllowed reports whether name matches any allowed pattern (path.Match
// globs). An empty allowlist permits any subject.
func subjectAllowed(patterns []string, name string) bool {
	if len(patterns) == 0 {
		return true
	}
	for _, p := range patterns {
		if ok, err := path.Match(p, name); err == nil && ok {
			return true
		}
	}
	return false
}

// Verify checks structural validity, freshness and the signature (Ed25519 or
// ML-DSA, the trusted key's algorithm) against
// the trust store. now is the reference time for expiry (inject a fixed clock in
// tests). It returns a sentinel error (see the Err* vars) whose message never
// contains key or signature material.
func Verify(e Envelope, ts TrustStore, now time.Time) error {
	if err := e.validateStructure(); err != nil {
		return err
	}
	if e.Signature == nil {
		return ErrUnsignedEnvelope
	}
	if !slices.Contains([]string{AlgorithmEd25519, AlgorithmMLDSA44, AlgorithmMLDSA65, AlgorithmMLDSA87}, e.Signature.Algorithm) {
		return ErrBadAlgorithm
	}
	entry, ok := ts.Entry(e.Producer.KeyID)
	if !ok {
		return ErrUnknownKey
	}
	// The trusted key fixes the algorithm: an envelope never picks a weaker
	// one than its key's, and a key of one algorithm never checks another's.
	if e.Signature.Algorithm != Algorithm(entry.PublicKey) {
		return ErrBadAlgorithm
	}
	sig, err := base64.StdEncoding.DecodeString(e.Signature.Value)
	if err != nil {
		return ErrBadSignature
	}
	msg, err := e.signingBytes()
	if err != nil {
		return ErrBadSignature
	}
	if !VerifyMessage(entry.PublicKey, msg, sig) {
		return ErrBadSignature
	}
	if err := entry.authorize(e); err != nil {
		return err
	}
	if !e.ExpiresAt.IsZero() && now.After(e.ExpiresAt) {
		return ErrExpired
	}
	if !e.IssuedAt.IsZero() && now.Before(e.IssuedAt) {
		return ErrNotYetValid
	}
	return nil
}

// authorize runs after authentication: a trusted key may only sign as its bound
// producer, report subjects within its allowlist and report kinds it is granted,
// so a leaked or misused key cannot impersonate another producer, report an
// out-of-scope subject or certify provisioning it was never trusted with.
func (t TrustEntry) authorize(e Envelope) error {
	if t.ProducerID != "" && e.Producer.ID != t.ProducerID {
		return ErrProducerMismatch
	}
	if !subjectAllowed(t.Subjects, e.EvidenceSet.Subject.Name) {
		return ErrSubjectNotAllowed
	}
	for _, o := range e.EvidenceSet.Observations {
		if !t.KindAllowed(o.Kind) {
			return ErrKindNotAllowed
		}
		ext := o.Kind == evidence.CapabilityObserved && evidence.ExtensionSubject(o.Subject)
		if ext && !slices.Contains(t.ExtensionRefs, o.Subject.Name) {
			return ErrExtensionNotAllowed
		}
		if len(t.ExtensionRefs) > 0 && !ext {
			return ErrKindNotAllowed
		}
	}
	// An empty set is a runtime report: only a key granted a runtime kind may
	// send one, so a provisioning-only key or an extension verifier never
	// commits a runtime record.
	if len(e.EvidenceSet.Observations) == 0 && (!t.runtimeAllowed() || len(t.ExtensionRefs) > 0) {
		return ErrKindNotAllowed
	}
	return nil
}

// runtimeAllowed reports whether this key may report any kind other than the
// provider-reported ones.
func (t TrustEntry) runtimeAllowed() bool {
	return len(t.AllowedObservationKinds) == 0 || slices.ContainsFunc(t.AllowedObservationKinds, func(k string) bool {
		return !evidence.ObservationKind(k).ProviderReported()
	})
}

// validateStructure enforces version, kind, required identity fields and bounds.
func (e Envelope) validateStructure() error {
	switch {
	case e.APIVersion != APIVersionV1:
		return ErrUnsupportedVersion
	case e.Kind != KindEnvelope:
		return ErrUnsupportedKind
	case e.ID == "" || e.Producer.ID == "" || e.Producer.KeyID == "":
		return ErrMissingField
	case len(e.EvidenceSet.Observations) > MaxObservations:
		return ErrTooManyObs
	}
	return nil
}

// Decode strictly decodes envelope bytes: it rejects payloads over the size
// limit, rejects unknown fields, and validates version, kind, identity and
// bounds. It does NOT verify the signature — call [Verify] after Decode.
func Decode(data []byte) (Envelope, error) {
	if len(data) > MaxEnvelopeBytes {
		return Envelope{}, ErrTooLarge
	}
	var e Envelope
	// strictjson rejects unknown fields AND any trailing data — including a lone
	// '}' or ']', which json.Decoder.More silently accepts.
	if err := strictjson.Unmarshal(data, &e); err != nil {
		if errors.Is(err, strictjson.ErrTrailingData) {
			return Envelope{}, ErrTrailingData
		}
		return Envelope{}, fmt.Errorf("evidence envelope: decode: %w", err)
	}
	if err := e.validateStructure(); err != nil {
		return Envelope{}, err
	}
	return e, nil
}
