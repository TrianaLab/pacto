package glossary

import (
	"regexp"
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
