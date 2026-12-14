package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// The tools the platform scenarios (batch 5: idp*, brownfield-crossplane,
// crossplane-provisioning, managed-resources) read with: jq filters kept
// as the bash wrote them, processes that run beside the scenario, a
// command that signs as a person who logs in, the dashboard's MCP endpoint
// and its token sign-in.

// repeat runs try once, or until it holds for up to wait, or every round
// for as long as always: a claim that does not hold in time names how long
// it was given.
func (r *Runner) repeat(ctx context.Context, wait, always time.Duration, try func() (Result, error)) (Result, error) {
	start := r.now()
	for {
		res, err := try()
		elapsed := r.now().Sub(start)
		var c *claim
		isClaim := errors.As(err, &c)
		switch {
		case always > 0 && isClaim:
			return res, &claim{what: fmt.Sprintf("for %s, %s", always, c.what), got: fmt.Sprintf("broke after %s: %s", elapsed.Round(time.Second), c.got)}
		case always > 0 && (err != nil || elapsed >= always):
			return res, err
		case always == 0 && (!isClaim || wait <= 0):
			return res, err
		case always == 0 && elapsed >= wait:
			return res, &claim{what: fmt.Sprintf("within %s, %s", wait, c.what), got: c.got}
		}
		if err := r.sleep(ctx, 3*time.Second); err != nil {
			return res, err
		}
	}
}

// durations parses waits, which a macro may pass as parameters: empty is
// none.
func durations(s *scope, list ...string) ([]time.Duration, error) {
	out := make([]time.Duration, len(list))
	for i, v := range list {
		v, err := s.Expand(v)
		if err != nil {
			return nil, err
		}
		if v == "" {
			continue
		}
		if out[i], err = time.ParseDuration(v); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// validateDurations checks every wait that names no parameter.
func validateDurations(list ...string) []error {
	var errs []error
	for _, v := range list {
		if v == "" || strings.Contains(v, "${") {
			continue
		}
		if _, err := time.ParseDuration(v); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

// jq runs jq on in with the filter (-c, or -r when raw; -e when holds:
// its last output must be neither false nor null) and args as --arg; more
// flags (-Rs: the input as one string) go first.
func (r *Runner) jq(ctx context.Context, s *scope, in, filter string, args map[string]string, raw, holds bool, more ...string) (Result, error) {
	f, err := s.Expand(filter)
	if err != nil {
		return Result{}, err
	}
	a, err := s.expandMap(args)
	if err != nil {
		return Result{}, err
	}
	argv := append([]string{"jq", "-c"}, more...)
	if raw {
		argv = append([]string{"jq", "-r"}, more...)
	}
	if holds {
		argv = append(argv, "-e")
	}
	for _, k := range sortedKeys(a) {
		argv = append(argv, "--arg", k, a[k])
	}
	res := r.runIn(ctx, s, "", nil, in, append(argv, f)...)
	if !res.ok() {
		what := "jq " + f + " reads the output"
		if holds {
			what = "jq -e " + f + " holds"
		}
		return res, fail("%s", tail(in, 1500)+"\n"+res.Stderr, what)
	}
	return res, nil
}

// jqStep judges JSON with a jq filter, as the bash scenarios' jq -e lines
// did: the output of run (or pacto, through the registry proxy), or input,
// piped into jq -e FILTER, args as --arg (rawInput: the text as one
// string, jq -Rs). The source must exit 0 unless
// anyExit (the bash `|| true`). With wait it reads again until the filter
// holds; with always it must hold every round. Save takes jq's output
// (raw with raw).
//
//	platformJQ: {pacto: [fleet, offerings, ...], filter: '.count == 0', wait: 90s}
type jqStep struct {
	Cmd      []string          `yaml:"run,omitempty"`
	Pacto    []string          `yaml:"pacto,omitempty"`
	Input    string            `yaml:"input,omitempty"`
	Filter   string            `yaml:"filter"`
	Args     map[string]string `yaml:"args,omitempty"`
	Raw      bool              `yaml:"raw,omitempty"`
	RawInput bool              `yaml:"rawInput,omitempty"`
	AnyExit  bool              `yaml:"anyExit,omitempty"`
	Wait     string            `yaml:"wait,omitempty"`
	Always   string            `yaml:"always,omitempty"`
}

func init() { register("platformJQ", func() Typed { return &jqStep{} }) }

func (j *jqStep) Validate() []error {
	var errs []error
	n := 0
	for _, set := range []bool{len(j.Cmd) > 0, len(j.Pacto) > 0, j.Input != ""} {
		if set {
			n++
		}
	}
	if n != 1 {
		errs = append(errs, errors.New("platformJQ reads exactly one of run, pacto or input"))
	}
	if j.Filter == "" {
		errs = append(errs, errors.New("platformJQ needs a filter"))
	}
	if j.Wait != "" && j.Always != "" {
		errs = append(errs, errors.New("platformJQ waits or holds always, not both"))
	}
	return append(errs, validateDurations(j.Wait, j.Always)...)
}

func (j *jqStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	d, err := durations(s, j.Wait, j.Always)
	if err != nil {
		return err
	}
	res, err := r.repeat(ctx, d[0], d[1], func() (Result, error) {
		in, err := j.source(ctx, r, s, a)
		if err != nil {
			return Result{}, err
		}
		if j.RawInput {
			return r.jq(ctx, s, in, j.Filter, j.Args, j.Raw, true, "-Rs")
		}
		return r.jq(ctx, s, in, j.Filter, j.Args, j.Raw, true)
	})
	if err != nil {
		return err
	}
	return r.save(s, a.Save, res)
}

// source is the text the filter reads.
func (j *jqStep) source(ctx context.Context, r *Runner, s *scope, a Action) (string, error) {
	if j.Input != "" {
		return s.Expand(j.Input)
	}
	argv := j.Cmd
	if len(j.Pacto) > 0 {
		argv = j.Pacto
	}
	c, err := r.command(ctx, s, argv, len(j.Pacto) > 0, a.As, a.Cluster, a.Dir, a.Env)
	if err != nil {
		return "", err
	}
	res := r.cmd.Run(ctx, c)
	if !res.ok() && !j.AnyExit {
		return "", fail("%s exits 0", res.combined(), strings.Join(c.Argv, " "))
	}
	return res.Stdout, nil
}

// daemonStep keeps a process running beside the scenario until the run
// ends (a private Sigstore, a person's identity provider, a TLS front, a
// dashboard), or stops the one of that name. With envFile it waits (60s)
// for the file the process writes and saves each KEY=VALUE line of it;
// exports names those keys, so the scenario's references to them
// validate.
//
//	platformDaemon: {name: sigstore, run: [keylesssign, -serve, F, ...], envFile: F, exports: [FULCIO_URL, TSA_URL]}
//	platformDaemon: {name: front, stop: true}
type daemonStep struct {
	Name    string   `yaml:"name"`
	Argv    []string `yaml:"run,omitempty"`
	EnvFile string   `yaml:"envFile,omitempty"`
	Var     []string `yaml:"exports,omitempty"` // Var: the names validation reads as saved
	Stop    bool     `yaml:"stop,omitempty"`
}

func init() { register("platformDaemon", func() Typed { return &daemonStep{} }) }

func (d *daemonStep) Validate() []error {
	if d.Name == "" || d.Stop == (len(d.Argv) > 0) {
		return []error{errors.New("platformDaemon names a process and either runs or stops it")}
	}
	return nil
}

func (d *daemonStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	key := "daemon:" + d.Name
	if d.Stop {
		if stop := r.forwards[key]; stop != nil {
			stop()
			delete(r.forwards, key)
		}
		return nil
	}
	c, err := r.command(ctx, s, d.Argv, false, "", a.Cluster, a.Dir, a.Env)
	if err != nil {
		return err
	}
	envFile, err := s.Expand(d.EnvFile)
	if err != nil {
		return err
	}
	stop, err := r.cmd.Start(c)
	if err != nil {
		return err
	}
	r.stops = append(r.stops, stop)
	r.forwards[key] = stop
	if envFile == "" {
		return nil
	}
	return r.poll(ctx, time.Minute, 3*time.Second, d.Name+" writes "+envFile, func() (bool, string, error) {
		b, err := os.ReadFile(envFile)
		if err != nil || len(bytes.TrimSpace(b)) == 0 {
			return false, "nothing yet", nil
		}
		for _, l := range lines(string(b)) {
			if k, v, ok := strings.Cut(l, "="); ok {
				s.saved[k] = v
			}
		}
		return true, "", nil
	})
}

// asPersonStep runs a pacto command that signs as a person (pacto block
// publish, pacto block test --attach) and logs the person in when it asks:
// the login address of Issuer on its stderr within 2m, forced (prompt=login
// and max_age=0) when Forced, is opened as the person's browser would
// (redirects followed; User and Password as basic auth when given), then
// the command must exit 0. Save takes its stdout.
//
//	platformAsPerson: {pacto: [block, publish, ...], issuer: URL, user: U, password: P, forced: true}
type asPersonStep struct {
	Pacto    []string `yaml:"pacto"`
	Issuer   string   `yaml:"issuer"`
	User     string   `yaml:"user,omitempty"`
	Password string   `yaml:"password,omitempty"`
	Forced   bool     `yaml:"forced,omitempty"`
}

func init() { register("platformAsPerson", func() Typed { return &asPersonStep{} }) }

func (p *asPersonStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{p.Issuer, p.User, p.Password, "${WORK}"})
	if err != nil {
		return err
	}
	c, err := r.command(ctx, s, p.Pacto, true, "", "", a.Dir, a.Env)
	if err != nil {
		return err
	}
	errFile := filepath.Join(f[3], fmt.Sprintf("as-person-%d.err", r.now().UnixNano()))
	// The command's stderr goes to a file read while it waits for the login.
	c.Argv = append([]string{"sh", "-c", `exec "$@" 2>"$0"`, errFile}, c.Argv...)
	done := make(chan Result, 1)
	go func() { done <- r.cmd.Run(ctx, c) }()
	url, err := r.loginURL(ctx, errFile, f[0], done)
	if err != nil {
		return err
	}
	if p.Forced && (!strings.Contains(url, "prompt=login") || !strings.Contains(url, "max_age=0")) {
		return fail("the login is forced (prompt=login, max_age=0)", url)
	}
	if err := r.openLogin(ctx, url, f[1], f[2]); err != nil {
		return err
	}
	res := <-done
	if !res.ok() {
		b, _ := os.ReadFile(errFile)
		return fail("the command signing as the person exits 0", res.combined()+string(b))
	}
	return r.save(s, a.Save, res)
}

// loginURL waits for the login address on the command's stderr; a command
// that ends first never asked.
func (r *Runner) loginURL(ctx context.Context, errFile, issuer string, done chan Result) (string, error) {
	re := regexp.MustCompile(regexp.QuoteMeta(issuer) + `/auth\?\S+`)
	url := ""
	err := r.poll(ctx, 2*time.Minute, 3*time.Second, "the command asks the person to log in at "+issuer, func() (bool, string, error) {
		b, _ := os.ReadFile(errFile)
		if url = re.FindString(string(b)); url != "" {
			return true, "", nil
		}
		select {
		case res := <-done:
			return false, "", fmt.Errorf("the command asks the person to log in at %s: got %s", issuer, tail(res.combined()+string(b), 2000))
		default:
			return false, string(b), nil
		}
	})
	return url, err
}

// openLogin opens the login address as the person's browser: redirects
// followed, every answer below 400.
func (r *Runner) openLogin(ctx context.Context, url, user, password string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	if user != "" {
		req.SetBasicAuth(user, password)
	}
	resp, err := r.http.Do(req)
	if err != nil {
		return fail("the person logs in at %s", err.Error(), url)
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fail("the person logs in at %s", resp.Status, url)
	}
	return nil
}

// mcpStep sends one JSON-RPC call to an MCP endpoint (http://host:port/mcp)
// with Token as the bearer: Method with Params, or tools/call of Tool with
// Args. The output is the JSON answer, or for a tool its text ("ERROR:
// <text>" for a refusal), then the jq filter's output when JQ is set; with
// wait it is sent again until expect holds. Save takes the output.
//
//	platformMCP: {url: URL, token: T, tool: pacto_block_plan, args: '{...}', wait: 2m}
type mcpStep struct {
	URL    string `yaml:"url"`
	Token  string `yaml:"token,omitempty"`
	Method string `yaml:"method,omitempty"`
	Params string `yaml:"params,omitempty"`
	Tool   string `yaml:"tool,omitempty"`
	Args   string `yaml:"args,omitempty"`
	JQ     string `yaml:"jq,omitempty"`
	Wait   string `yaml:"wait,omitempty"`
}

func init() { register("platformMCP", func() Typed { return &mcpStep{} }) }

func (m *mcpStep) Validate() []error {
	errs := validateDurations(m.Wait)
	if (m.Method == "") == (m.Tool == "") {
		errs = append(errs, errors.New("platformMCP sends a method or calls a tool"))
	}
	return errs
}

func (m *mcpStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{m.URL, m.Token, m.Method, orDefault(m.Params, "{}"), m.Tool, orDefault(m.Args, "{}")})
	if err != nil {
		return err
	}
	d, err := durations(s, m.Wait)
	if err != nil {
		return err
	}
	method, params := f[2], f[3]
	if m.Tool != "" {
		method, params = "tools/call", `{"name":`+jsonString(f[4])+`,"arguments":`+f[5]+`}`
	}
	body := `{"jsonrpc":"2.0","id":1,"method":"` + method + `","params":` + params + `}`
	res, err := r.repeat(ctx, d[0], 0, func() (Result, error) {
		res := r.mcpCall(ctx, f[0], f[1], body, m.Tool != "")
		if m.JQ != "" && res.ok() {
			var err error
			if res, err = r.jq(ctx, s, res.Stdout, m.JQ, nil, false, false); err != nil {
				return res, err
			}
		}
		return res, expectIn(s, a.Expect, res)
	})
	if err != nil {
		return err
	}
	return r.save(s, a.Save, res)
}

func jsonString(v string) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// mcpCall posts one JSON-RPC message; the answer is the first JSON line of
// the body (an SSE data line, or the body itself).
func (r *Runner) mcpCall(ctx context.Context, url, token, body string, tool bool) Result {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		return Result{Exit: 1, Stderr: err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Mcp-Protocol-Version", "2025-06-18")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := r.http.Do(req)
	if err != nil {
		return Result{Exit: 1, Stderr: err.Error()}
	}
	defer func() { _ = resp.Body.Close() }()
	var raw bytes.Buffer
	_, _ = raw.ReadFrom(resp.Body)
	answer := ""
	for _, l := range strings.Split(raw.String(), "\n") {
		l = strings.TrimPrefix(strings.TrimSpace(l), "data: ")
		if strings.HasPrefix(l, "{") {
			answer = l
			break
		}
	}
	if answer == "" {
		return Result{Exit: 1, Stderr: fmt.Sprintf("HTTP %d answered no JSON: %s", resp.StatusCode, raw.String())}
	}
	if !tool {
		return Result{Stdout: answer}
	}
	return Result{Stdout: toolText(answer)}
}

// toolText is a tools/call answer's text, "ERROR: <text>" for a refusal.
func toolText(answer string) string {
	var rpc struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	_ = json.Unmarshal([]byte(answer), &rpc)
	text := ""
	if len(rpc.Result.Content) > 0 {
		text = rpc.Result.Content[0].Text
	}
	switch {
	case rpc.Error != nil:
		return "ERROR: " + rpc.Error.Message
	case rpc.Result.IsError:
		return "ERROR: " + text
	}
	return text
}

// sessionStep signs a token in to the dashboard at URL the way its sign-in
// page does (POST /auth/token with its own Origin, {"link": true} with
// link) and reads the session cookie __Host-pacto-session. The token is
// Token, or what tokenRun prints, run again at every sign-in. With
// forward, a fresh port-forward is opened first (the dashboard is replaced
// when the operator re-applies it). Without get the output is the cookie;
// with get it is the body of GET URL+get with the cookie, then the jq
// filter's output when JQ is set. With wait it signs in again until expect
// holds. Save takes the output.
//
//	platformSession: {url: http://127.0.0.1:P, tokenRun: [kubectl, create, token, ...], link: true, get: /api/capabilities, wait: 3m}
type sessionStep struct {
	URL      string       `yaml:"url"`
	Token    string       `yaml:"token,omitempty"`
	TokenRun []string     `yaml:"tokenRun,omitempty"`
	Link     bool         `yaml:"link,omitempty"`
	Forward  *PortForward `yaml:"forward,omitempty"`
	Get      string       `yaml:"get,omitempty"`
	JQ       string       `yaml:"jq,omitempty"`
	Wait     string       `yaml:"wait,omitempty"`
}

func init() { register("platformSession", func() Typed { return &sessionStep{} }) }

func (d *sessionStep) Validate() []error {
	errs := validateDurations(d.Wait)
	if (d.Token == "") == (len(d.TokenRun) == 0) {
		errs = append(errs, errors.New("platformSession signs in a token or what tokenRun prints"))
	}
	return errs
}

func (d *sessionStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{d.URL, d.Token, d.Get})
	if err != nil {
		return err
	}
	wait, err := durations(s, d.Wait)
	if err != nil {
		return err
	}
	res, err := r.repeat(ctx, wait[0], 0, func() (Result, error) {
		res, err := d.once(ctx, r, s, f[0], f[1], f[2])
		if err != nil {
			return res, err
		}
		return res, expectIn(s, a.Expect, res)
	})
	if err != nil {
		return err
	}
	return r.save(s, a.Save, res)
}

func (d *sessionStep) once(ctx context.Context, r *Runner, s *scope, url, token, get string) (Result, error) {
	if d.Forward != nil {
		if err := r.freshForward(ctx, s, d.Forward); err != nil {
			return Result{}, err
		}
	}
	if len(d.TokenRun) > 0 {
		c, err := r.command(ctx, s, d.TokenRun, false, "", "", "", nil)
		if err != nil {
			return Result{}, err
		}
		res := r.cmd.Run(ctx, c)
		if !res.ok() {
			return res, fail("%s prints a token", res.combined(), strings.Join(c.Argv, " "))
		}
		token = strings.TrimSpace(res.Stdout)
	}
	cookie, why := r.signIn(ctx, url, token, d.Link)
	if cookie == "" {
		return Result{}, fail("the dashboard at %s signs the token in", why, url)
	}
	if get == "" {
		return Result{Stdout: cookie}, nil
	}
	res, err := r.httpCall(ctx, s, &HTTP{URL: url + get, Headers: map[string]string{"Cookie": "__Host-pacto-session=" + cookie}})
	if err != nil || !res.ok() || d.JQ == "" {
		return res, err
	}
	return r.jq(ctx, s, res.Stdout, d.JQ, nil, false, false)
}

// freshForward stops the runner's own forward on that port and opens a new
// one.
func (r *Runner) freshForward(ctx context.Context, s *scope, p *PortForward) error {
	local, err := s.Expand(p.Local)
	if err != nil {
		return err
	}
	if stop := r.forwards["127.0.0.1:"+local]; stop != nil {
		stop()
		delete(r.forwards, "127.0.0.1:"+local)
	}
	return r.portForward(ctx, s, p, "")
}

// signIn posts the token and returns the session cookie, or what the
// dashboard answered instead.
func (r *Runner) signIn(ctx context.Context, url, token string, link bool) (string, string) {
	body, _ := json.Marshal(map[string]any{"token": token})
	if link {
		body, _ = json.Marshal(map[string]any{"token": token, "link": true})
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url+"/auth/token", bytes.NewReader(body))
	if err != nil {
		return "", err.Error()
	}
	req.Header.Set("Origin", url)
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.http.Do(req)
	if err != nil {
		return "", err.Error()
	}
	defer func() { _ = resp.Body.Close() }()
	for _, c := range resp.Cookies() {
		if c.Name == "__Host-pacto-session" && c.Value != "" {
			return c.Value, ""
		}
	}
	var out bytes.Buffer
	_, _ = out.ReadFrom(resp.Body)
	return "", fmt.Sprintf("%d %s", resp.StatusCode, out.String())
}
