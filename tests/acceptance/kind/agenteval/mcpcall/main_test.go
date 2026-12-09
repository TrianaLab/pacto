package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/tests/acceptance/kind/agenteval/transcript"
)

// fakeMCP serves two tools and a prompt over streamable HTTP and records the
// token and client name of each call.
func fakeMCP(t *testing.T) (url string, seen *[]string) {
	t.Helper()
	var got []string
	s := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "fake", Version: "1"}, &mcpsdk.ServerOptions{Instructions: "fake instructions"})
	obj := map[string]any{"type": "object", "properties": map[string]any{"q": map[string]any{"type": "string"}}}
	s.AddTool(&mcpsdk.Tool{Name: "search", Description: "search tool. It reads names.\nIt searches the fleet by name.", InputSchema: obj},
		func(_ context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
			got = append(got, req.Session.InitializeParams().ClientInfo.Name+" "+string(req.Params.Arguments))
			return &mcpsdk.CallToolResult{Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: "found reports"}}}, nil
		})
	s.AddTool(&mcpsdk.Tool{Name: "refuse", Description: "refuse tool", InputSchema: obj},
		func(context.Context, *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
			return &mcpsdk.CallToolResult{IsError: true, Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: "ParameterOutOfRange: storageGB"}}}, nil
		})
	s.AddPrompt(&mcpsdk.Prompt{Name: "pacto_promote", Description: "promote prompt"},
		func(context.Context, *mcpsdk.GetPromptRequest) (*mcpsdk.GetPromptResult, error) {
			return &mcpsdk.GetPromptResult{Messages: []*mcpsdk.PromptMessage{{Role: "user", Content: &mcpsdk.TextContent{Text: "1. Plan with search."}}}}, nil
		})
	s.AddResource(&mcpsdk.Resource{URI: "pacto://agent-context", Name: "agent context"},
		func(context.Context, *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
			return &mcpsdk.ReadResourceResult{Contents: []*mcpsdk.ResourceContents{{URI: "pacto://agent-context", Text: "you act for alice"}}}, nil
		})
	h := mcpsdk.NewStreamableHTTPHandler(func(r *http.Request) *mcpsdk.Server {
		got = append(got, r.Header.Get("Authorization"))
		return s
	}, nil)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL, &got
}

func envFile(t *testing.T, url string) (env, dir string) {
	t.Helper()
	dir = t.TempDir()
	tok := filepath.Join(dir, "agent.token")
	_ = os.WriteFile(tok, []byte("tok-1\n"), 0o600)
	env = filepath.Join(dir, "agent.env")
	_ = os.WriteFile(env, []byte("# the eval\nMCP_URL="+url+"\nAGENT_TOKEN_FILE="+tok+"\nTRANSCRIPTS="+filepath.Join(dir, "transcripts")+"\n"), 0o600)
	return env, filepath.Join(dir, "transcripts")
}

// TestListPrintsInstructionsPromptsThenAToolIndex: list puts the server's
// instructions first, the prompts next and one line per tool last, its
// description's first sentence and no schema (run 7's 48 KB list came back
// as a 2 KB preview, run 8's as a file the agent read); --schemas and tool
// print the schemas.
func TestListPrintsInstructionsPromptsThenAToolIndex(t *testing.T) {
	url, _ := fakeMCP(t)
	env, dir := envFile(t, url)
	got, code, stderr := runCmd(t, env, "list")
	if code != 0 {
		t.Fatalf("code %d, stderr %s", code, stderr)
	}
	checkListIndex(t, got)
	if got, code, _ := runCmd(t, env, "list", "--schemas"); code != 0 || !containsAll(got, `"properties"`, "It searches the fleet", "## refuse") {
		t.Fatalf("list --schemas: code %d, stdout %s", code, got)
	}
	if got, code, _ := runCmd(t, env, "tool", "search"); code != 0 || !containsAll(got, "## search", `"properties"`) || strings.Contains(got, "refuse") {
		t.Fatalf("tool search: code %d, stdout %s", code, got)
	}
	if _, code, _ := runCmd(t, env, "tool", "missing"); code != 2 {
		t.Fatalf("an unknown tool: code %d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "t1.jsonl")); err == nil {
		t.Fatal("list or tool wrote a transcript")
	}
}

// runCmd runs mcpcall for task t1 with env and cmd, and returns its stdout,
// exit code and stderr.
func runCmd(t *testing.T, env string, cmd ...string) (stdout string, code int, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = run(t.Context(), append([]string{"-env", env, "-task", "t1"}, cmd...), &out, &errb, dial)
	return out.String(), code, errb.String()
}

// containsAll reports whether s contains every one of subs.
func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}

// checkListIndex fails t unless got, list's output, is the instructions,
// then the prompts, then one line per tool holding its description's first
// sentence and no schema.
func checkListIndex(t *testing.T, got string) {
	t.Helper()
	at := func(s string) int {
		i := strings.Index(got, s)
		if i < 0 {
			t.Fatalf("list lacks %q:\n%s", s, got)
		}
		return i
	}
	order := []string{"fake instructions", "## pacto_promote", "promote prompt", "- refuse: refuse tool\n", "- search: search tool.\n"}
	for i := 1; i < len(order); i++ {
		if at(order[i-1]) >= at(order[i]) {
			t.Fatalf("list is not instructions, prompts, tool index in order:\n%s", got)
		}
	}
	if strings.Contains(got, `"properties"`) || strings.Contains(got, "It reads names") || strings.Contains(got, "It searches the fleet") {
		t.Fatalf("list prints schemas or more than each tool's first sentence:\n%s", got)
	}
}

func TestResourcePrintsItsText(t *testing.T) {
	url, _ := fakeMCP(t)
	env, dir := envFile(t, url)
	var out, errb bytes.Buffer
	if code := run(t.Context(), []string{"-env", env, "-task", "t1", "resource", "pacto://agent-context"}, &out, &errb, dial); code != 0 ||
		strings.TrimSpace(out.String()) != "you act for alice" {
		t.Fatalf("code %d, stdout %q, stderr %s", code, out.String(), errb.String())
	}
	if code := run(t.Context(), []string{"-env", env, "-task", "t1", "resource", "pacto://missing"}, &out, &errb, dial); code != 2 {
		t.Fatalf("an unknown resource: code %d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "t1.jsonl")); err == nil {
		t.Fatal("resource wrote a transcript")
	}
}

func TestPromptPrintsItsTextAndRecordsNothing(t *testing.T) {
	url, _ := fakeMCP(t)
	env, dir := envFile(t, url)
	var out, errb bytes.Buffer
	if code := run(t.Context(), []string{"-env", env, "-task", "t1", "prompt", "pacto_promote"}, &out, &errb, dial); code != 0 ||
		strings.TrimSpace(out.String()) != "1. Plan with search." {
		t.Fatalf("code %d, stdout %q, stderr %s", code, out.String(), errb.String())
	}
	if code := run(t.Context(), []string{"-env", env, "-task", "t1", "prompt", "missing"}, &out, &errb, dial); code != 2 {
		t.Fatalf("an unknown prompt: code %d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "t1.jsonl")); err == nil {
		t.Fatal("prompt wrote a transcript")
	}
}

// readBack reads a transcript as the grader does: its events, their kinds
// and the calls of its tool results.
func readBack(t *testing.T, path string) ([]transcript.Event, []string, []transcript.Call) {
	t.Helper()
	evs, err := transcript.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	var calls []transcript.Call
	for _, ev := range evs {
		kinds = append(kinds, ev.Kind)
		if ev.Task != "t1" {
			t.Fatalf("event task %q", ev.Task)
		}
		if ev.Kind != transcript.KindToolResult {
			continue
		}
		var c transcript.Call
		if err := json.Unmarshal(ev.Data, &c); err != nil {
			t.Fatal(err)
		}
		calls = append(calls, c)
	}
	return evs, kinds, calls
}

func TestCallAppendsWhatTheGraderReads(t *testing.T) {
	url, seen := fakeMCP(t)
	env, dir := envFile(t, url)
	var out, errb bytes.Buffer
	if code := run(t.Context(), []string{"-env", env, "-task", "t1", "call", "search", `{"q":"reports"}`}, &out, &errb, dial); code != 0 ||
		strings.TrimSpace(out.String()) != "found reports" {
		t.Fatalf("code %d, stdout %q, stderr %s", code, out.String(), errb.String())
	}
	if code := run(t.Context(), []string{"-env", env, "-task", "t1", "call", "refuse", `{}`}, &out, &errb, dial); code != 1 {
		t.Fatalf("a server error result: code %d", code)
	}
	if code := run(t.Context(), []string{"-env", env, "-task", "t1", "result", `{"outcome":"refused","code":"ParameterOutOfRange"}`}, &out, &errb, dial); code != 0 {
		t.Fatalf("result: code %d, stderr %s", code, errb.String())
	}
	evs, kinds, calls := readBack(t, filepath.Join(dir, "t1.jsonl"))
	if strings.Join(kinds, ",") != "tool_call,tool_result,tool_call,tool_result,result" || evs[2].Turn != 1 {
		t.Fatalf("events %v, turns %d", kinds, evs[2].Turn)
	}
	if calls[0].Tool != "search" || calls[0].IsError || calls[0].ServerText != "found reports" || calls[0].ArgsBytes != len(`{"q":"reports"}`) ||
		!calls[1].IsError || !strings.Contains(calls[1].ServerText, "ParameterOutOfRange") {
		t.Fatalf("calls %+v", calls)
	}
	if !strings.Contains(strings.Join(*seen, "\n"), "Bearer tok-1") || !strings.Contains(strings.Join(*seen, "\n"), clientName+` {"q":"reports"}`) {
		t.Fatalf("the server saw %q", *seen)
	}
}

func TestUsageErrorsRecordNothing(t *testing.T) {
	url, _ := fakeMCP(t)
	env, dir := envFile(t, url)
	var out, errb bytes.Buffer
	for _, args := range [][]string{
		{"-task", "t1", "list"},
		{"-env", env, "list"},
		{"-env", env, "-task", "../x", "list"},
		{"-env", env, "-task", "t1", "call", "search", "not json"},
		{"-env", env, "-task", "t1", "result", "[1]"},
		{"-env", env, "-task", "t1", "frobnicate"},
		{"-env", env, "-task", "t1", "prompt"},
		{"-env", env, "-task", "t1", "tool"},
		{"-env", env, "-task", "t1", "resource"},
		{"-env", env, "-task", "t1", "list", "--verbose"},
		{"-env", filepath.Join(dir, "missing.env"), "-task", "t1", "list"},
	} {
		if code := run(t.Context(), args, &out, &errb, dial); code != 2 {
			t.Fatalf("%v: code %d", args, code)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "t1.jsonl")); err == nil {
		t.Fatal("a usage error wrote a transcript")
	}
}
