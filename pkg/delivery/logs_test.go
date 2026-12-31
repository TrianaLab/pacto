package delivery

import (
	"reflect"
	"testing"
)

func TestLogLines(t *testing.T) {
	if got := LogLines("a\nb\n"); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("got %q", got)
	}
	if got := LogLines(""); got == nil || len(got) != 0 {
		t.Fatalf("empty: %q", got)
	}
}
