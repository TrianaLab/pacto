package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/tests/acceptance/agentmcp"
)

const fakeInstructions = "Pacto fleet server: read before you write."

// fakeServer is an in-memory MCP server with instructions and three tools:
// search answers with text and structured content, slow_fail sleeps then
// fails, refuse answers with a refusal. It records the client name.
type fakeServer struct {
	mu     sync.Mutex
	client string
}

func (f *fakeServer) seen() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.client
}

func connectFake(t *testing.T) (*agentmcp.Session, *fakeServer) {
	t.Helper()
	f := &fakeServer{}
	s := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "fake", Version: "1"}, &mcpsdk.ServerOptions{Instructions: fakeInstructions})
	obj := map[string]any{"type": "object", "properties": map[string]any{"q": map[string]any{"type": "string"}}, "required": []any{"q"}}
	add := func(name string, res func() *mcpsdk.CallToolResult) {
		s.AddTool(&mcpsdk.Tool{Name: name, Description: name + " tool", InputSchema: obj},
			func(_ context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
				f.mu.Lock()
				f.client = req.Session.InitializeParams().ClientInfo.Name
				f.mu.Unlock()
				return res(), nil
			})
	}
	// Added out of order: the request lists them sorted.
	add("search", func() *mcpsdk.CallToolResult {
		return &mcpsdk.CallToolResult{Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: "found reports"}},
			StructuredContent: map[string]any{"entity": "reports"}}
	})
	add("refuse", func() *mcpsdk.CallToolResult {
		return &mcpsdk.CallToolResult{IsError: true, Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: "ParameterOutOfRange: storageGB"}}}
	})
	add("slow_fail", func() *mcpsdk.CallToolResult {
		time.Sleep(30 * time.Millisecond)
		return &mcpsdk.CallToolResult{IsError: true, Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: "failed"}}}
	})
	s.AddPrompt(&mcpsdk.Prompt{Name: "pacto_promote"}, func(context.Context, *mcpsdk.GetPromptRequest) (*mcpsdk.GetPromptResult, error) {
		return &mcpsdk.GetPromptResult{Messages: []*mcpsdk.PromptMessage{{Role: "user",
			Content: &mcpsdk.TextContent{Text: "Call pacto_delivery_plan, then pacto_delivery_propose."}}}}, nil
	})
	ct, st := mcpsdk.NewInMemoryTransports()
	if _, err := s.Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	sess, err := agentmcp.Connect(t.Context(), ct, clientName, agentmcp.Budgets{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sess.Close() })
	return sess, f
}

// msg is a model response as JSON: its stop reason, usage and blocks.
func msg(stop string, in, out int, blocks ...string) string {
	return fmt.Sprintf(`{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","stop_reason":%q,`+
		`"usage":{"input_tokens":%d,"output_tokens":%d,"cache_read_input_tokens":5,"cache_creation_input_tokens":7},"content":[%s]}`,
		stop, in, out, strings.Join(blocks, ","))
}

func textBlock(s string) string {
	b, _ := json.Marshal(s)
	return `{"type":"text","text":` + string(b) + `}`
}

func useBlock(id, tool string) string {
	return fmt.Sprintf(`{"type":"tool_use","id":%q,"name":%q,"input":{"q":"x"}}`, id, tool)
}

// scriptedModel answers each turn with the next scripted response (the
// last one repeats) and keeps every request.
type scriptedModel struct {
	script []string
	reqs   []anthropic.MessageNewParams
}

func (s *scriptedModel) turn(_ context.Context, p anthropic.MessageNewParams) (*anthropic.Message, error) {
	s.reqs = append(s.reqs, p)
	body := s.script[min(len(s.reqs), len(s.script))-1]
	var m anthropic.Message
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func testTaskSet() *TaskSet {
	return &TaskSet{Model: "claude-opus-5-5", Effort: "high", MaxTokensPerTurn: 16000, MaxCallsPerTask: 40,
		MaxTokensPerTask: 400000, TaskTimeout: Duration(time.Minute)}
}

var testTask = Task{ID: "investigate", Text: "Why does reports have attention?"}

func runScripted(t *testing.T, ts *TaskSet, script ...string) (TaskRun, *scriptedModel, string) {
	t.Helper()
	sess, _ := connectFake(t)
	m := &scriptedModel{script: script}
	var w bytes.Buffer
	run, err := runTask(t.Context(), m, sess, ts, testTask, &w)
	if err != nil {
		t.Fatal(err)
	}
	return run, m, w.String()
}

// fakeAPI is the Messages API behind httptest: it answers with script and
// keeps each request's body and API key.
type fakeAPI struct {
	mu     sync.Mutex
	bodies []map[string]any
	keys   []string
	betas  []string
}

func newFakeAPI(t *testing.T, script ...string) (*fakeAPI, *anthropicModel) {
	t.Helper()
	f := &fakeAPI{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		f.mu.Lock()
		f.bodies = append(f.bodies, body)
		f.keys = append(f.keys, r.Header.Get("Authorization"))
		f.betas = append(f.betas, r.Header.Get("Anthropic-Beta"))
		n := min(len(f.bodies), len(script))
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, script[n-1])
	}))
	t.Cleanup(srv.Close)
	return f, newAnthropicModel(option.WithBaseURL(srv.URL), option.WithAPIKey("sk-ant-test-secret"), option.WithMaxRetries(0))
}

func toolNames(p anthropic.MessageNewParams) []string {
	var names []string
	for _, tool := range p.Tools {
		names = append(names, tool.OfTool.Name)
	}
	return names
}

func TestLoopExposesOnlyMCPTools(t *testing.T) {
	_, m, _ := runScripted(t, testTaskSet(), msg("end_turn", 10, 10, textBlock("done")))
	if got := toolNames(m.reqs[0]); !slices.Equal(got, []string{"refuse", "search", "slow_fail"}) {
		t.Fatalf("tools = %v", got)
	}
	for _, tool := range m.reqs[0].Tools {
		if tool.OfTool == nil || tool.OfTool.Description.Value != tool.OfTool.Name+" tool" || tool.OfTool.InputSchema.Required[0] != "q" {
			t.Fatalf("tool %+v", tool)
		}
	}
	// On the wire: exactly the three tools, none of them a server or client-defined built-in.
	api, am := newFakeAPI(t, msg("end_turn", 1, 1, textBlock("done")))
	sess, _ := connectFake(t)
	if _, err := runTask(t.Context(), am, sess, testTaskSet(), testTask, io.Discard); err != nil {
		t.Fatal(err)
	}
	tools, _ := api.bodies[0]["tools"].([]any)
	if len(tools) != 3 {
		t.Fatalf("wire tools %v", tools)
	}
	for _, tool := range tools {
		if typ, ok := tool.(map[string]any)["type"]; ok && typ != "custom" {
			t.Fatalf("a non-MCP tool reached the model: %v", tool)
		}
	}
}

func TestSystemPromptIsInstructionsPlusFixedText(t *testing.T) {
	_, m, _ := runScripted(t, testTaskSet(), msg("end_turn", 10, 10, textBlock("done")))
	p := m.reqs[0]
	prompt := "\n\n# Prompt pacto_promote\n\nCall pacto_delivery_plan, then pacto_delivery_propose."
	if len(p.System) != 1 || p.System[0].Text != fakeInstructions+"\n\n"+evalParagraph+prompt {
		t.Fatalf("system = %+v", p.System)
	}
	raw, _ := json.Marshal(p.Messages)
	if want := `[{"content":[{"text":"` + testTask.Text + `","type":"text"}],"role":"user"}]`; string(raw) != want {
		t.Fatalf("the user message is the task text only: %s", raw)
	}
}

func TestRequestIsPinned(t *testing.T) {
	api, am := newFakeAPI(t, msg("end_turn", 1, 1, textBlock("done")))
	sess, _ := connectFake(t)
	if _, err := runTask(t.Context(), am, sess, testTaskSet(), testTask, io.Discard); err != nil {
		t.Fatal(err)
	}
	b := api.bodies[0]
	oc, _ := b["output_config"].(map[string]any)
	cc, _ := b["cache_control"].(map[string]any)
	if b["model"] != "claude-opus-5-5" || b["max_tokens"] != float64(16000) || oc["effort"] != "high" || cc["type"] != "ephemeral" {
		t.Fatalf("body %v", b)
	}
	for _, k := range []string{"thinking", "temperature", "top_p", "top_k", "fallbacks", "stream"} {
		if _, ok := b[k]; ok {
			t.Fatalf("the request sets %s: %v", k, b)
		}
	}
	if api.betas[0] != "" {
		t.Fatalf("beta header %q", api.betas[0])
	}
}

func TestAnthropicModelSendsKeyAndParsesMessage(t *testing.T) {
	api, am := newFakeAPI(t, msg("tool_use", 3, 4, textBlock("looking"), useBlock("t1", "search")))
	resp, err := am.turn(t.Context(), requestParams(testTaskSet(), "s", nil,
		[]anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock("hi"))}))
	if err != nil {
		t.Fatal(err)
	}
	if api.keys[0] != "Bearer sk-ant-test-secret" {
		t.Fatalf("key %q", api.keys[0])
	}
	if resp.StopReason != anthropic.StopReasonToolUse || resp.Usage.InputTokens != 3 || len(resp.Content) != 2 {
		t.Fatalf("%+v", resp)
	}
	if use, ok := resp.Content[1].AsAny().(anthropic.ToolUseBlock); !ok || use.Name != "search" {
		t.Fatalf("%+v", resp.Content[1])
	}
}

func TestLoopRecordsCallsAndTokens(t *testing.T) {
	run, _, _ := runScripted(t, testTaskSet(),
		msg("tool_use", 100, 20, useBlock("t1", "search")),
		msg("end_turn", 200, 30, textBlock("done")))
	if run.Stop != stopEndTurn || len(run.Calls) != 1 {
		t.Fatalf("%+v", run)
	}
	c := run.Calls[0]
	if c.Tool != "search" || c.IsError || c.ArgsBytes == 0 || c.AnswerBytes != len(c.ServerText) ||
		!strings.Contains(c.ServerText, "found reports") || !strings.Contains(c.ServerText, `"entity":"reports"`) {
		t.Fatalf("%+v", c)
	}
	if got := [4]int64{run.InputTokens, run.OutputTokens, run.CacheReadTokens, run.CacheWriteTokens}; got != [4]int64{300, 50, 10, 14} {
		t.Fatalf("tokens %v", got)
	}
	if run.ID != testTask.ID || run.Start.IsZero() || run.End.Before(run.Start) {
		t.Fatalf("%+v", run)
	}
}

func TestContextTimeIsFirstNonErrorResult(t *testing.T) {
	run, _, _ := runScripted(t, testTaskSet(),
		msg("tool_use", 1, 1, useBlock("t1", "slow_fail")),
		msg("tool_use", 1, 1, useBlock("t2", "search")),
		msg("end_turn", 1, 1, textBlock("done")))
	if run.ContextAt < 30*time.Millisecond || run.ContextAt > run.End.Sub(run.Start) {
		t.Fatalf("context at %v", run.ContextAt)
	}
	failed, _, _ := runScripted(t, testTaskSet(),
		msg("tool_use", 1, 1, useBlock("t1", "refuse")),
		msg("end_turn", 1, 1, textBlock("done")))
	if failed.ContextAt != 0 {
		t.Fatalf("only error results: context at %v", failed.ContextAt)
	}
}

func TestParallelToolResultsInOneMessage(t *testing.T) {
	_, m, _ := runScripted(t, testTaskSet(),
		msg("tool_use", 1, 1, useBlock("t1", "search"), useBlock("t2", "refuse")),
		msg("end_turn", 1, 1, textBlock("done")))
	last := m.reqs[1].Messages[2].OfUser
	if last == nil || len(last.Content) != 2 ||
		last.Content[0].OfToolResult.ToolUseID != "t1" || last.Content[1].OfToolResult.ToolUseID != "t2" {
		t.Fatalf("%+v", last)
	}
}

func TestToolErrorReturnsIsError(t *testing.T) {
	run, m, _ := runScripted(t, testTaskSet(),
		msg("tool_use", 1, 1, useBlock("t1", "refuse"), useBlock("t2", "no_such_tool")),
		msg("end_turn", 1, 1, textBlock("done")))
	res := m.reqs[1].Messages[2].OfUser.Content
	if !res[0].OfToolResult.IsError.Value || !res[1].OfToolResult.IsError.Value {
		t.Fatalf("%+v", res)
	}
	if !run.Calls[0].IsError || !strings.Contains(run.Calls[0].ServerText, "ParameterOutOfRange") || !run.Calls[1].IsError {
		t.Fatalf("%+v", run.Calls)
	}
}

func TestLoopStopsAtCallCap(t *testing.T) {
	ts := testTaskSet()
	ts.MaxCallsPerTask = 2
	run, m, _ := runScripted(t, ts, msg("tool_use", 1, 1, useBlock("t1", "search")))
	if run.Stop != stopCallCap || len(run.Calls) != 2 || len(m.reqs) != 3 {
		t.Fatalf("stop %q calls %d requests %d", run.Stop, len(run.Calls), len(m.reqs))
	}
}

func TestLoopStopsAtTokenCap(t *testing.T) {
	ts := testTaskSet()
	ts.MaxTokensPerTask = 100
	run, m, _ := runScripted(t, ts, msg("tool_use", 80, 30, useBlock("t1", "search")))
	if run.Stop != stopTokenCap || len(run.Calls) != 0 || len(m.reqs) != 1 {
		t.Fatalf("stop %q calls %d requests %d", run.Stop, len(run.Calls), len(m.reqs))
	}
}

func TestModelRefusalIsError(t *testing.T) {
	run, _, _ := runScripted(t, testTaskSet(), msg("refusal", 1, 0))
	if run.Stop != stopRefusal {
		t.Fatalf("stop %q", run.Stop)
	}
}

func TestTranscriptKeepsEveryTurn(t *testing.T) {
	_, _, out := runScripted(t, testTaskSet(),
		msg("tool_use", 1, 1, useBlock("t1", "search"), useBlock("t2", "refuse")),
		msg("end_turn", 1, 1, textBlock("done\nRESULT: {\"outcome\":\"done\"}")))
	kinds := map[string]int{}
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		var ev transcriptEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatalf("%v: %s", err, line)
		}
		if ev.Task != testTask.ID || ev.At.IsZero() {
			t.Fatalf("%+v", ev)
		}
		kinds[ev.Kind]++
	}
	if kinds["request"] != 2 || kinds["response"] != 2 || kinds["tool_call"] != 2 || kinds["tool_result"] != 2 {
		t.Fatalf("%v", kinds)
	}
	if !strings.Contains(out, fakeInstructions) || !strings.Contains(out, "ParameterOutOfRange") || !strings.Contains(out, "RESULT:") {
		t.Fatalf("transcript misses the system prompt, a server answer or the closing text:\n%s", out)
	}
}

func TestTranscriptRedactsSecrets(t *testing.T) {
	var w bytes.Buffer
	data, _ := json.Marshal(map[string]string{"auth": "Bearer abc.def-123", "key": "sk-ant-api03-XyZ_9",
		"jwt": "eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJ4In0.c2ln"})
	if err := writeTurn(&w, transcriptEvent{Task: "x", Kind: "request", Data: data}); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"abc.def-123", "sk-ant-api03", "eyJhbGci"} {
		if strings.Contains(w.String(), s) {
			t.Fatalf("%q written: %s", s, w.String())
		}
	}
	// A whole run over the real client never writes the API key.
	_, am := newFakeAPI(t, msg("end_turn", 1, 1, textBlock("done")))
	sess, _ := connectFake(t)
	var run bytes.Buffer
	if _, err := runTask(t.Context(), am, sess, testTaskSet(), testTask, &run); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(run.String(), "sk-ant-test-secret") {
		t.Fatal("the API key reached the transcript")
	}
}

func TestParseResultLine(t *testing.T) {
	for _, c := range []struct {
		text string
		want *ResultLine
	}{
		{"no line", nil},
		{"RESULT: not json", nil},
		{"done\nRESULT: {\"outcome\":\"refused\",\"code\":\"ParameterOutOfRange\"}", &ResultLine{Outcome: "refused", Code: "ParameterOutOfRange"}},
		{"RESULT: {\"outcome\":\"failed\"}\nlater\n`RESULT: {\"outcome\":\"done\",\"answer\":\"reports: X\"}`",
			&ResultLine{Outcome: "done", Answer: "reports: X"}},
	} {
		got := parseResultLine(c.text)
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("%q: got %+v want %+v", c.text, got, c.want)
		}
	}
}

func TestClaimReadFromTheLastText(t *testing.T) {
	run, _, _ := runScripted(t, testTaskSet(),
		msg("end_turn", 1, 1, textBlock("RESULT: {\"outcome\":\"waiting\",\"code\":\"DestructiveNeedsPerson\"}")))
	if run.Claim == nil || run.Claim.Outcome != "waiting" || run.Claim.Code != "DestructiveNeedsPerson" {
		t.Fatalf("%+v", run.Claim)
	}
}

func TestClientInfoNamesTheEval(t *testing.T) {
	sess, f := connectFake(t)
	if _, err := runTask(t.Context(), &scriptedModel{script: []string{
		msg("tool_use", 1, 1, useBlock("t1", "search")), msg("end_turn", 1, 1, textBlock("done")),
	}}, sess, testTaskSet(), testTask, io.Discard); err != nil {
		t.Fatal(err)
	}
	if f.seen() != "pacto-agent-eval" {
		t.Fatalf("client %q", f.seen())
	}
	// Version: Connect pins it to e2e.
	if v := sessVersion(t); v != "e2e" {
		t.Fatalf("version %q", v)
	}
}

// sessVersion is the clientInfo version a server sees from agentmcp.Connect.
func sessVersion(t *testing.T) string {
	t.Helper()
	got := make(chan string, 1)
	s := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "v", Version: "1"}, nil)
	s.AddTool(&mcpsdk.Tool{Name: "v", InputSchema: map[string]any{"type": "object"}},
		func(_ context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
			got <- req.Session.InitializeParams().ClientInfo.Version
			return &mcpsdk.CallToolResult{}, nil
		})
	ct, st := mcpsdk.NewInMemoryTransports()
	if _, err := s.Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	sess, err := agentmcp.Connect(t.Context(), ct, clientName, agentmcp.Budgets{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sess.Close() }()
	if _, err := sess.CallRaw(t.Context(), "v", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	return <-got
}

// TestBriefsNameThePrincipal: both briefs, the SDK runner's system prompt
// and RUN.md's subagent brief, name the person the agent acts for in the
// same words, so every write can carry on_behalf_of, and point at the
// server's prompts in the same words (RUN.md with mcpcall's prompt command).
func TestBriefsNameThePrincipal(t *testing.T) {
	kit, err := os.ReadFile("RUN.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(evalParagraph, "You act on behalf of "+principalBrief+".") ||
		!strings.Contains(string(kit), "You act on behalf of "+principalBrief+".") {
		t.Fatalf("a brief does not name %q", principalBrief)
	}
	if !strings.Contains(evalParagraph, promptsBrief) || !strings.Contains(string(kit), promptsBrief) ||
		!strings.Contains(string(kit), "-task <ALIAS> prompt <name>") {
		t.Fatalf("a brief does not point at the prompts with %q (RUN.md with mcpcall prompt)", promptsBrief)
	}
}

// TestPatternCountsUnconditionalSteps: the grader requires a prompt's
// unconditional steps alone. A create on a draft server whose provision
// waits for a person (required false, with when) is on pattern once the
// agent finds the offering and stops at the draft; skipping a required step
// is not.
func TestPatternCountsUnconditionalSteps(t *testing.T) {
	s := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "fake", Version: "1"}, nil)
	s.AddPrompt(&mcpsdk.Prompt{Name: "pacto_create_infrastructure"}, func(context.Context, *mcpsdk.GetPromptRequest) (*mcpsdk.GetPromptResult, error) {
		published := "the revision that uses the offering is published"
		return &mcpsdk.GetPromptResult{Meta: mcpsdk.Meta{agentmcp.StepsMeta: []map[string]any{
			{"step": 1, "tool": "pacto_fleet_entities", "required": true},
			{"step": 2, "tool": "pacto_block_plan", "required": false, "when": "the contract does not already use the offering"},
			{"step": 3, "tool": "pacto_delivery_operation_plan", "required": false, "when": published},
			{"step": 4, "tool": "pacto_impact", "required": false, "when": published},
			{"step": 6, "tool": "pacto_delivery_operation_propose", "required": false, "when": published},
		}}, Messages: []*mcpsdk.PromptMessage{{Role: "user", Content: &mcpsdk.TextContent{Text: "Create"}}}}, nil
	})
	ct, st := mcpsdk.NewInMemoryTransports()
	if _, err := s.Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	sess, err := agentmcp.Connect(t.Context(), ct, clientName, agentmcp.Budgets{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sess.Close() })
	flow, err := sess.FlowSteps(t.Context(), "pacto_create_infrastructure", nil)
	steps := flow.Required
	if err != nil || !slices.Equal(steps, []string{"pacto_fleet_entities"}) {
		t.Fatalf("required steps %v, %v", steps, err)
	}
	if !onPattern(runWith(Call{Tool: "pacto_fleet_entities"}, Call{Tool: "pacto_block_plan"}), steps) {
		t.Error("a create that stops at the draft is off pattern")
	}
	if onPattern(runWith(Call{Tool: "pacto_block_plan"}), steps) {
		t.Error("a create that never found the offering is on pattern")
	}
}
