package testutil

import (
	"testing"
	"time"
)

func TestMachineFactor(t *testing.T) {
	ms := time.Millisecond
	for _, c := range []struct {
		measured, reference time.Duration
		want                float64
	}{
		{10 * ms, 10 * ms, 1},   // the reference machine
		{5 * ms, 10 * ms, 1},    // a faster machine never tightens a budget
		{25 * ms, 10 * ms, 2.5}, // a slower one widens it by its slowness
		{100 * ms, 10 * ms, 4},  // up to the ceiling
		{10 * ms, 0, 1},         // no reference recorded
		{0, 10 * ms, 1},         // nothing measured
	} {
		if got := MachineFactor(c.measured, c.reference); got != c.want {
			t.Errorf("MachineFactor(%v, %v) = %v, want %v", c.measured, c.reference, got, c.want)
		}
	}
}

func TestScaleBudget(t *testing.T) {
	if got := ScaleBudget(200*time.Millisecond, 1); got != 200*time.Millisecond {
		t.Errorf("factor 1 = %v", got)
	}
	if got := ScaleBudget(200*time.Millisecond, 1.25); got != 250*time.Millisecond {
		t.Errorf("factor 1.25 = %v", got)
	}
	// 219.76 ms on a runner 1.3 times slower than the reference passes a
	// 200 ms budget; the same read on the reference machine does not.
	if took := 219758 * time.Microsecond; took <= ScaleBudget(200*time.Millisecond, 1) || took > ScaleBudget(200*time.Millisecond, MachineFactor(13*time.Millisecond, 10*time.Millisecond)) {
		t.Errorf("the scaled budget misjudges %v", took)
	}
}

func TestBudgetFactorInRange(t *testing.T) {
	if f := BudgetFactor(t); f < 1 || f > MaxMachineFactor {
		t.Errorf("factor %v outside [1, %v]", f, MaxMachineFactor)
	}
	if ReferenceWorkload(NewReferenceHeap()) <= 0 {
		t.Error("the reference workload produced nothing")
	}
}
