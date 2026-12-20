package block

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// producerSchema is the schema of the producer block t pins, at the exact
// package its declaration names, and that declaration's version.
func producerSchema(ctx context.Context, k *Kernel, t Target) ([]byte, string, error) {
	b, rerr := k.resolve(ctx, t.Ref)
	if rerr != nil {
		return nil, "", rerr
	}
	d, err := producer.Parse(b.Files[producer.File])
	if err != nil {
		return nil, "", err
	}
	s, err := k.producerSchemaOf(ctx, d, b.Files, t)
	return s.Doc, s.Version, err
}

// producerSchemaOf is the schema of the producer d declares: a hosted
// producer's from the files its block holds (files), any other's from
// the package it pins, read through the kernel's ProducerSchema port.
func (k *Kernel) producerSchemaOf(ctx context.Context, d producer.Doc, files map[string][]byte, t Target) (producer.Schema, error) {
	if d.Spec.Type != producer.TypeHosted {
		if k.o.ProducerSchema == nil {
			return producer.Schema{}, errors.New("this Pacto reads no producer package")
		}
		return k.o.ProducerSchema(ctx, d, t)
	}
	var stream []byte
	var s producer.Schema
	var err error
	if h := d.Spec.Hosted; h != nil {
		for _, f := range h.Files {
			if path.Base(f) == "values.schema.json" {
				s, err = producer.FromValuesSchema(files[f], d.Version)
				s.Source = producer.ReadHosted
				return s, err
			}
			stream = append(append(stream, "\n---\n"...), files[f]...)
		}
	}
	s, err = producer.FromPackage(bytes.TrimSpace(stream), d.Version)
	s.Source = producer.ReadHosted
	return s, err
}

// producerUpgrade refuses the producer change p plans when the package it
// moves to, from the one the repository's head pins, drops a field an
// offering using the producer binds (BlockInUse), or no longer serves a
// version a member the head is installed on stores (VersionConflict). A
// head, a schema, an offering listing or a member's stored versions that
// cannot be read refuse the change: whether it loses data is unknown,
// never "it does not". A new producer, or one that keeps its package,
// changes no schema; a declaration that does not parse is the document
// check's refusal. With no registry nothing publishes, so nothing moves.
func (k *Kernel) producerUpgrade(ctx context.Context, p Plan) []refusal.Refusal {
	if k.o.Registry == nil {
		return nil
	}
	repo := repoOf(KindProducer, p.Change.Registry, p.Name)
	head, err := k.o.Registry.Head(ctx, repo)
	if err != nil {
		return []refusal.Refusal{*refusal.New(refusal.RegistryUnreadable, repo, "reading the head of "+repo+": "+err.Error())}
	}
	if head == "" {
		return nil
	}
	old, rerr := k.resolve(ctx, Ref{Repo: repo, Digest: head})
	if rerr != nil {
		return []refusal.Refusal{*rerr}
	}
	from, err1 := producer.Parse(old.Files[producer.File])
	draft := draftOf(p)
	to, err2 := producer.Parse(draft.Files[producer.File])
	if err1 != nil || err2 != nil || from.Spec.Type != producer.TypeHosted && from.Spec.Package == to.Spec.Package {
		return nil
	}
	spec := specOf(KindProducer)
	before, err := k.producerSchemaOf(ctx, from, old.Files, Target{Ref: old.Ref})
	if err != nil {
		return []refusal.Refusal{unreadableSchema(spec, KindProducer, err)}
	}
	after, err := k.producerSchemaOf(ctx, to, draft.Files, Target{})
	if err != nil {
		return []refusal.Refusal{unreadableSchema(spec, KindProducer, err)}
	}
	used, err := k.boundFields(ctx, old.Ref.Repo)
	if err != nil {
		return []refusal.Refusal{*refusal.New(unreadCode(err, refusal.RegistryUnreadable), producer.File, "the offerings that use "+old.Name+
			" were not read, so whether "+to.Version+" drops a field one binds is unknown").WithCause(err)}
	}
	return append(producer.RemovedFields(before, after, used), k.stranded(ctx, from, old, after)...)
}

// boundFields is the field paths each offering using the producer at repo
// binds a parameter to, by offering name.
func (k *Kernel) boundFields(ctx context.Context, repo string) (map[string][]string, error) {
	offerings, err := offeringsNaming(ctx, k, repo)
	used := map[string][]string{}
	for _, b := range offerings {
		for _, p := range leafParams(b.Params) {
			if bound, ok := offeringBindings(b, p.path); ok {
				used[b.Name] = append(used[b.Name], bound)
			}
		}
	}
	return used, err
}

// stranded is VersionConflict for every version a member the producer
// from is installed on stores one of its definitions at that target no
// longer serves, and ClusterUnreachable for a member whose stored
// versions were not read.
// ponytail: providers and configurations only; a hosted producer's own
// definitions are checked when its installer reads them (P5).
func (k *Kernel) stranded(ctx context.Context, from producer.Doc, old Block, target producer.Schema) []refusal.Refusal {
	if from.Spec.Type != producer.TypeProvider && from.Spec.Type != producer.TypeConfiguration {
		return nil
	}
	var out []refusal.Refusal
	for i, m := range from.Spec.Install {
		s, err := k.producerSchemaOf(ctx, from, old.Files, Target{Ref: old.Ref, Cluster: m.Member})
		if err != nil || s.Stored == nil {
			out = append(out, *refusal.New(refusal.ClusterUnreachable, fmt.Sprintf("spec.install[%d]", i), "the versions "+m.Member+
				" stores were not read, so whether "+target.Version+" strands one is unknown: retry once the member answers"))
			continue
		}
		out = append(out, producer.StrandedVersions(s.Stored, target)...)
	}
	return out
}
