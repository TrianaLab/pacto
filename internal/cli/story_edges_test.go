package cli

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// storyEdge is one edge of testdata/story_edges.yaml.
type storyEdge struct {
	What    string   `yaml:"what"`
	Found   string   `yaml:"found"`
	Tests   []string `yaml:"tests"`
	Pending string   `yaml:"pending"`
}

// storyEdges are the four edges the coherence plan names (C6).
var storyEdges = []string{"profiles-x-federation", "producers-x-cluster-identity-x-day-2", "ociindex-x-audit-log-x-cost", "action-x-golden-path-comments"}

func edgeLedger(t *testing.T) map[string]storyEdge {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "story_edges.yaml"))
	expect(t, err == nil, "read: %v", err)
	var doc struct {
		Edges map[string]storyEdge `yaml:"edges"`
	}
	expect(t, yaml.Unmarshal(raw, &doc) == nil, "parse story_edges.yaml")
	return doc.Edges
}

// TestStoryEdgesLedger (C6): every edge of the plan has its row, says what
// it found, and every test it names exists at its path: a Go test function,
// or a helm-unittest suite by its suite name.
func TestStoryEdgesLedger(t *testing.T) {
	ledger := edgeLedger(t)
	expect(t, slices.Equal(slices.Sorted(maps.Keys(ledger)), slices.Sorted(slices.Values(storyEdges))), "edges %v, the plan names %v", slices.Sorted(maps.Keys(ledger)), storyEdges)
	for id, e := range ledger {
		expect(t, strings.TrimSpace(e.What) != "" && strings.TrimSpace(e.Found) != "" && len(e.Tests) > 0, "%s: no what, found or test", id)
		expect(t, e.Pending == "" || strings.HasPrefix(e.Pending, "pending: #"), "%s: pending %q names no story", id, e.Pending)
		for _, cell := range e.Tests {
			path, name, ok := strings.Cut(cell, ": ")
			expect(t, ok, "%s: %q is not <path>: <test>", id, cell)
			raw, err := os.ReadFile(filepath.Join("..", "..", path))
			expect(t, err == nil, "%s: %v", id, err)
			want := "\nfunc " + name + "(t *testing.T) {"
			if strings.HasSuffix(path, ".yaml") {
				want = "\nsuite: " + name + "\n"
			}
			expect(t, strings.Contains(string(raw), want), "%s: %s has no %s", id, path, name)
		}
	}
}

// TestStoryEdgesNothingPending: the release's final gate holds every edge
// in full.
func TestStoryEdgesNothingPending(t *testing.T) {
	var owed []string
	for id, e := range edgeLedger(t) {
		if e.Pending != "" {
			owed = append(owed, id+" ("+e.Pending+")")
		}
	}
	slices.Sort(owed)
	if os.Getenv("PACTO_WAVE_FINAL") != "1" {
		t.Skip("pending until the release's final gate: " + strings.Join(owed, ", "))
	}
	for _, o := range owed {
		t.Error(o)
	}
}
