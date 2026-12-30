package release

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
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

	"github.com/trianalab/pacto/v5/internal/ci"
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
	Inputs  map[string]struct{ Description, Default string } `yaml:"inputs"`
	Outputs map[string]struct{ Description string }          `yaml:"outputs"`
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
	if d.Name != "Pacto Contract CI" {
		p = append(p, fmt.Sprintf("name %q, want Pacto Contract CI (the Marketplace listing name)", d.Name))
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
		"long description": mutate(t, b, "show who a change breaks", strings.Repeat("x", 120)+" show who a change breaks"),
		"renamed":          mutate(t, b, "name: Pacto Contract CI\n", "name: Pacto\n"),
		"unknown icon":     mutate(t, b, "icon: shield", "icon: rocket-ship"),
		"unknown colour":   mutate(t, b, "color: orange", "color: pink"),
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
	// --source-ref pins the run to main: a copy of release.yml dispatched from
	// another branch attests nothing the action installs (p12-independent F12).
	want := "attestation verify checksums.txt --repo TrianaLab/pacto --signer-workflow TrianaLab/pacto/.github/workflows/release.yml --source-ref refs/heads/main "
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

// fakeTool is one scanner release fakeTools serves: a tar.gz holding an
// executable named after the tool, and its sha256.
type fakeTool struct {
	name, version string
	tgz           []byte
	sum           string
}

func newFakeTool(t *testing.T, name, version string) fakeTool {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	body := []byte("#!/bin/sh\necho '" + name + " " + version + "'\n")
	for _, f := range []struct {
		name string
		body []byte
	}{{"README.md", []byte("readme")}, {name, body}} {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(f.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(buf.Bytes())
	return fakeTool{name: name, version: version, tgz: buf.Bytes(), sum: hex.EncodeToString(h[:])}
}

// fakeTools serves each tool at the path install.sh downloads it from,
// <base>/<tool>/releases/download/v<version>/<tool>_<version>_<os>_<arch>.tar.gz,
// for this machine's OS and architecture.
func fakeTools(t *testing.T, tools ...fakeTool) *fakeRelease {
	t.Helper()
	f := &fakeRelease{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.hits = append(f.hits, r.URL.Path)
		f.mu.Unlock()
		for _, tl := range tools {
			if r.URL.Path == "/"+tl.name+"/releases/download/v"+tl.version+"/"+tl.name+"_"+tl.version+"_"+runtime.GOOS+"_"+runtime.GOARCH+".tar.gz" {
				_, _ = w.Write(tl.tgz)
				return
			}
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(f.Close)
	return f
}

// toolsFile writes a tools.txt pinning each tool for this machine to sum
// (its own sha256 when sum is empty), with a pin for another platform that
// must be ignored.
func toolsFile(t *testing.T, sum string, tools ...fakeTool) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("# test pins\n\n")
	for _, tl := range tools {
		fmt.Fprintf(&b, "%s %s other_arch %s\n%s %s %s_%s %s\n", tl.name, tl.version, strings.Repeat("0", 64), tl.name, tl.version, runtime.GOOS, runtime.GOARCH, cmp.Or(sum, tl.sum))
	}
	p := filepath.Join(t.TempDir(), "tools.txt")
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// runScannerInstall runs install.sh with PACTO_INSTALL_SCANNERS=1 against
// tools served by srv and pinned in pins, taking pacto from an artifact so
// only the scanners are downloaded; extraPath goes first on PATH.
func runScannerInstall(t *testing.T, srv *fakeRelease, pins, extraPath string) (installRun, string) {
	t.Helper()
	art := t.TempDir()
	if err := os.WriteFile(filepath.Join(art, "pacto"), []byte("#!/bin/sh\necho 'pacto dev'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := []string{"PACTO_ARTIFACT_DIR=" + art, "PACTO_INSTALL_SCANNERS=1", "PACTO_TOOLS_URL=" + srv.URL, "PACTO_TOOLS_FILE=" + pins}
	if extraPath != "" {
		env = append(env, "PATH="+extraPath+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	r := runInstall(t, newFakeRelease(t, "4.5.0", ""), 0, env...)
	return r, strings.TrimSpace(r.path)
}

func TestInstallScannersVerifiesChecksum(t *testing.T) {
	syft, grype := newFakeTool(t, "tsyft", "1.2.3"), newFakeTool(t, "tgrype", "0.4.5")
	srv := fakeTools(t, syft, grype)
	r, bin := runScannerInstall(t, srv, toolsFile(t, "", syft, grype), "")
	if r.err != nil || len(srv.requests()) != 2 {
		t.Fatalf("err %v, requests %v:\n%s", r.err, srv.requests(), r.out)
	}
	for _, tl := range []fakeTool{syft, grype} {
		out, err := exec.Command(filepath.Join(bin, tl.name)).Output()
		if err != nil || strings.TrimSpace(string(out)) != tl.name+" "+tl.version {
			t.Errorf("%s on PATH: %q, %v", tl.name, out, err)
		}
		if !strings.Contains(r.out, tl.name+" "+tl.version+" installed") {
			t.Errorf("no install line for %s:\n%s", tl.name, r.out)
		}
	}
	// Without PACTO_INSTALL_SCANNERS nothing is downloaded.
	before := len(srv.requests())
	if r := runInstall(t, newFakeRelease(t, "4.5.0", ""), 0, "PACTO_ARTIFACT_DIR="+t.TempDir(), "PACTO_TOOLS_URL="+srv.URL); len(srv.requests()) != before {
		t.Errorf("scanners installed without PACTO_INSTALL_SCANNERS:\n%s", r.out)
	}
}

// TestShippedScannerPinsAreComplete: the tools.txt the action ships pins
// syft and grype at one release each, for every runner platform, by sha256.
func TestShippedScannerPinsAreComplete(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "integrations", "github-action", "tools.txt"))
	if err != nil {
		t.Fatal(err)
	}
	version := regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	sum := regexp.MustCompile(`^[0-9a-f]{64}$`)
	got := map[string][]string{}
	versions := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		if len(f) != 4 || !version.MatchString(f[1]) || !sum.MatchString(f[3]) {
			t.Errorf("tools.txt line %q is not <tool> <x.y.z> <os>_<arch> <sha256>", line)
			continue
		}
		if v, ok := versions[f[0]]; ok && v != f[1] {
			t.Errorf("%s pinned at %s and %s", f[0], v, f[1])
		}
		versions[f[0]] = f[1]
		got[f[0]] = append(got[f[0]], f[2])
	}
	want := []string{"darwin_amd64", "darwin_arm64", "linux_amd64", "linux_arm64"}
	for _, tool := range []string{"syft", "grype"} {
		if p := slices.Sorted(slices.Values(got[tool])); !slices.Equal(p, want) {
			t.Errorf("%s pinned for %v, want %v", tool, p, want)
		}
	}
}

func TestInstallScannersSkipsPresent(t *testing.T) {
	syft, grype := newFakeTool(t, "tsyft", "1.2.3"), newFakeTool(t, "tgrype", "0.4.5")
	srv := fakeTools(t, syft, grype)
	present := t.TempDir()
	if err := os.WriteFile(filepath.Join(present, "tsyft"), []byte("#!/bin/sh\necho mine\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r, bin := runScannerInstall(t, srv, toolsFile(t, "", syft, grype), present)
	if r.err != nil || len(srv.requests()) != 1 || !strings.Contains(srv.requests()[0], "/tgrype/") {
		t.Fatalf("err %v, requests %v:\n%s", r.err, srv.requests(), r.out)
	}
	if _, err := os.Stat(filepath.Join(bin, "tsyft")); err == nil {
		t.Error("tsyft was installed over the one on PATH")
	}
	if !strings.Contains(r.out, "tsyft is on PATH") {
		t.Errorf("no note for the present tool:\n%s", r.out)
	}
}

func TestInstallScannersRefusesMismatch(t *testing.T) {
	syft := newFakeTool(t, "tsyft", "1.2.3")
	srv := fakeTools(t, syft)
	bad := strings.Repeat("a", 64)
	r, bin := runScannerInstall(t, srv, toolsFile(t, bad, syft), "")
	if r.err == nil || !strings.Contains(r.out, "tsyft 1.2.3: tsyft_1.2.3_"+runtime.GOOS+"_"+runtime.GOARCH+".tar.gz has sha256 "+syft.sum+", tools.txt lists "+bad) {
		t.Fatalf("a mismatched scanner passed: err %v:\n%s", r.err, r.out)
	}
	if _, err := os.Stat(filepath.Join(bin, "tsyft")); err == nil {
		t.Error("the mismatched binary was installed")
	}
	// An unpinned version downloads nothing.
	latest := filepath.Join(t.TempDir(), "tools.txt")
	if err := os.WriteFile(latest, []byte("tsyft latest "+runtime.GOOS+"_"+runtime.GOARCH+" "+syft.sum+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := len(srv.requests())
	r, _ = runScannerInstall(t, srv, latest, "")
	if r.err == nil || len(srv.requests()) != before || !strings.Contains(r.out, "latest is refused") {
		t.Fatalf("latest passed: err %v, requests %v:\n%s", r.err, srv.requests(), r.out)
	}
	// A platform with no pin fails instead of running unchecked.
	other := filepath.Join(t.TempDir(), "tools.txt")
	if err := os.WriteFile(other, []byte("tsyft 1.2.3 plan9_mips "+syft.sum+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, _ = runScannerInstall(t, srv, other, "")
	if r.err == nil || !strings.Contains(r.out, "tools.txt pins no tsyft for "+runtime.GOOS+"_"+runtime.GOARCH) {
		t.Fatalf("an unpinned platform passed: err %v:\n%s", r.err, r.out)
	}
}

// resolveCommand runs the action's "Resolve the command" step body with
// the given event and inputs and returns the command it chose.
func resolveCommand(t *testing.T, d actionDoc, event, command, scan string) (string, error) {
	t.Helper()
	out, outputs, err := resolveStep(t, d, event, command, scan, "breaking")
	if err != nil {
		return out, err
	}
	m := regexp.MustCompile(`(?m)^command=(.*)$`).FindStringSubmatch(outputs)
	if m == nil {
		t.Fatalf("no command output: %q", outputs)
	}
	return m[1], nil
}

// resolveStep runs the "Resolve the command" step body and returns what it
// printed and what it wrote to GITHUB_OUTPUT.
func resolveStep(t *testing.T, d actionDoc, event, command, scan, failOn string) (string, string, error) {
	t.Helper()
	i := slices.IndexFunc(d.Runs.Steps, func(s actionStep) bool { return s.Name == "Resolve the command" })
	if i < 0 {
		t.Fatal("action.yml has no Resolve the command step")
	}
	tmp := t.TempDir()
	out := filepath.Join(tmp, "output")
	cmd := exec.Command("bash", "-c", d.Runs.Steps[i].Run)
	cmd.Env = append(os.Environ(), "IN_COMMAND="+command, "IN_COMMENT=auto", "IN_FAIL_ON="+failOn, "IN_PUBLISH=true", "IN_SCAN="+scan,
		"DEFAULT_BRANCH=main", "GITHUB_EVENT_NAME="+event, "GITHUB_REF=refs/heads/main", "GITHUB_WORKSPACE="+repoRoot(t),
		"GITHUB_OUTPUT="+out, "GITHUB_ENV="+filepath.Join(tmp, "env"))
	printed, err := cmd.CombinedOutput()
	written, _ := os.ReadFile(out)
	return string(printed), string(written), err
}

// TestActionFailOn: D1. fail-on defaults to pacto ci's default, takes every
// value of ci.FailOns, accepts blocked as the old name of breaking with a
// warning, refuses anything else naming them all, and the plan step passes
// it to pacto ci.
func TestActionFailOn(t *testing.T) {
	b := actionBytes(t)
	d := parseAction(t, b)
	if in, ok := d.Inputs["fail-on"]; !ok || in.Default != ci.FailOns[0] {
		t.Fatalf("fail-on input = %+v, want default %s", in, ci.FailOns[0])
	}
	type failOn struct{ in, want, warn string }
	cases := []failOn{{"blocked", ci.FailOnBreaking, "::warning::fail-on: blocked is now named breaking"}}
	for _, f := range ci.FailOns {
		cases = append(cases, failOn{f, f, ""})
	}
	for _, c := range cases {
		printed, outputs, err := resolveStep(t, d, "pull_request", "auto", "auto", c.in)
		if err != nil || !strings.Contains(outputs, "fail-on="+c.want+"\n") || !strings.Contains(printed, c.warn) {
			t.Errorf("fail-on %s: err %v, outputs %q, printed %q; want fail-on=%s", c.in, err, outputs, printed, c.want)
		}
	}
	n := len(ci.FailOns)
	named := "fail-on is " + strings.Join(ci.FailOns[:n-1], ", ") + " or " + ci.FailOns[n-1]
	if printed, _, err := resolveStep(t, d, "pull_request", "auto", "auto", "sometimes"); err == nil || !strings.Contains(printed, named) {
		t.Errorf("fail-on sometimes passed or does not say %q: %v %s", named, err, printed)
	}
	if !strings.Contains(string(b), `--fail-on "$FAIL_ON"`) {
		t.Error("the plan step does not pass --fail-on to pacto ci")
	}
}

// TestActionScanCommand: command scan (and auto on a schedule) runs pacto
// ci scan, and the scan input decides whether the scanners are installed.
func TestActionScanCommand(t *testing.T) {
	b := actionBytes(t)
	d := parseAction(t, b)
	if _, ok := d.Inputs["scan"]; !ok {
		t.Fatal("action.yml has no scan input")
	}
	for _, c := range []struct{ event, command, want string }{
		{"schedule", "auto", "scan"},
		{"workflow_dispatch", "scan", "scan"},
		{"push", "auto", "publish"},
		{"pull_request", "auto", "plan"},
	} {
		if got, err := resolveCommand(t, d, c.event, c.command, "auto"); err != nil || got != c.want {
			t.Errorf("%s with command %s: %q, %v, want %s", c.event, c.command, got, err, c.want)
		}
	}
	if out, err := resolveCommand(t, d, "push", "auto", "sometimes"); err == nil || !strings.Contains(out, "scan is auto or off") {
		t.Errorf("scan: sometimes passed: %v %s", err, out)
	}
	m := parseAction(t, mutate(t, b, `if [ "$GITHUB_EVENT_NAME" = schedule ]; then command=scan; fi`, ``))
	if got, _ := resolveCommand(t, m, "schedule", "auto", "auto"); got == "scan" {
		t.Error("the schedule mapping is not what resolves a scheduled run to scan")
	}
	var scan, install *actionStep
	for i := range d.Runs.Steps {
		switch d.Runs.Steps[i].Name {
		case "Scan":
			scan = &d.Runs.Steps[i]
		case "Install pacto":
			install = &d.Runs.Steps[i]
		}
	}
	if scan == nil || !strings.Contains(scan.Run, `pacto ci scan "$IN_PATH"`) {
		t.Fatalf("no Scan step running pacto ci scan: %+v", scan)
	}
	if install == nil || !strings.Contains(install.Env["PACTO_INSTALL_SCANNERS"], "inputs.scan == 'auto'") {
		t.Fatalf("Install pacto does not install the scanners from the scan input: %+v", install)
	}
}
