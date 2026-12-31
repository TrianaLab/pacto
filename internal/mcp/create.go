package mcp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing/fstest"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/internal/pactify"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/graph"
	"github.com/trianalab/pacto/v5/pkg/ignore"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// fileOps is what the create, edit and check paths write files and encode YAML
// with: the os and yaml.v3 functions in production (osFileOps), failing fakes in
// tests, so no package state is swapped.
type fileOps struct {
	mkdirAll  func(string, os.FileMode) error
	writeFile func(string, []byte, os.FileMode) error
	rename    func(oldpath, newpath string) error
	dirFS     func(string) fs.FS
	mkdirTemp func(dir, pattern string) (string, error)
	remove    func(string) error
}

// osFileOps is the production fileOps.
func osFileOps() fileOps {
	return fileOps{mkdirAll: os.MkdirAll, writeFile: os.WriteFile, rename: os.Rename, dirFS: os.DirFS, mkdirTemp: os.MkdirTemp, remove: os.Remove}
}

// --- Input/Output types ---

// InterfaceInput describes an interface to add.
type InterfaceInput struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Visibility string `json:"visibility,omitempty"`
	// Port is the port the interface listens on; setting it needs
	// pactoVersion 2.5.
	Port int `json:"port,omitempty"`
}

// DependencyInput describes a dependency to add.
type DependencyInput struct {
	Name string `json:"name"`
	// Ref is the provider's contract. Leave it out for a service of your own
	// to depend on it by name (pactoVersion 2.5): Pacto resolves it in the
	// contract's domain.
	Ref string `json:"ref,omitempty"`
	// Required is true when left out, the schema's default (flow audit C18).
	Required      *bool  `json:"required,omitempty"`
	Compatibility string `json:"compatibility,omitempty"`
	// External marks a dependency this Pacto system does not deliver. With
	// no ref it needs Version, the free-text version it runs against.
	External bool   `json:"external,omitempty"`
	Version  string `json:"version,omitempty"`
	// Identity names the external system an external dependency with no
	// ref joins in the fleet, when its name is not an alias the external
	// catalog knows. It needs pactoVersion 2.5.
	Identity string `json:"identity,omitempty"`
}

// ConfigurationRefInput describes a configuration reference to add: a
// published contract whose configuration this service takes. Name defaults to
// the last segment of the ref's repository. Configuration selects which of the
// provider's configurations it takes and Values are the service's values for
// it; either raises pactoVersion to 2.4.
type ConfigurationRefInput struct {
	Name          string         `json:"name,omitempty"`
	Ref           string         `json:"ref"`
	Required      bool           `json:"required,omitempty"`
	Configuration string         `json:"configuration,omitempty"`
	Values        map[string]any `json:"values,omitempty"`
	// Env names the environment variable the app reads each connection key
	// of the offering as (pactoVersion 2.6).
	Env map[string]string `json:"env,omitempty"`
}

// EnvironmentInput describes an environment to add. File defaults to
// environments/<name>.yaml. Lifetime, Expires and Owner are the declared
// fields of pactoVersion 2.4; Offering, the offering that produces the
// environment's cluster, needs pactoVersion 2.6.
type EnvironmentInput struct {
	Name string `json:"name"`
	File string `json:"file,omitempty"`
	// NoFile declares the environment with no values file; needs
	// pactoVersion 2.6.
	NoFile   bool                          `json:"noFile,omitempty"`
	Lifetime string                        `json:"lifetime,omitempty"`
	Expires  string                        `json:"expires,omitempty"`
	Owner    *contract.Owner               `json:"owner,omitempty"`
	Offering *contract.EnvironmentOffering `json:"offering,omitempty"`
}

// EnvironmentExpiresInput is the new expiry of one declared temporary
// environment, an RFC 3339 time.
type EnvironmentExpiresInput struct {
	Name    string `json:"name"`
	Expires string `json:"expires"`
}

// EnvironmentValuesInput is values to merge into one environment's file for
// one configuration. A null value removes its key.
type EnvironmentValuesInput struct {
	Environment   string         `json:"environment"`
	Configuration string         `json:"configuration"`
	Values        map[string]any `json:"values"`
}

// LifecycleInput sets service.lifecycle, or removes it when Clear is set.
type LifecycleInput struct {
	Deprecated string `json:"deprecated,omitempty"`
	Sunset     string `json:"sunset,omitempty"`
	Successor  string `json:"successor,omitempty"`
	Clear      bool   `json:"clear,omitempty"`
}

// TemplateInput sets service.template, which marks the contract as a golden
// path, or removes it when Clear is set.
type TemplateInput struct {
	Plugins []contract.TemplatePlugin `json:"plugins,omitempty"`
	Clear   bool                      `json:"clear,omitempty"`
}

// PolicyRefInput describes a policy reference to add. Name defaults to the
// last segment of the ref's repository.
type PolicyRefInput struct {
	Name string `json:"name,omitempty"`
	Ref  string `json:"ref"`
}

// ConfigProperty describes a configuration property.
type ConfigProperty struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required,omitempty"`
}

// EditInput holds the parameters for editing an existing contract. Its JSON
// keys are pacto_edit's argument names, each its typed value: an edit of a
// published revision (block.ServiceEditPaths) decodes into it.
type EditInput struct {
	Path string `json:"-"`

	Name    *string `json:"-"`
	Version *string `json:"version"`
	Owner   *string `json:"owner"`
	// Domain sets service.domain and needs pactoVersion 2.4. A field that
	// needs a newer version raises an older one only when that keeps the
	// contract's meaning, and otherwise fails the edit (see raiseForEdit).
	Domain *string `json:"domain"`
	// Offering and Summary set service.offering and service.summary and
	// need pactoVersion 2.4.
	Offering *string `json:"offering"`
	Summary  *string `json:"summary"`

	AddInterfaces           []InterfaceInput        `json:"add_interfaces"`
	RemoveInterfaces        []string                `json:"remove_interfaces"`
	AddDependencies         []DependencyInput       `json:"add_dependencies"`
	RemoveDeps              []string                `json:"remove_dependencies"`
	AddConfigurationRefs    []ConfigurationRefInput `json:"add_configuration_refs"`
	RemoveConfigurationRefs []string                `json:"remove_configuration_refs"`
	AddPolicyRefs           []PolicyRefInput        `json:"add_policy_refs"`
	RemovePolicyRefs        []string                `json:"remove_policy_refs"`
	AddEnvironments         []EnvironmentInput      `json:"add_environments"`
	// RemoveEnvironments removes each named environment, and its file when
	// no remaining environment names it.
	RemoveEnvironments   []string                 `json:"remove_environments"`
	SetEnvironmentValues []EnvironmentValuesInput `json:"set_environment_values"`
	// SetEnvironmentExpires moves the expiry of each declared temporary
	// environment: later renews it, now expires it.
	SetEnvironmentExpires []EnvironmentExpiresInput `json:"set_environment_expires"`
	// Lifecycle sets or clears service.lifecycle; setting it needs
	// pactoVersion 2.4.
	Lifecycle *LifecycleInput `json:"lifecycle"`
	// Template sets or clears service.template; setting it needs
	// pactoVersion 2.4. service.origin has no setter: only creation writes it.
	// service.external (2.5) has none either: only the inferred-contract
	// publisher and a claim write it.
	Template *TemplateInput `json:"template"`

	Workload                  *string `json:"workload"`
	StoresData                *bool   `json:"stores_data"`
	DataSurvivesRestart       *bool   `json:"data_survives_restart"`
	DataSharedAcrossInstances *bool   `json:"data_shared_across_instances"`
	DataLossImpact            *string `json:"data_loss_impact"`

	AddConfigProperties    []ConfigProperty `json:"add_config_properties"`
	RemoveConfigProperties []string         `json:"remove_config_properties"`
	SetMetadata            map[string]any   `json:"set_metadata"`
	RemoveMetadata         []string         `json:"remove_metadata"`
	// SetPublish sets fields of the publish section (bundle, deploy,
	// artifacts, sign); a null field removes it (cold test 9, B7: nothing
	// set publish.deploy, which pacto init --delivery needs).
	SetPublish map[string]any `json:"set_publish"`

	// SetBindings replaces bindings.yaml (contract.BindingsFile), where the
	// running service's pieces are on a Kubernetes platform; empty removes
	// it.
	SetBindings *contract.Bindings `json:"set_bindings"`

	DryRun bool `json:"-"`
}

// EditResult holds the result of an edit operation.
type EditResult struct {
	Path    string          `json:"path"`
	Summary ContractSummary `json:"summary"`
	Changes []string        `json:"changes"`
	// Written says the edit wrote its files: never on a dry run, and never
	// when Changes is empty, so an edit that changes nothing leaves every
	// file as it was.
	Written bool `json:"written"`
	// Warnings are what the edit wrote that is valid but likely wrong.
	Warnings []string `json:"warnings,omitempty"`
	// Impact is who the edit affects, read from the fleet snapshot; absent
	// when this session has none or the analysis failed (see Chain).
	Impact *EditImpact `json:"impact,omitempty"`
	// Chain is the steps that carry the edit to running, in order.
	Chain []ChainStep `json:"chain,omitempty"`
	// Executor is who acts on the published revision.
	Executor string `json:"executor,omitempty"`
}

// CheckResult holds the result of a check operation.
type CheckResult struct {
	Valid       bool             `json:"valid"`
	Summary     ContractSummary  `json:"summary"`
	Errors      []ValidationItem `json:"errors,omitempty"`
	Warnings    []ValidationItem `json:"warnings,omitempty"`
	Suggestions []Suggestion     `json:"suggestions,omitempty"`
	// Stages and Next are what `pacto validate` reports: each stage's status
	// and the one command to run now.
	Stages []validation.Stage `json:"stages,omitempty"`
	Next   string             `json:"next,omitempty"`
	// ComparedEnvironments are the environments EnvironmentDifferences
	// compares; absent when fewer than two were compared, so an absent
	// environmentDifferences beside it means they agree.
	ComparedEnvironments []string `json:"comparedEnvironments,omitempty"`
	// EnvironmentDifferences are the configuration values the environments
	// asked for, or every declared one, disagree on; the same rows as
	// `pacto explain`.
	EnvironmentDifferences []validation.EnvironmentDifference `json:"environmentDifferences,omitempty"`
	// EnvironmentDifferencesError says why the environments could not be
	// compared when none were named.
	EnvironmentDifferencesError string `json:"environmentDifferencesError,omitempty"`
	// Inferred lists what the contract implies rather than declares (an
	// absent pactoVersion, a service.name read from the folder), with sources.
	Inferred []contract.Inferred `json:"inferred,omitempty"`
	// ContractCompleteness is how completely the contract describes its
	// service, section by section, with the YAML that declares each gap the
	// inferred record knows.
	ContractCompleteness *contract.ContractCompleteness `json:"contractCompleteness,omitempty"`
}

// ContractSummary provides a high-level overview of a contract.
type ContractSummary struct {
	Name         string            `json:"name"`
	Version      string            `json:"version"`
	Owner        string            `json:"owner,omitempty"`
	Domain       string            `json:"domain,omitempty"`
	Offering     string            `json:"offering,omitempty"`
	Summary      string            `json:"summary,omitempty"`
	Interfaces   []string          `json:"interfaces,omitempty"`
	Dependencies []string          `json:"dependencies,omitempty"`
	Environments []string          `json:"environments,omitempty"`
	Workload     string            `json:"workload,omitempty"`
	StateType    string            `json:"stateType,omitempty"`
	Sections     map[string]string `json:"sections"`
	// Template says the contract is a golden path; Origin is the golden path
	// it was created from, as it declares.
	Template bool             `json:"template,omitempty"`
	Origin   *contract.Origin `json:"origin,omitempty"`
}

// ValidationItem represents a single validation error or warning.
type ValidationItem struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Line    int    `json:"line,omitempty"`
	Column  int    `json:"column,omitempty"`
	// File is the bundle file Line and Column point into when it is not
	// pacto.yaml, such as an environment's file.
	File string `json:"file,omitempty"`
}

// Suggestion represents an improvement suggestion with an optional tool call.
type Suggestion struct {
	Message  string    `json:"message"`
	ToolCall *ToolCall `json:"toolCall,omitempty"`
}

// ToolCall represents a suggested MCP tool invocation.
type ToolCall struct {
	Tool   string         `json:"tool"`
	Params map[string]any `json:"params"`
}

// --- Description inference ---

type stateIntent struct {
	storesData                bool
	dataSurvivesRestart       bool
	dataSharedAcrossInstances bool
	dataLossImpact            string
}

func deriveStateMap(intent stateIntent) map[string]any {
	stateType := contract.StateStateless
	scope := contract.ScopeLocal
	durability := contract.DurabilityEphemeral
	dataCrit := contract.DataCriticalityLow

	if intent.storesData {
		stateType = contract.StateStateful
		if intent.dataSurvivesRestart {
			durability = contract.DurabilityPersistent
		}
		if intent.dataSharedAcrossInstances {
			scope = contract.ScopeShared
		}
		dataCrit = contract.DataCriticalityMedium
	}

	if intent.dataLossImpact != "" {
		dataCrit = intent.dataLossImpact
	}

	return map[string]any{
		"type": stateType,
		"persistence": map[string]any{
			"scope":      scope,
			"durability": durability,
		},
		"dataCriticality": dataCrit,
	}
}

// --- Create ---

func interfaceRefPath(iface InterfaceInput) string {
	return fmt.Sprintf("interfaces/%s.yaml", iface.Name)
}

// dependencyName returns the dependency's explicit name, or derives one from
// the ref (last path segment, without the oci:// scheme, tag, or digest) when
// omitted — so an agent that supplies only a ref still produces a contract that
// passes structural validation (which requires dependencies[].name).
func dependencyName(dep DependencyInput) string {
	if dep.Name != "" {
		return dep.Name
	}
	repo := contract.OCIRepository(dep.Ref)
	return repo[strings.LastIndex(repo, "/")+1:]
}

// dependencyEntry is one dependencies[] entry. An external dependency with no
// ref carries its version instead of a ref and a range. A dependency given no
// ref is by name (pactoVersion 2.5): it is written without one. A dependency
// given no range is written with compatibility unknown, never a guessed range.
// An identity is written as given, so validation, not this tool, judges it.
func dependencyEntry(dep DependencyInput) map[string]any {
	if dep.Ref == "" && dep.External {
		entry := map[string]any{"name": dep.Name, "external": true, "version": dep.Version, "required": dep.required()}
		if dep.Identity != "" {
			entry["identity"] = dep.Identity
		}
		return entry
	}
	compat := dep.Compatibility
	if compat == "" {
		compat = contract.CompatibilityUnknown
	}
	entry := map[string]any{
		"name":          dependencyName(dep),
		"compatibility": compat,
		"required":      dep.required(), // mandatory in the 2.0 schema; emit true AND false
	}
	if dep.Ref != "" { // an empty ref breaks the schema's minLength: 1
		entry["ref"] = dep.Ref
	}
	if dep.External {
		entry["external"] = true
	}
	if dep.Identity != "" {
		entry["identity"] = dep.Identity // validation refuses it beside a ref
	}
	return entry
}

// required is whether dep is required: true unless given false, the
// schema's default.
func (dep DependencyInput) required() bool { return dep.Required == nil || *dep.Required }

// undeclaredRanges returns, in input order, the names of the dependencies
// dependencyEntry writes with compatibility unknown: those given no range or
// given unknown. Each needs pactoVersion 2.5.
func undeclaredRanges(inputs []DependencyInput) []string {
	var names []string
	for _, dep := range inputs {
		if dep.Ref == "" && dep.External {
			continue
		}
		if dep.Compatibility == "" || dep.Compatibility == contract.CompatibilityUnknown {
			names = append(names, dependencyName(dep))
		}
	}
	return names
}

// undeclaredRange is what pacto_edit says about a dependency
// written with compatibility unknown.
func undeclaredRange(name string) string {
	return "compatibility of " + name + " is unknown: no range was given, so impact cannot tell whether a " + name +
		" change breaks this service: its verdict is unknown, and a BREAKING change to " + name +
		" stays unverified; set the versions this service accepts"
}

// hasExternal reports whether deps declares an external dependency, which
// needs pactoVersion 2.1.
func hasExternal(deps []DependencyInput) bool {
	return slices.ContainsFunc(deps, func(d DependencyInput) bool { return d.External })
}

// hasIdentity reports whether deps names an external identity, which needs
// pactoVersion 2.5.
func hasIdentity(deps []DependencyInput) bool {
	return slices.ContainsFunc(deps, func(d DependencyInput) bool { return d.Identity != "" })
}

// setsPublish reports whether input sets a publish field, which
// pactoVersion 2.1 added.
func setsPublish(input EditInput) bool {
	return slices.ContainsFunc(slices.Collect(maps.Values(input.SetPublish)), func(v any) bool { return v != nil })
}

// unbuiltArtifact reports whether input sets a publish artifact with no
// build, which pactoVersion 2.5 allows (publish detects it).
func unbuiltArtifact(input EditInput) bool {
	arts, _ := input.SetPublish["artifacts"].([]any)
	return slices.ContainsFunc(arts, func(a any) bool {
		m, _ := a.(map[string]any)
		return m["build"] == nil
	})
}

// editMinVersion is the oldest pactoVersion that has every field input sets,
// or "" when any version has them. Removing a field needs no newer version.
func editMinVersion(input EditInput) string {
	switch {
	case needs26(input):
		return "2.6"
	case len(undeclaredRanges(input.AddDependencies)) > 0, hasIdentity(input.AddDependencies),
		slices.ContainsFunc(input.AddInterfaces, func(i InterfaceInput) bool { return i.Port > 0 }), unbuiltArtifact(input):
		return "2.5"
	case needs24(input):
		return "2.4"
	case len(input.AddEnvironments) > 0:
		return "2.3"
	case hasExternal(input.AddDependencies), setsPublish(input):
		return "2.1"
	}
	return ""
}

// needs26 reports whether input adds an environment with no values file or
// with an offering, or a configuration reference with env, which
// pactoVersion 2.6 allows.
func needs26(input EditInput) bool {
	return slices.ContainsFunc(input.AddEnvironments, func(in EnvironmentInput) bool { return in.NoFile || in.Offering != nil }) ||
		slices.ContainsFunc(input.AddConfigurationRefs, func(in ConfigurationRefInput) bool { return len(in.Env) > 0 })
}

// needs24 reports whether input sets a field pactoVersion 2.4 added.
func needs24(input EditInput) bool {
	return input.Domain != nil || input.Offering != nil || input.Summary != nil ||
		(input.Lifecycle != nil && !input.Lifecycle.Clear) || (input.Template != nil && !input.Template.Clear) ||
		slices.ContainsFunc(input.AddConfigurationRefs, func(in ConfigurationRefInput) bool { return in.Configuration != "" || len(in.Values) > 0 }) ||
		slices.ContainsFunc(input.AddEnvironments, func(in EnvironmentInput) bool { return in.Lifetime != "" || in.Expires != "" || in.Owner != nil })
}

// raiseForEdit raises raw's pactoVersion to the version input needs through
// contract.Upgrade, judged by editCheck, and returns the raised bytes with
// the change line, "" when nothing was raised. A raise that would change
// what the contract means, or that the check cannot judge, fails the edit.
func (o fileOps) raiseForEdit(ctx context.Context, validate Validator, dir string, raw []byte, input EditInput) ([]byte, string, error) {
	minVersion := editMinVersion(input)
	if minVersion == "" {
		return raw, "", nil
	}
	up, err := contract.Upgrade(raw, minVersion, o.editCheck(ctx, validate, dir))
	switch {
	case err != nil:
		return nil, "", refusal.New(refusal.ContractInvalid, "pactoVersion", fmt.Sprintf("this edit needs pactoVersion %q, and the contract as it is cannot be raised: %v; run pacto_check on it", minVersion, err))
	case up.Kept != nil:
		return nil, "", refusal.New(refusal.ContractInvalid, up.Kept.Path, fmt.Sprintf("edited contract fails validation: raising pactoVersion to %q for this edit would add %s at %s: %s", minVersion, up.Kept.Code, up.Kept.Path, up.Kept.Message))
	}
	return up.Raw, up.Change(), nil
}

// editCheck is the contract.UpgradeCheck of an edit: the validation an edited
// contract must pass (see editedReport, with resolution), run on raw as the
// pacto.yaml of the bundle in dir.
// ponytail: through ValidationReport a behind original also gets
// CONTRACT_BEHIND, whose own Upgrade costs two more validation runs; the
// multiset ignores it (the raised run is current). Pass a skip flag to the
// validator if edit latency matters.
func (o fileOps) editCheck(ctx context.Context, validate Validator, dir string) contract.UpgradeCheck {
	return func(raw []byte) ([]contract.ValidationError, []contract.ValidationWarning, error) {
		c, err := contract.Parse(bytes.NewReader(raw))
		if err != nil {
			e := contract.ValidationError{Code: "PARSE_ERROR", Message: err.Error()}
			return []contract.ValidationError{e}, nil, validation.Unverified(e)
		}
		report, err := o.editedReport(ctx, validate, dir, o.buildBundleFSForValidation(dir, raw, c, nil), raw, c, true)
		if err != nil {
			return nil, nil, err
		}
		return validation.UpgradeFindings(report.Stages)
	}
}

// --- Edit ---

// validateEdited validates an edited contract over its bundle: the existing
// files, the new YAML, the files the edit writes and stubs for new refs. When
// resolve is set (see needsResolve) the edited bundle must also pass validate,
// the check pacto_check runs, so the values are checked against the resolved
// provider schema. A nil validate resolves configuration refs with no
// resolver, so a ref the contract depends on fails closed with
// CONFIG_REF_UNRESOLVED.
func (o fileOps) validateEdited(ctx context.Context, validate Validator, dir string, bundleFS fstest.MapFS, yamlBytes []byte, c *contract.Contract, resolve bool) error {
	report, err := o.editedReport(ctx, validate, dir, bundleFS, yamlBytes, c, resolve)
	if err != nil {
		return err
	}
	if !report.IsValid() {
		e := report.Errors[0]
		if code, ok := refusal.Parse(e.Code); ok {
			// A finding validate answers as a refusal (a route through a
			// gateway the registry does not hold) keeps its code and its
			// next step, as the plan answers it (cold test r13 B2).
			msg, next, _ := strings.Cut(e.Message, ". Next: ")
			return refusal.New(code, e.Path, msg).WithCLI(next)
		}
		return refusal.New(refusal.ContractInvalid, e.Path, fmt.Sprintf("edited contract fails validation: %s: %s", e.Code, e.Message))
	}
	return nil
}

// duplicateNameRE reads the name a DUPLICATE_*_NAME finding names.
var duplicateNameRE = regexp.MustCompile(`(DUPLICATE_[A-Z]+_NAME): [a-z]+ name "([^"]+)" is already declared`)

// duplicateAdded is err, a refused edit, at the entry the edit adds when
// the refusal is a name the contract already declares (unified audit
// R5-35, AX-04): ArgumentInvalid at that entry's name, whose next step is
// the one call that changes the entry already there, removing and adding
// it under the same name (removals apply first), never a renamed
// duplicate.
func duplicateAdded(err error, input EditInput) error {
	r, ok := refusal.As(err)
	m := duplicateNameRE.FindStringSubmatch(err.Error())
	if !ok || r.Code != refusal.ContractInvalid || m == nil {
		return err
	}
	entries := map[string][]any{}
	names := map[string][]string{}
	collect := func(key string, name string, entry any) {
		names[key] = append(names[key], name)
		entries[key] = append(entries[key], entry)
	}
	for _, x := range input.AddConfigurationRefs {
		collect("configuration_refs", x.Name, x)
	}
	for _, x := range input.AddPolicyRefs {
		collect("policy_refs", x.Name, x)
	}
	for _, x := range input.AddDependencies {
		collect("dependencies", x.Name, x)
	}
	for _, x := range input.AddInterfaces {
		collect("interfaces", x.Name, x)
	}
	key := map[string]string{"DUPLICATE_CONFIGURATION_NAME": "configuration_refs", "DUPLICATE_POLICY_NAME": "policy_refs",
		"DUPLICATE_DEPENDENCY_NAME": "dependencies", "DUPLICATE_INTERFACE_NAME": "interfaces"}[m[1]]
	i := slices.Index(names[key], m[2])
	if i < 0 {
		return err
	}
	remove, _ := json.Marshal([]string{m[2]})      //nolint:errchkjson // a list of strings always encodes
	add, _ := json.Marshal([]any{entries[key][i]}) //nolint:errchkjson // input entries decoded from JSON always re-encode
	args := map[string]string{"remove_" + key: string(remove), "add_" + key: string(add)}
	if input.Path != "" && input.Path != "." {
		args["path"] = input.Path
	}
	return refusal.New(refusal.ArgumentInvalid, fmt.Sprintf("add_%s[%d].name", key, i), "the contract already declares "+m[2]+
		": to change it, remove and add it in one call, as the next step does").WithMCP(refusal.MCPCall("pacto_edit", args))
}

// editedReport is the validation validateEdited judges: the local layers,
// then, when they pass and resolve is set, validate over the staged bundle
// (or strict resolution with no resolver when validate is nil). Every stage
// it ran is in Stages; a stage that never ran is absent, and the local
// failure that stopped it is an error.
func (o fileOps) editedReport(ctx context.Context, validate Validator, dir string, bundleFS fstest.MapFS, yamlBytes []byte, c *contract.Contract, resolve bool) (validation.Report, error) {
	local := validation.Validate(c, yamlBytes, bundleFS)
	stages := []validation.Stage{validation.RanStage("local", local)}
	switch {
	case !local.IsValid() || !resolve:
	case validate == nil:
		_, r := validation.ResolveConfigRefs(ctx, c, bundleFS, validation.ConfigRefOptions{Strict: true})
		stages = append(stages, validation.RanStage("configuration-refs", r))
	default:
		report, err := o.validateStaged(ctx, validate, dir, bundleFS)
		if err != nil {
			return validation.Report{}, err
		}
		if report.Stages == nil { // a Validator that reports no stages is one stage
			report.Stages = []validation.Stage{validation.RanStage("validate", report.ValidationResult)}
		}
		return report, nil
	}
	return validation.Report{ValidationResult: validation.Merged(stages), Stages: stages}, nil
}

// validateStaged runs validate on bundleFS staged beside dir (see stage) and
// removes the stage.
func (o fileOps) validateStaged(ctx context.Context, validate Validator, dir string, bundleFS fstest.MapFS) (validation.Report, error) {
	stage, err := o.stage(dir, bundleFS)
	if err != nil {
		return validation.Report{}, err
	}
	defer os.RemoveAll(stage) //nolint:errcheck // best-effort cleanup of a temporary directory
	return validate(ctx, stage)
}

// stage writes bundleFS to a temporary directory beside dir, so a relative
// ref resolves from it as it does from dir. The caller removes it.
func (o fileOps) stage(dir string, bundleFS fstest.MapFS) (string, error) {
	abs, _ := filepath.Abs(dir) //nolint:errcheck // fails only when the working directory is gone, and then the stage fails below
	stage, err := o.mkdirTemp(filepath.Dir(abs), ".pacto-edit-*")
	if err != nil {
		return "", fmt.Errorf("failed to stage the edited bundle: %w", err)
	}
	for _, rel := range slices.Sorted(maps.Keys(bundleFS)) {
		p := filepath.Join(stage, filepath.FromSlash(rel))
		if bundleFS[rel].Mode.IsDir() {
			err = o.mkdirAll(p, 0o755)
		} else if err = o.mkdirAll(filepath.Dir(p), 0o755); err == nil {
			err = o.writeFile(p, bundleFS[rel].Data, 0o644)
		}
		if err != nil {
			os.RemoveAll(stage) //nolint:errcheck // best-effort cleanup of a temporary directory
			return "", fmt.Errorf("failed to stage the edited bundle: %w", err)
		}
	}
	return stage, nil
}

// needsResolve reports whether input adds or changes something configuration
// resolution depends on: a configuration ref, an environment (its file may
// already hold values), environment values, or a dependency of c, the edited
// contract, while it references a configuration (the dependency's range is
// checked against the resolved provider). A raised pactoVersion counts too
// while c references a configuration: a newer version can check refs more
// strictly. Only a resolved schema can check those, so removals and other
// edits keep the local check.
func needsResolve(input EditInput, c *contract.Contract, raised bool) bool {
	hasRef := slices.ContainsFunc(c.Configurations, func(cfg contract.Configuration) bool { return cfg.Ref != "" })
	return len(input.AddConfigurationRefs) > 0 || len(input.AddEnvironments) > 0 || len(input.SetEnvironmentValues) > 0 ||
		(hasRef && (len(input.AddDependencies) > 0 || raised))
}

// Edit modifies an existing pacto contract. validate is the check pacto_check
// runs (see validateEdited); nothing is written unless the edited bundle passes.
// opts adds the impact and the chain of steps that carry the edit to running
// (see EditOptions); the zero value adds a chain that serves no tool.
func Edit(ctx context.Context, validate Validator, opts EditOptions, input EditInput) (*EditResult, error) {
	return osFileOps().edit(ctx, validate, opts, input)
}

func (o fileOps) edit(ctx context.Context, validate Validator, opts EditOptions, input EditInput) (*EditResult, error) {
	dir := input.Path
	if dir == "" {
		dir = "."
	}
	pactoPath, raw, raise, err := o.readForEdit(ctx, validate, dir, input)
	if err != nil {
		return nil, err
	}
	before, m, err := decodeTwice(pactoPath, raw)
	if err != nil {
		return nil, err
	}

	files, changes, err := editFiles(dir, m, input)
	if err != nil {
		return nil, err
	}
	if raise != "" {
		changes = append([]string{raise}, changes...)
	}

	// Only what the edit changed is rewritten, so every comment and the
	// layout of the rest stay (B13).
	yamlBytes, err := producer.Patch(raw, before, m, topLevelKeyOrder)
	if err != nil {
		return nil, fmt.Errorf("failed to write the edited contract: %w", err)
	}

	// Validate through Parse first
	c, err := contract.Parse(bytes.NewReader(yamlBytes))
	if err != nil {
		return nil, refusal.New(refusal.ContractInvalid, "pacto.yaml", fmt.Sprintf("edited contract is invalid: %v", err))
	}
	if len(changes) == 0 {
		// An edit that changes nothing writes nothing (B13).
		return &EditResult{Path: pactoPath, Summary: summarizeContract(c), Changes: []string{}}, nil
	}

	bundleFS := o.buildBundleFSForValidation(dir, yamlBytes, c, files)
	if err := o.validateEdited(ctx, validate, dir, bundleFS, yamlBytes, c, needsResolve(input, c, raise != "")); err != nil {
		return nil, duplicateAdded(err, input)
	}

	result := &EditResult{Path: pactoPath, Summary: summarizeContract(c), Changes: changes}
	result.Impact, result.Chain, result.Executor = o.explain(ctx, opts, dir, bundleFS, c, input)
	if input.Owner != nil {
		result.Warnings = ownerWarnings(*input.Owner)
	}
	result.Warnings = append(result.Warnings, offeringWarnings(bundleFS, c, input.Offering)...)
	if input.DryRun {
		return result, nil
	}

	files["pacto.yaml"] = yamlBytes
	if err := o.writeFiles(dir, files); err != nil {
		return nil, err
	}
	result.Written = true

	// Scaffold any new interface contract files
	if err := o.scaffoldNewInterfaceFiles(dir, input.AddInterfaces); err != nil {
		return nil, err
	}
	return result, nil
}

// readForEdit reads the contract in dir that input edits, raised first when
// the edit needs a newer contract version (raiseForEdit).
func (o fileOps) readForEdit(ctx context.Context, validate Validator, dir string, input EditInput) (pactoPath string, raw []byte, raise string, err error) {
	if err := missingLocalRef(dir, input); err != nil {
		return "", nil, "", err
	}

	pactoPath = filepath.Join(dir, "pacto.yaml")
	rawYAML, err := os.ReadFile(pactoPath)
	if err != nil {
		return "", nil, "", fmt.Errorf("failed to read %s: %w", pactoPath, err)
	}

	rawYAML, raise, err = o.raiseForEdit(ctx, validate, dir, rawYAML, input)
	if err != nil {
		return "", nil, "", err
	}
	return pactoPath, rawYAML, raise, nil
}

// decodeTwice is raw, the contract at pactoPath, decoded twice: before
// stays as read and m is the copy an edit changes, so producer.Patch
// rewrites only what differs.
func decodeTwice(pactoPath string, raw []byte) (before, m map[string]any, err error) {
	for _, into := range []*map[string]any{&before, &m} {
		// contract.DecodeYAML, not yaml.Unmarshal: an unquoted date scalar
		// (readiness.expires, readiness.history[].date — what `pacto init` scaffolds)
		// would otherwise decode to time.Time and be written back as RFC3339, which
		// readiness validation then rejects.
		if err := contract.DecodeYAML(raw, into); err != nil {
			return nil, nil, fmt.Errorf("failed to parse %s: %w", pactoPath, err)
		}
		if *into == nil {
			*into = map[string]any{} // an empty contract
		}
	}
	return before, m, nil
}

// editFiles applies input's edits to m and returns the bundle files the edit
// writes beside pacto.yaml (a merged config schema and every new or edited
// environment file) with the changes made.
func editFiles(dir string, m map[string]any, input EditInput) (map[string][]byte, []string, error) {
	before := configNames(m)
	envsBefore := declaredEnvironments(m)
	changes, err := applyEdits(m, input)
	if err != nil {
		return nil, nil, err
	}
	files := map[string][]byte{}
	if len(input.AddConfigProperties)+len(input.RemoveConfigProperties) > 0 {
		rel, data, err := mergeConfigSchema(dir, m, input.AddConfigProperties, input.RemoveConfigProperties)
		if err != nil {
			return nil, nil, err
		}
		files[rel] = data
		for _, name := range input.RemoveConfigProperties {
			changes = append(changes, fmt.Sprintf("removed configuration property %q", name))
		}
	}
	if input.SetBindings != nil {
		changes = append(changes, setBindings(files, *input.SetBindings))
	}
	gone := slices.DeleteFunc(before, func(name string) bool { return slices.Contains(configNames(m), name) })
	envChanges, err := environmentFiles(dir, m, input, gone, files)
	if err != nil {
		return nil, nil, err
	}
	return files, append(append(changes, envChanges...), orphanEnvironmentFiles(envsBefore, declaredEnvironments(m), files)...), nil
}

// setBindings writes b as bindings.yaml into files, or marks the file for
// removal when b is empty, and says which.
func setBindings(files map[string][]byte, b contract.Bindings) string {
	if b.Service == "" && b.Workload == nil && len(b.Interfaces) == 0 && len(b.Configurations) == 0 {
		files[contract.BindingsFile] = nil
		return "removed " + contract.BindingsFile
	}
	files[contract.BindingsFile], _ = yaml.Marshal(b) // plain structs always marshal
	return "set " + contract.BindingsFile
}

// orphanEnvironmentFiles marks for removal (a nil entry in files) each file
// an environment in before named that no environment in after names, and
// says which files of removed environments stay because another names them.
func orphanEnvironmentFiles(before, after []contract.Environment, files map[string][]byte) []string {
	var changes []string
	for _, env := range before {
		if env.File == "" || slices.ContainsFunc(after, func(e contract.Environment) bool { return e.Name == env.Name }) {
			continue // a file-less environment leaves no file behind
		}
		// Only a clean path inside the bundle is deleted, keyed as the
		// validation FS and the write both see it, and never pacto.yaml.
		if !fs.ValidPath(env.File) || env.File == "pacto.yaml" {
			changes = append(changes, fmt.Sprintf("kept %s: it is not a clean path to an environment file inside the bundle", env.File))
			continue
		}
		if i := slices.IndexFunc(after, func(e contract.Environment) bool { return path.Clean(e.File) == env.File }); i >= 0 {
			changes = append(changes, fmt.Sprintf("kept %s: environment %q still names it", env.File, after[i].Name))
			continue
		}
		files[env.File] = nil
		changes = append(changes, "removed "+env.File)
	}
	return changes
}

func applyEdits(m map[string]any, input EditInput) ([]string, error) {
	var changes []string

	changes = append(changes, applyServiceEdits(m, input)...)

	// Interfaces
	if len(input.RemoveInterfaces) > 0 {
		changes = append(changes, removeInterfaces(m, input.RemoveInterfaces)...)
	}
	if len(input.AddInterfaces) > 0 {
		changes = append(changes, addInterfaces(m, input.AddInterfaces)...)
	}

	// Dependencies
	if len(input.RemoveDeps) > 0 {
		changes = append(changes, removeDependencies(m, input.RemoveDeps)...)
	}
	if len(input.AddDependencies) > 0 {
		changes = append(changes, addDependencies(m, input.AddDependencies)...)
	}
	refChanges, err := applyReferenceEdits(m, input)
	if err != nil {
		return nil, err
	}
	changes = append(changes, refChanges...)

	// Workload and state
	if input.Workload != nil {
		m["workload"] = *input.Workload
		changes = append(changes, fmt.Sprintf("set workload to %q", *input.Workload))
	}
	if hasStateEdits(input) {
		changes = append(changes, applyStateEdits(m, input)...)
	}

	// Config properties
	if len(input.AddConfigProperties) > 0 {
		ensureConfigSection(m)
		changes = append(changes, "added configuration properties")
	}

	// Metadata
	if len(input.SetMetadata) > 0 || len(input.RemoveMetadata) > 0 {
		changes = append(changes, applyMetadataEdits(m, input.SetMetadata, input.RemoveMetadata)...)
	}
	if len(input.SetPublish) > 0 {
		changes = append(changes, applyPublishEdits(m, input.SetPublish)...)
	}

	return changes, nil
}

// applyReferenceEdits applies the configuration-reference, policy-reference
// and environment edits.
func applyReferenceEdits(m map[string]any, input EditInput) ([]string, error) {
	changes, err := removeConfigurationRefs(m, input.RemoveConfigurationRefs)
	if err != nil {
		return nil, err
	}
	changes = append(changes, addConfigurationRefs(m, input.AddConfigurationRefs)...)
	changes = append(changes, removePolicyRefs(m, input.RemovePolicyRefs)...)
	changes = append(changes, addPolicyRefs(m, input.AddPolicyRefs)...)
	removed, err := removeEnvironments(m, input.RemoveEnvironments)
	if err != nil {
		return nil, err
	}
	envChanges, err := addEnvironments(m, input.AddEnvironments)
	if err != nil {
		return nil, err
	}
	moved, err := setEnvironmentExpires(m, input.SetEnvironmentExpires)
	return append(append(append(changes, removed...), envChanges...), moved...), err
}

// setEnvironmentExpires moves the expiry of each named environment; each
// must be declared temporary and each expiry an RFC 3339 time.
func setEnvironmentExpires(m map[string]any, inputs []EnvironmentExpiresInput) ([]string, error) {
	var changes []string
	for _, in := range inputs {
		bad := func(why string) error {
			return refusal.New(refusal.ArgumentInvalid, "set_environment_expires", fmt.Sprintf("environment %q %s", in.Name, why))
		}
		list, _ := m["environments"].([]any)
		i := slices.IndexFunc(list, func(e any) bool { em, _ := e.(map[string]any); return em["name"] == in.Name })
		if i < 0 {
			return nil, bad("is not declared")
		}
		em, _ := list[i].(map[string]any)
		if em["lifetime"] != string(contract.EnvironmentTemporary) {
			return nil, bad("is not temporary: only a temporary environment expires")
		}
		if _, err := time.Parse(time.RFC3339, in.Expires); err != nil {
			return nil, bad("needs expires as an RFC 3339 time, such as 2026-12-31T00:00:00Z")
		}
		em["expires"] = in.Expires
		changes = append(changes, fmt.Sprintf("moved the expiry of environment %q to %s", in.Name, in.Expires))
	}
	return changes, nil
}

// applyServiceEdits applies the edits to the service block.
func applyServiceEdits(m map[string]any, input EditInput) []string {
	var changes []string
	svc, _ := m["service"].(map[string]any)
	if svc == nil {
		svc = map[string]any{}
		m["service"] = svc
	}
	if input.Name != nil {
		svc["name"] = *input.Name
		changes = append(changes, fmt.Sprintf("renamed service to %q", *input.Name))
	}
	if input.Version != nil {
		svc["version"] = *input.Version
		changes = append(changes, fmt.Sprintf("set version to %s", *input.Version))
	}
	if input.Owner != nil {
		svc["owner"] = map[string]any{"team": *input.Owner}
		changes = append(changes, fmt.Sprintf("set owner to %q", *input.Owner))
	}
	if input.Domain != nil {
		changes = append(changes, setServiceField(svc, "domain", *input.Domain))
	}
	if input.Offering != nil {
		changes = append(changes, setServiceField(svc, "offering", *input.Offering))
	}
	if input.Summary != nil {
		changes = append(changes, setServiceField(svc, "summary", *input.Summary))
	}
	if input.Lifecycle != nil {
		changes = append(changes, setLifecycle(svc, *input.Lifecycle))
	}
	if input.Template != nil {
		changes = append(changes, setTemplate(svc, *input.Template))
	}
	return changes
}

// setTemplate sets service.template, or removes it when in.Clear is set. No
// plugins writes template: {}.
func setTemplate(svc map[string]any, in TemplateInput) string {
	if in.Clear {
		delete(svc, "template")
		return "removed service template"
	}
	svc["template"] = contract.Template{Plugins: in.Plugins}
	return fmt.Sprintf("set service template with %s", words.Count(len(in.Plugins), "plugin", "plugins"))
}

// setLifecycle sets service.lifecycle, or removes it when in.Clear is set.
func setLifecycle(svc map[string]any, in LifecycleInput) string {
	if in.Clear {
		delete(svc, "lifecycle")
		return "removed service lifecycle"
	}
	lc := contract.InterfaceLifecycle{Deprecated: in.Deprecated, Sunset: in.Sunset, Successor: in.Successor}
	svc["lifecycle"] = lc
	return "set service lifecycle to " + lc.String()
}

func removeInterfaces(m map[string]any, names []string) []string {
	var changes []string
	ifaces, ok := m["interfaces"].([]any)
	if !ok {
		return nil
	}
	removeSet := make(map[string]bool, len(names))
	for _, n := range names {
		removeSet[n] = true
	}
	var kept []any
	for _, iface := range ifaces {
		if ifaceMap, ok := iface.(map[string]any); ok {
			if name, ok := ifaceMap["name"].(string); ok && removeSet[name] {
				changes = append(changes, fmt.Sprintf("removed interface %q", name))
				continue
			}
		}
		kept = append(kept, iface)
	}
	if len(kept) == 0 {
		delete(m, "interfaces")
	} else {
		m["interfaces"] = kept
	}
	return changes
}

func addInterfaces(m map[string]any, inputs []InterfaceInput) []string {
	var changes []string
	ifaces, _ := m["interfaces"].([]any)
	for _, iface := range inputs {
		entry := map[string]any{
			"name": iface.Name,
			"type": iface.Type,
			"ref":  interfaceRefPath(iface),
		}
		if iface.Visibility != "" {
			entry["visibility"] = iface.Visibility
		}
		if iface.Port > 0 {
			entry["port"] = iface.Port
		}
		ifaces = append(ifaces, entry)
		changes = append(changes, fmt.Sprintf("added interface %q (%s)", iface.Name, iface.Type))
	}
	m["interfaces"] = ifaces
	return changes
}

func removeDependencies(m map[string]any, refs []string) []string {
	var changes []string
	deps, ok := m["dependencies"].([]any)
	if !ok {
		return nil
	}
	removeSet := make(map[string]bool, len(refs))
	for _, r := range refs {
		removeSet[r] = true
	}
	var kept []any
	for _, dep := range deps {
		if depMap, ok := dep.(map[string]any); ok {
			// A dependency is removed by its name, the key add_dependencies
			// adds it under, or by its ref.
			name, _ := depMap["name"].(string)
			if ref, ok := depMap["ref"].(string); ok && removeSet[ref] {
				changes = append(changes, fmt.Sprintf("removed dependency %q", ref))
				continue
			}
			if name != "" && removeSet[name] {
				changes = append(changes, fmt.Sprintf("removed dependency %q", name))
				continue
			}
		}
		kept = append(kept, dep)
	}
	if len(kept) == 0 {
		delete(m, "dependencies")
	} else {
		m["dependencies"] = kept
	}
	return changes
}

func addDependencies(m map[string]any, inputs []DependencyInput) []string {
	var changes []string
	deps, _ := m["dependencies"].([]any)
	for _, dep := range inputs {
		entry := dependencyEntry(dep)
		deps = append(deps, entry)
		changes = append(changes, fmt.Sprintf("added dependency %q", entry["name"]))
	}
	m["dependencies"] = deps
	for _, name := range undeclaredRanges(inputs) {
		changes = append(changes, undeclaredRange(name))
	}
	return changes
}

// setServiceField sets service.<field>.
func setServiceField(svc map[string]any, field, value string) string {
	svc[field] = value
	return fmt.Sprintf("set %s to %q", field, value)
}

// addConfigurationRefs appends a configurations[] entry for each reference.
func addConfigurationRefs(m map[string]any, inputs []ConfigurationRefInput) []string {
	if len(inputs) == 0 {
		return nil
	}
	var changes []string
	configs, _ := m["configurations"].([]any)
	for _, in := range inputs {
		name := dependencyName(DependencyInput{Name: in.Name, Ref: in.Ref})
		entry := map[string]any{"name": name, "ref": in.Ref, "required": in.Required}
		if in.Configuration != "" {
			entry["configuration"] = in.Configuration
		}
		if len(in.Values) > 0 {
			entry["values"] = in.Values
		}
		if len(in.Env) > 0 {
			entry["env"] = in.Env
		}
		configs = append(configs, entry)
		changes = append(changes, fmt.Sprintf("added configuration reference %q", name))
	}
	m["configurations"] = configs
	return changes
}

// removeConfigurationRefs removes each configuration reference named or
// pointing at one of keys.
func removeConfigurationRefs(m map[string]any, keys []string) ([]string, error) {
	var changes []string
	for _, key := range keys {
		configs, _ := m["configurations"].([]any)
		var kept []any
		for _, cfg := range configs {
			cm, _ := cfg.(map[string]any)
			if ref, _ := cm["ref"].(string); ref != "" && (cm["name"] == key || ref == key) {
				changes = append(changes, fmt.Sprintf("removed configuration reference %q", cm["name"]))
				continue
			}
			kept = append(kept, cfg)
		}
		if len(kept) == len(configs) {
			return nil, refusal.New(refusal.ArgumentInvalid, "remove_configuration_refs", fmt.Sprintf("no configuration reference named or pointing at %q", key))
		}
		if len(kept) == 0 {
			delete(m, "configurations")
		} else {
			m["configurations"] = kept
		}
	}
	return changes, nil
}

// configNames is the name of each configuration m declares.
func configNames(m map[string]any) []string {
	var names []string
	configs, _ := m["configurations"].([]any)
	for _, cfg := range configs {
		cm, _ := cfg.(map[string]any)
		if name, _ := cm["name"].(string); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// declaredEnvironments is each environment m declares.
func declaredEnvironments(m map[string]any) []contract.Environment {
	var envs []contract.Environment
	list, _ := m["environments"].([]any)
	for _, e := range list {
		em, _ := e.(map[string]any)
		name, _ := em["name"].(string)
		file, _ := em["file"].(string)
		envs = append(envs, contract.Environment{Name: name, File: file})
	}
	return envs
}

// addEnvironments declares each environment, its file defaulting to
// environments/<name>.yaml, or with no file when NoFile is set.
func addEnvironments(m map[string]any, inputs []EnvironmentInput) ([]string, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	list, _ := m["environments"].([]any)
	var changes []string
	for _, in := range inputs {
		if slices.ContainsFunc(declaredEnvironments(m), func(e contract.Environment) bool { return e.Name == in.Name }) {
			return nil, refusal.New(refusal.ArgumentInvalid, "add_environments", fmt.Sprintf("environment %q is already declared", in.Name))
		}
		entry := map[string]any{"name": in.Name}
		change := fmt.Sprintf("added environment %q (no values file)", in.Name)
		switch {
		case in.NoFile && in.File != "":
			return nil, refusal.New(refusal.ArgumentInvalid, "add_environments", fmt.Sprintf("environment %q: give file or noFile, not both", in.Name))
		case !in.NoFile:
			entry["file"] = cmp.Or(in.File, "environments/"+in.Name+".yaml")
			change = fmt.Sprintf("added environment %q (%s)", in.Name, entry["file"])
		}
		if in.Lifetime != "" {
			entry["lifetime"] = in.Lifetime
			change += ", " + in.Lifetime
		}
		if in.Expires != "" {
			entry["expires"] = in.Expires
			change += " until " + in.Expires
		}
		if in.Owner != nil {
			entry["owner"] = in.Owner
			change += ", owner " + in.Owner.DisplayString()
		}
		if o := in.Offering; o != nil {
			entry["offering"] = o
			change += ", offering " + o.Ref + " " + o.Compatibility
		}
		list = append(list, entry)
		m["environments"] = list
		changes = append(changes, change)
	}
	return changes, nil
}

// removeEnvironments removes each named environment from m; every name must
// be declared. The files they leave unnamed are removed by editFiles.
func removeEnvironments(m map[string]any, names []string) ([]string, error) {
	var changes []string
	for _, name := range names {
		list, _ := m["environments"].([]any)
		i := slices.IndexFunc(list, func(e any) bool { em, _ := e.(map[string]any); return em["name"] == name })
		if i < 0 {
			declared := []string{}
			for _, e := range declaredEnvironments(m) {
				declared = append(declared, e.Name)
			}
			return nil, refusal.New(refusal.ArgumentInvalid, "remove_environments", fmt.Sprintf("environment %q is not declared; declared: %s", name, cmp.Or(strings.Join(declared, ", "), "none")))
		}
		if list = slices.Delete(list, i, i+1); len(list) == 0 {
			delete(m, "environments")
		} else {
			m["environments"] = list
		}
		changes = append(changes, fmt.Sprintf("removed environment %q", name))
	}
	return changes, nil
}

// environmentFiles adds to files the file of each environment the edit adds
// (an empty object when it is not on disk yet) and each environment file whose
// values the edit changes: values set through set_environment_values, merged
// as an environment merges over defaults (a null removes its key), and the
// values of every configuration in gone, which the edit removed. It reads the
// edited contract, so values may go to an environment or configuration the
// same edit adds.
func environmentFiles(dir string, m map[string]any, input EditInput, gone []string, files map[string][]byte) ([]string, error) {
	envs := declaredEnvironments(m)
	for _, in := range input.SetEnvironmentValues {
		if !slices.ContainsFunc(envs, func(e contract.Environment) bool { return e.Name == in.Environment }) {
			return nil, refusal.New(refusal.ArgumentInvalid, "set_environment_values", fmt.Sprintf("environment %q is not declared; add it with add_environments", in.Environment))
		}
		if !slices.Contains(configNames(m), in.Configuration) {
			return nil, refusal.New(refusal.ArgumentInvalid, "set_environment_values", fmt.Sprintf("configuration %q is not declared", in.Configuration))
		}
		if slices.ContainsFunc(envs, func(e contract.Environment) bool { return e.Name == in.Environment && e.File == "" }) {
			return nil, refusal.New(refusal.ArgumentInvalid, "set_environment_values", fmt.Sprintf("environment %q declares no values file, so it takes no values; give it a file to set values", in.Environment))
		}
	}
	var changes []string
	for _, env := range envs {
		if env.File == "" {
			continue // no values file: nothing to read or write
		}
		values, exists, err := readEnvironmentValues(dir, env)
		if err != nil {
			return nil, err
		}
		edited := editEnvironmentValues(env.Name, values, input.SetEnvironmentValues, gone)
		added := slices.ContainsFunc(input.AddEnvironments, func(a EnvironmentInput) bool { return a.Name == env.Name })
		if len(edited) > 0 || (added && !exists) {
			files[env.File], _ = yaml.Marshal(values) //nolint:errcheck // values decoded from YAML or JSON always encode
			changes = append(changes, edited...)
		}
	}
	return changes, nil
}

// readEnvironmentValues reads env's file under dir. A file that is not there
// yet holds no values.
func readEnvironmentValues(dir string, env contract.Environment) (map[string]any, bool, error) {
	if !filepath.IsLocal(env.File) {
		return nil, false, refusal.New(refusal.ArgumentInvalid, "add_environments", fmt.Sprintf("environment %q: file %q is outside the bundle", env.Name, env.File))
	}
	raw, err := os.ReadFile(filepath.Join(dir, env.File))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]any{}, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("failed to read %s: %w", env.File, err)
	}
	values, err := contract.ParseEnvironmentValues(raw)
	if err != nil {
		return nil, false, fmt.Errorf("environment %q: cannot read %s: %w", env.Name, env.File, err)
	}
	return values, true, nil
}

// editEnvironmentValues removes the values of every configuration in gone
// from one environment's values and merges in the values sets give it, and
// returns the changes.
func editEnvironmentValues(env string, values map[string]any, sets []EnvironmentValuesInput, gone []string) []string {
	var changes []string
	for _, name := range gone {
		if _, ok := values[name]; ok {
			delete(values, name)
			changes = append(changes, fmt.Sprintf("removed values for configuration %q from environment %q", name, env))
		}
	}
	for _, in := range sets {
		if in.Environment != env {
			continue
		}
		cfg, _ := values[in.Configuration].(map[string]any)
		if cfg == nil {
			cfg = map[string]any{}
		}
		validation.MergeValues(cfg, in.Values)
		values[in.Configuration] = cfg
		if len(cfg) == 0 {
			delete(values, in.Configuration)
		}
		changes = append(changes, fmt.Sprintf("set values for configuration %q in environment %q", in.Configuration, env))
	}
	return changes
}

// addPolicyRefs appends a policies[] entry for each reference.
// removePolicyRefs removes each policy reference named, by name or ref,
// and the section once it holds none.
func removePolicyRefs(m map[string]any, keys []string) []string {
	policies, _ := m["policies"].([]any)
	if len(keys) == 0 || policies == nil {
		return nil
	}
	var changes []string
	policies = slices.DeleteFunc(policies, func(p any) bool {
		pm, _ := p.(map[string]any)
		if slices.Contains(keys, fmt.Sprint(pm["name"])) || slices.Contains(keys, fmt.Sprint(pm["ref"])) {
			changes = append(changes, fmt.Sprintf("removed policy reference %q", pm["name"]))
			return true
		}
		return false
	})
	if len(policies) == 0 {
		delete(m, "policies")
	} else {
		m["policies"] = policies
	}
	return changes
}

func addPolicyRefs(m map[string]any, inputs []PolicyRefInput) []string {
	if len(inputs) == 0 {
		return nil
	}
	var changes []string
	policies, _ := m["policies"].([]any)
	for _, in := range inputs {
		name := dependencyName(DependencyInput{Name: in.Name, Ref: in.Ref})
		policies = append(policies, map[string]any{"name": name, "ref": in.Ref})
		changes = append(changes, fmt.Sprintf("added policy reference %q", name))
	}
	m["policies"] = policies
	return changes
}

func applyStateEdits(m map[string]any, input EditInput) []string {
	intent := buildStateIntentFromCurrent(m, input)
	m["state"] = deriveStateMap(intent)
	return []string{"updated state model"}
}

func hasStateEdits(input EditInput) bool {
	return input.StoresData != nil || input.DataSurvivesRestart != nil ||
		input.DataSharedAcrossInstances != nil || input.DataLossImpact != nil
}

func buildStateIntentFromCurrent(m map[string]any, input EditInput) stateIntent {
	storesData, dataSurvives, dataShared, dataLossImpact := readCurrentState(m)

	if input.StoresData != nil {
		storesData = *input.StoresData
	}
	if input.DataSurvivesRestart != nil {
		dataSurvives = *input.DataSurvivesRestart
	}
	if input.DataSharedAcrossInstances != nil {
		dataShared = *input.DataSharedAcrossInstances
	}
	if input.DataLossImpact != nil {
		dataLossImpact = *input.DataLossImpact
	}

	return stateIntent{
		storesData:                storesData,
		dataSurvivesRestart:       dataSurvives,
		dataSharedAcrossInstances: dataShared,
		dataLossImpact:            dataLossImpact,
	}
}

func readCurrentState(m map[string]any) (storesData, dataSurvives, dataShared bool, dataLossImpact string) {
	state, ok := m["state"].(map[string]any)
	if !ok {
		return
	}
	if t, ok := state["type"].(string); ok && t != contract.StateStateless {
		storesData = true
	}
	if p, ok := state["persistence"].(map[string]any); ok {
		if d, ok := p["durability"].(string); ok && d == contract.DurabilityPersistent {
			dataSurvives = true
		}
		if s, ok := p["scope"].(string); ok && s == contract.ScopeShared {
			dataShared = true
		}
	}
	if dc, ok := state["dataCriticality"].(string); ok {
		dataLossImpact = dc
	}
	return
}

// firstConfigSchema returns the schema path of the first configuration that
// declares one, or "".
func firstConfigSchema(m map[string]any) string {
	cfgs, _ := m["configurations"].([]any)
	for _, cfg := range cfgs {
		if cm, ok := cfg.(map[string]any); ok {
			if rel, _ := cm["schema"].(string); rel != "" {
				return rel
			}
		}
	}
	return ""
}

// mergeConfigSchema resolves the schema add_config_properties writes to (the
// first configuration's local schema file) and returns it with props merged in.
// A property already in the schema is replaced; required names are unioned.
func mergeConfigSchema(dir string, m map[string]any, props []ConfigProperty, remove []string) (string, []byte, error) {
	arg := "add_config_properties"
	if len(props) == 0 {
		arg = "remove_config_properties"
	}
	rel := firstConfigSchema(m)
	if rel == "" || !filepath.IsLocal(rel) {
		return "", nil, refusal.New(refusal.ArgumentInvalid, arg, fmt.Sprintf("%s needs a configuration with a local schema file, got %q", arg, rel))
	}
	existing, err := os.ReadFile(filepath.Join(dir, rel))
	if errors.Is(err, fs.ErrNotExist) {
		return rel, generateConfigSchema(props), nil // nothing there to remove
	}
	if err != nil {
		return "", nil, fmt.Errorf("failed to read %s: %w", rel, err)
	}
	var schema map[string]any
	if err := json.Unmarshal(existing, &schema); err != nil || schema == nil {
		return "", nil, refusal.New(refusal.ArgumentInvalid, arg, fmt.Sprintf("configuration schema %s is not a JSON object", rel))
	}
	return rel, mergeSchemaProperties(schema, props, remove), nil
}

// mergeSchemaProperties removes the properties named in remove from a
// decoded schema object, adds props and re-encodes it.
func mergeSchemaProperties(schema map[string]any, props []ConfigProperty, remove []string) []byte {
	properties, _ := schema["properties"].(map[string]any)
	if properties == nil {
		properties = map[string]any{}
	}
	required, _ := schema["required"].([]any)
	for _, name := range remove {
		delete(properties, name)
		required = slices.DeleteFunc(required, func(r any) bool { return r == name })
	}
	if len(required) == 0 {
		delete(schema, "required")
	}
	have := map[any]bool{}
	for _, r := range required {
		have[r] = true
	}
	fresh := map[string]any{}
	_ = json.Unmarshal(generateConfigSchema(props), &fresh) //nolint:errcheck // generated by us
	for name, def := range fresh["properties"].(map[string]any) {
		properties[name] = def
	}
	for _, p := range props {
		if p.Required && !have[p.Name] {
			required = append(required, p.Name)
			have[p.Name] = true
		}
	}
	schema["properties"] = properties
	if len(required) > 0 {
		schema["required"] = required
	}
	data, _ := json.MarshalIndent(schema, "", "  ") //nolint:errcheck // decoded JSON always re-encodes
	return append(data, '\n')
}

func ensureConfigSection(m map[string]any) {
	if _, ok := m["configurations"]; ok {
		return
	}
	m["configurations"] = []any{
		map[string]any{
			"name":     "default",
			"schema":   "configuration/schema.json",
			"required": true,
		},
	}
}

// applyPublishEdits sets each field of set in the publish section, a nil
// value removing it, and removes the section once it holds nothing; the
// contract check after the edit judges the result.
func applyPublishEdits(m map[string]any, set map[string]any) []string {
	pub, _ := m["publish"].(map[string]any)
	if pub == nil {
		pub = map[string]any{}
	}
	var changes []string
	for _, k := range slices.Sorted(maps.Keys(set)) {
		if set[k] == nil {
			delete(pub, k)
			changes = append(changes, "removed publish."+k)
			continue
		}
		pub[k] = set[k]
		changes = append(changes, "set publish."+k)
	}
	if len(pub) > 0 {
		m["publish"] = pub
	} else {
		delete(m, "publish")
	}
	return changes
}

func applyMetadataEdits(m map[string]any, set map[string]any, remove []string) []string {
	var changes []string
	meta, ok := m["metadata"].(map[string]any)
	if !ok {
		meta = make(map[string]any)
	}

	for k, v := range set {
		meta[k] = v
		changes = append(changes, fmt.Sprintf("set metadata %q", k))
	}

	for _, k := range remove {
		delete(meta, k)
		changes = append(changes, fmt.Sprintf("removed metadata %q", k))
	}

	if len(meta) > 0 {
		m["metadata"] = meta
	} else {
		delete(m, "metadata")
	}

	return changes
}

// --- Check ---

// Check validates an existing contract and returns structured results.
//
// The verdict comes from validate, the same path `pacto validate` runs
// (lockfile verification, recursive policy resolution), so an agent looping
// until Check says valid stops on a contract CI also accepts. A nil validate
// falls back to local validation with no policy resolver, which fails a
// ref-based policy closed rather than downgrading it to a warning.
//
// envs names the environments whose differing configuration values the
// result lists; empty compares every declared one. A comparison that cannot
// run is an error only when envs names some.
func Check(ctx context.Context, validate Validator, path string, envs []string) (*CheckResult, error) {
	return osFileOps().check(ctx, validate, path, envs)
}

func (o fileOps) check(ctx context.Context, validate Validator, path string, envs []string) (*CheckResult, error) {
	dir := path
	if dir == "" {
		dir = "."
	}

	pactoPath := filepath.Join(dir, "pacto.yaml")
	rawYAML, err := os.ReadFile(pactoPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", pactoPath, err)
	}

	c, parseErr := contract.Parse(bytes.NewReader(rawYAML))
	if parseErr != nil {
		result := &CheckResult{Valid: false}
		result.Errors = []ValidationItem{{
			Path:    "",
			Code:    "PARSE_ERROR",
			Message: parseErr.Error(),
		}}
		return result, nil
	}

	matcher, err := ignore.Load(o.dirFS(dir))
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", ignore.IgnoreFileName, err)
	}
	abs, _ := filepath.Abs(dir) // ponytail: fails only without a working directory
	bundle := &contract.Bundle{Contract: c, RawYAML: rawYAML, FS: ignore.FS(o.dirFS(dir), matcher)}
	bundle.Complete(filepath.Base(abs))

	var vr validation.Report
	if validate != nil {
		if vr, err = validate(ctx, dir); err != nil {
			return nil, err
		}
	} else {
		vr.Stages = validation.ValidateStagesWithResolver(ctx, c, rawYAML, o.dirFS(dir), nil)
		vr.ValidationResult = validation.Merged(vr.Stages)
	}

	rec, _ := contract.ReadInferredRecord(bundle.FS) // ponytail: an unreadable record is reported by validation; completeness then reads none
	cr := &CheckResult{
		Valid:                vr.IsValid(),
		Summary:              summarizeContract(c),
		Stages:               vr.Stages,
		Next:                 vr.Next,
		Inferred:             bundle.Inferred,
		ContractCompleteness: new(contract.Completeness(c, rec)),
	}

	for _, e := range vr.Errors {
		cr.Errors = append(cr.Errors, ValidationItem{
			Path:    e.Path,
			Code:    e.Code,
			Message: e.Message,
			Line:    e.Line,
			Column:  e.Column,
			File:    e.File,
		})
	}
	for _, w := range vr.Warnings {
		cr.Warnings = append(cr.Warnings, ValidationItem{
			Path:    w.Path,
			Code:    w.Code,
			Message: w.Message,
		})
	}

	cr.Warnings = append(cr.Warnings, publishRefWarnings(c)...)
	cr.Suggestions = buildSuggestions(c, o.dirFS(dir), vr.IsValid(), bundle.Inferred, vr.Warnings)

	rows, err := validation.EnvironmentDifferences(c, o.dirFS(dir), envs)
	switch {
	case err != nil && len(envs) > 0:
		return nil, err
	case err != nil:
		cr.EnvironmentDifferencesError = err.Error()
	default:
		cr.ComparedEnvironments, cr.EnvironmentDifferences = validation.ComparedEnvironments(c, envs), rows
	}

	return cr, nil
}

// publishRefWarnings are the local references pacto publish refuses, by
// the one rule publish reads (graph.LocalRefs), so a contract pacto_check
// calls valid never fails publish on a ref it did not name (cold test 9,
// C25). A local reference is valid for working in a folder, so each is a
// warning, never an error.
func publishRefWarnings(c *contract.Contract) []ValidationItem {
	var out []ValidationItem
	for _, l := range graph.LocalRefs(c) {
		out = append(out, ValidationItem{Path: l.Path, Code: string(refusal.LocalReference),
			Message: l.Ref + " is a local reference, which pacto publish refuses: publish what it names and point it at the oci:// reference it is published under"})
	}
	return out
}

// --- YAML marshaling with ordered keys ---

// topLevelKeyOrder is the order a key an edit adds lands in among the
// top-level fields: the newest schema's order.
var topLevelKeyOrder = []string{
	"pactoVersion", "service", "interface", "interfaces", "configurations", "environments",
	"policies", "dependencies", "breaks", "state", "workload", "capabilities", "readiness", "publish", "checks", "metadata", "extensions",
}

// --- Validation helpers ---

// buildBundleFSForValidation is the bundle in dir as an edit leaves it: the
// files on disk, then the edited YAML and files over them, then stubs for
// refs that are not on disk yet.
func (o fileOps) buildBundleFSForValidation(dir string, yamlBytes []byte, c *contract.Contract, files map[string][]byte) fstest.MapFS {
	m := fstest.MapFS{
		"pacto.yaml": &fstest.MapFile{Data: yamlBytes},
	}

	// Walk the existing directory to include all files
	dirFS := o.dirFS(dir)
	// WalkDir callback always returns nil, so WalkDir itself cannot error.
	_ = fs.WalkDir(dirFS, ".", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil // skip errors
		}
		if path == "." || path == "pacto.yaml" {
			return nil
		}
		if d.IsDir() {
			m[path] = &fstest.MapFile{Mode: fs.ModeDir | 0755}
			return nil
		}
		data, err := fs.ReadFile(dirFS, path)
		if err != nil {
			return nil
		}
		m[path] = &fstest.MapFile{Data: data, Mode: 0644}
		return nil
	})

	for rel, data := range files {
		if data == nil {
			delete(m, rel) // the edit removes it
			continue
		}
		m[rel] = &fstest.MapFile{Data: data, Mode: 0644}
	}

	// Add stubs for referenced files not yet on disk
	for _, iface := range c.Interfaces {
		if iface.Ref != "" {
			if _, ok := m[iface.Ref]; !ok {
				m[iface.Ref] = &fstest.MapFile{Data: []byte("{}")}
			}
		}
	}
	for _, cfg := range c.Configurations {
		if cfg.Schema != "" {
			if _, ok := m[cfg.Schema]; !ok {
				m[cfg.Schema] = &fstest.MapFile{Data: []byte(`{"type":"object"}`)}
			}
		}
	}

	return m
}

// --- File writing ---

func (o fileOps) scaffoldNewInterfaceFiles(dir string, interfaces []InterfaceInput) error {
	for _, iface := range interfaces {
		ifaceDir := filepath.Join(dir, "interfaces")
		if err := o.mkdirAll(ifaceDir, 0755); err != nil {
			return fmt.Errorf("failed to create %s: %w", ifaceDir, err)
		}
		ifacePath := filepath.Join(ifaceDir, iface.Name+".yaml")
		// Only write if file doesn't exist
		if _, err := os.Stat(ifacePath); err == nil {
			continue
		}
		stub := scaffoldInterfaceStub("service", iface)
		if err := o.atomicWriteFile(ifacePath, stub, 0644); err != nil {
			return fmt.Errorf("failed to write %s: %w", ifacePath, err)
		}
	}
	return nil
}

// scaffoldInterfaceStub renders a starter spec for one declared interface. It
// covers all three interface types because every declared interface is written:
// a type with no stub of its own would still get a file, and an OpenAPI document
// under an asyncapi interface is worse than an empty one.
func scaffoldInterfaceStub(serviceName string, iface InterfaceInput) []byte {
	switch iface.Type {
	case contract.InterfaceTypeGRPC:
		capitalizedName := strings.ToUpper(serviceName[:1]) + serviceName[1:]
		return []byte(fmt.Sprintf(`syntax = "proto3";

package %s;

service %sService {
  // Add your RPC methods here
}
`, serviceName, capitalizedName))
	case contract.InterfaceTypeAsyncAPI:
		return []byte(fmt.Sprintf(`asyncapi: "3.0.0"
info:
  title: %s
  version: "0.1.0"
channels: {}
operations: {}
`, serviceName))
	}

	// Default: OpenAPI stub
	return []byte(fmt.Sprintf(`openapi: "3.0.0"
info:
  title: %s
  version: "0.1.0"
paths:
  /health:
    get:
      summary: Health check
      responses:
        "200":
          description: OK
`, serviceName))
}

func generateConfigSchema(props []ConfigProperty) []byte {
	properties := make(map[string]any)
	var required []string

	for _, p := range props {
		propType := p.Type
		if propType == "" {
			propType = "string"
		}
		properties[p.Name] = map[string]any{
			"type": propType,
		}
		if p.Required {
			required = append(required, p.Name)
		}
	}

	schema := map[string]any{
		"$schema":              "https://json-schema.org/draft/2020-12/schema",
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		schema["required"] = required
	}

	data, _ := json.MarshalIndent(schema, "", "  ")
	return append(data, '\n')
}

// atomicWriteFile writes data to a uniquely named temp file next to path and
// renames it into place, so concurrent writers never share a temp file and a
// reader never sees a partial one. An existing file keeps its permissions; the
// temp file is removed on any failure.
func (o fileOps) atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	tmp, err := o.stageFile(path, data, perm)
	if err != nil {
		return err
	}
	if err = o.rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// stageFile writes data to a uniquely named temp file next to path, with the
// permissions path has when it exists, and returns the temp file's name. The
// temp file is removed on any failure.
func (o fileOps) stageFile(path string, data []byte, perm os.FileMode) (string, error) {
	if fi, err := os.Stat(path); err == nil {
		perm = fi.Mode().Perm()
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".pacto-tmp-"+filepath.Base(path)+"-*")
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	_ = f.Close()
	err = o.writeFile(tmp, data, perm)
	if err == nil {
		// CreateTemp opens 0600 and WriteFile keeps an existing file's mode.
		err = os.Chmod(tmp, perm)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return tmp, nil
}

// writeFiles writes every file under dir in one sequence: each goes to a temp
// file beside its target first, and only once all are written does each
// replace its target, pacto.yaml last, so a failed write changes nothing. A
// nil entry is a file to remove, after every rename; one already gone is fine.
func (o fileOps) writeFiles(dir string, files map[string][]byte) error {
	names := slices.DeleteFunc(slices.Sorted(maps.Keys(files)), func(rel string) bool { return rel == "pacto.yaml" || files[rel] == nil })
	names = append(names, "pacto.yaml")
	var temps []string
	defer func() {
		for _, tmp := range temps {
			_ = os.Remove(tmp) // gone already once renamed
		}
	}()
	for _, rel := range names {
		path := filepath.Join(dir, rel)
		if err := o.mkdirAll(filepath.Dir(path), 0755); err != nil {
			return fmt.Errorf("failed to create %s: %w", filepath.Dir(path), err)
		}
		tmp, err := o.stageFile(path, files[rel], 0644)
		if err != nil {
			return fmt.Errorf("failed to write %s: %w", path, err)
		}
		temps = append(temps, tmp)
	}
	for i, rel := range names {
		if err := o.rename(temps[i], filepath.Join(dir, rel)); err != nil {
			return fmt.Errorf("failed to write %s: %w", filepath.Join(dir, rel), err)
		}
	}
	for _, rel := range slices.Sorted(maps.Keys(files)) {
		if files[rel] != nil {
			continue
		}
		if err := o.remove(filepath.Join(dir, rel)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("failed to remove %s: %w", filepath.Join(dir, rel), err)
		}
	}
	return nil
}

// --- Contract summary ---

func summarizeContract(c *contract.Contract) ContractSummary {
	s := ContractSummary{
		Name:     c.Service.Name,
		Version:  c.Service.Version,
		Owner:    c.Service.Owner.DisplayString(),
		Domain:   c.Service.Domain,
		Offering: c.Service.Offering,
		Summary:  c.Service.Summary,
		Workload: c.Workload,
		Sections: assessSections(c),
		Template: c.Service.Template != nil,
		Origin:   c.Service.Origin,
	}

	if c.State != nil {
		s.StateType = c.State.Type
	}

	for _, iface := range c.Interfaces {
		s.Interfaces = append(s.Interfaces, summarizeInterface(iface))
	}

	for _, dep := range c.Dependencies {
		ref := dep.Ref
		switch {
		case ref != "":
		case dep.External:
			ref = dep.Name + " (external " + dep.Version + ")"
		default:
			ref = dep.Name + " (by name, compatibility " + contract.RangeLabel(dep.Compatibility) + ")"
		}
		if reqs := summarizeRequires(dep.Requires); reqs != "" {
			ref += " (" + reqs + ")"
		}
		s.Dependencies = append(s.Dependencies, ref)
	}

	for _, env := range c.Environments {
		s.Environments = append(s.Environments, env.Name+" ("+cmp.Or(env.File, "no values file")+")")
	}

	return s
}

// summarizeInterface is "name (type, lifecycle, compatibility epoch N,
// guarantees: ...)", leaving out what is not set.
func summarizeInterface(iface contract.Interface) string {
	parts := []string{iface.Type}
	if iface.Lifecycle != nil {
		parts = append(parts, iface.Lifecycle.String())
	}
	if iface.CompatibilityEpoch != 0 {
		parts = append(parts, fmt.Sprintf("compatibility epoch %d", iface.CompatibilityEpoch))
	}
	if g := iface.Guarantees; g != nil && g.Text(false) != "" {
		parts = append(parts, "guarantees: "+g.Text(false))
	}
	return iface.Name + " (" + strings.Join(parts, ", ") + ")"
}

// summarizeRequires is what a dependency requires, as declared:
// "requires from http: idempotent; requires from admin".
func summarizeRequires(reqs []contract.Requirement) string {
	parts := make([]string, 0, len(reqs))
	for _, r := range reqs {
		parts = append(parts, "requires from "+r.String())
	}
	return strings.Join(parts, "; ")
}

func assessSections(c *contract.Contract) map[string]string {
	sections := map[string]string{
		"service": "present",
	}

	if len(c.Interfaces) > 0 {
		sections["interfaces"] = "present"
	} else {
		sections["interfaces"] = "absent"
	}

	if c.Workload != "" {
		sections["workload"] = "present"
	} else {
		sections["workload"] = "absent"
	}

	if c.State != nil {
		sections["state"] = "present"
	} else {
		sections["state"] = "absent"
	}

	if len(c.Configurations) > 0 {
		sections["configurations"] = "present"
	} else {
		sections["configurations"] = "absent"
	}
	if len(c.Dependencies) > 0 {
		sections["dependencies"] = "present"
	} else {
		sections["dependencies"] = "absent"
	}
	if len(c.Metadata) > 0 {
		sections["metadata"] = "present"
	} else {
		sections["metadata"] = "absent"
	}
	if len(c.Policies) > 0 {
		sections["policies"] = "present"
	} else {
		sections["policies"] = "absent"
	}

	return sections
}

// --- Suggestions ---

// behindSuggestions says a contract is behind the current pactoVersion, even
// when it is invalid. No tool raises the version alone: pacto_edit raises it
// when a field needs it.
func behindSuggestions(warnings []contract.ValidationWarning) []Suggestion {
	var out []Suggestion
	for _, w := range warnings {
		if w.Code == string(finding.CodeContractBehind) {
			out = append(out, Suggestion{Message: w.Message})
		}
	}
	return out
}

// buildSuggestions is what to improve in a valid contract c, whose bundle
// files bundleFS holds, after what warnings say about any contract (see
// behindSuggestions).
func buildSuggestions(c *contract.Contract, bundleFS fs.FS, valid bool, inferred []contract.Inferred, warnings []contract.ValidationWarning) []Suggestion {
	suggestions := behindSuggestions(warnings)
	if !valid {
		return suggestions
	}

	if inf, ok := (&contract.Bundle{Inferred: inferred}).NameInferred(); ok {
		suggestions = append(suggestions, Suggestion{
			Message:  fmt.Sprintf("service.name %s is inferred from %s. Declare service.name to publish.", inf.Value, inf.Source),
			ToolCall: &ToolCall{Tool: "pacto_edit", Params: map[string]any{"name": inf.Value}},
		})
	}

	if c.Service.Version == "" {
		suggestions = append(suggestions, Suggestion{
			Message: "service.version is not declared, so pacto ci --publish derives it from the newest published version and the change (1.0.0 for the first); declare it to publish a version you choose.",
		})
	}

	if len(c.Interfaces) == 0 {
		suggestions = append(suggestions, Suggestion{
			Message: "No interfaces defined. Consider adding an OpenAPI or gRPC interface.",
			ToolCall: &ToolCall{
				Tool:   "pacto_edit",
				Params: map[string]any{"add_interfaces": []map[string]any{{"name": "http-api", "type": "openapi"}}},
			},
		})
	}

	if c.State == nil {
		suggestions = append(suggestions, Suggestion{
			Message: "No state section. The state section describes data semantics.",
		})
	}

	if len(c.Configurations) == 0 {
		suggestions = append(suggestions, Suggestion{
			Message: "No configuration defined. Add a JSON Schema to document config requirements.",
		})
	}

	if len(c.Dependencies) == 0 {
		suggestions = append(suggestions, Suggestion{
			Message: "No dependencies declared. If this service depends on others, declare them explicitly.",
		})
	}

	if c.Service.Domain == "" {
		suggestions = append(suggestions, Suggestion{
			Message:  "No business domain declared. Set service.domain to group this service with its domain in the operational graph.",
			ToolCall: &ToolCall{Tool: "pacto_edit", Params: map[string]any{"domain": "<domain>"}},
		})
	}

	if providerShaped(c) {
		suggestions = append(suggestions, Suggestion{
			Message:  "No offering declared. If other teams consume this service as an offering, set service.offering and service.summary so they can find it.",
			ToolCall: &ToolCall{Tool: "pacto_edit", Params: map[string]any{"offering": "<offering>", "summary": "<one line>"}},
		})
	}

	if team := c.Service.Owner.Team; pactify.OwnerHint(team) != "" {
		suggestions = append(suggestions, Suggestion{
			Message:  pactify.OwnerHint(team) + ".",
			ToolCall: &ToolCall{Tool: "pacto_edit", Params: map[string]any{"owner": contract.TeamName(team)}},
		})
	}

	suggestions = append(suggestions, refValuesSuggestions(c, bundleFS)...)

	for _, d := range c.Dependencies {
		if d.External && d.Ref == "" {
			suggestions = append(suggestions, Suggestion{
				Message: fmt.Sprintf("Dependency %q is external with no ref, so Pacto can never confirm its compatibility. "+
					"If your company runs it with Pacto and its contract is not published yet, give ref as the OCI repository "+
					"its contract will be published at and compatibility as the versions you accept, and drop external and version: "+
					"Pacto then reports it as unresolved until it is published. Keep it as it is for a service outside your Pacto system, such as a SaaS API or a model.", d.Name),
			})
		}
	}

	return suggestions
}

// refValuesSuggestions suggests values for each required configuration that
// takes its schema from a referenced contract and has no values, inline or in
// any environment. With no environment declared the call adds one first.
func refValuesSuggestions(c *contract.Contract, bundleFS fs.FS) []Suggestion {
	var out []Suggestion
	given := validation.EnvironmentValueNames(c, bundleFS)
	for _, cfg := range c.Configurations {
		if cfg.Ref == "" || !cfg.Required || len(cfg.Values) > 0 || given[cfg.Name] {
			continue
		}
		set := map[string]any{"environment": "<environment>", "configuration": cfg.Name, "values": map[string]any{}}
		params := map[string]any{"set_environment_values": []map[string]any{set}}
		if len(c.Environments) == 0 {
			params["add_environments"] = []map[string]any{{"name": "<environment>"}}
		} else {
			set["environment"] = c.Environments[0].Name
		}
		out = append(out, Suggestion{
			Message: fmt.Sprintf("Required configuration %q takes its schema from %s and no environment gives values for it. "+
				"Give each environment the values the referenced contract's schema lets this service control.", cfg.Name, cfg.Ref),
			ToolCall: &ToolCall{Tool: "pacto_edit", Params: params},
		})
	}
	return out
}

// providerShaped reports whether c declares no offering yet looks like one:
// no interfaces and no dependencies, but a workload, a configuration or a
// policy, as a database or a shared configuration bundle does.
func providerShaped(c *contract.Contract) bool {
	return c.Service.Offering == "" && len(c.Interfaces) == 0 && len(c.Dependencies) == 0 &&
		(c.Workload != "" || len(c.Configurations) > 0 || len(c.Policies) > 0)
}

// offeringWarnings warns when offering makes c a provider of an offering
// with no parameter a team could set (flow audit B15).
func offeringWarnings(fsys fs.FS, c *contract.Contract, offering *string) []string {
	if offering == nil || *offering == "" || offersParameters(fsys, c) {
		return nil
	}
	return []string{fmt.Sprintf("service.offering makes %s a provider of the %s offering: the fleet lists it beside the other providers "+
		"and teams may request it, yet no configuration of it declares a parameter a team could set. To use an offering instead, add it with "+
		"add_configuration_refs [{ref: <the offering's oci:// reference>}]", c.Service.Name, *offering)}
}

// offersParameters reports whether a configuration of c declares, in its own
// schema in fsys, a parameter a team requesting it could set (flow audit B15).
func offersParameters(fsys fs.FS, c *contract.Contract) bool {
	for _, cfg := range c.Configurations {
		if cfg.Schema == "" {
			continue
		}
		data, _ := fs.ReadFile(fsys, cfg.Schema) // validation read it already
		if doc, err := schemax.Parse(data, cfg.Schema); err == nil && len(schemax.Parameters(doc)) > 0 {
			return true
		}
	}
	return false
}

// ownerWarnings warns about an owner that is not a bare team name.
func ownerWarnings(team string) []string {
	if hint := pactify.OwnerHint(team); hint != "" {
		return []string{hint}
	}
	return nil
}

// --- Helpers ---
