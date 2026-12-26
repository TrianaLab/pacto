package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/oci"
)

// TestBlockSourceApplierOverlapCLI (E79, conformance row "applier
// overlap"): the commands the kind scenario scenarios/idp-share-blocks.yaml (step overlap) runs.
// An agent publishes an Argo CD source over namespace payments with its
// own key, reading sources.allowedHosts from --trust-file; a Flux source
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
	if out, err := run("block", "publish", "source/argo-prod", "--registry", reg, "--trust-file", trust, "--sign-key", key, "--rekor-url", "",
		"--values-json", `{"type":"argocd","url":"https://argo.acme.io","project":"payments","cluster":"eu-prod","namespace":"payments"}`, "-o", "json"); err != nil {
		t.Fatalf("publish argo-prod: %v\n%s", err, out)
	}
	out, _ := run("block", "plan", "source/flux-prod", "--registry", reg, "--trust-file", trust,
		"--values-json", `{"type":"flux","cluster":"eu-prod","namespace":"payments"}`, "-o", "json")
	var plan struct {
		IntentDigest string `json:"intentDigest"`
		Refusals     []struct{ Code, Message string }
	}
	if err := json.Unmarshal([]byte(out), &plan); err != nil || plan.IntentDigest != "" || len(plan.Refusals) != 1 ||
		plan.Refusals[0].Code != "ApplierOverlap" || !strings.Contains(plan.Refusals[0].Message, "argocd argo-prod") || !strings.Contains(plan.Refusals[0].Message, "flux flux-prod") {
		t.Fatalf("%v %s", err, out)
	}
}
