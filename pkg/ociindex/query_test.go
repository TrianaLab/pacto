package ociindex

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func synced(t *testing.T, f *fakeRegistry, paths ...string) *Index {
	t.Helper()
	ix := New(f, Options{Now: func() time.Time { return t0 }})
	for _, p := range paths {
		if err := ix.Sync(t.Context(), p); err != nil {
			t.Fatal(err)
		}
	}
	return ix
}

func TestQueryFilters(t *testing.T) {
	f := seed()
	f.tag("docker.io/acme/orders", "v1", desc("o1", "bundle", time.Time{}))
	ix := synced(t, f, repoPath, "docker.io/acme/orders")
	for _, tc := range []struct {
		name string
		q    Query
		want []string
	}{
		{"all", Query{}, []string{"s0", "r4", "r3", "r2", "r1", "r0", "b1", "o1"}},
		{"registry", Query{Registry: "docker.io"}, []string{"o1"}},
		{"repository", Query{Repository: "acme/payments", Kind: "bundle"}, []string{"b1"}},
		{"kind", Query{Kind: "signature"}, []string{"s0"}},
		{"object", Query{Object: "r2"}, []string{"r2"}},
		{"subject", Query{Subject: digestOf("r0")}, []string{"s0"}},
		{"since", Query{Since: t0.Add(4 * time.Hour)}, []string{"s0", "r4", "r3"}},
		{"until", Query{Until: t0.Add(time.Hour)}, []string{"b1", "o1"}},
		{"window", Query{Since: t0.Add(2 * time.Hour), Until: t0.Add(4 * time.Hour)}, []string{"r2", "r1"}},
		{"no match", Query{Actor: "nobody"}, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := digests(all(t, ix, tc.q).Entries); !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestQueryPagesWithACursor(t *testing.T) {
	f := seed()
	for i := range 3 { // equal times: the key orders them
		f.refer(repoPath, digestOf("b1"), desc("e"+string(rune('a'+i)), "record", t0.Add(time.Hour)))
	}
	ix := synced(t, f, repoPath)
	want := digests(all(t, ix, Query{}).Entries)
	var got []string
	q := Query{Limit: 3}
	for {
		p := all(t, ix, q)
		got = append(got, digests(p.Entries)...)
		if p.Next == "" {
			break
		}
		q.Cursor = p.Next
	}
	if !slices.Equal(got, want) || len(got) != 10 {
		t.Fatalf("paged %v, want %v", got, want)
	}
}

func TestQueryReturnsCopies(t *testing.T) {
	ix := synced(t, seed(), repoPath)
	p := all(t, ix, Query{Kind: "bundle"})
	p.Entries[0].Tags[0] = "mutated"
	if got := all(t, ix, Query{Kind: "bundle"}).Entries[0].Tags[0]; got != "v1" {
		t.Fatalf("tags = %q", got)
	}
}

func TestQueryLimit(t *testing.T) {
	f := newFake()
	for i := range MaxLimit + 5 {
		f.tag(repoPath, "t"+time.Duration(i).String(), desc("n"+time.Duration(i).String(), "bundle", t0))
	}
	f.page = MaxLimit
	ix := synced(t, f, repoPath)
	if p := all(t, ix, Query{}); len(p.Entries) != DefaultLimit || p.Next == "" {
		t.Fatalf("default limit gave %d", len(p.Entries))
	}
	if p := all(t, ix, Query{Limit: 1 << 20}); len(p.Entries) != MaxLimit {
		t.Fatalf("clamped limit gave %d", len(p.Entries))
	}
}

func TestQueryBadCursor(t *testing.T) {
	ix := synced(t, seed(), repoPath)
	for _, c := range []string{"!!", "bm90IGpzb24", "e30"} { // not base64, not JSON, no digest
		if _, err := ix.Query(Query{Cursor: c}); !errors.Is(err, ErrBadCursor) {
			t.Fatalf("cursor %q: err = %v", c, err)
		}
	}
}

func TestQueryUnknownScopes(t *testing.T) {
	f := seed()
	f.tag("docker.io/acme/orders", "v1", desc("o1", "bundle", t0))
	ix := synced(t, f, repoPath)
	if err := ix.Notify("docker.io/acme/orders", "x"); err != nil { // tracked, never synced
		t.Fatal(err)
	}
	p := all(t, ix, Query{Registry: "quay.io", Repository: "acme/none"})
	if p.Complete || !slices.Equal(p.Unknown, []string{"quay.io/acme/none: not indexed"}) || len(p.Entries) != 0 {
		t.Fatalf("untracked = %+v", p)
	}
	p = all(t, ix, Query{})
	if p.Complete || !slices.Equal(p.Unknown, []string{"docker.io/acme/orders: never synced"}) || !p.AsOf.Equal(t0) {
		t.Fatalf("never synced = %+v", p)
	}
}

func TestQueryAsOfIsTheOldest(t *testing.T) {
	f := seed()
	f.tag("docker.io/acme/orders", "v1", desc("o1", "bundle", t0))
	now := t0.Add(time.Hour)
	ix := New(f, Options{Now: func() time.Time { return now }})
	ctx := t.Context()
	if err := ix.Sync(ctx, "docker.io/acme/orders"); err != nil {
		t.Fatal(err)
	}
	now = t0.Add(2 * time.Hour)
	if err := ix.Sync(ctx, repoPath); err != nil {
		t.Fatal(err)
	}
	if p := all(t, ix, Query{}); !p.AsOf.Equal(t0.Add(time.Hour)) {
		t.Fatalf("asOf = %v", p.AsOf)
	}
}

func TestQueryCursorAcrossRepositories(t *testing.T) {
	f := newFake()
	for _, p := range []string{"r.io/acme/x", "r.io/acme/x-y", "r.io/acme/x/z"} {
		f.tag(p, "v1", desc("same", "bundle", t0))
	}
	ix := synced(t, f, "r.io/acme/x", "r.io/acme/x-y", "r.io/acme/x/z")
	var got []string
	q := Query{Limit: 1}
	for {
		p := all(t, ix, q)
		for _, e := range p.Entries {
			got = append(got, e.Repository)
		}
		if p.Next == "" {
			break
		}
		q.Cursor = p.Next
	}
	if !slices.Equal(got, []string{"acme/x", "acme/x-y", "acme/x/z"}) {
		t.Fatalf("paged %v", got)
	}
}

// TestTagsReadEveryTagWithItsCoverage: Tags lists every tag of a synced
// repository, one past the window included, and reads Unknown, never empty,
// for a repository never synced or whose last sync failed.
func TestTagsReadEveryTagWithItsCoverage(t *testing.T) {
	f := newFake()
	f.tag("r.io/acme/svc", "1.0.0", desc("a", "bundle", t0.AddDate(-1, 0, 0)))
	f.tag("r.io/acme/svc", "1.1.0", desc("b", "bundle", t0))
	ix := synced(t, f, "r.io/acme/svc")
	if tags, c := ix.Tags("r.io/acme/svc"); !c.Complete || !slices.Equal(tags, []string{"1.0.0", "1.1.0"}) || c.AsOf.IsZero() {
		t.Fatalf("%v %+v", tags, c)
	}
	if tags, c := ix.Tags("r.io/acme/other"); c.Complete || tags != nil {
		t.Fatalf("never synced: %v %+v", tags, c)
	}
	f.fail = errors.New("registry down")
	_ = ix.Sync(t.Context(), "r.io/acme/svc")
	if _, c := ix.Tags("r.io/acme/svc"); c.Complete || len(c.Unknown) != 1 {
		t.Fatalf("failed sync: %+v", c)
	}
}
