package refusal

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// TestSentenceProperty: every refusal's message is a sentence once New
// words it: a full stop last, an English word capitalised and a value left
// as written, the same answer twice (idempotent). WithMessage and WithCause
// keep the rule.
func TestSentenceProperty(t *testing.T) {
	words := []string{"name the team", "a change window", "it's held", "the host", "no step", "Pacto cannot", "x"}
	values := []string{"values.x is outside", "--registry is required", "ghcr.io/acme is no registry", `"Bad" is no name`, "pay-api holds", "3 consumers", "web_1 is taken", "oci://x names", "<name> is", "camelCase is"}
	tails := []string{"", ".", " ", ": with a cause", "?"}
	for _, list := range [][]string{words, values} {
		for _, m := range list {
			for _, tail := range tails {
				checkSentence(t, m+tail)
			}
		}
	}
	r := New(NotFound, "p", "the repository holds nothing").WithCause(errSentinel("dial tcp: refused"))
	if r.Message != "The repository holds nothing: dial tcp: refused." || r.Served().Message != "The repository holds nothing: "+CauseHidden+"." {
		t.Errorf("WithCause: %q, served %q", r.Message, r.Served().Message)
	}
	m := New(NotFound, "p", "x")
	m.WithMessage(Clause("the host is held.") + "; ask its team")
	if got := m.Message; got != "The host is held; ask its team." {
		t.Errorf("WithMessage: %q", got)
	}
	if Sentence("").String() != "" {
		t.Error("an empty message stays empty")
	}
}

// checkSentence holds Sentence's properties for one message in.
func checkSentence(t *testing.T, in string) {
	t.Helper()
	got := Sentence(in).String()
	if !strings.HasSuffix(got, ".") && !strings.HasSuffix(got, "?") {
		t.Errorf("%q: %q ends without a full stop", in, got)
	}
	if Sentence(got).String() != got {
		t.Errorf("%q: not idempotent: %q then %q", in, got, Sentence(got).String())
	}
	first, _ := utf8.DecodeRuneInString(got)
	orig, _ := utf8.DecodeRuneInString(strings.TrimSpace(in))
	word := plainWord.MatchString(strings.TrimSpace(in))
	if word && !unicode.IsUpper(first) {
		t.Errorf("%q: an English word stays lower case: %q", in, got)
	}
	if !word && first != orig {
		t.Errorf("%q: a value changed case: %q", in, got)
	}
	if r := New(NotFound, "p", in); r.Message != got {
		t.Errorf("New(%q) = %q, want %q", in, r.Message, got)
	}
}

type errSentinel string

func (e errSentinel) Error() string { return string(e) }
