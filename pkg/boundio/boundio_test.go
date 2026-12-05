package boundio

import (
	"errors"
	"strings"
	"testing"
	"testing/iotest"
)

func TestReadAll(t *testing.T) {
	if b, err := ReadAll(strings.NewReader("abcd"), 4); err != nil || string(b) != "abcd" {
		t.Fatalf("at the bound: %q %v", b, err)
	}
	if b, err := ReadAll(strings.NewReader("abcde"), 4); !errors.Is(err, ErrTooLarge) || b != nil || !strings.Contains(err.Error(), "4 bytes") {
		t.Fatalf("one byte over: %q %v", b, err)
	}
	boom := errors.New("boom")
	if _, err := ReadAll(iotest.ErrReader(boom), 4); !errors.Is(err, boom) {
		t.Fatalf("a failed read: %v", err)
	}
}
