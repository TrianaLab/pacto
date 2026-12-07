// Command mcpcall is the MCP client a blind Claude Code subagent drives
// through its shell, one call per invocation: it lists the tools of the
// eval installation's /mcp and its prompts, prints one prompt or calls one
// tool, as the eval agent, and appends each tool call to the task's
// transcript in the format the grader reads.
//
//	mcpcall -env FILE -task ID [-transcript DIR] list
//	mcpcall -env FILE -task ID [-transcript DIR] prompt NAME
//	mcpcall -env FILE -task ID [-transcript DIR] call TOOL 'JSON-ARGS'
//	mcpcall -env FILE -task ID [-transcript DIR] result 'JSON'
//
// FILE is the agent env file agent-eval.sh setup writes (MCP_URL,
// AGENT_TOKEN_FILE, TRANSCRIPTS). result records the agent's closing
// {"outcome", "code", "answer"}; only an answer task's grade reads it.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/tests/acceptance/agentmcp"
	"github.com/trianalab/pacto/v4/tests/acceptance/kind/agenteval/transcript"
)

// clientName is the clientInfo name the eval connects with, the SDK
// runner's: it correlates the /mcp audit lines with the eval's sessions.
const clientName = "pacto-agent-eval"

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr, dial))
}

// dial connects to url as the agent with token. Budgets are left empty: the
// grader reads answer sizes from the transcript, not from the session.
func dial(ctx context.Context, url, token string) (*agentmcp.Session, error) {
	return agentmcp.Dial(ctx, url, token, clientName, agentmcp.Budgets{})
}

type dialer func(ctx context.Context, url, token string) (*agentmcp.Session, error)

// run is the command; it returns the exit code: 0 done, 1 the server
// answered the call with an error, 2 a usage or connection error.
func run(ctx context.Context, args []string, stdout, stderr io.Writer, dial dialer) int {
	fail := func(err error) int { _, _ = fmt.Fprintln(stderr, "mcpcall:", err); return 2 }
	o, err := parse(args, stderr)
	if err != nil {
		return fail(err)
	}
	switch {
	case o.cmd[0] == "result" && len(o.cmd) == 2:
		return record(o.path, o.task, o.cmd[1], stderr)
	case o.cmd[0] == "list" && len(o.cmd) == 1, o.cmd[0] == "prompt" && len(o.cmd) == 2, o.cmd[0] == "call" && len(o.cmd) == 3:
	default:
		return fail(fmt.Errorf("unknown command %q", strings.Join(o.cmd, " ")))
	}
	sess, err := connect(ctx, o.env, dial)
	if err != nil {
		return fail(err)
	}
	defer func() { _ = sess.Close() }()
	switch o.cmd[0] {
	case "call":
		return call(ctx, sess, o.path, o.task, o.cmd[1], o.cmd[2], stdout, stderr)
	case "prompt":
		res, err := sess.GetPrompt(ctx, o.cmd[1], nil)
		if err != nil {
			return fail(err)
		}
		_, _ = fmt.Fprintln(stdout, agentmcp.PromptText(res))
		return 0
	}
	if err := list(ctx, sess, stdout); err != nil {
		return fail(err)
	}
	return 0
}

// options are the parsed command line: the env file's values, the task,
// its transcript and the command with its arguments.
type options struct {
	env        map[string]string
	task, path string
	cmd        []string
}

func parse(args []string, stderr io.Writer) (options, error) {
	fs := flag.NewFlagSet("mcpcall", flag.ContinueOnError)
	fs.SetOutput(stderr)
	envFile := fs.String("env", "", "the agent env file agent-eval.sh setup wrote")
	task := fs.String("task", "", "the task id the call belongs to")
	dir := fs.String("transcript", "", "the transcripts directory (default: TRANSCRIPTS in the env file)")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	o := options{task: *task, cmd: fs.Args()}
	if *envFile == "" || *task == "" || len(o.cmd) == 0 || strings.ContainsAny(*task, `/\`) {
		return o, errors.New("usage: mcpcall -env FILE -task ID [-transcript DIR] list | prompt NAME | call TOOL 'JSON' | result 'JSON'")
	}
	var err error
	if o.env, err = readEnv(*envFile); err != nil {
		return o, err
	}
	if *dir == "" {
		*dir = o.env["TRANSCRIPTS"]
	}
	if *dir == "" {
		return o, errors.New("no transcripts directory: pass -transcript or set TRANSCRIPTS in the env file")
	}
	o.path = filepath.Join(*dir, *task+".jsonl")
	return o, nil
}

// connect dials the env file's MCP_URL with the token in AGENT_TOKEN_FILE.
func connect(ctx context.Context, env map[string]string, dial dialer) (*agentmcp.Session, error) {
	token, err := os.ReadFile(env["AGENT_TOKEN_FILE"])
	if err != nil {
		return nil, fmt.Errorf("reading the agent token: %w", err)
	}
	sess, err := dial(ctx, env["MCP_URL"], strings.TrimSpace(string(token)))
	if err != nil {
		return nil, fmt.Errorf("connecting to %s: %w", env["MCP_URL"], err)
	}
	return sess, nil
}

// readEnv reads KEY=VALUE lines; # starts a comment.
func readEnv(path string) (map[string]string, error) {
	f, err := os.Open(path) //nolint:gosec // the env file the caller names
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.HasPrefix(line, "#") {
			continue
		}
		out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
	}
	return out, sc.Err()
}

// list prints the server's instructions, each prompt with its description
// and each tool with its description and input schema: what an MCP client
// shows.
func list(ctx context.Context, sess *agentmcp.Session, w io.Writer) error {
	defs, err := sess.ToolDefs(ctx)
	if err != nil {
		return err
	}
	prompts, err := sess.Prompts(ctx)
	if err != nil {
		return err
	}
	if in := sess.Instructions(); in != "" {
		_, _ = fmt.Fprintf(w, "# Server instructions\n\n%s\n\n# Tools\n", in)
	}
	for _, d := range defs {
		schema, err := json.Marshal(d.InputSchema)
		if err != nil {
			return fmt.Errorf("tool %s: %w", d.Name, err)
		}
		_, _ = fmt.Fprintf(w, "\n## %s\n\n%s\n\ninput schema: %s\n", d.Name, d.Description, schema)
	}
	if len(prompts) > 0 {
		_, _ = fmt.Fprintf(w, "\n# Prompts\n")
	}
	for _, p := range prompts {
		_, _ = fmt.Fprintf(w, "\n## %s\n\n%s\n", p.Name, p.Description)
	}
	return nil
}

// call calls tool with args as the agent, appends the call and its result
// to the transcript and prints what the server answered.
func call(ctx context.Context, sess *agentmcp.Session, path, task, tool, args string, stdout, stderr io.Writer) int {
	if !json.Valid([]byte(args)) {
		_, _ = fmt.Fprintln(stderr, "mcpcall: the arguments are not JSON:", args)
		return 2
	}
	raw := json.RawMessage(args)
	c := transcript.Call{Tool: tool, Args: raw, ArgsBytes: len(raw)}
	start := time.Now()
	res, err := sess.CallRaw(ctx, tool, raw)
	c.Took = time.Since(start)
	if err != nil {
		c.IsError, c.ServerText = true, err.Error()
	} else {
		c.IsError, c.ServerText = res.IsError, transcript.ServerText(res)
	}
	c.AnswerBytes = len(c.ServerText)
	if err := appendEvents(path, task,
		event{transcript.KindToolCall, start, map[string]any{"name": tool, "input": raw}},
		event{transcript.KindToolResult, start.Add(c.Took), c}); err != nil {
		_, _ = fmt.Fprintln(stderr, "mcpcall: writing the transcript:", err)
		return 2
	}
	_, _ = fmt.Fprintln(stdout, c.ServerText)
	if c.IsError {
		return 1
	}
	return 0
}

// record appends the agent's closing result line to the transcript.
func record(path, task, result string, stderr io.Writer) int {
	var obj map[string]any
	if err := json.Unmarshal([]byte(result), &obj); err != nil {
		_, _ = fmt.Fprintln(stderr, "mcpcall: the result is not a JSON object:", err)
		return 2
	}
	if err := appendEvents(path, task, event{transcript.KindResult, time.Now(), obj}); err != nil {
		_, _ = fmt.Fprintln(stderr, "mcpcall: writing the transcript:", err)
		return 2
	}
	return 0
}

type event struct {
	kind string
	at   time.Time
	data any
}

// appendEvents appends evs to the transcript at path; the turn is the
// number of tool calls already in it.
func appendEvents(path, task string, evs ...event) error {
	turn := 0
	if prior, err := transcript.Read(path); err == nil {
		for _, ev := range prior {
			if ev.Kind == transcript.KindToolCall {
				turn++
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600) //nolint:gosec // the eval's own transcript folder
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	for _, ev := range evs {
		data, err := json.Marshal(ev.data)
		if err != nil {
			return err
		}
		if err := transcript.Write(f, transcript.Event{Task: task, Turn: turn, Kind: ev.kind, At: ev.at, Data: data}); err != nil {
			return err
		}
	}
	return nil
}
