//go:build ociindex_scale

package ociindex

import (
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"
)

// scaleObjects is the nightly fixture's objects: 1,000,000 referrers.
const scaleObjects = 10_000

// runsOf is the positive integer in env, or def.
func runsOf(env string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(env)); err == nil && n > 0 {
		return n
	}
	return def
}

// TestScaleBudgets runs the 1,000,000-referrer fixture and asserts the p95 of
// the initial walk, a delta, a first page and every consumer read, and the
// MCP page and heap bounds, against testdata/scale-budgets.json.
// Run it with make test-ociindex-budgets (nightly); OCIINDEX_SCALE_RUNS sets
// the walks measured.
func TestScaleBudgets(t *testing.T) {
	b := readBudgets(t)
	now := time.Now().UTC()
	reg := scaleFixture(now, scaleObjects)
	ctx := t.Context()
	base := heap()
	var ix *Index
	walk := measure(t, runsOf("OCIINDEX_SCALE_RUNS", 3), func() {
		ix = New(reg, Options{})
		if err := ix.SyncAll(ctx, scalePaths()); err != nil {
			t.Fatal(err)
		}
	})
	if p, _ := ix.Query(Query{}); !p.Complete {
		t.Fatalf("the walk is incomplete: %v", p.Unknown)
	}
	i := 0
	delta := measure(t, 20, func() {
		path := scalePaths()[i%3]
		name := fmt.Sprintf("new%d", i)
		reg.of(path).tag(path, name, desc(name, "bundle", now))
		i++
		if err := ix.SyncAll(ctx, scalePaths()); err != nil {
			t.Fatal(err)
		}
	})
	page := measure(t, 50, func() {
		if p, err := ix.Query(Query{Kind: "record", Since: now.Add(-7 * 24 * time.Hour)}); err != nil || len(p.Entries) != DefaultLimit {
			t.Fatalf("%d entries, %v", len(p.Entries), err)
		}
	})
	within(t, "initial walk", walk, b.InitialWalk)
	within(t, "delta", delta, b.Delta)
	within(t, "first page", page, b.FirstPage)
	assertConsumerBudgets(t, ix, b, now, scaleObjects, base)
}
