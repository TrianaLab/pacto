// Package transcript is the JSONL format of one task's transcript, shared by
// the SDK runner (agenteval) and the call path a Claude Code subagent uses
// (mcpcall), so the grader reads both the same way.
package transcript

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// The event kinds. The SDK runner writes request and response turns too;
// mcpcall writes tool calls, tool results and the agent's closing result.
const (
	KindRequest    = "request"
	KindResponse   = "response"
	KindToolCall   = "tool_call"
	KindToolResult = "tool_result"
	KindResult     = "result"
)

// Event is one JSONL line of a task's transcript.
type Event struct {
	Task string          `json:"task"`
	Turn int             `json:"turn"`
	Kind string          `json:"kind"`
	At   time.Time       `json:"at"`
	Data json.RawMessage `json:"data"`
}

// Call is one tool call the agent made, timed by the caller. ServerText is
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

// secret is what a transcript never carries: a bearer token, an Anthropic API
// key or a JWT (a ServiceAccount token).
var secret = regexp.MustCompile(`Bearer [^"\s\\]+|sk-ant-[A-Za-z0-9_-]+|eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)

// Write writes ev as one JSON line with every secret redacted.
func Write(w io.Writer, ev Event) error {
	line, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	line = secret.ReplaceAll(line, []byte("[redacted]"))
	_, err = w.Write(append(line, '\n'))
	return err
}

// Read reads every event of the transcript at path.
func Read(path string) ([]Event, error) {
	f, err := os.Open(path) //nolint:gosec // the eval's own transcript folder
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var out []Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 16<<20)
	for sc.Scan() {
		if len(strings.TrimSpace(sc.Text())) == 0 {
			continue
		}
		var ev Event
		if err := json.Unmarshal(sc.Bytes(), &ev); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, sc.Err()
}

// ServerText is a tool result as the agent reads it: the text content, then
// the structured content as JSON when there is any.
func ServerText(res *mcpsdk.CallToolResult) string {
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
