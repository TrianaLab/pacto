package app

import (
	"context"
	"io/fs"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// person is D16's person rule of an offering binding: a person publishes a
// binding that introduces a composite kind (an adapter target) the
// offering did not write in any environment, or that changes the adapter
// or platform values of an environment that hosts production. Whatever
// Pacto cannot read (an adapter, the environments the offering is
// available in) counts against the binding: fail closed.
func (pl bindingPlanner) person(ctx context.Context, c block.Change, d bindingDraft) []refusal.Code {
	was, _ := producer.ParseBinding(d.old) //nolint:errcheck // an unread old binding binds nothing
	now, err := producer.ParseBinding(d.files[producer.OfferingFile])
	if err != nil {
		return nil // the kernel refuses the binding itself
	}
	policy, _ := pl.s.environmentPolicy(ctx, BlockCallerOf(ctx).Delivery)
	facts := BlockCallerOf(ctx).Facts
	envs, read := facts.Availability[c.Name], facts.Read
	if bindingTouchesProduction(was, now, envs, read, policy.ProductionEnvironments) || pl.newTarget(ctx, was, now) {
		return []refusal.Code{refusal.BindingNeedsPerson}
	}
	return nil
}

// bindingTouchesProduction is whether now binds an environment that hosts
// production otherwise than was: its adapter per class or its platform
// values. envs are the environments the offering is available in, read
// whether they were read; a change of the defaults over environments not
// read may reach production.
func bindingTouchesProduction(was, now producer.Binding, envs []string, read bool, production []string) bool {
	if !read && !reflect.DeepEqual(defaults(was), defaults(now)) {
		return true
	}
	all := slices.Concat(envs, slices.Collect(maps.Keys(was.Adapters)), slices.Collect(maps.Keys(now.Adapters)))
	classes := bindingClasses(was, now)
	for _, env := range all {
		if delivery.ProductionEnvironment(env, production) && !reflect.DeepEqual(boundIn(was, env, classes), boundIn(now, env, classes)) {
			return true
		}
	}
	return false
}

// defaults is what b binds in an environment that overrides nothing.
func defaults(b producer.Binding) []any {
	return []any{b.Adapter, b.AdapterValues, b.AdapterByClass}
}

// bindingClasses is every class either binding names an adapter for, and
// the classless default.
func bindingClasses(bs ...producer.Binding) []string {
	out := []string{""}
	for _, b := range bs {
		out = slices.AppendSeq(out, maps.Keys(b.AdapterByClass))
		for _, o := range b.Adapters {
			out = slices.AppendSeq(out, maps.Keys(o.Classes))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// boundIn is what b binds in env: the adapter of each class and the
// platform values.
func boundIn(b producer.Binding, env string, classes []string) []any {
	out := []any{}
	for _, c := range classes {
		ref, _ := b.AdapterFor(env, c)
		out = append(out, ref)
	}
	values, _ := b.ValuesFor(env)
	if len(values) == 0 {
		values = nil
	}
	return append(out, values)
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
