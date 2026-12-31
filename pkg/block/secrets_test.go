package block

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// Every credential below is assembled at run time from parts, so no file
// of this repository holds one a scanner (this one or a registry's) reads.
var (
	awsKeyID     = "AKIA" + "Q3EGRTN5" + "UVWXYZ23"
	awsSecret    = "wJalrXUtnFEMI" + "K7MDENGbPxRfi" + "CYzQ9mAa1bC2dE"
	ghToken      = "ghp_" + strings.Repeat("aB3dE6gH9k", 3) + "Mn1pQ2"
	glToken      = "glpat-" + "x9Yz8Wv7" + "Ut6Sr5Qp4On3"
	slackToken   = "xoxb-" + "123456789012-" + "abcDEF456ghi"
	gcpKey       = "AIza" + "SyD3x9Kq" + strings.Repeat("Ab1Cd2Ef3G", 2) + "h4Ij5Kl"
	azureSecret  = "abc" + "8Q~" + "Zx9Yw8Vu7Ts6Rq5Po4Nm3Lk2Ji1Hg0Fe"
	jwtToken     = "eyJ" + "hbGciOiJIUzI1NiJ9" + ".eyJ" + "zdWIiOiIxMjM0NTY3ODkwIn0" + ".dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U"
	pemKey       = "-----BEGIN " + "RSA PRIVATE KEY-----\n" + "MIIEowIBAAKCAQEA0Z3VS5JJcds3xfn/ygWyF8PbnGy0AHB7MhgHcTz6sE2I2yPB\n-----END RSA PRIVATE KEY-----\n"
	pemJSON      = `{"type": "service_account", "private_key": "-----BEGIN ` + `PRIVATE KEY-----\nMIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQC7\n-----END PRIVATE KEY-----\n"}`
	strongSecret = "Zr8" + "pQ2vX9mK4tL7nW3s"
)

// TestSecretDetectors: each detector finds the credential it names, at its
// line, and the finding never carries the value (Lane K item 1).
func TestSecretDetectors(t *testing.T) {
	cases := map[string]struct{ file, content, detector string }{
		"pem":             {"keys/tls.key", "a: 1\n" + pemKey, "private-key"},
		"pem in json":     {"sa.json", pemJSON, "private-key"},
		"aws id":          {"values.yaml", "x: 1\naccessKeyId: " + awsKeyID + "\n", "aws-access-key-id"},
		"aws secret":      {"values.yaml", "aws_secret_access_key = " + awsSecret + "\n", "aws-secret-access-key"},
		"gcp":             {"config.json", `{"maps": "` + gcpKey + `"}`, "gcp-api-key"},
		"azure secret":    {"values.yaml", "clientSecretValue: " + azureSecret + "\n", "azure-client-secret"},
		"azure storage":   {"app.env", "STORAGE=DefaultEndpointsProtocol=https;AccountName=x;AccountKey=" + strings.Repeat("Ab3+", 21) + "Ab==;", "azure-storage-key"},
		"github":          {"ci.sh", "gh auth login --with-token " + ghToken + "\n", "github-token"},
		"gitlab":          {"ci.sh", "curl -H 'PRIVATE-TOKEN: " + glToken + "'\n", "gitlab-token"},
		"slack":           {"notify.yaml", "hook: " + slackToken + "\n", "slack-token"},
		"slack webhook":   {"notify.yaml", "url: https://hooks.slack.com/services/T0123ABCD/B0456EFGH/" + strings.Repeat("aB3", 8) + "\n", "slack-webhook"},
		"jwt":             {"README.md", "use " + jwtToken + " here\n", "jwt"},
		"bearer":          {"probe.sh", "curl -H 'Authorization: Bearer 9f8e7d6c5b4a39281706aBcDeF'\n", "bearer-token"},
		"kubeconfig":      {"kubeconfig", "apiVersion: v1\nkind: Config\nusers:\n- name: a\n  user:\n    token: k8sT0kenValue123\n", "kubeconfig-credential"},
		"client key data": {"values.yaml", "client-key-data: " + strings.Repeat("TUlJRXZRSUJBREFOQmdr", 2) + "\n", "kubeconfig-credential"},
		"conn string":     {"values.yaml", "url: postgres://app:S3cr3tPw@db.internal:5432/app\n", "connection-string-password"},
		"ado string":      {"appsettings.json", `"db": "Server=db;Database=app;User Id=sa;Password=Pw0rd!x9;"`, "connection-string-password"},
		"env":             {".env", "DATABASE_PASSWORD=Kq8vN2xZ7pW\n", "env-secret"},
		"entropy field":   {"values.yaml", "auth:\n  apiKey: " + strongSecret + "\n", "high-entropy-secret-field"},
	}
	for name, c := range cases {
		found := ScanSecrets(map[string][]byte{c.file: []byte(c.content)}, time.Now(), nil)
		if len(found) == 0 {
			t.Errorf("%s: no finding in %q", name, c.content)
			continue
		}
		f := found[0]
		if f.Detector != c.detector || f.File != c.file || f.Line < 1 || !strings.HasPrefix(f.Fingerprint, "sha256:") {
			t.Errorf("%s: %+v, want detector %s in %s", name, f, c.detector, c.file)
		}
		refused, _ := SecretRefusals(found)
		if len(refused) == 0 || refused[0].Code != refusal.SecretInBlock {
			t.Fatalf("%s: refusals %+v", name, refused)
		}
		for _, secret := range []string{awsKeyID, awsSecret, ghToken, glToken, slackToken, gcpKey, azureSecret, jwtToken, strongSecret, "S3cr3tPw", "Kq8vN2xZ7pW", "k8sT0kenValue123", "MIIEowIBAAKCAQEA"} {
			if strings.Contains(refused[0].Message+refused[0].Path+refused[0].CLI, secret) {
				t.Errorf("%s: the refusal echoes the value: %+v", name, refused[0])
			}
		}
	}
	got := ScanSecrets(map[string][]byte{"a.yaml": []byte("one\ntwo\ntoken: " + ghToken + "\n")}, time.Now(), nil)
	if len(got) != 1 || got[0].Line != 3 || got[0].Fingerprint != SecretFingerprint(ghToken) {
		t.Errorf("line or fingerprint: %+v", got)
	}
}

// TestSecretDetectorsLeaveDocumentationAlone: references, placeholders,
// names and digests are never findings.
func TestSecretDetectorsLeaveDocumentationAlone(t *testing.T) {
	clean := []string{
		"password:\n  secretKeyRef:\n    name: db-credentials\n    key: password\n",
		"tokenSecretName: pacto-dashboard-token-secret\n",
		"existingSecret: my-release-postgresql-credentials\n",
		"url: postgres://user:pass@localhost:5432/app\n",
		"url: postgres://app:${DB_PASSWORD}@db:5432/app\n",
		"url: https://github.com/trianalab/pacto\n",
		"GITHUB_TOKEN=$(gh auth token)\nAPI_TOKEN=\"${{ secrets.API_TOKEN }}\"\n",
		"DB_PASSWORD=changeme\n",
		"digest: sha256:" + strings.Repeat("ab12cd34", 8) + "\n",
		"password: <your-password>\n",
		"token: \"{{ .Values.token }}\"\n",
		"accessKeyId: " + "AKIA" + "IOSFODNN7" + "EXAMPLE\n",
		"-----BEGIN PRIVATE KEY-----\n...\n-----END PRIVATE KEY-----\n",
		"-----BEGIN PUBLIC KEY-----\nMIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAu1SU1LfVLPHCozMxH2Mo\n-----END PUBLIC KEY-----\n",
		"the bearer of bad news, see the token budget\n",
		"Authorization: Bearer <token>\n",
		`{"password": {"type": "string", "x-pacto-sensitive": true}}`,
		"ref: oci://repo:version@digest\n",
		"producers:\n  staging: oci://%s:1.0.0@%s\n",
		`String token = Files.readString(Path.of(System.getenv("MODEL_TOKEN_FILE"))).strip();`,
		"const secret = block.getByTestId('field');\n",
		`ALICE_TOKEN="e30.$(b64url "{}").sig"` + "\n",
	}
	for _, c := range clean {
		if found := ScanSecrets(map[string][]byte{"values.yaml": []byte(c)}, time.Now(), nil); len(found) > 0 {
			t.Errorf("flagged %q: %+v", c, found)
		}
	}
	if found := ScanSecrets(map[string][]byte{"sbom.spdx.json": []byte("token: " + ghToken), "bin": append([]byte{0, 1}, ghToken...)}, time.Now(), nil); len(found) > 0 {
		t.Errorf("an SBOM or a binary file is scanned: %+v", found)
	}
	if found := ScanSecrets(map[string][]byte{"kubeconfig.md": []byte("token: k8sT0ken9\n")}, time.Now(), nil); len(found) > 0 {
		t.Errorf("a token line outside a kubeconfig is a kubeconfig credential: %+v", found)
	}
}

// TestSecretScanOpensArchives: a chart archive (tgz) and a zip are opened
// and the finding names the member.
func TestSecretScanOpensArchives(t *testing.T) {
	var tgz bytes.Buffer
	gz := gzip.NewWriter(&tgz)
	tw := tar.NewWriter(gz)
	body := []byte("token: " + ghToken + "\n")
	_ = tw.WriteHeader(&tar.Header{Name: "chart/values.yaml", Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
	_, _ = tw.Write(body)
	_ = tw.Close()
	_ = gz.Close()
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	w, _ := zw.Create("lambda/.env")
	_, _ = w.Write([]byte("API_TOKEN=" + strongSecret + "\n"))
	_ = zw.Close()
	found := ScanSecrets(map[string][]byte{"charts/app.tgz": tgz.Bytes(), "fn.zip": zb.Bytes()}, time.Now(), nil)
	files := map[string]bool{}
	for _, f := range found {
		files[f.File] = true
	}
	if !files["charts/app.tgz!chart/values.yaml"] || !files["fn.zip!lambda/.env"] {
		t.Errorf("archive members: %+v", found)
	}
}

// TestSecretExceptions: a person's exception covers its file and
// fingerprint until its last day, never beyond 30 days, never without a
// reason, and never another file (Lane K item 3).
func TestSecretExceptions(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	content := []byte("auth:\n  apiKey: " + strongSecret + "\n")
	fp := SecretFingerprint(strongSecret)
	exc := func(file, until, reason string) []byte {
		return []byte("exceptions:\n- file: " + file + "\n  fingerprint: " + fp + "\n  until: " + until + "\n  reason: " + reason + "\n")
	}
	cases := map[string]struct {
		exceptions []byte
		covered    bool
	}{
		"covers":          {exc("values.yaml", "2026-12-20", "a test fixture"), true},
		"last day":        {exc("values.yaml", "2026-12-12", "a test fixture"), true},
		"expired":         {exc("values.yaml", "2026-12-11", "a test fixture"), false},
		"too far":         {exc("values.yaml", "2027-02-01", "a test fixture"), false},
		"no reason":       {exc("values.yaml", "2026-12-20", "\"\""), false},
		"other file":      {exc("other.yaml", "2026-12-20", "a test fixture"), false},
		"not a date":      {exc("values.yaml", "soon", "a test fixture"), false},
		"no exceptions":   {nil, false},
		"unreadable file": {[]byte(":\n- ["), false},
	}
	for name, c := range cases {
		files := map[string][]byte{"values.yaml": content}
		if c.exceptions != nil {
			files[SecretExceptionsFile] = c.exceptions
		}
		refused, notes := SecretRefusals(ScanSecrets(files, now, func() string { return "ana@acme.io" }))
		if c.covered != (len(refused) == 0 && len(notes) == 1) {
			t.Errorf("%s: refused %v, notes %v", name, refused, notes)
		}
		if c.covered && (notes[0].Code != refusal.SecretInBlock || strings.Contains(notes[0].Message, strongSecret)) {
			t.Errorf("%s: note %+v", name, notes[0])
		}
	}
}

// secretDraft is a contract carrying a credential, and secretKernel a
// kernel whose settings planner drafts the files pl holds.
var secretDraft = []byte("pactoVersion: \"2.4\"\nservice: {name: a, version: 1.0.0}\nconfigurations:\n- name: x\n  values:\n    apiKey: " + strongSecret + "\n")

func secretKernel(files map[string][]byte) (*Kernel, *secretPlanner) {
	pl := &secretPlanner{files: files}
	return NewKernel(Options{Planners: map[Kind]Planner{KindSettings: pl}}), pl
}

// TestKernelRefusesSecretOnPlan: a plan carrying a credential is refused
// SecretInBlock with nothing that echoes it (Lane K items 1 and 4).
func TestKernelRefusesSecretOnPlan(t *testing.T) {
	k, _ := secretKernel(map[string][]byte{"pacto.yaml": secretDraft})
	p, err := k.PlanChange(context.Background(), Change{Kind: KindSettings, Name: "a", Edit: &Edit{Values: map[string]any{"apiKey": strongSecret}}})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.SecretInBlock || len(p.Refusals) == 0 {
		t.Fatalf("plan: %v %+v", err, p.Refusals)
	}
	if p.Declarations != nil || p.Files != nil || p.Change.Edit.Values != nil || strings.Contains(p.Refusals[0].Message, strongSecret) {
		t.Errorf("the refused plan echoes the value: %+v", p)
	}
}

// TestKernelRefusesSecretOnPublish: a plan file edited after planning to
// carry a credential is refused at publish.
func TestKernelRefusesSecretOnPublish(t *testing.T) {
	k, _ := secretKernel(map[string][]byte{"pacto.yaml": []byte("pactoVersion: \"2.4\"\nservice: {name: a, version: 1.0.0}\n")})
	p, err := k.PlanChange(context.Background(), Change{Kind: KindSettings, Name: "a"})
	if err != nil {
		t.Fatal(err)
	}
	p.Files = map[string][]byte{"pacto.yaml": secretDraft}
	if _, err := k.Publish(context.Background(), p, Approval{}); codeOfErr(err) != refusal.SecretInBlock {
		t.Errorf("an edited plan publishes: %v", err)
	}
}

// TestKernelSecretExceptionNeedsAPerson: a plan an exception covers lists
// SecretInBlock among the codes that need a person; an agent's publish of
// it is refused and a person's goes through (Lane K item 3).
func TestKernelSecretExceptionNeedsAPerson(t *testing.T) {
	until := time.Now().AddDate(0, 0, 7).Format(time.DateOnly)
	k, pl := secretKernel(map[string][]byte{"pacto.yaml": secretDraft, SecretExceptionsFile: []byte("exceptions:\n- file: pacto.yaml\n  fingerprint: " +
		SecretFingerprint(strongSecret) + "\n  until: " + until + "\n  reason: a fixture key that opens nothing\n")})
	ctx := context.Background()
	p, err := k.PlanChange(ctx, Change{Kind: KindSettings, Name: "a"})
	if err != nil {
		t.Fatal(err)
	}
	if !containsCode(p.NeedsPerson, refusal.SecretInBlock) || len(p.Notes) == 0 {
		t.Errorf("an exception needs no person: %+v %+v", p.NeedsPerson, p.Notes)
	}
	if _, err := k.Publish(ctx, p, Approval{Agent: true, OnBehalfOf: "dana"}); codeOfErr(err) != refusal.SecretInBlock || pl.published {
		t.Errorf("an agent publishes a block a secret exception covers: %v", err)
	}
	if _, err := k.Publish(ctx, p, Approval{}); err != nil || !pl.published {
		t.Errorf("a person's publish: %v", err)
	}
}

// codeOfErr is the refusal code of err, "" for none.
func codeOfErr(err error) refusal.Code {
	if r, ok := refusal.As(err); ok {
		return r.Code
	}
	return ""
}

// TestSuiteRefusesSecrets: suite check 15 fails a published block carrying
// a credential, so an import and a catalog copy refuse it (Lane K item 2).
func TestSuiteRefusesSecrets(t *testing.T) {
	b := Block{Kind: KindOffering, Files: map[string][]byte{"pacto.yaml": []byte("token: " + ghToken + "\n")}}
	if got := secretsCheck(context.Background(), nil, b); len(got) != 1 || got[0].Code != refusal.SecretInBlock {
		t.Errorf("check 15: %+v", got)
	}
	if suite[len(suite)-1].n != 15 || suite[len(suite)-1].name != "no secrets" {
		t.Errorf("the last block check is %d %s", suite[len(suite)-1].n, suite[len(suite)-1].name)
	}
}

func containsCode(codes []refusal.Code, c refusal.Code) bool {
	for _, x := range codes {
		if x == c {
			return true
		}
	}
	return false
}

// secretPlanner drafts files and records a publish.
type secretPlanner struct {
	files     map[string][]byte
	published bool
}

func (s *secretPlanner) Plan(context.Context, Change) (Plan, error) {
	return Plan{Files: s.files, IntentDigest: "sha256:intent"}, nil
}

func (s *secretPlanner) Publish(context.Context, Plan, Approval) (Ref, error) {
	s.published = true
	return Ref{Repo: "reg.io/a"}, nil
}

// TestPublishedFixturesCarryNoSecret: the blocks this repository publishes
// (the starter catalog, the demo's bundles) pass the scan as they are;
// the Go sources that build the demo are never published, and neither is
// what a local build leaves untracked (the demo's dist, its UI build).
func TestPublishedFixturesCarryNoSecret(t *testing.T) {
	for _, dir := range []string{"../../catalog/starter", "../../examples"} {
		files, err := FilesOf(os.DirFS(dir))
		if err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command("git", "-C", dir, "ls-files", "-z").Output()
		if err != nil {
			t.Fatal(err)
		}
		tracked := map[string]bool{}
		for _, name := range strings.Split(string(out), "\x00") {
			tracked[name] = true
		}
		for name := range files {
			if strings.HasSuffix(name, ".go") || !tracked[name] {
				delete(files, name)
			}
		}
		if r := RefuseSecrets(ScanSecrets(files, time.Now(), nil)); r != nil {
			t.Errorf("%s: %s", dir, r.Error())
		}
	}
}

// TestRedactSecrets: a rendered file shows each detected value as its
// fingerprint and keeps everything else (Lane K item 4).
func TestRedactSecrets(t *testing.T) {
	in := "a: 1\ntoken: " + ghToken + "\nurl: postgres://app:S3cr3tPw@db/x\n"
	got := RedactSecrets(in)
	if strings.Contains(got, ghToken) || strings.Contains(got, "S3cr3tPw") || !strings.Contains(got, "[redacted "+SecretFingerprint(ghToken)+"]") || !strings.HasPrefix(got, "a: 1\ntoken: ") {
		t.Errorf("%q", got)
	}
	if clean := "a: 1\n"; RedactSecrets(clean) != clean {
		t.Error("a clean text changed")
	}
}

// TestSecretExceptionNeedsATrustedPersonSignature: an exception file
// someone pushed beside a secret covers it only when the reader verified a
// person the installation trusts to approve signed the artifact. A person
// signer is accepted; an agent, a workload or an unknown signer (the
// approver answers nobody) and an unsigned artifact (no approver) are
// refused; an expired exception is refused whoever signed (coordinator
// review of #665).
func TestSecretExceptionNeedsATrustedPersonSignature(t *testing.T) {
	now := time.Now()
	files := func(until time.Time) map[string][]byte {
		return map[string][]byte{"values.yaml": []byte("apiKey: " + strongSecret + "\n"), SecretExceptionsFile: []byte("exceptions:\n- file: values.yaml\n  fingerprint: " +
			SecretFingerprint(strongSecret) + "\n  until: " + until.Format(time.DateOnly) + "\n  reason: a fixture key that opens nothing\n")}
	}
	person := func() string { return "ana@acme.io" }
	nobody := func() string { return "" } // an agent, a workload or a signer the policy does not name
	cases := map[string]struct {
		files   map[string][]byte
		approve SecretApprover
		covered bool
	}{
		"person-signed":  {files(now.AddDate(0, 0, 7)), person, true},
		"agent-signed":   {files(now.AddDate(0, 0, 7)), nobody, false},
		"unsigned":       {files(now.AddDate(0, 0, 7)), nil, false},
		"expired":        {files(now.AddDate(0, 0, -2)), person, false},
		"expired, agent": {files(now.AddDate(0, 0, -2)), nobody, false},
	}
	for name, c := range cases {
		refused, notes := SecretRefusals(ScanSecrets(c.files, now, c.approve))
		if c.covered != (len(refused) == 0) || c.covered != (len(notes) == 1) {
			t.Errorf("%s: refused %v, notes %v", name, refused, notes)
		}
		if c.covered && !strings.Contains(notes[0].Message, "ana@acme.io") {
			t.Errorf("%s: the note names no approver: %s", name, notes[0].Message)
		}
		if !c.covered && !strings.HasPrefix(name, "expired") && !strings.Contains(refused[0].Message, "no person the installation trusts to approve signed it") {
			t.Errorf("%s: the refusal does not say why the exception counts for nothing: %s", name, refused[0].Message)
		}
		// Suite check 15 (imports, catalog copies) honours the same rule
		// through the approver the reader passes.
		b := Block{Kind: KindOffering, Files: c.files}
		ctx := context.Background()
		if c.approve != nil {
			ctx = WithSecretApprover(ctx, c.approve)
		}
		if got := secretsCheck(ctx, nil, b); c.covered != (len(got) == 0) {
			t.Errorf("%s: check 15 %v", name, got)
		}
	}
	asked := 0
	_ = ScanSecrets(map[string][]byte{"a.yaml": []byte("a: 1\n")}, now, func() string { asked++; return "" })
	if asked != 0 {
		t.Error("a clean artifact asked who signed it")
	}
}

// failOpen is a folder whose listing reads and whose files never open.
type failOpen struct{ dir fstest.MapFS }

func (f failOpen) Open(name string) (fs.File, error) {
	if name == "." {
		return f.dir.Open(name)
	}
	return nil, errors.New("disk gone")
}

// TestSecretsIn: a folder carrying a credential is refused SecretInBlock,
// a clean one and none at all are not; a file that cannot be read is the
// reader's error to give, and what was read is still scanned.
func TestSecretsIn(t *testing.T) {
	if r := SecretsIn(fstest.MapFS{"values.yaml": {Data: []byte("token: " + ghToken + "\n")}}, nil); r == nil || r.Code != refusal.SecretInBlock {
		t.Errorf("a credential: %v", r)
	}
	if r := SecretsIn(fstest.MapFS{"values.yaml": {Data: []byte("a: 1\n")}}, nil); r != nil {
		t.Errorf("a clean folder: %v", r)
	}
	if files, err := FilesOf(nil); files != nil || err != nil {
		t.Errorf("no folder: %v %v", files, err)
	}
	if _, err := FilesOf(failOpen{fstest.MapFS{"a.yaml": {Data: []byte("a: 1\n")}}}); err == nil {
		t.Error("an unreadable file read")
	}
}

// TestSecretScanArchiveEdges: an archive past the depth or the budget, a
// broken gzip or zip, a member that will not open and a tar's folders
// read as no members; a truncated stream is scanned as text.
func TestSecretScanArchiveEdges(t *testing.T) {
	var gzb bytes.Buffer
	gz := gzip.NewWriter(&gzb)
	_, _ = gz.Write([]byte("token: " + ghToken + "\n"))
	_ = gz.Close()
	budget, spent := maxScanExpanded, 0
	if _, ok := expand(gzb.Bytes(), maxScanDepth, &budget); ok {
		t.Error("an archive past the depth opened")
	}
	if _, ok := expand(gzb.Bytes(), 0, &spent); ok {
		t.Error("an archive past the budget opened")
	}
	if _, ok := expand([]byte{0x1f, 0x8b, 0, 0}, 0, &budget); ok {
		t.Error("a broken gzip opened")
	}
	if _, ok := expand(gzb.Bytes()[:gzb.Len()-4], 0, &budget); ok {
		t.Error("a truncated gzip opened")
	}
	if _, ok := expand([]byte("PK\x03\x04 not a zip"), 0, &budget); ok {
		t.Error("a broken zip opened")
	}
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	zw.RegisterCompressor(99, func(w io.Writer) (io.WriteCloser, error) { return nopWriteCloser{w}, nil })
	w, _ := zw.CreateHeader(&zip.FileHeader{Name: "odd.bin", Method: 99})
	_, _ = w.Write([]byte("x"))
	_ = zw.Close()
	if members, ok := expand(zb.Bytes(), 0, &budget); !ok || len(members) != 0 {
		t.Errorf("a member that will not open: %v %v", members, ok)
	}
	if members, ok := expand(zb.Bytes(), 0, &spent); !ok || len(members) != 0 {
		t.Errorf("a zip past the budget: %v %v", members, ok)
	}
	var tb bytes.Buffer
	tw := tar.NewWriter(&tb)
	_ = tw.WriteHeader(&tar.Header{Name: "chart/", Mode: 0o755, Typeflag: tar.TypeDir})
	_ = tw.Close()
	if members, ok := expand(tb.Bytes(), 0, &budget); !ok || len(members) != 0 {
		t.Errorf("a tar's folder: %v %v", members, ok)
	}
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

// TestContentOfReadsPlannerContent: what a planner writes beyond its
// draft (a folder's whole bundle) is scanned with it.
func TestContentOfReadsPlannerContent(t *testing.T) {
	got := contentOf(Plan{Content: map[string][]byte{"bundle/values.yaml": []byte("a: 1\n")}})
	if string(got["bundle/values.yaml"]) != "a: 1\n" {
		t.Errorf("content: %v", got)
	}
}

// TestSecretRefusedPlanDropsStartValues: a refused plan started from a
// golden path or a wrapped workload keeps none of the values it was given.
func TestSecretRefusedPlanDropsStartValues(t *testing.T) {
	k, _ := secretKernel(map[string][]byte{"pacto.yaml": secretDraft})
	c := Change{Kind: KindSettings, Name: "a", Start: &Start{Variables: map[string]any{"apiKey": strongSecret},
		Wrap: &WrapSource{Values: map[string]any{"apiKey": strongSecret}, Objects: []map[string]any{{"k": strongSecret}}}}}
	p, err := k.PlanChange(context.Background(), c)
	if codeOfErr(err) != refusal.SecretInBlock {
		t.Fatalf("plan: %v", err)
	}
	if st := p.Change.Start; st.Variables != nil || st.Wrap.Values != nil || st.Wrap.Objects != nil || c.Start.Variables == nil || c.Start.Wrap.Values == nil {
		t.Errorf("the refused plan keeps the start's values, or changed the caller's: %+v", st)
	}
	if _, err := k.PlanChange(context.Background(), Change{Kind: KindSettings, Name: "a", Start: &Start{}}); codeOfErr(err) != refusal.SecretInBlock {
		t.Errorf("a start without a wrap: %v", err)
	}
}
