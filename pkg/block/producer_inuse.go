package block

import (
	"context"
	"errors"
	"path"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// producerWrites is the object kinds the producer installer writes.
func producerWrites() []GVK {
	var out []GVK
	for _, g := range producer.Writes() {
		out = append(out, GVK(g))
	}
	return out
}

// producerDocCheck: the producer declaration parses against its closed
// schema and passes producer.Check.
func producerDocCheck(_ context.Context, _ *Kernel, b Block) []refusal.Refusal {
	d, err := producer.Parse(b.Files[producer.File])
	if err != nil {
		return []refusal.Refusal{*refusal.New(refusal.ContractInvalid, producer.File, "the producer declaration does not parse").WithCause(err)}
	}
	return producer.Check(d)
}

// producerInUse is every offering whose producers file names the
// producer's repository. A listing that could not be read whole answers
// the uses read and the error, never "not in use".
func producerInUse(ctx context.Context, k *Kernel, r Ref) ([]Use, error) {
	offerings, err := offeringsNaming(ctx, k, r.Repo)
	uses := make([]Use, len(offerings))
	for i, b := range offerings {
		uses[i] = Use{Place: "offering " + b.Name}
	}
	return uses, err
}

// offeringsNaming is every offering whose producers file names a producer
// published at repo, read page by page from the listing of the registry the
// producer is published under, and why the listing was not read whole.
func offeringsNaming(ctx context.Context, k *Kernel, repo string) ([]Block, error) {
	registry := strings.TrimSuffix(path.Dir(repo), "/platform/producers")
	return listedWhere(ctx, k, KindOffering, registry, func(b Block) bool { return namesRepo(b, repo) })
}

// listedWhere is every block of kind the listing of registry holds that
// match keeps (a listing that also answers other kinds is filtered here), read page by page, and why the listing was not read whole.
func listedWhere(ctx context.Context, k *Kernel, kind Kind, registry string, match func(Block) bool) ([]Block, error) {
	var out []Block
	for cursor := ""; ; {
		page, err := k.List(ctx, ListQuery{Kind: kind, Registry: registry, Cursor: cursor})
		if err != nil {
			return out, err
		}
		if page.Partial != "" {
			return out, errors.New("the " + string(kind) + " blocks were read partially: " + page.Partial)
		}
		for _, b := range page.Blocks {
			if b.Kind == kind && match(b) {
				out = append(out, b)
			}
		}
		switch page.Next {
		case "":
			return out, nil
		case cursor:
			return out, errors.New("the " + string(kind) + " listing did not advance past " + cursor)
		}
		cursor = page.Next
	}
}

// repoOf is the repository a block of kind named name is published at
// under registry: a producer under platform/producers, any other kind at
// its name.
func repoOf(kind Kind, registry, name string) string {
	if ref, ok := strings.CutPrefix(name, contract.OCIScheme); ok { // a block named by its own reference
		return ParseRef(ref).Repo
	}
	if kind == KindProducer {
		return producer.Repository(registry, name)
	}
	return path.Join(registry, name)
}

// Repository is the repository c's block lives at and publishes to: the one the kernel read through
// Options.Repository when it planned c, else repoOf. A writer publishes a plan's revision there, so a revision never
// lands beside the service it was drafted from as a second service of the same name.
func (c Change) Repository() string { return c.repository() }

// repository is the repository c's block lives at: the one the kernel
// read through Options.Repository when it planned c, else repoOf.
func (c Change) repository() string {
	if c.repo != "" {
		return c.repo
	}
	return repoOf(c.Kind, c.Registry, c.Name)
}

// repoOf is the repository c's block lives at, through the kernel's
// Repository port (the organization index) when it answers one, else
// repoOf: the one resolver plan and test share (unified audit RC95).
func (k *Kernel) repoOf(ctx context.Context, c Change) string {
	if c.repo != "" {
		return c.repo
	}
	if k.o.Repository != nil {
		if r := k.o.Repository(ctx, c); r != "" {
			return r
		}
	}
	return repoOf(c.Kind, c.Registry, c.Name)
}

// namesRepo is whether b requires a producer published at repo.
func namesRepo(b Block, repo string) bool {
	for _, q := range b.Requires {
		if q.Kind == RequirementProducer && q.Ref != "" && ParseRef(q.Ref).Repo == repo {
			return true
		}
	}
	return false
}

// producerImpact names in p the offerings that render through the producer
// p plans and the members its draft installs on; a plan of another kind is
// left as it is. Offerings that could not be read whole leave the impact
// gate unread, never "reaches nothing".
func (k *Kernel) producerImpact(ctx context.Context, p *Plan) {
	if p.Kind != KindProducer {
		return
	}
	offerings, err := offeringsNaming(ctx, k, repoOf(KindProducer, p.Change.Registry, p.Name))
	if err != nil {
		p.Gates = append(p.Gates, GateResult{Gate: "impact", Verdict: "offerings unread: " + err.Error()})
	}
	var members []string
	if d, perr := producer.Parse(draftOf(*p).Files[producer.File]); perr == nil {
		for _, m := range d.Spec.Install {
			members = append(members, m.Member)
		}
	}
	on := ""
	if len(members) > 0 {
		on = " on " + strings.Join(members, ", ")
	}
	for _, b := range offerings {
		p.Impact = append(p.Impact, Affected{Service: b.Name, Why: "offering " + b.Name + " renders through producer " + p.Name + on})
	}
}
