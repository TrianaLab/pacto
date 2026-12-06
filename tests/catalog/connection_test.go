package catalog

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/catalogpack"
	producerpkg "github.com/trianalab/pacto/v4/pkg/producer"
)

// TestStarterOutputsNameTheSecretsTheyWrite: the starters that give the
// workload keys declare, in producers.yaml, the Secret their Compositions
// write and the keys it holds, and name no producer (the platform team
// installs their package); every other starter declares nothing, so no
// connection is wired for it (ConnectionOutputsUndeclared).
func TestStarterOutputsNameTheSecretsTheyWrite(t *testing.T) {
	want := map[string]string{"postgresql": "{name}-app", "oidc-auth": "{name}-oidc-client", "cache": "{name}-valkey-auth"}
	s := source(t)
	for _, e := range s.Bundles() {
		if e.Kind != catalogpack.KindOffering {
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
		if want[e.Name] == "" {
			if ok || bind.UndeclaredOutputs() == "" {
				t.Errorf("%s declares outputs: %+v", e.Name, bind)
			}
			continue
		}
		if !ok || "{name}"+strings.TrimPrefix(secret, "r") != want[e.Name] || bind.NamesProducer() {
			t.Errorf("%s: secret %q, names producer %v", e.Name, secret, bind.NamesProducer())
			continue
		}
		files, _ := filepath.Glob(filepath.Join(tree, "crossplane", e.Name, "composition-*.yaml"))
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			text := string(data)
			if !strings.Contains(text, strings.TrimPrefix(want[e.Name], "{name}")) ||
				slices.ContainsFunc(bind.Outputs.Keys, func(k string) bool { return !strings.Contains(text, k) }) {
				t.Errorf("%s: %s writes no Secret %s holding %v", e.Name, f, want[e.Name], bind.Outputs.Keys)
			}
		}
		if len(files) == 0 {
			t.Errorf("%s: no Composition", e.Name)
		}
	}
}
