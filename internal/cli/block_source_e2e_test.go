package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/detect"
	"github.com/trianalab/pacto/v5/pkg/oci"
)

// TestBlockSourceApplierOverlapCLI (E79, conformance row "applier
// overlap"): the commands the kind scenario scenarios/idp-share-blocks.yaml (step overlap) runs.
// An agent publishes an Argo CD source over namespace payments with its
// own key, which the installation's advertisement read from the cluster
// (--detected k8s:) trusts for sources, reading sources.allowedHosts there
// (a trust file or a detection file the agent writes only drafts); a Flux source
// over the same namespace is refused ApplierOverlap naming both, with no
// intent.
func TestBlockSourceApplierOverlapCLI(t *testing.T) {
	w := newDeclareWorld(t)
	dir := t.TempDir()
	pubKey, priv, _ := ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(priv)
	spki, _ := x509.MarshalPKIXPublicKey(pubKey)
	// the trust file lists the agent's key as a publisher of sources: any
	// other key names no person and only drafts (unified audit R12-13)
	trustDoc, _ := json.Marshal(map[string]any{"sources": map[string]any{"allowedHosts": []string{"argo.acme.io"}},
		"publishers": []any{map[string]any{"key": string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: spki})), "kinds": []string{"source"}}}})
	key, trust := filepath.Join(dir, "agent.key"), filepath.Join(dir, "trust.yaml")
	if os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600) != nil ||
		os.WriteFile(trust, trustDoc, 0o600) != nil {
		t.Fatal("writing the key and trust file")
	}
	run := func(args ...string) (string, error) {
		svc := app.NewService(oci.NewClient(oci.NewKeychain(oci.EnvCredentialOptions()), oci.WithInsecureRegistries(w.host)), nil)
		root := newRootCommand(svc, VersionInfo{Version: "dev"}, defaultDeps())
		out := &bytes.Buffer{}
		root.SetOut(out)
		root.SetErr(&bytes.Buffer{})
		err := Execute(context.Background(), root, args)
		return out.String(), err
	}
	reg := w.host + "/acme"
	argo := `{"type":"argocd","url":"https://argo.acme.io","project":"payments","cluster":"eu-prod","namespace":"payments"}`
	// sec-c SEC-C3-AGENT-01: a trust file the caller writes judges the
	// change but never raises its key to a release signer: the publish
	// only drafts, for a person it must name.
	if out, err := run("block", "publish", "source/argo-prod", "--registry", reg, "--trust-file", trust, "--sign-key", key, "--rekor-url", "",
		"--values-json", argo, "-o", "json"); err == nil || !strings.Contains(err.Error(), "on_behalf_of") {
		t.Fatalf("a key only the caller's trust file lists published argo-prod: %v\n%s", err, out)
	}
	// sec-c SEC-C3-AGENT-04: a detection file the caller writes is a file
	// too: the same advertisement, forged by the agent, only drafts.
	detected := filepath.Join(dir, "detected.json")
	det, _ := json.Marshal(map[string]any{"schemaVersion": "1", "asOf": time.Now().UTC().Format(time.RFC3339), "installation": map[string]any{"registry": "",
		"blocks": map[string]any{"publishers": []any{map[string]any{"key": string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: spki})), "kinds": []string{"source"}}},
			"sources": map[string]any{"allowedHosts": []string{"argo.acme.io"}}}}})
	if os.WriteFile(detected, det, 0o600) != nil {
		t.Fatal("writing the detection file")
	}
	if out, err := run("block", "publish", "source/argo-prod", "--registry", reg, "--detected", detected, "--sign-key", key, "--rekor-url", "",
		"--values-json", argo, "-o", "json"); err == nil || !strings.Contains(err.Error(), "on_behalf_of") || strings.Contains(out, `"ref"`) {
		t.Fatalf("a key only the caller's detection file lists published argo-prod: %v\n%s", err, out)
	}
	// The installation's own advertisement, read from the cluster (a k8s:
	// detection of the operator's ConfigMap), trusts the key.
	fakeDetectionCluster(t, string(det))
	if out, err := run("block", "publish", "source/argo-prod", "--registry", reg, "--detected", "k8s:pacto-system/pacto-operator-detected", "--sign-key", key, "--rekor-url", "",
		"--values-json", argo, "-o", "json"); err != nil {
		t.Fatalf("publish argo-prod: %v\n%s", err, out)
	}
	out, _ := run("block", "plan", "source/flux-prod", "--registry", reg, "--trust-file", trust,
		"--values-json", `{"type":"flux","cluster":"eu-prod","namespace":"payments"}`, "-o", "json")
	assertApplierOverlapRefused(t, out)
}

// assertApplierOverlapRefused holds the JSON plan out to be refused
// ApplierOverlap, once, naming both appliers, with no intent.
func assertApplierOverlapRefused(t *testing.T, out string) {
	t.Helper()
	var plan struct {
		IntentDigest string `json:"intentDigest"`
		Refusals     []struct{ Code, Message string }
	}
	if err := json.Unmarshal([]byte(out), &plan); err != nil || plan.IntentDigest != "" || len(plan.Refusals) != 1 ||
		plan.Refusals[0].Code != "ApplierOverlap" || !strings.Contains(plan.Refusals[0].Message, "argocd source argo-prod") || !strings.Contains(plan.Refusals[0].Message, "flux source flux-prod") {
		t.Fatalf("%v %s", err, out)
	}
}

// fakeDetectionCluster points KUBECONFIG at an API server holding the
// operator's detection ConfigMap pacto-system/pacto-operator-detected with
// detected, labelled and owned by the operator's field manager; every other
// path is not found.
func fakeDetectionCluster(t *testing.T, detected string) {
	t.Helper()
	cm, _ := json.Marshal(map[string]any{"apiVersion": "v1", "kind": "ConfigMap",
		"metadata": map[string]any{"name": "pacto-operator-detected", "namespace": "pacto-system", "labels": map[string]any{detect.ManagedByLabel: detect.ManagedBy},
			"managedFields": []any{map[string]any{"manager": detect.FieldManager, "operation": "Apply", "fieldsType": "FieldsV1",
				"fieldsV1": map[string]any{"f:data": map[string]any{"f:" + detect.ConfigMapKey: map[string]any{}}}}}},
		"data": map[string]any{detect.ConfigMapKey: detected}})
	srv := testutil.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/namespaces/pacto-system/configmaps/pacto-operator-detected" {
			_, _ = w.Write(cm)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"kind":"Status","apiVersion":"v1","status":"Failure","reason":"NotFound","code":404}`))
	}))
	cfg := filepath.Join(t.TempDir(), "kubeconfig")
	mustWriteFile(t, cfg, "apiVersion: v1\nkind: Config\ncurrent-context: fake\n"+
		"clusters:\n- name: fake\n  cluster:\n    server: "+srv.URL+"\n"+
		"contexts:\n- name: fake\n  context:\n    cluster: fake\n    user: fake\n"+
		"users:\n- name: fake\n  user: {}\n")
	t.Setenv("KUBECONFIG", cfg)
}
