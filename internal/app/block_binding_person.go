package app

import (
	"context"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// person is the person rule of an offering binding (D16, unified audit
// RC62): a person publishes a binding that changes what any environment
// binds (block.BindingScopeChanges: an inherited default, an environment's
// adapter, values or producer, or the accounts its claims reach), or that
// introduces a composite kind (an adapter target) the offering did not
// write. Whatever Pacto cannot read (an adapter) counts against the
// binding: fail closed.
func (pl bindingPlanner) person(ctx context.Context, c block.Change, d bindingDraft) []refusal.Code {
	was, _ := producer.ParseBinding(d.old) //nolint:errcheck // an unread old binding binds nothing
	now, err := producer.ParseBinding(d.files[producer.OfferingFile])
	if err != nil {
		return nil // the kernel refuses the binding itself
	}
	envs := BlockCallerOf(ctx).Facts.Availability[c.Name]
	if len(block.BindingScopeChanges(was, now, envs)) > 0 && d.old != nil || pl.newTarget(ctx, was, now) {
		return []refusal.Code{refusal.BindingNeedsPerson}
	}
	return nil
}

// newTarget is whether an adapter now binds, and was did not, writes a
// composite kind none of the adapters of was writes; an adapter that does
// not read counts as a new kind.
func (pl bindingPlanner) newTarget(ctx context.Context, was, now producer.Binding) bool {
	old := map[string]bool{}
	oldRefs := slices.Collect(maps.Values(was.AdapterRefs()))
	for _, ref := range oldRefs {
		old[pl.target(ctx, ref)] = true
	}
	for _, ref := range now.AdapterRefs() {
		if slices.Contains(oldRefs, ref) {
			continue
		}
		if t := pl.target(ctx, ref); t == "" || !old[t] {
			return true
		}
	}
	return false
}

// target is the composite kind (apiVersion/kind) the adapter ref writes,
// "" when it does not read.
func (pl bindingPlanner) target(ctx context.Context, ref string) string {
	r := block.ParseRef(contract.TrimOCIScheme(ref))
	if r.Digest == "" {
		return ""
	}
	b, err := pl.s.store(BlockCallerOf(ctx).Declare).Pull(ctx, r.Repo+"@"+r.Digest)
	if err != nil {
		return ""
	}
	raw, err := fs.ReadFile(b.FS, producer.OfferingFile)
	if err != nil {
		return ""
	}
	ab, err := producer.ParseBinding(raw)
	if err != nil || ab.Target == nil {
		return ""
	}
	return strings.Join([]string{ab.Target.APIVersion, ab.Target.Kind}, "/")
}
