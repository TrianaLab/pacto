package main

import (
	"io"

	"github.com/trianalab/pacto/v4/tests/acceptance/kind/agenteval/transcript"
)

// The transcript format lives in its own package, so mcpcall writes what
// the grader reads.
type (
	transcriptEvent = transcript.Event
	// Call is one tool call the agent made (transcript.Call).
	Call = transcript.Call
)

// writeTurn writes ev as one JSON line with every secret redacted.
func writeTurn(w io.Writer, ev transcriptEvent) error { return transcript.Write(w, ev) }
