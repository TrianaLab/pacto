package catalog

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/cmd/gencatalogpack/catalogsrc"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	producerpkg "github.com/trianalab/pacto/v5/pkg/producer"
)

// composedSecret matches a Composition document that composes a Secret.
var composedSecret = regexp.MustCompile(`(?m)^\s*kind: Secret$`)

// TestStarterOutputsNameTheSecretsTheyWrite: the adapters of the starters
// that give the workload keys (postgresql, oidc-auth, cache, bucket, queue
// and vcluster) declare, in their producers.yaml, the Secret their Compositions
// write and the keys it holds; an implementing offering declares no outputs
// (its adapters carry them), and every other adapter declares no Secret, so
// no connection is wired for it (ConnectionOutputsUndeclared).
func TestStarterOutputsNameTheSecretsTheyWrite(t *testing.T) {
	want := map[string]string{"postgresql": "{name}-app", "oidc-auth": "{name}-oidc-client", "cache": "{name}-valkey-auth",
		"bucket": "{name}-s3", "vcluster": "{name}-kubeconfig", "queue": "{name}-nats"}
	s := source(t)
	adapters := 0
	for _, e := range s.Bundles() {
		if e.Kind != catalogpack.KindOffering && e.Kind != catalogpack.KindAdapter {
			continue
		}
		bind := bindingOf(t, s, e)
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
		compositionsWriteSecret(t, e.Name, filepath.Join(tree, e.Path), want[e.Interface], bind.Outputs.Keys)
	}
	if adapters < len(want) {
		t.Errorf("%d adapters of %v declare their Secret", adapters, want)
	}
}

// bindingOf is the producers file of the bundle e of s, nil for none.
func bindingOf(t *testing.T, s *catalogsrc.Source, e catalogsrc.Entry) *producerpkg.Binding {
	t.Helper()
	b, err := s.Bundle(t.Context(), e)
	if err != nil {
		t.Fatal(err)
	}
	bind, err := producerpkg.ReadBinding(b.FS)
	if err != nil {
		t.Fatalf("%s: %v", e.Name, err)
	}
	return bind
}

// compositionsWriteSecret checks each Composition of the adapter named name
// in dir against its connection Secret secret holding keys. A Composition
// that composes the Secret writes it with its keys; one whose controller
// writes it (CloudNativePG's <name>-app, a Terraform workspace's) reports
// that Secret, by name, on the composite's status (secretName, or the
// interface's passwordSecretName). creates never lists the Secret (outputs.keys
// gives it), so the Composition says.
func compositionsWriteSecret(t *testing.T, name, dir, secret string, keys []string) {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(dir, "crossplane", "composition-*.yaml"))
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		composes := composedSecret.MatchString(text)
		suffix := strings.TrimPrefix(secret, "{name}")
		switch {
		case composes && (!strings.Contains(text, suffix) ||
			slices.ContainsFunc(keys, func(k string) bool { return !strings.Contains(text, k) })):
			t.Errorf("adapter %s: %s writes no Secret %s holding %v", name, f, secret, keys)
		// CloudNativePG's Cluster name ($cluster) is the XR name cut to its 50 characters; a provider that names it in its own case (the Terraform provider) is matched case-insensitively.
		case !composes && !strings.Contains(strings.ToLower(text), strings.ToLower("secretName: {{ $name }}"+suffix)) && !strings.Contains(text, "secretName: {{ $cluster }}"+suffix):
			t.Errorf("adapter %s: %s reports no Secret %s on the composite's status", name, f, secret)
		}
	}
	if len(files) == 0 {
		t.Errorf("adapter %s: no Composition", name)
	}
}
