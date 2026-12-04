package digest

import (
	"strings"
	"testing"
)

func TestValid(t *testing.T) {
	h64, h96, h128 := strings.Repeat("a", 64), strings.Repeat("b", 96), strings.Repeat("c", 128)
	for in, want := range map[string]bool{
		"sha256:" + h64:                  true,
		"sha384:" + h96:                  false,
		"sha512:" + h128:                 false,
		"sha256:" + strings.ToUpper(h64): false,
		"sha256:" + h64[:63]:             false,
		"sha256:" + h64 + "0":            false,
		"sha256:":                        false,
		"sha256:" + h64[:63] + "g":       false,
		"SHA256:" + h64:                  false,
		h64:                              false,
		"x@sha256:" + h64:                false,
		"":                               false,
	} {
		if got := Valid(in); got != want {
			t.Errorf("Valid(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestOfHexShort(t *testing.T) {
	d := Of([]byte("pacto"))
	if !Valid(d) || Hex(d) != d[len(Prefix):] {
		t.Fatalf("Of = %q", d)
	}
	if got := Short(d); got != d[:len(Prefix)+12]+"…" {
		t.Fatalf("Short = %q", got)
	}
	for _, in := range []string{"sha256:0123456789ab", "", "plain", "sha256:abc"} {
		if Short(in) != in {
			t.Errorf("Short(%q) = %q, want it unchanged", in, Short(in))
		}
	}
	if Hex("plain") != "plain" {
		t.Fatal("Hex of text with no algorithm")
	}
}
