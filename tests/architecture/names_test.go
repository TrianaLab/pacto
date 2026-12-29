package architecture

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/catalog/starter"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/glossary"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// The name lint (product review #706, C1): the retired words of every
// glossary row (pkg/glossary/names.yaml) are vocabulary rules over the same
// surfaces TestVocabulary reads, and over the refusal codes. A hit is allowed
// only in its concept's glossary row, as the "Formerly <word>." sentence, or
// under a shrinking allowlist entry (testdata/names-allowlist.yaml) whose
// owner workstream removes it.

const glossaryPage = "docs/glossary.md"

// allowed is one entry of the shrinking allowlist: hits of a rule a later
// workstream removes.
type allowed struct {
	// Rule is <row>/<retired id>.
	Rule string `yaml:"rule"`
	// Path is a file path prefix the hits are under.
	Path  string `yaml:"path"`
	Count int    `yaml:"count"`
	// Owner is the workstream (W1-W13) that removes the hits.
	Owner string `yaml:"owner"`
	Why   string `yaml:"why"`
}

// nameAllowlist is testdata/names-allowlist.yaml, read once.
var nameAllowlist = sync.OnceValues(func() ([]allowed, error) {
	var a []allowed
	raw, err := os.ReadFile(filepath.Join("testdata", "names-allowlist.yaml"))
	if err == nil {
		err = yaml.Unmarshal(raw, &a)
	}
	return a, err
})

func allowlist(t *testing.T) []allowed {
	t.Helper()
	a, err := nameAllowlist()
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// nameRules are the retired words of every row as vocabulary rules, keyed
// <row>/<retired id>, with the row each belongs to.
func nameRules() ([]vocabRule, map[string]glossary.Row) {
	var rules []vocabRule
	rowOf := map[string]glossary.Row{}
	for _, row := range glossary.Rows() {
		for _, w := range row.Retired {
			id := row.ID + "/" + w.ID
			rules = append(rules, vocabRule{ID: id, Word: row.Name, Why: "glossary row " + row.ID + ": " + row.Concept,
				Surfaces: w.Surfaces, Catches: w.Catches, Spares: w.Spares, re: w.Regexp()})
			rowOf[id] = row
		}
	}
	return rules, rowOf
}

// refusalCodePath is where the name lint files a refusal code's hits, so an
// allowlist entry names the code.
const refusalCodePath = "refusal/"

// refusalTexts are every refusal code split into its words
// (ErrorBudgetUnknown reads "Error Budget Unknown").
func refusalTexts() []vocabText {
	camel := regexp.MustCompile(`([a-z0-9])([A-Z])`)
	var out []vocabText
	for _, f := range refusal.Families {
		for _, c := range refusal.CodesOf(f) {
			out = append(out, vocabText{"go", refusalCodePath + string(c), 1, camel.ReplaceAllString(string(c), "$1 $2")})
		}
	}
	return out
}

// formerly is the sentence a glossary row keeps its retired words in.
var formerly = regexp.MustCompile(`Formerly [^.|]*\.`)

// formerlyNote is a hit in its own concept's glossary row, inside that row's
// "Formerly" sentence.
func formerlyNote(h vocabHit, row glossary.Row) bool {
	if h.file != glossaryPage || row.Glossary == "" || !strings.Contains(h.text, `<a id="`+row.Glossary+`"></a>`) {
		return false
	}
	for _, loc := range formerly.FindAllStringIndex(h.text, -1) {
		if loc[0] <= h.col && h.col < loc[1] {
			return true
		}
	}
	return false
}

// allowedFor is the allowlist entry with the longest path that covers a
// hit, or -1.
func allowedFor(h vocabHit, list []allowed) int {
	best := -1
	for i, a := range list {
		if a.Rule == h.rule.ID && strings.HasPrefix(h.file, a.Path) && (best < 0 || len(a.Path) > len(list[best].Path)) {
			best = i
		}
	}
	return best
}

// nameRecords are records the name lint leaves as they were written, as
// TestVocabulary leaves CHANGELOG.md: a pending changeset is the changelog
// entry of a change already made, consumed by the release that ships it, and
// the release security records state what an audit found.
var nameRecords = []string{".changeset/", "release/security/"}

type nameFindings struct {
	open    []vocabHit  // hits no note and no allowlist entry covers
	allowed map[int]int // hits per allowlist entry
}

// nameFindingsOnce reads the surfaces once for every name test.
var nameFindingsOnce = sync.OnceValues(func() (nameFindings, error) {
	f := nameFindings{allowed: map[int]int{}}
	doc, err := loadVocabulary()
	if err != nil {
		return f, err
	}
	list, err := nameAllowlist()
	if err != nil {
		return f, err
	}
	texts, err := vocabTextsAt(filepath.Join("..", ".."), append(doc.Skip, nameRecords...))
	if err != nil {
		return f, err
	}
	rules, rowOf := nameRules()
	// a refusal code is read by every surface, so every rule reads it but a
	// word only the dashboard's copy checks hold (hold: the Held phase is a
	// wire value)
	var every []vocabRule
	for _, r := range rules {
		if !slices.Equal(r.Surfaces, []string{dashboardCopy}) {
			r.Surfaces = nil
			every = append(every, r)
		}
	}
	for _, h := range append(vocabHits(rules, texts), vocabHits(every, refusalTexts())...) {
		if formerlyNote(h, rowOf[h.rule.ID]) {
			continue
		}
		if i := allowedFor(h, list); i >= 0 {
			f.allowed[i]++
			continue
		}
		f.open = append(f.open, h)
	}
	return f, nil
})

func findNames(t *testing.T) nameFindings {
	t.Helper()
	f, err := nameFindingsOnce()
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// TestRetiredNames: no surface says a retired name outside its glossary
// note or the allowlist.
func TestRetiredNames(t *testing.T) {
	for _, h := range findNames(t).open {
		if !strings.HasPrefix(h.file, refusalCodePath) {
			t.Error(h.String())
		}
	}
}

// TestRefusalCodesUseNames: no refusal code holds a retired name.
func TestRefusalCodesUseNames(t *testing.T) {
	for _, h := range findNames(t).open {
		if strings.HasPrefix(h.file, refusalCodePath) {
			t.Error(h.String())
		}
	}
}

func TestRetiredNamesCatchTheirExamples(t *testing.T) {
	rules, _ := nameRules()
	if len(rules) == 0 {
		t.Fatal("the glossary retires no word")
	}
	checkRuleExamples(t, rules)
}

// TestCatalogKindsAreNamed: every starter catalog entry kind is some row's
// kind, and every row's kind is a block kind (pkg/block) or a catalog entry
// kind, so a rename takes the old kind out of its row (and out of its owed
// entry, pkg/glossary TestOwedNamesAreTheRowsOwn).
func TestCatalogKindsAreNamed(t *testing.T) {
	kinds := glossary.Names(func(r glossary.Row) []string { return r.Kinds })
	real := map[string]bool{}
	for _, e := range starter.Entries() {
		real[e.Kind] = true
		if !kinds[e.Kind] {
			t.Errorf("catalog entry %s has kind %q, which no glossary row names (pkg/glossary/names.yaml kinds)", e.Name, e.Kind)
		}
	}
	for _, k := range block.Kinds() {
		real[string(k.Kind)] = true
	}
	for k := range kinds {
		if !real[k] {
			t.Errorf("glossary kind %q is no block kind and no catalog entry kind: delete it from its row (pkg/glossary/names.yaml)", k)
		}
	}
}

// glossaryRow is one row of docs/glossary.md: every anchor it holds, its
// Word cell and its "In the dashboard" cell.
var glossaryRow = regexp.MustCompile(`(?m)^\| ((?:<a id="[^"]+"></a>)+)([^|]+?) \| .* \| ([^|]*?) \|$`)

// TestGlossaryPageMatchesNames: each row's anchor is a docs/glossary.md row
// whose Word is the row's name and whose dashboard cell is the row's first
// dashboard label, or "—" where the dashboard says the same word or shows
// only actions for it.
func TestGlossaryPageMatchesNames(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), glossaryPage))
	if err != nil {
		t.Fatal(err)
	}
	type cells struct{ word, dash string }
	page := map[string]cells{}
	anchor := regexp.MustCompile(`<a id="([^"]+)"></a>`)
	for _, m := range glossaryRow.FindAllStringSubmatch(string(raw), -1) {
		for _, a := range anchor.FindAllStringSubmatch(m[1], -1) {
			page[a[1]] = cells{m[2], m[3]}
		}
	}
	for _, r := range glossary.Rows() {
		if r.Glossary == "" {
			continue
		}
		c, ok := page[r.Glossary]
		if !ok {
			t.Errorf("row %s: %s has no row #%s", r.ID, glossaryPage, r.Glossary)
			continue
		}
		if !strings.EqualFold(c.word, r.Name) {
			t.Errorf("row %s: %s#%s says %q, the row's name is %q", r.ID, glossaryPage, r.Glossary, c.word, r.Name)
		}
		if c.dash != "—" && (len(r.Dashboard) == 0 || c.dash != r.Dashboard[0]) {
			t.Errorf("row %s: %s#%s shows %q in the dashboard column, want the row's first dashboard label %v or —", r.ID, glossaryPage, r.Glossary, c.dash, r.Dashboard)
		}
	}
}

var ownerRe = regexp.MustCompile(`^W(1[0-3]|[1-9])$`)

// TestNameAllowlistShrinks: every allowlist entry names a rule, a path, the
// workstream that removes it and why, and its count is the hits it covers:
// more is new drift, fewer asks to lower the count, none is stale.
func TestNameAllowlistShrinks(t *testing.T) {
	rules, _ := nameRules()
	known := map[string]bool{}
	for _, r := range rules {
		known[r.ID] = true
	}
	got := findNames(t).allowed
	for i, a := range allowlist(t) {
		where := "allowlist " + a.Rule + " " + a.Path
		switch {
		case !known[a.Rule]:
			t.Errorf("%s: no glossary row retires %s", where, a.Rule)
		case a.Path == "" || a.Why == "" || !ownerRe.MatchString(a.Owner):
			t.Errorf("%s: an entry names a path, why and its owner W1-W13 (got owner %q)", where, a.Owner)
		case got[i] == 0:
			t.Errorf("%s: stale, no hit left: delete the entry", where)
		case got[i] != a.Count:
			t.Errorf("%s: count %d, hits %d: set count to %d (new drift is fixed, never counted in)", where, a.Count, got[i], got[i])
		}
	}
}

// TestNoNameAllowlistAtRelease fails the release's final gate
// (PACTO_WAVE_FINAL=1) on any allowlist entry a workstream still owes.
func TestNoNameAllowlistAtRelease(t *testing.T) {
	var owed []string
	for _, a := range allowlist(t) {
		owed = append(owed, a.Rule+" "+a.Path+" ("+a.Owner+", "+strconv.Itoa(a.Count)+")")
	}
	if os.Getenv("PACTO_WAVE_FINAL") != "1" {
		t.Skip("owed until the release's final gate: " + strings.Join(owed, ", "))
	}
	for _, o := range owed {
		t.Error(o)
	}
}

// TestFormerlyNoteIsTheRowsOwn: a retired word is spared only inside its own
// row's "Formerly" sentence of the glossary page.
func TestFormerlyNoteIsTheRowsOwn(t *testing.T) {
	rules, rowOf := nameRules()
	var gitless []vocabRule
	for _, r := range rules {
		if r.ID == "ociops/gitlessops" {
			gitless = append(gitless, r)
		}
	}
	page := `| <a id="ociops"></a>OCIOps | The registry decides. Formerly GitlessOps. Unlike GitlessOps | — |` + "\n" +
		`| <a id="gitops"></a>GitOps | Formerly GitlessOps. | — |`
	var kept []string
	for _, h := range vocabHits(gitless, lineTexts("docs", glossaryPage, page)) {
		if !formerlyNote(h, rowOf[h.rule.ID]) {
			kept = append(kept, strconv.Itoa(h.line)+":"+strconv.Itoa(h.col))
		}
	}
	if strings.Join(kept, " ") != "1:80 2:39" {
		t.Errorf("only the OCIOps row's Formerly sentence spares GitlessOps; kept %v", kept)
	}
}

// dashboardCopy is the surface of the dashboard's own copy checks.
const dashboardCopy = "dashboard-copy"

// copyWords are the retired words the dashboard's copy checks hold: each
// that lists dashboard-copy, and each every surface reads once no allowlist
// entry holds it any more.
func copyWords(list []allowed) []glossary.Retired {
	owed := map[string]bool{}
	for _, a := range list {
		owed[a.Rule] = true
	}
	var out []glossary.Retired
	for _, r := range glossary.Rows() {
		for _, w := range r.Retired {
			if slices.Contains(w.Surfaces, dashboardCopy) || len(w.Surfaces) == 0 && !owed[r.ID+"/"+w.ID] {
				out = append(out, w)
			}
		}
	}
	return out
}

// nameAliases are the words a person may search the dashboard glossary with,
// each to its row's lexicon entry: the row's own search words and those of
// the words it retired.
func nameAliases() map[string]string {
	out := map[string]string{}
	for _, r := range glossary.Rows() {
		for _, s := range r.Search {
			out[s] = r.Lexicon
		}
		for _, w := range r.Retired {
			for _, s := range w.Search {
				out[s] = r.Lexicon
			}
		}
	}
	return out
}

// namesMirror is the dashboard's copy of the glossary's names.
const namesMirror = "pkg/dashboard/frontend/src/lib/generated/names.json"

// TestNamesMirror fails when the glossary's names (pkg/glossary) or the
// allowlist change and the dashboard's copy does not: the labels a screen
// may show, the retired words its copy checks hold and the words its
// glossary search still finds. UPDATE_STATES=1 rewrites it.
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
	for _, w := range copyWords(allowlist(t)) {
		flags := ""
		if w.IgnoreCase {
			flags = "i"
		}
		words = append(words, banned{w.ID, w.Word, flags})
		synonyms = append(synonyms, w.Search...)
	}
	slices.Sort(labels)
	b, err := json.MarshalIndent(struct {
		Labels   []string          `json:"labels"`
		Banned   []banned          `json:"banned"`
		Synonyms []string          `json:"synonyms"`
		Aliases  map[string]string `json:"aliases"`
	}{slices.Compact(labels), words, synonyms, nameAliases()}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	b = append(b, '\n')
	file := filepath.Join(repoRoot(t), namesMirror)
	if os.Getenv("UPDATE_STATES") == "1" {
		if err := os.WriteFile(file, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, b) {
		t.Fatalf("%s is not the glossary's names (%v): run UPDATE_STATES=1 go test ./tests/architecture -run NamesMirror", namesMirror, err)
	}
}
