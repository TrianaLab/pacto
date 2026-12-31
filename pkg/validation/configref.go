package validation

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// ResolvedConfigRef is what a configuration that names its schema by ref
// resolved to. Provider is the contract the ref names and Selected the
// configuration of it the entry takes values for; Schema is that
// configuration's compiled schema, read from ProviderFS at SchemaPath (from the
// last contract of the chain when the selected configuration is itself a ref).
// Err says why the ref yields no schema; Schema is nil then.
type ResolvedConfigRef struct {
	Name                          string
	Ref                           string
	Selected                      string
	ProviderName, ProviderVersion string
	Provider                      *contract.Contract
	// Offering is the first contract of the chain that declares
	// service.offering, nil for none, read from OfferingFS: the offering
	// whose parameter rules the values follow, wherever its schema sits.
	Offering   *contract.Contract
	OfferingFS fs.FS
	// OfferingRef is the ref the chain read OfferingFS at: the bundle whose
	// signature and declaration a gate judges, which is not Ref when a
	// later hop provides the offering. Hops is the ref of every hop the
	// chain followed, Ref first: each must pin a digest, or a moved tag
	// swaps what a pinned first hop leads to.
	OfferingRef string
	Hops        []string
	// RefFS is the files of the bundle hop 0 (Ref) was read at: when a
	// later hop provides the offering, a gate judges hop 0 as published by
	// the team that owns its repository too, so a redirect lends no scope.
	RefFS fs.FS
	// Interface is the canonical interface an implementing offering
	// implements, read whole at the ref it pins, and Adapters the adapters
	// its producers file binds, each read by its ref; both nil for an
	// offering that implements none, and Interface nil when it did not read.
	Interface  *adapterkit.Bundle
	Adapters   *OfferingAdapters
	Schema     *jsonschema.Schema
	SchemaPath string
	ProviderFS fs.FS
	Err        error
}

// ConfigRefs holds each resolved configuration ref, keyed by the consumer's
// configuration name, and each environment's offering (pactoVersion 2.6),
// keyed by [EnvironmentOfferingKey], which no configuration name can be.
type ConfigRefs map[string]ResolvedConfigRef

// EnvironmentOfferingKey is the ConfigRefs key of the offering environment
// env names: a configuration name never holds a bracket.
func EnvironmentOfferingKey(env string) string { return "environments[" + env + "]" }

// environmentKey reports whether k is an [EnvironmentOfferingKey].
func environmentKey(k string) bool { return strings.HasPrefix(k, "environments[") }

// ConfigRefOptions says how configuration refs resolve. Strict callers
// (validate, pacto_check, push) fail closed with CONFIG_REF_UNRESOLVED on a ref
// something depends on; the others report CONFIG_REF_UNVERIFIED. Now dates the
// provider's lifecycle warnings.
type ConfigRefOptions struct {
	Resolver BundleResolver
	Strict   bool
	Now      time.Time
	// OfferingValuesApart leaves the values of an offering-backed
	// configuration out of the stages: the caller judges them with
	// block.Check (see [ValidateStagesOfferingValuesApartAt]).
	OfferingValuesApart bool
}

// configRefProblem is why a configuration ref yields no schema. An empty code
// is a ref that could not be resolved, whose code depends on the mode.
type configRefProblem struct {
	code, field, msg string
	err              bool
}

// ResolveConfigRefs resolves each configuration of c that names its schema by
// ref to the referenced contract and the schema of the configuration it
// selects, following a selected configuration that is itself a ref. bundleFS
// holds c's environment files, which say whether a value depends on the ref.
func ResolveConfigRefs(ctx context.Context, c *contract.Contract, bundleFS fs.FS, opts ConfigRefOptions) (ConfigRefs, ValidationResult) {
	refs := ConfigRefs{}
	var res ValidationResult
	resolve, base := resolvePort(opts.Resolver)
	given := EnvironmentValueNames(c, bundleFS)
	for i, cfg := range c.Configurations {
		if cfg.Ref == "" {
			continue
		}
		r, p := resolveConfigRef(ctx, c.PactoVersion, cfg, resolve, base)
		refs[cfg.Name] = r
		if p == nil {
			continue
		}
		path := fmt.Sprintf("configurations[%d].%s", i, p.field)
		switch {
		case p.code != "" && p.err:
			res.AddError(path, p.code, p.msg)
		case p.code != "":
			res.AddWarning(path, p.code, p.msg)
		case opts.Strict && refNeeded(c, cfg, given):
			res.AddError(path, "CONFIG_REF_UNRESOLVED", p.msg)
		default:
			res.AddWarning(path, "CONFIG_REF_UNVERIFIED", p.msg)
		}
	}
	resolveEnvironmentOfferings(ctx, c, resolve, base, opts.Strict, refs, &res)
	return refs, res
}

// resolveEnvironmentOfferings resolves the offering each environment of c
// names into refs, under its [EnvironmentOfferingKey], with the findings at
// environments[i].offering.ref: an offering is always needed, so a strict
// caller fails one that does not resolve (CONFIG_REF_UNRESOLVED), and a
// version outside the environment's compatibility fails too.
func resolveEnvironmentOfferings(ctx context.Context, c *contract.Contract, resolve resolveFrom, base string, strict bool, refs ConfigRefs, res *ValidationResult) {
	for i, env := range c.Environments {
		if env.Offering == nil {
			continue
		}
		r, p := resolveConfigRef(ctx, c.PactoVersion, contract.Configuration{Name: env.Name, Ref: env.Offering.Ref}, resolve, base)
		path := fmt.Sprintf("environments[%d].offering.ref", i)
		if p != nil {
			msg := strings.Replace(p.msg, "configuration "+env.Name+": ", "environment "+env.Name+" offering: ", 1)
			r.Err = errors.New(msg)
			switch {
			case p.code != "" && p.err:
				res.AddError(path, p.code, msg)
			case p.code != "":
				res.AddWarning(path, p.code, msg)
			case strict:
				res.AddError(path, "CONFIG_REF_UNRESOLVED", msg)
			default:
				res.AddWarning(path, "CONFIG_REF_UNVERIFIED", msg)
			}
		}
		refs[EnvironmentOfferingKey(env.Name)] = r
		if r.Provider == nil {
			continue
		}
		if rng, err := contract.ParseRange(env.Offering.Compatibility); err == nil {
			if ok, err := rng.Check(r.Provider.Service.Version); err == nil && !ok {
				res.AddError(path, "CONFIG_REF_VERSION_OUTSIDE_RANGE", fmt.Sprintf("environment %s offering: ref %q resolves %s@%s, outside the compatibility %s",
					env.Name, env.Offering.Ref, r.Provider.Service.Name, r.Provider.Service.Version, env.Offering.Compatibility))
			}
		}
	}
}

// MaxConfigRefHops bounds how many refs a configuration ref chain follows, so a
// registry that answers every hop with a new ref cannot hold a caller forever.
const MaxConfigRefHops = 8

// resolveConfigRef follows cfg's ref, declared by a contract of version
// version, hop by hop until a selected configuration has a schema. path is the
// chain of links from the root, so a link that reappears in it is a cycle.
func resolveConfigRef(ctx context.Context, version string, cfg contract.Configuration, resolve resolveFrom, base string) (ResolvedConfigRef, *configRefProblem) {
	r := ResolvedConfigRef{Name: cfg.Name, Ref: cfg.Ref}
	fail := func(code, field string, hard bool, format string, a ...any) (ResolvedConfigRef, *configRefProblem) {
		msg := fmt.Sprintf("configuration %s: "+format, append([]any{cfg.Name}, a...)...)
		r.Err = errors.New(msg)
		return r, &configRefProblem{code: code, field: field, msg: msg, err: hard}
	}
	if resolve == nil {
		return fail("", "ref", false, "ref %q cannot be resolved (no resolver configured)", cfg.Ref)
	}
	entry := cfg
	var path []declaredRef
	for hop := 0; hop < MaxConfigRefHops; hop++ {
		link := declaredRef{Base: base, Ref: entry.Ref}
		if slices.Contains(path, link) {
			return fail("CONFIG_REF_CYCLE", "ref", true, "cycle detected resolving ref %q (chain: %v)", entry.Ref, refChain(path, entry.Ref))
		}
		path = append(path, link)
		bundle, next, err := resolve(ctx, base, entry.Ref)
		switch {
		case err != nil:
			return fail("", "ref", false, "failed to resolve ref %q: %v", entry.Ref, err)
		case bundle == nil || bundle.FS == nil || bundle.Contract == nil:
			return fail("", "ref", false, "ref %q resolved to an empty bundle", entry.Ref)
		}
		p := bundle.Contract
		r.Hops = append(r.Hops, entry.Ref)
		r.note(hop, entry.Ref, bundle)
		sel, code, why := SelectConfiguration(entry, p)
		if code != "" {
			field := "ref"
			if hop == 0 && entry.ProviderConfiguration != "" {
				field = "configuration"
			}
			return fail(code, field, !contract.Older(version, "2.4"), "%s", why)
		}
		if hop == 0 {
			r.Selected = sel.Name
		}
		if sel.Ref != "" {
			entry, version, base = sel, p.PactoVersion, next
			continue
		}
		schema, err := readConfigSchema(bundle.FS, sel.Schema)
		if err != nil {
			return fail("", "ref", false, "%s@%s configuration %s: %v", p.Service.Name, p.Service.Version, sel.Name, err)
		}
		r.Schema, r.SchemaPath, r.ProviderFS = schema, sel.Schema, bundle.FS
		r.implementing(ctx, resolve, base)
		return r, nil
	}
	return fail("", "ref", false, "ref %q chains through more than %d configuration refs", cfg.Ref, MaxConfigRefHops)
}

// note records what hop of the chain, bundle read at ref, says of r: the
// provider at hop 0, and the first offering with the ref it was read at.
func (r *ResolvedConfigRef) note(hop int, ref string, bundle *contract.Bundle) {
	p := bundle.Contract
	if hop == 0 {
		r.Provider, r.ProviderName, r.ProviderVersion, r.RefFS = p, p.Service.Name, p.Service.Version, bundle.FS
	}
	if r.Offering == nil && p.Service.Offering != "" {
		r.Offering, r.OfferingFS, r.OfferingRef = p, bundle.FS, ref
	}
}

// implementing reads, for an offering that implements an interface, that
// interface and every adapter its producers file binds, each by its ref.
// An adapter that does not read leaves Adapters partial: its keys are
// unknown, never refused.
func (r *ResolvedConfigRef) implementing(ctx context.Context, resolve resolveFrom, base string) {
	o := r.Offering
	if o == nil || o.Service.Implements == nil || o.Service.Implements.Adapter != "" || r.OfferingFS == nil {
		return
	}
	read := func(ref string) *contract.Bundle {
		bundle, _, err := resolve(ctx, base, "oci://"+contract.TrimOCIScheme(ref))
		if err != nil || bundle == nil || bundle.Contract == nil {
			return nil
		}
		return bundle
	}
	if bundle := read(o.Service.Implements.Ref); bundle != nil {
		r.Interface = &adapterkit.Bundle{Ref: contract.TrimOCIScheme(o.Service.Implements.Ref), Contract: bundle.Contract, Files: adapterkit.FilesOf(bundle.FS)}
	}
	data, _ := fs.ReadFile(r.OfferingFS, producer.OfferingFile) // no file binds nothing
	b, err := producer.ParseBinding(data)
	if err != nil || !b.Implementing() {
		return
	}
	r.Adapters = &OfferingAdapters{Binding: b, ByRef: map[string]OfferingAdapter{}}
	for _, ref := range b.AdapterRefs() {
		bundle := read(ref)
		if bundle == nil {
			r.Adapters.Partial = true
			continue
		}
		if ad, _, err := ReadOfferingAdapter(bundle.Contract, bundle.FS); err == nil {
			ad.Bundle.Ref = contract.TrimOCIScheme(ref)
			r.Adapters.ByRef[ref] = ad
		} else {
			r.Adapters.Partial = true
		}
	}
}

// readConfigSchema reads and compiles the configuration schema at path.
func readConfigSchema(fsys fs.FS, path string) (*jsonschema.Schema, error) {
	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		return nil, fmt.Errorf("cannot read schema %q: %w", path, err)
	}
	schema, err := compileConfigSchema(data)
	if err != nil {
		return nil, fmt.Errorf("schema %q failed to compile: %w", path, err)
	}
	return schema, nil
}

// SelectConfiguration picks the configuration of provider that entry takes
// values for: the one its selector names, else the only one. It reports a
// finding code and message when there is none to pick.
func SelectConfiguration(entry contract.Configuration, provider *contract.Contract) (contract.Configuration, string, string) {
	who := provider.Service.Name + "@" + provider.Service.Version
	want := entry.ProviderConfiguration
	names := make([]string, len(provider.Configurations))
	for i, pc := range provider.Configurations {
		names[i] = pc.Name
		if want != "" && pc.Name == want {
			return pc, "", ""
		}
	}
	switch {
	case want != "":
		return contract.Configuration{}, "CONFIG_REF_UNKNOWN_CONFIGURATION", fmt.Sprintf("%s declares no configuration %q%s", who, want, contract.DidYouMean(want, names))
	case len(names) == 1:
		return provider.Configurations[0], "", ""
	case len(names) == 0:
		return contract.Configuration{}, "CONFIG_REF_UNKNOWN_CONFIGURATION", who + " declares no configuration"
	}
	return contract.Configuration{}, "CONFIG_REF_AMBIGUOUS", fmt.Sprintf("%s declares %s (%s); set configuration: <name> to pick one", who, words.Count(len(names), "configuration", "configurations"), strings.Join(names, ", "))
}

// refNeeded reports whether a value depends on resolving cfg's ref: in 2.4 its
// selector and inline values do, as do environment values for it and a
// dependency on the same repository with a compatibility to check against.
func refNeeded(c *contract.Contract, cfg contract.Configuration, given map[string]bool) bool {
	if RefValuesAllowed(c.PactoVersion) || given[cfg.Name] {
		return true
	}
	repo := contract.OCIRepository(cfg.Ref)
	return slices.ContainsFunc(c.Dependencies, func(d contract.Dependency) bool {
		return contract.IsRange(d.Compatibility) && contract.OCIRepository(d.Ref) == repo
	})
}

// EnvironmentValueNames is each configuration some environment of c gives
// values for. A file that does not read gives none; the environments stage
// reports it.
func EnvironmentValueNames(c *contract.Contract, bundleFS fs.FS) map[string]bool {
	out := map[string]bool{}
	if bundleFS == nil {
		return out
	}
	for _, env := range c.Environments {
		_, values, _ := readEnvironmentValues(bundleFS, env) // a file-less environment gives none
		for name := range values {
			out[name] = true
		}
	}
	return out
}

// configRefsNotEnforced is local-only resolution: it resolves no ref and warns
// CONFIG_REF_NOT_ENFORCED for each ref configuration with values to check. With
// no bundle at all it says nothing, like [ResolvePoliciesFromBundle].
func configRefsNotEnforced(c *contract.Contract, bundleFS fs.FS) (ConfigRefs, ValidationResult) {
	var res ValidationResult
	if bundleFS == nil {
		return nil, res
	}
	// The environment files are read only when a ref configuration has no
	// inline values to warn on: most contracts have none, and a fleet build
	// validates every revision.
	var given map[string]bool
	for i, cfg := range c.Configurations {
		if cfg.Ref == "" {
			continue
		}
		if given == nil && len(cfg.Values) == 0 {
			given = EnvironmentValueNames(c, bundleFS)
		}
		if len(cfg.Values) > 0 || given[cfg.Name] {
			res.AddWarning(fmt.Sprintf("configurations[%d].ref", i), "CONFIG_REF_NOT_ENFORCED",
				fmt.Sprintf("values for configuration %s are not checked by local validation: its schema comes from %s; run validate with a resolver to check them", cfg.Name, cfg.Ref))
		}
	}
	return nil, res
}

// ConfigRefStage is the configuration-refs stage: res, the findings of
// resolving refs, plus each ref configuration's inline values checked against
// the resolved schema, a resolved revision outside the compatibility of a
// dependency on the same repository, and the provider's lifecycle warnings. It
// is skipped when c references no configuration, and when it would pass with a
// ref left unresolved.
func ConfigRefStage(c *contract.Contract, refs ConfigRefs, res ValidationResult, opts ConfigRefOptions) Stage {
	var declared, unverified []string
	for i, cfg := range c.Configurations {
		if cfg.Ref == "" {
			continue
		}
		declared = append(declared, cfg.Name)
		at := fmt.Sprintf("configurations[%d]", i)
		r := refs[cfg.Name]
		if r.Schema == nil {
			unverified = append(unverified, cfg.Name)
		} else if _, offering, _ := offeringDoc(r); !offering || !opts.OfferingValuesApart {
			checkRefValues(&res, at+".values", i, "configuration "+cfg.Name, cfg, r, refs)
		}
		checkInterfaceRefs(&res, at+".values", c, cfg, r)
		if r.Offering != nil {
			connectionNote(&res, at+".ref", cfg.Name, r)
		}
		checkConnectionEnv(&res, at+".env", cfg, r)
		checkAdapterValues(&res, c, at, cfg, r, refs)
		if r.Provider != nil {
			checkRefRange(&res, c, at+".ref", cfg, r.Provider)
			res.Warnings = append(res.Warnings, DependencyServiceWarnings(at, r.Provider, opts.Now)...)
		}
	}
	for _, env := range c.Environments {
		if env.Offering == nil {
			continue
		}
		declared = append(declared, env.Name)
		if refs[EnvironmentOfferingKey(env.Name)].Provider == nil {
			unverified = append(unverified, EnvironmentOfferingKey(env.Name))
		}
	}
	if len(declared) == 0 {
		return SkippedStages(skipNoConfigRefs, "configuration-refs")[0]
	}
	st := RanStage("configuration-refs", res)
	if st.Status == StagePass && len(unverified) > 0 {
		st.Status, st.Reason = StageSkip, "could not verify: "+strings.Join(unverified, ", ")
	}
	return st
}

// connectionNote warns ConnectionOutputsUndeclared when the offering r
// resolved configuration name to declares nothing a claim gives the
// workload, so no connection is wired for it. A producers file that does not
// read is left to the provision plan, which says why.
func connectionNote(res *ValidationResult, path, name string, r ResolvedConfigRef) {
	note := func(msg string) {
		if msg != "" {
			e, _ := refusal.Lookup(refusal.ConnectionOutputsUndeclared)
			res.AddWarning(path, string(finding.CodeConnectionOutputsUndeclared), msg+". Next: "+e.Next)
		}
	}
	if r.Adapters == nil {
		b, err := producer.ReadBinding(r.OfferingFS)
		if err == nil {
			note(b.UndeclaredOutputsNote(name, r.Offering.Service.Name))
		}
		return
	}
	// An implementing offering gives what the adapter bound where the claim
	// renders gives: each adapter it binds that was read is judged; one
	// that did not read is unknown here, never a note.
	for _, ref := range slices.Compact(slices.Sorted(maps.Values(r.Adapters.Binding.AdapterRefs()))) {
		if ad, read := r.Adapters.ByRef[ref]; read {
			note(ad.Binding.UndeclaredOutputsNote(name, r.Offering.Service.Name+" (adapter "+ad.Key+")"))
		}
	}
}

// checkRefValues reports each violation of r's schema by the inline values
// of cfg, configuration i. On an offering, tiered or not, a violation its
// parameters cover carries a parameter code, a missing required parameter
// ParameterRequired and a literal at a writeOnly path ParameterSensitive;
// the inline values apply in every environment, so they are never
// tier-checked. The offering's keyword rules judge them against refs, the
// consumer's configurations (see [checkOfferingRules]); a rule they cannot
// check here is a warning. A service's own schema keeps
// CONFIG_VALUES_VALIDATION_FAILED.
func checkRefValues(res *ValidationResult, path string, i int, who string, cfg contract.Configuration, r ResolvedConfigRef, refs ConfigRefs) {
	if len(cfg.Values) == 0 {
		return
	}
	legacy := func(v *jsonschema.ValidationError) {
		_, msg, _ := strings.Cut(v.Error()+enumSuggestion(v.ErrorKind), "': ")
		at := strings.TrimPrefix(jsonPointer(v.InstanceLocation), "/")
		res.addFieldError(path, "CONFIG_VALUES_VALIDATION_FAILED", fmt.Sprintf("%s at %s: %s", who, "/"+at, msg), strings.ReplaceAll(at, "/", "."))
	}
	values := EffectiveValues(cfg.Values, nil)
	doc, offering, _ := offeringDoc(r) // an inferred or unreadable offering keeps the generic code
	if !offering {
		for _, v := range schemaViolations(r.Schema.Validate(values)) {
			legacy(v)
		}
		return
	}
	o := offeringParams{r: r, doc: doc, cfgIdx: i, refs: refs, subject: func(p []string) string {
		return who + ": " + strings.Join(p, ".")
	}}
	reported := map[string]bool{}
	// the schema's own defaults count as given (schemax.WithDefaults), but only a literal set is sensitive
	withDefaults := schemax.WithDefaults(doc, EffectiveValues(cfg.Values, nil))
	for _, f := range append(append(o.sensitive(values), o.violations(r.Schema, withDefaults, legacy)...), o.rules(values)...) {
		switch {
		case f.note:
			res.AddWarning(path, f.code, f.msg)
		case !reported[paramKey(f.path)]:
			reported[paramKey(f.path)] = true
			res.addFieldError(path, f.code, f.msg, strings.Join(f.path, "."))
		}
	}
}

// checkRefRange reports a dependency of c on cfg's repository whose
// compatibility the resolved provider's version is outside of. A range or
// version that does not read is unknown and reports nothing.
func checkRefRange(res *ValidationResult, c *contract.Contract, path string, cfg contract.Configuration, provider *contract.Contract) {
	repo := contract.OCIRepository(cfg.Ref)
	for _, d := range c.Dependencies {
		if d.Compatibility == "" || contract.OCIRepository(d.Ref) != repo {
			continue
		}
		rng, err := contract.ParseRange(d.Compatibility)
		if err != nil {
			continue
		}
		if ok, err := rng.Check(provider.Service.Version); err == nil && !ok {
			res.AddError(path, "CONFIG_REF_VERSION_OUTSIDE_RANGE", fmt.Sprintf("configuration %s: ref %q resolves %s@%s, outside the compatibility %s of dependency %s",
				cfg.Name, cfg.Ref, provider.Service.Name, provider.Service.Version, d.Compatibility, d.Name))
		}
	}
}

// DependencyServiceWarnings returns the warning for a deprecated provider, the
// contract a consumer's dependency or configuration ref at path resolved to,
// naming its sunset and successor. From the sunset date on the code is
// DEPENDENCY_SERVICE_SUNSET instead of DEPENDENCY_SERVICE_DEPRECATED. Both stay
// warnings, for the reasons [DeprecatedInterfaceWarnings] gives.
func DependencyServiceWarnings(path string, provider *contract.Contract, now time.Time) []contract.ValidationWarning {
	l := provider.Service.Lifecycle
	if l == nil {
		return nil
	}
	code, msg := "DEPENDENCY_SERVICE_DEPRECATED", fmt.Sprintf("%s@%s is deprecated since %s", provider.Service.Name, provider.Service.Version, l.Deprecated)
	switch {
	case l.SunsetReached(now):
		code, msg = "DEPENDENCY_SERVICE_SUNSET", msg+fmt.Sprintf(" and reached its sunset %s: it may be retired in any release", l.Sunset)
	case l.Sunset != "":
		msg += fmt.Sprintf(", sunset %s", l.Sunset)
	}
	if l.Successor != "" {
		msg += fmt.Sprintf("; successor %s", l.Successor)
	}
	return []contract.ValidationWarning{{Path: path, Code: code, Message: msg}}
}
