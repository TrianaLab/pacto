package main

import (
	"encoding/json"
	"io"
	"regexp"
	"time"
)

// transcriptEvent is one JSONL line of a task's transcript: a request, a
// response, a tool call or a tool result.
type transcriptEvent struct {
	Task string          `json:"task"`
	Turn int             `json:"turn"`
	Kind string          `json:"kind"` // request, response, tool_call, tool_result
	At   time.Time       `json:"at"`
	Data json.RawMessage `json:"data"`
}

// secret is what a transcript never carries: a bearer token, an Anthropic API
// key or a JWT (a ServiceAccount token).
var secret = regexp.MustCompile(`Bearer [^"\s\\]+|sk-ant-[A-Za-z0-9_-]+|eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)

// writeTurn writes ev as one JSON line with every secret redacted.
func writeTurn(w io.Writer, ev transcriptEvent) error {
	line, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	line = secret.ReplaceAll(line, []byte("[redacted]"))
	_, err = w.Write(append(line, '\n'))
	return err
}
