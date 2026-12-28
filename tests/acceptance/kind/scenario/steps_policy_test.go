package main

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSignedPolicyValidate(t *testing.T) {
	for action, want := range map[string]string{
		"      - signedPolicy: {}\n": "signedPolicy needs ref",
		"      - signedPolicy: {ref: 'h:5000/acme/policy', key: k, predicateType: p, predicate: '{}'}\n":        "names a tag",
		"      - signedPolicy: {ref: 'h:5000/acme/policy:placement', key: k, predicateType: p}\n":               "signedPolicy needs predicate",
		"      - signedPolicy: {ref: 'h:5000/acme/policy:placement', key: k, predicateType: p, predicate: x}\n": "",
	} {
		if got := validateErr(t, action); (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", action, got, want)
		}
	}
}

// policyKey writes an Ed25519 key into a temporary directory and returns its
// path and public half.
func policyKey(t *testing.T) (string, ed25519.PublicKey) {
	t.Helper()
	dir := t.TempDir()
	if err := writeEd25519(dir, "policy"); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "policy.pub"))
	b, _ := pem.Decode(raw)
	pub, _ := x509.ParsePKIXPublicKey(b.Bytes)
	return filepath.Join(dir, "policy.key"), pub.(ed25519.PublicKey)
}

func TestPolicyBundleSignsTheStatement(t *testing.T) {
	key, pub := policyKey(t)
	b, err := policyBundle(key, "delivery.pacto.trianalab.io/placement/v1", "{rules: [{name: r, environments: [staging], namespace: team-b}]}", "2026-12-17T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		DSSE struct {
			Payload, PayloadType string
			Signatures           []struct{ Sig string }
		} `json:"dsseEnvelope"`
	}
	if err := json.Unmarshal(b, &doc); err != nil || len(doc.DSSE.Signatures) != 1 {
		t.Fatalf("%v %s", err, b)
	}
	payload, _ := base64.StdEncoding.DecodeString(doc.DSSE.Payload)
	sig, _ := base64.StdEncoding.DecodeString(doc.DSSE.Signatures[0].Sig)
	pae := fmt.Sprintf("DSSEv1 %d %s %d %s", len(doc.DSSE.PayloadType), doc.DSSE.PayloadType, len(payload), payload)
	if !ed25519.Verify(pub, []byte(pae), sig) {
		t.Error("the signature does not verify")
	}
	want := `{"_type":"https://in-toto.io/Statement/v1","predicate":{"at":"2026-12-17T00:00:00Z","rules":[{"environments":["staging"],"name":"r","namespace":"team-b"}]},"predicateType":"delivery.pacto.trianalab.io/placement/v1","subject":[]}`
	if string(payload) != want {
		t.Errorf("payload %s", payload)
	}
}

func TestPolicyBundleFailures(t *testing.T) {
	key, _ := policyKey(t)
	for name, tc := range map[string][2]string{
		"not an object": {key, "[1]"},
		"null":          {key, "~"},
		"no JSON":       {key, "{a: .inf}"},
		"no key":        {"/nope.key", "{}"},
	} {
		if _, err := policyBundle(tc[0], "p", tc[1], "now"); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestSignedPolicy(t *testing.T) {
	key, _ := policyKey(t)
	f := (&fake{}).on("oras push", ok("sha256:"+strings.Repeat("a", 64)+"\n"))
	tr := newRawRunner(t, steps(fmt.Sprintf(`      - signedPolicy: {ref: "127.0.0.1:5000/acme/policy:placement", key: %q, predicateType: p, predicate: "{rules: []}"}
        save: {var: PD, regex: 'sha256:[0-9a-f]{64}'}
`, key)), f, nil)
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
	argv := strings.Join(f.call(t, "oras push").Argv, " ")
	if !strings.Contains(argv, "--plain-http") || !strings.Contains(argv, "127.0.0.1:5000/acme/policy:placement ") ||
		!strings.HasSuffix(argv, ".json:application/vnd.dev.sigstore.bundle.v0.3+json") {
		t.Errorf("argv %s", argv)
	}
	if tr.vars.saved["PD"] != "sha256:"+strings.Repeat("a", 64) {
		t.Errorf("saved %v", tr.vars.saved)
	}
}

func TestSignedPolicyFailures(t *testing.T) {
	key, _ := policyKey(t)
	for name, tc := range map[string]struct {
		f      *fake
		action string
		want   string
	}{
		"push":      {(&fake{}).on("oras push", bad("denied")), fmt.Sprintf(`{ref: "h:1/p:t", key: %q, predicateType: p, predicate: "{}"}`, key), "oras pushes the signed p policy to h:1/p:t"},
		"predicate": {&fake{}, fmt.Sprintf(`{ref: "h:1/p:t", key: %q, predicateType: p, predicate: "[1]"}`, key), "is a YAML object"},
		"expand":    {&fake{}, `{ref: "h:1/p:t", key: "${NOPE}", predicateType: p, predicate: "{}"}`, "undefined variable NOPE"},
		"write":     {&fake{}, fmt.Sprintf(`{ref: "h:1/p:t", key: %q, predicateType: p, predicate: "{}"}`, key), "no such file"},
	} {
		t.Run(name, func(t *testing.T) {
			if name == "write" {
				t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "gone"))
			}
			tr := newRawRunner(t, steps("      - signedPolicy: "+tc.action+"\n"), tc.f, nil)
			if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
}
