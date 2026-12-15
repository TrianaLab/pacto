/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package settingsdecl

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/registry"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	core "github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/signing/testutil"
)

const issuer = "https://accounts.google.com"

// sigstore is a private Sigstore whose person signs declarations, and the
// policy that names the person an approver.
type sigstore struct {
	ss     *testutil.Sigstore
	policy core.ClassPolicy
}

func newSigstore(t *testing.T) *sigstore {
	t.Helper()
	ss := testutil.New(t)
	return &sigstore{ss: ss, policy: core.ClassPolicy{Signers: []core.PersonSigner{{Issuer: issuer, Subjects: `.*@acme\.com`, TrustedRoot: string(ss.RootJSON)}}}}
}

// sign is d signed keyless as email.
func (s *sigstore) sign(t *testing.T, email string, d core.SettingsDeclaration) []byte {
	t.Helper()
	tok := testutil.TokenWith(map[string]string{"sub": email, "email": email, "email_verified": "true", "iss": issuer})
	signer, err := signing.Keyless(s.ss.Fulcio, s.ss.TSA, "", func(context.Context) (string, error) { return tok, nil }, s.ss.Root)
	if err != nil {
		t.Fatal(err)
	}
	b, err := core.SignSettings(t.Context(), signer, d)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestClassPolicyFromReadsTheConfigMap: the policy is the ConfigMap key's;
// a missing ConfigMap is an error.
func TestClassPolicyFromReadsTheConfigMap(t *testing.T) {
	key := types.NamespacedName{Namespace: "default", Name: "pacto-policy"}
	read := ClassPolicyFrom(fake.NewClientBuilder().Build(), key)
	if _, err := read(t.Context()); err == nil {
		t.Fatal("a missing ConfigMap read as a policy")
	}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: key.Namespace, Name: key.Name}, Data: map[string]string{core.PolicyKey: "{}"}}
	if _, err := ClassPolicyFrom(fake.NewClientBuilder().WithObjects(cm).Build(), key)(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// TestOpenWithAnUnreadablePolicy: a policy that cannot be read applies
// nothing and says why.
func TestOpenWithAnUnreadablePolicy(t *testing.T) {
	read := func(context.Context) (core.ClassPolicy, error) { return core.ClassPolicy{}, errors.New("no policy") }
	if v, _, _, why := Open(t.Context(), read, nil, nil); v != nil || !strings.Contains(why, "no policy") {
		t.Fatalf("%v %q", v, why)
	}
}

// TestNewestReadsTheHighestSettingsTag: the newest declaration is the
// highest settings-<n>; a repository with none, or a tag that names
// nothing, has none; another artifact is an error.
func TestNewestReadsTheHighestSettingsTag(t *testing.T) {
	srv := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	repo, _ := ocireferrer.Open(oci.InstallationRepository(strings.TrimPrefix(srv.URL, "http://"), oci.SettingsRepository), ocireferrer.Options{})
	read := Newest(repo)
	if b, d, err := read(t.Context()); b != nil || d != "" || err != nil {
		t.Fatalf("an empty repository: %v %s %v", b, d, err)
	}
	s := newSigstore(t)
	var two []byte
	for _, tag := range []string{"settings-1", "settings-2"} {
		b := s.sign(t, "ana@acme.com", core.SettingsDeclaration{Values: "replicaCount: 2\n", Tag: tag})
		art := ocireferrer.Build(core.SettingsArtifactType, core.BundleMediaType, b, nil, nil)
		if err := ocireferrer.PushWriteOnce(t.Context(), repo, art, tag); err != nil {
			t.Fatal(err)
		}
		two = b
	}
	if b, d, err := read(t.Context()); string(b) != string(two) || !strings.HasPrefix(d, "sha256:") || err != nil {
		t.Fatalf("%s %s %v", b, d, err)
	}
	other := ocireferrer.Build("application/x-other", "application/x-other", []byte("x"), nil, nil)
	if err := ocireferrer.PushWriteOnce(t.Context(), repo, other, core.SettingsTagPrefix+"10"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := read(t.Context()); err == nil {
		t.Fatal("another artifact read as a declaration")
	}
	for status, code := range map[int]string{http.StatusNotFound: "NAME_UNKNOWN", http.StatusInternalServerError: "UNKNOWN"} {
		want := status != http.StatusNotFound
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"errors":[{"code":"`+code+`","message":"no repo"}]}`)
		}))
		t.Cleanup(srv.Close)
		r, _ := ocireferrer.Open(strings.TrimPrefix(srv.URL, "http://")+"/acme/pacto-settings", ocireferrer.Options{})
		if b, _, err := Newest(r)(t.Context()); b != nil || (err != nil) != want {
			t.Fatalf("listing answered %d: %v", status, err)
		}
	}
}

// TestNewestRefusesARetaggedDeclaration: the declaration signed for
// settings-1, re-tagged settings-9, is a replay, never the newest
// (sec-c p12 F1).
func TestNewestRefusesARetaggedDeclaration(t *testing.T) {
	srv := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)
	repo, _ := ocireferrer.Open(oci.InstallationRepository(strings.TrimPrefix(srv.URL, "http://"), oci.SettingsRepository), ocireferrer.Options{})
	one := newSigstore(t).sign(t, "ana@acme.com", core.SettingsDeclaration{Values: "replicaCount: 1\n", Tag: "settings-1"})
	if err := ocireferrer.PushWriteOnce(t.Context(), repo, ocireferrer.Build(core.SettingsArtifactType, core.BundleMediaType, one, nil, nil), "settings-9"); err != nil {
		t.Fatal(err)
	}
	if b, _, err := Newest(repo)(t.Context()); b != nil || !errors.Is(err, core.ErrDeclarationRetagged) {
		t.Fatalf("a re-tagged declaration: %v", err)
	}
}

// TestSeedTakesOnlyAVerifiedDeclaration: a child installation is seeded
// with the newest declaration of its registry once an approver signed it;
// none published seeds nothing, and a declaration no approver signed, an
// agent's sensitive key or a missing approver policy is refused with why.
func TestSeedTakesOnlyAVerifiedDeclaration(t *testing.T) {
	s := newSigstore(t)
	policy := func(context.Context) (core.ClassPolicy, error) { return s.policy, nil }
	person := s.sign(t, "ana@acme.com", core.SettingsDeclaration{Values: "profile: platform\nreplicaCount: 2\n"})
	agent := s.sign(t, "ana@acme.com", core.SettingsDeclaration{Values: "profile: platform\n", Agent: true, OnBehalfOf: "ana"})
	stranger := s.sign(t, "eve@evil.com", core.SettingsDeclaration{Values: "replicaCount: 2\n"})
	for _, c := range []struct {
		name   string
		bundle []byte
		digest string
		policy func(context.Context) (core.ClassPolicy, error)
		values bool
		why    string
	}{
		{"person", person, "sha256:a", policy, true, ""},
		{"none published", nil, "", policy, false, ""},
		{"agent sensitive key", agent, "sha256:b", policy, false, "SettingNeedsPerson"},
		{"no approver", stranger, "sha256:c", policy, false, "does not verify"},
		{"no policy", person, "sha256:d", nil, false, "no approver signer"},
	} {
		var asked string
		seed := Seed(func(_ context.Context, registry string) ([]byte, string, error) {
			asked = registry
			return c.bundle, c.digest, nil
		}, c.policy)
		values, digest, why, err := seed(t.Context(), "ghcr.io/acme/b")
		switch {
		case err != nil || asked != "ghcr.io/acme/b":
			t.Errorf("%s: err %v, read %q", c.name, err, asked)
		case c.values != (values != nil) || (values != nil && (values["replicaCount"] != 2 || digest != c.digest)):
			t.Errorf("%s: values %v digest %q", c.name, values, digest)
		case c.why == "" && why != "", c.why != "" && !strings.Contains(why, c.why):
			t.Errorf("%s: why %q, want %q", c.name, why, c.why)
		}
	}
	if _, _, _, err := Seed(func(context.Context, string) ([]byte, string, error) { return nil, "", io.ErrUnexpectedEOF }, policy)(t.Context(), "r"); err == nil {
		t.Error("a registry read failure is no error")
	}
}

// TestVerifiedTriesEverySigner: a signer under another trusted root is
// skipped for the next one the policy names; none verifying is an error.
func TestVerifiedTriesEverySigner(t *testing.T) {
	s := newSigstore(t)
	policy := s.policy
	policy.Signers = append([]core.PersonSigner{newSigstore(t).policy.Signers[0]}, policy.Signers...)
	signed := s.sign(t, "ana@acme.com", core.SettingsDeclaration{Values: "replicaCount: 2\n"})
	if _, err := Verified(signed, "", policy); err != nil {
		t.Fatal(err)
	}
	if _, err := Verified(signed, "", core.ClassPolicy{Signers: policy.Signers[:1]}); err == nil {
		t.Fatal("a declaration no signer verifies was verified")
	}
}

// TestSecretApproverNeedsAPolicy: with no delivery identity policy, or one
// that cannot be read, nobody grants a secret exception, whatever signed
// the artifact.
func TestSecretApproverNeedsAPolicy(t *testing.T) {
	if who := SecretApprover(nil, nil)(t.Context(), "reg.io/a", "sha256:a"); who != "" {
		t.Errorf("no policy: %q", who)
	}
	failing := func(context.Context) (core.ClassPolicy, error) { return core.ClassPolicy{}, errors.New("forbidden") }
	if who := SecretApprover(nil, failing)(t.Context(), "reg.io/a", "sha256:a"); who != "" {
		t.Errorf("unread policy: %q", who)
	}
	empty := func(context.Context) (core.ClassPolicy, error) { return core.ClassPolicy{}, nil }
	if who := SecretApprover(nil, empty)(t.Context(), "reg.io/a", "sha256:a"); who != "" {
		t.Errorf("a policy that names no signer: %q", who)
	}
}
