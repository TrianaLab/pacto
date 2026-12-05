package boundio

import (
	"errors"
	"strings"
	"testing"
)

func TestReadAll(t *testing.T) {
	if b, err := ReadAll(strings.NewReader("abcd"), 4); err != nil || string(b) != "abcd" {
		t.Fatalf("at the bound: %q %v", b, err)
	}
	if b, err := ReadAll(strings.NewReader("abcde"), 4); !errors.Is(err, ErrTooLarge) || b != nil || !strings.Contains(err.Error(), "4 bytes") {
		t.Fatalf("one byte over: %q %v", b, err)
	}
}
