package main

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestTabRegistryFiltersByNameAsTheKernel holds the tab registry's name
// filter to the kernel's: a listing with a text lists exactly the blocks the
// unfiltered listing holds whose name the text matches, in its order.
func TestTabRegistryFiltersByNameAsTheKernel(t *testing.T) {
	w := testStoryWorld(t)
	reg := tabBlocks{own: producerBlocks(demoProducerBlocks()), q: func() *fleet.Query { return w.fold.cur.Load() }}
	for _, kind := range []block.Kind{block.KindService, ""} {
		all, err := reg.List(context.Background(), block.ListQuery{Kind: kind})
		if err != nil || len(all.Blocks) == 0 {
			t.Fatalf("kind %q: %d blocks (%v)", kind, len(all.Blocks), err)
		}
		seen := 0
		for _, b := range slices.DeleteFunc(slices.Clone(all.Blocks), func(b block.Block) bool { return b.Name == "" }) {
			for _, text := range []string{b.Name, b.Name[:1], "no-such-block"} {
				q := block.ListQuery{Kind: kind, Q: text}
				got, err := reg.List(context.Background(), q)
				want := slices.DeleteFunc(slices.Clone(all.Blocks), func(b block.Block) bool { return !q.Named(b.Name) })
				if err != nil || len(got.Blocks) != len(want) || len(want) > 0 && !reflect.DeepEqual(got.Blocks, want) {
					t.Fatalf("kind %q, text %q: %d blocks (%v), the unfiltered list filtered %d", kind, text, len(got.Blocks), err, len(want))
				}
				seen += len(want)
			}
		}
		if seen == 0 {
			t.Fatalf("kind %q: no text matched a block: the check holds nothing", kind)
		}
	}
}
