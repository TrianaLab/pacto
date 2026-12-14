package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// b5Hooked is a fake whose Run first calls hook (a command that writes a
// file, or flips a registry's state).
type b5Hooked struct {
	*fake
	hook func(Cmd)
}

func (h *b5Hooked) Run(ctx context.Context, c Cmd) Result {
	h.hook(c)
	return h.fake.Run(ctx, c)
}

const b5Vars = "vars: {PACTO: /bin/pacto, REG_HOST: reg:5000, LREG: '127.0.0.1:1', SIGN_BIN: signer, NS: ns}\n"

// b5Runner is a one-step scenario of actions on the fake, its registry
// served by reg (nil: none).
func b5Runner(t *testing.T, actions string, f *fake, reg http.Handler) *testRunner {
	t.Helper()
	return newRawRunner(t, strings.Replace(steps(actions), "steps:", b5Vars+"steps:", 1), f, reg)
}

// b5Fails runs the scenario and wants its failure to hold want.
func b5Fails(t *testing.T, tr *testRunner, want string) {
	t.Helper()
	if fl := tr.failure(t); fl == nil || !strings.Contains(fl.Error(), want) {
		t.Fatalf("%v, want %q", fl, want)
	}
}

func b5Passes(t *testing.T, tr *testRunner) {
	t.Helper()
	if fl := tr.failure(t); fl != nil {
		t.Fatal(fl)
	}
}

func TestRepeat(t *testing.T) {
	notYet, hard := fail("x holds", "no"), errors.New("hard")
	for name, tc := range map[string]struct {
		wait, always time.Duration
		fails, calls int
		err          error
		want         string
	}{
		"wait":          {wait: time.Minute, fails: 2, calls: 3, err: notYet},
		"wait timeout":  {wait: 6 * time.Second, fails: 9, calls: 3, err: notYet, want: "within 6s, x holds"},
		"hard":          {wait: time.Minute, fails: 9, calls: 1, err: hard, want: "hard"},
		"once":          {fails: 9, calls: 1, err: notYet, want: "x holds"},
		"always":        {always: 9 * time.Second, calls: 4},
		"always broken": {always: time.Minute, fails: 1, calls: 1, err: notYet, want: "for 1m0s, x holds"},
		"always hard":   {always: time.Minute, fails: 1, calls: 1, err: hard, want: "hard"},
	} {
		t.Run(name, func(t *testing.T) {
			tr := b5Runner(t, "      - pass: x\n", &fake{}, nil)
			n := 0
			res, err := tr.repeat(t.Context(), tc.wait, tc.always, func() (Result, error) {
				if n++; n <= tc.fails {
					return Result{}, tc.err
				}
				return ok("done"), nil
			})
			if n != tc.calls || (tc.want == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), tc.want) || err == nil && res.Stdout != "done" {
				t.Errorf("%d calls, %v %v", n, res, err)
			}
		})
	}
	tr := b5Runner(t, "      - pass: x\n", &fake{}, nil)
	tr.sleep = func(context.Context, time.Duration) error { return errors.New("cancelled") }
	if _, err := tr.repeat(t.Context(), time.Minute, 0, func() (Result, error) { return Result{}, notYet }); err == nil || err.Error() != "cancelled" {
		t.Errorf("sleep: %v", err)
	}
}

func TestDurations(t *testing.T) {
	s := newScope(Vars{})
	s.saved["W"] = "2m"
	if d, err := durations(s, "${W}", "", "30s"); err != nil || d[0] != 2*time.Minute || d[1] != 0 || d[2] != 30*time.Second {
		t.Errorf("%v %v", d, err)
	}
	if _, err := durations(s, "${NOPE}"); err == nil {
		t.Error("undefined")
	}
	if _, err := durations(s, "soon"); err == nil {
		t.Error("not a duration")
	}
	if errs := validateDurations("", "${W}", "3m", "soon"); len(errs) != 1 {
		t.Errorf("validate: %v", errs)
	}
}

func TestPlatformJQ(t *testing.T) {
	f := (&fake{}).on("jq -r -e --arg w x .a", ok("1\n")).on("kubectl get thing", ok(`{"a":1}`)).
		on("jq -c -e .a == 1", ok("true\n")).on("/bin/pacto fleet", ok(`{}`)).on("jq -c -Rs -e length", ok("2\n"))
	tr := b5Runner(t, `      - platformJQ: {input: '{"a":1}', filter: .a, args: {w: x}, raw: true}
        save: A
      - platformJQ: {run: [kubectl, get, thing], filter: .a == 1, wait: 1m}
      - platformJQ: {pacto: [fleet, offerings], filter: .a == 1, always: 6s}
      - platformJQ: {input: ab, filter: length, rawInput: true}
      - pass: ${A}
`, f, nil)
	b5Passes(t, tr)
	if c := f.call(t, "jq -r -e --arg w x .a"); c.Stdin != `{"a":1}` {
		t.Errorf("stdin %q", c.Stdin)
	}
	if c := f.call(t, "/bin/pacto fleet"); !strings.Contains(strings.Join(c.Env, " "), "HTTP_PROXY=http://127.0.0.1:1") {
		t.Errorf("pacto env %v", c.Env)
	}
	if !strings.Contains(tr.out.String(), "PASS: 1") {
		t.Errorf("out %s", tr.out.String())
	}
	b5Passes(t, b5Runner(t, "      - platformJQ: {run: [failing], filter: ., anyExit: true}\n",
		(&fake{}).on("failing", bad("boom")).on("jq", ok("x")), nil))
}

func TestPlatformJQFailures(t *testing.T) {
	jqFalse := (&fake{}).on("jq", Result{Exit: 1, Stdout: "false"})
	for name, tc := range map[string]struct {
		action, want string
		f            *fake
	}{
		"source":   {"{run: [failing], filter: .}", "failing exits 0: got boom", (&fake{}).on("failing", bad("boom"))},
		"holds":    {"{input: x, filter: .a, wait: 6s}", "within 6s, jq -e .a holds", jqFalse},
		"always":   {"{input: x, filter: .a, always: 1m}", "for 1m0s, jq -e .a holds", jqFalse},
		"raw":      {"{input: x, filter: .a, raw: true}", "jq -e .a holds", jqFalse},
		"wait":     {"{input: x, filter: ., wait: '${NOPE}'}", "undefined variable NOPE", &fake{}},
		"input":    {"{input: '${NOPE}', filter: .}", "undefined variable NOPE", &fake{}},
		"command":  {"{run: ['${NOPE}'], filter: .}", "undefined variable NOPE", &fake{}},
		"filter":   {"{input: x, filter: '${NOPE}'}", "undefined variable NOPE", &fake{}},
		"args":     {"{input: x, filter: ., args: {a: '${NOPE}'}}", "undefined variable NOPE", &fake{}},
		"badvalue": {"{input: x, filter: ., wait: '${PACTO}'}", "invalid duration", &fake{}},
	} {
		t.Run(name, func(t *testing.T) {
			b5Fails(t, b5Runner(t, "      - platformJQ: "+tc.action+"\n", tc.f, nil), tc.want)
		})
	}
	for _, j := range []*jqStep{{Filter: "."}, {Input: "x", Cmd: []string{"a"}, Filter: "."}, {Input: "x"}, {Input: "x", Filter: ".", Wait: "1m", Always: "1m"}, {Input: "x", Filter: ".", Wait: "x"}} {
		if len(j.Validate()) == 0 {
			t.Errorf("%+v validates", j)
		}
	}
	if errs := (&jqStep{Input: "x", Filter: "."}).Validate(); len(errs) != 0 {
		t.Errorf("valid: %v", errs)
	}
}

func TestPlatformDaemon(t *testing.T) {
	f := &fake{}
	tr := b5Runner(t, `      - platformDaemon: {name: front, run: [tlsfront, -listen, x]}
      - platformDaemon: {name: front, stop: true}
      - platformDaemon: {name: gone, stop: true}
      - platformDaemon: {name: sigstore, run: [signer, -serve], envFile: '${WORK}/s.env', exports: [FULCIO_URL]}
        dir: ${WORK}
      - pass: ${FULCIO_URL}
`, f, nil)
	writeFiles(t, tr.vars.saved["WORK"], map[string]string{"s.env": "FULCIO_URL=http://f\nnoise\n"})
	b5Passes(t, tr)
	if len(f.started) != 2 || f.stopped < 1 || !strings.Contains(tr.out.String(), "PASS: http://f") {
		t.Errorf("started %v stopped %d out %s", f.started, f.stopped, tr.out.String())
	}
	b5Fails(t, b5Runner(t, "      - platformDaemon: {name: s, run: [signer], envFile: '${WORK}/none.env'}\n", &fake{}, nil),
		"within 1m0s, s writes")
	b5Fails(t, b5Runner(t, "      - platformDaemon: {name: s, run: ['${NOPE}']}\n", &fake{}, nil), "undefined variable NOPE")
	b5Fails(t, b5Runner(t, "      - platformDaemon: {name: s, run: [x], envFile: '${NOPE}'}\n", &fake{}, nil), "undefined variable NOPE")
	b5Fails(t, b5Runner(t, "      - platformDaemon: {name: s, run: [x]}\n", &fake{startErr: errors.New("no exec")}, nil), "no exec")
	for _, d := range []*daemonStep{{Argv: []string{"x"}}, {Name: "n"}, {Name: "n", Argv: []string{"x"}, Stop: true}} {
		if len(d.Validate()) == 0 {
			t.Errorf("%+v validates", d)
		}
	}
	if len((&daemonStep{Name: "n", Stop: true}).Validate()) != 0 {
		t.Error("a stop does not validate")
	}
}

// b5LoginServer is an identity provider whose /auth answers status, and
// records the basic auth it was sent.
func b5LoginServer(t *testing.T, status int, user *string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*user, _, _ = r.BasicAuth()
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// b5AsPerson runs a platformAsPerson whose command writes errText to its
// stderr file and ends with res.
func b5AsPerson(t *testing.T, action, errText string, res Result) (*testRunner, *fake) {
	t.Helper()
	f := (&fake{}).on("sh -c", res)
	tr := b5Runner(t, action, f, nil)
	tr.cmd = &b5Hooked{fake: f, hook: func(c Cmd) {
		if c.Argv[0] == "sh" && errText != "" {
			_ = os.WriteFile(c.Argv[3], []byte(errText), 0o644)
		}
	}}
	clk := tr.clock
	tr.sleep = func(ctx context.Context, d time.Duration) error {
		time.Sleep(time.Millisecond) // let the command's goroutine run
		return clk.sleep(ctx, d)
	}
	return tr, f
}

func TestPlatformAsPerson(t *testing.T) {
	user := ""
	srv := b5LoginServer(t, http.StatusOK, &user)
	action := "      - platformAsPerson: {pacto: [block, publish, x], issuer: '" + srv.URL + "', user: carol, password: pw, forced: true}\n        save: OUT\n      - pass: ${OUT}\n"
	tr, f := b5AsPerson(t, action, "open "+srv.URL+"/auth?prompt=login&max_age=0 to log in\n", ok("published"))
	b5Passes(t, tr)
	c := f.call(t, "sh -c")
	if strings.Join(c.Argv[4:], " ") != "/bin/pacto block publish x" || user != "carol" || !strings.Contains(tr.out.String(), "PASS: published") {
		t.Errorf("argv %v user %q out %s", c.Argv, user, tr.out.String())
	}
	// No basic auth without a user.
	tr, _ = b5AsPerson(t, "      - platformAsPerson: {pacto: [x], issuer: '"+srv.URL+"'}\n", srv.URL+"/auth?x=1\n", ok(""))
	b5Passes(t, tr)
	if user != "" {
		t.Errorf("user %q", user)
	}
}

func TestPlatformAsPersonFailures(t *testing.T) {
	user := ""
	srv := b5LoginServer(t, http.StatusOK, &user)
	refused := b5LoginServer(t, http.StatusForbidden, &user)
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	act := func(issuer string) string {
		return "      - platformAsPerson: {pacto: [x], issuer: '" + issuer + "', forced: true}\n"
	}
	forced := "/auth?prompt=login&max_age=0\n"
	for name, tc := range map[string]struct {
		action, errText, want string
		res                   Result
	}{
		"never asked":  {act(srv.URL), "", "the command asks the person to log in at " + srv.URL + ": got boom", bad("boom")},
		"not forced":   {act(srv.URL), srv.URL + "/auth?x=1\n", "the login is forced", ok("")},
		"refused":      {act(refused.URL), refused.URL + forced, "403 Forbidden", ok("")},
		"unreachable":  {act(closed.URL), closed.URL + forced, "the person logs in at " + closed.URL, ok("")},
		"bad address":  {act("http://[::1"), "http://[::1" + forced, "missing ']' in host", ok("")},
		"exit":         {act(srv.URL), srv.URL + forced, "the command signing as the person exits 0", bad("denied")},
		"issuer unset": {act("${NOPE}"), "", "undefined variable NOPE", ok("")},
		"dir unset":    {act(srv.URL) + "        dir: ${NOPE}\n", "", "undefined variable NOPE", ok("")},
	} {
		t.Run(name, func(t *testing.T) {
			tr, _ := b5AsPerson(t, tc.action, tc.errText, tc.res)
			b5Fails(t, tr, tc.want)
		})
	}
	// A command that never asks within 2m.
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	tr, f := b5AsPerson(t, act(srv.URL), "", ok(""))
	tr.cmd = &b5Hooked{fake: f, hook: func(c Cmd) { <-block }}
	b5Fails(t, tr, "within 2m0s, the command asks the person to log in")
}

// b5McpServer answers each JSON-RPC post with body, recording the
// Authorization header.
func b5McpServer(t *testing.T, body string, auth *string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*auth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestPlatformMCP(t *testing.T) {
	auth := ""
	sse := b5McpServer(t, "event: message\ndata: {\"result\":{\"content\":[{\"text\":\"NotFound in your view\"}]}}\n\n", &auth)
	tr := b5Runner(t, "      - platformMCP: {url: '"+sse.URL+"', token: tk, tool: pacto_block_plan, args: '{\"kind\":\"offering\"}', wait: 1m}\n"+
		"        expect: {contains: [NotFound]}\n        save: A\n      - pass: ${A}\n", &fake{}, nil)
	b5Passes(t, tr)
	if auth != "Bearer tk" || !strings.Contains(tr.out.String(), "PASS: NotFound in your view") {
		t.Errorf("auth %q out %s", auth, tr.out.String())
	}
	plain := b5McpServer(t, `{"result":{"tools":[{"name":"pacto_fleet_status"}]}}`, &auth)
	f := (&fake{}).on("jq -c [.result.tools[].name]", ok(`["pacto_fleet_status"]`))
	b5Passes(t, b5Runner(t, "      - platformMCP: {url: '"+plain.URL+"', method: tools/list, jq: '[.result.tools[].name]'}\n"+
		"        expect: {equals: '[\"pacto_fleet_status\"]'}\n", f, nil))
	if auth != "" {
		t.Errorf("no token sent %q", auth)
	}
	for answer, want := range map[string]string{
		`{"error":{"message":"denied"}}`: "ERROR: denied", `{"result":{"isError":true,"content":[{"text":"no"}]}}`: "ERROR: no",
		`{"result":{"content":[]}}`: "",
	} {
		if got := toolText(answer); got != want {
			t.Errorf("toolText(%s) = %q, want %q", answer, got, want)
		}
	}
}

func TestPlatformMCPFailures(t *testing.T) {
	auth := ""
	html := b5McpServer(t, "<html>", &auth)
	answer := b5McpServer(t, `{"result":{}}`, &auth)
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	for name, tc := range map[string]struct {
		action, want string
		f            *fake
	}{
		"no json":     {"{url: '" + html.URL + "', method: m, wait: 6s}", "answered no JSON", &fake{}},
		"jq":          {"{url: '" + answer.URL + "', method: m, jq: .x}", "jq .x reads the output", (&fake{}).on("jq", bad("parse error"))},
		"unreachable": {"{url: '" + closed.URL + "', method: m}", "connection refused", &fake{}},
		"bad url":     {"{url: 'http://[::1', method: m}", "missing ']' in host", &fake{}},
		"url":         {"{url: '${NOPE}', method: m}", "undefined variable NOPE", &fake{}},
		"wait":        {"{url: u, method: m, wait: '${NOPE}'}", "undefined variable NOPE", &fake{}},
	} {
		t.Run(name, func(t *testing.T) {
			b5Fails(t, b5Runner(t, "      - platformMCP: "+tc.action+"\n", tc.f, nil), tc.want)
		})
	}
	for _, m := range []*platformMCPStep{{URL: "u"}, {URL: "u", Method: "m", Tool: "t"}, {URL: "u", Method: "m", Wait: "x"}} {
		if len(m.Validate()) == 0 {
			t.Errorf("%+v validates", m)
		}
	}
}

// b5Dashboard signs a token in at /auth/token (the session cookie when the
// token is good) and answers GET /api/x with body for that cookie.
func b5Dashboard(t *testing.T, body string, seen *string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/token":
			b := make([]byte, 512)
			n, _ := r.Body.Read(b)
			*seen = string(b[:n]) + " " + r.Header.Get("Origin")
			if !strings.Contains(*seen, `"token":"good"`) {
				http.Error(w, "refused", http.StatusUnauthorized)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "other", Value: "x"})
			http.SetCookie(w, &http.Cookie{Name: "__Host-pacto-session", Value: "cookie"})
		case "/api/x":
			if c, err := r.Cookie("__Host-pacto-session"); err != nil || c.Value != "cookie" {
				http.Error(w, "no session", http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(body))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestPlatformSession(t *testing.T) {
	seen := ""
	srv := b5Dashboard(t, `{"engine":"crossplane"}`, &seen)
	f := (&fake{}).on("kubectl create token", ok("good\n")).on("jq -c .engine", ok(`"crossplane"`))
	tr := b5Runner(t, "      - platformSession: {url: '"+srv.URL+"', token: good}\n        save: S\n"+
		"      - platformSession: {url: '"+srv.URL+"', token: good, get: /api/x}\n        save: BODY\n"+
		"      - platformSession: {url: '"+srv.URL+"', tokenRun: [kubectl, create, token], link: true, get: /api/x, jq: .engine, wait: 1m,\n"+
		"          forward: {namespace: ns, target: svc/d, local: '3000', remote: '3000'}}\n        expect: {equals: '\"crossplane\"'}\n"+
		"      - pass: ${S} ${BODY}\n", f, nil)
	tr.forwards["127.0.0.1:3000"] = func() {}
	b5Passes(t, tr)
	if !strings.Contains(seen, `"link":true`) || !strings.Contains(seen, srv.URL) || len(f.started) != 1 ||
		!strings.Contains(tr.out.String(), `PASS: cookie {"engine":"crossplane"}`) {
		t.Errorf("seen %q started %v out %s", seen, f.started, tr.out.String())
	}
}

func TestPlatformSessionFailures(t *testing.T) {
	seen := ""
	srv := b5Dashboard(t, `{}`, &seen)
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	fwd := "forward: {namespace: ns, target: svc/d, local: '${NOPE}', remote: '3000'}"
	for name, tc := range map[string]struct {
		action, want string
		f            *fake
	}{
		"refused":     {"{url: '" + srv.URL + "', token: bad, wait: 6s}", "within 6s, the dashboard at " + srv.URL + " signs the token in: got 401 refused", &fake{}},
		"token run":   {"{url: '" + srv.URL + "', tokenRun: [kubectl, create, token]}", "kubectl create token prints a token", (&fake{}).on("create token", bad("forbidden"))},
		"run unset":   {"{url: '" + srv.URL + "', tokenRun: ['${NOPE}']}", "undefined variable NOPE", &fake{}},
		"forward":     {"{url: '" + srv.URL + "', token: good, " + fwd + "}", "undefined variable NOPE", &fake{}},
		"no session":  {"{url: '" + srv.URL + "', token: good, get: /api/none, jq: .}", "exit 0", &fake{}},
		"jq":          {"{url: '" + srv.URL + "', token: good, get: /api/x, jq: .}", "jq . reads the output", (&fake{}).on("jq", bad("x"))},
		"unreachable": {"{url: '" + closed.URL + "', token: good}", "connection refused", &fake{}},
		"bad url":     {"{url: 'http://[::1', token: good}", "missing ']' in host", &fake{}},
		"url":         {"{url: '${NOPE}', token: t}", "undefined variable NOPE", &fake{}},
		"wait":        {"{url: u, token: t, wait: '${NOPE}'}", "undefined variable NOPE", &fake{}},
	} {
		t.Run(name, func(t *testing.T) {
			b5Fails(t, b5Runner(t, "      - platformSession: "+tc.action+"\n", tc.f, nil), tc.want)
		})
	}
	for _, d := range []*sessionStep{{URL: "u"}, {URL: "u", Token: "t", TokenRun: []string{"x"}}, {URL: "u", Token: "t", Wait: "x"}} {
		if len(d.Validate()) == 0 {
			t.Errorf("%+v validates", d)
		}
	}
}

// b5Hijacker closes the connection of every request whose path holds cut,
// and serves the rest from h.
func b5Hijacker(cut string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, cut) {
			conn, _, _ := w.(http.Hijacker).Hijack()
			_ = conn.(*net.TCPConn).SetLinger(0)
			_ = conn.Close()
			return
		}
		h.ServeHTTP(w, r)
	})
}

// b5WorkFile is path under the runner's WORK.
func b5WorkFile(tr *testRunner, rel string) string { return filepath.Join(tr.vars.saved["WORK"], rel) }
