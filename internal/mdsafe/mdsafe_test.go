package mdsafe

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCode(t *testing.T) {
	for in, want := range map[string]string{"": "—", "a": "`a`", "a`b": "``a`b``", "`x": "`` `x ``", "a\nb": "`a b`", "a\r\nb": "`a  b`", "a|b": "`a|b`"} {
		if got := Code(in); got != want {
			t.Errorf("Code(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCell(t *testing.T) {
	for in, want := range map[string]string{"": "—", "a | b `c`": "`` a \\| b `c` ``", "x": "`x`"} {
		if got := Cell(in); got != want {
			t.Errorf("Cell(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCap(t *testing.T) {
	long := strings.Repeat("é", 300)
	got := Cap(long, 200)
	if utf8.RuneCountInString(got) != 202 || !utf8.ValidString(got) {
		t.Errorf("Cap over 300 runes = %d runes", utf8.RuneCountInString(got))
	}
	if Cap("a`b", 200) != "``a`b``" || Cap("", 5) != "—" {
		t.Error("Cap does not keep Code's semantics")
	}
}

func TestFence(t *testing.T) {
	for in, want := range map[string]int{"": 3, "a ``` b": 4, "````": 5} {
		if got := Fence(in); got != strings.Repeat("`", want) {
			t.Errorf("Fence(%q) = %q", in, got)
		}
	}
}
