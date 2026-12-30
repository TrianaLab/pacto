package block

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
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
// others is BlockCycle, and an unreadable one RegistryUnreadable. A producer
// the registry does not hold is ProducerNotFound and one at a version its
// repository lacks ProducerVersionMissing; a required slot left empty is
// SlotRequired and one filled by a block of another kind SlotTypeMismatch.
// The graph holds every block that was read.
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
// requires. It answers the block read, false when it was not read here.
func (w *composition) visit(r Ref, stack []string) (Block, bool) {
	key := r.Repo + "@" + cmp.Or(r.Digest, r.Version)
	if i := slices.Index(stack, key); i >= 0 {
		w.refused = append(w.refused, *refusal.New(refusal.BlockCycle, r.String(), "The blocks require each other in a cycle: "+strings.Join(append(slices.Clone(stack[i:]), key), " requires ")))
		return Block{}, false
	}
	if w.seen[key] {
		return Block{}, false
	}
	w.seen[key] = true
	b, err := w.k.resolve(w.ctx, r)
	if err != nil {
		w.refused = append(w.refused, *err)
		return Block{}, false
	}
	w.g.Blocks = append(w.g.Blocks, b)
	for _, q := range b.Requires {
		switch {
		case q.Kind == RequirementProducer:
			_, refused := w.k.producerRule(w.ctx, q)
			w.refused = append(w.refused, refused...)
			continue
		case q.Ref == "":
			if isKind(q.Kind) && !q.Optional {
				w.refused = append(w.refused, *refusal.New(refusal.SlotRequired, "requires["+q.Name+"]",
					"slot "+q.Name+" takes a "+q.Kind+" block and none fills it").WithClosest(q.Kind))
			}
			continue
		}
		to := ParseRef(q.Ref)
		w.g.Edges = append(w.g.Edges, Edge{From: r, To: to})
		if got, read := w.visit(to, append(slices.Clone(stack), key)); read && isKind(q.Kind) && string(got.Kind) != q.Kind {
			w.refused = append(w.refused, *refusal.New(refusal.SlotTypeMismatch, "requires["+q.Name+"]",
				"slot "+q.Name+" takes a "+q.Kind+" block and "+q.Ref+" is a "+string(got.Kind)+" block").WithClosest(q.Kind))
		}
	}
	return b, true
}

// isKind is whether s names a registered block kind.
func isKind(s string) bool {
	return slices.ContainsFunc(Kinds(), func(k KindSpec) bool { return string(k.Kind) == s })
}

// producerRule checks one producer a block names and answers the block it
// resolves to: an observed producer is never resolved (Pacto never
// installs it); any other is pinned to a digest the registry holds. Only a
// registry that answers the digest missing makes it missing:
// ProducerNotFound when its repository holds no version, else
// ProducerVersionMissing. A read that failed is RegistryUnreadable, never a
// missing producer.
func (k *Kernel) producerRule(ctx context.Context, q Requirement) (Block, []refusal.Refusal) {
	if q.Observed != "" {
		return Block{}, nil
	}
	r := ParseRef(q.Ref)
	if r.Digest == "" {
		return Block{}, []refusal.Refusal{*refusal.New(refusal.BlockRefNotPinned, ProducersFile, "producer "+q.Name+" ("+q.Ref+") names no digest, so what it resolves to may change")}
	}
	if k.o.Registry == nil {
		return Block{}, []refusal.Refusal{*noRegistry()}
	}
	b, err := k.o.Registry.Resolve(ctx, r)
	switch {
	case err == nil:
		return b, nil
	case !errors.Is(err, ErrNotFound):
		return Block{}, []refusal.Refusal{*refusal.New(refusal.RegistryUnreadable, ProducersFile, "producer "+q.Name+": reading "+r.String()+": "+err.Error())}
	}
	head, err := k.o.Registry.Head(ctx, r.Repo)
	switch {
	case err != nil:
		return Block{}, []refusal.Refusal{*refusal.New(refusal.RegistryUnreadable, ProducersFile, "reading "+r.Repo+": "+err.Error())}
	case head == "":
		return Block{}, []refusal.Refusal{*refusal.New(refusal.ProducerNotFound, ProducersFile, "producer "+q.Name+": the registry holds no version in repository "+r.Repo)}
	}
	return Block{}, []refusal.Refusal{*refusal.New(refusal.ProducerVersionMissing, ProducersFile, "producer "+q.Name+": "+r.Repo+" holds no "+r.String())}
}

// ProducersFile is the bundle file that names what produces an offering.
const ProducersFile = producer.OfferingFile

// ReadProducers reads a producers file as the producers it names: one per
// environment by ref, named after the environment, or the one a detection
// observed, each with the cost the file declares (none, or unset). An
// implementing offering's file names the adapters it binds instead: one
// adapter requirement per binding path (adapter, adapterByClass.<class>,
// adapters.<env>.ref, adapters.<env>.classes.<class>), resolved by digest
// like any block it requires. A file producer.ParseBinding refuses is an
// error.
func ReadProducers(data []byte) ([]Requirement, error) {
	b, err := producer.ParseBinding(data)
	if err != nil {
		return nil, err
	}
	return requirements(b), nil
}

// requirements is the producers b names, environments in order.
func requirements(b producer.Binding) []Requirement {
	cost := b.Cost.Scalar(time.Now())
	out := make([]Requirement, 0, len(b.Producers)+1)
	for _, env := range slices.Sorted(maps.Keys(b.Producers)) {
		out = append(out, Requirement{Kind: RequirementProducer, Name: env, Ref: b.Producers[env], Cost: cost, Environments: []string{env}})
	}
	if o := b.Observed; o != nil {
		out = append(out, Requirement{Kind: RequirementProducer, Name: o.Name, Observed: o.Detection, Cost: cost})
	}
	refs := b.AdapterRefs()
	for _, at := range slices.Sorted(maps.Keys(refs)) {
		q := Requirement{Kind: string(KindAdapter), Name: at, Ref: refs[at], Cost: cost}
		if env, ok := strings.CutPrefix(at, "adapters."); ok {
			env, _, _ = strings.Cut(env, ".")
			q.Environments = []string{env}
		}
		out = append(out, q)
	}
	return out
}
