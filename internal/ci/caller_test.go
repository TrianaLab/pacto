package ci

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"gopkg.in/yaml.v3"
)

// dev is a development build: it pins the action's major tag.
var dev = Build{Version: "dev"}

// release is the build of v4.6.1 from its release commit.
var release = Build{Version: "v4.6.1", Commit: "0123456789abcdef0123456789abcdef01234567"}

// callerJobs is the GitHub caller b writes, parsed.
func callerJobs(t *testing.T, b Build) (top map[string]any, jobs map[string]struct {
	If          string            `yaml:"if"`
	Permissions map[string]string `yaml:"permissions"`
	Steps       []map[string]any  `yaml:"steps"`
}) {
	t.Helper()
	_, content := Caller("github", b)
	var doc struct {
		Permissions map[string]any `yaml:"permissions"`
		Jobs        map[string]struct {
			If          string            `yaml:"if"`
			Permissions map[string]string `yaml:"permissions"`
			Steps       []map[string]any  `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal([]byte(content), &doc); err != nil {
		t.Fatalf("parse:\n%s\n%v", content, err)
	}
	return doc.Permissions, doc.Jobs
}

// TestCallerIsFifteenLines: two jobs of six lines under on, permissions and
// jobs, the size #452's pactification budget counts.
func TestCallerIsFifteenLines(t *testing.T) {
	for _, b := range []Build{dev, release} {
		if path, content := Caller("github", b); path != ".github/workflows/pacto.yml" || Lines(content) != 15 {
			t.Fatalf("path %q, %d lines:\n%s", path, Lines(content), content)
		}
	}
}

func TestCallerPermissionsAreLeast(t *testing.T) {
	top, jobs := callerJobs(t, release)
	if top == nil || len(top) != 0 {
		t.Errorf("workflow permissions %v, want {}", top)
	}
	want := map[string]map[string]string{
		"plan":    {"contents": "read", "packages": "read", "pull-requests": "write", "checks": "write"},
		"publish": {"contents": "read", "packages": "write", "id-token": "write"},
	}
	if len(jobs) != 2 {
		t.Fatalf("jobs %v", jobs)
	}
	for name, perms := range want {
		if !maps.Equal(jobs[name].Permissions, perms) {
			t.Errorf("%s permissions %v, want %v", name, jobs[name].Permissions, perms)
		}
	}
	// A pull-request run never reaches the job that can publish or sign.
	if jobs["plan"].If != "github.event_name == 'pull_request'" || !strings.Contains(jobs["publish"].If, "refs/heads/{0}', github.event.repository.default_branch") {
		t.Errorf("plan if %q, publish if %q", jobs["plan"].If, jobs["publish"].If)
	}
}

func TestCallerPinsTheReleaseCommit(t *testing.T) {
	_, content := Caller("github", release)
	want := "      - uses: trianalab/pacto@" + release.Commit + " # v4.6.1\n"
	if strings.Count(content, want) != 2 {
		t.Fatalf("want two %q:\n%s", want, content)
	}
	_, jobs := callerJobs(t, release)
	for name, j := range jobs {
		if len(j.Steps) != 1 || j.Steps[0]["uses"] != "trianalab/pacto@"+release.Commit {
			t.Errorf("%s steps %v", name, j.Steps)
		}
	}
}

// TestActionPinIsPublished (product review #706, M1): a development build
// pins the newest published release, release/release-manifest.json's
// units.cli.tag (no major tag exists), says while that release lacks
// action.yml, and apply-release-plan.mjs moves the pin with each release.
func TestActionPinIsPublished(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "release", "release-manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Units map[string]struct{ Tag string } `json:"units"`
	}
	if err := json.Unmarshal(raw, &m); err != nil || m.Units["cli"].Tag != PublishedTag {
		t.Fatalf("PublishedTag %q, units.cli.tag %q (%v)", PublishedTag, m.Units["cli"].Tag, err)
	}
	for _, b := range []Build{
		dev,
		{Version: "v4.6.1-rc.1", Commit: release.Commit}, // a pre-release
		{Version: "v4.6.1", Commit: "abc"},               // no full commit
		{Version: "4.6.1", Commit: release.Commit},       // no v
	} {
		if got := b.ActionRef(); got != "trianalab/pacto@"+PublishedTag {
			t.Errorf("%+v: %q", b, got)
		}
		if (b.PinNote() != "") == publishedTagHasAction {
			t.Errorf("%+v: note %q while the release has action.yml %v", b, b.PinNote(), publishedTagHasAction)
		}
	}
	if release.PinNote() != "" {
		t.Errorf("a release build pins its own commit, which holds action.yml: %q", release.PinNote())
	}
	script, err := os.ReadFile(filepath.Join("..", "..", "release", "scripts", "apply-release-plan.mjs"))
	if err != nil || !strings.Contains(string(script), "rewriteCallerPin(s, tag)") {
		t.Errorf("apply-release-plan.mjs does not move PublishedTag (%v)", err)
	}
}

// TestReleaseRewritesThePin runs the release script's rewrite
// (release/scripts/caller-pin.mjs) over caller.go: the pin moves to the
// release's tag and the note goes, in Go that still parses.
func TestReleaseRewritesThePin(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not on PATH; CI always has it")
	}
	module, _ := filepath.Abs(filepath.Join("..", "..", "release", "scripts", "caller-pin.mjs"))
	cmd := exec.Command("node", "--input-type=module", "-e",
		"import {rewriteCallerPin} from "+strconv.Quote("file://"+module)+"; import {readFileSync} from 'node:fs'; process.stdout.write(rewriteCallerPin(readFileSync('caller.go', 'utf8'), 'v9.8.7'))")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if _, perr := parser.ParseFile(token.NewFileSet(), "caller.go", out, 0); perr != nil ||
		!regexp.MustCompile(`PublishedTag\s*= "v9\.8\.7"`).Match(out) || !regexp.MustCompile(`publishedTagHasAction\s*= true`).Match(out) {
		t.Errorf("the release rewrite of caller.go: %v\n%s", perr, out)
	}
}

func TestCallerGitLabWithinBudget(t *testing.T) {
	path, content := Caller("gitlab", dev)
	if path != ".gitlab-ci.yml" || Lines(content) != 2 || content != "include:\n  - remote: "+dev.GitLabIncludeURL()+"\n" {
		t.Fatalf("path %q, %d lines:\n%s", path, Lines(content), content)
	}
}

// TestCallerGitLabPinsLikeTheAction: a release build includes the template of
// its own release commit, any other build the major tag's, in this
// repository: the archived pacto-actions is never named.
func TestCallerGitLabPinsLikeTheAction(t *testing.T) {
	const raw = "https://raw.githubusercontent.com/trianalab/pacto/"
	for b, want := range map[Build]string{
		release: raw + release.Commit + "/integrations/gitlab/pacto.yml",
		dev:     raw + PublishedTag + "/integrations/gitlab/pacto.yml",
		{Version: "v4.6.1-rc.1", Commit: release.Commit}: raw + PublishedTag + "/integrations/gitlab/pacto.yml",
	} {
		_, content := Caller("gitlab", b)
		if got := b.GitLabIncludeURL(); got != want || content != "include:\n  - remote: "+want+"\n" || strings.Contains(content, "pacto-actions") {
			t.Errorf("%+v: %q\n%s", b, got, content)
		}
	}
	if _, err := os.Stat(filepath.Join("..", "..", GitLabTemplate)); err != nil {
		t.Fatalf("the include names %s, which this repository lacks: %v", GitLabTemplate, err)
	}
}

func TestCallerUnknownPlatform(t *testing.T) {
	if path, content := Caller("jenkins", dev); path != "" || content != "" {
		t.Fatalf("path %q, content %q", path, content)
	}
}

func TestLinesCountsNonBlank(t *testing.T) {
	if n := Lines("a\n\n  \nb\n"); n != 2 {
		t.Fatalf("Lines = %d", n)
	}
}

// examplePin is the uses: ref the guide's GitHub example shows: a release
// build writes its own commit and version there.
const examplePin = "<commit-sha> # vX.Y.Z"

// TestCallerExamplesAreCurrent: the callers the guide includes are what
// pacto ci init writes, a release build's pin replaced by examplePin.
// PACTO_UPDATE_CI_EXAMPLES=1 rewrites them.
func TestCallerExamplesAreCurrent(t *testing.T) {
	for platform, file := range map[string]string{"github": "github/pacto.yml", "gitlab": "gitlab/.gitlab-ci.yml"} {
		_, content := Caller(platform, release)
		content = strings.ReplaceAll(content, release.Commit+" # "+release.Version, examplePin)
		content = strings.ReplaceAll(content, release.Commit, "<commit-sha>")
		golden := filepath.Join("..", "..", "examples", "ci", file)
		if os.Getenv("PACTO_UPDATE_CI_EXAMPLES") == "1" {
			if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(golden, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		got, err := os.ReadFile(golden)
		if err != nil || string(got) != content {
			t.Errorf("%s is stale (err %v); run PACTO_UPDATE_CI_EXAMPLES=1 go test ./internal/ci -run TestCallerExamplesAreCurrent", golden, err)
		}
	}
}

func TestDetectPlatform(t *testing.T) {
	for name, tc := range map[string]struct {
		fs   fstest.MapFS
		want string
		err  string
	}{
		"github":  {fs: fstest.MapFS{".github/dependabot.yml": {}}, want: "github"},
		"gitlab":  {fs: fstest.MapFS{".gitlab-ci.yml": {}}, want: "gitlab"},
		"both":    {fs: fstest.MapFS{".github/dependabot.yml": {}, ".gitlab-ci.yml": {}}, err: "both .github/ and .gitlab-ci.yml"},
		"neither": {fs: fstest.MapFS{"README.md": {}}, err: "neither .github/ nor .gitlab-ci.yml"},
		// A file named .github is no GitHub folder.
		"github file": {fs: fstest.MapFS{".github": {}}, err: "neither"},
	} {
		got, err := DetectPlatform(tc.fs)
		if got != tc.want || (err == nil) != (tc.err == "") || err != nil && (!strings.Contains(err.Error(), tc.err) || !strings.Contains(err.Error(), "--platform github|gitlab")) {
			t.Errorf("%s: got %q, err %v", name, got, err)
		}
	}
}
