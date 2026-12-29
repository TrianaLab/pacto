package dashboard

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/glossary"
	"github.com/trianalab/pacto/v5/pkg/positioning"
)

// statesFile is the dashboard's copy of the server's state words
// (facts.States): the client reads what a state word means from here, never
// from a comparison of its own (facts.arch.test.ts, rule derive).
const statesFile = "frontend/src/lib/generated/states.json"

// TestStatesMirror fails when a state word's meaning changes and the
// dashboard's copy does not; UPDATE_STATES=1 writes the copy again.
func TestStatesMirror(t *testing.T) { mirror(t, statesFile, facts.States) }

// TestGateKindsMirror fails when the gate vocabulary (facts.GateKinds: block types, groups and names) changes and the
// dashboard's copy does not, so the client names and groups a gate only as the server does (RC10).
func TestGateKindsMirror(t *testing.T) {
	mirror(t, "frontend/src/lib/generated/gates.json", facts.GateKinds)
}

// TestPositioningMirror fails when the promise (pkg/positioning) changes and
// the dashboard's copy does not: Home's purpose line is the Tagline with the
// two doors, linked to the published docs.
func TestPositioningMirror(t *testing.T) {
	type door struct {
		Label string `json:"label"`
		URL   string `json:"url"`
	}
	doors := make([]door, len(positioning.Doors))
	for i, d := range positioning.Doors {
		doors[i] = door{d.Label, d.URL(positioning.DocsBase)}
	}
	mirror(t, "frontend/src/lib/generated/positioning.json", struct {
		Tagline string `json:"tagline"`
		Doors   []door `json:"doors"`
	}{positioning.Tagline, doors})
}

// TestNamesMirror fails when the glossary's names (pkg/glossary) change and
// the dashboard's copy does not: the labels a screen may show, the retired
// words its copy checks hold and the words its glossary search still finds.
func TestNamesMirror(t *testing.T) {
	type banned struct {
		Rule  string `json:"rule"`
		Word  string `json:"word"`
		Flags string `json:"flags"`
	}
	var labels, synonyms []string
	for _, r := range glossary.Rows() {
		labels = append(labels, r.Dashboard...)
	}
	var words []banned
	for _, w := range glossary.CopyWords() {
		flags := ""
		if w.IgnoreCase {
			flags = "i"
		}
		words = append(words, banned{w.ID, w.Word, flags})
		synonyms = append(synonyms, w.Search...)
	}
	slices.Sort(labels)
	mirror(t, "frontend/src/lib/generated/names.json", struct {
		Labels   []string          `json:"labels"`
		Banned   []banned          `json:"banned"`
		Synonyms []string          `json:"synonyms"`
		Aliases  map[string]string `json:"aliases"`
	}{slices.Compact(labels), words, synonyms, glossary.Aliases()})
}

func mirror(t *testing.T, file string, v any) {
	t.Helper()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	b = append(b, '\n')
	if os.Getenv("UPDATE_STATES") == "1" {
		if err := os.WriteFile(file, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, b) {
		t.Fatalf("%s is not its facts table: run UPDATE_STATES=1 go test ./pkg/dashboard -run Mirror", file)
	}
}
