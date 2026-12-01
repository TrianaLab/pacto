package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The action's major tag (`v5`) is what `uses: trianalab/pacto@v5` resolves, so
// whoever moves it decides which code every caller on the major runs. It moves
// in one place only: the last step of the release job, after the GitHub Release
// is finalized, at the transaction's source commit.

const moveMajorTag = "release/orchestrator/move-major-tag.sh"

// majorTagStep returns the step of block that runs move-major-tag.sh, or "".
func majorTagStep(block string) string {
	i := strings.Index(block, moveMajorTag)
	if i < 0 {
		return ""
	}
	start := strings.LastIndex(block[:i], "\n      - ")
	end := strings.Index(block[i:], "\n      - ")
	if end < 0 {
		return block[start:]
	}
	return block[start : i+end]
}

// bareMajorTagPush matches a git command or ref that names a bare major tag
// such as `v5`, `refs/tags/v5` or `refs/tags/$MAJOR`.
var bareMajorTagPush = regexp.MustCompile(`refs/tags/v[0-9]+(["'\s]|$)|refs/tags/\$\{?MAJOR|git (tag|push)[^\n]*\sv[0-9]+(["'\s]|$)`)

// majorTagFindings reports every way workflows (file name to content) breaks
// the rule; none for a correct tree.
func majorTagFindings(t *testing.T, workflows map[string]string) []string {
	t.Helper()
	var out []string
	for file, text := range workflows {
		for _, l := range strings.Split(text, "\n") {
			if bareMajorTagPush.MatchString(l) {
				out = append(out, file+" pushes a major tag outside "+moveMajorTag+": "+strings.TrimSpace(l))
			}
		}
		if file == "release.yml" {
			continue
		}
		if strings.Contains(text, moveMajorTag) {
			out = append(out, file+" runs "+moveMajorTag)
		}
	}
	jobs := jobsOf(t, workflows["release.yml"])
	for name, block := range jobs {
		if name != "release" && strings.Contains(block, moveMajorTag) {
			out = append(out, "job "+name+" runs "+moveMajorTag)
		}
	}
	rel := jobs["release"]
	step := majorTagStep(rel)
	if step == "" {
		return append(out, "the release job does not run "+moveMajorTag)
	}
	if strings.Index(rel, moveMajorTag) < strings.LastIndex(rel, "finalize-release.sh") {
		out = append(out, "the major tag moves before the GitHub Release is finalized")
	}
	if strings.TrimRight(rel, "\n ") != strings.TrimRight(rel[:strings.Index(rel, step)]+step, "\n ") {
		out = append(out, "a step follows the major tag move")
	}
	for _, want := range []string{
		"TAG: v${{ needs.detect.outputs.core_version }}",
		"SRC: ${{ needs.detect.outputs.source_sha }}",
		`run: bash ` + moveMajorTag + ` "$TAG" "$SRC"`,
	} {
		if !strings.Contains(step, want) {
			out = append(out, "the major tag step lacks "+want)
		}
	}
	for _, tok := range []string{"github.sha", "GITHUB_SHA", "github.ref", "inputs."} {
		if strings.Contains(step, tok) {
			out = append(out, "the major tag step reads "+tok)
		}
	}
	return out
}

func readWorkflows(t *testing.T) map[string]string {
	t.Helper()
	dir := filepath.Join(repoRoot(t), ".github", "workflows")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".yml") || strings.HasSuffix(e.Name(), ".yaml") {
			b, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			out[e.Name()] = string(b)
		}
	}
	return out
}

func TestTheMajorTagMovesOnlyOnRelease(t *testing.T) {
	wfs := readWorkflows(t)
	if f := majorTagFindings(t, wfs); len(f) > 0 {
		t.Fatalf("the major tag rule is broken:\n%s", strings.Join(f, "\n"))
	}

	// The check bites: a copy with the step in another job, or reading the
	// dispatch commit, or pushing the tag from another workflow, is refused.
	rel := wfs["release.yml"]
	step := majorTagStep(jobsOf(t, rel)["release"])
	moved := strings.Replace(strings.Replace(rel, step, "", 1), "\n  release:\n", step+"\n\n  release:\n", 1)
	mutants := map[string]map[string]string{
		"moved to the docs job": {"release.yml": moved},
		"reads github.sha":      {"release.yml": strings.Replace(rel, step, strings.Replace(step, "needs.detect.outputs.source_sha", "github.sha", 1), 1)},
		"another workflow":      {"release.yml": rel, "pacto.yml": "jobs:\n  x:\n    steps:\n      - run: git push --force origin HEAD:refs/tags/v5\n"},
	}
	for name, m := range mutants {
		if len(majorTagFindings(t, m)) == 0 {
			t.Errorf("a copy whose major tag step is %s passes the check", name)
		}
	}
}

// tagRepos builds a repository with two commits and a bare remote it pushes to.
func tagRepos(t *testing.T) (dir, first, head string) {
	t.Helper()
	dir, first, head = gitRepo(t)
	remote := filepath.Join(t.TempDir(), "origin.git")
	if out, err := exec.Command("git", "init", "--bare", "-q", remote).CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %v\n%s", err, out)
	}
	for _, args := range [][]string{{"remote", "add", "origin", remote}, {"push", "-q", "origin", "main"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return dir, first, head
}

// releaseTag publishes tag at sha on the remote, as core-tag does.
func releaseTag(t *testing.T, dir, tag, sha string) {
	t.Helper()
	for _, args := range [][]string{{"tag", tag, sha}, {"push", "-q", "origin", "refs/tags/" + tag}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

func runMoveMajorTag(t *testing.T, dir, tag, src string) (string, error) {
	t.Helper()
	cmd := exec.Command("bash", filepath.Join(repoRoot(t), moveMajorTag), tag, src)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// remoteTag resolves a tag on the bare remote to its commit, or "".
func remoteTag(t *testing.T, dir, tag string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "ls-remote", "origin", "refs/tags/"+tag).Output()
	if err != nil {
		t.Fatal(err)
	}
	if f := strings.Fields(string(out)); len(f) > 0 {
		return f[0]
	}
	return ""
}

func TestMoveMajorTagRefusesWrongCommit(t *testing.T) {
	dir, first, head := tagRepos(t)
	releaseTag(t, dir, "v4.1.0", first)
	if out, err := runMoveMajorTag(t, dir, "v4.1.0", head); err == nil {
		t.Fatalf("moved v4 for a release tag that names another commit:\n%s", out)
	}
	if got := remoteTag(t, dir, "v4"); got != "" {
		t.Errorf("v4 was created at %s", got)
	}
	if out, err := runMoveMajorTag(t, dir, "v4.2.0", head); err == nil {
		t.Fatalf("moved v4 for a release tag the remote does not hold:\n%s", out)
	}
}

func TestMoveMajorTagNeverMovesBackwards(t *testing.T) {
	dir, first, head := tagRepos(t)
	releaseTag(t, dir, "v4.1.0", head)
	if out, err := runMoveMajorTag(t, dir, "v4.1.0", head); err != nil {
		t.Fatalf("v4.1.0: %v\n%s", err, out)
	}
	// A recovery of an older release runs after v4 moved past it.
	releaseTag(t, dir, "v4.0.1", first)
	out, err := runMoveMajorTag(t, dir, "v4.0.1", first)
	if err != nil {
		t.Fatalf("an older release turned the run red: %v\n%s", err, out)
	}
	if got := remoteTag(t, dir, "v4"); got != head {
		t.Errorf("v4 moved back to %s, want %s", got, head)
	}
	if !strings.Contains(out, "unchanged") {
		t.Errorf("the run does not say v4 stayed:\n%s", out)
	}
}

func TestMoveMajorTagCreatesThenMoves(t *testing.T) {
	dir, first, head := tagRepos(t)
	releaseTag(t, dir, "v4.0.0", first)
	if out, err := runMoveMajorTag(t, dir, "v4.0.0", first); err != nil {
		t.Fatalf("v4.0.0: %v\n%s", err, out)
	}
	if got := remoteTag(t, dir, "v4"); got != first {
		t.Fatalf("v4 = %q after the first release, want %s", got, first)
	}
	releaseTag(t, dir, "v4.1.0", head)
	if out, err := runMoveMajorTag(t, dir, "v4.1.0", head); err != nil {
		t.Fatalf("v4.1.0: %v\n%s", err, out)
	}
	if got := remoteTag(t, dir, "v4"); got != head {
		t.Fatalf("v4 = %q after the second release, want %s", got, head)
	}
	// A resumed run is a no-op.
	out, err := runMoveMajorTag(t, dir, "v4.1.0", head)
	if err != nil || !strings.Contains(out, "nothing to do") {
		t.Fatalf("a resumed run is not a no-op: %v\n%s", err, out)
	}
	// A pre-release never moves the major tag.
	releaseTag(t, dir, "v5.0.0-rc.1", head)
	if out, err := runMoveMajorTag(t, dir, "v5.0.0-rc.1", head); err != nil {
		t.Fatalf("v5.0.0-rc.1: %v\n%s", err, out)
	}
	if got := remoteTag(t, dir, "v5"); got != "" {
		t.Errorf("a pre-release created v5 at %s", got)
	}
}

func TestReleaseNotesNameTheAction(t *testing.T) {
	bin := t.TempDir()
	argsFile := filepath.Join(t.TempDir(), "args")
	// A stand-in gh: no release exists yet, and create records its arguments.
	stub := "#!/usr/bin/env bash\n" +
		"[ \"$1 $2\" = \"release view\" ] && exit 1\n" +
		"printf '%s\\n' \"$@\" > " + argsFile + "\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(stub), 0o700); err != nil {
		t.Fatal(err)
	}
	dist := t.TempDir()
	if err := os.WriteFile(filepath.Join(dist, "checksums.txt"), []byte("x  pacto_linux_amd64\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", filepath.Join(repoRoot(t), "release", "orchestrator", "finalize-release.sh"), "v5.2.0", "abc")
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "PACTO_DIST_DIR="+dist)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("finalize-release.sh: %v\n%s", err, out)
	}
	b, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	args := string(b)
	for _, want := range []string{"--generate-notes", "--notes", "uses: trianalab/pacto@v5", "pacto ci init"} {
		if !strings.Contains(args, want) {
			t.Errorf("gh release create lacks %q:\n%s", want, args)
		}
	}
}
