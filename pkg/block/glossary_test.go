package block

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/glossary"
)

// TestTaskNamesUseTheGlossary (unified audit R7-27, RC42): the task names
// the CLI's capabilities and MCP's pacto_capabilities say in words use the
// dashboard glossary's terms, never a synonym it replaces: the retired names
// its copy checks hold (pkg/glossary CopyWords: "Break glass" is Emergency
// access) and the lexicon's own synonyms (kit/vocab.ts SYNONYMS). The commands keep their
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
	for _, w := range glossary.CopyWords() {
		words = append(words, w.Regexp())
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
