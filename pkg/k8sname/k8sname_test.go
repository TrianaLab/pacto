package k8sname

import (
	"strings"
	"testing"
)

func TestLabelAndSubdomain(t *testing.T) {
	a := func(n int) string { return strings.Repeat("a", n) }
	for in, want := range map[string][2]bool{ // {Label, Subdomain}
		a(62):                               {true, true},
		a(63):                               {true, true},
		a(64):                               {false, true},
		a(63) + "." + a(63):                 {false, true},
		a(254):                              {false, false},
		strings.Repeat(a(62)+".", 4) + a(1): {false, true}, // 253
		"Abc":                               {false, false},
		"-abc":                              {false, false},
		"abc-":                              {false, false},
		".abc":                              {false, false},
		"a.b":                               {false, true},
		"a..b":                              {false, false},
		"":                                  {false, false},
		"a-b0":                              {true, true},
	} {
		if Label(in) != want[0] || Subdomain(in) != want[1] {
			t.Errorf("%q (len %d): Label=%v Subdomain=%v, want %v", in, len(in), Label(in), Subdomain(in), want)
		}
	}
}
