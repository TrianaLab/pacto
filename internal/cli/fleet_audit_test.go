package cli

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/viper"
	"oras.land/oras-go/v2/errdef"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/ociindex/registry"
)

// auditFake lists every manifest of a path by tag; a path in down fails.
type auditFake struct {
	tags map[string]map[string]ociindex.Descriptor
	down map[string]bool
}

func (f auditFake) Tags(_ context.Context, path string, fn func([]string) error) error {
	if f.down[path] {
		return errors.New("unreachable")
	}
	var names []string
	for t := range f.tags[path] {
		names = append(names, t)
	}
	return fn(names)
}

func (f auditFake) Manifest(_ context.Context, path, ref string) (ociindex.Descriptor, error) {
	if f.down[path] {
		return ociindex.Descriptor{}, errors.New("unreachable")
	}
	if d, ok := f.tags[path][ref]; ok { // by tag without a scan: the export-cap test holds 100,001 tags
		return d, nil
	}
	for _, d := range f.tags[path] {
		if d.Digest == ref {
			return d, nil
		}
	}
	return ociindex.Descriptor{}, fmt.Errorf("%s: %w", ref, errdef.ErrNotFound)
}

func (auditFake) Referrers(context.Context, string, string, func([]ociindex.Descriptor) error) error {
	return ociindex.ErrReferrersUnsupported
}

func auditDigest(c string) string { return "sha256:" + strings.Repeat(c, 64) }

// approvalDesc is d as an approval record's manifest names itself.
func approvalDesc(d ociindex.Descriptor) ociindex.Descriptor {
	d.Annotations[deliveryrecord.AnnPredicateType] = delivery.PredicateApproval
	return d
}

// withAuditFake swaps the registry and the verdict for the test.
func withAuditFake(t *testing.T) {
	t.Helper()
	at := time.Now().UTC().Add(-2 * time.Hour).Format(time.RFC3339)
	d := func(c, action, object string) ociindex.Descriptor {
		return ociindex.Descriptor{Digest: auditDigest(c), ArtifactType: "contract",
			Annotations: map[string]string{ociindex.AnnAction: action, ociindex.AnnActor: "ci", ociindex.AnnObject: object, ociindex.AnnCreated: at}}
	}
	fake := auditFake{tags: map[string]map[string]ociindex.Descriptor{
		"ghcr.io/acme/payments": {"1.0.0": d("a", "published", "payments"), "approval": approvalDesc(d("b", "approved", "payments"))},
	}, down: map[string]bool{"eu.acme.io/down": true}}
	read := auditApprovalAccepted
	t.Cleanup(func() { auditApprovalAccepted = read })
	auditApprovalAccepted = func(context.Context, string, string) ([]string, []string, error) { return nil, nil, nil } // the approval accepted none
	reg, verdict := auditRegistry, auditVerdict
	auditRegistry = func() ociindex.Registry { return fake }
	auditVerdict = func() func(context.Context, string, string) string {
		return func(_ context.Context, _, digest string) string {
			if digest == auditDigest("b") {
				return auditlog.VerdictUnsigned
			}
			return auditlog.VerdictVerified
		}
	}
	t.Cleanup(func() { auditRegistry, auditVerdict = reg, verdict })
}

func runAudit(t *testing.T, format string, args ...string) (string, error) {
	t.Helper()
	v := viper.New()
	v.Set(outputFormatKey, format)
	cmd := newFleetCommand(newTestService(t), v, defaultDeps(), &runRecorder{})
	var out strings.Builder
	cmd.SetOut(&out)
	cmd.SetErr(&strings.Builder{})
	cmd.SetArgs(append([]string{"audit"}, args...))
	err := cmd.Execute()
	return out.String(), err
}

func TestFleetAuditReadsAPage(t *testing.T) {
	withAuditFake(t)
	out, err := runAudit(t, "text", "--oci", "oci://ghcr.io/acme/payments:1.0.0", "--oci", "oci://eu.acme.io/down", "--limit", "1", "--since", "1d")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"completeness partial  2 events", "Unknown: eu.acme.io: eu.acme.io/down", "TIME", "Next page: --cursor "} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	// RC33: who approved is the events the verb names
	if out, err := runAudit(t, "json", "--oci", "oci://ghcr.io/acme/payments", "--did", "approved"); err != nil || !strings.Contains(out, `"total": 1`) || !strings.Contains(out, `"action": "approved"`) {
		t.Fatalf("did approved = %v\n%s", err, out)
	}
	out, err = runAudit(t, "json", "--oci", "oci://ghcr.io/acme/payments", "--verdict", "unsigned")
	if err != nil || !strings.Contains(out, `"total": 1`) || !strings.Contains(out, `"verdict": "unsigned"`) {
		t.Fatalf("json = %v\n%s", err, out)
	}
}

// TestFleetAuditSignatureReadsItsSubject: a signature bundle is the signature
// of its subject, so it reads the subject's verdict, never unsigned for
// carrying no signature of itself.
func TestFleetAuditSignatureReadsItsSubject(t *testing.T) {
	withAuditFake(t)
	at := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	sig := ociindex.Descriptor{Digest: auditDigest("c"), ArtifactType: delivery.BundleMediaType, Subject: auditDigest("a"),
		Annotations: map[string]string{ociindex.AnnAction: "signed", ociindex.AnnActor: "ci", ociindex.AnnObject: "payments", ociindex.AnnCreated: at}}
	fake := auditFake{tags: map[string]map[string]ociindex.Descriptor{"ghcr.io/acme/payments": {"sig": sig}}}
	auditRegistry = func() ociindex.Registry { return fake }
	auditVerdict = func() func(context.Context, string, string) string {
		return func(_ context.Context, _, digest string) string {
			if digest == auditDigest("a") {
				return auditlog.VerdictVerified
			}
			return auditlog.VerdictUnsigned
		}
	}
	out, err := runAudit(t, "json", "--oci", "oci://ghcr.io/acme/payments")
	if err != nil || !strings.Contains(out, `"verdict": "verified"`) || strings.Contains(out, `"verdict": "unsigned"`) {
		t.Fatalf("json = %v\n%s", err, out)
	}
	if judged("contract", auditDigest("d"), auditDigest("a")) != auditDigest("d") || judged(delivery.BundleMediaType, auditDigest("d"), "") != auditDigest("d") {
		t.Fatal("only a signature bundle with a subject reads its subject")
	}
}

func TestFleetAuditTextNamesHiddenAndDangling(t *testing.T) {
	var out strings.Builder
	cmd := newFleetAuditCommand(viper.New())
	cmd.SetOut(&out)
	printAuditPage(cmd, auditlog.Page{Total: 1, Hidden: 2, Events: []auditlog.Event{{Digest: "d", Verdict: auditlog.VerdictVerified, Dangling: true}}})
	if !strings.Contains(out.String(), "(2 hidden)") || !strings.Contains(out.String(), "verified, dangling") {
		t.Fatalf("out:\n%s", out.String())
	}
}

func TestFleetAuditRefusesBadInput(t *testing.T) {
	withAuditFake(t)
	for _, c := range []struct{ args []string }{
		{nil},
		{[]string{"--oci", "oci://ghcr.io/acme/payments", "--until", "never"}},
		{[]string{"--oci", "oci://ghcr.io/acme/payments", "--cursor", "!!"}},
		{[]string{"--oci", "oci://ghcr.io/acme/payments", "--format", "xml"}},
		{[]string{"--oci", "oci://ghcr.io/acme/payments", "--did", "waved"}},
	} {
		if _, err := runAudit(t, "text", c.args...); err == nil {
			t.Fatalf("%v: want an error", c.args)
		}
	}
}

// TestFleetAuditVerifyTextNamesEachFinding: in text, verify prints one line
// a finding before the rows that hold.
func TestFleetAuditVerifyTextNamesEachFinding(t *testing.T) {
	withAuditFake(t)
	out, err := runAudit(t, "text", "--oci", "oci://ghcr.io/acme/payments", "--format", "ndjson")
	if err != nil {
		t.Fatal(err)
	}
	bad := auditFile(t, t.TempDir(), "bad.ndjson", strings.Replace(out, `"verdict":"unsigned"`, `"verdict":"verified"`, 1))
	if res, err := runAudit(t, "text", "verify", bad); err == nil || !strings.Contains(res, "unsigned now") || !strings.Contains(res, "1 of 2 rows hold") {
		t.Fatalf("verify bad text = %v\n%s", err, res)
	}
}

func TestFleetAuditExportAndVerify(t *testing.T) {
	withAuditFake(t)
	if _, err := runAudit(t, "text", "--oci", "oci://ghcr.io/acme/payments", "--format", "ndjson", "--until", "0d"); err == nil {
		t.Fatal("until 0d is refused by the window parser")
	}
	out, err := runAudit(t, "text", "--oci", "oci://ghcr.io/acme/payments", "--format", "ndjson")
	if err != nil || strings.Count(out, "\n") != 2 {
		t.Fatalf("export = %v\n%s", err, out)
	}
	dir := t.TempDir()
	good := filepath.Join(dir, "audit.ndjson")
	if err := os.WriteFile(good, []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
	if res, err := runAudit(t, "text", "verify", good); err != nil || !strings.Contains(res, "2 of 2 rows hold") {
		t.Fatalf("verify = %v\n%s", err, res)
	}
	bad := filepath.Join(dir, "bad.ndjson")
	lines := strings.Replace(out, auditDigest("a"), auditDigest("f"), 1) + `{"registry":"eu.acme.io","repository":"down","digest":"` + auditDigest("c") + `","verdict":"verified"}` + "\n"
	if err := os.WriteFile(bad, []byte(strings.Replace(lines, `"verdict":"unsigned"`, `"verdict":"verified"`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := runAudit(t, "json", "verify", bad)
	if err == nil || !strings.Contains(res, "no longer in ghcr.io/acme/payments") || !strings.Contains(res, "unsigned now") || !strings.Contains(res, "unknown: the registry could not answer") {
		t.Fatalf("verify bad = %v\n%s", err, res)
	}
	for _, args := range [][]string{{"verify", filepath.Join(dir, "missing")}, {"verify", auditFile(t, dir, "empty", "")}} {
		if _, err := runAudit(t, "text", args...); err == nil {
			t.Fatalf("%v: want an error", args)
		}
	}
	if _, err := runAudit(t, "badformat", "verify", good); err != nil {
		t.Fatalf("an unknown output format prints text: %v", err)
	}
}

func auditFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFleetAuditFormatErrorAfterCollect(t *testing.T) {
	withAuditFake(t)
	f := auditFake{tags: map[string]map[string]ociindex.Descriptor{"r.io/x": {}}}
	for i := range auditlog.MaxExport + 1 {
		f.tags["r.io/x"][fmt.Sprint(i)] = ociindex.Descriptor{Digest: fmt.Sprintf("sha256:%064d", i)}
	}
	auditRegistry = func() ociindex.Registry { return f }
	if _, err := runAudit(t, "text", "--oci", "oci://r.io/x", "--format", "csv"); !errors.Is(err, auditlog.ErrExportTooLarge) {
		t.Fatalf("export past the cap = %v", err)
	}
}

func TestVerdictOfNeverPromotesUnknown(t *testing.T) {
	// A digest the verifier cannot parse is judged without a registry call: unknown.
	if got := provenanceVerdict(app.NewProvenanceChecker())(t.Context(), "r.io/x", "not-a-digest"); got != auditlog.VerdictUnknown {
		t.Fatalf("verdict = %q", got)
	}
	if f := auditVerdict(); f == nil {
		t.Fatal("the default verdict is the provenance checker")
	}
}

func TestDashboardAuditIndexesTheDashboardRepositories(t *testing.T) {
	withAuditFake(t)
	if rd, check := dashboardAudit(t.Context(), nil, "", nil, nil); rd != nil || check != nil {
		t.Fatal("no repository serves no Audit log")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	rd, check := dashboardAudit(ctx, []string{"ghcr.io/acme/payments", " "}, "oci://ghcr.io/acme/stats:latest", auditVerdict(), nil)
	if rd == nil || check == nil || strings.Join(rd.Paths, ",") != "ghcr.io/acme/payments,ghcr.io/acme/stats" {
		t.Fatalf("paths = %v", rd.Paths)
	}
	if r, err := check(t.Context(), auditlog.Event{Registry: "ghcr.io", Repository: "acme/payments", Digest: auditDigest("a")}); !r.Present || r.Verdict != auditlog.VerdictVerified || r.Signed || err != nil {
		t.Fatalf("check = %+v %v", r, err)
	}
	// an approval record is checked against what its signed statement accepts, read from the record itself
	read := auditApprovalAccepted
	t.Cleanup(func() { auditApprovalAccepted = read })
	auditApprovalAccepted = func(_ context.Context, path, digest string) ([]string, []string, error) {
		if path != "ghcr.io/acme/payments" || digest != auditDigest("b") {
			t.Fatalf("read the signed record of %s@%s", path, digest)
		}
		return []string{"vuln/pacto.vulnerabilities"}, []string{"budget/pacto.errorbudget"}, nil
	}
	if r, err := check(t.Context(), auditlog.Event{Registry: "ghcr.io", Repository: "acme/payments", Digest: auditDigest("b")}); !r.Signed || !slices.Equal(r.Accepted, []string{"vuln/pacto.vulnerabilities"}) || !slices.Equal(r.ApprovedPast, []string{"budget/pacto.errorbudget"}) || err != nil {
		t.Fatalf("approval check = %+v %v", r, err)
	}
	if auditRegistry = defaultAuditRegistry; auditRegistry() == nil {
		t.Fatal("the default registry is the shared referrer client")
	}
}

func TestAuditRepositoriesSplitsCommasAndDropsDuplicatePaths(t *testing.T) {
	v := viper.New()
	v.Set("dashboard.audit-repositories", []string{"oci://ghcr.io/acme/catalogs, registry.eu.acme.io/platform/offerings", ""})
	got := auditRepositories(v)
	if strings.Join(got, ",") != "oci://ghcr.io/acme/catalogs,registry.eu.acme.io/platform/offerings" {
		t.Fatalf("repositories = %v", got)
	}
	if paths := auditPaths(append([]string{"ghcr.io/acme/catalogs:1.0.0"}, got...)); strings.Join(paths, ",") != "ghcr.io/acme/catalogs,registry.eu.acme.io/platform/offerings" {
		t.Fatalf("paths = %v", paths)
	}
}

// listedStore records that the index asked it for a checkpoint.
type listedStore struct{ listed chan struct{} }

func (s listedStore) Save(context.Context, []byte) error { return nil }
func (s listedStore) List(context.Context) ([]string, error) {
	close(s.listed)
	return nil, nil
}
func (s listedStore) Load(context.Context, string) ([]byte, error) { return nil, errors.New("none") }

func TestDashboardAuditStartsFromTheCheckpointStore(t *testing.T) {
	withAuditFake(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	store := listedStore{listed: make(chan struct{})}
	if rd, _ := dashboardAudit(ctx, []string{"ghcr.io/acme/payments"}, "", auditVerdict(), store); rd == nil {
		t.Fatal("no Audit log")
	}
	select {
	case <-store.listed:
	case <-time.After(10 * time.Second):
		t.Fatal("the index never read the checkpoint store")
	}
}

func TestAuditCheckpointsNeedsTheRepositoryAndTheKey(t *testing.T) {
	seed := filepath.Join(t.TempDir(), "key.seed")
	if err := os.WriteFile(seed, []byte(base64.StdEncoding.EncodeToString(make([]byte, ed25519.SeedSize))), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ repo, key, wantErr string }{
		{"", "", ""},
		{"ghcr.io/acme/pacto-checkpoints", "", "go together"},
		{"", seed, "go together"},
		{"ghcr.io/acme/pacto-checkpoints", filepath.Join(t.TempDir(), "missing"), "--audit-checkpoint-key"},
	} {
		v := viper.New()
		v.Set("dashboard.audit-checkpoints", tc.repo)
		v.Set("dashboard.audit-checkpoint-key", tc.key)
		store, err := auditCheckpoints(v)
		if store != nil || (tc.wantErr == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), tc.wantErr)) {
			t.Fatalf("%+v: store %v, err %v", tc, store, err)
		}
	}
	v := viper.New()
	v.Set("dashboard.audit-checkpoints", "oci://ghcr.io/acme/pacto-checkpoints:latest")
	v.Set("dashboard.audit-checkpoint-key", seed)
	store, err := auditCheckpoints(v)
	c, ok := store.(*registry.Checkpoints)
	if err != nil || !ok || !strings.HasPrefix(c.Writer, "pacto-dashboard-") || len(c.Writer) != len("pacto-dashboard-")+16 {
		t.Fatalf("store %#v, err %v", store, err)
	}
}
