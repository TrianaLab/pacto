package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// mcpStep is one exchange with an MCP endpoint (lib.sh mcp_rpc, mcp_tool,
// mcp_session, mcp_rpc_session, mcp_listen), exactly one of:
//
//	mcpCall: {url: U, token: T, method: tools/list, args: '{}'}    the JSON answer
//	mcpCall: {url: U, token: T, tool: NAME, args: '{...}'}         the tool's text
//	mcpCall: {url: U, token: T, initialize: true}                  opens a session: its Mcp-Session-Id
//	mcpCall: {url: U, token: T, session: S, listen: FILE}          S's notifications, one JSON a line, into FILE
//
// A tool's refusal (a JSON-RPC error or an isError result) is a failed exit
// printing "ERROR: <text>", as is an answer that is no JSON-RPC; an endpoint
// that does not answer is a failed exit too. With session, a call runs in
// that session (protocol 2025-11-25; stateless calls speak 2025-06-18), and
// a method under notifications/ is sent with no id. The answer is the
// action's output (expect, save) and, as a check's step source, the
// check's. Timeout calls again every 3s until
// the action's expect holds. A listener runs until the scenario ends.
type mcpStep struct {
	URL        string   `yaml:"url"`
	Token      string   `yaml:"token,omitempty"`
	Session    string   `yaml:"session,omitempty"`
	Method     string   `yaml:"method,omitempty"`
	Tool       string   `yaml:"tool,omitempty"`
	Args       string   `yaml:"args,omitempty"`
	Initialize bool     `yaml:"initialize,omitempty"`
	Listen     string   `yaml:"listen,omitempty"`
	Timeout    Duration `yaml:"timeout,omitempty"`
	JQ         string   `yaml:"jq,omitempty"` // a jq filter the answer goes through before expect reads it
}

func init() { register("mcpCall", func() Typed { return &mcpStep{} }) }

func (m *mcpStep) Validate() []error {
	n := 0
	for _, set := range []bool{m.Method != "", m.Tool != "", m.Initialize, m.Listen != ""} {
		if set {
			n++
		}
	}
	var errs []error
	if n != 1 {
		errs = append(errs, errors.New("mcpCall takes exactly one of method, tool, initialize or listen"))
	}
	if m.URL == "" {
		errs = append(errs, errors.New("mcpCall needs the url"))
	}
	if m.Listen != "" && m.Session == "" {
		errs = append(errs, errors.New("mcpCall listen needs the session"))
	}
	return errs
}

func (m *mcpStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	var res Result
	var broke error // the exchange itself (not its answer) went wrong
	call := func() (bool, string, error) {
		if res, broke = m.Result(ctx, r, s, a); broke != nil {
			return false, "", broke
		}
		err := expectIn(s, a.Expect, res)
		return err == nil, res.combined(), err
	}
	if m.Timeout == 0 {
		_, _, err := call()
		if broke != nil || (err != nil && !isClaim(err)) {
			return err
		}
	} else if err := r.poll(ctx, time.Duration(m.Timeout), 3*time.Second, "the MCP answer holds", call); broke != nil || (err != nil && !isClaim(err)) {
		return err
	}
	return r.finish(s, a, res)
}

// Result is one exchange's answer.
func (m *mcpStep) Result(ctx context.Context, r *Runner, s *scope, _ Action) (Result, error) {
	f, err := s.expandAll([]string{m.URL, m.Token, m.Session, m.Method, m.Tool, orDefault(m.Args, "{}"), m.Listen})
	if err != nil {
		return Result{}, err
	}
	url, session, method, tool, args, listen := f[0], f[2], f[3], f[4], f[5], f[6]
	header := m.header(f[1], session)
	if listen != "" {
		header["Accept"] = "text/event-stream"
		return Result{}, r.mcpListen(ctx, url, header, listen)
	}
	if !json.Valid([]byte(args)) {
		return Result{}, fmt.Errorf("the arguments of %s are no JSON: %s", tool+method, args)
	}
	header["Content-Type"] = "application/json"
	switch {
	case m.Initialize:
		method, args = "initialize", `{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"kind","version":"1"}}`
	case tool != "":
		method, args = "tools/call", marshalJSON(struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}{tool, json.RawMessage(args)})
	}
	resp, raw, err := r.mcpPost(ctx, url, header, rpcBody(method, args))
	if err != nil {
		return Result{Exit: 1, Stderr: fmt.Sprintf("the MCP endpoint %s answers %s: %s", url, method, err)}, nil
	}
	res := Result{Stdout: sseData(raw)}
	switch {
	case m.Initialize:
		if res.Stdout = resp.Header.Get("Mcp-Session-Id"); res.Stdout == "" {
			res = Result{Exit: 1, Stderr: fmt.Sprintf("an initialize at %s opens no session (Mcp-Session-Id): %s", url, raw)}
		}
	case tool != "":
		res = toolResult(res.Stdout, resp.StatusCode)
	}
	if m.JQ != "" && res.ok() {
		return r.jq(ctx, s, res.Stdout, m.JQ, nil, false, false)
	}
	return res, nil
}

// header is what every request carries: the protocol version (a session's
// or a stateless call's), the bearer token and the session.
func (m *mcpStep) header(token, session string) map[string]string {
	proto := "2025-06-18"
	if session != "" || m.Initialize {
		proto = "2025-11-25"
	}
	header := map[string]string{"Accept": "application/json, text/event-stream", "Mcp-Protocol-Version": proto}
	if token != "" {
		header["Authorization"] = "Bearer " + token
	}
	if session != "" {
		header["Mcp-Session-Id"] = session
	}
	return header
}

// rpcBody is one JSON-RPC request; a notification carries no id.
func rpcBody(method, params string) string {
	req := struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      *int            `json:"id,omitempty"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params"`
	}{JSONRPC: "2.0", Method: method, Params: json.RawMessage(params)}
	if !strings.HasPrefix(method, "notifications/") {
		one := 1
		req.ID = &one
	}
	return marshalJSON(req)
}

// marshalJSON is v as compact JSON, HTML characters left as they are; ""
// when v holds invalid raw JSON.
func marshalJSON(v any) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if enc.Encode(v) != nil {
		return ""
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func (r *Runner) mcpPost(ctx context.Context, url string, header map[string]string, body string) (*http.Response, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := r.http.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	return resp, raw, err
}

// sseData is the JSON of an answer: its SSE data lines, or the body when
// it is plain JSON.
func sseData(raw []byte) string {
	var keep []string
	for _, l := range strings.Split(string(raw), "\n") {
		if d, ok := strings.CutPrefix(strings.TrimRight(l, "\r"), "data: "); ok {
			keep = append(keep, d)
		}
	}
	if len(keep) == 0 {
		return strings.TrimSpace(string(raw))
	}
	return strings.Join(keep, "\n")
}

// toolResult is a tools/call answer: the first content's text, or a failed
// exit printing "ERROR: ..." for a JSON-RPC error, a tool error or an
// answer that is no JSON-RPC.
func toolResult(answer string, status int) Result {
	var a struct {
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
	if json.Unmarshal([]byte(answer), &a) != nil {
		return Result{Exit: 1, Stderr: fmt.Sprintf("HTTP %d, no JSON-RPC answer: %s", status, answer)}
	}
	text := ""
	if len(a.Result.Content) > 0 {
		text = a.Result.Content[0].Text
	}
	switch {
	case a.Error != nil:
		return Result{Exit: 1, Stdout: "ERROR: " + a.Error.Message}
	case a.Result.IsError:
		return Result{Exit: 1, Stdout: "ERROR: " + text}
	}
	return Result{Stdout: text}
}

// mcpListen opens a session's notification stream and copies its data
// lines into file until the scenario ends.
func (r *Runner) mcpListen(ctx context.Context, url string, header map[string]string, file string) error {
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	lctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	req, err := http.NewRequestWithContext(lctx, http.MethodGet, url, nil)
	var resp *http.Response
	if err == nil {
		for k, v := range header {
			req.Header.Set(k, v)
		}
		// The stream stays open: no client timeout.
		resp, err = (&http.Client{Transport: r.http.Transport}).Do(req)
	}
	if err != nil {
		cancel()
		_ = f.Close()
		return fail("the notification stream of %s opens", err.Error(), url)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { _ = f.Close(); _ = resp.Body.Close() }()
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			if d, ok := strings.CutPrefix(strings.TrimRight(sc.Text(), "\r"), "data: "); ok {
				_, _ = f.WriteString(d + "\n")
			}
		}
	}()
	r.stops = append(r.stops, func() { cancel(); <-done })
	return nil
}
