package contract

import (
	"fmt"
	"testing"
)

// TestParseRangeMemo: a range parses once, and past rangeMemoMax distinct
// ranges the rest parse each time, so arbitrary ranges cannot grow the memo
// without limit.
func TestParseRangeMemo(t *testing.T) {
	a, _ := ParseRange("^1.2.0")
	b, _ := ParseRange("^1.2.0")
	if a.constraint != b.constraint {
		t.Error("the second parse of a range did not reuse the first")
	}
	rangeMemoN.Store(rangeMemoMax)
	defer rangeMemoN.Store(0)
	r, err := ParseRange(fmt.Sprintf(">=%d.0.0", rangeMemoMax+7))
	if err != nil || !r.Contains(fmt.Sprintf("%d.0.0", rangeMemoMax+7)) {
		t.Fatalf("a range past the bound: %v", err)
	}
	if _, kept := rangeMemo.Load(r.raw); kept {
		t.Error("a range past the bound was kept")
	}
}
