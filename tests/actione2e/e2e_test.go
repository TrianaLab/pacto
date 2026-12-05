//go:build actione2e

// Package actione2e runs pacto ci comment --post against a real pull request
// in the sandbox repository: one sticky comment updated in place, one inline
// suggestion that a second push does not duplicate, and the Pacto check run
// with its annotations. It runs only in the action-e2e job of pacto.yml,
// which mints a GitHub App token for the sandbox; it fails, never skips, when
// that token is missing.
package actione2e

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// marker starts the sticky comment (ci.CommentMarker).
const marker = "<!-- pacto-ci -->"

// sandbox is the GitHub API for the sandbox repository.
type sandbox struct {
	t                *testing.T
	api, token, repo string
}

// call sends one request and decodes the answer into out; any status
// outside 2xx fails the test.
func (s sandbox) call(method, path string, in, out any) {
	s.t.Helper()
	if err := s.try(method, path, in, out); err != nil {
		s.t.Fatal(err)
	}
}

// try is call that returns the error, for the cleanup.
func (s sandbox) try(method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, s.api+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("%s %s: %s: %s", method, path, resp.Status, data)
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

func env(t *testing.T, name string) string {
	t.Helper()
	v := os.Getenv(name)
	if v == "" {
		t.Fatalf("%s is not set: this test runs only in the action-e2e job of .github/workflows/pacto.yml, which mints a GitHub App token for the sandbox repository", name)
	}
	return v
}

type comment struct {
	ID   int64  `json:"id"`
	Body string `json:"body"`
	Path string `json:"path"`
	Line int    `json:"line"`
	User struct {
		Login string `json:"login"`
	} `json:"user"`
}

func TestStickyCommentInlineSuggestionAndCheckRun(t *testing.T) {
	s := sandbox{t: t, token: env(t, "PACTO_E2E_TOKEN"), repo: env(t, "PACTO_E2E_REPO"),
		api: strings.TrimSuffix(cmp.Or(os.Getenv("GITHUB_API_URL"), "https://api.github.com"), "/")}
	author := env(t, "PACTO_E2E_AUTHOR")
	pacto := buildPacto(t)

	head, pr := openPullRequest(t, s)
	event := filepath.Join(t.TempDir(), "event.json")
	writeJSON(t, event, map[string]any{"pull_request": map[string]any{
		"number": pr,
		"head":   map[string]any{"sha": head, "repo": map[string]string{"full_name": s.repo}},
		"base":   map[string]any{"repo": map[string]string{"full_name": s.repo}},
	}})
	runEnv := append(os.Environ(), "GITHUB_REPOSITORY="+s.repo, "GITHUB_EVENT_PATH="+event,
		"GH_TOKEN="+s.token, "GITHUB_API_URL="+s.api, "GITHUB_STEP_SUMMARY="+filepath.Join(t.TempDir(), "summary.md"))
	for _, plan := range []string{"plan-1.json", "plan-2.json"} {
		out := run(t, pacto, runEnv, "ci", "comment", filepath.Join("testdata", plan), "--post", "--author", author)
		t.Logf("%s:\n%s", plan, out)
		if strings.Contains(out, "skipped") {
			t.Errorf("posting %s skipped a step:\n%s", plan, out)
		}
	}
	want := run(t, pacto, nil, "ci", "comment", filepath.Join("testdata", "plan-2.json"), "--commit", head)

	assertSticky(t, s, pr, author, want)
	assertInline(t, s, pr, author)
	assertCheckRun(t, s, head, want)
}

// buildPacto builds the pacto of this checkout.
func buildPacto(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "pacto")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/pacto")
	cmd.Dir = filepath.Join("..", "..")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/pacto: %v\n%s", err, out)
	}
	return bin
}

// run runs pacto with env (nil keeps the test's) and returns its stdout.
func run(t *testing.T, bin string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("pacto %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return stdout.String()
}

func writeJSON(t *testing.T, file string, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err == nil {
		err = os.WriteFile(file, b, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// openPullRequest creates a branch from main holding testdata/pacto.yaml
// and opens a pull request from it; the cleanup closes the pull request and
// deletes the branch whatever happened. It returns the head commit and the
// pull request number.
func openPullRequest(t *testing.T, s sandbox) (string, int) {
	t.Helper()
	branch := "pacto-e2e-" + cmp.Or(os.Getenv("GITHUB_RUN_ID"), fmt.Sprint(time.Now().Unix())) + "-" + cmp.Or(os.Getenv("GITHUB_RUN_ATTEMPT"), "1")
	var base struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	s.call(http.MethodGet, "/repos/"+s.repo+"/git/ref/heads/main", nil, &base)
	s.call(http.MethodPost, "/repos/"+s.repo+"/git/refs", map[string]string{"ref": "refs/heads/" + branch, "sha": base.Object.SHA}, nil)
	t.Cleanup(func() {
		if err := s.try(http.MethodDelete, "/repos/"+s.repo+"/git/refs/heads/"+url.PathEscape(branch), nil, nil); err != nil {
			t.Errorf("cleanup: %v", err)
		} else {
			t.Logf("cleanup: deleted branch %s", branch)
		}
	})
	content, err := os.ReadFile(filepath.Join("testdata", "pacto.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var put struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	s.call(http.MethodPut, "/repos/"+s.repo+"/contents/pacto.yaml", map[string]string{
		"message": "test: add a contract with a dependency that declares no range",
		"content": base64.StdEncoding.EncodeToString(content),
		"branch":  branch,
	}, &put)
	var pr struct {
		Number int `json:"number"`
	}
	s.call(http.MethodPost, "/repos/"+s.repo+"/pulls", map[string]string{
		"title": "pacto action e2e " + branch, "head": branch, "base": "main",
		"body": "Opened and closed by the action-e2e job of TrianaLab/pacto.",
	}, &pr)
	t.Cleanup(func() {
		if err := s.try(http.MethodPatch, fmt.Sprintf("/repos/%s/pulls/%d", s.repo, pr.Number), map[string]string{"state": "closed"}, nil); err != nil {
			t.Errorf("cleanup: %v", err)
		} else {
			t.Logf("cleanup: closed pull request #%d", pr.Number)
		}
	})
	return put.Commit.SHA, pr.Number
}

// assertSticky: exactly one comment starts with the marker, the author wrote
// it and its body is the second render.
func assertSticky(t *testing.T, s sandbox, pr int, author, want string) {
	t.Helper()
	var all []comment
	s.call(http.MethodGet, fmt.Sprintf("/repos/%s/issues/%d/comments?per_page=100", s.repo, pr), nil, &all)
	var sticky []comment
	for _, c := range all {
		if strings.HasPrefix(c.Body, marker) {
			sticky = append(sticky, c)
		}
	}
	if len(sticky) != 1 {
		t.Fatalf("%d comments start with %s, want exactly one updated in place", len(sticky), marker)
	}
	if sticky[0].User.Login != author {
		t.Errorf("the sticky comment was written by %s, want %s", sticky[0].User.Login, author)
	}
	if strings.TrimSpace(sticky[0].Body) != strings.TrimSpace(want) {
		t.Errorf("the sticky comment is not the second render:\n--- got\n%s\n--- want\n%s", sticky[0].Body, want)
	}
	t.Log("PASS sticky: one comment, updated in place to the second render")
}

// assertInline: exactly one review comment, on pacto.yaml line 12, holding
// a suggestion block and its code.
func assertInline(t *testing.T, s sandbox, pr int, author string) {
	t.Helper()
	var all []comment
	s.call(http.MethodGet, fmt.Sprintf("/repos/%s/pulls/%d/comments?per_page=100", s.repo, pr), nil, &all)
	if len(all) != 1 {
		t.Fatalf("%d review comments, want exactly one: the second post must not duplicate the suggestion", len(all))
	}
	c := all[0]
	if c.Path != "pacto.yaml" || c.Line != 12 || c.User.Login != author {
		t.Errorf("review comment on %s line %d by %s, want pacto.yaml line 12 by %s", c.Path, c.Line, c.User.Login, author)
	}
	for _, part := range []string{"```suggestion\n", "`RangeNotProposed`"} {
		if !strings.Contains(c.Body, part) {
			t.Errorf("the review comment holds no %q:\n%s", part, c.Body)
		}
	}
	t.Log("PASS inline: one suggestion on line 12, not duplicated by the second post")
}

// assertCheckRun: the latest check run Pacto on the head failed, carries at
// least one annotation and its summary is the comment.
func assertCheckRun(t *testing.T, s sandbox, head, want string) {
	t.Helper()
	var runs struct {
		CheckRuns []struct {
			Conclusion string `json:"conclusion"`
			Output     struct {
				Summary          string `json:"summary"`
				AnnotationsCount int    `json:"annotations_count"`
			} `json:"output"`
		} `json:"check_runs"`
	}
	// The check-runs listing lags the creates by a few seconds: at first it
	// lists none, or the first post's run as the latest, and its
	// annotations_count can read 0 for a run already listed.
	for i := 0; i < 10; i++ {
		if i > 0 {
			time.Sleep(3 * time.Second)
		}
		s.call(http.MethodGet, "/repos/"+s.repo+"/commits/"+head+"/check-runs?check_name=Pacto&filter=latest", nil, &runs)
		if len(runs.CheckRuns) > 0 && strings.TrimSpace(runs.CheckRuns[0].Output.Summary) == strings.TrimSpace(want) && runs.CheckRuns[0].Output.AnnotationsCount > 0 {
			break
		}
	}
	if len(runs.CheckRuns) == 0 {
		t.Fatal("no check run named Pacto on the head commit")
	}
	r := runs.CheckRuns[0]
	if r.Conclusion != "failure" {
		t.Errorf("check run conclusion %q, want failure: the plan is blocked", r.Conclusion)
	}
	if r.Output.AnnotationsCount < 1 {
		t.Error("the check run carries no annotation")
	}
	if strings.TrimSpace(r.Output.Summary) != strings.TrimSpace(want) {
		t.Errorf("the check run summary is not the comment:\n--- got\n%s\n--- want\n%s", r.Output.Summary, want)
	}
	t.Log("PASS check run: Pacto failed with annotations and the comment as its summary")
}
