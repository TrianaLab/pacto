/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package loader

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/go-containerregistry/pkg/authn"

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
