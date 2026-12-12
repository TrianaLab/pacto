/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package loader

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestPullRefusesSecret: a bundle pushed around the block kernel that
// carries a credential is never loaded, so the operator applies nothing
// from it, and the error names the code and file, never the value (Lane K
// item 4).
func TestPullRefusesSecret(t *testing.T) {
	reg := newRecordingRegistry(t, false)
	key := "AKIA" + "Q3EGRTN5" + "UVWXYZ23" // assembled, so no file holds one
	c, err := contract.Parse(strings.NewReader(providerYAML))
	if err != nil {
		t.Fatal(err)
	}
	b := &contract.Bundle{Contract: c, FS: fstest.MapFS{
		"pacto.yaml":                &fstest.MapFile{Data: []byte(providerYAML)},
		"configuration/schema.json": &fstest.MapFile{Data: []byte(`{"type":"object"}`)},
		"backup.env":                &fstest.MapFile{Data: []byte("AWS_ACCESS_KEY_ID=" + key + "\n")},
	}}
	pusher := staticKeychain{auth: &authn.AuthConfig{Username: "pusher", Password: "push"}}
	if _, err := oci.NewClient(pusher).Push(t.Context(), reg.host+"/acme/leaky:1.0.0", b); err != nil {
		t.Fatal(err)
	}
	t.Setenv(InsecureRegistriesEnvVar, reg.host)
	_, err = NewOCIPuller().Pull(t.Context(), reg.host+"/acme/leaky:1.0.0", nil)
	if err == nil || !strings.Contains(err.Error(), string(refusal.SecretInBlock)) || !strings.Contains(err.Error(), "backup.env:1") || strings.Contains(err.Error(), key) {
		t.Fatalf("pull: %v", err)
	}
}

// TestPullSecretExceptionNeedsAPersonSigner: an exception file pushed beside
// a secret is honoured only when the approver the operator wires
// (settingsdecl.SecretApprover) names a person who signed the bundle; an
// agent or unknown signer, no approver at all, or an expired exception are
// refused (coordinator review of #665).
func TestPullSecretExceptionNeedsAPersonSigner(t *testing.T) {
	reg := newRecordingRegistry(t, false)
	key := "AKIA" + "Q3EGRTN5" + "UVWXYZ23" // assembled, so no file holds one
	push := func(repoTag string, until time.Time) {
		c, err := contract.Parse(strings.NewReader(providerYAML))
		if err != nil {
			t.Fatal(err)
		}
		b := &contract.Bundle{Contract: c, FS: fstest.MapFS{
			"pacto.yaml":                &fstest.MapFile{Data: []byte(providerYAML)},
			"configuration/schema.json": &fstest.MapFile{Data: []byte(`{"type":"object"}`)},
			"backup.env":                &fstest.MapFile{Data: []byte("AWS_ACCESS_KEY_ID=" + key + "\n")},
			block.SecretExceptionsFile: &fstest.MapFile{Data: []byte("exceptions:\n- file: backup.env\n  fingerprint: " + block.SecretFingerprint(key) +
				"\n  until: \"" + until.Format(time.DateOnly) + "\"\n  reason: a fixture key that opens nothing\n")},
		}}
		pusher := staticKeychain{auth: &authn.AuthConfig{Username: "pusher", Password: "push"}}
		if _, err := oci.NewClient(pusher).Push(t.Context(), reg.host+"/"+repoTag, b); err != nil {
			t.Fatal(err)
		}
	}
	push("acme/excepted:1.0.0", time.Now().AddDate(0, 0, 7))
	push("acme/expired:1.0.0", time.Now().AddDate(0, 0, -2))
	t.Setenv(InsecureRegistriesEnvVar, reg.host)
	person := func(context.Context, string, string) string { return "ana@acme.io" }
	nobody := func(context.Context, string, string) string { return "" }
	for name, c := range map[string]struct {
		ref     string
		approve func(context.Context, string, string) string
		loaded  bool
	}{
		"person-signed": {"acme/excepted:1.0.0", person, true},
		"agent-signed":  {"acme/excepted:1.0.0", nobody, false},
		"unsigned":      {"acme/excepted:1.0.0", nil, false},
		"expired":       {"acme/expired:1.0.0", person, false},
	} {
		l := New(WithSecretApprover(c.approve))
		_, err := l.oci.Pull(t.Context(), reg.host+"/"+c.ref, nil)
		if c.loaded != (err == nil) || err != nil && !strings.Contains(err.Error(), string(refusal.SecretInBlock)) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
