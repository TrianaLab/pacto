package glossary

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// jsOnly is syntax RE2 reads that the dashboard's JavaScript RegExp reads
// another way or refuses: inline flags, named groups in Go's spelling and
// the \A \z anchors.
var jsOnly = regexp.MustCompile(`\(\?[imsU]|\(\?P<|\\[Az]`)

// TestRowsAreWellFormed: every row has a unique id and its one name, every
// retired word a unique rule id and a pattern both Go and the dashboard read.
func TestRowsAreWellFormed(t *testing.T) {
	ids, rules := map[string]bool{}, map[string]bool{}
	for _, r := range Rows() {
		if r.ID == "" || r.Name == "" || r.Concept == "" {
			t.Errorf("row %q: a row states its id, concept and name", r.ID)
		}
		if ids[r.ID] {
			t.Errorf("row %q twice", r.ID)
		}
		ids[r.ID] = true
		if len(r.Search) > 0 && r.Lexicon == "" {
			t.Errorf("row %q: search words land on the row's lexicon entry, and the row names none", r.ID)
		}
		for _, w := range r.Retired {
			rule := r.ID + "/" + w.ID
			if w.ID == "" || rules[rule] {
				t.Errorf("%s: a retired word has a unique id", rule)
			}
			rules[rule] = true
			if len(w.Search) > 0 && r.Lexicon == "" {
				t.Errorf("%s: search words land on the row's lexicon entry, and the row names none", rule)
			}
			if _, err := regexp.Compile(w.Word); err != nil || jsOnly.MatchString(w.Word) {
				t.Errorf("%s: %q is no pattern Go and JavaScript share (%v); case goes in ignoreCase", rule, w.Word, err)
			}
		}
	}
}

var ownerRe = regexp.MustCompile(`^W(1[0-3]|[1-9])$`)

// TestOwedNamesAreTheRowsOwn: every owed name is a cli, mcp or kinds entry
// of its row (or an answer field path, service.domain), with the name it
// becomes, why and the workstream that renames it. The inventory tests beside
// each surface fail a row name the surface no longer registers, so a rename
// takes the old name out of the row and this test then fails the owed entry
// until it is deleted.
func TestOwedNamesAreTheRowsOwn(t *testing.T) {
	for _, r := range Rows() {
		listed := map[string]bool{}
		for _, n := range slices.Concat(r.CLI, r.MCP, r.Kinds) {
			listed[n] = true
		}
		for _, o := range r.Owed {
			where := r.ID + " owes " + o.Name
			switch {
			case !listed[o.Name] && !fieldPath.MatchString(o.Name):
				t.Errorf("%s: no cli, mcp or kinds entry of the row says it (renamed already? delete the entry)", where)
			case o.Becomes == "" || o.Why == "" || !ownerRe.MatchString(o.Owner):
				t.Errorf("%s: an owed name says what it becomes, why and its owner W1-W13 (got owner %q)", where, o.Owner)
			}
		}
	}
}

// fieldPath is an answer field an owed entry names (service.domain).
var fieldPath = regexp.MustCompile(`^[a-z]+\.[a-zA-Z.]+$`)

// TestNoOwedNameAtRelease fails the release's final gate (PACTO_WAVE_FINAL=1)
// on any name a workstream still owes a rename.
func TestNoOwedNameAtRelease(t *testing.T) {
	var owed []string
	for _, r := range Rows() {
		for _, o := range r.Owed {
			owed = append(owed, o.Name+" -> "+o.Becomes+" ("+o.Owner+")")
		}
	}
	if os.Getenv("PACTO_WAVE_FINAL") != "1" {
		t.Skip("owed until the release's final gate: " + strings.Join(owed, ", "))
	}
	for _, o := range owed {
		t.Error(o)
	}
}

// TestNamesAndPatterns: Names is every name a pick returns over the rows, a
// retired word reads as written or in any case, and an unreadable names.yaml
// stops the program at its first use.
func TestNamesAndPatterns(t *testing.T) {
	var want []string
	for _, r := range Rows() {
		want = append(want, r.Name)
	}
	if got := Names(func(r Row) []string { return []string{r.Name} }); len(got) != len(slices.Compact(slices.Sorted(slices.Values(want)))) || !got[want[0]] {
		t.Errorf("Names = %d names, want %d", len(got), len(want))
	}
	if !(Retired{Word: "cost"}).Regexp().MatchString("cost") || (Retired{Word: "cost"}).Regexp().MatchString("Cost") || !(Retired{Word: "cost", IgnoreCase: true}).Regexp().MatchString("Cost") {
		t.Error("Regexp: a word reads as written, and in any case with IgnoreCase")
	}
	defer func(b []byte) { namesYAML = b }(namesYAML)
	namesYAML = []byte("{")
	defer func() {
		if recover() == nil {
			t.Error("an unreadable names.yaml does not panic")
		}
	}()
	load()
}

// TestNoun: a kind is named by its concept's row, its plural the row's or
// an s, and a kind no row names by itself.
func TestNoun(t *testing.T) {
	for _, c := range []struct {
		kind string
		n    int
		want string
	}{{"policy", 2, "gates"}, {"policy", 1, "gate"}, {"ladder", 0, "paths to production"}, {"stage", 3, "Stages"}, {"zzz", 2, "zzzs"}} {
		if got := Noun(c.kind, c.n); got != c.want {
			t.Errorf("Noun(%s, %d) = %q, want %q", c.kind, c.n, got, c.want)
		}
	}
}
