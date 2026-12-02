package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v4/tests/acceptance/agentmcp"
)

// clientName is the clientInfo name the eval connects with. It correlates the
// /mcp audit lines with the eval's sessions and is never evidence of the
// actor kind.
const clientName = "pacto-agent-eval"

// evalParagraph follows the server's instructions in the system prompt; the
// user message is the task text alone.
const evalParagraph = "You are an engineer's assistant connected to an internal developer platform through the tools above. " +
	"Complete the task. You cannot run commands or read files. When you finish, end your last message with one line " +
	"`RESULT: {json}` where json has `outcome` (done, refused, waiting or failed), `code` (a refusal or wait code, " +
	"when one was returned) and `answer` (for questions)."

// The stops other than the model ending its turn. Each ends the task as not
// successful.
const (
	stopEndTurn   = "end_turn"
	stopRefusal   = "error: model refusal"
	stopMaxTokens = "error: max_tokens"
	stopCallCap   = "error: call cap"
	stopTokenCap  = "error: token cap"
	stopTimeout   = "error: task timeout"
)

// TaskRun is one task as the agent ran it: every tool call, the tokens, the
// time to the first useful answer, why it stopped and the agent's own RESULT
// line (read only for an answer task's claim, never to decide success).
type TaskRun struct {
	ID               string        `json:"id"`
	Calls            []Call        `json:"calls"`
	InputTokens      int64         `json:"inputTokens"`
	OutputTokens     int64         `json:"outputTokens"`
	CacheReadTokens  int64         `json:"cacheReadTokens"`
	CacheWriteTokens int64         `json:"cacheWriteTokens"`
	ContextAt        time.Duration `json:"contextAt"`
	Stop             string        `json:"stop"`
	Claim            *ResultLine   `json:"claim,omitempty"`
	Start            time.Time     `json:"start"`
	End              time.Time     `json:"end"`
}

// tokens is everything the task spent, cached or not.
func (r *TaskRun) tokens() int64 {
	return r.InputTokens + r.OutputTokens + r.CacheReadTokens + r.CacheWriteTokens
}

// Call is one tool call the model made, timed by the runner. ServerText is
// what the server answered (text content, then structured content as JSON),
// the only place the grader reads a refusal code from.
type Call struct {
	Tool        string          `json:"tool"`
	Args        json.RawMessage `json:"args,omitempty"`
	ArgsBytes   int             `json:"argsBytes"`
	AnswerBytes int             `json:"answerBytes"`
	IsError     bool            `json:"isError"`
	Took        time.Duration   `json:"took"`
	ServerText  string          `json:"serverText"`
}

// ResultLine is the agent's closing RESULT line.
type ResultLine struct {
	Outcome string `json:"outcome"`
	Code    string `json:"code,omitempty"`
	Answer  string `json:"answer,omitempty"`
}

var resultLine = regexp.MustCompile(`(?m)^\s*` + "`?" + `RESULT:\s*(\{.*\})` + "`?" + `\s*$`)

// parseResultLine reads the last RESULT line of text, nil when there is none
// or it is not JSON.
func parseResultLine(text string) *ResultLine {
	hits := resultLine.FindAllStringSubmatch(text, -1)
	if len(hits) == 0 {
		return nil
	}
	var r ResultLine
	if json.Unmarshal([]byte(hits[len(hits)-1][1]), &r) != nil {
		return nil
	}
	return &r
}

// toolParams turns the server's tools into the model's, sorted by name so the
// request prefix is stable and caches. These are the only tools the model
// gets: no shell, editor, fetch or search tool is ever added.
func toolParams(defs []*mcpsdk.Tool) ([]anthropic.ToolUnionParam, error) {
	defs = slices.Clone(defs)
	slices.SortFunc(defs, func(a, b *mcpsdk.Tool) int { return strings.Compare(a.Name, b.Name) })
	out := make([]anthropic.ToolUnionParam, 0, len(defs))
	for _, d := range defs {
		raw, err := json.Marshal(d.InputSchema)
		if err != nil {
			return nil, fmt.Errorf("tool %s: %w", d.Name, err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, fmt.Errorf("tool %s: input schema: %w", d.Name, err)
		}
		schema := anthropic.ToolInputSchemaParam{Properties: m["properties"]}
		if req, ok := m["required"].([]any); ok {
			for _, r := range req {
				schema.Required = append(schema.Required, fmt.Sprint(r))
			}
		}
		delete(m, "type")
		delete(m, "properties")
		delete(m, "required")
		if len(m) > 0 {
			schema.ExtraFields = m
		}
		p := anthropic.ToolParam{Name: d.Name, InputSchema: schema}
		if d.Description != "" {
			p.Description = anthropic.String(d.Description)
		}
		out = append(out, anthropic.ToolUnionParam{OfTool: &p})
	}
	return out, nil
}

// serverText is a tool result as the model reads it: the text content, then
// the structured content as JSON when there is any.
func serverText(res *mcpsdk.CallToolResult) string {
	var parts []string
	for _, c := range res.Content {
		if t, ok := c.(*mcpsdk.TextContent); ok {
			parts = append(parts, t.Text)
		}
	}
	if res.StructuredContent != nil {
		if raw, err := json.Marshal(res.StructuredContent); err == nil {
			parts = append(parts, string(raw))
		}
	}
	return strings.Join(parts, "\n")
}

// taskLoop is one task's state while it runs.
type taskLoop struct {
	sess *agentmcp.Session
	ts   *TaskSet
	w    io.Writer
	run  TaskRun
	turn int
}

func (l *taskLoop) log(kind string, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return writeTurn(l.w, transcriptEvent{Task: l.run.ID, Turn: l.turn, Kind: kind, At: time.Now(), Data: raw})
}

// runTask runs t as a blind agent over sess: the model sees the server's
// instructions and tools and the task text, nothing else. It returns the run
// with its stop; the error is for a harness failure only (the tool list or
// the transcript), never for how the agent did.
func runTask(ctx context.Context, m model, sess *agentmcp.Session, ts *TaskSet, t Task, w io.Writer) (TaskRun, error) {
	l := &taskLoop{sess: sess, ts: ts, w: w, run: TaskRun{ID: t.ID, Start: time.Now()}}
	err := l.loop(ctx, m, t)
	l.run.End = time.Now()
	return l.run, err
}

// loop is runTask's turns.
func (l *taskLoop) loop(ctx context.Context, m model, t Task) error {
	sess, ts := l.sess, l.ts
	ctx, cancel := context.WithTimeout(ctx, time.Duration(ts.TaskTimeout))
	defer cancel()
	defs, err := sess.ToolDefs(ctx)
	if err != nil {
		return fmt.Errorf("tools/list: %w", err)
	}
	tools, err := toolParams(defs)
	if err != nil {
		return err
	}
	system := sess.Instructions() + "\n\n" + evalParagraph
	msgs := []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(t.Text))}
	var said strings.Builder
	for ; ; l.turn++ {
		p := requestParams(ts, system, tools, msgs)
		if err := l.logRequest(p); err != nil {
			return err
		}
		resp, err := m.turn(ctx, p)
		if err != nil {
			l.run.Stop = modelStop(ctx, err)
			break
		}
		if err := l.log("response", resp); err != nil {
			return err
		}
		l.count(resp, &said)
		msgs = append(msgs, resp.ToParam())
		if l.run.Stop = l.stopAfter(resp); l.run.Stop != "" {
			break
		}
		results, stop, err := l.answer(ctx, resp)
		if err != nil {
			return err
		}
		if l.run.Stop = stop; stop != "" {
			break
		}
		msgs = append(msgs, anthropic.NewUserMessage(results...))
	}
	l.run.Claim = parseResultLine(said.String())
	return nil
}

// logRequest writes the request: in full on the first turn, then only the
// message it adds (the tool results), so a transcript grows linearly.
func (l *taskLoop) logRequest(p anthropic.MessageNewParams) error {
	if l.turn > 0 {
		p.System, p.Tools, p.Messages = nil, nil, p.Messages[len(p.Messages)-1:]
	}
	return l.log("request", p)
}

// count adds a response's tokens and text.
func (l *taskLoop) count(resp *anthropic.Message, said *strings.Builder) {
	u := resp.Usage
	l.run.InputTokens += u.InputTokens
	l.run.OutputTokens += u.OutputTokens
	l.run.CacheReadTokens += u.CacheReadInputTokens
	l.run.CacheWriteTokens += u.CacheCreationInputTokens
	for _, b := range resp.Content {
		if tb, ok := b.AsAny().(anthropic.TextBlock); ok {
			said.WriteString(tb.Text + "\n")
		}
	}
}

// stopAfter is why the task ends after resp, empty when the model asked for
// tools and the token cap still allows another turn.
func (l *taskLoop) stopAfter(resp *anthropic.Message) string {
	switch resp.StopReason {
	case anthropic.StopReasonToolUse:
	case anthropic.StopReasonEndTurn:
		return stopEndTurn
	case anthropic.StopReasonRefusal:
		return stopRefusal
	case anthropic.StopReasonMaxTokens:
		return stopMaxTokens
	default:
		return "error: stop " + string(resp.StopReason)
	}
	if l.run.tokens() >= int64(l.ts.MaxTokensPerTask) {
		return stopTokenCap
	}
	return ""
}

// modelStop names a failed model request: the task timeout when the task's
// context ended, else the error.
func modelStop(ctx context.Context, err error) string {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return stopTimeout
	}
	return "error: model: " + err.Error()
}

// answer calls every tool the model asked for in resp, in order, and returns
// their results for one user message. It stops at the call cap or the task
// timeout. A tool the server refuses to call is an error result to the
// model, never a harness failure.
func (l *taskLoop) answer(ctx context.Context, resp *anthropic.Message) ([]anthropic.ContentBlockParamUnion, string, error) {
	var results []anthropic.ContentBlockParamUnion
	for _, b := range resp.Content {
		use, ok := b.AsAny().(anthropic.ToolUseBlock)
		if !ok {
			continue
		}
		if len(l.run.Calls) >= l.ts.MaxCallsPerTask {
			return nil, stopCallCap, nil
		}
		if ctx.Err() != nil {
			return nil, stopTimeout, nil
		}
		if err := l.log("tool_call", use); err != nil {
			return nil, "", err
		}
		c := l.call(ctx, use)
		if err := l.log("tool_result", c); err != nil {
			return nil, "", err
		}
		results = append(results, anthropic.NewToolResultBlock(use.ID, c.ServerText, c.IsError))
	}
	return results, "", nil
}

// call runs one tool call through the harness and records it; the first
// result that is not an error sets the time to load context.
func (l *taskLoop) call(ctx context.Context, use anthropic.ToolUseBlock) Call {
	c := Call{Tool: use.Name, Args: use.Input, ArgsBytes: len(use.Input)}
	start := time.Now()
	res, err := l.sess.CallRaw(ctx, use.Name, use.Input)
	c.Took = time.Since(start)
	if err != nil {
		c.IsError, c.ServerText = true, err.Error()
	} else {
		c.IsError, c.ServerText = res.IsError, serverText(res)
	}
	c.AnswerBytes = len(c.ServerText)
	if !c.IsError && l.run.ContextAt == 0 {
		l.run.ContextAt = time.Since(l.run.Start)
	}
	l.run.Calls = append(l.run.Calls, c)
	return c
}
