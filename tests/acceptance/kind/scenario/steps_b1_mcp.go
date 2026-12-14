package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
)

// mcpStep is one exchange with an MCP endpoint (lib.sh mcp_rpc, mcp_tool,
// mcp_session, mcp_rpc_session, mcp_listen), exactly one of:
//
//	mcpRPC: {url: U, token: T, method: tools/list, params: '{}'}   the JSON answer
//	mcpRPC: {url: U, token: T, tool: NAME, params: '{...}'}        the tool's text, "ERROR: ..." on a refusal
//	mcpRPC: {url: U, token: T, initialize: true}                   opens a session: its Mcp-Session-Id
//	mcpRPC: {url: U, token: T, session: S, listen: FILE}           S's notifications, one JSON a line, into FILE
//
// With session, a call runs in that session (protocol 2025-11-25; stateless
// calls speak 2025-06-18), and a method under notifications/ is sent with no
// id. The answer is the action's output (expect, save); out writes it to a
// file too. A listener runs until the scenario ends.
//
// Batch 4 owns the kind mcp and batch 8 mcpCall (one stateless tool call);
// this one covers what the dashboard-modes
// scenario asks of an MCP endpoint, for the cleanup to merge.
type mcpStep struct {
	URL        string `yaml:"url"`
	Token      string `yaml:"token,omitempty"`
	Session    string `yaml:"session,omitempty"`
	Method     string `yaml:"method,omitempty"`
	Tool       string `yaml:"tool,omitempty"`
	Params     string `yaml:"params,omitempty"`
	Initialize bool   `yaml:"initialize,omitempty"`
	Listen     string `yaml:"listen,omitempty"`
	Out        string `yaml:"out,omitempty"`
}

func init() { register("mcpRPC", func() Typed { return &mcpStep{} }) }

func (m *mcpStep) Validate() []error {
	n := 0
	for _, set := range []bool{m.Method != "", m.Tool != "", m.Initialize, m.Listen != ""} {
		if set {
			n++
		}
	}
	var errs []error
	if n != 1 {
		errs = append(errs, errors.New("mcpRPC takes exactly one of method, tool, initialize or listen"))
	}
	if m.URL == "" {
		errs = append(errs, errors.New("mcpRPC needs the url"))
	}
	if m.Listen != "" && m.Session == "" {
		errs = append(errs, errors.New("mcpRPC listen needs the session"))
	}
	return errs
}

func (m *mcpStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{m.URL, m.Token, m.Session, m.Method, m.Tool, orDefault(m.Params, "{}"), m.Listen, m.Out})
	if err != nil {
		return err
	}
	url, session, method, tool, params, listen, out := f[0], f[2], f[3], f[4], f[5], f[6], f[7]
	header := m.header(f[1], session)
	if listen != "" {
		header["Accept"] = "text/event-stream"
		return r.mcpListen(ctx, url, header, listen)
	}
	header["Content-Type"] = "application/json"
	switch {
	case m.Initialize:
		method, params = "initialize", `{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"kind","version":"1"}}`
	case tool != "":
		method, params = "tools/call", `{"name":`+jsonString(tool)+`,"arguments":`+params+`}`
	}
	resp, raw, err := r.mcpPost(ctx, url, header, rpcBody(method, params))
	if err != nil {
		return fail("the MCP endpoint %s answers %s", err.Error(), url, method)
	}
	answer := sseData(raw)
	switch {
	case m.Initialize:
		answer = resp.Header.Get("Mcp-Session-Id")
		if answer == "" {
			return fail("an initialize at %s opens a session (Mcp-Session-Id)", string(raw), url)
		}
	case tool != "":
		answer = toolText(answer)
	}
	if out != "" {
		if err := os.WriteFile(out, []byte(answer+"\n"), 0o644); err != nil {
			return err
		}
	}
	return r.finish(s, a, Result{Stdout: answer})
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
	id := `"id":1,`
	if strings.HasPrefix(method, "notifications/") {
		id = ""
	}
	return `{"jsonrpc":"2.0",` + id + `"method":` + jsonString(method) + `,"params":` + params + `}`
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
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

// sseData is the JSON of an answer: its SSE data lines, or its lines that
// open an object when it is plain JSON.
func sseData(raw []byte) string {
	var keep []string
	for _, l := range strings.Split(string(raw), "\n") {
		l = strings.TrimRight(l, "\r")
		if d, ok := strings.CutPrefix(l, "data: "); ok {
			keep = append(keep, d)
		} else if strings.HasPrefix(l, "{") {
			keep = append(keep, l)
		}
	}
	return strings.Join(keep, "\n")
}

// toolText is a tools/call answer's text: the first content's, or
// "ERROR: ..." for a JSON-RPC error or a tool error.
func toolText(answer string) string {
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
		return answer
	}
	text := ""
	if len(a.Result.Content) > 0 {
		text = a.Result.Content[0].Text
	}
	switch {
	case a.Error != nil:
		return "ERROR: " + a.Error.Message
	case a.Result.IsError:
		return "ERROR: " + text
	}
	return text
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
