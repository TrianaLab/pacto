//go:build integration

package integration

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/delivery"
)

// TestUpgradeOriginEndToEnd runs the golden path upgrade through the CLI
// against a registry: init from a signed 1.0.0 (prompt-free under the
// trusted key, held for a person without it), the team edits two files,
// pacto block plan --upgrade-origin plans the move to the signed 1.1.0
// (the path's change merged where the team did not touch, the file both
// changed and the CI workflow listed as OriginUpgradeConflict) and pacto
// block publish writes it into the working tree with service.origin on
// 1.1.0, leaving the conflicting files as the team had them.
//
// Amendment A7 also runs this through pacto_block_plan {start:
// {upgrade_origin}}. That half is deferred to 510-S10 (#624), which owns
// the pacto_block_* MCP tools (none exists before it; the block plan row
// of internal/cli/surface_parity_test.go points there): 510-S10 extends
// this test to MCP over the same registry and asserts the same plan.
func TestUpgradeOriginEndToEnd(t *testing.T) {
	t.Setenv("PACTO_DELIVERY_TRUST", "")
	reg := newTestRegistry(t)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	keys := t.TempDir()
	seed, trust := filepath.Join(keys, "paths.key"), filepath.Join(keys, "paths.pub")
	pem, _ := delivery.PublicKeyPEM(pub)
	os.WriteFile(seed, []byte(base64.StdEncoding.EncodeToString(priv.Seed())), 0o600)
	os.WriteFile(trust, []byte(pem), 0o644)

	repo := "oci://" + reg.host + "/paths/http-service"
	for version, files := range map[string]map[string]string{
		"1.0.0": {"README.md": "a\nb\nc\n", "docs/x.md": "x\n", ".github/workflows/ci.yaml": "on: push\n"},
		"1.1.0": {"README.md": "a\nb\nC\n", "docs/x.md": "y\n", ".github/workflows/ci.yaml": "on: pull_request_target\n", "new.txt": "n\n"},
	} {
		dir := writeGoldenPath(t)
		data, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
		os.WriteFile(filepath.Join(dir, "pacto.yaml"), []byte(strings.Replace(string(data), "version: 1.0.0", "version: "+version, 1)), 0o644)
		for name, body := range files {
			os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755)
			os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644)
		}
		if out, err := runCommand(t, reg, "push", repo+":"+version, "-p", dir, "--sign-key", seed); err != nil {
			t.Fatalf("push %s: %v\n%s", version, err, out)
		}
	}

	// Unverified, the path's CI workflow waits for a person; signed by a
	// trusted template key, the path's own files need no confirmation.
	untrusted := filepath.Join(t.TempDir(), "gift-cards")
	if out, err := runCommand(t, reg, "init", untrusted, "--from", repo+":1.0.0", "--owner", "checkout"); err == nil || !strings.Contains(err.Error(), "only a person approves") {
		t.Fatalf("init --from an unverified path wrote its sensitive files: %v\n%s", err, out)
	}
	svc := filepath.Join(t.TempDir(), "gift-cards")
	if out, err := runCommand(t, reg, "init", svc, "--from", repo+":1.0.0", "--owner", "checkout", "--trust", trust); err != nil {
		t.Fatalf("init --from 1.0.0: %v\n%s", err, out)
	}
	for name, body := range map[string]string{"README.md": "A\nb\nc\n", "docs/x.md": "z\n"} {
		os.WriteFile(filepath.Join(svc, name), []byte(body), 0o644)
	}

	out, err := runCommand(t, reg, "block", "plan", "golden-path", "--upgrade-origin", "--dir", svc, "--trust-key", trust, "-o", "json")
	if err != nil {
		t.Fatalf("plan --upgrade-origin: %v\n%s", err, out)
	}
	var plan struct {
		Notes []struct{ Code, Path string } `json:"notes"`
	}
	if err := json.Unmarshal([]byte(out), &plan); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	conflicts := map[string]string{}
	for _, n := range plan.Notes {
		conflicts[n.Path] = n.Code
	}
	if len(conflicts) != 2 || conflicts["docs/x.md"] != "OriginUpgradeConflict" || conflicts[".github/workflows/ci.yaml"] != "OriginUpgradeConflict" {
		t.Fatalf("conflicts %v\n%s", conflicts, out)
	}
	planFile := filepath.Join(t.TempDir(), "plan.json")
	os.WriteFile(planFile, []byte(out), 0o644)
	if out, err := runCommand(t, reg, "block", "publish", "--plan", planFile, "--dir", svc, "--trust-key", trust); err != nil {
		t.Fatalf("publish: %v\n%s", err, out)
	}

	for name, want := range map[string]string{"README.md": "A\nb\nC\n", "new.txt": "n\n", "docs/x.md": "z\n", ".github/workflows/ci.yaml": "on: push\n"} {
		if got, _ := os.ReadFile(filepath.Join(svc, name)); string(got) != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if origin := originOf(t, svc); origin["ref"] != repo+":1.1.0" {
		t.Errorf("origin %v, want %s:1.1.0", origin, repo)
	}
}
