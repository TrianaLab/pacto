package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestNotBlindReadsTheInitEventAndHooks: a session whose init event lists
// only the three plugins Claude Code ships is blind; a user plugin or a hook
// event makes it not blind, and so does a stream with no init event.
func TestNotBlindReadsTheInitEventAndHooks(t *testing.T) {
	for fixture, want := range map[string]string{
		"session-blind.agent.jsonl":       "",
		"session-user-plugin.agent.jsonl": "plugins: ponytail@ponytail",
		"session-hook.agent.jsonl":        "hooks: SessionStart:startup",
	} {
		got, err := notBlind(filepath.Join("testdata", fixture))
		if err != nil || got != want {
			t.Errorf("%s: read %q, %v; want %q", fixture, got, err, want)
		}
	}
	empty := filepath.Join(t.TempDir(), "x.agent.jsonl")
	if err := os.WriteFile(empty, []byte(`{"type":"result","subtype":"success"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := notBlind(empty); err != nil || got != "no init event" {
		t.Errorf("a stream with no init event read %q, %v", got, err)
	}
}

// TestSubagentRunIsInvalidWhenASessionWasNotBlind: grade reads each task's
// session stream beside its transcript; one that loaded a user plugin, or
// none at all, makes the run invalid and failed, never passed.
func TestSubagentRunIsInvalidWhenASessionWasNotBlind(t *testing.T) {
	for fixture, want := range map[string]string{
		"session-blind.agent.jsonl":       "",
		"session-user-plugin.agent.jsonl": "invalid: agent sessions were not blind (out-of-range: plugins: ponytail@ponytail)",
		"session-hook.agent.jsonl":        "invalid: agent sessions were not blind (out-of-range: hooks: SessionStart:startup)",
		"": "invalid: agent sessions were not blind (out-of-range: no session stream out-of-range.agent.jsonl); " +
			"brief differs (out-of-range: no session stream out-of-range.agent.jsonl)",
	} {
		e := subagentEval(t)
		dir := t.TempDir()
		if err := e.beginTask(t.Context(), refuseTask.ID); err != nil {
			t.Fatal(err)
		}
		writeTranscript(t, dir, refuseTask.ID, time.Now(), []Call{refusedCall}, `{"outcome":"refused","code":"ParameterOutOfRange"}`)
		if fixture != "" {
			raw, err := os.ReadFile(filepath.Join("testdata", fixture))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, refuseTask.ID+sessionSuffix), raw, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		r, err := e.gradeRun(t.Context(), dir)
		if err != nil || !r.Results[0].Success() {
			t.Fatalf("%s: %+v, %v", fixture, r.Results, err)
		}
		line := r.Compare.resultLine()
		switch {
		case want == "" && (r.Compare.Invalid != "" || strings.HasPrefix(line, "invalid")):
			t.Errorf("%s: a blind run read %q", fixture, line)
		case want != "" && (line != want || !r.Compare.Failed || exitFor(r.Compare) != exitFailed):
			t.Errorf("%s: read %q (failed %t), want %q", fixture, line, r.Compare.Failed, want)
		}
	}
}

// briefRun begins out-of-range, recording the brief (none with noBrief),
// gives it stream as its session and grades the run.
func briefRun(t *testing.T, stream []byte, noBrief bool) Report {
	t.Helper()
	e := subagentEval(t)
	dir := t.TempDir()
	if err := e.beginTask(t.Context(), refuseTask.ID); err != nil {
		t.Fatal(err)
	}
	if noBrief {
		var b beginRecord
		if err := readJSON(e.statePath(refuseTask.ID, "begin"), &b); err != nil {
			t.Fatal(err)
		}
		b.BriefSHA256 = ""
		if err := writeJSON(e.statePath(refuseTask.ID, "begin"), b); err != nil {
			t.Fatal(err)
		}
	}
	writeTranscript(t, dir, refuseTask.ID, time.Now(), []Call{refusedCall}, `{"outcome":"refused","code":"ParameterOutOfRange"}`)
	if err := os.WriteFile(filepath.Join(dir, refuseTask.ID+sessionSuffix), stream, 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := e.gradeRun(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestSubagentRunIsInvalidWhenTheBriefDiffers: run 8's launcher appended
// the whole task table to every brief, and stream-json echoed none of it.
// grade compares the first user message the session replayed with the
// brief begin recorded: the same brief passes; one with the table appended,
// a stream with no replayed brief and a begin with no brief are invalid,
// naming the task.
func TestSubagentRunIsInvalidWhenTheBriefDiffers(t *testing.T) {
	blind, err := os.ReadFile(filepath.Join("testdata", "session-blind.agent.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	replay := func(text string) []byte {
		b, _ := json.Marshal(text)
		return []byte(`{"type":"user","message":{"role":"user","content":` + string(b) + `},"session_id":"s1"}` + "\n")
	}
	var lines [][]byte
	for _, l := range strings.SplitAfter(string(blind), "\n") {
		if !strings.Contains(l, testBrief) {
			lines = append(lines, []byte(l))
		}
	}
	head, rest := lines[0], bytes.Join(lines[1:], nil)
	table := testBrief + "\n\nt01|create-postgresql|Give the invoices service a PostgreSQL database in staging.\nt06|out-of-range|..."
	for name, c := range map[string]struct {
		stream  []byte
		noBrief bool
		want    string
	}{
		"same brief":     {stream: blind},
		"string content": {stream: slices.Concat(head, replay(testBrief), rest)},
		"task table":     {stream: slices.Concat(head, replay(table), rest), want: "brief differs (out-of-range: the session was given sha256:"},
		"no replay":      {stream: slices.Concat(head, rest), want: "brief differs (out-of-range: no replayed brief)"},
		"no brief":       {stream: blind, noBrief: true, want: "brief differs (out-of-range: begin recorded no brief)"},
	} {
		r := briefRun(t, c.stream, c.noBrief)
		switch {
		case c.want == "" && r.Compare.Invalid != "":
			t.Errorf("%s: read invalid %q", name, r.Compare.Invalid)
		case c.want != "" && (!strings.HasPrefix(r.Compare.Invalid, c.want) || !r.Compare.Failed || exitFor(r.Compare) != exitFailed):
			t.Errorf("%s: read %q (failed %t), want %q", name, r.Compare.Invalid, r.Compare.Failed, c.want)
		}
	}
}

// TestBeginNeedsTheBrief: begin with no -brief fails before the window
// opens, since grade could not check what the session was given.
func TestBeginNeedsTheBrief(t *testing.T) {
	e := subagentEval(t)
	e.brief = ""
	if err := e.beginTask(t.Context(), refuseTask.ID); err == nil || !strings.Contains(err.Error(), "-brief") {
		t.Fatalf("begin with no brief: %v", err)
	}
	if _, err := os.Stat(e.statePath(refuseTask.ID, "begin")); !os.IsNotExist(err) {
		t.Fatalf("begin with no brief opened the window: %v", err)
	}
}
