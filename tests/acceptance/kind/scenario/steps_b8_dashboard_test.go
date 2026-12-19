package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestDashSession(t *testing.T) {
	var got map[string]any
	var origin string
	srv := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = map[string]any{}
		_ = json.Unmarshal(b, &got)
		origin = r.Header.Get("Origin")
		if got["token"] == "good" {
			http.SetCookie(w, &http.Cookie{Name: "other", Value: "x"})
			http.SetCookie(w, &http.Cookie{Name: "__Host-pacto-session", Value: "s3ss10n", Secure: true})
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("bad token"))
	})
	tr := newRawRunner(t, steps("      - dashSession: {url: 'http://${LREG}', token: good, link: true}\n        save: SESSION\n      - pass: ${SESSION}\n"), &fake{}, srv)
	if fl := tr.failure(t); fl != nil || !strings.Contains(tr.out.String(), "PASS: s3ss10n") || got["link"] != true || origin != "http://"+tr.vars.saved["LREG"] {
		t.Fatalf("%v %v %s %s", fl, got, origin, tr.out.String())
	}
	for name, tc := range map[string]struct{ actions, want string }{
		"refused": {"      - dashSession: {url: 'http://${LREG}', token: bad}\n", "the token signs in to http://"},
		"expand":  {"      - dashSession: {url: '${NOPE}', token: t}\n", "undefined variable NOPE"},
		"request": {"      - dashSession: {url: \"http://a\\x7f\", token: t}\n", "invalid control character"},
		"dial":    {"      - dashSession: {url: 'http://127.0.0.1:1', token: t}\n", "the token signs in to http://127.0.0.1:1: got"},
	} {
		t.Run(name, func(t *testing.T) {
			if fl := newRawRunner(t, steps(tc.actions), &fake{}, srv).failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
	if fl := newRawRunner(t, steps("      - dashSession: {url: 'http://${LREG}', token: bad}\n"), &fake{}, srv).failure(t); fl == nil || !strings.Contains(fl.Error(), "HTTP 401 bad token") || got["link"] != nil {
		t.Errorf("%v %v", fl, got)
	}
	if _, err := Load(writeScenario(t, t.TempDir(), "s.yaml", steps("      - dashSession: {url: u}\n"))); err == nil || !strings.Contains(err.Error(), "needs the dashboard's url and a token") {
		t.Errorf("Load: %v", err)
	}
}

// mcpServer answers each tool the MCP tests call, counting calls and
// keeping the last bearer.
func mcpServer(calls *int, auth *string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		*calls++
		*auth = r.Header.Get("Authorization")
		var req struct {
			Params struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			} `json:"params"`
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &req)
		switch req.Params.Name {
		case "sse":
			_, _ = w.Write([]byte("event: message\ndata: {\"result\":{\"content\":[{\"text\":\"{\\\"n\\\":" + string(req.Params.Arguments[len(req.Params.Arguments)-2:len(req.Params.Arguments)-1]) + "}\"}]}}\n\n"))
		case "slow":
			text := `{\"ready\":false}`
			if *calls > 2 {
				text = `{\"ready\":true}`
			}
			_, _ = w.Write([]byte(`{"result":{"content":[{"text":"` + text + `"}]}}`))
		case "rpcerror":
			_, _ = w.Write([]byte(`{"error":{"message":"no such tool"}}`))
		case "iserror":
			_, _ = w.Write([]byte(`{"result":{"isError":true,"content":[{"text":"NotPermitted"}]}}`))
		case "empty":
			_, _ = w.Write([]byte(`{"result":{}}`))
		default:
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("unauthorized"))
		}
	}
}

func TestMCPCall(t *testing.T) {
	calls := 0
	var auth string
	srv := mcpServer(&calls, &auth)
	tr := newRawRunner(t, steps(`      - mcpCall: {url: 'http://${LREG}/mcp', token: tok, tool: sse, args: '{"x":7}'}
        expect: {json: [{path: "{.n}", equals: "7"}]}
        save: {var: N, path: "{.n}"}
      - mcpCall: {url: 'http://${LREG}/mcp', tool: slow, timeout: 30s}
        expect: {json: [{path: "{.ready}", equals: "true"}]}
      - mcpCall: {url: 'http://${LREG}/mcp', tool: empty}
        expect: {equals: ""}
      - pass: n=${N}
`), &fake{}, srv)
	if fl := tr.failure(t); fl != nil || !strings.Contains(tr.out.String(), "PASS: n=7") || auth != "" || calls != 4 {
		t.Fatalf("%v %d %q %s", fl, calls, auth, tr.out.String())
	}
	for name, tc := range map[string]struct{ actions, want string }{
		"rpc error": {"      - mcpCall: {url: 'http://${LREG}', token: t, tool: rpcerror}\n", "got exit 1: ERROR: no such tool"},
		"is error":  {"      - mcpCall: {url: 'http://${LREG}', tool: iserror}\n", "ERROR: NotPermitted"},
		"status":    {"      - mcpCall: {url: 'http://${LREG}', tool: nope}\n", "HTTP 401, no JSON-RPC answer: unauthorized"},
		"timeout":   {"      - mcpCall: {url: 'http://${LREG}', tool: iserror, timeout: 6s}\n", "ERROR: NotPermitted"},
		"poll err":  {"      - mcpCall: {url: 'http://${LREG}', tool: slow, timeout: 6s}\n        expect: {equals: '${NOPE}'}\n", "undefined variable NOPE"},
		"args":      {"      - mcpCall: {url: u, tool: t, args: '{'}\n", "the arguments of t are no JSON"},
		"expand":    {"      - mcpCall: {url: '${NOPE}', tool: t}\n", "undefined variable NOPE"},
		"request":   {"      - mcpCall: {url: \"http://a\\x7f\", tool: t}\n", "invalid control character"},
		"dial":      {"      - mcpCall: {url: 'http://127.0.0.1:1', tool: t}\n", "connection refused"},
	} {
		t.Run(name, func(t *testing.T) {
			if fl := newRawRunner(t, steps(tc.actions), &fake{}, srv).failure(t); fl == nil || !strings.Contains(fl.Error(), tc.want) {
				t.Fatalf("%v, want %q", fl, tc.want)
			}
		})
	}
	if _, err := Load(writeScenario(t, t.TempDir(), "s.yaml", steps("      - mcpCall: {url: u, token: t, tool: rpcerror}\n        expect: {exit: any}\n"))); err != nil {
		t.Fatal(err)
	}
	if fl := newRawRunner(t, steps("      - mcpCall: {url: 'http://${LREG}', token: t, tool: rpcerror}\n        expect: {exit: any}\n"), &fake{}, srv).failure(t); fl != nil || auth != "Bearer t" {
		t.Errorf("%v auth %q", fl, auth)
	}
	if _, err := Load(writeScenario(t, t.TempDir(), "s.yaml", steps("      - mcpCall: {url: u}\n"))); err == nil || !strings.Contains(err.Error(), "exactly one of method, tool, initialize or listen") {
		t.Errorf("Load: %v", err)
	}
}
