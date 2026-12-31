package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"k8s.io/client-go/util/jsonpath"

	"github.com/trianalab/pacto/v5/pkg/words"
)

// source reads what a check names and returns it as a Result: a process's
// output, a Kubernetes object as JSON, a registry's tags or digest, a file's
// existence, the names of matching Operations or an HTTP answer.
func (r *Runner) source(ctx context.Context, s *scope, c Check) (Result, error) {
	switch {
	case len(c.Run) > 0, len(c.Pacto) > 0:
		argv := c.Run
		if len(c.Pacto) > 0 {
			argv = c.Pacto
		}
		cmd, err := r.command(ctx, s, argv, len(c.Pacto) > 0, c.As, c.Cluster, c.Dir, c.Env)
		if err != nil {
			return Result{}, err
		}
		if cmd.Stdin, err = s.Expand(c.Stdin); err != nil {
			return Result{}, err
		}
		cctx, cancel := context.WithTimeout(ctx, time.Duration(orDefault(c.Timeout, Duration(defaultTimeout))))
		defer cancel()
		return r.cmd.Run(cctx, cmd), nil
	case c.Step != nil:
		return r.stepResult(ctx, s, c)
	case c.Get != nil:
		return r.get(ctx, s, c)
	case c.Tags != "":
		return r.tags(ctx, s, c.Tags)
	case c.Digest != "":
		return r.digest(ctx, s, c.Digest)
	case c.File != "":
		path, err := s.Expand(c.File)
		if err != nil {
			return Result{}, err
		}
		if _, err := os.Stat(path); err != nil {
			return Result{Exit: 1, Stderr: err.Error()}, nil
		}
		return Result{Stdout: path}, nil
	case c.Operations != nil:
		names, err := r.operations(ctx, s, c.Operations)
		return Result{Stdout: strings.Join(names, "\n")}, err
	}
	return r.httpCall(ctx, s, c.HTTP)
}

func (r *Runner) get(ctx context.Context, s *scope, c Check) (Result, error) {
	g := c.Get
	args := []string{"kubectl", "get", g.Kind}
	if g.Name != "" {
		args = append(args, g.Name)
	}
	switch {
	case g.AllNamespaces:
		args = append(args, "-A")
	case g.Namespace != "":
		args = append(args, "-n", g.Namespace)
	}
	if g.Selector != "" {
		args = append(args, "-l", g.Selector)
	}
	cmd, err := r.command(ctx, s, append(args, "-o", "json"), false, c.As, c.Cluster, "", nil)
	if err != nil {
		return Result{}, err
	}
	return r.cmd.Run(ctx, cmd), nil
}

// holds runs a check once.
func (r *Runner) holds(ctx context.Context, s *scope, c Check) error {
	switch {
	case len(c.All) > 0:
		for _, sub := range c.All {
			if err := r.holds(ctx, s, sub); err != nil {
				return err
			}
		}
		return nil
	case len(c.Any) > 0:
		return r.anyHolds(ctx, s, c.Any)
	case c.Not != nil:
		err := r.holds(ctx, s, *c.Not)
		if err == nil {
			return fail("%s", "it held", describe(s, c))
		}
		if isClaim(err) {
			return nil
		}
		return err
	}
	res, err := r.source(ctx, s, c)
	if err != nil {
		return err
	}
	err = expectIn(s, c.Expect, res)
	var cl *claim
	if c.Because != "" && errors.As(err, &cl) {
		return &claim{what: s.because(c.Because) + " (" + cl.what + ")", got: cl.got}
	}
	if err != nil {
		return err
	}
	return r.save(s, c.Save, res)
}

// anyHolds holds when one alternative does; one whose process never
// started (a missing binary) is a failed alternative.
func (r *Runner) anyHolds(ctx context.Context, s *scope, list []Check) error {
	var why []string
	for _, sub := range list {
		err := r.holds(ctx, s, sub)
		if err == nil {
			return nil
		}
		if !isClaim(err) && !errors.As(err, new(*startError)) {
			return err
		}
		why = append(why, err.Error())
	}
	return fail("any of %s holds", strings.Join(why, "; "), words.Count(len(list), "check", "checks"))
}

func isClaim(err error) bool {
	var c *claim
	return errors.As(err, &c)
}

// describe names a check for a not: its because, or what it read.
func describe(s *scope, c Check) string {
	if c.Because != "" {
		return "not: " + s.because(c.Because)
	}
	b, _ := json.Marshal(c)
	return "not: " + string(b)
}

// wait polls a check until it holds within its timeout or budget.
func (r *Runner) wait(ctx context.Context, s *scope, w *Wait) error {
	timeout, interval, err := spans(s, "timeout", w.Timeout, w.Interval)
	if err != nil {
		return err
	}
	var budget *TimingEntry
	if w.Budget != nil {
		b, err := r.budget(s, w.Budget)
		if err != nil {
			return err
		}
		budget, timeout = b, time.Duration(b.Budget)*time.Second
	}
	start := r.now()
	for {
		err := r.holds(ctx, s, w.Check)
		if err == nil {
			break
		}
		if !isClaim(err) {
			return err
		}
		if r.now().Sub(start) >= timeout {
			var c *claim
			errors.As(err, &c)
			if budget != nil {
				return &claim{what: fmt.Sprintf("%s reads Ready in %s within its %gs budget (%s)", budget.Offering, budget.Environment, budget.Budget, c.what), got: c.got}
			}
			return &claim{what: fmt.Sprintf("within %s, %s", timeout, c.what), got: c.got}
		}
		if err := r.sleep(ctx, interval); err != nil {
			return err
		}
	}
	if budget != nil {
		budget.Seconds = r.now().Sub(start).Seconds()
		r.report.Timings = append(r.report.Timings, *budget)
		r.printf("  PASS: time-to-Ready %s in %s: %.0fs (budget %gs)\n", budget.Offering, budget.Environment, budget.Seconds, budget.Budget)
		if path, ok := s.lookupOK("SC_TIMINGS"); ok && path != "" {
			f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
			if err == nil {
				_, _ = fmt.Fprintf(f, "%s\t%s\t%.0f\t%g\n", budget.Offering, budget.Environment, budget.Seconds, budget.Budget)
				_ = f.Close()
			}
		}
	}
	return nil
}

// always fails on the first round a check does not hold.
func (r *Runner) always(ctx context.Context, s *scope, w *Wait) error {
	span, interval, err := spans(s, "for", w.For, w.Interval)
	if err != nil {
		return err
	}
	start := r.now()
	for r.now().Sub(start) < span {
		if err := r.holds(ctx, s, w.Check); err != nil {
			if c := (*claim)(nil); errors.As(err, &c) {
				return &claim{what: fmt.Sprintf("for %s, %s", span, c.what), got: fmt.Sprintf("broke after %s: %s", r.now().Sub(start).Round(time.Second), c.got)}
			}
			return err
		}
		if err := r.sleep(ctx, interval); err != nil {
			return err
		}
	}
	return nil
}

// spans expands and parses a wait's timeout (or an always's for) and its
// interval (default 3s): a ${param} is only known when the wait runs.
func spans(s *scope, field, span, interval string) (time.Duration, time.Duration, error) {
	f, err := s.expandAll([]string{span, interval})
	if err != nil {
		return 0, 0, err
	}
	d, err := parseSpan(field, f[0])
	if err != nil {
		return 0, 0, err
	}
	i, err := parseSpan("interval", f[1])
	if i == 0 {
		i = 3 * time.Second
	}
	return d, i, err
}

// budget reads one row of the budgets file.
func (r *Runner) budget(s *scope, b *Budget) (*TimingEntry, error) {
	f, err := s.expandAll([]string{b.Offering, b.Environment, "${BUDGETS}"})
	if err != nil {
		return nil, err
	}
	path := f[2]
	if !filepath.IsAbs(path) {
		path = filepath.Join(r.kindDir, path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		cols := strings.Split(sc.Text(), "\t")
		if len(cols) == 3 && cols[0] == f[0] && cols[1] == f[1] {
			secs, err := strconv.ParseFloat(cols[2], 64)
			if err != nil {
				return nil, fmt.Errorf("budget of %s in %s: %w", f[0], f[1], err)
			}
			return &TimingEntry{Offering: f[0], Environment: f[1], Budget: secs}, nil
		}
	}
	return nil, fmt.Errorf("no time-to-Ready budget for %s in %s in %s", f[0], f[1], path)
}

// expectIn expands an expectation in s (vars, saved values, macro
// parameters), then checks res against it.
func expectIn(s *scope, e *Expect, res Result) error {
	e, err := s.expandExpect(e)
	if err != nil {
		return err
	}
	return expect(e, res)
}

// expect checks a result; a nil expectation is exit success.
func expect(e *Expect, res Result) error {
	if e == nil {
		e = &Expect{}
	}
	if res.Err != nil && res.Exit == -1 {
		if errors.Is(res.Err, context.Canceled) || errors.Is(res.Err, context.DeadlineExceeded) {
			return res.Err
		}
		return &startError{res.Err}
	}
	if err := expectExit(e.Exit, res); err != nil {
		return err
	}
	if err := expectText(e, res.combined()); err != nil {
		return err
	}
	out := strings.TrimSpace(res.Stdout)
	if e.Equals != nil && out != *e.Equals {
		return fail("the output is %q", out, *e.Equals)
	}
	if e.Lines != nil && len(fieldsBy(out, "\n")) != *e.Lines {
		return fail("the output has %s", out, words.Count(*e.Lines, "line", "lines"))
	}
	for _, j := range e.JSON {
		if err := expectJSON(j, res.Stdout); err != nil {
			return err
		}
	}
	return nil
}

// startError is a process that never started (a missing binary): an
// error, but inside an any one failed alternative.
type startError struct{ err error }

func (e *startError) Error() string { return e.err.Error() }
func (e *startError) Unwrap() error { return e.err }

func expectExit(exit string, res Result) error {
	code, err := strconv.Atoi(exit)
	switch {
	case err == nil && res.Exit != code:
		return fail("exit %d", fmt.Sprintf("exit %d: %s", res.Exit, res.combined()), code)
	case (exit == "" || exit == "success") && !res.ok():
		return fail("exit 0", fmt.Sprintf("exit %d: %s", res.Exit, res.combined()))
	case exit == "failure" && res.ok():
		return fail("a non-zero exit", "exit 0: "+res.combined())
	case err != nil && !validExit(exit):
		// A macro parameter named it: validate could not.
		return fmt.Errorf("exit %q is success, failure, any or an exit code", exit)
	}
	return nil
}

func validExit(exit string) bool {
	_, err := strconv.Atoi(exit)
	return err == nil || contains([]string{"", "success", "failure", "any"}, exit)
}

func expectText(e *Expect, all string) error {
	for _, want := range e.Contains {
		if !strings.Contains(all, want) {
			return fail("the output contains %q", all, want)
		}
	}
	for _, bad := range e.NotContains {
		if strings.Contains(all, bad) {
			return fail("the output does not contain %q", all, bad)
		}
	}
	for _, re := range e.Matches {
		if !regexp.MustCompile(re).MatchString(all) {
			return fail("the output matches %s", all, re)
		}
	}
	return nil
}

func fieldsBy(s, sep string) []string {
	var out []string
	for _, f := range strings.Split(s, sep) {
		if strings.TrimSpace(f) != "" {
			out = append(out, f)
		}
	}
	return out
}

// refusedPlanRead refuses a read of needsPerson on a refused plan: every
// surface renders a refused plan as its refusal alone (app.ShownPlan,
// unified audit R13-33), so a check that wants a code there can never hold
// and reads .refusal.code or .refusals[].code instead. read is the jq
// filter or JSONPath, out the JSON it reads.
// It also refuses a read of .refusals where the plan serves its one
// .refusal: such a filter reads nothing and can never hold.
func refusedPlanRead(read, out string) error {
	var doc struct {
		Refusal  json.RawMessage   `json:"refusal"`
		Refusals []json.RawMessage `json:"refusals"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(out)), &doc) != nil {
		return nil
	}
	one := len(doc.Refusal) > 0 && string(doc.Refusal) != "null"
	if one && len(doc.Refusals) == 0 && refusalsRead.MatchString(read) {
		return fail("%s reads .refusals, but a refused plan serves its one refusal as .refusal (app.ShownPlan, R13-33): read .refusal.code and .refusal.message", out, read)
	}
	if !strings.Contains(read, "needsPerson") || !one && len(doc.Refusals) == 0 {
		return nil
	}
	return fail("%s reads no needsPerson of a refused plan: a refused plan shows only its refusal (app.ShownPlan, R13-33), so read .refusal.code or .refusals[].code", out, read)
}

// refusalsRead is a filter or JSONPath that reads the refusals list.
var refusalsRead = regexp.MustCompile(`\.refusals\b`)

func expectJSON(j JSONExpect, stdout string) error {
	if err := refusedPlanRead(j.Path, stdout); err != nil {
		return err
	}
	got, err := jsonPathOf(stdout, j.Path)
	if err == nil && j.Inner != "" {
		got, err = jsonPathOf(got, j.Inner)
	}
	if err != nil {
		return err
	}
	items := strings.Fields(got)
	if j.Lines {
		items = fieldsBy(got, "\n")
	}
	for _, re := range j.Where {
		items = slices.DeleteFunc(items, func(it string) bool { return !regexp.MustCompile(re).MatchString(it) })
	}
	if why := jsonMismatch(j, got, items); why != "" {
		// An empty value says nothing of why: the output does.
		return fail("%s %s", cmp.Or(got, stdout), j.Path, why)
	}
	return nil
}

// jsonMismatch says what about a JSONPath result does not hold, or "".
func jsonMismatch(j JSONExpect, got string, items []string) string {
	switch {
	case j.Equals != nil && got != *j.Equals:
		return fmt.Sprintf("is %q", *j.Equals)
	case j.Matches != "" && !regexp.MustCompile(j.Matches).MatchString(got):
		return "matches " + j.Matches
	case j.Empty != nil && (got == "") != *j.Empty:
		return fmt.Sprintf("is empty: %t", *j.Empty)
	case j.Count != nil && len(items) != *j.Count:
		return fmt.Sprintf("holds %s", words.Count(*j.Count, "item", "items"))
	}
	return itemsMismatch(j, items)
}

func itemsMismatch(j JSONExpect, items []string) string {
	for _, want := range j.Contains {
		if !contains(items, want) {
			return fmt.Sprintf("holds %q", want)
		}
	}
	for _, bad := range j.NotContains {
		if contains(items, bad) {
			return fmt.Sprintf("does not hold %q", bad)
		}
	}
	if j.Distinct {
		sorted := append([]string{}, items...)
		sort.Strings(sorted)
		for i := 1; i < len(sorted); i++ {
			if sorted[i] == sorted[i-1] {
				return fmt.Sprintf("holds %q once", sorted[i])
			}
		}
	}
	return ""
}

func newJSONPath(path string) (*jsonpath.JSONPath, error) {
	jp := jsonpath.New("expect")
	jp.AllowMissingKeys(true)
	return jp, jp.Parse(path)
}

// jsonPathOf evaluates a kubectl-style JSONPath on the JSON in out, which
// starts at its first line opening an object or array (a log may print
// lines before it).
func jsonPathOf(out, path string) (string, error) {
	start, off := -1, 0
	for _, line := range strings.SplitAfter(out, "\n") {
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[") {
			start = off
			break
		}
		off += len(line)
	}
	var data any
	if start < 0 || json.NewDecoder(strings.NewReader(out[start:])).Decode(&data) != nil {
		return "", fail("the output is JSON to read %s from", out, path)
	}
	jp, err := newJSONPath(path)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := jp.Execute(&buf, data); err != nil {
		return "", fail("the JSONPath %s evaluates", err.Error(), path)
	}
	return strings.TrimSpace(buf.String()), nil
}

// registryGet reads a path of the forwarded registry (LREG) over plain
// HTTP.
func (r *Runner) registryGet(ctx context.Context, s *scope, path string, header map[string]string) (*http.Response, []byte, error) {
	lreg, err := s.Expand("${LREG}")
	if err != nil {
		return nil, nil, err
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+lreg+path, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := r.http.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	return resp, body, err
}

// tags is a repository's tags as one sorted JSON array, [] when it does not
// exist.
func (r *Runner) tags(ctx context.Context, s *scope, repo string) (Result, error) {
	repo, err := s.Expand(repo)
	if err != nil {
		return Result{}, err
	}
	resp, body, err := r.registryGet(ctx, s, "/v2/"+repo+"/tags/list", nil)
	if err != nil {
		return Result{}, err
	}
	var list struct {
		Tags []string `json:"tags"`
	}
	if resp.StatusCode == http.StatusOK {
		_ = json.Unmarshal(body, &list)
	}
	if list.Tags == nil {
		list.Tags = []string{}
	}
	sort.Strings(list.Tags)
	b, _ := json.Marshal(list.Tags)
	return Result{Stdout: string(b)}, nil
}

// digest is the manifest digest REPO:TAG names, empty when none.
func (r *Runner) digest(ctx context.Context, s *scope, ref string) (Result, error) {
	ref, err := s.Expand(ref)
	if err != nil {
		return Result{}, err
	}
	d, err := r.digestOf(ctx, s, ref)
	return Result{Stdout: d}, err
}

func (r *Runner) digestOf(ctx context.Context, s *scope, ref string) (string, error) {
	i := strings.LastIndex(ref, ":")
	if i < 0 {
		return "", fmt.Errorf("%s names no tag", ref)
	}
	resp, _, err := r.registryGet(ctx, s, "/v2/"+ref[:i]+"/manifests/"+ref[i+1:], map[string]string{"Accept": "application/vnd.oci.image.manifest.v1+json"})
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", nil
	}
	return resp.Header.Get("Docker-Content-Digest"), nil
}

// operations lists the Operations of a Stage of a type that move to To's
// digest.
func (r *Runner) operations(ctx context.Context, s *scope, o *Operations) ([]string, error) {
	f, err := s.expandAll([]string{o.Namespace, o.Stage, o.Type, o.To})
	if err != nil {
		return nil, err
	}
	typ := f[2]
	if !strings.Contains(typ, "/") {
		typ = "delivery.pacto.trianalab.io/" + typ
	}
	list, err := r.kubeJSON(ctx, s, "operations", "-n", f[0])
	if err != nil {
		return nil, err
	}
	digest := f[3][strings.LastIndex(f[3], "@")+1:]
	var names []string
	for _, it := range items(list) {
		if str(it, "spec", "stage") == f[1] && str(it, "spec", "type") == typ && strings.HasSuffix(str(it, "spec", "params", "to"), digest) {
			names = append(names, str(it, "metadata", "name"))
		}
	}
	return names, nil
}

// httpCall sends one request; the body is the output, a status other than
// the expected one a non-zero exit.
func (r *Runner) httpCall(ctx context.Context, s *scope, h *HTTP) (Result, error) {
	f, err := s.expandAll([]string{h.Method, h.URL, h.Body, h.Status})
	if err != nil {
		return Result{}, err
	}
	want, err := parseStatus(f[3])
	if err != nil {
		return Result{}, err
	}
	headers, err := s.expandMap(h.Headers)
	if err != nil {
		return Result{}, err
	}
	method := f[0]
	if method == "" {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(ctx, method, f[1], strings.NewReader(f[2]))
	if err != nil {
		return Result{}, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := r.http.Do(req)
	if err != nil {
		return Result{Exit: 1, Stderr: err.Error()}, nil
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	res := Result{Stdout: string(body)}
	if resp.StatusCode != want {
		res.Exit, res.Stderr = 1, fmt.Sprintf("HTTP %d, want %d", resp.StatusCode, want)
	}
	return res, nil
}
