package validation

import "testing"

// Sentence says a message as a field says it: a capital first and a full stop last, blank stays blank.
func TestSentence(t *testing.T) {
	for in, want := range map[string]string{"": "", "  ": "", "value too long": "Value too long.", "élan.": "Élan.", " Done. ": "Done."} {
		if got := Sentence(in); got != want {
			t.Errorf("Sentence(%q) = %q, want %q", in, got, want)
		}
	}
}
