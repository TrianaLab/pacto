package block

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestTaskNamesUseTheGlossary (unified audit R7-27, RC42): the task names
// the CLI's capabilities and MCP's pacto_capabilities say in words use the
// dashboard glossary's terms, never a synonym it replaces (kit/vocab.ts
// SYNONYMS: "Break glass" is Emergency access). The commands keep their
// identifiers (--type break-glass); only the words a person reads are held.
func TestTaskNamesUseTheGlossary(t *testing.T) {
	src, err := os.ReadFile("../dashboard/frontend/src/app/kit/vocab.ts")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`export const SYNONYMS: readonly string\[\] = \[([^\]]*)\]`).FindSubmatch(src)
	if m == nil {
		t.Fatal("kit/vocab.ts names no SYNONYMS")
	}
	var syn []string
	for _, q := range regexp.MustCompile(`'([^']+)'`).FindAllSubmatch(m[1], -1) {
		syn = append(syn, string(q[1]))
	}
	if len(syn) < 5 {
		t.Fatalf("read %d synonyms", len(syn))
	}
	for _, task := range Tasks() {
		for _, s := range syn {
			if regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(s) + `\b`).MatchString(task.Name) {
				t.Errorf("task %q says %q, a synonym of a glossary term", task.Name, s)
			}
		}
		if strings.TrimSpace(task.Name) == "" {
			t.Error("a task with no name")
		}
	}
}
