package cli

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// noDashboard answers every capabilities request with an error, as an
// unreachable dashboard would.
func noDashboard(t *testing.T) {
	t.Helper()
	prev := capabilitiesClient
	capabilitiesClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("unreachable") })}
	t.Cleanup(func() { capabilitiesClient = prev })
}

func TestCICommentPrints(t *testing.T) {
	noDashboard(t)
	plan := filepath.Join("..", "ci", "testdata", "comment")
	want, err := os.ReadFile(filepath.Join(plan, "breaking.md"))
	if err != nil {
		t.Fatal(err)
	}
	out, _, err := runRoot(t, defaultDeps(), nil, "ci", "comment", filepath.Join(plan, "breaking.json"),
		"--dashboard-url", "https://pacto.acme.io", "--run-url", "https://github.com/acme/shop/actions/runs/1", "--commit", "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678")
	if err != nil || out != string(want) {
		t.Fatalf("err %v, stdout:\n%s", err, out)
	}
	if out, _, err := runRoot(t, defaultDeps(), nil, "ci", "comment", filepath.Join(plan, "quiet.json")); err != nil || out != "" {
		t.Fatalf("quiet: err %v, stdout %q", err, out)
	}
}

func TestCICommentLinksTheAuditLogWhenServed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"auditLog": true}`)) }))
	defer srv.Close()
	out, _, err := runRoot(t, defaultDeps(), nil, "ci", "comment", filepath.Join("..", "ci", "testdata", "comment", "breaking.json"), "--dashboard-url", srv.URL)
	if err != nil || !strings.Contains(out, "[Audit log]("+srv.URL+"/#/audit)") {
		t.Fatalf("err %v, stdout:\n%s", err, out)
	}
}

func TestCICommentRefusesBadInput(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "plan.json")
	if err := os.WriteFile(bad, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	for args, want := range map[string]string{
		"x.json --mode loud":                    "--mode loud: want auto, always, off",
		filepath.Join(t.TempDir(), "none.json"): "no such file",
		bad:                                     "not a pacto ci plan",
	} {
		_, _, err := runRoot(t, defaultDeps(), nil, append([]string{"ci", "comment"}, strings.Fields(args)...)...)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err %v, want %q", args, err, want)
		}
	}
}

// postEnv points --post at api with the event in testdata/events.
func postEnv(t *testing.T, api, event string) string {
	t.Helper()
	summary := filepath.Join(t.TempDir(), "summary.md")
	t.Setenv("GITHUB_API_URL", api)
	t.Setenv("GITHUB_REPOSITORY", "acme/shop")
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "ghs_test")
	t.Setenv("GITHUB_EVENT_PATH", filepath.Join("..", "ci", "testdata", "events", event+".json"))
	t.Setenv("GITHUB_STEP_SUMMARY", summary)
	return summary
}

func TestCICommentPostsAndNeverFails(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		switch {
		case strings.HasSuffix(r.URL.Path, "/check-runs"):
			w.WriteHeader(http.StatusForbidden)
		case r.Method == http.MethodGet:
			_, _ = w.Write([]byte("[]"))
		default:
			_, _ = w.Write([]byte("{}"))
		}
	}))
	defer srv.Close()
	summary := postEnv(t, srv.URL, "pr")
	plan := filepath.Join("..", "ci", "testdata", "comment", "breaking.json")
	out, _, err := runRoot(t, defaultDeps(), nil, "ci", "comment", plan, "--post", "--path", "services")
	if err != nil {
		t.Fatalf("an API error failed the step: %v", err)
	}
	if !strings.Contains(out, "pacto: skipped check run: POST /repos/acme/shop/check-runs: 403") || !strings.Contains(out, "::error file=services/") ||
		!strings.Contains(out, "pacto: posted the sticky comment") {
		t.Fatalf("stdout:\n%s", out)
	}
	if s, _ := os.ReadFile(summary); !strings.Contains(string(s), "a1b2c3d") || strings.Contains(out, "## ") {
		t.Fatalf("summary %q, stdout printed the body", s)
	}
	if len(paths) != 5 {
		t.Fatalf("requests %v", paths)
	}
}

func TestCICommentPostFork(t *testing.T) {
	summary := postEnv(t, "http://127.0.0.1:1", "fork")
	plan := filepath.Join("..", "ci", "testdata", "comment", "safe.json")
	out, _, err := runRoot(t, defaultDeps(), nil, "ci", "comment", plan, "--post")
	if err != nil || !strings.Contains(out, "pacto: skipped comment:") {
		t.Fatalf("err %v, stdout:\n%s", err, out)
	}
	if s, _ := os.ReadFile(summary); len(s) == 0 {
		t.Fatal("no step summary")
	}
	t.Setenv("GITHUB_STEP_SUMMARY", filepath.Join(t.TempDir(), "none", "summary.md"))
	if _, stderr, err := runRoot(t, defaultDeps(), nil, "ci", "comment", plan, "--post"); err != nil || !strings.Contains(stderr, "step summary not written") {
		t.Fatalf("err %v, stderr %q", err, stderr)
	}
	t.Setenv("GITHUB_STEP_SUMMARY", "")
	if out, _, err := runRoot(t, defaultDeps(), nil, "ci", "comment", plan, "--post"); err != nil || out == "" {
		t.Fatalf("err %v", err)
	}
}

func TestCICommentPostNeedsAToken(t *testing.T) {
	postEnv(t, "http://127.0.0.1:1", "pr")
	t.Setenv("GITHUB_TOKEN", "")
	plan := filepath.Join("..", "ci", "testdata", "comment", "safe.json")
	if _, _, err := runRoot(t, defaultDeps(), nil, "ci", "comment", plan, "--post"); err == nil || !strings.Contains(err.Error(), "--post: neither GH_TOKEN nor GITHUB_TOKEN") {
		t.Fatalf("err %v", err)
	}
}
