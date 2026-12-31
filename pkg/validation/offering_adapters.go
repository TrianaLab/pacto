package validation

import (
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// OfferingAdapter is one adapter an implementing offering binds, as the
// value check reads it: its adapter key, its extensions schema (nil when
// it declares none), the classes it serves (its classes keys), its own
// producers file and its bundle, which the provision gate runs the static
// leg of the kit over.
type OfferingAdapter struct {
	Key     string
	Ext     map[string]any
	Classes []string
	Binding producer.Binding
	Bundle  adapterkit.Bundle
}

// OfferingAdapters is an implementing offering's adapters: its producers
// file and each adapter ref it binds, read. A ref ByRef lacks was not read.
type OfferingAdapters struct {
	Binding producer.Binding
	ByRef   map[string]OfferingAdapter
	// Partial is set when a bound ref did not read: a key no adapter read
	// declares is then unknown, never refused.
	Partial bool
}

// refsIn is every adapter ref a class may resolve to in env, in order: the
// environment's own adapter (else the default adapter and the per-class
// defaults) plus its per-class overrides. "" reads the defaults alone.
func (a OfferingAdapters) refsIn(env string) []string {
	b := a.Binding
	o := b.Adapters[env]
	refs := slices.Collect(maps.Values(o.Classes))
	if o.Ref != "" {
		refs = append(refs, o.Ref)
	} else {
		refs = append(append(refs, b.Adapter), slices.Collect(maps.Values(b.AdapterByClass))...)
	}
	slices.Sort(refs)
	return slices.DeleteFunc(slices.Compact(refs), func(r string) bool { return r == "" })
}

// keysIn is the adapters bound in env (every environment when env is ""),
// by adapter key, each with every digest bound under it.
func (a OfferingAdapters) keysIn(env string) map[string][]OfferingAdapter {
	refs := a.refsIn(env)
	if env == "" {
		refs = slices.Collect(maps.Values(a.Binding.AdapterRefs()))
		slices.Sort(refs)
		refs = slices.Compact(refs)
	}
	out := map[string][]OfferingAdapter{}
	for _, ref := range refs {
		if ad, read := a.ByRef[ref]; read {
			out[ad.Key] = append(out[ad.Key], ad)
		}
	}
	return out
}

// ExtensionValueFindings is the one check of a consumer's values against
// an implementing offering's adapters (D11), values being the values that
// apply in env ("" for a check that names no environment) under prefix.
// A key under extensions that names no adapter the offering binds
// anywhere is ParameterNotDeclared; one naming an adapter bound only in
// other environments is dropped with the note EXTENSION_NOT_APPLIED; the
// rest are judged against the extensions schema of every digest bound
// under the key: a platform-owned field is ExtensionOwnerMismatch and any
// other value outside the schema carries the parameter code. A class the
// adapter env binds for it does not serve is ClassNotOffered. Messages
// name fields, never values. refs are the consumer's configurations,
// resolved: an extension slot that names another of them
// (x-pacto-dependency, an openbao ui route) is judged as a core slot is;
// nil leaves each slot unchecked.
func ExtensionValueFindings(a OfferingAdapters, env, prefix string, values map[string]any, refs ConfigRefs) []OfferingValueRefusal {
	out := classDomain(a, env, prefix, values)
	ext, _ := values[schemax.ExtensionsProperty].(map[string]any)
	here, all := a.keysIn(env), a.keysIn("")
	for _, key := range slices.Sorted(maps.Keys(ext)) {
		at := prefix + "." + schemax.ExtensionsProperty + "." + key
		set, _ := ext[key].(map[string]any)
		switch {
		case len(all[key]) == 0 && a.Partial:
			continue // the adapter that declares it may be the one not read
		case len(all[key]) == 0:
			out = append(out, OfferingValueRefusal{Code: finding.CodeParameterNotDeclared, Field: at,
				Message: at + " names no adapter this offering binds: bound keys are " + listed(slices.Sorted(maps.Keys(all)))})
		case len(here[key]) == 0:
			out = append(out, OfferingValueRefusal{Code: finding.CodeExtensionNotApplied, Field: at,
				Message: at + " sets extensions of adapter " + key + ", which " + env + " does not bind: they are dropped there"})
		default:
			for _, ad := range here[key] {
				out = append(out, consumerExtension(ad.Ext, at, set, refs)...)
			}
		}
	}
	return said(dedupe(out))
}

// classDomain refuses a class the adapter env binds for it does not serve
// (ClassNotOffered at <prefix>.class): no adapter at all, or one whose
// classes leave it out. An absent class is the core's to default or
// require, and with no environment no adapter is chosen: neither is
// refused here.
func classDomain(a OfferingAdapters, env, prefix string, values map[string]any) []OfferingValueRefusal {
	class, _ := values[schemax.ClassProperty].(string)
	if env == "" || class == "" {
		return nil
	}
	ref, _ := a.Binding.AdapterFor(env, class)
	ad, read := a.ByRef[ref]
	if ref != "" && !read || slices.Contains(ad.Classes, class) {
		return nil
	}
	at := prefix + "." + schemax.ClassProperty
	return []OfferingValueRefusal{{Code: finding.CodeClassNotOffered, Field: at, Allowed: anyStrings(ad.Classes),
		Message: at + " names a class the adapter " + env + " binds does not serve: it serves " + listed(ad.Classes)}}
}

// consumerExtension judges the extension values set for one adapter whose
// extensions schema is ext, at at, its dependency slots against refs.
func consumerExtension(ext map[string]any, at string, set map[string]any, refs ConfigRefs) []OfferingValueRefusal {
	var out []OfferingValueRefusal
	mine := map[string]any{}
	for _, r := range ExtensionOwnerFindings(ext, set, schemax.OwnerConsumer, at, "") {
		out = append(out, OfferingValueRefusal{Code: finding.Code(r.Code), Field: r.Path, Message: r.Message})
	}
	for k, v := range set {
		if !slices.ContainsFunc(out, func(r OfferingValueRefusal) bool { return r.Field == at+"."+k }) {
			mine[k] = v
		}
	}
	return append(out, rebase(BlockFindings(ownedView(ext, schemax.OwnerConsumer), mine, nil, refs, nil), under(at))...)
}

// BindingValueFindings is the same check of an implementing offering's
// own platform values (D8): in each environment of envs (the
// environments the offering is available in; nil reads the defaults and
// every environment the binding names), the values that apply
// (producer.Binding.ValuesFor) against the adapters bound there. A
// platform-owned field with no default left out is ParameterRequired, a
// consumer-owned one set is ExtensionOwnerMismatch, a field no adapter
// bound there declares is ParameterNotDeclared and a value outside the
// field's schema carries the parameter code, each at adapterValues.<field>
// or adapters.<env>.values.<field>.
func BindingValueFindings(a OfferingAdapters, envs []string) []refusal.Refusal {
	if envs == nil {
		envs = append([]string{""}, slices.Sorted(maps.Keys(a.Binding.Adapters))...)
	}
	var out []OfferingValueRefusal
	for _, env := range envs {
		values, at := a.Binding.ValuesFor(env)
		declared := map[string]bool{}
		for _, ad := range a.adaptersIn(env) {
			props, _ := ad.Ext["properties"].(map[string]any)
			for name := range props {
				declared[name] = true
			}
			mine := map[string]any{}
			for k, v := range values {
				if _, ok := props[k]; ok {
					mine[k] = v
				}
			}
			for _, name := range slices.Sorted(maps.Keys(mine)) {
				out = append(out, ownerAt(ad, name, mine[name], at)...)
			}
			out = append(out, rebase(BlockFindings(ownedView(ad.Ext, schemax.OwnerPlatform), platformOnly(ad.Ext, mine), nil, nil, nil), at)...)
		}
		for _, name := range slices.Sorted(maps.Keys(values)) {
			if !declared[name] {
				out = append(out, OfferingValueRefusal{Code: finding.CodeParameterNotDeclared, Field: at(name),
					Message: at(name) + " is no platform field of an adapter the offering binds there; " + platformFieldsSaid(a.adaptersIn(env))})
			}
		}
	}
	refusals := make([]refusal.Refusal, 0, len(out))
	for _, f := range said(dedupe(out)) {
		refusals = append(refusals, *refusal.Recorded(string(f.Code), refusal.FamilyParameters, f.Field, f.Message).WithType(f.Type))
	}
	return refusals
}

// UndeclaredBindingValues is every platform value a's binding sets that no
// adapter bound where it applies declares, by the path that holds it
// (adapterValues.<field> or adapters.<env>.values.<field>), in path order:
// what an adapter switch drops (builder round 10 B6), so a value only the
// old adapter took never refuses the switch. An environment with an
// adapter not read is skipped: what it declares is unknown.
// ponytail: an adapterValues field is judged where it sits, the defaults;
// an environment inheriting it through a class adapter that declares it
// still loses it, and keeps it by setting it at adapters.<env>.values.
func UndeclaredBindingValues(a OfferingAdapters) []string {
	var out []string
	for _, env := range append([]string{""}, slices.Sorted(maps.Keys(a.Binding.Adapters))...) {
		refs := a.refsIn(env)
		ads := a.adaptersIn(env)
		if len(ads) != len(refs) || len(refs) == 0 {
			continue
		}
		values, at := a.Binding.ValuesFor(env)
		for name := range values {
			if !slices.ContainsFunc(ads, func(ad OfferingAdapter) bool { _, ok := propsOf(ad.Ext)[name]; return ok }) {
				out = append(out, at(name))
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// propsOf is the properties of the schema node ext.
func propsOf(ext map[string]any) map[string]any {
	props, _ := ext["properties"].(map[string]any)
	return props
}

// adaptersIn is every adapter read that a class may resolve to in env.
func (a OfferingAdapters) adaptersIn(env string) []OfferingAdapter {
	var out []OfferingAdapter
	for _, ref := range a.refsIn(env) {
		if ad, read := a.ByRef[ref]; read {
			out = append(out, ad)
		}
	}
	return out
}

// ownerAt refuses a binding value set on a consumer-owned field, naming
// the fields the offering does set (platformFieldsSaid) and where each
// service sets it: values.extensions.<ad's key>.<name>.
func ownerAt(ad OfferingAdapter, name string, v any, at func(string) string) []OfferingValueRefusal {
	field := at(name)
	prefix := strings.TrimSuffix(field, "."+name)
	var out []OfferingValueRefusal
	for _, r := range ExtensionOwnerFindings(ad.Ext, map[string]any{name: v}, schemax.OwnerPlatform, prefix, ad.Key) {
		out = append(out, OfferingValueRefusal{Code: finding.Code(r.Code), Field: r.Path, Message: refusal.Clause(r.Message) + "; " + platformFieldsSaid([]OfferingAdapter{ad})})
	}
	return out
}

// platformFieldsSaid names the platform-owned fields of ads, the only
// fields an offering's binding sets there, or says there are none, so a
// refused platform value names what may be set instead (unified audit
// R12-35, RC80).
func platformFieldsSaid(ads []OfferingAdapter) string {
	var names []string
	for _, ad := range ads {
		for name, node := range propsOf(ad.Ext) {
			if n, _ := node.(map[string]any); n != nil {
				if owner, _ := schemax.Owner(n); owner == schemax.OwnerPlatform {
					names = append(names, name)
				}
			}
		}
	}
	slices.Sort(names)
	if names = slices.Compact(names); len(names) == 0 {
		return "the adapter bound there has no platform-owned field, so the offering sets none there"
	}
	return "the platform-owned fields the offering sets there are " + strings.Join(names, ", ")
}

// platformOnly is values without the consumer-owned fields ownerAt refused.
func platformOnly(ext, values map[string]any) map[string]any {
	props, _ := ext["properties"].(map[string]any)
	out := map[string]any{}
	for k, v := range values {
		node, _ := props[k].(map[string]any)
		if owner, _ := schemax.Owner(node); owner == schemax.OwnerPlatform {
			out[k] = v
		}
	}
	return out
}

// ownedView is the part of the closed extensions schema ext whose fields
// owner sets: a platform-owned field with no default is required of the
// binding (D8), and the schema's own required list keeps the rest.
func ownedView(ext map[string]any, owner string) map[string]any {
	props, _ := ext["properties"].(map[string]any)
	required, _ := ext["required"].([]any)
	view := map[string]any{}
	var req []any
	for name, n := range props {
		node, _ := n.(map[string]any)
		if o, _ := schemax.Owner(node); o != owner {
			continue
		}
		view[name] = node
		_, defaulted := node["default"]
		if slices.Contains(required, any(name)) || owner == schemax.OwnerPlatform && !defaulted {
			req = append(req, name)
		}
	}
	doc := map[string]any{"type": "object", "additionalProperties": false, "properties": view}
	if len(req) > 0 {
		slices.SortFunc(req, func(a, b any) int { return strings.Compare(a.(string), b.(string)) })
		doc["required"] = req
	}
	return doc
}

// rebase moves the fields of findings BlockFindings answered
// (values.<name>[.<rest>]) to at(name)[.<rest>].
func rebase(fs []OfferingValueRefusal, at func(string) string) []OfferingValueRefusal {
	for i, f := range fs {
		rest := strings.TrimPrefix(strings.TrimPrefix(f.Field, "values"), ".")
		name, _, _ := strings.Cut(rest, ".")
		field := strings.TrimSuffix(at(name), ".") + strings.TrimPrefix(rest, name)
		fs[i].Message = strings.Replace(f.Message, f.Field, field, 1)
		fs[i].Field = field
	}
	return fs
}

// under is the field at of each name under prefix.
func under(prefix string) func(string) string {
	return func(name string) string { return prefix + "." + name }
}

// listed is names joined, none for no name.
func listed(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// dedupe keeps the first finding per field and code: a default and an
// environment that both apply it report a value once.
func dedupe(fs []OfferingValueRefusal) []OfferingValueRefusal {
	seen := map[string]bool{}
	return slices.DeleteFunc(fs, func(f OfferingValueRefusal) bool {
		k := f.Field + "\x00" + string(f.Code)
		if seen[k] {
			return true
		}
		seen[k] = true
		return false
	})
}

func anyStrings(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

// ReadOfferingAdapter is the adapter c, a contract with
// service.implements.adapter, as the value check reads it from its bundle
// fsys, and its own producers file. The one loader of a bound adapter:
// the plan reads it from a block, validation from a resolved bundle. An
// extensions schema that does not read leaves Ext nil (the adapter's own
// checks report it).
func ReadOfferingAdapter(c *contract.Contract, fsys fs.FS) (OfferingAdapter, producer.Binding, error) {
	if c == nil || c.Service.Implements == nil || c.Service.Implements.Adapter == "" {
		return OfferingAdapter{}, producer.Binding{}, errors.New("the bundle is no adapter: it declares no service.implements.adapter")
	}
	data, _ := fs.ReadFile(fsys, producer.OfferingFile) // an adapter with no file maps nothing; the kit refuses it
	b, err := producer.ParseBinding(data)
	if err != nil {
		return OfferingAdapter{}, b, err
	}
	ad := OfferingAdapter{Key: c.Service.Implements.Adapter, Classes: slices.Sorted(maps.Keys(b.Classes)), Binding: b,
		Bundle: adapterkit.Bundle{Contract: c, Files: adapterkit.FilesOf(fsys)}}
	ad.Ext = adapterkit.SchemaFile(ad.Bundle, contract.ExtensionsConfiguration)
	return ad, b, nil
}

// checkAdapterValues reports, for configuration cfg at at, what the
// reference itself and the adapters it resolves to say of its inline
// values: a reference to an implementing offering instead of its
// interface is OFFERING_NOT_PORTABLE; extensions set on an interface
// reference, which takes core fields only, are ParameterNotDeclared; each
// adapter key set is EXTENSION_NOT_PORTABLE; and the values are judged per environment of c (none: every bound digest)
// against the adapters the offering binds (ExtensionValueFindings).
// ponytail: inline values only; an environment file's values join when the
// stage reads them.
func checkAdapterValues(res *ValidationResult, c *contract.Contract, at string, cfg contract.Configuration, r ResolvedConfigRef, refs ConfigRefs) {
	if p := r.Provider; p != nil && p.Service.Implements != nil && p.Service.Implements.Adapter == "" {
		res.AddWarning(at+".ref", string(finding.CodeOfferingNotPortable), "configuration "+cfg.Name+" references the offering "+p.Service.Name+
			", which implements "+p.Service.Implements.Ref+": it works where that offering is available, as the offering ref pacto block list answers is meant to; "+
			"only when the service must also run on another offering of that interface, reference the interface with a version range instead")
	}
	if _, set := cfg.Values[schemax.ExtensionsProperty]; set && r.Provider != nil && r.Provider.Interface != nil {
		res.AddError(at+".values."+schemax.ExtensionsProperty, string(finding.CodeParameterNotDeclared), "configuration "+cfg.Name+
			" references the interface "+r.Provider.Service.Name+", which takes core fields only: reference an offering to set extensions")
	}
	if r.Adapters != nil && len(cfg.Values) > 0 {
		checkBoundValues(res, c, at, cfg, *r.Adapters, refs)
	}
}

// checkBoundValues judges cfg's inline values per environment of c (none:
// every bound digest) against the adapters a, its slots against refs.
func checkBoundValues(res *ValidationResult, c *contract.Contract, at string, cfg contract.Configuration, a OfferingAdapters, refs ConfigRefs) {
	envs := []string{""}
	if len(c.Environments) > 0 {
		envs = envs[:0]
		for _, e := range c.Environments {
			envs = append(envs, e.Name)
		}
	}
	values, _ := EffectiveValues(cfg.Values, nil).(map[string]any)
	for _, f := range extensionNotes(map[string]any{"properties": map[string]any{schemax.ExtensionsProperty: map[string]any{"type": "object"}}}, "values", values) {
		res.AddWarning(at+"."+f.Field, string(f.Code), "configuration "+cfg.Name+": "+f.Message)
	}
	for _, env := range envs {
		for _, f := range ExtensionValueFindings(a, env, "values", values, refs) {
			msg := "configuration " + cfg.Name + ": " + f.Message
			if env != "" {
				msg = "environment " + env + ": " + msg
			}
			if c, _ := refusal.Parse(string(f.Code)); slices.Contains(refusal.CodesOf(refusal.FamilyInfo), c) {
				res.AddWarning(at+"."+f.Field, string(f.Code), msg)
				continue
			}
			res.AddError(at+"."+f.Field, string(f.Code), msg)
		}
	}
}
