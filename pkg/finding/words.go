package finding

import (
	"strings"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// Words is how a person reads a code: one plain sentence of what it means
// (Say) and the one fix (Fix). This file is the one place a finding code
// becomes words: the registry carries them (Registry), an attention item
// takes its sentence and fix from them (CaseWords), and the CLI, the MCP
// tools and the dashboard all read those, so no surface keeps a map of its
// own. A code that is also a refusal code reads as the refusal catalog
// words it (refusal.Lookup).
type Words struct {
	Say string `json:"say"`
	Fix string `json:"fix"`
}

// WordsOf is the words for code; ok is false for a code nobody worded.
func WordsOf(code Code) (Words, bool) {
	if w, ok := words[code]; ok {
		return w, true
	}
	if rc, ok := refusal.Parse(string(code)); ok {
		if e, _ := refusal.Lookup(rc); e.Meaning != "" && e.Next != "" {
			return Words{Say: sentence(e.Meaning), Fix: sentence(e.Next)}, true
		}
	}
	return Words{}, false
}

// CaseWords is the words for an attention item: code, in the case its
// summary names when one code covers more than one, about service ({service}
// reads as its name). ok is false when no case of code is worded.
func CaseWords(code, summary, service string) (Words, bool) {
	w, ok := cases[code+"|"+summary]
	if !ok {
		return Words{}, false
	}
	r := strings.NewReplacer("{service}", service)
	return Words{Say: r.Replace(w.Say), Fix: r.Replace(w.Fix)}, true
}

// sentence is s capitalised with a full stop.
func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.ToUpper(s[:1]) + s[1:]
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

// cases are the attention codes whose cases read differently, keyed by code
// and the item's summary.
var cases = map[string]Words{
	"PROVISIONING_NONCONFORMANT|Workload does not read its connection Secret": {
		Say: "The resource is ready, and no workload of {service} reads its connection Secret yet: the version that runs does not use it.",
		Fix: "Deliver the version of {service} that uses the resource, or map the keys of its Secret in the service builder.",
	},
	"PROVISIONING_NONCONFORMANT|Resource differs from its request": {
		Say: "The resource differs from what {service} asked for.",
		Fix: "Change the request in the service builder to what runs, or ask the platform team to bring the resource back to it.",
	},
}

// words are the registry codes that are not refusal codes, each in one
// sentence and one fix.
var words = map[Code]Words{
	CodeUnsupportedPactoVersion:        {"The contract declares a pactoVersion this Pacto does not read.", "Set pactoVersion to a version this Pacto supports, or upgrade Pacto."},
	CodeNeedsPacto21:                   {"The contract uses a field that needs pactoVersion 2.1 or later.", "Raise pactoVersion with pacto upgrade, or remove the field."},
	CodeNeedsPacto22:                   {"The contract uses a field that needs pactoVersion 2.2 or later.", "Raise pactoVersion with pacto upgrade, or remove the field."},
	CodeNeedsPacto23:                   {"The contract declares environments, which need pactoVersion 2.3 or later.", "Raise pactoVersion with pacto upgrade, or remove the environments."},
	CodeNeedsPacto24:                   {"The contract uses a field that needs pactoVersion 2.4 or later.", "Raise pactoVersion with pacto upgrade, or remove the field."},
	CodeNeedsPacto25:                   {"The contract uses a field that needs pactoVersion 2.5 or later.", "Raise pactoVersion with pacto upgrade, or remove the field."},
	CodeContractBehind:                 {"The contract declares a pactoVersion older than the current one.", "Run pacto upgrade to move the contract to the current pactoVersion."},
	CodePublishNeedsServiceName:        {"The contract declares no service.name, so it cannot be packed or published.", "Set service.name in the contract."},
	CodePublishNeedsServiceVersion:     {"The contract declares no service.version, so it cannot be packed or published.", "Set service.version in the contract."},
	CodeSchemaError:                    {"Pacto could not check the contract against its schema.", "Fix the contract so it parses, then run pacto check again."},
	CodeSchemaViolation:                {"The contract does not match the contract schema.", "Change the field the finding names to what the schema allows."},
	CodeYamlParseError:                 {"The contract is not valid YAML.", "Fix the YAML at the line the finding names."},
	CodeInvalidSemver:                  {"A version in the contract is not a semantic version.", "Write the version as MAJOR.MINOR.PATCH."},
	CodeInvalidConfigRef:               {"A configuration ref is not a reference Pacto can read.", "Write the ref as an OCI reference to a published contract."},
	CodeInvalidPolicyRef:               {"A policy ref is not a reference Pacto can read.", "Write the ref as an OCI reference to a published contract."},
	CodeInvalidOciRef:                  {"A reference in the contract is not a valid OCI reference.", "Write it as registry/repository:tag or with a digest."},
	CodeTagNotDigest:                   {"A reference names a tag, which can move, rather than a digest.", "Pin the reference by its digest."},
	CodePublishBuildDeprecated:         {"An artifact declares build, which pacto ci now detects on its own.", "Remove publish.artifacts[].build from the contract."},
	CodeDuplicateInterfaceName:         {"Two interfaces share a name.", "Give each interface its own name."},
	CodeDuplicateConfigurationName:     {"Two configurations share a name.", "Give each configuration its own name."},
	CodeDuplicatePolicyName:            {"Two policies share a name.", "Give each policy its own name."},
	CodeDuplicateDependencyName:        {"Two dependencies share a name.", "Give each dependency its own name."},
	CodeDuplicateTemplatePlugin:        {"The template names the same plugin twice.", "List each plugin once."},
	CodeDuplicateTemplateSkeleton:      {"The template names the same skeleton twice.", "List each skeleton once."},
	CodeDuplicatePartName:              {"The composed offering names the same part twice.", "Give each part its own name."},
	CodeInvalidOriginRef:               {"service.origin is not a reference Pacto can read.", "Write service.origin as the OCI reference of the golden path."},
	CodeEmptyCompatibility:             {"A dependency declares an empty compatibility range.", "Write the range of versions the service accepts, such as ^1.2.0."},
	CodeDependencyNameRequired:         {"A dependency has neither a name nor a ref to take one from.", "Give the dependency a name or a ref."},
	CodeInvalidCompatibility:           {"A compatibility range does not parse.", "Write the range as a semantic version range, such as ^1.2.0."},
	CodeValuesWithoutSchema:            {"A configuration sets values but declares no schema to check them against.", "Add a schema to the configuration, or remove its values."},
	CodeConfigValuesValidationFailed:   {"A configuration's values do not match its schema.", "Change the values the finding names to what the schema allows."},
	CodeInvalidInterfaceSpec:           {"An interface file is not a valid specification.", "Fix the interface file the finding names."},
	CodeInvalidConfigJson:              {"A configuration file is not valid JSON.", "Fix the JSON of the file the finding names."},
	CodeInvalidConfigSchema:            {"A configuration schema is not a valid JSON Schema.", "Fix the schema the finding names."},
	CodeInvalidPolicyJson:              {"A policy file is not valid JSON.", "Fix the JSON of the file the finding names."},
	CodeInvalidPolicySchema:            {"A policy schema is not a valid JSON Schema.", "Fix the schema the finding names."},
	CodeFileNotFound:                   {"The contract names a file the bundle does not hold.", "Add the file to the bundle, or fix the path."},
	CodeStatelessPersistent:            {"The service says it is stateless and declares persistent storage.", "Declare the state the service keeps, or remove the persistent storage."},
	CodeInvalidReadinessExpires:        {"readiness.expires is not a date Pacto reads.", "Write readiness.expires as YYYY-MM-DD."},
	CodeDuplicateBreakConsumer:         {"A consumer is named in two breaks entries.", "Name each consumer in one breaks entry."},
	CodeBreakNamesSelf:                 {"A break names the service itself as a consumer.", "Remove the service from its own breaks."},
	CodeInvalidBreakExpires:            {"A breaks[].expires is not a date Pacto reads.", "Write it as YYYY-MM-DD."},
	CodeInvalidReadinessRevision:       {"A readiness entry names a revision Pacto cannot read.", "Name the revision the readiness evidence is for."},
	CodeDuplicateReadinessId:           {"Two readiness entries share an id.", "Give each readiness entry its own id."},
	CodeEmptyReadinessEvidence:         {"A readiness entry gives no evidence.", "Add the evidence the readiness entry rests on."},
	CodeEmptyReadinessDescription:      {"A readiness entry has no description.", "Describe what the readiness entry checks."},
	CodePolicyEnforcementError:         {"Pacto could not run a policy against the contract.", "Fix the policy the finding names, then run pacto check again."},
	CodePolicyViolation:                {"The contract breaks a policy it is held to.", "Change the contract to meet the policy the finding names."},
	CodePolicyRefNotEnforced:           {"No resolver is set, so a policy ref is not checked.", "Run the check with a registry so Pacto reads the policy."},
	CodePolicyRefUnresolved:            {"A policy ref cannot be resolved.", "Fix the ref, or publish the contract it names."},
	CodePolicyRefCycle:                 {"Policy refs form a cycle.", "Remove one of the refs in the cycle."},
	CodeConfigRefUnresolved:            {"A configuration ref something depends on cannot be resolved.", "Fix the ref, or publish the contract it names."},
	CodeConfigRefUnverified:            {"A configuration ref could not be resolved, so its values stay unchecked.", "Make the registry readable, or fix the ref, then check again."},
	CodeConfigRefNotEnforced:           {"No resolver is set, so the values of a configuration ref are not checked.", "Run the check with a registry so Pacto reads the referenced contract."},
	CodeConfigRefAmbiguous:             {"The referenced contract declares several configurations and no selector names one.", "Add a selector that names the configuration."},
	CodeConfigRefUnknownConfig:         {"The selector names no configuration of the referenced contract.", "Name a configuration the referenced contract declares."},
	CodeConfigRefCycle:                 {"Configuration refs form a cycle.", "Remove one of the refs in the cycle."},
	CodeConfigRefVersionOutsideRange:   {"The referenced revision is outside the range of a dependency on the same repository.", "Reference a revision inside the range, or widen the range."},
	CodeCapabilityRefInvalid:           {"A capability ref is not valid.", "Fix the capability ref the finding names."},
	CodeDuplicateCapability:            {"Two capabilities share a name.", "Give each capability its own name."},
	CodeDuplicateEnvironmentName:       {"Two environments share a name.", "Give each environment its own name."},
	CodeBindingsInvalid:                {"bindings.yaml binds what the contract does not declare, or binds it in a way Pacto cannot read.", "Bind only what the contract declares, as the finding says."},
	CodeInvalidEnvironmentExpires:      {"An environment's expires is not an RFC 3339 time.", "Write expires as an RFC 3339 time."},
	CodeEnvironmentExpiresNotTemporary: {"An environment sets expires and its lifetime is not temporary.", "Make the environment temporary, or remove expires."},
	CodeEnvironmentUnknownConfig:       {"An environment file names a configuration the contract does not declare.", "Name a configuration the contract declares."},
	CodeEnvironmentValuesInvalid:       {"An environment's values do not match the configuration schema.", "Change the values the finding names to what the schema allows."},
	CodeEnvironmentValuesMissing:       {"An environment leaves out a required configuration, and its defaults fail the schema.", "Set the configuration's values for the environment."},
	CodeEnvironmentValuesUnverified:    {"The bundle holds no schema to check an environment's values against.", "Add the configuration's schema file to the bundle."},
	CodeInferredRecordInvalid:          {"pacto.inferred.yaml is malformed, or cites a file the bundle lacks or holds with another digest.", "Infer the contract again, or fix the record."},
	CodeDeclarationRangeNotAccepted:    {"pacto.yaml declares a range the record only proposed and the declaration did not accept.", "Accept the range, or remove it from pacto.yaml."},
	CodeDeclarationAcceptedMismatch:    {"A range the declaration accepted is not the compatibility pacto.yaml declares.", "Make pacto.yaml declare the accepted range."},
	CodeDeclarationExternalMismatch:    {"A declaration claims an external system the contract's service.external does not name.", "Name the external system in service.external."},
	CodeDeclarationOfferingMismatch:    {"A declaration accepts an inferred offering the contract's service.offering does not name.", "Name the offering in service.offering."},
	CodeCarriedFieldNotDeclared:        {"The record says a field was carried from a registry declaration, and pacto.yaml does not declare it.", "Declare the field in pacto.yaml, or infer the contract again."},
	CodeParseError:                     {"pacto upgrade could not parse the contract.", "Fix the contract so it parses, then run pacto upgrade again."},
	CodeDuplicatePublishArtifact:       {"Two publish.artifacts share a name.", "Give each artifact its own name."},
	CodeDuplicateCheckName:             {"Two checks share a name.", "Give each check its own name."},
	CodePublishDeployNotManifests:      {"publish.deploy names neither a manifests nor a chart artifact.", "Point publish.deploy at a manifests or chart artifact."},
	CodePublishSBOMNotImage:            {"An SBOM is set on an artifact that is not an image.", "Set the SBOM on an image artifact."},
	CodePublishSBOMDockerfile:          {"An SBOM is set on an image built from a Dockerfile, which writes none.", "Remove the SBOM, or build the image with a builder that writes one."},
	CodePublishDockerfileNotImage:      {"The dockerfile builder is set on an artifact that is not an image.", "Use the dockerfile builder on an image artifact."},
	CodeInvalidMCPTools:                {"An mcp interface file is not a tool list.", "Write the file as a list of MCP tools."},
	CodeInvalidInterfaceLifecycle:      {"An interface lifecycle has a malformed or reversed date.", "Write the dates as YYYY-MM-DD, deprecated before sunset."},
	CodeInterfaceSuccessorUnknown:      {"An interface successor names no other interface nor an absolute URL.", "Name another interface of the contract, or an absolute URL."},
	CodeInvalidServiceLifecycle:        {"service.lifecycle has a malformed or reversed date.", "Write the dates as YYYY-MM-DD, deprecated before sunset."},
	CodeServiceSuccessorInvalid:        {"A service successor is not an absolute URL.", "Write the successor as an absolute URL."},
	CodeDependencyInterfaceDeprecated:  {"A dependency deprecates an interface the service uses.", "Move to the interface's successor before its sunset."},
	CodeDependencyInterfaceSunset:      {"An interface the service uses reached its sunset.", "Move to the interface's successor."},
	CodeDependencyServiceDeprecated:    {"A dependency deprecates its service.", "Move to the service's successor before its sunset."},
	CodeDependencyServiceSunset:        {"A service the service depends on reached its sunset.", "Move to the service's successor."},
	CodeVersionWithRef:                 {"A dependency with a ref also writes a version.", "Remove the version: the ref names it."},
	CodeVersionWithoutRef:              {"A dependency resolved by name writes a version.", "Write a compatibility range, or add a ref."},
	CodeCompatibilityWithoutRef:        {"A compatibility range has no ref to compare it with.", "Add the ref of the dependency."},
	CodeDependencyRefRequired:          {"A dependency that is not external has no ref.", "Add the ref of the dependency, or mark it external."},
	CodeExternalVersionRequired:        {"An external dependency has neither a ref nor a version.", "Add the version of the external system."},
	CodeIdentityWithoutExternal:        {"A dependency identity is set on a dependency that is not external.", "Mark the dependency external, or remove the identity."},
	CodeInvalidExternalIdentity:        {"An external system identity does not parse.", "Write the identity as the finding says."},
	CodeInvalidWorkloadIdentity:        {"A dependency identity is no SPIFFE ID, or has no ref.", "Write the identity as a SPIFFE ID, with the dependency's ref."},
	CodeEnvironmentExpired:             {"A temporary environment is past its expires.", "Remove the environment, or move expires forward."},
	CodeWorkloadMismatch:               {"The workload that runs differs from the one the contract declares.", "Deliver the declared workload, or change the contract to what runs."},
	CodePersistenceMismatch:            {"The storage that runs differs from what the contract declares.", "Deliver the declared storage, or change the contract to what runs."},
	CodeDependencyUnreachable:          {"A declared dependency cannot be reached from the workload.", "Check the dependency runs and the network allows the call."},
	CodeCapabilityAbsent:               {"A declared capability is absent from what runs.", "Deliver the capability, or remove it from the contract."},
	CodeInterfaceAbsent:                {"A declared interface is absent from what runs.", "Deliver the interface, or remove it from the contract."},
	CodeConfigurationAbsent:            {"A declared configuration is absent from what runs.", "Deliver the configuration, or remove it from the contract."},
	CodeConfigurationMismatch:          {"A configuration that runs differs from what the contract declares.", "Deliver the declared values, or change the contract to what runs."},
	CodeInterfaceProtocolMismatch:      {"An interface answers with another protocol than its type declares.", "Change the interface type, or the protocol the workload serves."},
	CodeInterfaceVisibilityMismatch:    {"An internal interface is exposed outside the cluster.", "Stop exposing the interface, or declare it public."},
	CodeDependencyVersionMismatch:      {"The provider version that runs is outside the dependency's range.", "Deliver a provider version inside the range, or widen the range."},
	CodeDependencyUndeclared:           {"The workload calls a service its contract does not declare.", "Declare the dependency in the contract, or stop the call."},
	CodeEvidenceMissing:                {"Pacto has no evidence for a declared assertion, so it is unknown.", "Install or fix the collector that observes it."},
	CodeObservationUnsupported:         {"No collector observes this kind of assertion, so it stays unknown.", "Use a collector that observes it, or leave it unknown."},
	CodeCollectionFailed:               {"The collector failed to observe the assertion, so it is unknown.", "Check the collector's logs and permissions."},
	CodeEvidenceStale:                  {"The evidence for an assertion is too old to trust.", "Check the collector still reports."},
	CodeEvidenceInsufficient:           {"The evidence cannot settle the assertion, so it is unknown.", "Add a collector that observes it fully."},
	CodeHealthFailing:                  {"The capability's health check answers that it is not healthy.", "Open the workload's logs and fix what the health check reports."},
	CodeCapabilityInterfaceUnknown:     {"A capability binding names no declared interface.", "Name an interface the contract declares."},
	CodeCapabilityPathInvalid:          {"A capability binding path is not a safe URL path.", "Write the path as a relative URL path."},
}
