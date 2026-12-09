package delivery

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

func pubPEM(t *testing.T, pub any) string {
	t.Helper()
	s, err := PublicKeyPEM(pub)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func quoteYAML(s string) string { return `"` + strings.ReplaceAll(s, "\n", `\n`) + `"` }

// byName opens each key as a check that accepts the bundle naming it, so the
// stream scoping is tested without crypto; pkg/signing tests the crypto.
func byName(k TrustedKey) (func([]byte) error, error) {
	return func(b []byte) error {
		if string(b) != k.Name {
			return errors.New("signed by " + string(b))
		}
		return nil
	}, nil
}

func TestTrustScopesKeysToStreams(t *testing.T) {
	devPub, _, _ := ed25519.GenerateKey(rand.Reader)
	raw := "keys:\n" +
		"  - {name: dev, publicKey: " + quoteYAML(pubPEM(t, devPub)) + ", streams: ['*/dev/*']}\n" +
		"  - {name: prod, publicKey: " + quoteYAML(pubPEM(t, devPub)) + ", streams: ['*/prod/*']}\n" +
		"  - {name: prod-old, publicKey: " + quoteYAML(pubPEM(t, devPub)) + ", streams: ['*/prod/*']}\n" +
		"  - {name: ci, identity: ci@acme, issuer: https://issuer, trustedRoot: '{}', streams: ['*/ci/*']}\n"
	trust, err := ParseTrust([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	v, _ := trust.Verifier(byName)
	for _, c := range []struct {
		name, key, stream string
		ok                bool
	}{
		{"prod key, prod stream", "prod", "c/prod/payments", true},
		{"a rotated-out key still listed", "prod-old", "c/prod/payments", true},
		{"dev key, prod stream", "dev", "c/prod/payments", false},
		{"prod key, dev stream", "prod", "c/dev/payments", false},
		{"a stream no key covers", "prod", "c/test/payments", false},
		{"keyless", "ci", "c/ci/payments", true},
	} {
		if err := v(c.stream, 1, []byte(c.key)); (err == nil) != c.ok {
			t.Errorf("%s: err = %v", c.name, err)
		}
	}
	if k, ok := trust.For("c/ci/payments"); !ok || k.Name != "ci" {
		t.Errorf("For(ci) = %v %v", k, ok)
	}
	if _, ok := trust.For("c/test/payments"); ok {
		t.Error("For found a key for a stream no key covers")
	}
	if trust.Digest() == (TrustConfig{}).Digest() || !strings.HasPrefix(trust.Digest(), "sha256:") {
		t.Fatalf("digest = %s", trust.Digest())
	}
	if _, err := trust.Verifier(func(TrustedKey) (func([]byte) error, error) { return nil, errors.New("bad key") }); err == nil {
		t.Fatal("a key open refused still built a verifier")
	}

	bare, err := ParseTrust([]byte(pubPEM(t, devPub)))
	if err != nil {
		t.Fatal(err)
	}
	bv, _ := bare.Verifier(byName)
	if bv("any/stream/at-all", 1, []byte("")) != nil {
		t.Fatal("a bare public key does not cover every stream")
	}
}

func TestParseTrustRefuses(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	pemKey := quoteYAML(pubPEM(t, pub))
	for name, raw := range map[string]string{
		"not yaml":            "keys: [",
		"unknown field":       "keys: [{publicKey: " + pemKey + ", colour: red}]",
		"no keys":             "keys: []",
		"bad pattern":         "keys: [{publicKey: " + pemKey + ", streams: ['[']}]",
		"key and identity":    "keys: [{publicKey: " + pemKey + ", identity: a, issuer: b}]",
		"identity, no issuer": "keys: [{identity: a}]",
		"not pem":             "keys: [{publicKey: nope}]",
		"bad key":             "keys: [{publicKey: \"-----BEGIN PUBLIC KEY-----\\nAAAA\\n-----END PUBLIC KEY-----\\n\"}]",
		"bad trusted root":    "keys: [{identity: a, issuer: b, trustedRoot: nope}]",
		"keyless, no root":    "keys: [{identity: a, issuer: b}]",
		"the old roots field": "keys: [{identity: a, issuer: b, roots: x}]",
		"bare garbage pem":    "-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----\n",
		"unknown role":        "keys: [{publicKey: " + pemKey + ", role: auditor}]",
		"unnamed runner":      "keys: [{publicKey: " + pemKey + ", role: runner}]",
		"runner with streams": "keys: [{name: ci, publicKey: " + pemKey + ", role: runner, streams: ['*']}]",
		"runner bad key":      "keys: [{name: ci, publicKey: nope, role: runner}]",
		"recorder providers":  "keys: [{publicKey: " + pemKey + ", providers: [evals]}]",
	} {
		if _, err := ParseTrust([]byte(raw)); err == nil {
			t.Errorf("%s: parsed", name)
		}
	}
	if _, err := PublicKeyPEM(struct{}{}); err == nil {
		t.Fatal("an unsupported key marshalled")
	}
}

// TestTrustRevokesAKeyAfterASeq: a key with untilSeq refuses what it signs
// after it, on its own stream only, and holds what it signed up to it for the
// stream's chain to vouch for (HistoryOnly), while the key that replaced it
// signs on.
func TestTrustRevokesAKeyAfterASeq(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	raw := "keys:\n" +
		"  - {name: old, publicKey: " + quoteYAML(pubPEM(t, pub)) + ", streams: ['c/prod/payments'], untilSeq: 41, untilRecord: r41}\n" +
		"  - {name: new, publicKey: " + quoteYAML(pubPEM(t, pub)) + ", streams: ['*/prod/*']}\n"
	trust, err := ParseTrust([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	v, _ := trust.Verifier(byName)
	for _, c := range []struct {
		key, stream string
		seq         int64
		ok          bool
	}{
		{"old", "c/prod/payments", 41, false},
		{"old", "c/prod/payments", 42, false},
		{"old", "c/prod/orders", 1, false},
		{"new", "c/prod/payments", 42, true},
	} {
		err := v(c.stream, c.seq, []byte(c.key))
		if (err == nil) != c.ok {
			t.Errorf("%s at %s seq %d: err = %v", c.key, c.stream, c.seq, err)
		}
	}
	var h *HistoryOnly
	if err := v("c/prod/payments", 30, []byte("old")); !errors.As(err, &h) || h.Until != "r41" {
		t.Errorf("a revoked key's backdated record = %v, want held for r41's chain", err)
	}
	only := TrustConfig{Keys: trust.Keys[:1]}
	ov, _ := only.Verifier(byName)
	if err := ov("c/prod/payments", 42, []byte("old")); err == nil || !strings.Contains(err.Error(), "revoked after seq 41") {
		t.Errorf("a revoked key's refusal = %v", err)
	}
	// The revocation is named even when a later key fails to verify too.
	if err := v("c/prod/payments", 42, []byte("old")); err == nil || !strings.Contains(err.Error(), "revoked after seq 41") {
		t.Errorf("refusal = %v", err)
	}
	if _, err := ParseTrust([]byte("keys:\n  - {publicKey: " + quoteYAML(pubPEM(t, pub)) + ", untilSeq: -1}\n")); err == nil {
		t.Error("a negative untilSeq parsed")
	}
	for _, half := range []string{"untilSeq: 3", "untilRecord: r3"} {
		if _, err := ParseTrust([]byte("keys:\n  - {publicKey: " + quoteYAML(pubPEM(t, pub)) + ", " + half + "}\n")); err == nil || !strings.Contains(err.Error(), "go together") {
			t.Errorf("%s alone: err = %v", half, err)
		}
	}
}

// TestTrustRunnerKeys: a runner key verifies eval runners' answers only, and
// a record key records only, so neither can stand in for the other.
func TestTrustRunnerKeys(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	trust, err := ParseTrust([]byte("keys:\n" +
		"  - {name: recorder, publicKey: " + quoteYAML(pubPEM(t, pub)) + "}\n" +
		"  - {name: evals, publicKey: " + quoteYAML(pubPEM(t, pub)) + ", role: runner, providers: [evals]}\n" +
		"  - {name: ci, identity: ci@acme, issuer: https://issuer, trustedRoot: '{}', role: runner}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if p := trust.RunnerProviders(); len(p) != 1 || p[0] != "evals" {
		t.Errorf("runner providers: %v", p)
	}
	records, _ := trust.Verifier(byName)
	runners, err := trust.Runners(byName)
	if err != nil {
		t.Fatal(err)
	}
	if records("c/test/agent", 1, []byte("evals")) == nil || records("c/test/agent", 1, []byte("recorder")) != nil {
		t.Error("only the record key signs records")
	}
	if _, err := runners([]byte("recorder")); err == nil {
		t.Error("a record key signed a runner's answer")
	}
	for bundle, want := range map[string]string{"evals": "evals", "ci": "ci (ci@acme from https://issuer)"} {
		if got, err := runners([]byte(bundle)); err != nil || got != want {
			t.Errorf("%s: %q %v", bundle, got, err)
		}
	}
	if k, ok := trust.For("c/test/agent"); !ok || k.Name != "recorder" {
		t.Errorf("For names the record key: %+v", k)
	}
}

// TestRunnersRefuse: no runner key, or one that cannot be opened, verifies
// no answer.
func TestRunnersRefuse(t *testing.T) {
	none, _ := TrustConfig{Keys: []TrustedKey{{Name: "recorder"}}}.Runners(byName)
	if _, err := none([]byte("recorder")); err == nil || !strings.Contains(err.Error(), "no runner key is trusted") {
		t.Errorf("no runner keys: %v", err)
	}
	if _, err := RunnersOf([]TrustedKey{{Name: "ci"}}, func(TrustedKey) (func([]byte) error, error) { return nil, errors.New("bad") }); err == nil {
		t.Error("a runner key open refused still built a verifier")
	}
}

// TestTemplateKeys: a template key signs golden paths in the repositories its
// patterns match and takes no revocation or providers.
func TestTemplateKeys(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	key := quoteYAML(pubPEM(t, pub))
	trust, err := ParseTrust([]byte("keys:\n" +
		"  - {name: recorder, publicKey: " + key + "}\n" +
		"  - {name: paths, publicKey: " + key + ", role: template, streams: ['ghcr.io/acme/paths/*']}\n" +
		"  - {name: any-path, publicKey: " + key + ", role: template}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !trust.HasTemplateKeys() || (TrustConfig{Keys: []TrustedKey{{Name: "recorder"}}}).HasTemplateKeys() {
		t.Error("HasTemplateKeys")
	}
	names := func(keys []TrustedKey) (out []string) {
		for _, k := range keys {
			out = append(out, k.Name)
		}
		return out
	}
	if got := names(trust.TemplateKeys("ghcr.io/acme/paths/http-service")); strings.Join(got, ",") != "paths,any-path" {
		t.Errorf("a matching repository: %v", got)
	}
	if got := names(trust.TemplateKeys("ghcr.io/other/http-service")); strings.Join(got, ",") != "any-path" {
		t.Errorf("a repository the pattern misses: %v", got)
	}
	for name, extra := range map[string]string{
		"untilSeq":  "untilSeq: 3, untilRecord: r3",
		"providers": "providers: [evals]",
		"pattern":   "streams: ['[']",
	} {
		_, err := ParseTrust([]byte("keys:\n  - {name: p, publicKey: " + key + ", role: template, " + extra + "}\n"))
		if err == nil {
			t.Errorf("%s on a template key: accepted", name)
		}
	}
	if _, err := (TrustConfig{Keys: []TrustedKey{{Name: "p", Role: RoleTemplate}}}).Verifier(func(TrustedKey) (func([]byte) error, error) {
		return nil, errors.New("bad key")
	}); err == nil {
		t.Error("a template key that does not open was accepted")
	}
	if _, err := ParseTrust([]byte("keys:\n  - {name: p, publicKey: " + key + ", role: other}\n")); err == nil || !strings.Contains(err.Error(), "template") {
		t.Errorf("an unknown role: %v", err)
	}
}

// TestVerifierSkipsTemplateKeys: a template key never verifies a record, and
// For never names it.
func TestVerifierSkipsTemplateKeys(t *testing.T) {
	trust := TrustConfig{Keys: []TrustedKey{{Name: "paths", Role: RoleTemplate}}}
	v, err := trust.Verifier(byName)
	if err != nil {
		t.Fatal(err)
	}
	if v("c/prod/payments", 1, []byte("paths")) == nil {
		t.Error("a template key verified a record")
	}
	if _, ok := trust.For("c/prod/payments"); ok {
		t.Error("For named a template key")
	}
}

func TestProvisionKeysDropsUnscopedKeys(t *testing.T) {
	trust := TrustConfig{Keys: []TrustedKey{
		{Name: "any"}, // no streams: every stream, never a provision key
		{Name: "pattern", Streams: []string{"provisions/*"}},
		{Name: "scoped", Streams: []string{"c/*/*", "provisions/cid"}},
		{Name: "revoked", Streams: []string{"provisions/cid"}, UntilSeq: 3, UntilRecord: "r"},
		{Name: "runner", Role: RoleRunner, Streams: []string{"provisions/cid"}},
	}}
	got := trust.ProvisionKeys("cid")
	if len(got.Keys) != 1 || got.Keys[0].Name != "scoped" || strings.Join(got.Keys[0].Streams, ",") != "provisions/cid" {
		t.Fatalf("provision keys %+v", got)
	}
}

func TestProvisionKeysDropsOtherClusterStreams(t *testing.T) {
	trust := TrustConfig{Keys: []TrustedKey{{Name: "other", Streams: []string{"provisions/other"}}}}
	if got := trust.ProvisionKeys("cid"); len(got.Keys) != 0 {
		t.Fatalf("another cluster's key: %+v", got)
	}
}

// TestAutomaticJoinTrust: the hub recorder's key, scoped to the hub's
// environment streams only; no pin signer, or one that does not parse, is
// none with the reason.
func TestAutomaticJoinTrust(t *testing.T) {
	if tr, why := AutomaticJoinTrust(nil, "hub"); tr != nil || !strings.Contains(why, "names no recorder key") {
		t.Fatalf("no signer: %+v %q", tr, why)
	}
	if tr, why := AutomaticJoinTrust([]byte("-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----\n"), "hub"); tr != nil || !strings.Contains(why, "does not parse") {
		t.Fatalf("bad signer: %+v %q", tr, why)
	}
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	tr, why := AutomaticJoinTrust([]byte(pubPEM(t, pub)), "eu hub")
	if why != "" || tr == nil || len(tr.Keys) != 1 || tr.Keys[0].Name != "hub-recorder" || tr.Keys[0].Role != "" ||
		len(tr.Keys[0].Streams) != 1 || tr.Keys[0].Streams[0] != "environments/eu%20hub/*" {
		t.Fatalf("trust %+v %q", tr, why)
	}
}

// pqKeys are a classical (Ed25519) and an ML-DSA-65 record key.
func pqKeys(t *testing.T) (ed, pq TrustedKey) {
	t.Helper()
	edPub, _, _ := ed25519.GenerateKey(rand.Reader)
	ml, _ := mldsa.GenerateKey(mldsa.MLDSA65())
	return TrustedKey{Name: "ed", PublicKey: pubPEM(t, edPub)}, TrustedKey{Name: "ml", PublicKey: pubPEM(t, ml.Public())}
}

// pqRefused reports whether err is the PostQuantumSignatureRequired refusal.
func pqRefused(err error) bool {
	r, ok := refusal.As(err)
	return ok && r.Code == refusal.PostQuantumSignatureRequired
}

// TestTrustRequiresPostQuantum: under requirePostQuantum: [record] a
// classical record key that verifies is refused with
// PostQuantumSignatureRequired and an ML-DSA key verifies; without the rule a
// classical key keeps verifying.
func TestTrustRequiresPostQuantum(t *testing.T) {
	ed, pq := pqKeys(t)
	v, err := TrustConfig{Keys: []TrustedKey{ed, pq}, RequirePostQuantum: []string{KindRecord}}.Verifier(byName)
	if err != nil {
		t.Fatal(err)
	}
	if err := v("c/n/s", 1, []byte("ed")); !pqRefused(err) {
		t.Errorf("a classical key signed a record under the rule: %v", err)
	}
	if err := v("c/n/s", 1, []byte("ml")); err != nil {
		t.Errorf("an ML-DSA key: %v", err)
	}
	open, _ := TrustConfig{Keys: []TrustedKey{ed}}.Verifier(byName)
	if err := open("c/n/s", 1, []byte("ed")); err != nil {
		t.Errorf("without the rule a classical key verifies: %v", err)
	}
}

// TestTrustRequiresPostQuantumRunnersAndPolicy: runner and policy readers,
// which answer one error for all their keys, keep the refusal.
func TestTrustRequiresPostQuantumRunnersAndPolicy(t *testing.T) {
	red, rpq := pqKeys(t)
	ped := red
	red.Role, rpq.Role, ped.Role = RoleRunner, RoleRunner, RolePolicy
	runners, err := TrustConfig{Keys: []TrustedKey{red, rpq}, RequirePostQuantum: []string{RoleRunner}}.Runners(byName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runners([]byte("ed")); !pqRefused(err) {
		t.Errorf("a classical runner key under the rule: %v", err)
	}
	if name, err := runners([]byte("ml")); err != nil || name != "ml" {
		t.Errorf("an ML-DSA runner key: %q %v", name, err)
	}
	if _, err := runners([]byte("other")); err == nil || pqRefused(err) {
		t.Errorf("an unknown signer is not a post-quantum refusal: %v", err)
	}
	raw := "requirePostQuantum: [policy]\nkeys:\n  - name: ed\n    role: policy\n    publicKey: " + quoteYAML(ped.PublicKey) + "\n"
	verify, err := PolicyVerifier([]byte(raw), byName)
	if err != nil {
		t.Fatal(err)
	}
	if err := verify([]byte("ed")); !pqRefused(err) {
		t.Errorf("a classical policy key under the rule: %v", err)
	}
	if err := verify([]byte("other")); err == nil || pqRefused(err) {
		t.Errorf("an unknown policy signer: %v", err)
	}
}

// TestTrustRequiresPostQuantumClassicalSignature: a classical signature an
// ML-DSA key does not verify, and a keyless certificate, are refused with
// the code; an ML-DSA-sized or unreadable bundle keeps its own error.
func TestTrustRequiresPostQuantumClassicalSignature(t *testing.T) {
	_, pt := pqKeys(t)
	pt.Role = RoleTemplate
	cfg := TrustConfig{RequirePostQuantum: []string{RoleTemplate}}
	fail := func([]byte) error { return errors.New("no") }
	pass := func([]byte) error { return nil }
	sig := func(n int) []byte {
		return []byte(`{"dsseEnvelope":{"signatures":[{"sig":"` + base64.StdEncoding.EncodeToString(make([]byte, n)) + `"}]}}`)
	}
	msg := []byte(`{"messageSignature":{"signature":"` + base64.StdEncoding.EncodeToString(make([]byte, 72)) + `"}}`)
	keyless := TrustedKey{Role: RoleTemplate, Identity: "ci@acme", Issuer: "https://issuer"}
	for name, c := range map[string]struct {
		k       TrustedKey
		v       func([]byte) error
		bundle  []byte
		refused bool
	}{
		"Ed25519-sized signature":     {pt, fail, sig(64), true},
		"ML-DSA-sized signature":      {pt, fail, sig(mldsa.MLDSA44SignatureSize), false},
		"classical message signature": {pt, fail, msg, true},
		"unreadable bundle":           {pt, fail, []byte("not json"), false},
		"keyless certificate":         {keyless, pass, nil, true},
		"unnamed classical key":       {TrustedKey{Role: RoleTemplate}, pass, nil, true},
	} {
		err := cfg.PostQuantum(c.k, c.v)(c.bundle)
		if pqRefused(err) != c.refused || err == nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := cfg.PostQuantum(keyless, pass)(nil); !strings.Contains(fmt.Sprint(err), "keyless identity ci@acme") {
		t.Errorf("the refusal does not name the keyless identity: %v", err)
	}
}

// TestTrustRequiresPostQuantumConfig: an unknown kind is refused, derived
// configs keep the rule and the rule is in the digest a record cites.
func TestTrustRequiresPostQuantumConfig(t *testing.T) {
	ed, pq := pqKeys(t)
	if _, err := ParseTrust([]byte("requirePostQuantum: [records]\nkeys:\n  - publicKey: " + quoteYAML(pq.PublicKey) + "\n")); err == nil {
		t.Error("an unknown kind parsed")
	}
	cfg := TrustConfig{Keys: []TrustedKey{{Streams: []string{"pins/*", ProvisionIntentStream("u"), ProvisionIntentStream("h") + "/m"}}}, RequirePostQuantum: []string{KindRecord}}
	for name, d := range map[string]TrustConfig{"pins": cfg.PinKeys(), "provision": cfg.ProvisionKeys("u"), "handoff": cfg.HandoffKeys("h")} {
		if len(d.Keys) != 1 || !slices.Equal(d.RequirePostQuantum, cfg.RequirePostQuantum) {
			t.Errorf("%s keys drop the rule: %+v", name, d)
		}
	}
	if cfg.Digest() == (TrustConfig{Keys: cfg.Keys}).Digest() {
		t.Error("the rule is not in the digest a record cites")
	}
	if PostQuantumKey(TrustedKey{PublicKey: "junk"}) || PostQuantumKey(ed) || !PostQuantumKey(pq) {
		t.Error("PostQuantumKey misreads a key")
	}
}

// TestTrustRequiresPostQuantumPublisher: publisher is a kind the rule
// lists, and PostQuantumAs judges a key under the kind it is read for,
// whatever its role.
func TestTrustRequiresPostQuantumPublisher(t *testing.T) {
	ed, pq := pqKeys(t)
	cfg, err := ParseTrust([]byte("requirePostQuantum: [publisher]\nkeys:\n  - publicKey: " + quoteYAML(pq.PublicKey) + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	ok := func([]byte) error { return nil }
	if r, isRefusal := refusal.As(cfg.PostQuantumAs(KindPublisher, ed, ok)(nil)); !isRefusal || r.Code != refusal.PostQuantumSignatureRequired {
		t.Errorf("a classical publisher key verified under the rule: %v", r)
	}
	if cfg.PostQuantumAs(KindPublisher, pq, ok)(nil) != nil || cfg.PostQuantum(ed, ok)(nil) != nil {
		t.Error("an ML-DSA publisher key, or a record key the rule does not list, was refused")
	}
}

// TestClusterStatementsKeepPostQuantumRule: a target snapshot, and the
// adoptions statement read the same way, is verified key by key, and each
// key keeps the trust config's requirePostQuantum rule (sec-c P13b).
func TestClusterStatementsKeepPostQuantumRule(t *testing.T) {
	ed, _ := pqKeys(t)
	ed.Streams = []string{"c1/*/*"}
	trust := &TrustConfig{Keys: []TrustedKey{ed}, RequirePostQuantum: []string{KindRecord}}
	open := func(TrustedKey) (func([]byte) error, error) { return func([]byte) error { return nil }, nil }
	if _, err := verifyClusterStatement(nil, "target snapshots", "c1", trust, open); !pqRefused(errors.Unwrap(err)) {
		t.Errorf("a classical key verified a target snapshot under the rule: %v", err)
	}
}
