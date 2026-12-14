package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// dashSessionStep signs a token in to a dashboard the way its sign-in page
// does (lib.sh dash_token_login): POST URL/auth/token with the dashboard's
// own Origin, and {"link": true} as the NOTES sign-in link posts. Saves the
// session cookie's value.
//
//	dashSession: {url: "http://127.0.0.1:${PORT}", token: "${TOKEN}", link: true}
//	save: SESSION
type dashSessionStep struct {
	URL   string `yaml:"url"`
	Token string `yaml:"token"`
	Link  bool   `yaml:"link,omitempty"`
}

func init() { register("dashSession", func() Typed { return &dashSessionStep{} }) }

func (d *dashSessionStep) Validate() []error {
	if d.URL == "" || d.Token == "" {
		return []error{errors.New("dashSession needs the dashboard's url and a token")}
	}
	return nil
}

func (d *dashSessionStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{d.URL, d.Token})
	if err != nil {
		return err
	}
	body := map[string]any{"token": f[1]}
	if d.Link {
		body["link"] = true
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f[0]+"/auth/token", strings.NewReader(string(b)))
	if err != nil {
		return err
	}
	req.Header.Set("Origin", f[0])
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.http.Do(req)
	if err != nil {
		return fail("the token signs in to %s", err.Error(), f[0])
	}
	defer func() { _ = resp.Body.Close() }()
	for _, c := range resp.Cookies() {
		if c.Name == "__Host-pacto-session" && c.Value != "" {
			return r.save(s, a.Save, Result{Stdout: c.Value})
		}
	}
	answer, _ := io.ReadAll(resp.Body)
	return fail("the token signs in to %s", fmt.Sprintf("HTTP %d %s", resp.StatusCode, answer), f[0])
}

// mcpCallStep calls one MCP tool (lib.sh mcp_tool): a stateless JSON-RPC
// tools/call to URL, with Token as the bearer when given; its output is
// the tool's text answer, and a refusal (a JSON-RPC error or an isError
// result) is a failed exit printing "ERROR: <text>". The action's expect
// and save read it; Timeout calls again every 3s until the expect holds.
//
//	mcpCall: {url: "${MCP}", token: "${TOKEN}", tool: pacto_fleet_overview, args: '{}'}
//	expect: {json: [...]}
type mcpCallStep struct {
	URL     string   `yaml:"url"`
	Token   string   `yaml:"token,omitempty"`
	Tool    string   `yaml:"tool"`
	Args    string   `yaml:"args,omitempty"`
	Timeout Duration `yaml:"timeout,omitempty"`
}

func init() { register("mcpCall", func() Typed { return &mcpCallStep{} }) }

func (m *mcpCallStep) Validate() []error {
	if m.URL == "" || m.Tool == "" {
		return []error{errors.New("mcpCall needs the endpoint url and a tool")}
	}
	return nil
}

func (m *mcpCallStep) Run(ctx context.Context, r *Runner, s *scope, a Action) error {
	f, err := s.expandAll([]string{m.URL, m.Token, m.Tool, orDefault(m.Args, "{}")})
	if err != nil {
		return err
	}
	if !json.Valid([]byte(f[3])) {
		return fmt.Errorf("the arguments of %s are no JSON: %s", f[2], f[3])
	}
	var res Result
	call := func() (bool, string, error) {
		res = r.mcpTool(ctx, f[0], f[1], f[2], f[3])
		err := expectIn(s, a.Expect, res)
		return err == nil, res.combined(), err
	}
	if m.Timeout == 0 {
		_, _, _ = call()
	} else if err := r.poll(ctx, time.Duration(m.Timeout), 3*time.Second, "the answer of "+f[2]+" holds", call); err != nil && !isClaim(err) {
		return err
	}
	return r.finish(s, a, res)
}

// mcpTool is one tools/call's text answer.
func (r *Runner) mcpTool(ctx context.Context, url, token, tool, args string) Result {
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":` + quoteJSON(tool) + `,"arguments":` + args + `}}`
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
	raw, _ := io.ReadAll(resp.Body)
	var answer struct {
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
	if json.Unmarshal([]byte(rpcJSON(string(raw))), &answer) != nil {
		return Result{Exit: 1, Stderr: fmt.Sprintf("HTTP %d, no JSON-RPC answer: %s", resp.StatusCode, raw)}
	}
	text := ""
	if len(answer.Result.Content) > 0 {
		text = answer.Result.Content[0].Text
	}
	switch {
	case answer.Error != nil:
		return Result{Exit: 1, Stdout: "ERROR: " + answer.Error.Message}
	case answer.Result.IsError:
		return Result{Exit: 1, Stdout: "ERROR: " + text}
	}
	return Result{Stdout: text}
}

// rpcJSON is the JSON-RPC message of an answer: an SSE stream's data line,
// or the body itself.
func rpcJSON(body string) string {
	sc := bufio.NewScanner(strings.NewReader(body))
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		if d, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
			return d
		}
	}
	return body
}

func quoteJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
