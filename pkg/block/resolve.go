package block

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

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
		w.refused = append(w.refused, *refusal.New(refusal.BlockCycle, r.String(), strings.Join(append(slices.Clone(stack[i:]), key), " requires ")))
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
			w.refused = append(w.refused, w.k.producerRule(w.ctx, q)...)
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

// producerRule checks one producer a block names: an observed producer is
// never resolved (Pacto never installs it); any other is pinned to a
// digest the registry holds. Only a registry that answers the digest
// missing makes it missing: ProducerNotFound when its repository holds no
// version, else ProducerVersionMissing. A read that failed is
// RegistryUnreadable, never a missing producer.
func (k *Kernel) producerRule(ctx context.Context, q Requirement) []refusal.Refusal {
	if q.Observed != "" {
		return nil
	}
	r := ParseRef(q.Ref)
	if r.Digest == "" {
		return []refusal.Refusal{*refusal.New(refusal.BlockRefNotPinned, ProducersFile, "producer "+q.Name+" ("+q.Ref+") names no digest, so what it resolves to may change")}
	}
	if k.o.Registry == nil {
		return []refusal.Refusal{*noRegistry()}
	}
	_, err := k.o.Registry.Resolve(ctx, r)
	switch {
	case err == nil:
		return nil
	case !errors.Is(err, ErrNotFound):
		return []refusal.Refusal{*refusal.New(refusal.RegistryUnreadable, ProducersFile, "producer "+q.Name+": reading "+r.String()+": "+err.Error())}
	}
	head, err := k.o.Registry.Head(ctx, r.Repo)
	switch {
	case err != nil:
		return []refusal.Refusal{*refusal.New(refusal.RegistryUnreadable, ProducersFile, "reading "+r.Repo+": "+err.Error())}
	case head == "":
		return []refusal.Refusal{*refusal.New(refusal.ProducerNotFound, ProducersFile, "producer "+q.Name+": the registry holds no version in repository "+r.Repo)}
	}
	return []refusal.Refusal{*refusal.New(refusal.ProducerVersionMissing, ProducersFile, "producer "+q.Name+": "+r.Repo+" holds no "+r.String())}
}

// ProducersFile is the bundle file that names what produces an offering.
const ProducersFile = "producers.yaml"

// maxProducers is the most producers one producers file names.
const maxProducers = 32

// ReadProducers reads a producers file: producers: [{name, ref}] or, for a
// producer a detection observed, [{name, observed}], each with the cost it
// declares (none, or unset) and the environments it makes the offering in
// (none for every one). An unknown key, an entry with no name or with
// neither or both of ref and observed, an environment two producers name,
// and more than maxProducers entries are refused.
func ReadProducers(data []byte) ([]Requirement, error) {
	var doc struct {
		Producers []struct {
			Name     string   `yaml:"name"`
			Ref      string   `yaml:"ref"`
			Observed string   `yaml:"observed"`
			Cost     string   `yaml:"cost"`
			Envs     []string `yaml:"environments"`
		} `yaml:"producers"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&doc); err != nil && len(bytes.TrimSpace(data)) > 0 {
		return nil, fmt.Errorf("%s: %w", ProducersFile, err)
	}
	if len(doc.Producers) > maxProducers {
		return nil, fmt.Errorf("%s names %d producers, at most %d", ProducersFile, len(doc.Producers), maxProducers)
	}
	out := make([]Requirement, 0, len(doc.Producers))
	by := map[string]string{}
	for i, p := range doc.Producers {
		if p.Name == "" || (p.Ref == "") == (p.Observed == "") {
			return nil, fmt.Errorf("%s: producers[%d] names a producer and exactly one of ref and observed", ProducersFile, i)
		}
		for _, e := range p.Envs {
			if prev, ok := by[e]; ok {
				return nil, fmt.Errorf("%s: producers[%d] names environment %s, which producer %s already makes", ProducersFile, i, e, prev)
			}
			by[e] = p.Name
		}
		out = append(out, Requirement{Kind: RequirementProducer, Name: p.Name, Ref: p.Ref, Observed: p.Observed, Cost: p.Cost, Environments: p.Envs})
	}
	return out, nil
}
