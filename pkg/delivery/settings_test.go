package delivery_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// keyed is a signer and the verifier of its key.
func keyed(t *testing.T) (delivery.Signer, func([]byte) error) {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	kp, _ := signing.FromPrivateKey(priv)
	pub, _ := delivery.PublicKeyPEM(kp.GetPublicKey())
	verify, err := signing.OpenKey(delivery.TrustedKey{PublicKey: pub})
	if err != nil {
		t.Fatal(err)
	}
	return signing.Keyed(kp, ""), verify
}

// TestSettingsDeclarationRoundTrip: a signed declaration opens under its
// key, and is refused under a bad signature, as another predicate, past
// the size bound or with a subject that is not its values.
func TestSettingsDeclarationRoundTrip(t *testing.T) {
	s, verify := keyed(t)
	d := delivery.SettingsDeclaration{Values: "replicaCount: 2\n", Agent: true, OnBehalfOf: "ana", RollbackOf: "sha256:a"}
	b, err := delivery.SignSettings(t.Context(), s, d)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := delivery.OpenDeclaration(b, "", verify); err != nil || got != d {
		t.Fatalf("opened %+v, %v", got, err)
	}
	if _, err := delivery.OpenDeclaration(b, "", func([]byte) error { return errors.New("no") }); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Fatalf("a bad signature opened: %v", err)
	}
	snap, _ := signedSnapshot(t)
	if _, err := delivery.OpenDeclaration(snap, "", verify); err == nil {
		t.Fatal("a target snapshot opened as a settings declaration")
	}
	if _, err := delivery.SignSettings(t.Context(), s, delivery.SettingsDeclaration{Values: strings.Repeat("x", delivery.MaxSettingsBytes+1)}); err == nil {
		t.Fatal("an oversized document was signed")
	}
	payload, _ := json.Marshal(delivery.SettingsStatement{Type: delivery.StatementType, PredicateType: delivery.PredicateSettings,
		Subject: []delivery.Subject{{Name: "settings.yaml", Digest: map[string]string{"sha256": "00"}}}, Predicate: d})
	moved, _ := s.Sign(t.Context(), delivery.PayloadType, payload)
	if _, err := delivery.OpenDeclaration(moved, "", verify); err == nil || !strings.Contains(err.Error(), "subject") {
		t.Fatalf("a declaration about other values opened: %v", err)
	}
}

// TestDeclarationKind: a declaration opens only as the kind it declares.
func TestDeclarationKind(t *testing.T) {
	s, verify := keyed(t)
	b, err := delivery.SignSettings(t.Context(), s, delivery.SettingsDeclaration{Values: "replicaCount: 2\n"})
	if err != nil {
		t.Fatal(err)
	}
	ladder, _ := delivery.SignSettings(t.Context(), s, delivery.SettingsDeclaration{Values: "ladders: []\n", Kind: "ladder"})
	if _, err := delivery.OpenDeclaration(ladder, "", verify); err == nil || !strings.Contains(err.Error(), "declares ladder, not settings") {
		t.Fatalf("a signed platform map opened as settings: %v", err)
	}
	if got, err := delivery.OpenDeclaration(ladder, "ladder", verify); err != nil || got.Kind != "ladder" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := delivery.OpenDeclaration(b, "policy", verify); err == nil || !strings.Contains(err.Error(), "declares settings, not policy") {
		t.Fatalf("the settings opened as a gate: %v", err)
	}
}

// TestNewestSettingsTag: only settings-<n> tags with no leading zero
// count, and the highest n wins.
func TestNewestSettingsTag(t *testing.T) {
	if tag, n := delivery.NewestSettingsTag([]string{"settings-2", "settings-10", "settings-011", "settings-x", "latest"}); tag != "settings-10" || n != 10 {
		t.Fatalf("newest = %s %d", tag, n)
	}
	if tag, n := delivery.NewestTag([]string{"canary-3", "canary-1-2", "canary-12"}, "canary-"); tag != "canary-12" || n != 12 {
		t.Fatalf("%s %d", tag, n)
	}
	if tag, n := delivery.NewestSettingsTag(nil); tag != "" || n != 0 {
		t.Fatalf("newest of none = %s %d", tag, n)
	}
}

// TestDeclarationTagIsSigned: a declaration reads only under the tag it was
// signed for, so an older or another document's declaration re-tagged as
// the newest is refused before its signature is judged (sec-c p12 F1, F5).
func TestDeclarationTagIsSigned(t *testing.T) {
	s, _ := keyed(t)
	b, err := delivery.SignSettings(t.Context(), s, delivery.SettingsDeclaration{Values: "a: 1\n", Kind: "policy", Tag: "prod-approval-2"})
	if err != nil {
		t.Fatal(err)
	}
	if err := delivery.CheckDeclarationTag(b, "prod-approval-2"); err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{"prod-approval-3", "staging-approval-2", ""} {
		if err := delivery.CheckDeclarationTag(b, tag); !errors.Is(err, delivery.ErrDeclarationRetagged) {
			t.Errorf("%q: %v", tag, err)
		}
	}
	if err := delivery.CheckDeclarationTag([]byte("{"), "x-1"); err == nil {
		t.Fatal("no bundle read")
	}
	for tag, n := range map[string]int{"settings-12": 12, "prod-approval-2": 2, "ladder-x": 0, "": 0, "a--1": 1, "a-": 0} {
		if got := delivery.TagSeq(tag); got != n {
			t.Errorf("TagSeq(%q) = %d, want %d", tag, got, n)
		}
	}
}

// TestDeclarationRefusesSecret: a signed declaration whose values carry a
// credential is never opened, so the operator applies no declaration
// pushed around the block kernel with a secret in it (Lane K item 4).
func TestDeclarationRefusesSecret(t *testing.T) {
	s, verify := keyed(t)
	token := "ghp_" + strings.Repeat("aB3dE6gH9k", 3) + "Mn1pQ2" // assembled, so no file holds one
	b, err := delivery.SignSettings(t.Context(), s, delivery.SettingsDeclaration{Values: "backup:\n  token: " + token + "\n"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = delivery.OpenDeclaration(b, "", verify)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.SecretInBlock || strings.Contains(err.Error(), token) {
		t.Fatalf("a declaration carrying a token: %v", err)
	}
}
