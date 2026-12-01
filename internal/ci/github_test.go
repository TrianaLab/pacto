package ci

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const testToken = "ghs_s3cr3tT0k3n"

// request is one request the fake API recorded.
type request struct {
	Method, Path, Body string
}

// fakeAPI is a GitHub REST API in memory for repository acme/shop and pull
// request 7: issue comments, review comments, files and check runs.
type fakeAPI struct {
	mu       sync.Mutex
	reqs     []request
	issue    []ghComment
	review   []ghComment
	files    []prFile
	nextID   int64
	fail     map[string][]int // "METHOD path" -> statuses to answer first
	srv      *httptest.Server
	poster   string
	tokenBad bool
}

func newFakeAPI(t *testing.T) *fakeAPI {
	f := &fakeAPI{nextID: 100, fail: map[string][]int{}, poster: DefaultAuthor}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeAPI) gh() GitHub {
	return GitHub{API: f.srv.URL, Token: testToken, Repo: "acme/shop", Author: DefaultAuthor, HTTP: f.srv.Client(), sleep: func(time.Duration) {}}
}

func (f *fakeAPI) comment(login, body string) ghComment {
	f.nextID++
	c := ghComment{ID: f.nextID, Body: body}
	c.User.Login = login
	return c
}

func (f *fakeAPI) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	f.reqs = append(f.reqs, request{r.Method, r.URL.Path, string(body)})
	if r.Header.Get("Authorization") != "Bearer "+testToken {
		f.tokenBad = true
	}
	key := r.Method + " " + r.URL.Path
	if st := f.fail[key]; len(st) > 0 {
		f.fail[key] = st[1:]
		w.WriteHeader(st[0])
		_, _ = fmt.Fprintf(w, `{"message":"Resource not accessible by integration %s"}`, testToken)
		return
	}
	var in struct {
		Body     string          `json:"body"`
		Comments []reviewComment `json:"comments"`
	}
	_ = json.Unmarshal(body, &in)
	id, _ := strconv.ParseInt(r.URL.Path[strings.LastIndexByte(r.URL.Path, '/')+1:], 10, 64)
	switch key {
	case "GET /repos/acme/shop/issues/7/comments":
		writeJSON(w, f.issue)
	case "POST /repos/acme/shop/issues/7/comments":
		f.issue = append(f.issue, f.comment(f.poster, in.Body))
		writeJSON(w, map[string]any{})
	case "GET /repos/acme/shop/pulls/7/files":
		writeJSON(w, f.files)
	case "GET /repos/acme/shop/pulls/7/comments":
		writeJSON(w, f.review)
	case "POST /repos/acme/shop/pulls/7/reviews":
		for _, c := range in.Comments {
			f.review = append(f.review, f.comment(f.poster, c.Body))
		}
		writeJSON(w, map[string]any{})
	case "POST /repos/acme/shop/check-runs":
		writeJSON(w, map[string]any{"id": 99})
	case "PATCH /repos/acme/shop/check-runs/99":
		writeJSON(w, map[string]any{})
	default:
		f.patchOrDelete(w, r.Method, id, in.Body)
	}
}

func (f *fakeAPI) patchOrDelete(w http.ResponseWriter, method string, id int64, body string) {
	for i := range f.issue {
		if f.issue[i].ID == id && method == http.MethodPatch {
			f.issue[i].Body = body
			writeJSON(w, map[string]any{})
			return
		}
	}
	for i := range f.review {
		if f.review[i].ID == id && method == http.MethodDelete {
			f.review = append(f.review[:i], f.review[i+1:]...)
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	w.WriteHeader(http.StatusNotFound)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// count is the number of recorded requests with method and path.
func (f *fakeAPI) count(method, path string) int {
	n := 0
	for _, r := range f.reqs {
		if r.Method == method && r.Path == path {
			n++
		}
	}
	return n
}

// bodies are the recorded bodies of method and path.
func (f *fakeAPI) bodies(method, path string) []string {
	var out []string
	for _, r := range f.reqs {
		if r.Method == method && r.Path == path {
			out = append(out, r.Body)
		}
	}
	return out
}

var prEvent = Event{PR: 7, HeadSHA: "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678", HeadRepo: "acme/shop", BaseRepo: "acme/shop"}

// paymentsPatch changes lines 3 to 5 of payments/pacto.yaml.
const paymentsPatch = "@@ -1,4 +1,6 @@\n service:\n   name: payments\n+  owner: team-payments\n+dependencies:\n+  - name: ledger\n-old: line\n\\ No newline at end of file"

func testComment(body string) Comment {
	return Comment{Body: CommentMarker + "\n" + body + "\n", Summary: CommentMarker + "\n## ✕ Breaks 1 consumer\n\nfull\n"}
}

const (
	pathSticky = "/repos/acme/shop/issues/7/comments"
	pathReview = "/repos/acme/shop/pulls/7/reviews"
	pathChecks = "/repos/acme/shop/check-runs"
)

func TestStickyCreatesOnce(t *testing.T) {
	f := newFakeAPI(t)
	r := f.gh().Post(context.Background(), prEvent, testComment("first"), "clear")
	if f.count("POST", pathSticky) != 1 || len(f.issue) != 1 || !strings.HasPrefix(f.issue[0].Body, CommentMarker) {
		t.Fatalf("issue comments %+v, report %+v", f.issue, r)
	}
	f.gh().Post(context.Background(), prEvent, testComment("first"), "clear")
	if f.count("POST", pathSticky) != 1 || f.count("PATCH", fmt.Sprintf("/repos/acme/shop/issues/comments/%d", f.issue[0].ID)) != 0 {
		t.Fatalf("an unchanged comment was posted or patched again: %+v", f.reqs)
	}
}

func TestStickyUpdatesInPlace(t *testing.T) {
	f := newFakeAPI(t)
	f.gh().Post(context.Background(), prEvent, testComment("first"), "blocked")
	r := f.gh().Post(context.Background(), prEvent, testComment("second"), "clear")
	id := f.issue[0].ID
	if f.count("POST", pathSticky) != 1 || f.count("PATCH", fmt.Sprintf("/repos/acme/shop/issues/comments/%d", id)) != 1 ||
		len(f.issue) != 1 || !strings.Contains(f.issue[0].Body, "second") {
		t.Fatalf("issue comments %+v, requests %+v", f.issue, f.reqs)
	}
	if !strings.Contains(strings.Join(r.Done, "\n"), "updated the sticky comment") {
		t.Fatalf("report %+v", r)
	}
}

func TestStickyIgnoresMarkerFromOthers(t *testing.T) {
	f := newFakeAPI(t)
	f.issue = []ghComment{f.comment("mallory", CommentMarker+"\nplanted"), f.comment(DefaultAuthor, "no marker")}
	f.gh().Post(context.Background(), prEvent, testComment("ours"), "clear")
	if f.issue[0].Body != CommentMarker+"\nplanted" || f.count("POST", pathSticky) != 1 || len(f.issue) != 3 {
		t.Fatalf("issue comments %+v", f.issue)
	}
}

func TestQuietSkipsWhenNothingChanged(t *testing.T) {
	f := newFakeAPI(t)
	c := RenderComment(loadPlan(t, "quiet"), CommentOptions{Mode: CommentAuto})
	r := f.gh().Post(context.Background(), prEvent, c, "clear")
	if f.count("POST", pathSticky) != 0 || !strings.Contains(strings.Join(r.Skipped, "\n"), "nothing to say") {
		t.Fatalf("quiet posted: %+v, report %+v", f.reqs, r)
	}
	off := RenderComment(loadPlan(t, "breaking"), CommentOptions{Mode: CommentOff})
	r = f.gh().Post(context.Background(), prEvent, off, "blocked")
	if f.count("GET", pathSticky) != 1 || f.count("POST", pathChecks) != 2 || !strings.Contains(strings.Join(r.Skipped, "\n"), "mode off") {
		t.Fatalf("off: requests %+v, report %+v", f.reqs, r)
	}
}

func TestQuietShrinksExisting(t *testing.T) {
	f := newFakeAPI(t)
	f.gh().Post(context.Background(), prEvent, testComment("a long comment"), "clear")
	c := RenderComment(loadPlan(t, "quiet"), CommentOptions{Mode: CommentAuto, Commit: prEvent.HeadSHA})
	f.gh().Post(context.Background(), prEvent, c, "clear")
	if len(f.issue) != 1 || f.issue[0].Body != CommentMarker+"\n✓ No contract changed · 2 services checked · a1b2c3d\n" {
		t.Fatalf("issue comments %+v", f.issue)
	}
}

func inlineComment(line, end int, code, replace string) Comment {
	c := testComment("x")
	c.Inline = []Inline{{Path: "pacto.yaml", Line: line, EndLine: end, Code: code, Replace: replace, Body: "fix " + code + "\n"}}
	return c
}

func TestInlineOnlyOnDiffLines(t *testing.T) {
	f := newFakeAPI(t)
	f.files = []prFile{{Filename: "payments/pacto.yaml", Patch: paymentsPatch}, {Filename: "README.md"}}
	g := f.gh()
	g.Root = "payments"
	c := inlineComment(3, 5, "OwnerRequired", "  owner: payments")
	c.Inline = append(c.Inline, Inline{Path: "pacto.yaml", Line: 2, Code: "A", Body: "context line\n"})
	r := g.Post(context.Background(), prEvent, c, "blocked")
	reviews := f.bodies("POST", pathReview)
	if len(reviews) != 1 {
		t.Fatalf("reviews %v, report %+v", reviews, r)
	}
	var review struct {
		CommitID string          `json:"commit_id"`
		Event    string          `json:"event"`
		Comments []reviewComment `json:"comments"`
	}
	_ = json.Unmarshal([]byte(reviews[0]), &review)
	if review.CommitID != prEvent.HeadSHA || review.Event != "COMMENT" || len(review.Comments) != 2 {
		t.Fatalf("review %+v", review)
	}
	multi, single := review.Comments[0], review.Comments[1]
	if multi.Path != "payments/pacto.yaml" || multi.StartLine != 3 || multi.Line != 5 || multi.Side != "RIGHT" || multi.StartSide != "RIGHT" ||
		!strings.HasPrefix(multi.Body, inlineMarker) {
		t.Fatalf("multi-line comment %+v", multi)
	}
	if single.Line != 2 || single.StartLine != 0 || single.StartSide != "" {
		t.Fatalf("single-line comment %+v", single)
	}
}

func TestInlineOffDiffGoesToSticky(t *testing.T) {
	f := newFakeAPI(t)
	f.files = []prFile{{Filename: "pacto.yaml", Patch: paymentsPatch}}
	c := inlineComment(9, 9, "Off", "")
	c.Inline = append(c.Inline, Inline{Path: "pacto.yaml", Line: 5, EndLine: 7, Body: "past the hunk\n"}, Inline{Path: "other.yaml", Line: 3, Body: "another file\n"})
	f.gh().Post(context.Background(), prEvent, c, "clear")
	if f.count("POST", pathReview) != 0 {
		t.Fatalf("an off-diff item became a review: %+v", f.reqs)
	}
	b := f.issue[0].Body
	if !strings.Contains(b, "### Not on a changed line\n\nfix Off\n\npast the hunk\n\nanother file\n") {
		t.Fatalf("sticky %q", b)
	}
}

func TestOffDiffSectionFits(t *testing.T) {
	items := []Inline{{Body: strings.Repeat("a", 100)}, {Body: strings.Repeat("b", 100)}, {Body: "c"}}
	s := offDiffSection(items, 200)
	if len(s) > 200 || !strings.Contains(s, "aaa") || strings.Contains(s, "bbb") || !strings.Contains(s, "And 2 more in the check run annotations.") {
		t.Fatalf("section %q", s)
	}
}

func TestInlineNotDuplicatedAcrossPushes(t *testing.T) {
	f := newFakeAPI(t)
	f.files = []prFile{{Filename: "pacto.yaml", Patch: paymentsPatch}}
	f.gh().Post(context.Background(), prEvent, inlineComment(3, 3, "OwnerRequired", "  owner: x"), "blocked")
	f.gh().Post(context.Background(), prEvent, inlineComment(3, 3, "OwnerRequired", "  owner: x"), "blocked")
	if f.count("POST", pathReview) != 1 || len(f.review) != 1 {
		t.Fatalf("reviews posted %d, comments %+v", f.count("POST", pathReview), f.review)
	}
}

func TestStaleInlineDeleted(t *testing.T) {
	f := newFakeAPI(t)
	f.files = []prFile{{Filename: "pacto.yaml", Patch: paymentsPatch}}
	f.gh().Post(context.Background(), prEvent, inlineComment(3, 3, "OwnerRequired", "  owner: x"), "blocked")
	old := f.review[0].ID
	f.review = append(f.review, f.comment("mallory", inlineMarker+"0123456789abcdef -->\nplanted"), f.comment(DefaultAuthor, inlineMarker+"short"))
	r := f.gh().Post(context.Background(), prEvent, inlineComment(4, 4, "OwnerRequired", "  owner: y"), "blocked")
	if f.count("DELETE", fmt.Sprintf("/repos/acme/shop/pulls/comments/%d", old)) != 1 || len(f.review) != 3 {
		t.Fatalf("review comments %+v, report %+v", f.review, r)
	}
	f.fail["DELETE /repos/acme/shop/pulls/comments/"+strconv.FormatInt(f.review[2].ID, 10)] = []int{403}
	r = f.gh().Post(context.Background(), prEvent, testComment("x"), "clear")
	if !strings.Contains(strings.Join(r.Skipped, "\n"), "stale inline comment: DELETE") {
		t.Fatalf("report %+v", r)
	}
}

func TestCheckRunBatchesAnnotations(t *testing.T) {
	f := newFakeAPI(t)
	c := testComment("x")
	for i := range 120 {
		c.Annotations = append(c.Annotations, Annotation{Path: "pacto.yaml", Line: i + 1, Level: "warning", Title: "T", Message: "m"})
	}
	f.gh().Post(context.Background(), prEvent, c, "clear")
	posts, patches := f.bodies("POST", pathChecks), f.bodies("PATCH", pathChecks+"/99")
	if len(posts) != 1 || len(patches) != 2 {
		t.Fatalf("posts %d, patches %d", len(posts), len(patches))
	}
	var run struct {
		Name, HeadSHA, Status, Conclusion string
		Output                            checkRunOutput
	}
	_ = json.Unmarshal([]byte(strings.NewReplacer(`"head_sha"`, `"headsha"`).Replace(posts[0])), &run)
	if run.Name != "Pacto" || run.HeadSHA != prEvent.HeadSHA || run.Status != "completed" || len(run.Output.Annotations) != 50 ||
		run.Output.Title != "✕ Breaks 1 consumer" || run.Output.Annotations[0].End != 1 {
		t.Fatalf("check run %+v", run)
	}
	var last struct{ Output checkRunOutput }
	_ = json.Unmarshal([]byte(patches[1]), &last)
	if len(last.Output.Annotations) != 20 || last.Output.Annotations[19].Start != 120 {
		t.Fatalf("last batch %+v", last.Output.Annotations)
	}
}

func TestCheckRunConclusionFollowsGate(t *testing.T) {
	for gate, want := range map[string]string{"clear": "success", "blocked": "failure", "unverified": "neutral", "": "neutral"} {
		f := newFakeAPI(t)
		f.gh().Post(context.Background(), prEvent, Comment{Quiet: true}, gate)
		if b := f.bodies("POST", pathChecks); len(b) != 1 || !strings.Contains(b[0], `"conclusion":"`+want+`"`) || !strings.Contains(b[0], `"title":"Pacto"`) {
			t.Errorf("gate %q: %v", gate, b)
		}
	}
}

func TestCheckRunForbiddenFallsBackToWorkflowCommands(t *testing.T) {
	f := newFakeAPI(t)
	f.fail["POST "+pathChecks] = []int{403}
	c := testComment("x")
	c.Annotations = []Annotation{{Path: "pacto.yaml", Line: 3, EndLine: 4, Level: "failure", Title: "OwnerRequired", Message: "no owner"}}
	r := f.gh().Post(context.Background(), prEvent, c, "blocked")
	if len(r.Commands) != 1 || r.Commands[0] != "::error file=pacto.yaml,line=3,endLine=4,title=OwnerRequired::no owner" {
		t.Fatalf("commands %v", r.Commands)
	}
	if s := strings.Join(r.Skipped, "\n"); !strings.Contains(s, "check run: POST /repos/acme/shop/check-runs: 403") {
		t.Fatalf("report %+v", r)
	}
	f.fail["PATCH "+pathChecks+"/99"] = []int{422}
	c.Annotations = make([]Annotation, 51)
	if r := f.gh().Post(context.Background(), prEvent, c, "blocked"); len(r.Commands) != 51 {
		t.Fatalf("a failed batch kept %d commands", len(r.Commands))
	}
}

func TestForkPRPostsSummaryOnly(t *testing.T) {
	f := newFakeAPI(t)
	fork := Event{PR: 7, HeadSHA: prEvent.HeadSHA, HeadRepo: "someone/shop", BaseRepo: "acme/shop"}
	c := inlineComment(3, 3, "OwnerRequired", "x")
	c.Annotations = []Annotation{{Path: "pacto.yaml", Line: 3, Level: "notice", Message: "m"}}
	g := f.gh()
	g.Root = "svc"
	r := g.Post(context.Background(), fork, c, "blocked")
	if len(f.reqs) != 0 || len(r.Commands) != 1 || r.Commands[0] != "::notice file=svc/pacto.yaml,line=3,endLine=3,title=::m" || len(r.Skipped) != 2 {
		t.Fatalf("requests %+v, report %+v", f.reqs, r)
	}
}

func TestPostWithoutPullRequest(t *testing.T) {
	f := newFakeAPI(t)
	r := f.gh().Post(context.Background(), Event{HeadSHA: "abc", HeadRepo: "acme/shop", BaseRepo: "acme/shop"}, testComment("x"), "clear")
	if f.count("GET", pathSticky) != 0 || f.count("POST", pathChecks) != 1 || len(r.Done) != 1 {
		t.Fatalf("requests %+v, report %+v", f.reqs, r)
	}
}

func TestPaginationFollowsLink(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("page") {
		case "":
			w.Header().Set("Link", fmt.Sprintf(`<%s/items?page=2>; rel="next", <%s/items?page=3>; rel="last"`, srv.URL, srv.URL))
			writeJSON(w, []int{1, 2})
		case "2":
			w.Header().Set("Link", `<https://elsewhere.example/items?page=3>; rel="next"`)
			writeJSON(w, []int{3})
		default:
			t.Errorf("followed a link off the API: %s", r.URL)
		}
	}))
	defer srv.Close()
	g := GitHub{API: srv.URL, Token: testToken}
	got, err := list[int](context.Background(), g, "/items")
	if err != nil || fmt.Sprint(got) != "[1 2 3]" {
		t.Fatalf("got %v, err %v", got, err)
	}
	if g.next(`<`+srv.URL+`x>; rel="next"`) != "" {
		t.Fatal("a link sharing only the API prefix was followed")
	}
}

func TestRetryOnceOn5xx(t *testing.T) {
	f := newFakeAPI(t)
	var waits []time.Duration
	g := f.gh()
	g.sleep = func(d time.Duration) { waits = append(waits, d) }
	f.fail["GET "+pathSticky] = []int{502}
	f.fail["POST "+pathChecks] = []int{502, 502}
	r := g.Post(context.Background(), prEvent, testComment("x"), "clear")
	if f.count("GET", pathSticky) != 2 || len(f.issue) != 1 || f.count("POST", pathChecks) != 2 || len(waits) != 2 || waits[0] != time.Second {
		t.Fatalf("requests %+v, waits %v, report %+v", f.reqs, waits, r)
	}
	if !strings.Contains(strings.Join(r.Skipped, "\n"), "502") {
		t.Fatalf("report %+v", r)
	}
}

func TestRetryAfter(t *testing.T) {
	for _, tc := range []struct {
		status int
		header string
		wait   time.Duration
		retry  bool
	}{
		{500, "", time.Second, true},
		{429, "30", 30 * time.Second, true},
		{403, "61", 61 * time.Second, false},
		{200, "5", 5 * time.Second, false},
		{404, "", time.Second, false},
	} {
		resp := &http.Response{StatusCode: tc.status, Header: http.Header{}}
		if tc.header != "" {
			resp.Header.Set("Retry-After", tc.header)
		}
		if d, ok := retryAfter(resp); d != tc.wait || ok != tc.retry {
			t.Errorf("%d %q: %v %v", tc.status, tc.header, d, ok)
		}
	}
}

func TestPostNeverEchoesTitleOrBranch(t *testing.T) {
	f := newFakeAPI(t)
	g, ev, err := GitHubFromEnv(envOf(map[string]string{
		"GITHUB_API_URL": f.srv.URL + "/", "GITHUB_REPOSITORY": "acme/shop", "GITHUB_TOKEN": testToken,
		"GITHUB_EVENT_PATH": filepath.Join("testdata", "events", "hostile.json"),
	}), os.ReadFile)
	if err != nil || ev.PR != 9 || ev.Fork() {
		t.Fatalf("event %+v, err %v", ev, err)
	}
	g.HTTP, g.Author = f.srv.Client(), DefaultAuthor
	g.Post(context.Background(), ev, RenderComment(loadPlan(t, "hostile"), CommentOptions{Mode: CommentAlways, Commit: ev.HeadSHA}), "blocked")
	if len(f.reqs) == 0 || f.tokenBad {
		t.Fatalf("requests %+v", f.reqs)
	}
	for _, r := range f.reqs {
		if strings.Contains(r.Body+r.Path, "HOSTILE") {
			t.Fatalf("%s %s echoes the event: %s", r.Method, r.Path, r.Body)
		}
	}
}

func TestWorkflowCommandEscaping(t *testing.T) {
	got := workflowCommands([]Annotation{{Path: "a,b:c%.yaml", Line: 2, Level: "warning", Title: "t,1:2\nx", Message: "50% done\r\n::error::injected"}})
	want := "::warning file=a%2Cb%3Ac%25.yaml,line=2,endLine=2,title=t%2C1%3A2%0Ax::50%25 done%0D%0A::error::injected"
	if len(got) != 1 || got[0] != want || strings.ContainsAny(got[0], "\r\n") {
		t.Fatalf("got %q", got)
	}
}

func TestTokenNeverInOutput(t *testing.T) {
	f := newFakeAPI(t)
	for _, k := range []string{"GET " + pathSticky, "GET /repos/acme/shop/pulls/7/files", "POST " + pathChecks} {
		f.fail[k] = []int{401}
	}
	c := inlineComment(1, 1, "X", "")
	c.Annotations = []Annotation{{Path: "pacto.yaml", Line: 1, Level: "warning", Message: "m"}}
	r := f.gh().Post(context.Background(), prEvent, c, "clear")
	out := strings.Join(append(append(r.Done, r.Skipped...), r.Commands...), "\n")
	if strings.Contains(out, testToken) || !strings.Contains(out, "401 Resource not accessible by integration ***") {
		t.Fatalf("output %q", out)
	}
	if s := (GitHub{Token: testToken}).clean(errors.New("https://x:" + testToken + "@h/p?t=" + testToken + " and " + testToken)); strings.Contains(s, testToken) {
		t.Fatalf("clean %q", s)
	}
	if s := (GitHub{}).clean(errors.New("plain")); s != "plain" {
		t.Fatalf("clean without a token %q", s)
	}
}

func TestAPIErrorNeverFailsTheStep(t *testing.T) {
	f := newFakeAPI(t)
	f.files = []prFile{{Filename: "pacto.yaml", Patch: paymentsPatch}}
	for _, k := range []string{"POST " + pathSticky, "POST " + pathReview, "POST " + pathChecks} {
		f.fail[k] = []int{500, 500}
	}
	r := f.gh().Post(context.Background(), prEvent, inlineComment(3, 3, "X", "y"), "blocked")
	if len(r.Done) != 0 || len(r.Skipped) != 3 {
		t.Fatalf("report %+v", r)
	}
	f.fail["GET /repos/acme/shop/pulls/7/comments"] = []int{404}
	r = f.gh().Post(context.Background(), prEvent, inlineComment(3, 3, "X", "y"), "blocked")
	if s := strings.Join(r.Skipped, "\n"); !strings.Contains(s, "inline comments: GET /repos/acme/shop/pulls/7/comments: 404") {
		t.Fatalf("report %+v", r)
	}
	f.issue = []ghComment{f.comment(DefaultAuthor, CommentMarker+"\nold")}
	f.fail[fmt.Sprintf("PATCH /repos/acme/shop/issues/comments/%d", f.issue[0].ID)] = []int{409}
	f.fail["GET "+pathSticky] = nil
	r = f.gh().Post(context.Background(), prEvent, testComment("new"), "clear")
	if !strings.Contains(strings.Join(r.Skipped, "\n"), "sticky comment: PATCH") {
		t.Fatalf("report %+v", r)
	}
}

func TestTransportErrors(t *testing.T) {
	g := GitHub{API: "http://127.0.0.1:1", Token: testToken, Repo: "acme/shop", Author: DefaultAuthor}
	r := g.Post(context.Background(), prEvent, testComment("x"), "clear")
	if len(r.Done) != 0 || len(r.Skipped) != 3 {
		t.Fatalf("report %+v", r)
	}
	if err := (GitHub{API: "http://\x7f"}).do(context.Background(), http.MethodGet, "/x", nil, nil); err == nil {
		t.Fatal("a bad API URL sent a request")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "not json") }))
	defer srv.Close()
	var out []int
	if err := (GitHub{API: srv.URL}).do(context.Background(), http.MethodGet, "/x", nil, &out); err == nil || !strings.Contains(err.Error(), "GET /x") {
		t.Fatalf("err %v", err)
	}
}

func TestDiffLines(t *testing.T) {
	got := diffLines([]prFile{{Filename: "a", Patch: paymentsPatch + "\n@@ -20 +21,2 @@ ctx\n x\n+y"}})["a"]
	want := map[int]bool{1: true, 2: true, 3: true, 4: true, 5: true, 21: true, 22: true}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got %v", got)
	}
	if onDiff(want, 0, 0) || !onDiff(want, 3, 5) || onDiff(want, 5, 21) {
		t.Fatal("onDiff")
	}
}

func envOf(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestGitHubFromEnvMissingToken(t *testing.T) {
	if _, _, err := GitHubFromEnv(envOf(map[string]string{"GITHUB_REPOSITORY": "acme/shop"}), os.ReadFile); err == nil || !strings.Contains(err.Error(), "GH_TOKEN nor GITHUB_TOKEN") {
		t.Fatalf("err %v", err)
	}
	if _, _, err := GitHubFromEnv(envOf(map[string]string{"GITHUB_TOKEN": "t"}), os.ReadFile); err == nil || !strings.Contains(err.Error(), "GITHUB_REPOSITORY") {
		t.Fatalf("err %v", err)
	}
	g, ev, err := GitHubFromEnv(envOf(map[string]string{"GH_TOKEN": "a", "GITHUB_TOKEN": "b", "GITHUB_REPOSITORY": "acme/shop", "GITHUB_SHA": "abc"}), os.ReadFile)
	if err != nil || g.Token != "a" || g.API != "https://api.github.com" || ev != (Event{HeadSHA: "abc", HeadRepo: "acme/shop", BaseRepo: "acme/shop"}) {
		t.Fatalf("g %+v, ev %+v, err %v", g, ev, err)
	}
}

func TestGitHubFromEnvReadsTheEvent(t *testing.T) {
	g, ev, err := GitHubFromEnv(envOf(map[string]string{"GITHUB_TOKEN": "b", "GITHUB_REPOSITORY": "acme/shop", "GITHUB_EVENT_PATH": filepath.Join("testdata", "events", "fork.json")}), os.ReadFile)
	if err != nil || g.Token != "b" || ev.PR != 8 || !ev.Fork() || ev.HeadSHA != "b1b2c3d4e5f60718293a4b5c6d7e8f9012345678" {
		t.Fatalf("fork: ev %+v, err %v", ev, err)
	}
	env := map[string]string{"GITHUB_TOKEN": "b", "GITHUB_REPOSITORY": "acme/shop", "GITHUB_EVENT_PATH": filepath.Join("testdata", "events", "none.json")}
	if _, _, err := GitHubFromEnv(envOf(env), os.ReadFile); err == nil || !strings.Contains(err.Error(), "reading the event") {
		t.Fatalf("missing event: %v", err)
	}
	env["GITHUB_EVENT_PATH"] = filepath.Join("testdata", "comment", "green.md")
	if _, _, err := GitHubFromEnv(envOf(env), os.ReadFile); err == nil || !strings.Contains(err.Error(), "reading the event") {
		t.Fatalf("bad event: %v", err)
	}
}

func TestRetryAfterZeroUsesTheClock(t *testing.T) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n++; n == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		writeJSON(w, []int{1})
	}))
	defer srv.Close()
	var out []int
	if err := (GitHub{API: srv.URL}).do(context.Background(), http.MethodGet, "/x", nil, &out); err != nil || n != 2 || len(out) != 1 {
		t.Fatalf("err %v, requests %d, out %v", err, n, out)
	}
}
