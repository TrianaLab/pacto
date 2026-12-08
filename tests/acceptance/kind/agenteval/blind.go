package main

import (
	"bufio"
	"cmp"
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
