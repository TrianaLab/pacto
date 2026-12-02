package app

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
)

// helmSecret is a deployed Helm release record of release at version
// carrying config, encoded as Helm and the apiserver store it.
func helmSecret(release, version, status, config string) *unstructured.Unstructured {
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	_, _ = w.Write([]byte(`{"name":"` + release + `","config":` + config + `}`))
	_ = w.Close()
	data := base64.StdEncoding.EncodeToString([]byte(base64.StdEncoding.EncodeToString(z.Bytes())))
	u := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Secret",
		"metadata": map[string]any{"name": "sh.helm.release.v1." + release + ".v" + version, "namespace": "pacto-system",
			"labels": map[string]any{"owner": "helm", "name": release, "status": status, "version": version}},
		"data": map[string]any{"release": data}}}
	return u
}

// TestSettingsShowDeclaredVersusLiveDrift: the settings plan reads the
// values the deployed release runs with, names their source and lists each
// key the newest declaration sets differently, with a fix.
func TestSettingsShowDeclaredVersusLiveDrift(t *testing.T) {
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(),
		helmSecret("pacto", "1", "superseded", `{"profile":"observe"}`),
		helmSecret("pacto", "2", "deployed", `{"profile":"platform","dashboard":{"replicas":2}}`))
	live, err := ReadLiveValues(t.Context(), dyn, "pacto-system", "pacto")
	if err != nil || live.Source != "Helm release pacto-system/pacto v2" || live.Values["profile"] != "platform" {
		t.Fatalf("live = %+v, %v", live, err)
	}
	d := liveDrift(map[string]any{"profile": "govern", "dashboard": map[string]any{"replicas": float64(2)}}, live)
	if d == nil || len(d.Keys) != 1 || d.Keys[0].Key != "profile" || d.Keys[0].Declared != "govern" || d.Keys[0].Live != "platform" || d.Fix == "" {
		t.Fatalf("drift = %+v", d)
	}
	if liveDrift(nil, live) != nil || liveDrift(map[string]any{}, nil) != nil {
		t.Fatal("an unread side is unknown, never no drift")
	}
	if _, err := ReadLiveValues(t.Context(), dyn, "pacto-system", "other"); err == nil {
		t.Fatal("a release with no deployed record reads")
	}
}
