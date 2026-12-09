package evidenceenvelope

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/evidence"
)

// Fixed clock points around the envelope's validity window.
var (
	issued      = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	expires     = time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	validNow    = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	afterExpiry = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	beforeIssue = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
)

func prov() evidence.Provenance {
	return evidence.Provenance{Collector: "collector", DetectedAt: issued}
}

// keyPair derives a deterministic Ed25519 key pair from a fixed 32-byte seed
// pattern, so signatures are reproducible across runs.
func keyPair(pattern byte) (ed25519.PrivateKey, ed25519.PublicKey) {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = pattern
	}
	priv := ed25519.NewKeyFromSeed(seed)
	return priv, priv.Public().(ed25519.PublicKey)
}

// baseEnvelope is a structurally valid, unsigned envelope with one observation.
func baseEnvelope() Envelope {
	return Envelope{
		APIVersion: APIVersionV1,
		Kind:       KindEnvelope,
		ID:         "env-1",
		Producer:   Producer{ID: "prod-1", Version: "1.0", KeyID: "key-1"},
		Sequence:   7,
		IssuedAt:   issued,
		ExpiresAt:  expires,
		EvidenceSet: evidence.EvidenceSet{
			Subject:     evidence.SubjectRef{Kind: "service", Name: "orders"},
			ContractRef: "oci://example/orders:1.0",
			Source:      "collector",
			ObservedAt:  issued,
			Observations: []evidence.Observation{
				evidence.NewCapabilityObserved(
					evidence.SubjectRef{Kind: "capability", Name: "health"}, true, prov()),
			},
		},
	}
}

// badObsEnvelope carries an observation that fails validate() on marshal, so
// signingBytes (and thus json.Marshal) errors out.
func badObsEnvelope() Envelope {
	e := baseEnvelope()
	e.EvidenceSet.Observations = []evidence.Observation{{
		Kind:    "BadKind",
		Subject: evidence.SubjectRef{Kind: "x", Name: "y"},
		Outcome: evidence.Observed,
		Value:   json.RawMessage(`{}`),
	}}
	return e
}

func mustSign(t *testing.T, e Envelope, key crypto.Signer) Envelope {
	t.Helper()
	signed, err := Sign(e, key)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	return signed
}

func TestSignVerifyHappyPath(t *testing.T) {
	priv, pub := keyPair(1)
	ts := MapTrustStore{"key-1": TrustEntry{PublicKey: pub, ProducerID: "prod-1"}}

	signed := mustSign(t, baseEnvelope(), priv)
	if signed.Signature == nil {
		t.Fatal("Sign left Signature nil")
	}
	if signed.Signature.Algorithm != AlgorithmEd25519 {
		t.Errorf("algorithm = %q, want %q", signed.Signature.Algorithm, AlgorithmEd25519)
	}
	// Pre-set version/kind survive (false branch of the default fill-ins).
	if signed.APIVersion != APIVersionV1 || signed.Kind != KindEnvelope {
		t.Errorf("version/kind changed: %q/%q", signed.APIVersion, signed.Kind)
	}
	if err := Verify(signed, ts, validNow); err != nil {
		t.Fatalf("Verify happy path: %v", err)
	}
}

func TestSignDefaultsVersionKind(t *testing.T) {
	priv, _ := keyPair(1)
	e := baseEnvelope()
	e.APIVersion = ""
	e.Kind = ""

	signed := mustSign(t, e, priv)
	if signed.APIVersion != APIVersionV1 {
		t.Errorf("APIVersion default = %q, want %q", signed.APIVersion, APIVersionV1)
	}
	if signed.Kind != KindEnvelope {
		t.Errorf("Kind default = %q, want %q", signed.Kind, KindEnvelope)
	}
}

func TestSignMarshalError(t *testing.T) {
	priv, _ := keyPair(1)
	if _, err := Sign(badObsEnvelope(), priv); err == nil {
		t.Fatal("Sign should fail when an observation cannot marshal")
	}
}

// Round trip through Marshal -> Decode -> Verify proves canonicalJSON produces
// stable signing bytes regardless of transport re-encoding.
func TestRoundTripStability(t *testing.T) {
	priv, pub := keyPair(1)
	ts := MapTrustStore{"key-1": TrustEntry{PublicKey: pub, ProducerID: "prod-1"}}

	signed := mustSign(t, baseEnvelope(), priv)
	data, err := json.Marshal(signed)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	decoded, err := Decode(data)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if err := Verify(decoded, ts, validNow); err != nil {
		t.Fatalf("Verify after round trip: %v", err)
	}
}

func TestVerifyFailures(t *testing.T) {
	priv, pub := keyPair(1)
	ts := MapTrustStore{"key-1": TrustEntry{PublicKey: pub, ProducerID: "prod-1"}}

	cases := []struct {
		name   string
		mutate func(e *Envelope)
		now    time.Time
		want   error
	}{
		{"unsigned", func(e *Envelope) { e.Signature = nil }, validNow, ErrUnsignedEnvelope},
		{"bad-algorithm", func(e *Envelope) { e.Signature.Algorithm = "RSA" }, validNow, ErrBadAlgorithm},
		{"unknown-key", func(e *Envelope) { e.Producer.KeyID = "nope" }, validNow, ErrUnknownKey},
		{"not-base64", func(e *Envelope) { e.Signature.Value = "@@@not-base64@@@" }, validNow, ErrBadSignature},
		{"tampered-field", func(e *Envelope) { e.ID = "tampered" }, validNow, ErrBadSignature},
		{"tampered-signature", flipSignatureByte, validNow, ErrBadSignature},
		{"expired", func(e *Envelope) {}, afterExpiry, ErrExpired},
		{"not-yet-valid", func(e *Envelope) {}, beforeIssue, ErrNotYetValid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := mustSign(t, baseEnvelope(), priv)
			tc.mutate(&e)
			if err := Verify(e, ts, tc.now); !errors.Is(err, tc.want) {
				t.Fatalf("Verify = %v, want %v", err, tc.want)
			}
		})
	}
}

func flipSignatureByte(e *Envelope) {
	raw, err := base64.StdEncoding.DecodeString(e.Signature.Value)
	if err != nil {
		panic(err)
	}
	raw[0] ^= 0xff
	e.Signature.Value = base64.StdEncoding.EncodeToString(raw)
}

// A syntactically valid, trusted, base64 signature over an envelope whose
// evidence cannot marshal makes signingBytes fail inside Verify.
func TestVerifySigningBytesError(t *testing.T) {
	_, pub := keyPair(1)
	ts := MapTrustStore{"key-1": TrustEntry{PublicKey: pub, ProducerID: "prod-1"}}

	e := badObsEnvelope()
	e.Signature = &Signature{
		Algorithm: AlgorithmEd25519,
		Value:     base64.StdEncoding.EncodeToString([]byte("dummy")),
	}
	if err := Verify(e, ts, validNow); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("Verify = %v, want %v", err, ErrBadSignature)
	}
}

// validateStructure is exercised through both Verify and Decode.
func TestValidateStructure(t *testing.T) {
	_, pub := keyPair(1)
	ts := MapTrustStore{"key-1": TrustEntry{PublicKey: pub, ProducerID: "prod-1"}}

	cases := []struct {
		name       string
		mutate     func(e *Envelope)
		want       error
		skipDecode bool // too-many-obs cannot marshal / stays under the size limit
	}{
		{"bad-version", func(e *Envelope) { e.APIVersion = "bogus" }, ErrUnsupportedVersion, false},
		{"bad-kind", func(e *Envelope) { e.Kind = "bogus" }, ErrUnsupportedKind, false},
		{"missing-id", func(e *Envelope) { e.ID = "" }, ErrMissingField, false},
		{"missing-producer-id", func(e *Envelope) { e.Producer.ID = "" }, ErrMissingField, false},
		{"missing-producer-keyid", func(e *Envelope) { e.Producer.KeyID = "" }, ErrMissingField, false},
		{"too-many-obs", func(e *Envelope) {
			e.EvidenceSet.Observations = make([]evidence.Observation, MaxObservations+1)
		}, ErrTooManyObs, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := baseEnvelope()
			tc.mutate(&e)
			if err := Verify(e, ts, validNow); !errors.Is(err, tc.want) {
				t.Fatalf("Verify = %v, want %v", err, tc.want)
			}
			if tc.skipDecode {
				return
			}
			data, err := json.Marshal(e)
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			if _, err := Decode(data); !errors.Is(err, tc.want) {
				t.Fatalf("Decode = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestDecodeStrict(t *testing.T) {
	t.Run("unknown-field", func(t *testing.T) {
		data, err := json.Marshal(baseEnvelope())
		if err != nil {
			t.Fatalf("Marshal: %v", err)
		}
		var m map[string]any
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}
		m["bogusField"] = 1
		withExtra, err := json.Marshal(m)
		if err != nil {
			t.Fatalf("re-Marshal: %v", err)
		}
		if _, err := Decode(withExtra); err == nil {
			t.Fatal("Decode should reject unknown fields")
		}
	})

	t.Run("too-large", func(t *testing.T) {
		if _, err := Decode(make([]byte, MaxEnvelopeBytes+1)); !errors.Is(err, ErrTooLarge) {
			t.Fatalf("Decode = %v, want %v", err, ErrTooLarge)
		}
	})

	t.Run("malformed-json", func(t *testing.T) {
		if _, err := Decode([]byte("{not json")); err == nil {
			t.Fatal("Decode should reject malformed JSON")
		}
	})
}

func TestMapTrustStore(t *testing.T) {
	_, pub := keyPair(1)
	ts := MapTrustStore{"key-1": TrustEntry{PublicKey: pub, ProducerID: "prod-1"}}

	got, ok := ts.Entry("key-1")
	if !ok || !pub.Equal(got.PublicKey) || got.ProducerID != "prod-1" {
		t.Fatalf("Entry(hit) = %+v, %v", got, ok)
	}
	if _, ok := ts.Entry("missing"); ok {
		t.Fatal("Entry(miss) reported found")
	}
}

func TestVerifyAuthorization(t *testing.T) {
	priv, pub := keyPair(1)
	signed := mustSign(t, baseEnvelope(), priv) // producer prod-1, subject "orders"

	// A key bound to a DIFFERENT producer cannot be used to sign as prod-1.
	wrongProducer := MapTrustStore{"key-1": TrustEntry{PublicKey: pub, ProducerID: "prod-2"}}
	if err := Verify(signed, wrongProducer, validNow); !errors.Is(err, ErrProducerMismatch) {
		t.Errorf("cross-producer = %v, want ErrProducerMismatch", err)
	}

	// A subject outside the key's allowlist is rejected; one inside (incl. a glob) is allowed.
	outOfScope := MapTrustStore{"key-1": TrustEntry{PublicKey: pub, ProducerID: "prod-1", Subjects: []string{"payments"}}}
	if err := Verify(signed, outOfScope, validNow); !errors.Is(err, ErrSubjectNotAllowed) {
		t.Errorf("out-of-scope subject = %v, want ErrSubjectNotAllowed", err)
	}
	inScope := MapTrustStore{"key-1": TrustEntry{PublicKey: pub, ProducerID: "prod-1", Subjects: []string{"ord*"}}}
	if err := Verify(signed, inScope, validNow); err != nil {
		t.Errorf("in-scope subject (glob) = %v, want nil", err)
	}

	// An unbound entry (empty ProducerID) permits any producer — single-tenant use.
	unbound := MapTrustStore{"key-1": TrustEntry{PublicKey: pub}}
	if err := Verify(signed, unbound, validNow); err != nil {
		t.Errorf("unbound entry = %v, want nil", err)
	}
}

func TestCanonicalPreservesLargeSequence(t *testing.T) {
	priv, pub := keyPair(1)
	ts := MapTrustStore{"key-1": TrustEntry{PublicKey: pub, ProducerID: "prod-1"}}

	// Two sequences above 2^53 must produce DIFFERENT signing bytes (they both
	// round to the same float64, so this fails without exact-integer canonicaliza-
	// tion), proving the uint64 sequence is authenticated exactly.
	a := baseEnvelope()
	a.Sequence = 1<<53 + 1
	b := baseEnvelope()
	b.Sequence = 1<<53 + 2
	ab, _ := a.signingBytes()
	bb, _ := b.signingBytes()
	if string(ab) == string(bb) {
		t.Fatal("distinct large sequences produced identical signing bytes (float64 rounding)")
	}

	// Max uint64 signs, verifies, and is preserved exactly in the signing bytes.
	m := baseEnvelope()
	m.Sequence = ^uint64(0)
	signed := mustSign(t, m, priv)
	if err := Verify(signed, ts, validNow); err != nil {
		t.Fatalf("max-uint64 sequence verify: %v", err)
	}
	sb, _ := signed.signingBytes()
	if !strings.Contains(string(sb), "18446744073709551615") {
		t.Errorf("max uint64 not preserved exactly in signing bytes: %s", sb)
	}
}

func TestDecodeRejectsTrailingData(t *testing.T) {
	priv, _ := keyPair(1)
	signed := mustSign(t, baseEnvelope(), priv)
	data, err := json.Marshal(signed)
	if err != nil {
		t.Fatal(err)
	}
	// Trailing data after the envelope is rejected — including a lone '}' or ']',
	// the cases json.Decoder.More silently accepts (review section S8).
	for _, tail := range []string{`{"x":1}`, `}`, `]`, `[]`, `5`, `garbage`} {
		trailing := append(append([]byte(nil), data...), []byte(tail)...)
		if _, err := Decode(trailing); !errors.Is(err, ErrTrailingData) {
			t.Errorf("Decode(env+%q) = %v, want ErrTrailingData", tail, err)
		}
	}
	// The clean envelope still decodes.
	if _, err := Decode(data); err != nil {
		t.Fatalf("Decode(clean) = %v", err)
	}
}

// Sentinel messages must never leak public or private key material.
func TestErrorMessagesNoKeyLeak(t *testing.T) {
	priv, pub := keyPair(1)
	ts := MapTrustStore{"key-1": TrustEntry{PublicKey: pub, ProducerID: "prod-1"}}
	secrets := []string{
		string(pub),
		string(priv),
		base64.StdEncoding.EncodeToString(pub),
		base64.StdEncoding.EncodeToString(priv),
	}

	signed := mustSign(t, baseEnvelope(), priv)
	unknown := signed
	unknown.Producer.KeyID = "nope"
	tampered := signed
	tampered.ID = "tampered"

	errs := []error{
		Verify(unknown, ts, validNow),
		Verify(tampered, ts, validNow),
		Verify(signed, MapTrustStore{}, validNow),
	}
	for _, err := range errs {
		if err == nil {
			t.Fatal("expected an error")
		}
		for _, s := range secrets {
			if s != "" && strings.Contains(err.Error(), s) {
				t.Errorf("error message leaks key material: %q", err)
			}
		}
	}
}

func TestVerifyObservationKinds(t *testing.T) {
	priv, pub := keyPair(1)
	e := baseEnvelope()
	e.EvidenceSet.Observations = []evidence.Observation{evidence.NewResourceProvisioned(
		evidence.SubjectRef{Kind: "configuration", Name: "db"},
		evidence.ProvisionedObservation{Provider: "acme-db", Phase: evidence.PhaseReady}, prov())}
	provisioned := mustSign(t, e, priv)
	runtime := mustSign(t, baseEnvelope(), priv)
	emptyEnv := baseEnvelope()
	emptyEnv.EvidenceSet.Observations = nil
	empty := mustSign(t, emptyEnv, priv)
	entry := func(kinds ...string) MapTrustStore {
		return MapTrustStore{"key-1": TrustEntry{PublicKey: pub, ProducerID: "prod-1", AllowedObservationKinds: kinds}}
	}
	cases := []struct {
		name string
		env  Envelope
		ts   MapTrustStore
		want error
	}{
		{"empty list keeps runtime kinds", runtime, entry(), nil},
		{"empty list excludes ResourceProvisioned", provisioned, entry(), ErrKindNotAllowed},
		{"listed ResourceProvisioned", provisioned, entry("ResourceProvisioned"), nil},
		{"allowlist excludes unlisted kinds", runtime, entry("ResourceProvisioned"), ErrKindNotAllowed},
		{"empty set needs a runtime grant", empty, entry("ResourceProvisioned"), ErrKindNotAllowed},
		{"empty set with a runtime grant", empty, entry("ResourceProvisioned", "WorkloadObserved"), nil},
		{"empty set with the default grant", empty, entry(), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := Verify(tc.env, tc.ts, validNow); !errors.Is(err, tc.want) {
				t.Errorf("Verify = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestKindAllowedWithholdsUsageByDefault(t *testing.T) {
	if (TrustEntry{}).KindAllowed(evidence.ResourceUsage) {
		t.Error("an empty allowlist must withhold ResourceUsage")
	}
	if (TrustEntry{AllowedObservationKinds: []string{"ResourceProvisioned"}}).KindAllowed(evidence.ResourceUsage) {
		t.Error("a ResourceProvisioned grant must not grant ResourceUsage")
	}
	if !(TrustEntry{AllowedObservationKinds: []string{"ResourceUsage"}}).KindAllowed(evidence.ResourceUsage) {
		t.Error("a listed ResourceUsage must be allowed")
	}
	priv, pub := keyPair(1)
	e := baseEnvelope()
	e.EvidenceSet.Observations = []evidence.Observation{evidence.NewResourceUsage(
		evidence.SubjectRef{Kind: "configuration", Name: "db"},
		evidence.UsageObservation{Provider: "acme-db", Cost: &evidence.UsageCost{Amount: "1", Currency: "USD", Period: "P30D"}}, prov())}
	usage := mustSign(t, e, priv)
	for _, kinds := range [][]string{nil, {"ResourceProvisioned"}} {
		ts := MapTrustStore{"key-1": TrustEntry{PublicKey: pub, ProducerID: "prod-1", AllowedObservationKinds: kinds}}
		if err := Verify(usage, ts, validNow); !errors.Is(err, ErrKindNotAllowed) {
			t.Errorf("kinds %v: Verify = %v, want ErrKindNotAllowed", kinds, err)
		}
	}
}

func TestRuntimeAllowedIgnoresUsage(t *testing.T) {
	cases := []struct {
		kinds []string
		want  bool
	}{
		{nil, true},
		{[]string{"ResourceUsage"}, false},
		{[]string{"ResourceUsage", "ResourceProvisioned"}, false},
		{[]string{"ResourceUsage", "WorkloadObserved"}, true},
	}
	for _, tc := range cases {
		if got := (TrustEntry{AllowedObservationKinds: tc.kinds}).runtimeAllowed(); got != tc.want {
			t.Errorf("runtimeAllowed(%v) = %v, want %v", tc.kinds, got, tc.want)
		}
	}
}

func TestAuthorizeExtensionRefTable(t *testing.T) {
	priv, pub := keyPair(1)
	capSet := func(names ...string) Envelope {
		e := baseEnvelope()
		e.EvidenceSet.Observations = nil
		for _, n := range names {
			e.EvidenceSet.Observations = append(e.EvidenceSet.Observations, evidence.NewCapabilityObserved(
				evidence.SubjectRef{Kind: "capability", Name: n}, true, prov()))
		}
		return mustSign(t, e, priv)
	}
	runtimeEnv := baseEnvelope()
	runtimeEnv.EvidenceSet.Observations = []evidence.Observation{evidence.NewWorkloadObserved(
		evidence.SubjectRef{Kind: "service", Name: "orders"}, "service", prov())}
	workload := mustSign(t, runtimeEnv, priv)
	entry := func(kinds, refs []string) MapTrustStore {
		return MapTrustStore{"key-1": TrustEntry{PublicKey: pub, ProducerID: "prod-1", AllowedObservationKinds: kinds, ExtensionRefs: refs}}
	}
	capKinds := []string{"CapabilityObserved"}
	granted := []string{"x.acme.io/backup"}
	cases := []struct {
		name string
		env  Envelope
		ts   MapTrustStore
		want error
	}{
		{"no list", capSet("x.acme.io/backup"), entry(capKinds, nil), ErrExtensionNotAllowed},
		{"empty kinds", capSet("x.acme.io/backup"), entry(nil, nil), ErrExtensionNotAllowed},
		{"other ref", capSet("x.acme.io/restore"), entry(capKinds, granted), ErrExtensionNotAllowed},
		{"granted", capSet("x.acme.io/backup"), entry(capKinds, granted), nil},
		{"health on an ungranted key", capSet("health"), entry(nil, nil), nil},
		{"metrics on an ungranted key", capSet("metrics"), entry(capKinds, nil), nil},
		{"cap1 is not an extension subject", capSet("cap1"), entry(nil, nil), nil},
		{"granted key sends health", capSet("health"), entry(capKinds, granted), ErrKindNotAllowed},
		{"granted key sends a runtime kind", workload, entry(nil, granted), ErrKindNotAllowed},
		{"granted key sends an empty set", capSet(), entry(nil, granted), ErrKindNotAllowed},
		{"extension beside health on a granted key", capSet("x.acme.io/backup", "health"), entry(capKinds, granted), ErrKindNotAllowed},
		{"extension beside health on a runtime key", capSet("health", "x.acme.io/backup"), entry(nil, nil), ErrExtensionNotAllowed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := Verify(tc.env, tc.ts, validNow); !errors.Is(err, tc.want) {
				t.Errorf("Verify = %v, want %v", err, tc.want)
			}
		})
	}
}

// failingSigner holds an Ed25519 public key but cannot sign.
type failingSigner struct{ crypto.Signer }

func (failingSigner) Sign(_ io.Reader, _ []byte, _ crypto.SignerOpts) ([]byte, error) {
	return nil, errors.New("hsm offline")
}

// TestSignVerifyMLDSA: an envelope signed with an ML-DSA key verifies under
// its trusted key, deterministically, and never under a key of another
// algorithm or parameter set (sec-c SEC-C-095).
func TestSignVerifyMLDSA(t *testing.T) {
	edPriv, edPub := keyPair(1)
	for _, params := range []mldsa.Parameters{mldsa.MLDSA44(), mldsa.MLDSA65(), mldsa.MLDSA87()} {
		t.Run(params.String(), func(t *testing.T) {
			priv, _ := mldsa.GenerateKey(params)
			signed := mustSign(t, baseEnvelope(), priv)
			if signed.Signature.Algorithm != params.String() {
				t.Fatalf("algorithm = %q, want %q", signed.Signature.Algorithm, params.String())
			}
			if again := mustSign(t, baseEnvelope(), priv); again.Signature.Value != signed.Signature.Value {
				t.Error("re-signing the same envelope with ML-DSA changed the signature")
			}
			trusted := MapTrustStore{"key-1": TrustEntry{PublicKey: priv.PublicKey(), ProducerID: "prod-1"}}
			if err := Verify(signed, trusted, validNow); err != nil {
				t.Fatalf("Verify = %v", err)
			}
			other := mldsa.MLDSA44()
			if params == other {
				other = mldsa.MLDSA65()
			}
			otherKey, _ := mldsa.GenerateKey(other)
			edSigned := mustSign(t, baseEnvelope(), edPriv)
			for name, c := range map[string]struct {
				e   Envelope
				pub crypto.PublicKey
			}{
				"under an Ed25519 key":           {signed, edPub},
				"under another parameter set":    {signed, otherKey.PublicKey()},
				"Ed25519 envelope, ML-DSA key":   {edSigned, priv.PublicKey()},
				"claimed Ed25519, signed ML-DSA": {withAlgorithm(signed, AlgorithmEd25519), edPub},
				"mislabelled, its own key":       {withAlgorithm(signed, AlgorithmEd25519), priv.PublicKey()},
				"claimed ML-DSA, signed Ed25519": {withAlgorithm(edSigned, params.String()), priv.PublicKey()},
			} {
				ts := MapTrustStore{"key-1": TrustEntry{PublicKey: c.pub, ProducerID: "prod-1"}}
				if err := Verify(c.e, ts, validNow); err == nil {
					t.Errorf("%s: Verify accepted the envelope", name)
				}
			}
		})
	}
}

func withAlgorithm(e Envelope, alg string) Envelope {
	s := *e.Signature
	s.Algorithm = alg
	e.Signature = &s
	return e
}

func TestSignRefusesOtherKeysAndSignerErrors(t *testing.T) {
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if _, err := Sign(baseEnvelope(), ec); !errors.Is(err, ErrBadAlgorithm) {
		t.Errorf("Sign(ECDSA) = %v, want ErrBadAlgorithm", err)
	}
	priv, _ := keyPair(1)
	if _, err := Sign(baseEnvelope(), failingSigner{priv}); err == nil {
		t.Error("Sign kept going after the signer failed")
	}
	if VerifyMessage(ec.Public(), []byte("m"), []byte("s")) {
		t.Error("VerifyMessage accepted an ECDSA key")
	}
}

func TestPublicKeyBytesRoundTrip(t *testing.T) {
	_, edPub := keyPair(1)
	ml, _ := mldsa.GenerateKey(mldsa.MLDSA65())
	edDER, _ := x509.MarshalPKIXPublicKey(edPub)
	for name, c := range map[string]struct {
		raw  []byte
		want crypto.PublicKey
	}{
		"raw Ed25519":  {PublicKeyBytes(edPub), edPub},
		"PKIX Ed25519": {edDER, edPub},
		"PKIX ML-DSA":  {PublicKeyBytes(ml.PublicKey()), ml.PublicKey()},
	} {
		got, err := ParsePublicKeyBytes(c.raw)
		if err != nil || Algorithm(got) != Algorithm(c.want) || !c.want.(interface{ Equal(crypto.PublicKey) bool }).Equal(got) {
			t.Errorf("%s: ParsePublicKeyBytes = %v, %v", name, got, err)
		}
	}
	if len(PublicKeyBytes(edPub)) != ed25519.PublicKeySize {
		t.Error("an Ed25519 key no longer encodes as its raw 32 bytes")
	}
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ecDER, _ := x509.MarshalPKIXPublicKey(ec.Public())
	if PublicKeyBytes(ec.Public()) != nil {
		t.Error("PublicKeyBytes encoded an ECDSA key")
	}
	for name, raw := range map[string][]byte{"ECDSA": ecDER, "garbage": []byte("nope")} {
		if _, err := ParsePublicKeyBytes(raw); err == nil {
			t.Errorf("ParsePublicKeyBytes accepted %s", name)
		}
	}
	if Algorithm(ed25519.PublicKey([]byte("short"))) != "" {
		t.Error("a short Ed25519 key has an algorithm")
	}
}
