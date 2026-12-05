package flagx

import (
	"flag"
	"slices"
	"testing"
)

func TestList(t *testing.T) {
	if got := SplitList(" a, ,b ,"); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("split %q", got)
	}
	if SplitList("") != nil {
		t.Fatal("empty is no item")
	}
	var dst []string
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	List(fs, &dst, "x", "")
	if err := fs.Parse([]string{"--x=a, b,", "--x", "c"}); err != nil || !slices.Equal(dst, []string{"a", "b", "c"}) {
		t.Fatalf("%v %q", err, dst)
	}
}
