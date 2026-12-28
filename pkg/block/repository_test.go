package block

import (
	"context"
	"testing"
)

// TestIndexRepositoryReadsEveryWhere (unified audit RC95): the repository the organization index lists for a block (an
// adapter under adapters/<interface>/) is the one plan, base and removal read, never <registry>/<name>; an index that
// answers nothing keeps <registry>/<name>.
func TestIndexRepositoryReadsEveryWhere(t *testing.T) {
	const idx = "reg.io/acme/adapters/pg/x"
	head := Block{Ref: Ref{Repo: idx, Version: "1.0.0", Digest: "sha256:head"}, Kind: KindAdapter, Name: "x", Version: "1.0.0"}
	reg := (&fakeRegistry{}).add(head)
	index := func(_ context.Context, c Change) string {
		if c.Name == "x" {
			return idx
		}
		return ""
	}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindAdapter: &fakePlanner{}}, Registry: reg, Repository: index})
	c := Change{Kind: KindAdapter, Name: "x", Registry: "reg.io/acme", Edit: &Edit{Set: map[string]any{"service.summary": "d"}}}
	p, err := k.PlanChange(t.Context(), c)
	if err != nil || p.BaseDigest != "sha256:head" {
		t.Fatalf("plan read the index repository's head: %q %v", p.BaseDigest, err)
	}
	if d := draftOf(p); d.Ref.Repo != idx {
		t.Errorf("draft repository = %q, want %q", d.Ref.Repo, idx)
	}
	if b, err := k.Base(t.Context(), Plan{Change: c, BaseDigest: "sha256:head"}); err != nil || b.Ref.Repo != idx {
		t.Errorf("base = %+v %v, want the block at %s", b.Ref, err, idx)
	}
	if got := k.repoOf(t.Context(), Change{Kind: KindAdapter, Name: "y", Registry: "reg.io/acme"}); got != "reg.io/acme/y" {
		t.Errorf("an index that answers nothing: %q", got)
	}
	if r := removedRef(Change{Kind: KindAdapter, Name: "x", repo: idx, Version: "1.0.0"}); r.Repo != idx {
		t.Errorf("a removal names %q, want %q", r.Repo, idx)
	}
}
