package ociindex

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
)

// aged: a bundle with two records inside a one-day window and three before
// it.
func aged() (*fakeRegistry, Options) {
	f := newFake()
	f.tag(repoPath, "v1", desc("b1", "bundle", t0))
	for i, at := range []time.Duration{-48, -72, -47, 1, 2} { // folded out of order
		r := desc(fmt.Sprintf("r%d", i), "record", t0.Add(at*time.Hour))
		r.Annotations[AnnObject] = "payments"
		r.Annotations[AnnAction] = "promote"
		f.refer(repoPath, digestOf("b1"), r)
	}
	now := t0.Add(12 * time.Hour)
	return f, Options{Window: 24 * time.Hour, Now: func() time.Time { return now }}
}

func TestEntriesPastTheWindowFold(t *testing.T) {
	f, opts := aged()
	ix := New(f, opts)
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	if got := digests(all(t, ix, Query{}).Entries); !slices.Equal(got, []string{"r4", "r3", "b1"}) {
		t.Fatalf("window = %v", got)
	}
	s, err := ix.Summaries(Query{Object: "payments"})
	if err != nil {
		t.Fatal(err)
	}
	want := Summary{Registry: "ghcr.io", Repository: "acme/payments", Object: "payments", Kind: "record", Count: 3,
		First: t0.Add(-72 * time.Hour), Last: t0.Add(-47 * time.Hour), Subject: digestOf("b1")}
	if len(s.Summaries) != 1 || s.Summaries[0] != want || !s.Complete {
		t.Fatalf("summaries = %+v", s)
	}
}

func TestDailyCountsSpanTheWindow(t *testing.T) {
	f, opts := aged()
	ix := New(f, opts)
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	c := ix.Count(Query{Kind: "record", Action: "promote"})
	days := map[time.Time]int{}
	for _, b := range c.Buckets {
		days[b.Day] = b.Count
	}
	day := func(d time.Duration) time.Time { return t0.Add(d * time.Hour).Truncate(24 * time.Hour) }
	if !c.Complete || days[day(-72)] != 1 || days[day(-48)] != 2 || days[day(1)] != 2 || len(days) != 3 {
		t.Fatalf("counts = %+v", c)
	}
	if c := ix.Count(Query{Since: t0, Until: t0.Add(time.Hour)}); len(c.Buckets) != 1 || c.Buckets[0].Count != 3 {
		t.Fatalf("one day = %+v", c)
	}
	if c := ix.Count(Query{Until: t0.Add(-71 * time.Hour)}); len(c.Buckets) != 1 || c.Buckets[0].Count != 1 {
		t.Fatalf("until = %+v", c)
	}
}

func TestADeltaNeverCountsAFoldedEntryTwice(t *testing.T) {
	f, opts := aged()
	ix := New(f, opts)
	ctx := t.Context()
	if err := ix.Sync(ctx, repoPath); err != nil {
		t.Fatal(err)
	}
	if err := ix.Notify(repoPath, digestOf("b1")); err != nil { // relists every record
		t.Fatal(err)
	}
	if err := ix.Notify(repoPath, digestOf("r0")); err != nil { // a folded digest: never read again
		t.Fatal(err)
	}
	if err := ix.Sync(ctx, repoPath); err != nil {
		t.Fatal(err)
	}
	if s, _ := ix.Summaries(Query{}); s.Summaries[0].Count != 3 {
		t.Fatalf("summaries = %+v", s.Summaries)
	}
	if got := f.count("manifest"); got != 1 {
		t.Fatalf("manifests read = %d, want 1 (the tag)", got)
	}
}

func TestTheClockFoldsEntries(t *testing.T) {
	f, opts := aged()
	now := t0.Add(12 * time.Hour)
	opts.Now = func() time.Time { return now }
	ix := New(f, opts)
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	now = now.Add(48 * time.Hour)
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	if got := digests(all(t, ix, Query{}).Entries); len(got) != 0 {
		t.Fatalf("window = %v", got)
	}
	s, _ := ix.Summaries(Query{})
	if len(s.Summaries) != 2 || s.Summaries[0].Count != 5 || s.Summaries[0].Last != t0.Add(2*time.Hour) || s.Summaries[1].Kind != "bundle" {
		t.Fatalf("summaries = %+v", s.Summaries)
	}
}

func TestReconcileRecountsTheSummaries(t *testing.T) {
	f, opts := aged()
	ix := New(f, opts)
	ctx := t.Context()
	if err := ix.Sync(ctx, repoPath); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.referrers[repoPath][digestOf("b1")] = f.referrers[repoPath][digestOf("b1")][1:] // r0 deleted
	f.mu.Unlock()
	if err := ix.Reconcile(ctx, repoPath); err != nil {
		t.Fatal(err)
	}
	if s, _ := ix.Summaries(Query{}); s.Summaries[0].Count != 2 || s.Summaries[0].First != t0.Add(-72*time.Hour) {
		t.Fatalf("summaries = %+v", s.Summaries)
	}
	if c := ix.Count(Query{Kind: "record"}); len(c.Buckets) != 3 {
		t.Fatalf("counts = %+v", c.Buckets)
	}
}

func TestFoldedEntriesAreBounded(t *testing.T) {
	f, opts := aged()
	opts.MaxCold = 2
	ix := New(f, opts)
	if err := ix.Sync(t.Context(), repoPath); !errors.Is(err, ErrFull) {
		t.Fatalf("err = %v", err)
	}
}

func TestSummariesPage(t *testing.T) {
	f, opts := aged()
	f.refer(repoPath, digestOf("b1"), desc("old", "signature", t0.Add(-100*time.Hour)))
	ix := New(f, opts)
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	p, err := ix.Summaries(Query{Limit: 1})
	if err != nil || len(p.Summaries) != 1 || p.Summaries[0].Kind != "record" || p.Next == "" {
		t.Fatalf("page 1 = %+v, %v", p, err)
	}
	p, err = ix.Summaries(Query{Limit: 1, Cursor: p.Next})
	if err != nil || len(p.Summaries) != 1 || p.Summaries[0].Kind != "signature" || p.Next != "" {
		t.Fatalf("page 2 = %+v, %v", p, err)
	}
	if _, err := ix.Summaries(Query{Cursor: "!"}); !errors.Is(err, ErrBadCursor) {
		t.Fatalf("err = %v", err)
	}
}

func TestHistoryReadsOneSubjectFromTheRegistry(t *testing.T) {
	f, opts := aged()
	ix := New(f, opts)
	ctx := t.Context()
	p, err := ix.History(ctx, repoPath, digestOf("b1"), Query{Limit: 3})
	if err != nil || !slices.Equal(digests(p.Entries), []string{"r4", "r3", "r2"}) || p.Next == "" || !p.Complete {
		t.Fatalf("page 1 = %+v, %v", p, err)
	}
	p, err = ix.History(ctx, repoPath, digestOf("b1"), Query{Cursor: p.Next})
	if err != nil || !slices.Equal(digests(p.Entries), []string{"r0", "r1"}) || p.Next != "" {
		t.Fatalf("page 2 = %+v, %v", p, err)
	}
	if got := len(all(t, ix, Query{}).Entries); got != 0 {
		t.Fatalf("History indexed %d entries", got)
	}
}

func TestHistoryReadsTheTagSchema(t *testing.T) {
	f := newFake()
	f.noAPI[repoPath] = true
	b1 := digestOf("b1")
	f.tag(repoPath, "sha256-"+b1[len("sha256:"):], Descriptor{Digest: digestOf("i1"),
		Manifests: []Descriptor{desc("t1", "signature", t0), desc("t2", "signature", t0.Add(time.Hour))}})
	ix := New(f, Options{})
	p, err := ix.History(t.Context(), repoPath, b1, Query{Kind: "signature"})
	if err != nil || !slices.Equal(digests(p.Entries), []string{"t2", "t1"}) || p.Entries[0].Subject != b1 {
		t.Fatalf("page = %+v, %v", p, err)
	}
	if _, err := New(f, Options{MaxEntries: 1}).History(t.Context(), repoPath, b1, Query{}); !errors.Is(err, ErrFull) {
		t.Fatalf("bounded: err = %v", err)
	}
	if _, err := ix.History(t.Context(), repoPath, digestOf("none"), Query{}); err == nil {
		t.Fatal("a missing referrers tag read as no referrers")
	}
}

func TestHistoryFailures(t *testing.T) {
	boom := errors.New("503")
	ix := New(&failOn{fakeRegistry: seed(), op: "referrers", err: boom}, Options{})
	if _, err := ix.History(t.Context(), repoPath, digestOf("b1"), Query{}); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if _, err := ix.History(t.Context(), repoPath, digestOf("b1"), Query{Cursor: "!"}); !errors.Is(err, ErrBadCursor) {
		t.Fatalf("err = %v", err)
	}
}

func TestNotifyReadsADigestPushedWithoutATag(t *testing.T) {
	f := seed()
	ix := New(f, Options{})
	ctx := t.Context()
	if err := ix.Sync(ctx, repoPath); err != nil {
		t.Fatal(err)
	}
	f.refer(repoPath, digestOf("b1"), desc("pushed", "record", t0))
	f.refer(repoPath, digestOf("pushed"), desc("sig", "signature", t0))
	if err := ix.Notify(repoPath, digestOf("pushed")); err != nil {
		t.Fatal(err)
	}
	if err := ix.Sync(ctx, repoPath); err != nil {
		t.Fatal(err)
	}
	e := all(t, ix, Query{Object: "pushed"}).Entries
	if len(e) != 1 || e[0].Subject != digestOf("b1") || len(all(t, ix, Query{Subject: digestOf("pushed")}).Entries) != 1 {
		t.Fatalf("entries = %+v", e)
	}
	if err := ix.Notify(repoPath, digestOf("gone")); err != nil {
		t.Fatal(err)
	}
	if err := ix.Sync(ctx, repoPath); err == nil {
		t.Fatal("an unreadable notified digest read as nothing")
	}
	if p := all(t, ix, Query{}); p.Complete {
		t.Fatalf("page = %+v", p)
	}
}

func TestAnnotationSchemaAndVerdict(t *testing.T) {
	f := newFake()
	d := desc("b1", "bundle", t0)
	d.Annotations[AnnAction], d.Annotations[AnnActor], d.Annotations[AnnObject] = "publish", "alice", "payments"
	f.tag(repoPath, "v1", d)
	var paths []string
	ix := New(f, Options{Verdict: func(_ context.Context, path string, d Descriptor) string {
		paths = append(paths, path)
		return "verified"
	}})
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	e := all(t, ix, Query{Action: "publish", Actor: "alice", Object: "payments", Verdict: "verified"}).Entries
	if len(e) != 1 || !slices.Equal(paths, []string{repoPath}) {
		t.Fatalf("entries = %+v, verifier paths %v", e, paths)
	}
}

// failSubject fails the referrers listing of one subject.
type failSubject struct {
	*fakeRegistry
	subject string
}

func (f failSubject) Referrers(ctx context.Context, path, subject string, fn func([]Descriptor) error) error {
	if subject == f.subject {
		return errors.New("503")
	}
	return f.fakeRegistry.Referrers(ctx, path, subject, fn)
}

func TestAFailedReconcileNeverCountsTwice(t *testing.T) {
	f, opts := aged()
	ix := New(f, opts)
	if err := ix.Sync(t.Context(), repoPath); err != nil {
		t.Fatal(err)
	}
	ix.reg = failSubject{fakeRegistry: f, subject: digestOf("r0")} // r0 is listed after b1 folded it again
	if err := ix.Reconcile(t.Context(), repoPath); err == nil {
		t.Fatal("the reconcile did not fail")
	}
	if s, _ := ix.Summaries(Query{}); s.Summaries[0].Count != 3 || s.Complete {
		t.Fatalf("summaries = %+v", s)
	}
}
