package finding

import (
	"strings"
	"testing"
)

// TestEveryCodeHasWords: every registry code reads as one sentence and one
// fix, each a sentence with a full stop, and no word is set for
// a code the registry does not hold.
func TestEveryCodeHasWords(t *testing.T) {
	for _, r := range Registry() {
		for what, s := range map[string]string{"sentence": r.Say, "fix": r.Fix} {
			if !strings.HasSuffix(s, ".") {
				t.Errorf("%s: %s %q", r.Code, what, s)
			}
		}
	}
	for c := range words {
		if CategoryOf(c) == "" {
			t.Errorf("%s is worded and not in the registry", c)
		}
	}
	if _, ok := WordsOf("NO_SUCH_CODE"); ok {
		t.Error("an unknown code has words")
	}
}

// TestCaseWords: an attention code's case reads with the service's name, and
// a case nobody worded has no words.
func TestCaseWords(t *testing.T) {
	w, ok := CaseWords("PROVISIONING_NONCONFORMANT", "Workload does not read its connection Secret", "pay")
	if !ok || !strings.Contains(w.Say, "no workload of pay reads its connection Secret") || !strings.HasPrefix(w.Fix, "Deliver the version of pay") {
		t.Fatalf("%+v %v", w, ok)
	}
	if w, _ := CaseWords("PROVISIONING_NONCONFORMANT", "Resource differs from its request", "pay"); !strings.Contains(w.Say, "differs from what pay asked for") {
		t.Fatalf("%+v", w)
	}
	if _, ok := CaseWords("PROVISIONING_NONCONFORMANT", "Other", "pay"); ok {
		t.Fatal("an unworded case has words")
	}
	if sentence(" ") != "" {
		t.Fatal("an empty sentence")
	}
}
