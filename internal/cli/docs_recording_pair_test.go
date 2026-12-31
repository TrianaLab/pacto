package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/go-containerregistry/pkg/authn"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
)

// recordingPlan and recordingPublish are the two commands docs/ci.md (Add a badge)
// gives to turn recording on, as a plan job and a job with push rights run
// them.
const (
	recordingPlan    = "pacto ci --stats-file pacto-run.json --stats-context repository,run-url,ref"
	recordingPublish = "pacto stats publish pacto-run.*.json"
)

// TestDocsRecordingPairRuns: the plan job of docs/ci.md (Add a badge) writes a run
// record per impacted service with its repository and ref, a push job
// publishes them, and pacto fleet repositories reads it back as the
// repository's last CI plan.
func TestDocsRecordingPairRuns(t *testing.T) {
	doc := readFile(t, filepath.Join("..", "..", "docs", "ci.md"))
	for _, cmd := range []string{recordingPlan, recordingPublish} {
		if !strings.Contains(doc, cmd) {
			t.Fatalf("docs/ci.md (Add a badge) does not give %q", cmd)
		}
	}
	e := newCIEnv(t)
	stats := recordAndPublish(t, e)
	client := oci.NewClient(authn.DefaultKeychain, oci.WithInsecureRegistries(e.host))
	root := newRootCommand(app.NewService(client, nil), VersionInfo{Version: "dev"}, defaultDeps())
	var buf bytes.Buffer
	root.SetOut(&buf)
	root.SetErr(io.Discard)
	err := Execute(t.Context(), root, []string{"fleet", "repositories", "--index", "none", "--local", t.TempDir(),
		"--oci", "oci://" + pushDeclaredReports(t, e, client), "--stats-read-registry", stats, "--output-format", "json"})
	var l fleet.EntityList
	if err != nil || json.Unmarshal(buf.Bytes(), &l) != nil || len(l.Entities) != 1 {
		t.Fatalf("%v\n%s", err, buf.String())
	}
	p := l.Entities[0].RepositoryFacts.Plan
	if l.Entities[0].Key != "github.com/acme/reports" || p.State == fleet.PlanUnknown || p.State == fleet.PlanNone ||
		p.Ref != "refs/heads/main" || p.RunURL != "https://github.com/acme/reports/actions/runs/7" || p.JoinedBy != "repository" {
		t.Fatalf("plan = %+v\n%s", p, buf.String())
	}
}

// recordAndPublish runs the two documented commands over a reports change
// in acme/reports on main and returns the stats repository they published
// to.
func recordAndPublish(t *testing.T, e *ciEnv) string {
	t.Helper()
	e.additive(t, "reports")
	t.Setenv("GITHUB_REPOSITORY", "acme/reports")
	t.Setenv("GITHUB_SERVER_URL", "https://github.com")
	t.Setenv("GITHUB_RUN_ID", "7")
	t.Setenv("GITHUB_REF", "refs/heads/main")
	t.Chdir(t.TempDir())
	if _, stderr, err := e.run(t, strings.Fields(strings.TrimPrefix(recordingPlan, "pacto ci "))...); ciExit(err) == -1 {
		t.Fatalf("plan: %v %s", err, stderr)
	}
	stats := statsRegistryOf(t, false)
	t.Setenv("PACTO_INSECURE_REGISTRIES", e.host+","+strings.SplitN(stats, "/", 2)[0])
	// The shell expands the glob in the job; here, filepath.Glob does.
	files, err := filepath.Glob(strings.TrimPrefix(recordingPublish, "pacto stats publish "))
	if err != nil || len(files) != 1 || files[0] != "pacto-run.reports.json" {
		t.Fatalf("record files %v %v", files, err)
	}
	if _, stderr, err := runRoot(t, defaultDeps(), nil, append([]string{"stats", "--registry", stats, "publish"}, files...)...); err != nil {
		t.Fatalf("publish: %v %s", err, stderr)
	}
	return stats
}

// pushDeclaredReports publishes reports 1.0.0 with the record of a person's
// declaration that names its repository, as pacto ci --publish carries it,
// and returns its pinned reference.
func pushDeclaredReports(t *testing.T, e *ciEnv, client *oci.Client) string {
	t.Helper()
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat, Inputs: contract.InferredInputs{Pacto: "dev"},
		Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared,
			Asker:      contract.InferredSigner{Subject: "ana@acme.example", Issuer: "https://accounts.google.com", Class: contract.SignerClassHuman},
			Repository: &contract.InferredSourceRepository{URL: "https://github.com/acme/reports", Rung: contract.RepositoryRungGiven, Folder: ".", FolderRung: contract.FolderRungDefault}}}
	y := "pactoVersion: \"2.5\"\nservice: {name: reports, version: 1.0.0, owner: {team: billing}}\n"
	c, err := contract.Parse(strings.NewReader(y))
	if err != nil {
		t.Fatal(err)
	}
	repo := e.host + "/acme/reports-declared"
	b := &contract.Bundle{Contract: c, RawYAML: []byte(y), FS: fstest.MapFS{"pacto.yaml": {Data: []byte(y)}, contract.InferredRecordFile: {Data: rec.Marshal()}}}
	digest, err := client.Push(t.Context(), repo+":1.0.0", b)
	if err != nil {
		t.Fatal(err)
	}
	return repo + "@" + digest
}
