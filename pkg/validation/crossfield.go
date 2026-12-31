package validation

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/decodememo"
	"github.com/trianalab/pacto/v5/pkg/externalid"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/graph"
	"github.com/trianalab/pacto/v5/pkg/semver"
	"gopkg.in/yaml.v3"
)

// readinessDateLayout is the strict YYYY-MM-DD layout for readiness expiry dates.
const readinessDateLayout = "2006-01-02"

// ValidateCrossField performs Layer 2 validation: cross-field consistency,
// file existence, reference validation, and semantic rules that cannot be
// expressed in JSON Schema alone.
func ValidateCrossField(c *contract.Contract, bundleFS fs.FS) ValidationResult {
	var result ValidationResult

	validateServiceVersion(c, &result)
	validateNamesUnique(c, contract.DeclarationKindInterface, &result)
	validateInterfaceLifecycle(c, &result)
	validateServiceLifecycle(c, &result)
	validateTemplate(c, &result)
	validateParts(c, &result)
	validateOrigin(c, &result)
	validateServiceExternal(c, &result)
	validateNamesUnique(c, contract.ReferenceKindConfig, &result)
	validateNamesUnique(c, contract.ReferenceKindPolicy, &result)
	validateNamesUnique(c, contract.DeclarationKindDependency, &result)
	validateCapabilities(c, &result)
	validateInterfaceFiles(c, bundleFS, &result)
	validateInterfaceFileContent(c, bundleFS, &result)
	validateConfigFiles(c, bundleFS, &result)
	validateConfigSchemaContent(c, bundleFS, &result)
	validateConfigRef(c, &result)
	validatePolicyFields(c, bundleFS, &result)
	validatePolicySchemaContent(c, bundleFS, &result)
	validateDependencyRefs(c, &result)
	validateConfigValues(c, bundleFS, &result)
	validateEnvironmentFiles(c, bundleFS, &result)
	validateStatePersistenceInvariants(c, &result)
	validateReadiness(c, &result)
	validateBreaks(c, &result)
	validatePublish(c, &result)
	validateMCPInterfaces(c, bundleFS, &result)
	validateChecks(c, bundleFS, &result)
	validateBindings(c, bundleFS, &result)

	return result
}

// validateBindings checks bindings.yaml, when the bundle ships one, against
// c: each binding names an interface or configuration c declares, once, with
// a port, a ConfigMap or Secret and a format a Pacto resource reads.
func validateBindings(c *contract.Contract, bundleFS fs.FS, result *ValidationResult) {
	if bundleFS == nil {
		return
	}
	b, err := contract.ReadBindings(bundleFS)
	if err == nil && b != nil {
		err = b.Check(c)
	}
	if err != nil {
		result.AddError(contract.BindingsFile, string(finding.CodeBindingsInvalid), err.Error())
	}
}

// validateBreaks enforces what the schema cannot say about breaks: a consumer
// appears in one entry at most, the service never names itself and expires is
// a strict YYYY-MM-DD date.
func validateBreaks(c *contract.Contract, result *ValidationResult) {
	seen := map[string]int{}
	for i, b := range c.Breaks {
		for j, consumer := range b.Consumers {
			path := fmt.Sprintf("breaks[%d].consumers[%d]", i, j)
			if prev, dup := seen[consumer]; dup && prev != i {
				result.AddError(path, string(finding.CodeDuplicateBreakConsumer), fmt.Sprintf("consumer %q is already named in breaks[%d]", consumer, prev))
			}
			seen[consumer] = i
			if consumer == c.Service.Name {
				result.AddError(path, string(finding.CodeBreakNamesSelf), fmt.Sprintf("%q is this service; a break announces a change to its consumers", consumer))
			}
		}
		if b.Expires != "" && !isCanonicalDate(b.Expires) {
			result.AddError(fmt.Sprintf("breaks[%d].expires", i), string(finding.CodeInvalidBreakExpires), fmt.Sprintf("expires %q must be a valid YYYY-MM-DD date", b.Expires))
		}
	}
}

// validatePublish enforces what the schema cannot say about publish: artifact
// names are unique, deploy names a manifests or chart artifact (what an
// applier deploys, never an image), the dockerfile builder and sbom apply to
// images only, and an sbom needs a command build, which writes it. From
// pactoVersion 2.5 a declared build is deprecated: publish detects it.
func validatePublish(c *contract.Contract, result *ValidationResult) {
	if c.Publish == nil {
		return
	}
	types := map[string]string{}
	for i, a := range c.Publish.Artifacts {
		path := fmt.Sprintf("publish.artifacts[%d]", i)
		if _, dup := types[a.Name]; dup {
			result.AddError(path+".name", "DUPLICATE_PUBLISH_ARTIFACT", fmt.Sprintf("artifact name %q is used more than once", a.Name))
		}
		types[a.Name] = a.Type
		validateArtifactBuild(c.PactoVersion, path, a, result)
	}
	// The code keeps its name: users and agents match on it.
	if d := c.Publish.Deploy; d != "" && types[d] != contract.ArtifactManifests && types[d] != contract.ArtifactChart {
		result.AddError("publish.deploy", "PUBLISH_DEPLOY_NOT_MANIFESTS", fmt.Sprintf("deploy %q must name a manifests or chart artifact", d))
	}
}

// CodeBuildDeprecated is the warning on a publish.artifacts[].build declared
// at pactoVersion 2.5 or later.
const CodeBuildDeprecated = string(finding.CodePublishBuildDeprecated)

// validateArtifactBuild checks the build of the artifact a at path: the
// dockerfile builder and sbom apply to images only, an sbom needs a command
// build, and from pactoVersion 2.5 a declared build is deprecated.
func validateArtifactBuild(version, path string, a contract.PublishArtifact, result *ValidationResult) {
	switch {
	case a.SBOM != "" && a.Type != contract.ArtifactImage:
		result.AddError(path+".sbom", "PUBLISH_SBOM_NOT_IMAGE", fmt.Sprintf("%s is a %s; an SBOM is attached to images only", a.Name, a.Type))
	case a.SBOM != "" && a.Build.Dockerfile != nil:
		result.AddError(path+".sbom", "PUBLISH_SBOM_DOCKERFILE", fmt.Sprintf("%s is built from a Dockerfile, which writes no SBOM file; build it with a command that writes %s, or drop sbom", a.Name, a.SBOM))
	}
	if a.Build.Dockerfile != nil && a.Type != contract.ArtifactImage {
		result.AddError(path+".build.dockerfile", "PUBLISH_DOCKERFILE_NOT_IMAGE", fmt.Sprintf("%s is a %s; the dockerfile builder builds images only, use command", a.Name, a.Type))
	}
	if !contract.Older(version, "2.5") && (a.Build.Dockerfile != nil || len(a.Build.Command) > 0) {
		result.AddWarning(path+".build", CodeBuildDeprecated, "deprecated in 2.5: pacto ci --publish detects the build; run pacto migrate to remove build when detection gives the same result")
	}
}

// validateMCPInterfaces checks what the schema cannot: an mcp interface file
// is a tools/list result with named tools, so a diff can tell a removed tool
// from a changed one.
func validateMCPInterfaces(c *contract.Contract, bundleFS fs.FS, result *ValidationResult) {
	if bundleFS == nil {
		return
	}
	for i, iface := range c.Interfaces {
		if iface.Type != contract.InterfaceTypeMCP {
			continue
		}
		data, err := fs.ReadFile(bundleFS, iface.Ref)
		if err != nil {
			continue // validateInterfaceFiles reports a missing file
		}
		if _, err := contract.ParseMCPTools(data); err != nil {
			result.AddError(fmt.Sprintf("interfaces[%d].ref", i), "INVALID_MCP_TOOLS", fmt.Sprintf("mcp interface file %q %v", iface.Ref, err))
		}
	}
}

// validateChecks enforces that check names are unique, so a delivery gate
// names one suite, and that each suite file is in the bundle, so it ships
// with the version.
func validateChecks(c *contract.Contract, bundleFS fs.FS, result *ValidationResult) {
	seen := map[string]int{}
	for i, ch := range c.Checks {
		if prev, dup := seen[ch.Name]; dup {
			result.AddError(fmt.Sprintf("checks[%d].name", i), "DUPLICATE_CHECK_NAME", fmt.Sprintf("check name %q is already declared at checks[%d]", ch.Name, prev))
		}
		seen[ch.Name] = i
		if bundleFS != nil && missingFile(bundleFS, ch.File) {
			result.AddError(fmt.Sprintf("checks[%d].file", i), "FILE_NOT_FOUND", fmt.Sprintf("check %q: file %q not found in bundle", ch.Name, ch.File))
		}
	}
}

// validateReadiness enforces the readiness rules that JSON Schema cannot express:
// the assessment-level expires (and each revision date) must be a strict
// canonical YYYY-MM-DD date, revision version/author/description must not be
// blank, readiness claim IDs must be unique, and evidence and (when present)
// description must not be whitespace-only. Shape rules (id pattern, type/status
// enum, weight range, evidence length) are enforced by the structural schema and
// are deliberately not duplicated here.
func validateReadiness(c *contract.Contract, result *ValidationResult) {
	if c.Readiness == nil {
		return
	}
	r := c.Readiness

	if !isCanonicalDate(r.Expires) {
		result.AddError(
			"readiness.expires",
			"INVALID_READINESS_EXPIRES",
			fmt.Sprintf("expires %q must be a valid YYYY-MM-DD date", r.Expires),
		)
	}

	for i, rev := range r.History {
		base := fmt.Sprintf("readiness.history[%d]", i)
		if !isCanonicalDate(rev.Date) {
			result.AddError(base+".date", "INVALID_READINESS_REVISION", "revision date must be YYYY-MM-DD")
		}
		if strings.TrimSpace(rev.Version) == "" {
			result.AddError(base+".version", "INVALID_READINESS_REVISION", "revision version must not be blank")
		}
		if strings.TrimSpace(rev.Author) == "" {
			result.AddError(base+".author", "INVALID_READINESS_REVISION", "revision author must not be blank")
		}
		if strings.TrimSpace(rev.Description) == "" {
			result.AddError(base+".description", "INVALID_READINESS_REVISION", "revision description must not be blank")
		}
	}

	seen := make(map[string]int)
	for i, claim := range r.Claims {
		base := fmt.Sprintf("readiness.claims[%d]", i)
		if prev, exists := seen[claim.ID]; exists {
			result.AddError(
				base+".id",
				"DUPLICATE_READINESS_ID",
				fmt.Sprintf("readiness claim id %q is already declared at readiness.claims[%d]", claim.ID, prev),
			)
		}
		seen[claim.ID] = i

		if strings.TrimSpace(claim.Evidence) == "" {
			result.AddError(
				base+".evidence",
				"EMPTY_READINESS_EVIDENCE",
				fmt.Sprintf("readiness claim %q has blank evidence", claim.ID),
			)
		}

		if claim.Description != "" && strings.TrimSpace(claim.Description) == "" {
			result.AddError(
				base+".description",
				"EMPTY_READINESS_DESCRIPTION",
				fmt.Sprintf("readiness claim %q has a blank description", claim.ID),
			)
		}
	}
}

// isCanonicalDate reports whether s is a valid date in the strict canonical
// YYYY-MM-DD layout (rejecting non-canonical inputs like "2026-1-1").
func isCanonicalDate(s string) bool {
	t, err := time.Parse(readinessDateLayout, s)
	return err == nil && t.Format(readinessDateLayout) == s
}

func validateSemver(version, field, code string, result *ValidationResult) {
	if _, err := semver.Parse(version, semver.Lenient); err != nil { // D1: validation stays lenient
		result.AddError(field, code, fmt.Sprintf("%q is not valid semver: %v", version, err))
	}
}

func validateOCIRef(ref, field, code string, result *ValidationResult) {
	if _, err := contract.ParseOCIReference(ref); err != nil {
		result.AddError(field, code, fmt.Sprintf("invalid OCI reference %q: %v", ref, err))
	}
}

// duplicateNames maps each declaration kind to the list it is declared in, the
// code a repeat is reported under and the noun its message uses.
var duplicateNames = map[string]struct{ field, code, noun string }{
	contract.DeclarationKindInterface:  {"interfaces", "DUPLICATE_INTERFACE_NAME", "interface"},
	contract.ReferenceKindConfig:       {"configurations", "DUPLICATE_CONFIGURATION_NAME", "configuration"},
	contract.ReferenceKindPolicy:       {"policies", "DUPLICATE_POLICY_NAME", "policy"},
	contract.DeclarationKindDependency: {"dependencies", "DUPLICATE_DEPENDENCY_NAME", "dependency"},
}

// validateNamesUnique reports the names of kind the contract declares more
// than once. The rule itself lives on the contract
// (contract.DuplicateDeclarations), because `pacto lock` enforces it without
// running validation. Reporting it is this layer's half.
func validateNamesUnique(c *contract.Contract, kind string, result *ValidationResult) {
	t := duplicateNames[kind]
	for _, d := range c.DuplicateDeclarations() {
		if d.Kind != kind {
			continue
		}
		result.AddError(
			fmt.Sprintf("%s[%d].name", t.field, d.Index),
			t.code,
			fmt.Sprintf("%s name %q is already declared at %s[%d]", t.noun, d.Name, t.field, d.First),
		)
	}
}

func validateServiceVersion(c *contract.Contract, result *ValidationResult) {
	if c.Service.Version == "" {
		return // not declared: only 2.5 schemas allow it, and publishing requires it
	}
	validateSemver(c.Service.Version, "service.version", "INVALID_SEMVER", result)
}

// validateCapabilities validates the capability rules JSON Schema cannot express:
// the binding must name a declared interface, the binding path must be SSRF-safe,
// an extension ref must be namespaced and assertion keys must be unique. Shape
// rules (type enum, ref presence and minLength, binding/ref exclusivity) belong to
// the structural schema and are deliberately not duplicated here — layer 1
// short-circuits layer 2, so a copy here could never fire.
func validateCapabilities(c *contract.Contract, result *ValidationResult) {
	declaredIfaces := make(map[string]bool, len(c.Interfaces))
	for _, iface := range c.Interfaces {
		declaredIfaces[iface.Name] = true
	}
	seen := make(map[string]int)
	for i, cap := range c.Capabilities {
		if cap.Binding != nil {
			if cap.Binding.Interface != "" && !declaredIfaces[cap.Binding.Interface] {
				result.AddError(
					fmt.Sprintf("capabilities[%d].binding.interface", i),
					"CAPABILITY_INTERFACE_UNKNOWN",
					fmt.Sprintf("capability binding references interface %q, which is not declared in interfaces[]", cap.Binding.Interface),
				)
			}
			if cap.Binding.Path != "" && !contract.ValidCapabilityPath(cap.Binding.Path) {
				result.AddError(
					fmt.Sprintf("capabilities[%d].binding.path", i),
					"CAPABILITY_PATH_INVALID",
					fmt.Sprintf("capability binding path %q must start with a single '/' and contain no scheme, host, userinfo or fragment", cap.Binding.Path),
				)
			}
		}
		if cap.Type == "extension" && !contract.NamespacedRef(cap.Ref) {
			result.AddError(
				fmt.Sprintf("capabilities[%d].ref", i),
				"CAPABILITY_REF_INVALID",
				fmt.Sprintf("extension capability ref %q must be namespaced (e.g. example.com/custom)", cap.Ref),
			)
		}
		// Uniqueness on the canonical assertion key (standard type OR extension ref) — one rule covering
		// duplicate standard types, duplicate extension refs and any cross-collision.
		key := cap.AssertionKey()
		if prev, exists := seen[key]; exists {
			result.AddError(
				fmt.Sprintf("capabilities[%d]", i),
				"DUPLICATE_CAPABILITY",
				fmt.Sprintf("duplicate capability assertion %q (already declared at capabilities[%d])", key, prev),
			)
		}
		seen[key] = i
	}
}

// missingFile reports whether a bundle-relative ref fails to resolve to a
// readable file. A directory satisfies fs.Stat but is not a spec or a schema,
// and nothing downstream can read one — pack would ship a bundle whose declared
// file does not exist.
func missingFile(bundleFS fs.FS, path string) bool {
	info, err := fs.Stat(bundleFS, path)
	return err != nil || info.IsDir()
}

func validateInterfaceFiles(c *contract.Contract, bundleFS fs.FS, result *ValidationResult) {
	if bundleFS == nil {
		return
	}
	for i, iface := range c.Interfaces {
		if iface.Ref == "" {
			continue
		}
		if missingFile(bundleFS, iface.Ref) {
			result.AddError(
				fmt.Sprintf("interfaces[%d].ref", i),
				"FILE_NOT_FOUND",
				fmt.Sprintf("interface spec file %q not found in bundle", iface.Ref),
			)
		}
	}
}

func validateConfigFiles(c *contract.Contract, bundleFS fs.FS, result *ValidationResult) {
	if bundleFS == nil {
		return
	}

	for i, cfg := range c.Configurations {
		if cfg.Schema == "" {
			continue
		}
		fieldPath := fmt.Sprintf("configurations[%d].schema", i)
		if missingFile(bundleFS, cfg.Schema) {
			result.AddError(
				fieldPath,
				"FILE_NOT_FOUND",
				fmt.Sprintf("configuration schema file %q not found in bundle", cfg.Schema),
			)
		}
	}
}

// validateEnvironmentFiles checks that environment names are unique, that
// each environment's file is a path in the bundle that exists and that an
// expiry is an RFC 3339 time on a temporary environment. What the file holds
// is the environments stage's to check.
func validateEnvironmentFiles(c *contract.Contract, bundleFS fs.FS, result *ValidationResult) {
	seen := make(map[string]int)
	for i, env := range c.Environments {
		if prev, exists := seen[env.Name]; exists {
			result.AddError(fmt.Sprintf("environments[%d].name", i), "DUPLICATE_ENVIRONMENT_NAME",
				fmt.Sprintf("environment name %q is already declared at environments[%d]", env.Name, prev))
		}
		seen[env.Name] = i
		path := fmt.Sprintf("environments[%d].file", i)
		switch {
		case env.File == "": // 2.6: no values of its own; before 2.6 the schema already refused it
		case !fs.ValidPath(env.File):
			result.AddError(path, "FILE_NOT_FOUND", fmt.Sprintf(
				"environment file %q is not a path in the bundle: write it from the bundle root with no leading / or ./ and no .., such as environments/staging.yaml", env.File))
		case bundleFS != nil && missingFile(bundleFS, env.File):
			result.AddError(path, "FILE_NOT_FOUND", fmt.Sprintf("environment file %q not found in bundle", env.File))
		}
		checkEnvironmentLifetime(i, env, result)
	}
}

// checkEnvironmentLifetime checks that an environment's expires is an RFC
// 3339 time and that only a temporary environment has one.
func checkEnvironmentLifetime(i int, env contract.Environment, result *ValidationResult) {
	if env.Expires == "" {
		return
	}
	path := fmt.Sprintf("environments[%d].expires", i)
	if env.Lifetime != contract.EnvironmentTemporary {
		result.AddError(path, string(finding.CodeEnvironmentExpiresNotTemporary), "expires needs lifetime: temporary; a persistent or undeclared lifetime has no end")
		return
	}
	if _, ok := env.ExpiresAt(); !ok {
		result.AddError(path, string(finding.CodeInvalidEnvironmentExpires), fmt.Sprintf("expires %q must be an RFC 3339 time such as 2026-11-20T00:00:00Z", env.Expires))
	}
}

func validateConfigRef(c *contract.Contract, result *ValidationResult) {
	for i, cfg := range c.Configurations {
		if cfg.Ref == "" {
			continue
		}
		fieldPath := fmt.Sprintf("configurations[%d].ref", i)
		parsed := graph.ParseDependencyRef(cfg.Ref)
		if parsed.IsOCI() {
			validateOCIRef(parsed.Location, fieldPath, "INVALID_CONFIG_REF", result)
		}
	}
}

func validatePolicyFields(c *contract.Contract, bundleFS fs.FS, result *ValidationResult) {
	for i, pol := range c.Policies {
		if pol.Schema != "" && bundleFS != nil {
			if missingFile(bundleFS, pol.Schema) {
				result.AddError(
					fmt.Sprintf("policies[%d].schema", i),
					"FILE_NOT_FOUND",
					fmt.Sprintf("policy schema file %q not found in bundle", pol.Schema),
				)
			}
		}
		if pol.Ref != "" {
			parsed := graph.ParseDependencyRef(pol.Ref)
			if parsed.IsOCI() {
				validateOCIRef(parsed.Location, fmt.Sprintf("policies[%d].ref", i), "INVALID_POLICY_REF", result)
			}
		}
	}
}

// validateDependencyForm enforces a name (declared or derived from ref) and the
// shapes a dependency takes: a ref to its contract with a compatibility range;
// from pactoVersion 2.5 a name alone, which Pacto resolves in the consumer's
// domain, with an optional range; or, for a dependency this Pacto system does
// not deliver and nobody wrote a contract for, external: true with the
// free-text version it runs against. It reports false when the shape is
// wrong, so the ref and range checks do not pile on.
func validateDependencyForm(c *contract.Contract, i int, dep contract.Dependency, result *ValidationResult) bool {
	base := fmt.Sprintf("dependencies[%d]", i)
	if dep.Name == "" {
		result.AddError(base+".name", string(finding.CodeDependencyNameRequired), "a dependency needs a name, or a ref Pacto derives the name from: set name, or set ref to its contract")
		return false
	}
	if !validateDependencyIdentity(base, dep, result) {
		return false
	}
	switch {
	case dep.Ref == "" && !dep.External:
		return byNameForm(c, base, dep, result)
	case dep.Ref == "" && dep.Version == "":
		result.AddError(base+".version", "EXTERNAL_VERSION_REQUIRED", fmt.Sprintf("external dependency %q has no ref, so it needs a version: write the version you run against, for example version: \"2025-01\"", dep.Name))
	case dep.Ref == "" && dep.Compatibility != "":
		result.AddError(base+".compatibility", "COMPATIBILITY_WITHOUT_REF", fmt.Sprintf("dependency %q has a compatibility range but no ref to compare it with: add the ref of its contract, or drop compatibility and keep version", dep.Name))
	case dep.Ref != "" && dep.Version != "":
		result.AddError(base+".version", "VERSION_WITH_REF", fmt.Sprintf("dependency %q has a ref, so Pacto reads its version from its contract: drop version and say which versions work in compatibility", dep.Name))
	default:
		return true
	}
	return false
}

// validateDependencyIdentity checks a dependency's identity: a spiffe:// one
// names the workload of a service with a contract, any other one an external
// system with no contract. It reports false when it is wrong.
func validateDependencyIdentity(base string, dep contract.Dependency, result *ValidationResult) bool {
	workload := isWorkloadIdentity(dep.Identity)
	switch {
	case dep.Identity == "":
		return true
	case workload && (dep.Ref == "" || dep.External):
		result.AddError(base+".identity", "INVALID_WORKLOAD_IDENTITY", fmt.Sprintf("dependency %q: a spiffe:// identity names the workload of a service with a contract: set ref to its contract, or drop identity", dep.Name))
	case workload && workloadIdentityErr(dep.Identity) != nil:
		result.AddError(base+".identity", "INVALID_WORKLOAD_IDENTITY", fmt.Sprintf("dependency %q: %v", dep.Name, workloadIdentityErr(dep.Identity)))
	case workload:
		return true
	case !dep.External || dep.Ref != "":
		result.AddError(base+".identity", "IDENTITY_WITHOUT_EXTERNAL", fmt.Sprintf("dependency %q: identity names an external system with no contract: set external: true and drop ref, or drop identity", dep.Name))
	case identityErr(dep.Identity) != nil:
		result.AddError(base+".identity", "INVALID_EXTERNAL_IDENTITY", fmt.Sprintf("dependency %q: %v", dep.Name, identityErr(dep.Identity)))
	default:
		return true
	}
	return false
}

// validateServiceExternal refuses a service.external the schema pattern
// admits but that is no canonical external identity, such as the reserved
// other-egress.
func validateServiceExternal(c *contract.Contract, result *ValidationResult) {
	if c.Service.External == "" {
		return
	}
	if err := identityErr(c.Service.External); err != nil {
		result.AddError("service.external", "INVALID_EXTERNAL_IDENTITY", fmt.Sprintf("service.external: %v", err))
	}
}

// identityErr is why id is not a canonical external identity, or nil.
// isWorkloadIdentity reports whether a dependency's identity is a SPIFFE ID
// (pactoVersion 2.6): the workload identity the provider presents, on a
// dependency with a ref, where any other identity names an external system.
func isWorkloadIdentity(id string) bool { return strings.HasPrefix(id, "spiffe://") }

// workloadIdentityErr reports why id is no SPIFFE ID: spiffe://, a lower-case
// trust domain and a path, with no port, user, query or fragment.
func workloadIdentityErr(id string) error {
	u, err := url.Parse(id)
	if err != nil || u.Host == "" || u.Host != strings.ToLower(u.Host) || u.User != nil || u.Port() != "" ||
		u.RawQuery != "" || u.Fragment != "" || len(u.Path) < 2 || strings.Contains(u.Path, "//") || strings.HasSuffix(u.Path, "/") {
		return fmt.Errorf("%q is not a SPIFFE ID: write spiffe://<trust domain>/<path>, for example spiffe://acme.io/ns/payments/sa/ledger", id)
	}
	return nil
}

func identityErr(id string) error {
	_, err := externalid.Parse(id)
	return err
}

func validateDependencyRefs(c *contract.Contract, result *ValidationResult) {
	for i, dep := range c.Dependencies {
		if !validateDependencyForm(c, i, dep, result) {
			continue
		}
		if dep.Ref == "" {
			if !dep.External { // by name: a range is optional, a bad one an error
				checkCompatibility(i, dep, result)
			}
			continue
		}
		parsed := graph.ParseDependencyRef(dep.Ref)

		if parsed.IsOCI() {
			field := fmt.Sprintf("dependencies[%d].ref", i)
			ref, err := contract.ParseOCIReference(parsed.Location)
			if err != nil {
				result.AddError(field, "INVALID_OCI_REF", fmt.Sprintf("invalid OCI reference %q: %v", dep.Ref, err))
				continue
			}

			if ref.Digest == "" && ref.Tag != "" {
				result.AddWarning(field, "TAG_NOT_DIGEST",
					fmt.Sprintf("dependency %q uses a tag instead of a digest; digest pinning is recommended", dep.Ref))
			}
		}

		if dep.Compatibility == "" {
			result.AddError(
				fmt.Sprintf("dependencies[%d].compatibility", i),
				"EMPTY_COMPATIBILITY",
				fmt.Sprintf("dependency %q has a ref, so it needs compatibility: the versions that work, for example ^2.0.0", dep.Name),
			)
			continue
		}
		checkCompatibility(i, dep, result)
	}
}

// checkCompatibility reports a compatibility that reads as a range but does
// not parse. compatibility: unknown says the versions that work are not known
// yet: valid, and never counted as compatible.
func checkCompatibility(i int, dep contract.Dependency, result *ValidationResult) {
	if _, err := contract.ParseRange(dep.Compatibility); err != nil && contract.IsRange(dep.Compatibility) {
		result.AddError(
			fmt.Sprintf("dependencies[%d].compatibility", i),
			"INVALID_COMPATIBILITY",
			fmt.Sprintf("invalid compatibility range %q: %v", dep.Compatibility, err),
		)
	}
}

func validateConfigValues(c *contract.Contract, bundleFS fs.FS, result *ValidationResult) {
	for i, cfg := range c.Configurations {
		if len(cfg.Values) == 0 {
			continue
		}
		fieldPath := fmt.Sprintf("configurations[%d].values", i)
		validateSingleConfigValues(cfg, fieldPath, bundleFS, result)
	}
}

// validateSingleConfigValues validates a single config's values against its schema.
func validateSingleConfigValues(cfg contract.Configuration, fieldPath string, bundleFS fs.FS, result *ValidationResult) {
	if cfg.Schema == "" && cfg.Ref == "" {
		result.AddError(
			fieldPath,
			"VALUES_WITHOUT_SCHEMA",
			"configuration values require a configuration schema to validate against",
		)
		return
	}
	if cfg.Ref != "" {
		// A ref configuration's values are checked in the configuration-refs stage against the resolved schema.
		return
	}
	if bundleFS == nil {
		return
	}
	schemaData, err := fs.ReadFile(bundleFS, cfg.Schema)
	if err != nil {
		// File-not-found is already caught by validateConfigFiles; skip here.
		return
	}

	schema, err := compileConfigSchema(schemaData)
	if err != nil {
		// Schema compilation errors are already caught by validateConfigSchemaContent.
		return
	}

	// Round-trip through JSON to normalize types (e.g. YAML int → JSON float64).
	valuesJSON, _ := json.Marshal(cfg.Values)
	var valuesGeneric any
	json.Unmarshal(valuesJSON, &valuesGeneric) //nolint:errcheck // round-trip of valid data

	if err := schema.Validate(valuesGeneric); err != nil {
		result.AddError(
			fieldPath,
			"CONFIG_VALUES_VALIDATION_FAILED",
			fmt.Sprintf("configuration values do not match schema: %v", err),
		)
	}
}

// contentSchemaCache holds compiled schemas keyed by the SHA-256 of their
// bytes: a fleet build compiles every revision's config schema in more than
// one layer, and many revisions share the same schema. A compiled schema is
// immutable, so sharing one across validations is safe.
// ponytail: the whole map is dropped when full, an LRU if a fleet ever holds more distinct schemas than the cap.
var contentSchemaCache = struct {
	sync.Mutex
	m map[[sha256.Size]byte]*jsonschema.Schema
}{m: map[[sha256.Size]byte]*jsonschema.Schema{}}

// compileConfigSchema parses and compiles a JSON Schema from raw bytes, once
// per distinct content.
func compileConfigSchema(data []byte) (*jsonschema.Schema, error) {
	key := sha256.Sum256(data)
	contentSchemaCache.Lock()
	cached, ok := contentSchemaCache.m[key]
	contentSchemaCache.Unlock()
	if ok {
		return cached, nil
	}
	compiler := jsonschema.NewCompiler()
	var schemaDoc any
	if err := json.Unmarshal(data, &schemaDoc); err != nil {
		return nil, fmt.Errorf("failed to parse: %w", err)
	}
	compiler.AddResource("mem:///config-schema.json", schemaDoc) //nolint:errcheck // AddResource does not fail for valid JSON
	compiled, err := compiler.Compile("mem:///config-schema.json")
	if err != nil {
		return nil, err
	}
	contentSchemaCache.Lock()
	if len(contentSchemaCache.m) >= schemaCacheSize {
		clear(contentSchemaCache.m)
	}
	contentSchemaCache.m[key] = compiled
	contentSchemaCache.Unlock()
	return compiled, nil
}

// isYAMLFile reports whether the file path has a YAML extension.
func isYAMLFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".yaml" || ext == ".yml"
}

// yamlSpecErrs and jsonSpecErrs remember whether each distinct spec file
// decodes: a fleet's revisions of one service usually carry the same spec.
var yamlSpecErrs, jsonSpecErrs decodememo.Memo[error]

func validateInterfaceFileContent(c *contract.Contract, bundleFS fs.FS, result *ValidationResult) {
	if bundleFS == nil {
		return
	}
	for i, iface := range c.Interfaces {
		if iface.Ref == "" {
			continue
		}
		data, err := fs.ReadFile(bundleFS, iface.Ref)
		if err != nil {
			// File-not-found is already caught by validateInterfaceFiles.
			continue
		}
		// Only structured specs are parseable here; a grpc .proto ref carries no
		// format this layer can check, so it is skipped rather than failed.
		var parsed any
		var perr error
		format := "YAML"
		switch {
		case isYAMLFile(iface.Ref):
			perr = yamlSpecErrs.Do(data, func() error { return yaml.Unmarshal(data, &parsed) })
		case strings.EqualFold(filepath.Ext(iface.Ref), ".json"):
			format = "JSON"
			perr = jsonSpecErrs.Do(data, func() error { return json.Unmarshal(data, &parsed) })
		default:
			continue
		}
		if perr != nil {
			result.AddError(
				fmt.Sprintf("interfaces[%d].ref", i),
				"INVALID_INTERFACE_SPEC",
				fmt.Sprintf("interface spec file %q is not valid %s: %v", iface.Ref, format, perr),
			)
		}
	}
}

// validateJSONSchemaFile reads a JSON file from the bundle, validates it is
// valid JSON, and compiles it as a JSON Schema. It reports errors at the given
// field path using the given error codes.
func validateJSONSchemaFile(bundleFS fs.FS, path, field, invalidJSONCode, invalidSchemaCode string, result *ValidationResult) {
	if bundleFS == nil || path == "" {
		return
	}
	data, err := fs.ReadFile(bundleFS, path)
	if err != nil {
		// File-not-found is already caught by other validators.
		return
	}
	if !json.Valid(data) {
		result.AddError(field, invalidJSONCode,
			fmt.Sprintf("file %q is not valid JSON", path))
		return
	}
	if _, err := compileConfigSchema(data); err != nil {
		result.AddError(field, invalidSchemaCode,
			fmt.Sprintf("file %q is not a valid JSON Schema: %v", path, err))
	}
}

func validateConfigSchemaContent(c *contract.Contract, bundleFS fs.FS, result *ValidationResult) {
	for i, cfg := range c.Configurations {
		if cfg.Schema == "" {
			continue
		}
		fieldPath := fmt.Sprintf("configurations[%d].schema", i)
		if c.Service.Offering != "" && bundleFS != nil && !validateOfferingBounds(bundleFS, cfg.Schema, fieldPath, result) {
			continue
		}
		validateJSONSchemaFile(bundleFS, cfg.Schema,
			fieldPath, "INVALID_CONFIG_JSON", "INVALID_CONFIG_SCHEMA", result)
	}
}

func validatePolicySchemaContent(c *contract.Contract, bundleFS fs.FS, result *ValidationResult) {
	for i, pol := range c.Policies {
		if pol.Schema == "" {
			continue
		}
		validateJSONSchemaFile(bundleFS, pol.Schema,
			fmt.Sprintf("policies[%d].schema", i), "INVALID_POLICY_JSON", "INVALID_POLICY_SCHEMA", result)
	}
}

func validateStatePersistenceInvariants(c *contract.Contract, result *ValidationResult) {
	if c.State == nil {
		return
	}
	// Invariant: stateless services must use ephemeral durability.
	if c.State.Type == contract.StateStateless &&
		c.State.Persistence.Durability == contract.DurabilityPersistent {
		result.AddError(
			"state.persistence.durability",
			"STATELESS_PERSISTENT_CONFLICT",
			"stateless services must use ephemeral durability; persistent durability requires stateful or hybrid",
		)
	}
}
