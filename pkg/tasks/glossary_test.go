package tasks

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/glossary"
)

// TestTaskNamesUseTheGlossary (unified audit R7-27, RC42): the task names
// the CLI's capabilities and MCP's pacto_capabilities say in words use the
// dashboard glossary's terms, never a synonym it replaces: the retired names
// its copy checks hold (names.json banned, the glossary mirror: "Break
// glass" is Emergency access) and the lexicon's own synonyms (kit/vocab.ts
// SYNONYMS). The commands keep their
// identifiers (--type break-glass); only the words a person reads are held.
func TestTaskNamesUseTheGlossary(t *testing.T) {
	src, err := os.ReadFile("../dashboard/frontend/src/app/kit/vocab.ts")
	if err != nil {
		t.Fatal(err)
	}
	// the lexicon's own synonyms, after the glossary's retired names it spreads first
	m := regexp.MustCompile(`export const SYNONYMS: readonly string\[\] = \[\.\.\.NAMES\.synonyms, ([^\]]*)\]`).FindSubmatch(src)
	if m == nil {
		t.Fatal("kit/vocab.ts names no SYNONYMS after the glossary's")
	}
	var words []*regexp.Regexp
	for _, q := range regexp.MustCompile(`'([^']+)'`).FindAllSubmatch(m[1], -1) {
		words = append(words, regexp.MustCompile(`(?i)\b`+regexp.QuoteMeta(string(q[1]))+`\b`))
	}
	raw, err := os.ReadFile("../dashboard/frontend/src/lib/generated/names.json")
	if err != nil {
		t.Fatal(err)
	}
	var names struct {
		Banned []struct{ Word, Flags string } `json:"banned"`
	}
	if err := json.Unmarshal(raw, &names); err != nil {
		t.Fatal(err)
	}
	for _, b := range names.Banned {
		words = append(words, glossary.Retired{Word: b.Word, IgnoreCase: b.Flags == "i"}.Regexp())
	}
	if len(words) < 5 {
		t.Fatalf("read %d synonyms", len(words))
	}
	for _, task := range Tasks() {
		for _, w := range words {
			if m := w.FindString(task.Name); m != "" {
				t.Errorf("task %q says %q, a synonym of a glossary term", task.Name, m)
			}
		}
		if strings.TrimSpace(task.Name) == "" {
			t.Error("a task with no name")
		}
	}
}

// TestDoorTitlesAreGlossaryNames (#706 B4, W0c): each Build door's title is a
// dashboard label of the glossary row its ID names, so renaming a door in the
// glossary (pkg/glossary, the name source) fails here until Doors follows; the
// dashboard reads Doors through tasks.json (TestTasksMirror) and every trail
// that names a door reads kit/doors.ts DOOR_TITLE (kit/tasks.test.ts).
func TestDoorTitlesAreGlossaryNames(t *testing.T) {
	rows := map[string]glossary.Row{}
	for _, r := range glossary.Rows() {
		rows[r.ID] = r
	}
	for _, d := range Doors {
		r, ok := rows[d.ID]
		if !ok {
			t.Errorf("door %q names no glossary row", d.ID)
			continue
		}
		if !slices.Contains(r.Dashboard, d.Title) {
			t.Errorf("door %q is titled %q, which the glossary row %q does not list among its dashboard labels %v", d.ID, d.Title, d.ID, r.Dashboard)
		}
	}
}
