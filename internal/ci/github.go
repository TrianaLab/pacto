package ci

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/pkg/words"
)

// DefaultAuthor is the login a GITHUB_TOKEN posts as: the only author whose
// sticky and inline comments the poster edits or deletes.
const DefaultAuthor = "github-actions[bot]"

// inlineMarker starts every inline review comment the poster writes; the
// key after it names the suggestion, so a later push neither posts it again
// nor keeps it when it is gone.
const inlineMarker = "<!-- pacto-inline:"

// The bounds of the poster: pages per listing, annotations per check-run
// request and the longest Retry-After it waits.
const (
	maxPages         = 50
	annotationsBatch = 50
	maxRetryAfter    = 60 * time.Second
)

// GitHub posts a comment to one repository through the REST API at API with
// Token. Author is the login whose comments it owns, Root the folder pacto ci
// ran over relative to the repository root, so a plan's paths become the
// pull request's.
type GitHub struct {
	API, Token, Repo, Author, Root string
	HTTP                           *http.Client
	// sleep waits before the one retry; nil is time.Sleep.
	sleep func(time.Duration)
}

// Event is what the poster reads from the event file: the pull request
// number (0 when the run is not for a pull request), its head commit and
// the repositories of its head and base. It never reads the title, the body
// or the branch.
type Event struct {
	PR                          int
	HeadSHA, HeadRepo, BaseRepo string
}

// Fork reports whether the pull request comes from another repository, whose
// token cannot write to this one.
func (e Event) Fork() bool { return e.HeadRepo != e.BaseRepo }

// Report is what Post did and skipped, and the workflow commands to print
// when the check run could not carry the annotations.
type Report struct {
	Done, Skipped, Commands []string
}

// GitHubFromEnv reads the poster and the event from a GitHub Actions
// environment: GITHUB_API_URL, GITHUB_REPOSITORY, GH_TOKEN else GITHUB_TOKEN,
// GITHUB_SHA and the event at GITHUB_EVENT_PATH.
func GitHubFromEnv(getenv func(string) string, readFile func(string) ([]byte, error)) (GitHub, Event, error) {
	g := GitHub{
		API:   strings.TrimSuffix(cmp.Or(getenv("GITHUB_API_URL"), "https://api.github.com"), "/"),
		Token: cmp.Or(getenv("GH_TOKEN"), getenv("GITHUB_TOKEN")),
		Repo:  getenv("GITHUB_REPOSITORY"),
	}
	ev := Event{HeadSHA: getenv("GITHUB_SHA"), HeadRepo: g.Repo, BaseRepo: g.Repo}
	switch {
	case g.Token == "":
		return g, ev, errors.New("neither GH_TOKEN nor GITHUB_TOKEN is set")
	case g.Repo == "":
		return g, ev, errors.New("GITHUB_REPOSITORY is not set")
	}
	file := getenv("GITHUB_EVENT_PATH")
	if file == "" {
		return g, ev, nil
	}
	data, err := readFile(file)
	if err != nil {
		return g, ev, fmt.Errorf("reading the event: %w", err)
	}
	var raw struct {
		PullRequest *struct {
			Number int `json:"number"`
			Head   struct {
				SHA  string `json:"sha"`
				Repo struct {
					FullName string `json:"full_name"`
				} `json:"repo"`
			} `json:"head"`
			Base struct {
				Repo struct {
					FullName string `json:"full_name"`
				} `json:"repo"`
			} `json:"base"`
		} `json:"pull_request"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return g, ev, fmt.Errorf("reading the event: %w", err)
	}
	if pr := raw.PullRequest; pr != nil {
		ev = Event{PR: pr.Number, HeadSHA: pr.Head.SHA, HeadRepo: pr.Head.Repo.FullName, BaseRepo: pr.Base.Repo.FullName}
	}
	return g, ev, nil
}

// Post shows c on the run's pull request: when it is not a fork, the sticky
// comment (created once, then updated in place, shrunk or left alone when
// quiet) and the inline suggestions on lines the pull request changed, the
// rest appended to the sticky; then the Pacto check run with conclusion from
// gate, else workflow commands. No API answer fails it: the report says what
// was skipped and why.
func (g GitHub) Post(ctx context.Context, ev Event, c Comment, gate string) Report {
	var r Report
	c.Inline, c.Annotations = slices.Clone(c.Inline), slices.Clone(c.Annotations)
	for i := range c.Inline {
		c.Inline[i].Path = path.Join(g.Root, c.Inline[i].Path)
	}
	for i := range c.Annotations {
		c.Annotations[i].Path = path.Join(g.Root, c.Annotations[i].Path)
	}
	switch {
	case ev.PR == 0 || ev.Fork():
		r.Skipped = append(r.Skipped, "comment: the run is not for a pull request from this repository")
	case c.Quiet && c.Body == "":
		r.Skipped = append(r.Skipped, "comment: mode off")
	default:
		offDiff := g.inline(ctx, ev, c.Inline, &r)
		g.sticky(ctx, ev, c, offDiff, &r)
	}
	if ev.Fork() {
		r.Skipped = append(r.Skipped, "check run: a fork's token cannot write checks; annotations written as workflow commands")
		r.Commands = workflowCommands(c.Annotations)
		return r
	}
	g.checkRun(ctx, ev, c, gate, &r)
	return r
}

// ghComment is an issue or review comment as the API lists it.
type ghComment struct {
	ID   int64  `json:"id"`
	Body string `json:"body"`
	User struct {
		Login string `json:"login"`
	} `json:"user"`
}

// sticky creates, updates or leaves the comment that starts with
// CommentMarker and that Author wrote; a quiet comment only updates one.
func (g GitHub) sticky(ctx context.Context, ev Event, c Comment, offDiff []Inline, r *Report) {
	body := c.Body + offDiffSection(offDiff, MaxCommentBody-len(c.Body))
	all, err := list[ghComment](ctx, g, fmt.Sprintf("/repos/%s/issues/%d/comments", g.Repo, ev.PR))
	if err != nil {
		r.Skipped = append(r.Skipped, "sticky comment: "+g.clean(err))
		return
	}
	for _, x := range all {
		if x.User.Login != g.Author || !strings.HasPrefix(x.Body, CommentMarker) {
			continue
		}
		if x.Body == body {
			r.Done = append(r.Done, "sticky comment unchanged")
			return
		}
		g.report(r, "updated the sticky comment", "sticky comment", g.do(ctx, http.MethodPatch, fmt.Sprintf("/repos/%s/issues/comments/%d", g.Repo, x.ID), map[string]string{"body": body}, nil))
		return
	}
	if c.Quiet {
		r.Skipped = append(r.Skipped, "sticky comment: nothing to say")
		return
	}
	g.report(r, "posted the sticky comment", "sticky comment", g.do(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/issues/%d/comments", g.Repo, ev.PR), map[string]string{"body": body}, nil))
}

// offDiffSection lists the inline comments that fall on no changed line,
// within room characters; those that do not fit are counted.
func offDiffSection(items []Inline, room int) string {
	if len(items) == 0 {
		return ""
	}
	s := "\n### Not on a changed line\n"
	for i, x := range items {
		more := fmt.Sprintf("\nAnd %d more in the check run annotations.\n", len(items)-i)
		if len(s)+len(x.Body)+1+len(more) > room {
			return s + more
		}
		s += "\n" + x.Body
	}
	return s
}

// prFile is one file of the pull request and its patch.
type prFile struct {
	Filename string `json:"filename"`
	Patch    string `json:"patch"`
}

// reviewComment is one inline comment of a review the poster creates.
type reviewComment struct {
	Path      string `json:"path"`
	Body      string `json:"body"`
	Line      int    `json:"line"`
	Side      string `json:"side"`
	StartLine int    `json:"start_line,omitempty"`
	StartSide string `json:"start_side,omitempty"`
}

// inline posts, as one review, each item on lines the pull request changed
// that Author has not posted yet, deletes Author's inline comments no item
// produces any more, and returns the items on no changed line.
func (g GitHub) inline(ctx context.Context, ev Event, items []Inline, r *Report) []Inline {
	files, err := list[prFile](ctx, g, fmt.Sprintf("/repos/%s/pulls/%d/files", g.Repo, ev.PR))
	if err == nil {
		var existing []ghComment
		existing, err = list[ghComment](ctx, g, fmt.Sprintf("/repos/%s/pulls/%d/comments", g.Repo, ev.PR))
		if err == nil {
			return g.syncInline(ctx, ev, items, diffLines(files), existing, r)
		}
	}
	r.Skipped = append(r.Skipped, "inline comments: "+g.clean(err))
	return items
}

// syncInline is inline once the diff and the existing comments are read.
func (g GitHub) syncInline(ctx context.Context, ev Event, items []Inline, diff map[string]map[int]bool, existing []ghComment, r *Report) []Inline {
	ours := map[string]int64{}
	for _, x := range existing {
		if x.User.Login == g.Author && strings.HasPrefix(x.Body, inlineMarker) && len(x.Body) >= len(inlineMarker)+16 {
			ours[x.Body[len(inlineMarker):len(inlineMarker)+16]] = x.ID
		}
	}
	var offDiff []Inline
	var post []reviewComment
	keep := map[string]bool{}
	for _, x := range items {
		end := max(x.Line, x.EndLine)
		if !onDiff(diff[x.Path], x.Line, end) {
			offDiff = append(offDiff, x)
			continue
		}
		k := inlineKey(x)
		keep[k] = true
		if ours[k] != 0 {
			continue
		}
		rc := reviewComment{Path: x.Path, Body: inlineMarker + k + " -->\n" + x.Body, Line: end, Side: "RIGHT"}
		if end > x.Line {
			rc.StartLine, rc.StartSide = x.Line, "RIGHT"
		}
		post = append(post, rc)
	}
	if len(post) > 0 {
		review := map[string]any{"commit_id": ev.HeadSHA, "event": "COMMENT", "comments": post}
		g.report(r, fmt.Sprintf("posted %s", words.Count(len(post), "inline comment", "inline comments")), "inline comments",
			g.do(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/pulls/%d/reviews", g.Repo, ev.PR), review, nil))
	}
	for k, id := range ours {
		if !keep[k] {
			g.report(r, "deleted a stale inline comment", "stale inline comment",
				g.do(ctx, http.MethodDelete, fmt.Sprintf("/repos/%s/pulls/comments/%d", g.Repo, id), nil, nil))
		}
	}
	return offDiff
}

// inlineKey names an inline comment by its file, line, code and replacement.
func inlineKey(x Inline) string {
	h := sha256.Sum256([]byte(x.Path + "\x00" + strconv.Itoa(x.Line) + "\x00" + x.Code + "\x00" + x.Replace))
	return hex.EncodeToString(h[:])[:16]
}

// onDiff reports whether every line from first to last is on the right side
// of the diff; lines in a row are in one hunk, as a multi-line comment needs.
func onDiff(lines map[int]bool, first, last int) bool {
	for n := first; n <= last; n++ {
		if !lines[n] {
			return false
		}
	}
	return first > 0
}

// hunkHeader is a unified diff hunk header; its group is the first line on
// the right side.
var hunkHeader = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

// diffLines are the right-side lines (added or context) of each file's patch.
func diffLines(files []prFile) map[string]map[int]bool {
	out := map[string]map[int]bool{}
	for _, f := range files {
		lines := map[int]bool{}
		n := 0
		for _, l := range strings.Split(f.Patch, "\n") {
			if m := hunkHeader.FindStringSubmatch(l); m != nil {
				n, _ = strconv.Atoi(m[1])
				continue
			}
			if n == 0 || l == "" || l[0] == '-' || l[0] == '\\' {
				continue
			}
			lines[n] = true
			n++
		}
		out[f.Filename] = lines
	}
	return out
}

// checkRunOutput is the output of a check run: its annotations go in
// batches of annotationsBatch.
type checkRunOutput struct {
	Title       string         `json:"title"`
	Summary     string         `json:"summary"`
	Annotations []ghAnnotation `json:"annotations,omitempty"`
}

// ghAnnotation is one check-run annotation as the API takes it.
type ghAnnotation struct {
	Path    string `json:"path"`
	Start   int    `json:"start_line"`
	End     int    `json:"end_line"`
	Level   string `json:"annotation_level"`
	Title   string `json:"title,omitempty"`
	Message string `json:"message"`
}

// checkRun creates the completed check run Pacto on the head commit, then
// adds the annotations past the first batch; when it cannot, the annotations
// become workflow commands.
func (g GitHub) checkRun(ctx context.Context, ev Event, c Comment, gate string, r *Report) {
	anns := make([]ghAnnotation, len(c.Annotations))
	for i, a := range c.Annotations {
		anns[i] = ghAnnotation{Path: a.Path, Start: a.Line, End: max(a.Line, a.EndLine), Level: a.Level, Title: a.Title, Message: a.Message}
	}
	out := checkRunOutput{Title: checkTitle(c.Summary), Summary: c.Summary}
	batch := func(i int) []ghAnnotation { return anns[i:min(len(anns), i+annotationsBatch)] }
	out.Annotations = batch(0)
	var created struct {
		ID int64 `json:"id"`
	}
	run := map[string]any{"name": "Pacto", "head_sha": ev.HeadSHA, "status": "completed", "conclusion": conclusion(gate), "output": out}
	err := g.do(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/check-runs", g.Repo), run, &created)
	for i := annotationsBatch; err == nil && i < len(anns); i += annotationsBatch {
		out.Annotations = batch(i)
		err = g.do(ctx, http.MethodPatch, fmt.Sprintf("/repos/%s/check-runs/%d", g.Repo, created.ID), map[string]any{"output": out}, nil)
	}
	if err != nil {
		r.Skipped = append(r.Skipped, "check run: "+g.clean(err)+"; annotations written as workflow commands")
		r.Commands = workflowCommands(c.Annotations)
		return
	}
	r.Done = append(r.Done, "created the Pacto check run")
}

// conclusion is the check-run conclusion of a gate: unknown is never
// success.
func conclusion(gate string) string {
	switch gate {
	case "clear":
		return "success"
	case "blocked":
		return "failure"
	}
	return "neutral"
}

// checkTitle is the summary's verdict heading, "Pacto" when it has none.
func checkTitle(summary string) string {
	for l := range strings.Lines(summary) {
		if t, ok := strings.CutPrefix(l, "## "); ok {
			return truncate(strings.TrimSpace(t), 255)
		}
	}
	return "Pacto"
}

// workflowCommands are the annotations as workflow commands, escaped so no
// text can end a property or start another command.
func workflowCommands(anns []Annotation) []string {
	data := strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")
	prop := strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C")
	level := map[string]string{"failure": "error", "warning": "warning"}
	out := make([]string, len(anns))
	for i, a := range anns {
		out[i] = fmt.Sprintf("::%s file=%s,line=%d,endLine=%d,title=%s::%s", cmp.Or(level[a.Level], "notice"),
			prop.Replace(a.Path), a.Line, max(a.Line, a.EndLine), prop.Replace(a.Title), data.Replace(a.Message))
	}
	return out
}

// report records what err says about one request.
func (g GitHub) report(r *Report, done, what string, err error) {
	if err != nil {
		r.Skipped = append(r.Skipped, what+": "+g.clean(err))
		return
	}
	r.Done = append(r.Done, done)
}

// clean is err's text with every URL redacted and the token removed.
func (g GitHub) clean(err error) string {
	s := Redact(err.Error())
	if g.Token != "" {
		s = strings.ReplaceAll(s, g.Token, "***")
	}
	return s
}

// apiError is an answer outside 2xx.
type apiError struct {
	Method, Path, Message string
	Status                int
}

func (e *apiError) Error() string {
	return strings.TrimSpace(fmt.Sprintf("%s %s: %d %s", e.Method, e.Path, e.Status, e.Message))
}

// list reads every page of a listing, following the Link header within the
// API.
func list[T any](ctx context.Context, g GitHub, u string) ([]T, error) {
	var all []T
	u += "?per_page=100"
	for i := 0; u != "" && i < maxPages; i++ { // ponytail: maxPages bounds a runaway Link chain at 5 000 items
		var page []T
		h := http.Header{}
		if err := g.call(ctx, http.MethodGet, u, nil, &page, h); err != nil {
			return nil, err
		}
		all = append(all, page...)
		u = g.next(h.Get("Link"))
	}
	return all, nil
}

// nextLink is the rel="next" target of a Link header.
var nextLink = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// next is the next page of a Link header, "" when there is none or it leaves
// the API, so the token never goes elsewhere.
func (g GitHub) next(link string) string {
	m := nextLink.FindStringSubmatch(link)
	if m == nil || !strings.HasPrefix(m[1], g.API+"/") {
		return ""
	}
	return m[1]
}

// do sends one request with in as its JSON body and decodes the answer into
// out.
func (g GitHub) do(ctx context.Context, method, u string, in, out any) error {
	return g.call(ctx, method, u, in, out, nil)
}

// call is do that also copies the answer's headers into h when h is set. A
// 5xx, or an answer with a Retry-After of at most a minute, is retried once.
func (g GitHub) call(ctx context.Context, method, u string, in, out any, h http.Header) error {
	if strings.HasPrefix(u, "/") {
		u = g.API + u
	}
	var body []byte
	if in != nil {
		body, _ = json.Marshal(in) // ponytail: maps, strings and plain structs always marshal
	}
	for attempt := 0; ; attempt++ {
		resp, err := g.send(ctx, method, u, body)
		if err != nil {
			return err
		}
		wait, retry := retryAfter(resp)
		if retry && attempt == 0 {
			_ = resp.Body.Close()
			sleep := g.sleep
			if sleep == nil {
				sleep = time.Sleep
			}
			sleep(wait)
			continue
		}
		return g.read(resp, method, out, h)
	}
}

// send is one request.
func (g GitHub) send(ctx context.Context, method, u string, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+g.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("Content-Type", "application/json")
	client := g.HTTP
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	return client.Do(req)
}

// retryAfter is how long to wait before the one retry and whether to: a 5xx
// waits a second or its Retry-After, any answer waits its Retry-After when
// that is at most maxRetryAfter.
func retryAfter(resp *http.Response) (time.Duration, bool) {
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
		d := time.Duration(s) * time.Second
		return d, d <= maxRetryAfter && resp.StatusCode >= 300
	}
	return time.Second, resp.StatusCode >= 500
}

// read decodes a 2xx answer into out, or returns the answer as an apiError.
func (g GitHub) read(resp *http.Response, method string, out any, h http.Header) error {
	defer func() { _ = resp.Body.Close() }()
	if h != nil {
		maps.Copy(h, resp.Header)
	}
	if resp.StatusCode >= 300 {
		var msg struct {
			Message string `json:"message"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&msg)
		return &apiError{Method: method, Path: resp.Request.URL.Path, Status: resp.StatusCode, Message: msg.Message}
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("%s %s: %w", method, resp.Request.URL.Path, err)
	}
	return nil
}
