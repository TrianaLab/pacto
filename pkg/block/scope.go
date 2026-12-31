package block

import (
	"maps"
	"reflect"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/producer"
)

// BindingScopeChanges is every place now binds otherwise than was, the one
// rule every planner of an offering binding gates on (unified audit RC62):
// "default" when the adapter, its platform values, its adapter per class
// or its overlay (D2) that every environment overriding nothing inherits
// change; each
// environment (of envs, the environments the offering is available in, or
// one either binding names) whose effective adapter per class, platform
// values, overlay or producer change, inherited defaults included; and
// "allowedAccounts" when the accounts its claims may reach change. None
// when the two bind the same everywhere.
func BindingScopeChanges(was, now producer.Binding, envs []string) []string {
	var out []string
	if !reflect.DeepEqual(bindingDefaults(was), bindingDefaults(now)) {
		out = append(out, "default")
	}
	classes := bindingClasses(was, now)
	all := slices.Concat(envs, slices.Collect(maps.Keys(was.Adapters)), slices.Collect(maps.Keys(now.Adapters)),
		slices.Collect(maps.Keys(was.Producers)), slices.Collect(maps.Keys(now.Producers)))
	slices.Sort(all)
	for _, env := range slices.Compact(all) {
		if !reflect.DeepEqual(boundIn(was, env, classes), boundIn(now, env, classes)) || was.Producers[env] != now.Producers[env] {
			out = append(out, env)
		}
	}
	if !slices.Equal(sortedSet(was.AllowedAccounts), sortedSet(now.AllowedAccounts)) {
		out = append(out, "allowedAccounts")
	}
	return out
}

// bindingDefaults is what b binds in an environment that overrides nothing.
func bindingDefaults(b producer.Binding) []any {
	values := b.AdapterValues
	if len(values) == 0 {
		values = nil
	}
	byClass := b.AdapterByClass
	if len(byClass) == 0 {
		byClass = nil
	}
	return []any{b.Adapter, values, byClass, b.Overlay}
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
	return append(out, values, b.Adapters[env].Overlay)
}

// sortedSet is s sorted, without repeats.
func sortedSet(s []string) []string {
	s = slices.Clone(s)
	slices.Sort(s)
	return slices.Compact(s)
}

// ProducerScopeChanged reports whether now, the next declaration of the
// published producer was, changes its scope: the members it installs on
// or the cloud identity it runs as on one (unified audit RC62). A new
// producer (was names none) is judged by the members it reaches alone.
func ProducerScopeChanged(was, now producer.Doc) bool {
	if was.Name == "" {
		return false
	}
	members := func(d producer.Doc) []string {
		var out []string
		for _, in := range d.Spec.Install {
			out = append(out, in.Member)
		}
		return sortedSet(out)
	}
	return !slices.Equal(members(was), members(now)) || !reflect.DeepEqual(was.Spec.Identity, now.Spec.Identity)
}
