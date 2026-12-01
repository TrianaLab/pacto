package release

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"
)

// The root action.yml is the one GitHub Action of this repository, listed on
// the Marketplace: these tests hold its metadata, its pins and its shell
// hygiene, and run integrations/github-action/install.sh against a fake
// release. Each metadata check also runs on a mutated copy that must fail.
// The security audit widens the injection and pin checks to every workflow.

type actionStep struct {
	Name string            `yaml:"name"`
	Uses string            `yaml:"uses"`
	Run  string            `yaml:"run"`
	Env  map[string]string `yaml:"env"`
}

type actionDoc struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Author      string `yaml:"author"`
	Branding    struct {
		Icon  string `yaml:"icon"`
		Color string `yaml:"color"`
	} `yaml:"branding"`
	Inputs  map[string]struct{ Description string } `yaml:"inputs"`
	Outputs map[string]struct{ Description string } `yaml:"outputs"`
	Runs    struct {
		Using string       `yaml:"using"`
		Steps []actionStep `yaml:"steps"`
	} `yaml:"runs"`
}

func actionBytes(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "action.yml"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func parseAction(t *testing.T, b []byte) actionDoc {
	t.Helper()
	var d actionDoc
	if err := yaml.Unmarshal(b, &d); err != nil {
		t.Fatalf("parse action.yml: %v", err)
	}
	return d
}

// mutate replaces old in b once, failing when old is absent so a renamed
// line cannot leave a mutation test vacuous.
func mutate(t *testing.T, b []byte, old, repl string) []byte {
	t.Helper()
	if !strings.Contains(string(b), old) {
		t.Fatalf("action.yml no longer holds %q: update the mutation", old)
	}
	return []byte(strings.Replace(string(b), old, repl, 1))
}

// Icons from the Feather set the Marketplace accepts; extend from GitHub's
// metadata syntax reference when the action picks another.
var marketplaceIcons = []string{"shield", "check-circle", "check-square", "git-pull-request", "package", "feather", "file-text", "layers", "upload-cloud"}

var marketplaceColors = []string{"white", "yellow", "blue", "green", "orange", "red", "purple", "gray-dark"}

func marketplaceProblems(d actionDoc) []string {
	var p []string
	if d.Name != "Pacto" {
		p = append(p, fmt.Sprintf("name %q, want Pacto (the Marketplace listing name)", d.Name))
	}
	if d.Description == "" || len(d.Description) > 125 {
		p = append(p, fmt.Sprintf("description has %d characters, want 1 to 125", len(d.Description)))
	}
	if d.Author == "" {
		p = append(p, "no author")
	}
	if !slices.Contains(marketplaceIcons, d.Branding.Icon) {
		p = append(p, fmt.Sprintf("branding.icon %q is not a Feather icon this test knows", d.Branding.Icon))
	}
	if !slices.Contains(marketplaceColors, d.Branding.Color) {
		p = append(p, fmt.Sprintf("branding.color %q is not one of %v", d.Branding.Color, marketplaceColors))
	}
	if d.Runs.Using != "composite" {
		p = append(p, fmt.Sprintf("runs.using %q, want composite", d.Runs.Using))
	}
	for name, in := range d.Inputs {
		if in.Description == "" {
			p = append(p, "input "+name+" has no description")
		}
	}
	for name, out := range d.Outputs {
		if out.Description == "" {
			p = append(p, "output "+name+" has no description")
		}
	}
	return p
}

func TestActionMetadataIsMarketplaceReady(t *testing.T) {
	b := actionBytes(t)
	if p := marketplaceProblems(parseAction(t, b)); len(p) > 0 {
		t.Errorf("action.yml: %v", p)
	}
	for name, m := range map[string][]byte{
		"long description": mutate(t, b, "description: Plan every", "description: "+strings.Repeat("x", 120)+" Plan every"),
		"unknown icon":     mutate(t, b, "icon: shield", "icon: rocket-ship"),
		"unknown colour":   mutate(t, b, "color: purple", "color: pink"),
		"undescribed":      mutate(t, b, "    description: Name of the artifact that holds the plan JSON\n", ""),
	} {
		if len(marketplaceProblems(parseAction(t, m))) == 0 {
			t.Errorf("mutation %q passed", name)
		}
	}
}

// actionFiles is every action.yml or action.yaml under root, relative.
func actionFiles(t *testing.T, root string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() && (e.Name() == ".git" || e.Name() == "node_modules" || e.Name() == ".claude") {
			return filepath.SkipDir
		}
		if !e.IsDir() && (e.Name() == "action.yml" || e.Name() == "action.yaml") {
			rel, _ := filepath.Rel(root, p)
			found = append(found, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// TestOnlyOneActionMetadataFile: the Marketplace lists one action per
// repository, the one at its root, so the action's scripts folder holds none.
// The CI's own composite actions under .github/actions are out of its scope.
func TestOnlyOneActionMetadataFile(t *testing.T) {
	root := repoRoot(t)
	if got := actionFiles(t, filepath.Join(root, "integrations")); len(got) > 0 {
		t.Errorf("integrations holds action metadata %v: the root action.yml is the only one", got)
	}
	if _, err := os.Stat(filepath.Join(root, "action.yaml")); err == nil {
		t.Error("both action.yml and action.yaml at the root")
	}
	mutated := t.TempDir()
	if err := os.MkdirAll(filepath.Join(mutated, "github-action"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mutated, "github-action", "action.yml"), actionBytes(t), 0o644); err != nil {
		t.Fatal(err)
	}
	if len(actionFiles(t, mutated)) != 1 {
		t.Error("the walk misses an action.yml under integrations/")
	}
}

// expressionsInRun names every step whose run: body holds a ${{ }}
// expression: a value a pull request shapes would become shell code.
func expressionsInRun(d actionDoc) []string {
	var p []string
	for i, s := range d.Runs.Steps {
		if strings.Contains(s.Run, "${{") {
			p = append(p, fmt.Sprintf("step %d (%s)", i, s.Name))
		}
	}
	return p
}

func TestActionHasNoExpressionInRunSteps(t *testing.T) {
	b := actionBytes(t)
	if p := expressionsInRun(parseAction(t, b)); len(p) > 0 {
		t.Errorf("action.yml interpolates into run: in %v; pass the value through env: and quote it", p)
	}
	m := mutate(t, b, `run: bash "$GITHUB_ACTION_PATH/integrations/github-action/install.sh"`, `run: bash install.sh ${{ inputs.path }}`)
	if len(expressionsInRun(parseAction(t, m))) == 0 {
		t.Error("a ${{ inputs.path }} in run: passed")
	}
}

var (
	usesLine   = regexp.MustCompile(`(?m)^\s*(?:-\s+)?uses:\s*(.*)$`)
	pinnedUses = regexp.MustCompile(`^(?:\./\S*|[A-Za-z0-9_.-]+/[A-Za-z0-9_./-]+@[0-9a-f]{40} # v[0-9]+\.[0-9]+\.[0-9]+)$`)
)

// unpinnedUses is every uses: value in b that is neither a local path nor
// owner/repo@<40 hex> # vX.Y.Z.
func unpinnedUses(b []byte) []string {
	var p []string
	for _, m := range usesLine.FindAllStringSubmatch(string(b), -1) {
		if v := strings.TrimSpace(m[1]); !pinnedUses.MatchString(v) {
			p = append(p, v)
		}
	}
	return p
}

func TestActionUsesArePinnedByCommitSHA(t *testing.T) {
	b := actionBytes(t)
	if got := len(usesLine.FindAllString(string(b), -1)); got < 5 {
		t.Fatalf("found %d uses: lines, the regexp no longer reads action.yml", got)
	}
	if p := unpinnedUses(b); len(p) > 0 {
		t.Errorf("action.yml uses %v: pin each by commit with its release as a comment", p)
	}
	for name, m := range map[string][]byte{
		"tag":        mutate(t, b, "actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1", "actions/checkout@v7"),
		"no comment": mutate(t, b, "@55cc8345863c7cc4c66a329aec7e433d2d1c52a9 # v6.1.0", "@55cc8345863c7cc4c66a329aec7e433d2d1c52a9"),
	} {
		if len(unpinnedUses(m)) == 0 {
			t.Errorf("mutation %q passed", name)
		}
	}
}

// fakeRelease serves checksums.txt and the binary of version for this
// machine's OS and architecture; sums overrides the listed sha256.
type fakeRelease struct {
	*httptest.Server
	mu   sync.Mutex
	hits []string
}

func (f *fakeRelease) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.hits)
}

func newFakeRelease(t *testing.T, version, sum string) *fakeRelease {
	t.Helper()
	asset := "pacto_" + runtime.GOOS + "_" + runtime.GOARCH
	bin := []byte("#!/bin/sh\necho 'pacto v" + version + "'\n")
	if sum == "" {
		h := sha256.Sum256(bin)
		sum = hex.EncodeToString(h[:])
	}
	f := &fakeRelease{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.hits = append(f.hits, r.URL.Path)
		f.mu.Unlock()
		switch r.URL.Path {
		case "/v" + version + "/checksums.txt":
			_, _ = fmt.Fprintf(w, "%s  %s\n%s  pacto_other_arch\n", sum, asset, strings.Repeat("0", 64))
		case "/v" + version + "/" + asset:
			_, _ = w.Write(bin)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

type installRun struct {
	out, ghArgs, path, output string
	err                       error
}

// runInstall runs install.sh as the action does, with a gh on PATH that
// records its arguments and exits ghExit.
func runInstall(t *testing.T, rel *fakeRelease, ghExit int, env ...string) installRun {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("install.sh runs on Linux and macOS runners")
	}
	tmp := t.TempDir()
	stub := filepath.Join(tmp, "stub")
	if err := os.MkdirAll(stub, 0o755); err != nil {
		t.Fatal(err)
	}
	args := filepath.Join(tmp, "gh-args")
	gh := fmt.Sprintf("#!/bin/sh\nprintf '%%s ' \"$@\" >> %q\nexit %d\n", args, ghExit)
	if err := os.WriteFile(filepath.Join(stub, "gh"), []byte(gh), 0o755); err != nil {
		t.Fatal(err)
	}
	ghPath, ghOutput := filepath.Join(tmp, "path"), filepath.Join(tmp, "output")
	cmd := exec.Command("bash", filepath.Join(repoRoot(t), "integrations", "github-action", "install.sh"))
	cmd.Env = append([]string{
		"PATH=" + stub + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + tmp,
		"RUNNER_TEMP=" + filepath.Join(tmp, "runner"),
		"GITHUB_PATH=" + ghPath,
		"GITHUB_OUTPUT=" + ghOutput,
		"GITHUB_ACTION_PATH=" + repoRoot(t),
		"GH_TOKEN=ghs_secret_token_value",
		"PACTO_RELEASES_URL=" + rel.URL,
	}, env...)
	out, err := cmd.CombinedOutput()
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	r := installRun{out: string(out), ghArgs: read(args), path: read(ghPath), output: read(ghOutput), err: err}
	if strings.Contains(r.out+r.output, "ghs_secret_token_value") {
		t.Errorf("install.sh printed the token:\n%s", r.out)
	}
	return r
}

func shippedVersion(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "release", "units", "pacto-core", "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct{ Version string }
	if err := json.Unmarshal(b, &pkg); err != nil || pkg.Version == "" {
		t.Fatalf("package.json: %v", err)
	}
	return pkg.Version
}

// TestInstallReadsTheShippedVersion: with no pacto-version the action
// installs the core release of its own commit.
func TestInstallReadsTheShippedVersion(t *testing.T) {
	v := shippedVersion(t)
	rel := newFakeRelease(t, v, "")
	r := runInstall(t, rel, 0)
	if r.err != nil || !slices.Contains(rel.requests(), "/v"+v+"/checksums.txt") || r.output != "version=v"+v+"\n" || strings.TrimSpace(r.path) == "" {
		t.Fatalf("err %v, requests %v, output %q, path %q:\n%s", r.err, rel.requests(), r.output, r.path, r.out)
	}
}

func TestInstallVerifiesChecksumAndAttestation(t *testing.T) {
	rel := newFakeRelease(t, "4.5.0", "")
	r := runInstall(t, rel, 0, "PACTO_VERSION_INPUT=v4.5.0")
	want := "attestation verify checksums.txt --repo TrianaLab/pacto --signer-workflow TrianaLab/pacto/.github/workflows/release.yml "
	if r.err != nil || r.ghArgs != want || r.output != "version=v4.5.0\n" {
		t.Fatalf("err %v, gh %q, output %q:\n%s", r.err, r.ghArgs, r.output, r.out)
	}
	// A checksums.txt with no provenance from release.yml installs nothing.
	r = runInstall(t, rel, 1, "PACTO_VERSION_INPUT=4.5.0")
	if r.err == nil || r.path != "" || !strings.Contains(r.out, "no provenance attestation") {
		t.Fatalf("an unattested release installed: err %v, path %q:\n%s", r.err, r.path, r.out)
	}
}

func TestInstallRefusesChecksumMismatch(t *testing.T) {
	rel := newFakeRelease(t, "4.5.0", strings.Repeat("a", 64))
	r := runInstall(t, rel, 0, "PACTO_VERSION_INPUT=4.5.0")
	if r.err == nil || r.path != "" || !strings.Contains(r.out, "checksums.txt lists "+strings.Repeat("a", 64)) {
		t.Fatalf("err %v, path %q:\n%s", r.err, r.path, r.out)
	}
}

func TestInstallRefusesLatest(t *testing.T) {
	rel := newFakeRelease(t, "4.5.0", "")
	r := runInstall(t, rel, 0, "PACTO_VERSION_INPUT=latest")
	if r.err == nil || r.path != "" || len(rel.requests()) != 0 || !strings.Contains(r.out, "latest is refused") {
		t.Fatalf("err %v, requests %v:\n%s", r.err, rel.requests(), r.out)
	}
}

func TestInstallArtifactWarns(t *testing.T) {
	rel := newFakeRelease(t, "4.5.0", "")
	art := t.TempDir()
	if err := os.WriteFile(filepath.Join(art, "pacto"), []byte("#!/bin/sh\necho 'pacto dev'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := runInstall(t, rel, 0, "PACTO_ARTIFACT_DIR="+art)
	if r.err != nil || len(rel.requests()) != 0 || r.ghArgs != "" || !strings.Contains(r.out, "::warning::pacto-artifact is set") || r.output != "version=unknown\n" {
		t.Fatalf("err %v, requests %v, gh %q, output %q:\n%s", r.err, rel.requests(), r.ghArgs, r.output, r.out)
	}
}
