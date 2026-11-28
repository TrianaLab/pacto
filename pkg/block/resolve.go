package block

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// Edge is one block requiring another.
type Edge struct{ From, To Ref }

// Graph is a composition: every block reached and who requires whom.
type Graph struct {
	Blocks []Block
	Edges  []Edge
}

// Resolve reads refs and every block they require, by digest: a reference
// with no digest is BlockRefNotPinned, a block that requires itself through
// others is BlockCycle, and an unreadable one RegistryUnreadable. The graph
// holds every block that was read.
func (k *Kernel) Resolve(ctx context.Context, refs []Ref) (Graph, []refusal.Refusal) {
	w := &composition{k: k, ctx: ctx, seen: map[string]bool{}}
	for _, r := range refs {
		w.visit(r, nil)
	}
	return w.g, w.refused
}

// composition is one Resolve walk.
type composition struct {
	k       *Kernel
	ctx     context.Context
	g       Graph
	refused []refusal.Refusal
	seen    map[string]bool
}

// visit reads r, required along stack (repo@digest keys), then what it
// requires.
func (w *composition) visit(r Ref, stack []string) {
	key := r.Repo + "@" + cmp.Or(r.Digest, r.Version)
	if i := slices.Index(stack, key); i >= 0 {
		w.refused = append(w.refused, *refusal.New(refusal.BlockCycle, r.String(), strings.Join(append(slices.Clone(stack[i:]), key), " requires ")))
		return
	}
	if w.seen[key] {
		return
	}
	w.seen[key] = true
	b, err := w.k.resolve(w.ctx, r)
	if err != nil {
		w.refused = append(w.refused, *err)
		return
	}
	w.g.Blocks = append(w.g.Blocks, b)
	for _, q := range b.Requires {
		if q.Ref == "" {
			continue
		}
		to := ParseRef(q.Ref)
		w.g.Edges = append(w.g.Edges, Edge{From: r, To: to})
		w.visit(to, append(slices.Clone(stack), key))
	}
}
