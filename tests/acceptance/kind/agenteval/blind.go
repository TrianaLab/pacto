package main

import (
	"bufio"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// sessionSuffix names the Claude Code stream-json of a task's agent session
// beside its mcpcall transcript: <transcripts>/<id>.agent.jsonl (RUN.md).
const sessionSuffix = ".agent.jsonl"

// notBlind says why the agent session whose Claude Code stream-json is at
// path was not blind, "" when it was: its init event lists a plugin that
// Claude Code does not ship (a source not ending in @builtin, which no
// setting removes), or a hook ran in it (a hook event, whose output reaches
// the model as context). Run 7's sessions loaded the operator's own plugins
// and their SessionStart hooks told the agent to "do less". A stream with no
// init event proves nothing and is not blind either.
func notBlind(path string) (string, error) {
	f, err := os.Open(path) //nolint:gosec // the eval's own transcripts folder
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	var plugins, hooks []string
	initSeen := false
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for sc.Scan() {
		var ev struct {
			Type     string `json:"type"`
			Subtype  string `json:"subtype"`
			HookName string `json:"hook_name"`
			Plugins  []struct {
				Name   string `json:"name"`
				Source string `json:"source"`
			} `json:"plugins"`
		}
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue // ponytail: a line that is no JSON object carries no init or hook event
		}
		switch {
		case ev.Type == "system" && ev.Subtype == "init":
			initSeen = true
			for _, p := range ev.Plugins {
				if !strings.HasSuffix(p.Source, "@builtin") {
					plugins = append(plugins, cmp.Or(p.Source, p.Name))
				}
			}
		case strings.Contains(ev.Type, "hook") || strings.Contains(ev.Subtype, "hook"):
			hooks = append(hooks, cmp.Or(ev.HookName, ev.Subtype))
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	var why []string
	if !initSeen {
		why = append(why, "no init event")
	}
	if len(plugins) > 0 {
		why = append(why, "plugins: "+strings.Join(plugins, ", "))
	}
	if len(hooks) > 0 {
		slices.Sort(hooks)
		why = append(why, "hooks: "+strings.Join(slices.Compact(hooks), ", "))
	}
	return strings.Join(why, "; "), nil
}

// blindness reads the session stream of every task in ran from dir and
// says which were not blind, "" when all were. A task with no stream is not
// shown blind.
func blindness(dir string, ran []string) (string, error) {
	var why []string
	for _, id := range ran {
		w, err := notBlind(filepath.Join(dir, id+sessionSuffix))
		switch {
		case errors.Is(err, os.ErrNotExist):
			w = "no session stream " + id + sessionSuffix
		case err != nil:
			return "", fmt.Errorf("the session stream of %s: %w", id, err)
		}
		if w != "" {
			why = append(why, id+": "+w)
		}
	}
	if len(why) == 0 {
		return "", nil
	}
	return "agent sessions were not blind (" + strings.Join(why, "; ") + ")", nil
}

// textSum is the sha256 of text with its surrounding whitespace trimmed, so
// the newline a file or a shell adds or drops is no difference.
func textSum(text string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(text)))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// replayedBrief is the text of the first user message in the Claude Code
// stream-json at path: the brief, which the launcher's
// --replay-user-messages echoes. ok is false when there is no user message
// or the first holds no text (a tool result).
func replayedBrief(path string) (string, bool, error) {
	f, err := os.Open(path) //nolint:gosec // the eval's own transcripts folder
	if err != nil {
		return "", false, err
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for sc.Scan() {
		var ev struct {
			Type    string `json:"type"`
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(sc.Bytes(), &ev) != nil || ev.Type != "user" {
			continue
		}
		text, ok := messageText(ev.Message.Content)
		return text, ok, nil
	}
	return "", false, sc.Err()
}

// messageText is the text of a message's content: a string, or its text
// blocks concatenated; ok is false when it holds no text block.
func messageText(content json.RawMessage) (string, bool) {
	var s string
	if json.Unmarshal(content, &s) == nil {
		return s, true
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	_ = json.Unmarshal(content, &blocks)
	var texts []string
	for _, b := range blocks {
		if b.Type == "text" {
			texts = append(texts, b.Text)
		}
	}
	return strings.Join(texts, ""), len(texts) > 0
}

// briefDiffers says why the session stream at path does not show the brief
// whose sha256 begin recorded (want), "" when its first user message is it.
func briefDiffers(path, want string) (string, error) {
	if want == "" {
		return "begin recorded no brief", nil
	}
	text, ok, err := replayedBrief(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "no session stream " + filepath.Base(path), nil
	case err != nil:
		return "", fmt.Errorf("the session stream %s: %w", filepath.Base(path), err)
	case !ok:
		return "no replayed brief", nil
	}
	if got := textSum(text); got != want {
		return fmt.Sprintf("the session was given %s, begin recorded %s", got, want), nil
	}
	return "", nil
}

// briefIntegrity reads, for every task in ran, the brief begin recorded and
// the first user message its session stream in dir replayed, and says which
// differ, "" when none does. A task with no begin record recorded no brief.
func (e *eval) briefIntegrity(dir string, ran []string) (string, error) {
	var why []string
	for _, id := range ran {
		var b beginRecord
		_ = readJSON(e.statePath(id, "begin"), &b) // ponytail: no begin record reads as no brief recorded
		w, err := briefDiffers(filepath.Join(dir, id+sessionSuffix), b.BriefSHA256)
		if err != nil {
			return "", err
		}
		if w != "" {
			why = append(why, id+": "+w)
		}
	}
	if len(why) == 0 {
		return "", nil
	}
	return "brief differs (" + strings.Join(why, "; ") + ")", nil
}
