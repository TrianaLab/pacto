package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/graph"
	"github.com/trianalab/pacto/v5/pkg/lock"
	"github.com/trianalab/pacto/v5/pkg/logging"
	"github.com/trianalab/pacto/v5/pkg/override"
	"github.com/trianalab/pacto/v5/pkg/readiness"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// ValidateOptions holds options for the validate command.
type ValidateOptions struct {
	Path      string
	Overrides override.Overrides
	// Readiness, when true, also enforces the readiness gate: validation fails if
	// the derived readiness score is below the declared (or default 100) minScore.
	// Off by default because the gate is time-dependent (it reads expiry dates),
	// which would otherwise make plain validation non-deterministic.
	Readiness bool
	// Closure, when true, also checks every contract in the dependency closure
	// against the policies the ROOT resolves. Off by default: it fetches every
	// dependency, and a dependency's own policies stay its owner's business.
	Closure bool
	// Profile is the installation profile the contract is checked for
	// (pacto block check --profile): under block.ProfilePlatform an offering
	// reference that names no digest is an error, elsewhere a warning.
	Profile string
}

// ValidateResult holds the result of the validate command. Stages lists every
// stage in order; Errors and Warnings hold all of theirs, in the same order.
// File is the contract file the errors' Line and Column point into, and Next
// is the one command to run now.
type ValidateResult struct {
	Path     string                       `json:"path"`
	File     string                       `json:"file"`
	Valid    bool                         `json:"valid"`
	Errors   []contract.ValidationError   `json:"errors"`
	Warnings []contract.ValidationWarning `json:"warnings"`
	Stages   []validation.Stage           `json:"stages"`
	Next     string                       `json:"next"`
	// Inferred lists what the read implied rather than read from pacto.yaml,
	// and VersionDeclared whether pacto.yaml declares service.version. Both
	// describe a contract that loaded; they are absent when it did not, so an
	// unknown never reads as "not declared".
	Inferred        []contract.Inferred `json:"inferred,omitempty"`
	VersionDeclared *bool               `json:"versionDeclared,omitempty"`
	// ContractCompleteness is how completely the contract describes its
	// service, section by section; absent when it did not load.
	ContractCompleteness *contract.ContractCompleteness `json:"contractCompleteness,omitempty"`
}

// stageOrder is every stage of a validate run, in the order it runs them.
var stageOrder = []string{"load", "lock", "structural", "cross-field", "policy", "configuration-refs", "environments", "guarantees", "readiness", "closure"}

// Validate loads a contract, runs validation, and returns the result.
func (s *Service) Validate(ctx context.Context, opts ValidateOptions) (*ValidateResult, error) {
	ref := defaultPath(opts.Path)

	logging.LoggerFromContext(ctx).Debug("resolving contract for validation", "ref", ref)
	bundle, asWritten, err := s.resolveBundleAsWritten(ctx, ref, opts.Overrides)
	if err != nil {
		return newValidateResult(ref, opts, nil, failedStage("load", "PARSE_ERROR", err)), nil
	}
	stages := []validation.Stage{validation.RanStage("load", validation.ValidationResult{})}

	lockPath, local := lockPathFor(ref)
	if lerr := s.verifyLockIfPresent(ctx, ref, bundle); lerr != nil {
		return implied(newValidateResult(ref, opts, nil, append(stages, failedStage("lock", lockCode(lerr), lerr))...), bundle), nil
	}
	if _, err := os.Stat(lockPath); local && err == nil {
		stages = append(stages, validation.RanStage("lock", validation.ValidationResult{}))
	} else {
		reason := "no " + lock.FileName
		if !local {
			reason = "not checked for registry references"
		}
		stages = append(stages, validation.SkippedStages(reason, "lock")...)
	}

	// Raw YAML for structural validation. Unreadable is fatal here: unlike the
	// rendering path, validation cannot report a verdict on a document it never saw.
	rawYAML, err := bundle.Raw()
	if err != nil {
		return nil, err
	}

	logging.LoggerFromContext(ctx).Debug("running validation", "ref", ref)
	var resolver validation.BundleResolver
	if s.BundleStore != nil {
		resolver = s.PolicyResolver(ref)
	}
	layers, refs := validation.ValidateStagesOfferingValuesApartAt(ctx, bundle.Contract, rawYAML, bundle.FS, resolver, s.env().now())
	stages = append(stages, withOfferingSchemaRules(withBlockChecks(ctx, layers, bundle.Contract, bundle.FS, refs), bundle.Contract, bundle.FS)...)
	withUnpinnedOfferings(stages, bundle.Contract, refs, opts.Profile)
	s.withRouteGateways(ctx, stages, bundle.Contract, rawYAML, refs)
	stages = withExpiredEnvironments(stages, bundle.Contract, s.env().now())
	stages = append(stages, s.guaranteeStage(ctx, ref, bundle.Contract))

	// Opt-in readiness gate. Time-dependent, so only when explicitly requested.
	if opts.Readiness {
		var r validation.ValidationResult
		if eval := readiness.Evaluate(bundle.Contract.Readiness, s.env().now()); eval != nil && !eval.Passing {
			state := "score below gate"
			if eval.Expired {
				state = "assessment expired"
			}
			r.AddError("readiness", "READINESS_GATE_UNMET", fmt.Sprintf("%s: score %d, minScore %d (%d done, %d partial, %d not-done, %d deferred)",
				state, eval.Score, eval.MinScore, eval.DoneCount, eval.PartialCount, eval.NotDoneCount, eval.DeferredCount))
		}
		stages = append(stages, validation.RanStage("readiness", r))
	}

	if opts.Closure {
		ce, cw := s.closureFindings(ctx, ref, bundle, resolver)
		stages = append(stages, validation.RanStage("closure", validation.ValidationResult{Errors: ce, Warnings: cw}))
	}
	stages = s.withBehind(ctx, stages, bundle.Contract, asWritten, resolver, local)

	res := implied(newValidateResult(ref, opts, rawYAML, stages...), bundle)
	if res.Valid {
		res.Next = NextAfterValid(ref, s.targetSourceConfigured())
	}
	return res, nil
}

// withBlockChecks judges the values of every configuration of c whose ref
// resolved to an offering (refs; the stages left them out) with block.Check,
// inline and per environment: an inline refusal joins the
// configuration-refs stage at configurations[<name>].values.<key>, a
// per-environment one the environments stage at
// environments[<env>].<name>.<key> in the values file. Each message names
// the closest value the offering accepts, when there is one. A configuration
// whose offering does not read, or is inferred, stays the stages'; nil refs
// (an earlier stage failed) judge nothing.
func withBlockChecks(ctx context.Context, stages []validation.Stage, c *contract.Contract, fsys fs.FS, refs validation.ConfigRefs) []validation.Stage {
	if refs == nil {
		return stages
	}
	at := func(name string) *validation.Stage {
		return &stages[slices.IndexFunc(stages, func(s validation.Stage) bool { return s.Name == name })]
	}
	inline, perEnv := at("configuration-refs"), at("environments")
	for _, cfg := range c.Configurations {
		doc, why := validation.OfferingSchema(refs[cfg.Name])
		if cfg.Ref == "" || why != "" {
			continue
		}
		in, files, ok := blockInput(c, cfg, refs[cfg.Name].Offering.Service.Offering, doc, fsys, perEnv)
		if !ok {
			continue
		}
		in.Refs = refs
		out, notes := block.Checked(ctx, in)
		for _, r := range out {
			if e, inEnv := blockError(r, cfg.Name, cfg.Ref, refs[cfg.Name].Offering.Service, files, fsys); inEnv {
				addError(perEnv, e)
			} else {
				addError(inline, e)
			}
		}
		for _, n := range notes {
			addNote(inline, perEnv, n, cfg.Name)
		}
	}
	hostChecks(c, fsys, refs, inline)
	environmentOfferingChecks(ctx, c, refs, perEnv)
	return stages
}

// hostChecks adds to st each HostsDisagree of c (validation.HostRefusals)
// over the offering schemas refs resolved and each environment's file.
func hostChecks(c *contract.Contract, fsys fs.FS, refs validation.ConfigRefs, st *validation.Stage) {
	schemaOf := func(name string) map[string]any {
		doc, _ := validation.OfferingSchema(refs[name])
		return doc
	}
	envValues := func(e contract.Environment) map[string]any {
		_, values, _ := contract.ReadEnvironmentValues(fsys, e)
		return values
	}
	for _, r := range validation.HostRefusals(c, schemaOf, envValues) {
		name, field, _ := strings.Cut(strings.TrimPrefix(r.Path, "configurations."), ".")
		entry, _ := refusal.Lookup(r.Code)
		addError(st, contract.ValidationError{Path: "configurations[" + name + "]." + field, Code: string(r.Code), Message: r.Message + ". Next: " + entry.Next})
	}
}

// environmentOfferingChecks judges, with block.Check, the values each
// environment of c sets on the offering it is built from, once refs
// resolved it and it produces a cluster: a refusal joins the environments
// stage st at environments[<i>].offering.values.<key>, a note as a warning.
func environmentOfferingChecks(ctx context.Context, c *contract.Contract, refs validation.ConfigRefs, st *validation.Stage) {
	for i, env := range c.Environments {
		if env.Offering == nil {
			continue
		}
		at := fmt.Sprintf("environments[%d].offering", i)
		r := refs[validation.EnvironmentOfferingKey(env.Name)]
		doc, why := validation.OfferingSchema(r)
		if why != "" || slices.ContainsFunc(st.Errors, func(e contract.ValidationError) bool { return e.Path == at+".ref" }) {
			continue
		}
		o := r.Offering.Service
		out, notes := block.Checked(ctx, block.Input{Block: block.Block{Kind: block.KindOffering, Name: o.Offering, Params: doc}, Values: env.Offering.Values, Refs: refs})
		for _, f := range out {
			msg := "environment " + env.Name + " offering " + o.Name + " " + o.Version + ": " + clause(f.Path, f.Message)
			if f.Closest != "" {
				msg += "; closest accepted value: " + f.Closest
			}
			entry, _ := refusal.Lookup(f.Code)
			addError(st, contract.ValidationError{Path: at + "." + f.Path, Code: string(f.Code), Message: msg + ". Next: " + entry.Next})
		}
		for _, n := range notes {
			st.Warnings = append(st.Warnings, contract.ValidationWarning{Path: at + "." + n.Path, Code: string(n.Code), Message: "environment " + env.Name + ": " + clause(n.Path, n.Message) + ". Next: " + n.Next})
		}
	}
}

// withOfferingSchemaRules adds to the cross-field stage, when it ran, what
// validation.OfferingSchemaRules finds in the parameter schemas of c, an
// offering: pacto check refuses an open or badly defaulted one with the
// codes acceptance and the plan give.
func withOfferingSchemaRules(stages []validation.Stage, c *contract.Contract, fsys fs.FS) []validation.Stage {
	i := slices.IndexFunc(stages, func(s validation.Stage) bool { return s.Name == "cross-field" })
	if i < 0 || stages[i].Status == validation.StageSkip {
		return stages
	}
	r := validation.OfferingSchemaRules(c, fsys)
	for _, e := range r.Errors {
		addError(&stages[i], e)
	}
	stages[i].Warnings = append(stages[i].Warnings, r.Warnings...)
	return stages
}

// unreadProfile ends an unpinned offering warning when no profile was
// given: the same reference is an error under the platform profile.
const unreadProfile = "; profile not read: under profile " + block.ProfilePlatform + " this is an error (pacto validate --block --profile " + block.ProfilePlatform + ")"

// withUnpinnedOfferings adds to the configuration-refs stage
// OfferingRefNotPinned for each offering reference of c that names no
// digest (block.UnpinnedOfferings): an error under profile, the platform
// profile, a warning otherwise, saying so when no profile was given. nil
// refs (an earlier stage failed) add nothing.
func withUnpinnedOfferings(stages []validation.Stage, c *contract.Contract, refs validation.ConfigRefs, profile string) {
	if refs == nil {
		return
	}
	st := &stages[slices.IndexFunc(stages, func(s validation.Stage) bool { return s.Name == "configuration-refs" })]
	found, refused := block.UnpinnedOfferings(c, refs, block.Facts{Profile: profile})
	for _, r := range found {
		msg := r.Message + ". Next: " + r.CLI
		switch {
		case refused:
			addError(st, contract.ValidationError{Path: r.Path, Code: string(r.Code), Message: msg})
		case profile == "":
			st.Warnings = append(st.Warnings, contract.ValidationWarning{Path: r.Path, Code: string(r.Code), Message: r.Message + unreadProfile + ". Next: " + r.CLI})
		default:
			st.Warnings = append(st.Warnings, contract.ValidationWarning{Path: r.Path, Code: string(r.Code), Message: msg})
		}
	}
}

// withRouteGateways adds to the configuration-refs stage every refusal the
// plan's use check answers for c (block.Kernel.RouteRefusals), such as a
// route through a gateway the registry does not hold: validate and plan
// judge a use by the one rule. The registry is the one the first offering
// with values is published under, where the services its uses name live. nil refs
// (an earlier stage failed) add nothing.
func (s *Service) withRouteGateways(ctx context.Context, stages []validation.Stage, c *contract.Contract, raw []byte, refs validation.ConfigRefs) {
	if refs == nil || s.BundleStore == nil {
		return
	}
	registry := ""
	for _, cfg := range c.Configurations {
		if cfg.Ref != "" && len(cfg.Values) > 0 {
			registry = path.Dir(block.ParseRef(contract.TrimOCIScheme(cfg.Ref)).Repo)
			break
		}
	}
	if registry == "" {
		return
	}
	st := &stages[slices.IndexFunc(stages, func(s validation.Stage) bool { return s.Name == "configuration-refs" })]
	for _, r := range s.BlockKernel().RouteRefusals(ctx, c.Service.Name, registry, raw) {
		addError(st, contract.ValidationError{Path: r.Path, Code: string(r.Code), Message: r.Message + ". Next: " + cmp.Or(r.CLI, r.MCP)})
	}
}

// clause is a block check's message about the field at path as a clause of
// a validate line, which goes on (a closest value, a next step): the field
// path first and no full stop. The check words it as the sentence a form
// shows at that field ("The field values.x ...", validation said).
func clause(path, m string) string {
	m = strings.TrimSuffix(m, ".")
	for _, p := range []string{"The field ", "About the field "} {
		if rest, ok := strings.CutPrefix(m, p+path); ok {
			return path + rest
		}
	}
	return m
}

// addNote records block.Check's note n on configuration cfgName as a
// warning, never a failure: on the environments stage for an environment's
// value, on the inline stage otherwise.
func addNote(inline, perEnv *validation.Stage, n block.Note, cfgName string) {
	env, key, inEnv := envField(n.Path)
	if !inEnv {
		key = strings.TrimPrefix(n.Path, "values.")
	}
	msg := "configuration " + cfgName + ": " + key + strings.TrimPrefix(clause(n.Path, n.Message), n.Path) + ". Next: " + n.Next
	if inEnv {
		perEnv.Warnings = append(perEnv.Warnings, contract.ValidationWarning{Path: "environments[" + env + "]." + cfgName + "." + key, Code: string(n.Code),
			Message: "environment " + env + ": " + msg})
		return
	}
	inline.Warnings = append(inline.Warnings, contract.ValidationWarning{Path: "configurations[" + cfgName + "]." + n.Path, Code: string(n.Code), Message: msg})
}

// blockInput is the block.Check input for cfg, an offering's configuration
// whose schema is doc: its inline values and each environment's, and the
// environment each one came from. A required configuration holds in every
// environment, on its defaults where one sets nothing; an environment that
// replaces the values whole is refused on perEnv. ok is false with nothing
// set and nothing required: no value to judge.
func blockInput(c *contract.Contract, cfg contract.Configuration, name string, doc map[string]any, fsys fs.FS, perEnv *validation.Stage) (block.Input, map[string]contract.Environment, bool) {
	everyEnv := cfg.Required && validation.RefValuesAllowed(c.PactoVersion)
	in := block.Input{Block: block.Block{Kind: block.KindOffering, Name: name, Params: doc}, Values: cfg.Values, Environments: map[string]map[string]any{}}
	files := map[string]contract.Environment{}
	for _, env := range c.Environments {
		_, values, _ := contract.ReadEnvironmentValues(fsys, env) // the environments stage reports a file that does not read
		switch given := values[cfg.Name].(type) {
		case map[string]any:
			in.Environments[env.Name], files[env.Name] = given, env
		case nil:
			if everyEnv {
				in.Environments[env.Name], files[env.Name] = map[string]any{}, env
			}
		default:
			addError(perEnv, contract.ValidationError{Path: "environments[" + env.Name + "]." + cfg.Name, Code: string(refusal.TierNotTunable), File: env.File,
				Message: "environment " + env.Name + " replaces the values of configuration " + cfg.Name + " whole, and an environment changes only tunable fields"})
		}
	}
	// An empty values ({}) is judged like any other (an optional
	// configuration nothing sets is not): a required parameter
	// it leaves out is ParameterRequired here as in pacto block check, plan
	// and pacto_block_check, all one block.Check (unified audit R9-15).
	return in, files, cfg.Values != nil || len(in.Environments) > 0 || everyEnv
}

// blockError is block.Check's refusal r of configuration cfgName (offering
// o) as a validate error ending with its next step, and whether it is an
// environment's: in the values file that environment's entry in files
// names, located there.
func blockError(r refusal.Refusal, cfgName, ref string, o contract.Service, files map[string]contract.Environment, fsys fs.FS) (contract.ValidationError, bool) {
	env, key, inEnv := envField(r.Path)
	if !inEnv {
		key = strings.TrimPrefix(r.Path, "values.")
	}
	msg := "configuration " + cfgName + " of offering " + o.Name + " " + o.Version + ": "
	if tail, named := strings.CutPrefix(clause(r.Path, r.Message), r.Path); named {
		msg += key + tail
	} else {
		msg += clause(r.Path, r.Message) // a refusal of the whole schema names no field
	}
	if r.Closest != "" {
		msg += "; closest accepted value: " + r.Closest
	}
	entry, _ := refusal.Lookup(r.Code)
	next := entry.Next
	switch r.Code {
	case refusal.TierNotTunable:
		next = "set it once in configurations[" + cfgName + "].values, or ask " + cmp.Or(o.Owner.DisplayString(), "the offering owner") + " to mark it " + schemax.TierKeyword + ": " + schemax.TierTunable
	case refusal.ParameterOutOfRange, refusal.ParameterNotDeclared, refusal.ClassNotOffered, refusal.ParameterRequired:
		// R14-30 (RC18): the command that reads the offering's parameters, the one block read of every kind
		next += refusal.ParamsHint(ref)
	}
	msg += ". Next: " + next
	if !inEnv {
		return contract.ValidationError{Path: "configurations[" + cfgName + "]." + r.Path, Code: string(r.Code), Message: msg}, false
	}
	e := contract.ValidationError{Path: "environments[" + env + "]." + cfgName + "." + key, Code: string(r.Code), File: files[env].File, Message: "environment " + env + ": " + msg}
	raw, _, _ := contract.ReadEnvironmentValues(fsys, files[env])
	e.Line, e.Column = contract.LocateSegments(raw, append([]string{cfgName}, strings.Split(key, ".")...))
	return e, true
}

// addError records e on st, which then fails.
func addError(st *validation.Stage, e contract.ValidationError) {
	st.Errors = append(st.Errors, e)
	st.Status, st.Reason = validation.StageFail, ""
}

// implied records on res what the loaded bundle implied and how complete
// its contract is.
func implied(res *ValidateResult, b *contract.Bundle) *ValidateResult {
	res.Inferred, res.VersionDeclared = b.Inferred, new(b.Contract.Service.Version != "")
	rec, _ := contract.ReadInferredRecord(b.FS) // ponytail: an unreadable record is reported by its own check; completeness then reads none
	res.ContractCompleteness = new(contract.Completeness(b.Contract, rec))
	return res
}

// withExpiredEnvironments adds an ENVIRONMENT_EXPIRED warning to the
// environments stage for every environment expired at now. The stage keeps its
// status and reason: a skipped stage still warns.
func withExpiredEnvironments(stages []validation.Stage, c *contract.Contract, now time.Time) []validation.Stage {
	for i := range stages {
		if stages[i].Name == "environments" {
			stages[i].Warnings = append(stages[i].Warnings, validation.ExpiredEnvironmentWarnings(c, now)...)
		}
	}
	return stages
}

// withBehind adds a CONTRACT_BEHIND info finding to the structural stage when
// the pacto.yaml in fsys, the bundle as written before any override, declares
// a pactoVersion older than the current one, saying whether raising it keeps
// what the contract means. It runs after every other stage: a run that
// already fails anywhere cannot tell, so the raise is never judged keeping.
// c is the contract after overrides; only a pacto.yaml that cannot be read
// falls back to its version. A skipped structural stage still carries it.
// local says the bundle is a file on disk that pacto migrate can rewrite.
func (s *Service) withBehind(ctx context.Context, stages []validation.Stage, c *contract.Contract, fsys fs.FS, resolver validation.BundleResolver, local bool) []validation.Stage {
	merged := validation.Merged(stages)
	failing := !merged.IsValid()
	check := validation.UpgradeCheck(ctx, fsys, resolver, s.env().now())
	raw, err := fs.ReadFile(fsys, DefaultContractPath)
	var up contract.Upgraded
	if err == nil {
		// ponytail: this validates the original again; pass the run's own
		// findings into Upgrade if validate time matters.
		up, err = contract.Upgrade(raw, contract.Current(), func(b []byte) ([]contract.ValidationError, []contract.ValidationWarning, error) {
			if failing {
				return nil, nil, validation.ErrUnverified
			}
			return check(b)
		})
	}
	declared := up.From
	if declared == "" {
		declared = c.PactoVersion // pacto.yaml did not read or its pactoVersion did not parse
	}
	current, behind := contract.Behind(declared)
	if !behind || (err == nil && up.Kept == nil && up.To == up.From) {
		return stages // at or past current as written, or no pactoVersion written
	}
	w := contract.ValidationWarning{Path: "pactoVersion", Code: string(finding.CodeContractBehind), Message: behindMessage(c, declared, current, up, err, local)}
	for i := range stages {
		if stages[i].Name == "structural" {
			stages[i].Warnings = append(stages[i].Warnings, w)
		}
	}
	return stages
}

// behindMessage says that the declared pactoVersion is behind current, what
// raising it does, given the Upgrade result up and its error, and what pacto
// ci does with it. A run that already fails says only that: pacto ci refuses
// an invalid contract. When the raise keeps the meaning of a local file, it
// also names pacto migrate.
func behindMessage(c *contract.Contract, declared, current string, up contract.Upgraded, err error, local bool) string {
	head := fmt.Sprintf("pactoVersion %q is behind %q; ", declared, current)
	// pacto ci publishes a kept behind contract only through its own publish
	// section: it derives none below the current pactoVersion (behindOK).
	asWritten := "; pacto ci publishes it as written"
	if c.Publish == nil {
		asWritten = fmt.Sprintf("; pacto ci cannot publish it as written with no publish section, so it fails until pactoVersion is %q", current)
	}
	switch {
	case errors.Is(err, validation.ErrUnverified):
		return head + err.Error()
	case err != nil:
		return head + err.Error() + asWritten
	case up.Kept != nil:
		return head + fmt.Sprintf("setting pactoVersion: %q would add %s at %s, so review that first", current, up.Kept.Code, up.Kept.Path) + asWritten
	}
	hint := ""
	if local {
		hint = migrateHint
	}
	var refs []string
	for _, cfg := range c.Configurations {
		if cfg.Ref != "" {
			refs = append(refs, cfg.Name)
		}
	}
	if len(refs) > 0 && !validation.RefValuesAllowed(up.From) && validation.RefValuesAllowed(current) {
		return head + fmt.Sprintf("setting pactoVersion: %q adds no validation finding; the operator then also accepts ContractOverrides values for its ref configurations (%s); pacto ci publishes it as %s when it next publishes this service, if its own check agrees", current, strings.Join(refs, ", "), current) + hint
	}
	return head + fmt.Sprintf("setting pactoVersion: %q keeps what this contract means; pacto ci publishes it as %s when it next publishes this service, if its own check agrees", current, current) + hint
}

// migrateHint ends a CONTRACT_BEHIND message whose raise keeps the meaning of
// a local pacto.yaml.
const migrateHint = "; run `pacto migrate` to rewrite the file"

// failedStage is the stage name, failed with err under code.
func failedStage(name, code string, err error) validation.Stage {
	return validation.RanStage(name, validation.ValidationResult{Errors: []contract.ValidationError{{Code: code, Message: err.Error()}}})
}

var (
	// parseLineRe finds the line a YAML decode error names.
	parseLineRe = regexp.MustCompile(`line (\d+):`)
	// fixCommandRe finds the command a lock error tells the reader to run.
	fixCommandRe = regexp.MustCompile("run `(pacto [^`]+)`")
)

// newValidateResult folds stages into a result. It locates each error in raw,
// lists every stage that did not run as skipped, and names in Next the
// narrowest command to run now.
func newValidateResult(ref string, opts ValidateOptions, raw []byte, stages ...validation.Stage) *ValidateResult {
	file := DefaultContractPath
	if !isOCIRef(ref) {
		file = filepath.Join(ref, DefaultContractPath)
	}
	ran := map[string]validation.Stage{}
	failed := ""
	for i := range stages {
		if failed == "" && stages[i].Status == validation.StageFail {
			failed = stages[i].Name
		}
		// With overrides, raw is the merged document, whose lines are not the
		// file's, so an error there carries no position. An error in another
		// file keeps the position its reporter gave it.
		if opts.Overrides.IsEmpty() {
			locate(raw, stages[i].Errors)
		}
		inBundle(ref, stages[i].Errors)
		// In file order, so the first error, the one Next names, is the same on
		// every run: the schema layer reports its errors in no fixed order.
		slices.SortStableFunc(stages[i].Errors, func(a, b contract.ValidationError) int {
			unlocated := func(e contract.ValidationError) int {
				if e.Line == 0 {
					return 1
				}
				return 0
			}
			return cmp.Or(cmp.Compare(unlocated(a), unlocated(b)), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column),
				cmp.Compare(a.Path, b.Path), cmp.Compare(a.Message, b.Message))
		})
		ran[stages[i].Name] = stages[i]
	}
	asked := map[string]bool{"readiness": opts.Readiness, "closure": opts.Closure}
	ordered := make([]validation.Stage, len(stageOrder))
	for i, name := range stageOrder {
		st, ok := ran[name]
		if ask, optIn := asked[name]; !ok && optIn && !ask {
			st = validation.SkippedStages("not requested (--"+name+")", name)[0]
		} else if !ok {
			st = validation.SkippedStages(failed+" failed", name)[0]
		}
		ordered[i] = st
	}

	r := validation.Merged(ordered)
	res := &ValidateResult{Path: ref, File: file, Valid: r.IsValid(), Errors: r.Errors, Warnings: r.Warnings, Stages: ordered}
	if !res.Valid {
		res.Next = nextFix(res, rerunCommand(ref, opts), !opts.Overrides.IsEmpty())
	}
	return res
}

// EvidenceSourceEnv is the Evidence Server a command reads targets from
// when no flag names one.
const EvidenceSourceEnv = "PACTO_EVIDENCE_SOURCE_URL"

// targetSourceConfigured is whether a source of what runs is configured
// without a flag: a kube context or an Evidence Server.
func (s *Service) targetSourceConfigured() bool {
	return s.env().kubeContext() != "" || os.Getenv(EvidenceSourceEnv) != ""
}

// NextAfterValid is the step after a valid contract at ref, by what is
// configured: with a source of what runs, judge ref against it; without
// one, an answer about what runs would only say it read nothing, so add
// Pacto to CI, where every change is judged against its base.
func NextAfterValid(ref string, targetSource bool) string {
	if targetSource {
		return "pacto impact --running " + ref
	}
	return "pacto ci init"
}

// inBundle names each error's own file by its path from the working
// directory, as File names pacto.yaml.
func inBundle(ref string, errs []contract.ValidationError) {
	for j := range errs {
		if errs[j].File != "" && !isOCIRef(ref) {
			errs[j].File = filepath.Join(ref, errs[j].File)
		}
	}
}

// locate sets each error's line and column in raw, leaving an error in
// another file where its reporter located it.
func locate(raw []byte, errs []contract.ValidationError) {
	for j := range errs {
		e := &errs[j]
		if e.File != "" {
			continue
		}
		e.Line, e.Column = contract.Locate(raw, e.Path)
		if m := parseLineRe.FindStringSubmatch(e.Message); e.Code == "PARSE_ERROR" && m != nil {
			e.Line, _ = strconv.Atoi(m[1])
		}
	}
}

// nextFix is what to do about the first error: the command a lock error names,
// or where to fix the contract and the command that checks it again. With
// overrides the error may come from a --set or -f value, so Next names both.
func nextFix(r *ValidateResult, rerun string, overridden bool) string {
	e := r.Errors[0]
	if m := fixCommandRe.FindStringSubmatch(e.Message); strings.HasPrefix(e.Code, "LOCK_") && m != nil {
		return m[1] + " " + r.Path
	}
	if _, err := os.Stat(r.Path); !isOCIRef(r.Path) && errors.Is(err, fs.ErrNotExist) {
		return r.Path + " does not exist: run pacto validate on the directory that holds " + DefaultContractPath
	}
	// An error in another file, such as an environment's, is where its
	// reporter located it: overrides change pacto.yaml alone.
	if overridden && e.File == "" {
		return fmt.Sprintf("fix %s [%s] in %s or in the --set and -f values, then run %s", e.Path, e.Code, r.File, rerun)
	}
	return fmt.Sprintf("fix %s [%s], then run %s", r.Where(e), e.Code, rerun)
}

// Where is the place an error points at: its contract path, and its file
// position when known.
func (r *ValidateResult) Where(e contract.ValidationError) string {
	at := cmp.Or(e.File, r.File)
	if e.Line > 0 {
		at += ":" + strconv.Itoa(e.Line)
	}
	if e.Column > 0 {
		at += ":" + strconv.Itoa(e.Column)
	}
	if e.Path == "" {
		return at
	}
	return e.Path + " at " + at
}

// rerunCommand is the pacto validate command line opts stand for.
//
// ponytail: values are not shell-quoted; a --set value with a space needs
// quoting by hand.
func rerunCommand(ref string, opts ValidateOptions) string {
	args := []string{"pacto", "validate"}
	if opts.Readiness {
		args = append(args, "--readiness")
	}
	if opts.Closure {
		args = append(args, "--closure")
	}
	if opts.Profile != "" {
		args = append(args, "--profile", opts.Profile)
	}
	for _, f := range opts.Overrides.ValueFiles {
		args = append(args, "-f", f)
	}
	for _, kv := range opts.Overrides.SetValues {
		args = append(args, "--set", kv)
	}
	return strings.Join(append(args, ref), " ")
}

// guaranteeStage checks what each direct dependency requires against its
// provider's contract, reporting every unmet guarantee at once. It is skipped
// when no dependency declares requires. An unmet
// guarantee is a confirmed contradiction between two declared contracts:
// GUARANTEE_UNMET, an error on a required dependency and a warning on an
// optional one, which by definition the service runs without. A provider
// Pacto cannot fetch leaves its requirements unknown: GUARANTEE_UNVERIFIED, a
// warning, never a pass: the stage passes only when every requirement was
// checked and none failed, and a stage with an unchecked requirement and no
// failure is skipped with a reason naming what it could not verify. Only dependencies that declare requires are fetched,
// so a contract without them validates offline as before; what a dependency's
// own dependencies require stays its owner's business.
func (s *Service) guaranteeStage(ctx context.Context, ref string, c *contract.Contract) validation.Stage {
	var errs []contract.ValidationError
	var warns []contract.ValidationWarning
	fetcher := s.newDepFetcher(ref)
	checked := false
	var unverified []string
	for i, dep := range c.Dependencies {
		if len(dep.Requires) == 0 {
			continue
		}
		checked = true
		path := fmt.Sprintf("dependencies[%d].requires", i)
		var b *contract.Bundle
		err := fmt.Errorf("it has no ref, so there is no contract to read")
		if dep.Ref != "" {
			b, err = fetcher.Fetch(ctx, dep)
		}
		if err != nil {
			warns = append(warns, contract.ValidationWarning{Path: path, Code: "GUARANTEE_UNVERIFIED",
				Message: fmt.Sprintf("cannot check what %s requires from %s: %v", c.Service.Name, dep.Name, err)})
			unverified = append(unverified, dep.Name)
			continue
		}
		for _, m := range contract.Unmet(c.Service.Name, dep, b.Contract) {
			if dep.Required {
				errs = append(errs, contract.ValidationError{Path: path, Code: "GUARANTEE_UNMET", Message: m.String()})
			} else {
				warns = append(warns, contract.ValidationWarning{Path: path, Code: "GUARANTEE_UNMET", Message: m.String()})
			}
		}
	}
	if !checked {
		return validation.SkippedStages("no dependency declares requires", "guarantees")[0]
	}
	st := validation.RanStage("guarantees", validation.ValidationResult{Errors: errs, Warnings: warns})
	if st.Status == validation.StagePass && len(unverified) > 0 {
		st.Status, st.Reason = validation.StageSkip, "could not verify: "+strings.Join(unverified, ", ")
	}
	return st
}

// closureFindings checks every contract in the root's dependency closure against
// the policies the root resolves. It fails closed: a dependency that cannot be
// resolved, or whose contract cannot be read, is an error. External
// dependencies carry no contract and are skipped. It also warns about each
// deprecated interface of a provider the root depends on directly.
//
// A root whose own policies fail to resolve is already invalid, so the closure
// is then checked for resolution failures only.
//
// ponytail: the closure is resolved again after verifyLockIfPresent resolved it
// for the lock check, so a tag re-pushed between the two reads is not caught;
// a lock-pinned fetcher closes that window if it matters.
func (s *Service) closureFindings(ctx context.Context, ref string, bundle *contract.Bundle, resolver validation.BundleResolver) ([]contract.ValidationError, []contract.ValidationWarning) {
	policies, pr := validation.ResolvePoliciesWithResolver(ctx, bundle.Contract, bundle.FS, resolver)
	if !pr.IsValid() {
		policies = nil
	}
	res := graph.ResolveWithOptions(ctx, bundle.Contract, s.newDepFetcher(ref), graph.ResolveOptions{})

	var errs []contract.ValidationError
	// The resolver keys nodes on the declaring base, so one service reached
	// through two directories (a diamond) is two nodes. Check it once, keyed on
	// content too: a local copy with edits and the published bundle can share a
	// name and version.
	checked := map[string]bool{}
	// A shared edge carries no contract, so the root's direct providers are
	// looked up among the nodes the walk resolved.
	// ponytail: keyed on name, version and ref, so two different bundles under one
	// relative ref in different directories collapse; key on the resolver's base if
	// that ever matters.
	contracts := map[string]*contract.Contract{}
	nodeID := func(n *graph.Node) string { return n.Name + "@" + n.Version + "@" + n.Ref }
	var walk func(n *graph.Node)
	walk = func(n *graph.Node) {
		for _, e := range n.Dependencies {
			switch {
			case e.External:
			case e.Error != "":
				path, msg := "dependencies", fmt.Sprintf("dependency %s: %s", cmp.Or(e.Ref, e.Name), e.Error)
				if n != res.Root {
					// The ref is relative to the declaring dependency, so name it.
					path = fmt.Sprintf("dependencies[%s@%s]", n.Name, n.Version)
					msg = fmt.Sprintf("dependency %s of %s@%s (%s): %s", cmp.Or(e.Ref, e.Name), n.Name, n.Version, n.Ref, e.Error)
				}
				errs = append(errs, contract.ValidationError{Path: path, Code: "CLOSURE_DEPENDENCY_UNRESOLVED", Message: msg})
			case e.Node == nil || e.Shared:
				// A shared edge points at a node checked where it was first resolved.
			default:
				err := fs.ErrNotExist
				var data []byte
				if e.Node.FS != nil {
					data, err = fs.ReadFile(e.Node.FS, DefaultContractPath)
				}
				contracts[nodeID(e.Node)] = e.Node.Contract
				sum := sha256.Sum256(data)
				if id := e.Node.Name + "@" + e.Node.Version + "@" + hex.EncodeToString(sum[:]); !checked[id] {
					checked[id] = true
					errs = append(errs, checkClosureNode(e.Node, data, err, policies)...)
				}
				walk(e.Node)
			}
		}
	}
	walk(res.Root)

	var warns []contract.ValidationWarning
	for i, e := range res.Root.Dependencies {
		if e.Node != nil && contracts[nodeID(e.Node)] != nil {
			path, provider := fmt.Sprintf("dependencies[%d]", i), contracts[nodeID(e.Node)]
			warns = append(warns, validation.DependencyServiceWarnings(path, provider, s.env().now())...)
			warns = append(warns, validation.DeprecatedInterfaceWarnings(path, provider, s.env().now())...)
		}
	}
	return errs, warns
}

// checkClosureNode checks one resolved dependency's contract data, read with
// readErr, against the root's policies, naming the dependency in every finding.
func checkClosureNode(n *graph.Node, data []byte, readErr error, policies []validation.ResolvedPolicy) []contract.ValidationError {
	path := fmt.Sprintf("dependencies[%s@%s]", n.Name, n.Version)
	if readErr != nil {
		return []contract.ValidationError{{
			Path:    path,
			Code:    "CLOSURE_DEPENDENCY_UNRESOLVED",
			Message: fmt.Sprintf("dependency %s: cannot read its contract: %v", n.Ref, readErr),
		}}
	}
	var errs []contract.ValidationError
	for _, v := range validation.EnforcePolicies(data, policies).Errors {
		errs = append(errs, contract.ValidationError{
			Path:    path,
			Code:    "CLOSURE_POLICY_VIOLATION",
			Message: fmt.Sprintf("dependency %s@%s (%s): %s", n.Name, n.Version, n.Ref, v.Message),
		})
	}
	return errs
}

// PolicyResolver returns the resolver layer 3 uses to follow a policies[].ref
// out of a contract loaded from root.
//
// It is built per root rather than once per service because a ref's meaning
// depends on who declared it: "./platform-policy" in a bundle under /a and the
// same text in a bundle under /b name two different directories, and neither
// names one when the contract came out of a registry. root fixes where the ROOT
// contract's own refs resolve from; every deeper hop carries its own base.
func (s *Service) PolicyResolver(root string) validation.BundleResolver {
	return &bundleResolverAdapter{svc: s, base: rootBase(root)}
}

// bundleResolverAdapter adapts *Service to [validation.OriginBundleResolver].
//
// Lock verification is root-level only: verifyLockIfPresent (called above) rebuilds
// and compares the root's full transitive dependency + reference closure against
// pacto.lock. Transitive references resolved here for policy validation are part of
// that already-verified closure, so this adapter deliberately does NOT re-verify a
// lock per resolved reference.
type bundleResolverAdapter struct {
	svc *Service
	// base is where the ROOT contract's own refs resolve from -- its directory,
	// or [graph.OCIBase] when the root itself came from a registry.
	base string
}

// Asserted, because the downgrade is silent: policy resolution accepts the
// narrower [validation.BundleResolver] and falls back to resolving every ref
// from the working directory, so a signature that drifts out of the wider port
// would take the fail-closed rule with it and still compile.
var _ validation.OriginBundleResolver = (*bundleResolverAdapter)(nil)

// RootBase implements [validation.OriginBundleResolver].
func (a *bundleResolverAdapter) RootBase() string { return a.base }

// ResolveBundle implements [validation.BundleResolver] by resolving ref as if
// the ROOT had declared it. Policy resolution never takes this path -- it
// prefers ResolveBundleFrom -- but the narrower port is part of the interface
// this adapter satisfies, so it keeps the one meaning it can express.
func (a *bundleResolverAdapter) ResolveBundle(ctx context.Context, ref string) (*contract.Bundle, error) {
	b, _, err := a.ResolveBundleFrom(ctx, a.base, ref)
	return b, err
}

// ResolveBundleFrom implements [validation.OriginBundleResolver]. It goes
// through depLocalDir rather than [Service.resolveBundle] for the whole reason
// this port is wider than the other one: resolveBundle reads a local ref from
// the process working directory, which both loses the declarer's directory and
// lets a contract fetched from a registry pick a local directory for Pacto to
// read a policy schema out of.
func (a *bundleResolverAdapter) ResolveBundleFrom(ctx context.Context, base, ref string) (*contract.Bundle, string, error) {
	parsed := graph.ParseDependencyRef(ref)
	if parsed.IsLocal() {
		dir, err := depLocalDir(parsed.Location, base)
		if err != nil {
			return nil, "", err
		}
		logging.LoggerFromContext(ctx).Debug("resolving local policy reference", "ref", ref, "base", base, "dir", dir)
		b, err := loadLocalBundle(dir)
		if err != nil {
			return nil, "", err
		}
		return b, dir, nil
	}
	b, err := a.svc.resolveOCIBundle(ctx, parsed.Location)
	if err != nil {
		return nil, "", err
	}
	return b, graph.OCIBase, nil
}

// ValidationReport runs Validate for the bundle at dir and returns the verdict in
// the shape the MCP pacto_check port consumes, so the tool and `pacto validate`
// share one validation path (lockfile verification included).
func (s *Service) ValidationReport(ctx context.Context, dir string) (validation.Report, error) {
	r, err := s.Validate(ctx, ValidateOptions{Path: dir})
	if err != nil {
		return validation.Report{}, err
	}
	return validation.Report{ValidationResult: validation.ValidationResult{Errors: r.Errors, Warnings: r.Warnings}, Stages: r.Stages, Next: r.Next}, nil
}
