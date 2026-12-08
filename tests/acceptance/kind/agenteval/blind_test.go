package main

import (
	"os"
	"path/filepath"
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
		"":                                "invalid: agent sessions were not blind (out-of-range: no session stream out-of-range.agent.jsonl)",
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
