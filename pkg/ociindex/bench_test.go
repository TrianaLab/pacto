package ociindex

import (
	"fmt"
	"testing"
	"time"
)

// benchFake holds n artifacts: one tagged bundle per ten, each with nine
// records referring to it.
func benchFake(n int) *fakeRegistry {
	f := newFake()
	f.page = 100
	for b := range n / 10 {
		name := fmt.Sprintf("b%d", b)
		f.tag(repoPath, name, desc(name, "bundle", t0))
		for r := range 9 {
			f.refer(repoPath, digestOf(name), desc(fmt.Sprintf("%sr%d", name, r), "record", t0.Add(time.Duration(b*9+r)*time.Second)))
		}
	}
	return f
}

func benchSizes(b *testing.B, run func(b *testing.B, n int)) {
	for _, n := range []int{10_000, 100_000} {
		b.Run(fmt.Sprintf("%dk", n/1000), func(b *testing.B) { run(b, n) })
	}
}

func BenchmarkInitialWalk(b *testing.B) {
	benchSizes(b, func(b *testing.B, n int) {
		f := benchFake(n)
		for b.Loop() {
			if err := New(f, Options{}).Sync(b.Context(), repoPath); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkDeltaSync(b *testing.B) {
	benchSizes(b, func(b *testing.B, n int) {
		ix := New(benchFake(n), Options{})
		if err := ix.Sync(b.Context(), repoPath); err != nil {
			b.Fatal(err)
		}
		for b.Loop() {
			if err := ix.Sync(b.Context(), repoPath); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkQueryFirstPage(b *testing.B) {
	benchSizes(b, func(b *testing.B, n int) {
		ix := New(benchFake(n), Options{})
		if err := ix.Sync(b.Context(), repoPath); err != nil {
			b.Fatal(err)
		}
		for b.Loop() {
			if p, err := ix.Query(Query{Kind: "record", Since: t0.Add(time.Hour)}); err != nil || len(p.Entries) != DefaultLimit {
				b.Fatalf("%d entries, %v", len(p.Entries), err)
			}
		}
	})
}
