package block

import (
	"context"
	"errors"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// TestLiveLeg: a live test runs the kernel's Live on an adapter; another
// kind has none, a kernel with no Live (no caller's own cluster) answers
// LiveTestNeedsLocalCredentials and an error of Live fails the leg.
func TestLiveLeg(t *testing.T) {
	ad := Block{Ref: pinned("reg.io/acme/adapters/x"), Kind: KindAdapter, Name: "x", Version: "1.0.0"}
	gp := Block{Ref: pinned("reg.io/acme/paths/http"), Kind: KindGoldenPath, Name: "http", Version: "1.0.0"}
	reg := (&fakeRegistry{}).add(ad).add(gp)
	var asked LiveTest
	ok := func(_ context.Context, _ Block, lt LiveTest) (*adapterkit.LiveReport, error) {
		asked = lt
		return &adapterkit.LiveReport{Result: adapterkit.ResultPassed}, nil
	}
	lt := &LiveTest{Binding: "pg@staging"}
	if rep := NewKernel(Options{Registry: reg, Live: ok}).Test(t.Context(), ad.Ref, TestOptions{Live: lt}); rep.Live == nil || rep.Live.Result != adapterkit.ResultPassed || asked.Binding != "pg@staging" {
		t.Fatalf("adapter: %+v", rep.Live)
	}
	failing := func(context.Context, Block, LiveTest) (*adapterkit.LiveReport, error) { return nil, errors.New("down") }
	for name, tc := range map[string]struct {
		k    *Kernel
		b    Block
		code refusal.Code
	}{
		"other kind":    {NewKernel(Options{Registry: reg, Live: ok}), gp, refusal.ArgumentInvalid},
		"no cluster":    {NewKernel(Options{Registry: reg}), ad, refusal.LiveTestNeedsLocalCredentials},
		"live erroring": {NewKernel(Options{Registry: reg, Live: failing}), ad, refusal.ArgumentInvalid},
	} {
		rep := tc.k.Test(t.Context(), tc.b.Ref, TestOptions{Live: lt})
		if rep.Live == nil || rep.Live.Result != adapterkit.ResultFailed || rep.Live.Refusals[0].Code != tc.code {
			t.Errorf("%s: %+v", name, rep.Live)
		}
	}
}
