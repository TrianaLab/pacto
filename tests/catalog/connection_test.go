package catalog

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/catalogpack"
	producerpkg "github.com/trianalab/pacto/v4/pkg/producer"
)

// composedSecret matches a Composition document that composes a Secret.
var composedSecret = regexp.MustCompile(`(?m)^\s*kind: Secret$`)

// TestStarterOutputsNameTheSecretsTheyWrite: the adapters of the starters
// that give the workload keys (postgresql, oidc-auth and cache) declare, in
// their producers.yaml, the Secret their Compositions write and the keys it
// holds; an implementing offering declares no outputs (its adapters carry
// them), and every other adapter declares no Secret, so no connection is
// wired for it (ConnectionOutputsUndeclared).
func TestStarterOutputsNameTheSecretsTheyWrite(t *testing.T) {
	want := map[string]string{"postgresql": "{name}-app", "oidc-auth": "{name}-oidc-client", "cache": "{name}-valkey-auth"}
	s := source(t)
	adapters := 0
	for _, e := range s.Bundles() {
		if e.Kind != catalogpack.KindOffering && e.Kind != catalogpack.KindAdapter {
			continue
		}
		b, err := s.Bundle(t.Context(), e)
		if err != nil {
			t.Fatal(err)
		}
		bind, err := producerpkg.ReadBinding(b.FS)
		if err != nil {
			t.Fatalf("%s: %v", e.Name, err)
		}
		secret, ok := bind.WorkloadSecret("r")
		if e.Kind == catalogpack.KindOffering {
			if bind != nil && bind.Implementing() && (ok || len(bind.Outputs.Keys) > 0) {
				t.Errorf("offering %s declares outputs its adapters carry: %+v", e.Name, bind.Outputs)
			}
			continue
		}
		if want[e.Interface] == "" {
			if ok {
				t.Errorf("adapter %s declares the Secret %s", e.Name, secret)
			}
			continue
		}
		adapters++
		if !ok || "{name}"+strings.TrimPrefix(secret, "r") != want[e.Interface] {
			t.Errorf("adapter %s: secret %q", e.Name, secret)
			continue
		}
		// A Composition that composes the Secret writes it with its keys; one
		// whose controller writes it (CloudNativePG's <name>-app) reports
		// that Secret, by name, on the composite's status. creates never
		// lists the Secret (outputs.keys gives it), so the Composition says.
		files, _ := filepath.Glob(filepath.Join(tree, e.Path, "crossplane", "composition-*.yaml"))
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			text := string(data)
			composes := composedSecret.MatchString(text)
			suffix := strings.TrimPrefix(want[e.Interface], "{name}")
			switch {
			case composes && (!strings.Contains(text, suffix) || slices.ContainsFunc(bind.Outputs.Keys, func(k string) bool { return !strings.Contains(text, k) })):
				t.Errorf("adapter %s: %s writes no Secret %s holding %v", e.Name, f, want[e.Interface], bind.Outputs.Keys)
			case !composes && !strings.Contains(text, "secretName: {{ $name }}"+suffix):
				t.Errorf("adapter %s: %s reports no Secret %s on the composite's status", e.Name, f, want[e.Interface])
			}
		}
		if len(files) == 0 {
			t.Errorf("adapter %s: no Composition", e.Name)
		}
	}
	if adapters < len(want) {
		t.Errorf("%d adapters of %v declare their Secret", adapters, want)
	}
}
