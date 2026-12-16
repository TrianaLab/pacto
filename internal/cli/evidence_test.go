package cli_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/cli"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/evidenceenvelope"
)

// runEvidence executes the CLI with args and returns stdout plus any error.
func runEvidence(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root := cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{Version: "dev"})
	root.SetArgs(args)
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&bytes.Buffer{})
	err := root.Execute()
	return out.String(), err
}

// writeEvidence marshals a valid EvidenceSet to disk and returns its path.
func writeEvidence(t *testing.T, dir string) string {
	t.Helper()
	prov := evidence.Provenance{Collector: "collector", DetectedAt: time.Unix(1000, 0).UTC()}
	set := evidence.EvidenceSet{
		Subject:      evidence.SubjectRef{Kind: "service", Name: "svc"},
		ContractRef:  "oci://ghcr.io/acme/svc:1.0.0",
		Source:       "test",
		ObservedAt:   time.Unix(1000, 0).UTC(),
		Observations: []evidence.Observation{evidence.NewCapabilityObserved(evidence.SubjectRef{Kind: "capability", Name: "cap1"}, true, prov)},
	}
	data, err := json.Marshal(set)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "evidence.json")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// setup mints a keypair (key id "k1") and an evidence file in a temp dir.
func setup(t *testing.T) (dir, keyPath, evidencePath string) {
	t.Helper()
	dir = t.TempDir()
	if _, err := runEvidence(t, "evidence", "keygen", "--out", dir, "--key-id", "k1"); err != nil {
		t.Fatalf("keygen: %v", err)
	}
	// Bind key k1 to producer "p" in the trust store ("<producer>__<keyId>.pub"),
	// matching the --producer p the sign helpers use.
	if err := os.Rename(filepath.Join(dir, "k1.pub"), filepath.Join(dir, "p__k1.pub")); err != nil {
		t.Fatal(err)
	}
	return dir, filepath.Join(dir, "k1.key"), writeEvidence(t, dir)
}

// signTo runs `evidence sign` and writes the envelope JSON to a file.
func signTo(t *testing.T, dir, keyPath, evidencePath string, extra ...string) string {
	t.Helper()
	args := append([]string{"evidence", "sign", "--key", keyPath, "--key-id", "k1", "--producer", "p", "--ttl", "0"}, extra...)
	args = append(args, evidencePath)
	out, err := runEvidence(t, args...)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	envPath := filepath.Join(dir, "envelope.json")
	if err := os.WriteFile(envPath, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
	return envPath
}

func TestEvidenceKeygen_TextAndJSON(t *testing.T) {
	dir := t.TempDir()
	out, err := runEvidence(t, "evidence", "keygen", "--out", dir, "--key-id", "k1")
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	if !strings.Contains(out, "key id:") || !strings.Contains(out, "k1") {
		t.Errorf("text output missing fields: %q", out)
	}
	for _, name := range []string{"k1.key", "k1.pub"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s not written: %v", name, err)
		}
	}
	info, _ := os.Stat(filepath.Join(dir, "k1.key"))
	if info.Mode().Perm() != 0o600 {
		t.Errorf("private key perms = %v, want 0600", info.Mode().Perm())
	}

	out, err = runEvidence(t, "evidence", "keygen", "--out", t.TempDir(), "--output-format", "json")
	if err != nil {
		t.Fatalf("keygen json: %v", err)
	}
	if !strings.Contains(out, `"keyId"`) || !strings.Contains(out, `"publicKey"`) {
		t.Errorf("json output missing fields: %q", out)
	}
}

func TestEvidenceKeygen_Error(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "afile")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// --out beneath a regular file cannot be created.
	if _, err := runEvidence(t, "evidence", "keygen", "--out", filepath.Join(file, "sub")); err == nil {
		t.Fatal("expected keygen error")
	}
}

func TestEvidenceSignVerify_Roundtrip(t *testing.T) {
	dir, keyPath, ev := setup(t)
	envPath := signTo(t, dir, keyPath, ev, "--id", "env-1", "--issued-at", "2020-01-01T00:00:00Z")

	out, err := runEvidence(t, "evidence", "verify", "--trust", dir, envPath)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !strings.Contains(out, "ok:") || !strings.Contains(out, "env-1") {
		t.Errorf("expected ok text, got %q", out)
	}

	// JSON output.
	out, err = runEvidence(t, "evidence", "verify", "--trust", dir, "--output-format", "json", envPath)
	if err != nil {
		t.Fatalf("verify json: %v", err)
	}
	if !strings.Contains(out, `"ok": true`) {
		t.Errorf("expected ok json, got %q", out)
	}
}

func TestEvidenceSign_DefaultIDAndNow(t *testing.T) {
	_, keyPath, ev := setup(t)
	// No --id, no --issued-at, default ttl: exercises content-hash id and now().
	out, err := runEvidence(t, "evidence", "sign", "--key", keyPath, "--key-id", "k1", "--producer", "p", ev)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if !strings.Contains(out, `"sha256:`) {
		t.Errorf("expected content-hash id, got %q", out)
	}
}

func TestEvidenceSign_Errors(t *testing.T) {
	_, keyPath, ev := setup(t)

	// Missing --producer -> app-layer error.
	if _, err := runEvidence(t, "evidence", "sign", "--key", keyPath, "--key-id", "k1", ev); err == nil {
		t.Error("expected error for missing producer")
	}
	// Bad --issued-at -> parse error.
	if _, err := runEvidence(t, "evidence", "sign", "--key", keyPath, "--key-id", "k1", "--producer", "p", "--issued-at", "nope", ev); err == nil {
		t.Error("expected error for bad issued-at")
	}
}

func TestEvidenceVerify_TamperedAndUnknownKey(t *testing.T) {
	dir, keyPath, ev := setup(t)
	envPath := signTo(t, dir, keyPath, ev, "--id", "env-1", "--issued-at", "2020-01-01T00:00:00Z")

	// Verify against an empty trust store -> unknown key -> non-zero exit.
	emptyTrust := t.TempDir()
	if _, err := os.Create(filepath.Join(emptyTrust, "unrelated.pub")); err != nil {
		t.Fatal(err)
	}
	// unrelated.pub is empty/undecodable -> operational trust-store error.
	if _, err := runEvidence(t, "evidence", "verify", "--trust", emptyTrust, envPath); err == nil {
		t.Error("expected trust-store error")
	}

	// Tamper the signature so the envelope still decodes but fails verification.
	data, _ := os.ReadFile(envPath)
	env, err := evidenceenvelope.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	env.Signature.Value = base64.StdEncoding.EncodeToString(make([]byte, 64))
	tamperedBytes, _ := json.Marshal(env)
	tamperedPath := filepath.Join(dir, "tampered.json")
	if err := os.WriteFile(tamperedPath, tamperedBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runEvidence(t, "evidence", "verify", "--trust", dir, tamperedPath)
	if err == nil {
		t.Fatal("expected verification failure exit")
	}
	if !strings.Contains(out, "FAILED") {
		t.Errorf("expected FAILED text, got %q", out)
	}
}

func TestEvidenceVerify_OperationalError(t *testing.T) {
	// Missing envelope file -> operational error.
	dir, _, _ := setup(t)
	if _, err := runEvidence(t, "evidence", "verify", "--trust", dir, "/nope/envelope.json"); err == nil {
		t.Error("expected error for missing envelope")
	}
}

func TestEvidenceVerify_PrintError(t *testing.T) {
	dir, keyPath, ev := setup(t)
	envPath := signTo(t, dir, keyPath, ev, "--id", "env-1", "--issued-at", "2020-01-01T00:00:00Z")

	// A failing writer makes JSON encoding of the result error out, covering the
	// print-error branch of the verify command.
	root := cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{Version: "dev"})
	root.SetArgs([]string{"evidence", "verify", "--trust", dir, "--output-format", "json", envPath})
	root.SetOut(failWriter{})
	root.SetErr(&bytes.Buffer{})
	if err := root.Execute(); err == nil {
		t.Fatal("expected print error")
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("write fail") }

// testSubject is a syntactically exact contract revision. The registry holding it
// is never contacted here: serve builds its store without any network I/O, so
// these tests are about the command wiring, not about reachability.
const testSubject = "oci://reg.example/team/orders@sha256:" +
	"1111111111111111111111111111111111111111111111111111111111111111"

func TestEvidenceServe_RequiresFlags(t *testing.T) {
	dir, _, _ := setup(t)
	// --trust is required, and so is --subject or --subject-prefix: there is no
	// default trust store and no default evidence location to fall back to.
	if _, err := runEvidence(t, "evidence", "serve"); err == nil {
		t.Error("expected required-flag error (--trust)")
	}
	if _, err := runEvidence(t, "evidence", "serve", "--trust", dir); err == nil || !strings.Contains(err.Error(), "set --subject or --subject-prefix") {
		t.Errorf("err = %v, want set --subject or --subject-prefix", err)
	}
}

func TestEvidenceServeNeedsSubjectOrPrefix(t *testing.T) {
	dir, _, _ := setup(t)
	// A prefix alone is enough: the command gets past the check and fails on
	// the invalid port, after the flags were accepted.
	if _, err := runEvidence(t, "evidence", "serve", "--port", "-1", "--trust", dir, "--subject-prefix", "oci://reg.example/acme/"); err == nil || strings.Contains(err.Error(), "set --subject") {
		t.Errorf("err = %v, want the listen error past the flag check", err)
	}
}

func TestEvidenceServe_ListenError(t *testing.T) {
	dir, _, _ := setup(t)
	if _, err := runEvidence(t, "evidence", "serve", "--port", "-1", "--trust", dir, "--subject", testSubject); err == nil {
		t.Error("expected listen error for invalid port")
	}
	// --listen-address supersedes --port and is exercised on the same error path.
	// A value with no port is rejected by net.Listen without any DNS lookup.
	if _, err := runEvidence(t, "evidence", "serve", "--listen-address", "missing-port", "--trust", dir, "--subject", testSubject); err == nil {
		t.Error("expected listen error for bad listen-address")
	}
}

func TestEvidenceServe_GracefulShutdown(t *testing.T) {
	dir, _, _ := setup(t)

	root := cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{Version: "dev"})
	// Two --subject values: the flag is repeatable, and a host serving several
	// contract revisions is the normal case, not the exotic one.
	root.SetArgs([]string{"evidence", "serve", "--port", "0", "--trust", dir,
		"--subject", testSubject,
		"--subject", "oci://reg.example/team/payments@sha256:" + strings.Repeat("2", 64)})
	root.SetOut(&bytes.Buffer{})
	var stderr bytes.Buffer
	root.SetErr(&stderr)

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	if err := root.ExecuteContext(ctx); err != nil {
		t.Fatalf("serve: %v", err)
	}
	if !strings.Contains(stderr.String(), "listening on http://") {
		t.Errorf("expected listening message, got %q", stderr.String())
	}
}

func TestEvidenceServe_RejectsAMutableSubject(t *testing.T) {
	dir, _, _ := setup(t)
	// A tag can be moved onto another manifest, so evidence stored against one
	// would silently change what it reports on. Only an exact digest is a subject.
	if _, err := runEvidence(t, "evidence", "serve", "--port", "0", "--trust", dir,
		"--subject", "oci://reg.example/team/orders:1.0.0"); err == nil {
		t.Error("expected a rejection of the mutable tag subject")
	}
}

func TestEvidenceSend(t *testing.T) {
	dir, keyPath, ev := setup(t)
	envPath := signTo(t, dir, keyPath, ev, "--id", "env-1", "--issued-at", "2020-01-01T00:00:00Z")

	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer ok.Close()

	out, err := runEvidence(t, "evidence", "send", "--url", ok.URL, envPath)
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if !strings.Contains(out, "ok") {
		t.Errorf("expected response body, got %q", out)
	}

	// Non-2xx -> non-zero exit, body still printed.
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer bad.Close()
	if _, err := runEvidence(t, "evidence", "send", "--url", bad.URL, envPath); err == nil {
		t.Error("expected non-2xx exit")
	}

	// Missing --url.
	if _, err := runEvidence(t, "evidence", "send", envPath); err == nil {
		t.Error("expected required --url error")
	}

	// Read error from a missing envelope file.
	if _, err := runEvidence(t, "evidence", "send", "--url", ok.URL, "/nope/envelope.json"); err == nil {
		t.Error("expected read error")
	}
}

func TestEvidenceProvisionedCommand(t *testing.T) {
	ref := "oci://ghcr.io/acme/orders@sha256:" + strings.Repeat("a", 64)
	out, err := runEvidence(t, "evidence", "provisioned", "--contract", ref, "--configuration", "db",
		"--provider", "acme-db", "--phase", "Ready", "--environment", "production", "--external-ref", "orders-db",
		"--observed-at", "2026-11-06T10:00:00Z", "--collector", "adapter")
	if err != nil {
		t.Fatalf("provisioned: %v", err)
	}
	var set evidence.EvidenceSet
	if err := json.Unmarshal([]byte(out), &set); err != nil {
		t.Fatalf("decode %q: %v", out, err)
	}
	if errs := evidence.ValidateEvidenceSet(set); len(errs) > 0 {
		t.Fatalf("invalid set: %v", errs)
	}
	if set.Subject.Name != "ghcr.io/acme/orders/production/configuration/db" || set.Source != "adapter" {
		t.Errorf("set = %+v", set)
	}

	// The printed set is what sign reads from stdin.
	_, keyPath, _ := setup(t)
	root := cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{Version: "dev"})
	root.SetArgs([]string{"evidence", "sign", "--key", keyPath, "--key-id", "k1", "--producer", "p", "-"})
	root.SetIn(strings.NewReader(out))
	var signed bytes.Buffer
	root.SetOut(&signed)
	root.SetErr(&bytes.Buffer{})
	if err := root.Execute(); err != nil || !strings.Contains(signed.String(), "ResourceProvisioned") {
		t.Errorf("sign from stdin: %v %s", err, signed.String())
	}

	for name, args := range map[string][]string{
		"bad observed-at": {"--configuration", "db", "--provider", "acme-db", "--phase", "Ready", "--observed-at", "nope"},
		"control char":    {"--configuration", "db", "--provider", "acme-db", "--phase", "Ready", "--external-ref", "x\ny"},
	} {
		if _, err := runEvidence(t, append([]string{"evidence", "provisioned", "--contract", ref}, args...)...); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestEvidenceUsageCommand(t *testing.T) {
	ref := "oci://ghcr.io/acme/orders@sha256:" + strings.Repeat("a", 64)
	out, err := runEvidence(t, "evidence", "usage", "--contract", ref, "--configuration", "db",
		"--provider", "acme-db", "--environment", "production", "--external-ref", "orders-db",
		"--metric", "storage-used=31:Gi", "--metric", "connections=12", "--cost", "212.40:USD:P30D",
		"--observed-at", "2026-11-06T10:00:00Z", "--collector", "adapter")
	if err != nil {
		t.Fatalf("usage: %v", err)
	}
	var set evidence.EvidenceSet
	if err := json.Unmarshal([]byte(out), &set); err != nil {
		t.Fatalf("decode %q: %v", out, err)
	}
	if errs := evidence.ValidateEvidenceSet(set); len(errs) > 0 {
		t.Fatalf("invalid set: %v", errs)
	}
	if set.Subject.Name != "ghcr.io/acme/orders/production/usage/configuration/db" || set.Source != "adapter" {
		t.Errorf("set = %+v", set)
	}
	u, err := set.Observations[0].GetUsageObservation()
	if err != nil || len(u.Metrics) != 2 || u.Metrics[0] != (evidence.UsageMetric{Name: "storage-used", Value: 31, Unit: "Gi"}) ||
		u.Metrics[1] != (evidence.UsageMetric{Name: "connections", Value: 12}) || *u.Cost != (evidence.UsageCost{Amount: "212.40", Currency: "USD", Period: "P30D"}) {
		t.Errorf("usage = %+v %v", u, err)
	}

	base := []string{"evidence", "usage", "--contract", ref, "--configuration", "db", "--provider", "acme-db"}
	for name, args := range map[string][]string{
		"metric without value": {"--metric", "storage-used"},
		"metric value":         {"--metric", "storage-used=lots:Gi"},
		"metric NaN":           {"--metric", "storage-used=NaN"},
		"cost parts":           {"--cost", "212.40:USD"},
		"cost currency":        {"--cost", "212.40:usd:P30D"},
		"no figures":           {},
		"bad observed-at":      {"--cost", "1:USD:P1D", "--observed-at", "nope"},
	} {
		if _, err := runEvidence(t, append(append([]string{}, base...), args...)...); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestEvidenceServeClusterNameNeedsID(t *testing.T) {
	dir, _, _ := setup(t)
	for _, flag := range []string{"--cluster-name", "--cluster-name-source"} {
		_, err := runEvidence(t, "evidence", "serve", "--port", "0", "--trust", dir, "--subject", testSubject, flag, "eu-prod")
		if err == nil || !strings.Contains(err.Error(), "need --cluster-id") {
			t.Errorf("%s alone: err = %v; want it to need --cluster-id", flag, err)
		}
	}
	// With an id the flags reach the server, which validates them at start.
	_, err := runEvidence(t, "evidence", "serve", "--port", "0", "--trust", dir, "--subject", testSubject,
		"--cluster-id", "uid-a", "--cluster-name", "eu-prod", "--cluster-name-source", "guess")
	if err == nil || !strings.Contains(err.Error(), "invalid cluster name") {
		t.Errorf("err = %v; want the name source refused at start", err)
	}
}

func TestEvidenceProvisionedExpiryFlags(t *testing.T) {
	ref := "oci://ghcr.io/acme/orders@sha256:" + strings.Repeat("a", 64)
	base := []string{"evidence", "provisioned", "--contract", ref, "--configuration", "cert", "--provider", "acme-tls", "--phase", "Failed",
		"--environment", "production", "--observed-at", "2026-11-06T10:00:00Z"}
	out, err := runEvidence(t, append(base, "--expires-at", "2026-12-01T10:00:00Z", "--reason", "issuer refused the order")...)
	if err != nil {
		t.Fatalf("provisioned: %v", err)
	}
	var set evidence.EvidenceSet
	if err := json.Unmarshal([]byte(out), &set); err != nil {
		t.Fatalf("decode %q: %v", out, err)
	}
	p, err := set.Observations[0].GetProvisionedObservation()
	if err != nil || p.ExpiresAt == nil || !p.ExpiresAt.Equal(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)) || p.Reason != "issuer refused the order" {
		t.Fatalf("payload = %+v, %v", p, err)
	}
	if _, err := runEvidence(t, append(base, "--expires-at", "next week")...); err == nil || !strings.Contains(err.Error(), "--expires-at") {
		t.Errorf("a malformed expiry: err = %v", err)
	}
	if _, err := runEvidence(t, append(base, "--reason", strings.Repeat("a", 257))...); err == nil {
		t.Error("a 257-byte reason accepted")
	}
}

func TestEvidenceProvisionedFlags(t *testing.T) {
	ref := "oci://ghcr.io/acme/orders@sha256:" + strings.Repeat("a", 64)
	base := []string{"evidence", "provisioned", "--contract", ref, "--configuration", "db", "--provider", "acme-db", "--phase", "Ready",
		"--environment", "production", "--observed-at", "2026-11-06T10:00:00Z", "--collector", "crossplane-adapter"}
	out, err := runEvidence(t, append(base, "--usage-not-reported", "--mismatch-path", "spec.storageGi", "--mismatch-path", "spec.tags[0]",
		"--status", "endpoints.dsn=orders-db.acme.internal:5432")...)
	if err != nil {
		t.Fatalf("provisioned: %v", err)
	}
	var set evidence.EvidenceSet
	if err := json.Unmarshal([]byte(out), &set); err != nil {
		t.Fatalf("decode %q: %v", out, err)
	}
	p, err := set.Observations[0].GetProvisionedObservation()
	if err != nil || !p.UsageNotReported || !slices.Equal(p.Mismatches, []string{"spec.storageGi", "spec.tags[0]"}) ||
		p.Status["endpoints.dsn"] != "orders-db.acme.internal:5432" {
		t.Fatalf("payload = %+v, %v", p, err)
	}

	// The set signs and verifies with a fixture key.
	dir, keyPath, _ := setup(t)
	setPath := filepath.Join(dir, "provisioned.json")
	if err := os.WriteFile(setPath, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
	envPath := signTo(t, dir, keyPath, setPath)
	trust := filepath.Join(dir, "trust.yaml")
	if err := os.WriteFile(trust, []byte("apiVersion: pacto.dev/evidence-trust/v1\nkeys:\n"+
		"  - {keyId: k1, producerId: p, publicKeyFile: p__k1.pub, allowedObservationKinds: [ResourceProvisioned], allowedProviderRepos: [ghcr.io/acme]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := runEvidence(t, "evidence", "verify", "--trust", trust, envPath); err != nil || !strings.HasPrefix(got, "ok:") {
		t.Errorf("verify: %v %s", err, got)
	}

	for _, bad := range []string{"spec.storageGi: declared 50, observed 20", "a=b", "spec size"} {
		if _, err := runEvidence(t, append(base, "--mismatch-path", bad)...); err == nil {
			t.Errorf("mismatch %q accepted", bad)
		}
	}
}

// The --cluster-* flags put the produced cluster on the report; a partial
// set is refused.
func TestEvidenceProvisionedClusterFlags(t *testing.T) {
	ref := "oci://ghcr.io/acme/payments@sha256:" + strings.Repeat("a", 64)
	base := []string{"evidence", "provisioned", "--contract", ref, "--configuration", "environment", "--provider", "environment-vcluster",
		"--phase", "Ready", "--environment", "pr-482", "--observed-at", "2026-11-06T10:00:00Z", "--cluster-uid", "4b2a-uid",
		"--cluster-oidc-issuer", "https://oidc.pr-482.example", "--cluster-member-key", "member-1"}
	out, err := runEvidence(t, append(base, "--cluster-kubeconfig-secret", "pacto-env-pr-482/pr-482-kubeconfig")...)
	if err != nil {
		t.Fatalf("provisioned: %v", err)
	}
	var set evidence.EvidenceSet
	if err := json.Unmarshal([]byte(out), &set); err != nil {
		t.Fatalf("decode %q: %v", out, err)
	}
	p, err := set.Observations[0].GetProvisionedObservation()
	want := evidence.ProducedCluster{UID: "4b2a-uid", OIDCIssuer: "https://oidc.pr-482.example", MemberKeyID: "member-1",
		KubeconfigSecret: "pacto-env-pr-482/pr-482-kubeconfig"}
	if err != nil || p.Cluster == nil || *p.Cluster != want {
		t.Fatalf("payload = %+v, %v", p, err)
	}
	if _, err := runEvidence(t, base...); err == nil {
		t.Error("a cluster with no kubeconfig Secret accepted")
	}
}
