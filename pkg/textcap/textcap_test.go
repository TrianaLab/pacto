package textcap

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestRunes(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"abc", "abc"},
		{"abcd", "abc…"},
		{"ñññ", "ñññ"},
		{"ññññ", "ñññ…"},
		{"", ""},
	} {
		if got := Runes(tc.in, 3, "…"); got != tc.want {
			t.Errorf("Runes(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	// A multi-byte rune straddling the cut stays whole.
	s := strings.Repeat("a", 9) + "é" + "tail"
	if got := Runes(s, 10, ""); !utf8.ValidString(got) || got != strings.Repeat("a", 9)+"é" {
		t.Errorf("Runes cut = %q", got)
	}
}
