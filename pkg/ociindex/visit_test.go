package ociindex

import (
	"slices"
	"testing"
	"time"
)

func TestVisitReadsTheWindowAndMarksDanglingReferrers(t *testing.T) {
	f := seed()
	orphan := desc("orphan", "record", t0.Add(20*time.Hour))
	orphan.Subject = digestOf("gone")
	f.tag(repoPath, "orphan", orphan)
	ix := New(f, Options{})
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	var seen, dangling []string
	cov := ix.Visit(Query{Registry: "ghcr.io", Kind: "ignored"}, func(e *Entry, d bool) bool {
		seen = append(seen, e.Object)
		if d {
			dangling = append(dangling, e.Object)
		}
		return true
	})
	if !cov.Complete || len(seen) != 8 || !slices.Equal(dangling, []string{"orphan"}) {
		t.Fatalf("seen %v dangling %v coverage %+v", seen, dangling, cov)
	}
	n := 0
	ix.Visit(Query{}, func(*Entry, bool) bool { n++; return n < 2 })
	if n != 2 {
		t.Fatalf("visited %d after stop, want 2", n)
	}
	if cov := ix.Visit(Query{Registry: "other.io"}, func(*Entry, bool) bool { t.Fatal("out of scope"); return true }); !cov.Complete {
		t.Fatalf("empty scope coverage = %+v", cov)
	}
}

func TestVisitNeverCallsAReferrerDanglingInAnUnreadRepository(t *testing.T) {
	f := seed()
	orphan := desc("orphan", "record", t0)
	orphan.Subject = digestOf("gone")
	f.tag(repoPath, "orphan", orphan)
	ix := New(f, Options{})
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	if err := ix.Notify(repoPath, digestOf("b1")); err != nil {
		t.Fatal(err)
	}
	cov := ix.Visit(Query{}, func(_ *Entry, d bool) bool {
		if d {
			t.Fatal("a repository with subjects pending has no dangling referrer")
		}
		return true
	})
	if cov.Complete {
		t.Fatalf("coverage = %+v, want incomplete", cov)
	}
}
