package evidenceingest

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/evidenceenvelope"
)

// trustDir writes files (name -> content) to a new directory; "<pub>" is
// replaced by a valid base64 Ed25519 public key.
func trustDir(t *testing.T, files map[string]string) string {
	t.Helper()
	pub, _ := testKeypair()
	dir := t.TempDir()
	for name, body := range files {
		body = strings.ReplaceAll(body, "<pub>", base64.StdEncoding.EncodeToString(pub))
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const trustHead = "apiVersion: pacto.dev/evidence-trust/v1\nkeys:\n"

// TestLoadStructuredTrustStore: a structured trust config binds each key's
// producer and allowlists, and every malformed entry is refused naming it.
func TestLoadStructuredTrustStore(t *testing.T) {
	ok := trustHead + "  - {keyId: k1, producerId: adapter, publicKeyFile: a.pub, allowedSubjects: [\"ghcr.io/a/*\"], " +
		"allowedObservationKinds: [ResourceProvisioned], allowedProviderRepos: [ghcr.io/platform, \"localhost:5001\"], " +
		"allowedContractRepos: [ghcr.io/a, ghcr.io/a/pacto-inferred/adapter]}\n" +
		"  - {keyId: k2, producerId: adapter, publicKeyFile: a.pub}\n" +
		"  - {keyId: k3, producerId: verifier, publicKeyFile: v.pub, allowedObservationKinds: [CapabilityObserved], allowedExtensionRefs: [example.com/x]}\n"
	dir := trustDir(t, map[string]string{"trust.yaml": ok, "a.pub": "<pub>", "v.pub": "<pub>"})
	ts, err := LoadTrustStore(filepath.Join(dir, "trust.yaml"))
	if err != nil || len(ts) != 3 || ts["k1"].ProducerID != "adapter" || len(ts["k1"].ProviderRepos) != 2 || len(ts["k3"].ExtensionRefs) != 1 {
		t.Fatalf("ts %+v, err %v", ts, err)
	}
	key := func(fields string) string {
		return trustHead + "  - {keyId: k1, producerId: adapter, publicKeyFile: a.pub" + fields + "}\n"
	}
	for name, c := range map[string]struct{ body, want string }{
		"unknown field":        {trustHead + "  - {keyId: k1, nope: x}\n", "field nope not found"},
		"apiVersion":           {"apiVersion: v0\nkeys: []\n", "unsupported apiVersion"},
		"no keys":              {trustHead, "no keys configured"},
		"bad key id":           {trustHead + "  - {keyId: \"a/b\", producerId: p, publicKeyFile: a.pub}\n", "invalid character"},
		"bad producer":         {trustHead + "  - {keyId: k1, producerId: \"\", publicKeyFile: a.pub}\n", "producer must not be empty"},
		"duplicate key":        {key("") + "  - {keyId: k1, producerId: adapter, publicKeyFile: a.pub}\n", "duplicate key id"},
		"no file":              {trustHead + "  - {keyId: k1, producerId: p}\n", "publicKeyFile is required"},
		"traversing file":      {trustHead + "  - {keyId: k1, producerId: p, publicKeyFile: ../a.pub}\n", "bare filename"},
		"contradictory":        {key("") + "  - {keyId: k2, producerId: other, publicKeyFile: a.pub}\n", "contradictory producers"},
		"missing key file":     {trustHead + "  - {keyId: k1, producerId: p, publicKeyFile: absent.pub}\n", "absent.pub"},
		"subject pattern":      {key(", allowedSubjects: [\"[\"]"), "malformed subject pattern"},
		"contract repo":        {key(", allowedContractRepos: [\"\"]"), "must not be empty"},
		"contribution":         {key(", allowedContractRepos: [ghcr.io/a/pacto-inferred/other]"), "a producer is granted only"},
		"kind":                 {key(", allowedObservationKinds: [Nope]"), "unknown observation kind"},
		"provider whitespace":  {key(", allowedObservationKinds: [ResourceProvisioned], allowedProviderRepos: [\"a b\"]"), "whitespace"},
		"provider scheme":      {key(", allowedObservationKinds: [ResourceProvisioned], allowedProviderRepos: [\"oci://a/b\"]"), "no scheme or digest"},
		"provider tag":         {key(", allowedObservationKinds: [ResourceProvisioned], allowedProviderRepos: [\"ghcr.io/a:1\"]"), "must not carry a tag"},
		"provider bare tag":    {key(", allowedObservationKinds: [ResourceProvisioned], allowedProviderRepos: [\"postgresql:16\"]"), "must not carry a tag"},
		"provider uppercase":   {key(", allowedObservationKinds: [ResourceProvisioned], allowedProviderRepos: [ghcr.io/A]"), "lowercase"},
		"provider inferred":    {key(", allowedObservationKinds: [ResourceProvisioned], allowedProviderRepos: [ghcr.io/a/pacto-inferred]"), "claim the external first"},
		"provider no kind":     {key(", allowedProviderRepos: [ghcr.io/a]"), "must list ResourceProvisioned"},
		"extension ref":        {key(", allowedObservationKinds: [CapabilityObserved], allowedExtensionRefs: [plain]"), "not a namespaced"},
		"extension twice":      {key(", allowedObservationKinds: [CapabilityObserved], allowedExtensionRefs: [example.com/x, example.com/x]"), "listed twice"},
		"extension wrong kind": {key(", allowedExtensionRefs: [example.com/x]"), "lists allowedObservationKinds: [CapabilityObserved]"},
	} {
		dir := trustDir(t, map[string]string{"trust.yml": c.body, "a.pub": "<pub>"})
		if _, err := LoadTrustStore(filepath.Join(dir, "trust.yml")); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
	if _, err := LoadStructuredTrustStore(filepath.Join(t.TempDir(), "absent.yaml")); err == nil {
		t.Error("an absent config loaded")
	}
}

// TestLoadTrustStoreBareKeys: a directory or file of *.pub keys binds each
// to the producer its filename names, for runtime evidence only.
func TestLoadTrustStoreBareKeys(t *testing.T) {
	dir := trustDir(t, map[string]string{"adapter__k1.pub": "<pub>", "k2.pub": "<pub>\n", "README": "x"})
	if err := os.Mkdir(filepath.Join(dir, "sub.pub"), 0o755); err != nil {
		t.Fatal(err)
	}
	ts, err := LoadTrustStore(dir)
	if err != nil || ts["k1"].ProducerID != "adapter" || ts["k2"].ProducerID != "k2" || len(ts) != 2 {
		t.Fatalf("ts %+v, err %v", ts, err)
	}
	if ts, err := LoadTrustStore(filepath.Join(dir, "k2.pub")); err != nil || len(ts) != 1 {
		t.Fatalf("one file: %+v %v", ts, err)
	}
	for name, files := range map[string]map[string]string{
		"duplicate":  {"a__k1.pub": "<pub>", "b__k1.pub": "<pub>"},
		"not base64": {"k1.pub": "!!"},
		"not a key":  {"k1.pub": base64.StdEncoding.EncodeToString([]byte("short"))},
		"no keys":    {"README": "x"},
	} {
		if _, err := LoadTrustStore(trustDir(t, files)); err == nil {
			t.Errorf("%s loaded", name)
		}
	}
	if _, err := LoadTrustStore(filepath.Join(t.TempDir(), "absent.pub")); err == nil {
		t.Error("an absent key loaded")
	}
}

// TestMergeManagedTrust: Pacto's managed keys join the person's, and a key
// id in both is refused.
func TestMergeManagedTrust(t *testing.T) {
	dir := trustDir(t, map[string]string{ManagedTrustFile: trustHead + "  - {keyId: k1, producerId: adapter, publicKeyFile: a.pub}\n", "a.pub": "<pub>"})
	ts := evidenceenvelope.MapTrustStore{}
	if err := MergeManagedTrust(ts, dir); err != nil || ts["k1"].ProducerID != "adapter" {
		t.Fatalf("ts %+v, err %v", ts, err)
	}
	if err := MergeManagedTrust(ts, dir); err == nil || !strings.Contains(err.Error(), "in both") {
		t.Fatalf("duplicate: %v", err)
	}
	if err := MergeManagedTrust(ts, t.TempDir()); err == nil {
		t.Fatal("an absent managed trust merged")
	}
}

// TestValidateKeyIdent: a key id or producer is a short ASCII name.
func TestValidateKeyIdent(t *testing.T) {
	for _, bad := range []string{"", strings.Repeat("a", 65), "a..b", ".a", "a_b"} {
		if ValidateKeyIdent("key id", bad) == nil {
			t.Errorf("%q passed", bad)
		}
	}
	if err := ValidateKeyIdent("key id", "adapter-1.2"); err != nil {
		t.Error(err)
	}
}

// TestTrustConfigRefusesInferredProviderRepo: no key may be scoped to an
// inferred contract repository, the prefix or one identity below it.
func TestTrustConfigRefusesInferredProviderRepo(t *testing.T) {
	t.Parallel()
	for _, p := range []string{"ghcr.io/acme/pacto-inferred", "ghcr.io/acme/pacto-inferred/stripe", "zot:5000/pacto-inferred/stripe"} {
		err := validateProviderScope(trustConfigKey{AllowedProviderRepos: []string{p}, AllowedObservationKinds: []string{string(evidence.ResourceProvisioned)}})
		if err == nil || !strings.Contains(err.Error(), "claim the external first") {
			t.Errorf("%s: %v", p, err)
		}
	}
	// A host named pacto-inferred is no inferred repository.
	if err := validateProviderScope(trustConfigKey{AllowedProviderRepos: []string{"pacto-inferred.example/acme/db"}, AllowedObservationKinds: []string{string(evidence.ResourceProvisioned)}}); err != nil {
		t.Error(err)
	}
}
