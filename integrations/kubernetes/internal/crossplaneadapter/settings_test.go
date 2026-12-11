/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"context"
	"errors"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/settings"
)

func pactoInstallation(kind string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": pactoInstallationGroup + "/v1", "kind": kind, "metadata": map[string]any{"name": "team-pacto"},
		"spec": map[string]any{"registry": "ghcr.io/acme/b", settingsField: map[string]any{"profile": "observe"}},
	}}
}

// TestSeedSettingsFromThePublishedBlock: a PactoInstallation composite takes
// spec.settings from the verified declaration in the child's registry, with
// its digest annotated, and never from the consumer's values; none
// published leaves the field out, a refused declaration refuses the change,
// a registry failure retries, and any other kind is untouched.
func TestSeedSettingsFromThePublishedBlock(t *testing.T) {
	values := map[string]any{"registry": "ghcr.io/acme/b"}
	seed := func(v map[string]any, digest, why string, err error) *Runner {
		return &Runner{Settings: func(_ context.Context, registry string) (map[string]any, string, string, error) {
			if registry != "ghcr.io/acme/b" {
				t.Errorf("seeded from %q", registry)
			}
			return v, digest, why, err
		}}
	}

	obj := pactoInstallation(pactoInstallationKind)
	r := seed(map[string]any{"profile": "platform", "replicaCount": 2}, "sha256:a", "", nil)
	if why, err := r.seedSettings(t.Context(), obj, values); why != "" || err != nil {
		t.Fatalf("why %q err %v", why, err)
	}
	got, _, _ := unstructured.NestedMap(obj.Object, "spec", settingsField)
	if got["profile"] != "platform" || got["replicaCount"] != float64(2) || obj.GetAnnotations()[settings.DigestAnnotation] != "sha256:a" {
		t.Errorf("seeded %v, annotations %v", got, obj.GetAnnotations())
	}
	_ = obj.DeepCopy() // the seeded values are types an unstructured object holds

	obj = pactoInstallation(pactoInstallationKind)
	if why, err := seed(nil, "", "", nil).seedSettings(t.Context(), obj, values); why != "" || err != nil {
		t.Fatalf("none published: why %q err %v", why, err)
	}
	if _, ok, _ := unstructured.NestedMap(obj.Object, "spec", settingsField); ok {
		t.Error("a consumer's spec.settings survives when no declaration is published")
	}
	if why, _ := seed(nil, "", "it does not verify", nil).seedSettings(t.Context(), pactoInstallation(pactoInstallationKind), values); why != "it does not verify" {
		t.Errorf("a refused declaration: why %q", why)
	}
	if _, err := seed(nil, "", "", errors.New("down")).seedSettings(t.Context(), pactoInstallation(pactoInstallationKind), values); err == nil {
		t.Error("a registry failure is not retried")
	}
	other := pactoInstallation("Bucket")
	if why, err := seed(nil, "", "refused", nil).seedSettings(t.Context(), other, values); why != "" || err != nil {
		t.Errorf("another kind: why %q err %v", why, err)
	}
	if _, ok, _ := unstructured.NestedMap(other.Object, "spec", settingsField); !ok {
		t.Error("another kind's spec was changed")
	}
}

// TestSeedSettingsEdges: no settings reader seeds nothing, and values no
// composite takes refuse the change.
func TestSeedSettingsEdges(t *testing.T) {
	values := map[string]any{"registry": "ghcr.io/acme/b"}
	if why, err := (&Runner{}).seedSettings(t.Context(), pactoInstallation(pactoInstallationKind), values); why != "" || err != nil {
		t.Errorf("no settings reader: why %q err %v", why, err)
	}
	r := &Runner{Settings: func(context.Context, string) (map[string]any, string, string, error) {
		return map[string]any{"bad": make(chan int)}, "sha256:b", "", nil
	}}
	if why, _ := r.seedSettings(t.Context(), pactoInstallation(pactoInstallationKind), values); !strings.Contains(why, "is no object the composite takes") {
		t.Errorf("values no composite takes: why %q", why)
	}
}
