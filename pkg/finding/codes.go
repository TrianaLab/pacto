package finding

import (
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const (
	// Durable v2 codes (may occur for v2 Operational Contracts).
	CodeUnsupportedPactoVersion        Code = "UNSUPPORTED_PACTO_VERSION"
	CodeNeedsPacto21                   Code = "NEEDS_PACTO_2_1"               // a 2.0 contract uses publish, checks, an external dependency or an mcp interface
	CodeNeedsPacto22                   Code = "NEEDS_PACTO_2_2"               // an older contract uses an interface lifecycle, compatibilityEpoch or guarantees, or dependency requires
	CodeNeedsPacto23                   Code = "NEEDS_PACTO_2_3"               // an older contract declares environments
	CodeNeedsPacto24                   Code = "NEEDS_PACTO_2_4"               // an older contract declares service.domain, service.offering, service.summary, service.lifecycle, service.template or service.origin, values or a configuration selector beside a configuration ref, or an environment's lifetime, expires or owner
	CodeNeedsPacto25                   Code = "NEEDS_PACTO_2_5"               // an older contract declares compatibility: unknown, an interface port or breaks, or an artifact without build
	CodeNeedsPacto26                   Code = Code(refusal.NeedsPacto26)      // an older contract declares an environment offering, an interface, service.implements or x-pacto-owner
	CodeContractBehind                 Code = "CONTRACT_BEHIND"               // the contract declares a pactoVersion older than the current one
	CodePublishNeedsServiceName        Code = "PUBLISH_NEEDS_SERVICE_NAME"    // pack, push or publish of a contract that does not declare service.name
	CodePublishNeedsServiceVersion     Code = "PUBLISH_NEEDS_SERVICE_VERSION" // pack, push or publish of a contract that does not declare service.version
	CodeSchemaError                    Code = "SCHEMA_ERROR"
	CodeSchemaViolation                Code = "SCHEMA_VIOLATION"
	CodeYamlParseError                 Code = "YAML_PARSE_ERROR"
	CodeInvalidSemver                  Code = "INVALID_SEMVER"
	CodeInvalidConfigRef               Code = "INVALID_CONFIG_REF"
	CodeInvalidPolicyRef               Code = "INVALID_POLICY_REF"
	CodeInvalidOciRef                  Code = "INVALID_OCI_REF"
	CodeTagNotDigest                   Code = "TAG_NOT_DIGEST"
	CodePublishBuildDeprecated         Code = "PUBLISH_BUILD_DEPRECATED" // a 2.5 or later contract declares publish.artifacts[].build, which pacto ci --publish detects
	CodeDuplicateInterfaceName         Code = "DUPLICATE_INTERFACE_NAME"
	CodeDuplicateConfigurationName     Code = "DUPLICATE_CONFIGURATION_NAME"
	CodeDuplicatePolicyName            Code = "DUPLICATE_POLICY_NAME"
	CodeDuplicateDependencyName        Code = "DUPLICATE_DEPENDENCY_NAME"
	CodeDuplicateTemplatePlugin        Code = "DUPLICATE_TEMPLATE_PLUGIN"
	CodeDuplicateTemplateSkeleton      Code = "DUPLICATE_TEMPLATE_SKELETON"
	CodeDuplicatePartName              Code = "DUPLICATE_PART_NAME"
	CodeInvalidOriginRef               Code = "INVALID_ORIGIN_REF"
	CodeEmptyCompatibility             Code = "EMPTY_COMPATIBILITY"
	CodeDependencyNameRequired         Code = "DEPENDENCY_NAME_REQUIRED" // a dependency with neither a name nor a ref to derive one from
	CodeInvalidCompatibility           Code = "INVALID_COMPATIBILITY"
	CodeValuesWithoutSchema            Code = "VALUES_WITHOUT_SCHEMA"
	CodeConfigValuesValidationFailed   Code = "CONFIG_VALUES_VALIDATION_FAILED"
	CodeInvalidInterfaceSpec           Code = "INVALID_INTERFACE_SPEC"
	CodeInvalidConfigJson              Code = "INVALID_CONFIG_JSON"
	CodeInvalidConfigSchema            Code = "INVALID_CONFIG_SCHEMA"
	CodeInvalidPolicyJson              Code = "INVALID_POLICY_JSON"
	CodeInvalidPolicySchema            Code = "INVALID_POLICY_SCHEMA"
	CodeFileNotFound                   Code = "FILE_NOT_FOUND"
	CodeInvalidReadinessExpires        Code = "INVALID_READINESS_EXPIRES"
	CodeDuplicateBreakConsumer         Code = "DUPLICATE_BREAK_CONSUMER" // a consumer named in two breaks entries
	CodeBreakNamesSelf                 Code = "BREAK_NAMES_SELF"         // a break that names the service itself as a consumer
	CodeInvalidBreakExpires            Code = "INVALID_BREAK_EXPIRES"    // a breaks[].expires that is not a strict YYYY-MM-DD date
	CodeInvalidReadinessRevision       Code = "INVALID_READINESS_REVISION"
	CodeDuplicateReadinessId           Code = "DUPLICATE_READINESS_ID"
	CodeEmptyReadinessEvidence         Code = "EMPTY_READINESS_EVIDENCE"
	CodeEmptyReadinessDescription      Code = "EMPTY_READINESS_DESCRIPTION"
	CodePolicyEnforcementError         Code = "POLICY_ENFORCEMENT_ERROR"
	CodePolicyViolation                Code = "POLICY_VIOLATION"
	CodePolicyRefNotEnforced           Code = "POLICY_REF_NOT_ENFORCED"
	CodePolicyRefUnresolved            Code = "POLICY_REF_UNRESOLVED"
	CodePolicyRefCycle                 Code = "POLICY_REF_CYCLE"
	CodeConfigRefUnresolved            Code = "CONFIG_REF_UNRESOLVED"            // a configuration ref something depends on cannot be resolved (strict callers)
	CodeConfigRefUnverified            Code = "CONFIG_REF_UNVERIFIED"            // a configuration ref could not be resolved, so its values stay unchecked
	CodeConfigRefNotEnforced           Code = "CONFIG_REF_NOT_ENFORCED"          // no resolver: values for a configuration ref are not checked
	CodeConfigRefAmbiguous             Code = "CONFIG_REF_AMBIGUOUS"             // the referenced contract declares several configurations and no selector names one
	CodeConfigRefUnknownConfig         Code = "CONFIG_REF_UNKNOWN_CONFIGURATION" // the selector names no configuration of the referenced contract, or it declares none
	CodeConfigRefCycle                 Code = "CONFIG_REF_CYCLE"
	CodeConfigRefVersionOutsideRange   Code = "CONFIG_REF_VERSION_OUTSIDE_RANGE" // the referenced revision is outside the compatibility of a dependency on the same repository
	CodeCapabilityRefInvalid           Code = "CAPABILITY_REF_INVALID"
	CodeDuplicateCapability            Code = "DUPLICATE_CAPABILITY"
	CodeDuplicateEnvironmentName       Code = "DUPLICATE_ENVIRONMENT_NAME"
	CodeBindingsInvalid                Code = "BINDINGS_INVALID"                  // bindings.yaml binds what the contract does not declare, or binds it in a way a Pacto resource cannot read
	CodeInvalidEnvironmentExpires      Code = "INVALID_ENVIRONMENT_EXPIRES"       // an environment's expires is not an RFC 3339 time
	CodeEnvironmentExpiresNotTemporary Code = "ENVIRONMENT_EXPIRES_NOT_TEMPORARY" // expires on an environment whose lifetime is not temporary
	CodeEnvironmentUnknownConfig       Code = "ENVIRONMENT_UNKNOWN_CONFIGURATION" // an environment file names a configuration the contract does not declare
	CodeEnvironmentValuesInvalid       Code = "ENVIRONMENT_VALUES_INVALID"
	CodeEnvironmentValuesMissing       Code = "ENVIRONMENT_VALUES_MISSING"                // a required configuration an environment leaves out fails its schema on its defaults
	CodeEnvironmentValuesUnverified    Code = "ENVIRONMENT_VALUES_UNVERIFIED"             // no schema file in the bundle to check an environment's values against
	CodeEnvironmentOfferingNotCluster  Code = Code(refusal.EnvironmentOfferingNotCluster) // an environment names an offering that does not declare it produces a cluster
	CodeInferredRecordInvalid          Code = "INFERRED_RECORD_INVALID"                   // pacto.inferred.yaml is malformed or cites a file the bundle lacks or holds with another digest
	CodeDeclarationRangeNotAccepted    Code = "DECLARATION_RANGE_NOT_ACCEPTED"            // pacto.yaml declares a range the record only proposed and the declaration did not accept
	CodeDeclarationAcceptedMismatch    Code = "DECLARATION_ACCEPTED_MISMATCH"             // a range the declaration accepted, or a draft requested, is not the compatibility pacto.yaml declares
	CodeDeclarationExternalMismatch    Code = "DECLARATION_EXTERNAL_MISMATCH"             // a declaration claims an external system the contract's service.external does not name
	CodeDeclarationOfferingMismatch    Code = "DECLARATION_OFFERING_MISMATCH"             // a declaration accepts an inferred offering the contract's service.offering does not name
	CodeCarriedFieldNotDeclared        Code = "CARRIED_FIELD_NOT_DECLARED"                // pacto.inferred.yaml says a field was carried from a registry declaration, and pacto.yaml does not declare it
	// Codes pkg/validation emitted with no registry row until
	// TestEveryEmittedValidationCodeIsRegistered (#543 G4) pinned them.
	CodeParseError                    Code = "PARSE_ERROR"                     // pacto upgrade could not parse the contract
	CodeDuplicatePublishArtifact      Code = "DUPLICATE_PUBLISH_ARTIFACT"      // two publish.artifacts share a name
	CodeDuplicateCheckName            Code = "DUPLICATE_CHECK_NAME"            // two checks share a name
	CodePublishDeployNotManifests     Code = "PUBLISH_DEPLOY_NOT_MANIFESTS"    // publish.deploy names neither a manifests nor a chart artifact
	CodePublishSBOMNotImage           Code = "PUBLISH_SBOM_NOT_IMAGE"          // an SBOM on an artifact that is not an image
	CodePublishSBOMDockerfile         Code = "PUBLISH_SBOM_DOCKERFILE"         // an SBOM on an image built from a Dockerfile, which writes none
	CodePublishDockerfileNotImage     Code = "PUBLISH_DOCKERFILE_NOT_IMAGE"    // the dockerfile builder on an artifact that is not an image
	CodeInvalidMCPTools               Code = "INVALID_MCP_TOOLS"               // an mcp interface file that is not a tool list
	CodeInvalidInterfaceLifecycle     Code = "INVALID_INTERFACE_LIFECYCLE"     // an interface lifecycle with a malformed or reversed date
	CodeInterfaceSuccessorUnknown     Code = "INTERFACE_SUCCESSOR_UNKNOWN"     // an interface successor that names no other interface nor an absolute URL
	CodeInvalidServiceLifecycle       Code = "INVALID_SERVICE_LIFECYCLE"       // service.lifecycle with a malformed or reversed date
	CodeServiceSuccessorInvalid       Code = "SERVICE_SUCCESSOR_INVALID"       // a service successor that is not an absolute URL
	CodeDependencyInterfaceDeprecated Code = "DEPENDENCY_INTERFACE_DEPRECATED" // a dependency's contract deprecates an interface
	CodeDependencyInterfaceSunset     Code = "DEPENDENCY_INTERFACE_SUNSET"     // a dependency's deprecated interface reached its sunset
	CodeDependencyServiceDeprecated   Code = "DEPENDENCY_SERVICE_DEPRECATED"   // a dependency's contract deprecates its service
	CodeDependencyServiceSunset       Code = "DEPENDENCY_SERVICE_SUNSET"       // a dependency's deprecated service reached its sunset
	CodeVersionWithRef                Code = "VERSION_WITH_REF"                // a dependency with a ref that also writes a version
	CodeVersionWithoutRef             Code = "VERSION_WITHOUT_REF"             // a dependency resolved by name that writes a version
	CodeCompatibilityWithoutRef       Code = "COMPATIBILITY_WITHOUT_REF"       // a compatibility range with no ref to compare it with
	CodeDependencyRefRequired         Code = "DEPENDENCY_REF_REQUIRED"         // a dependency with no ref that is not external
	CodeExternalVersionRequired       Code = "EXTERNAL_VERSION_REQUIRED"       // an external dependency with no ref and no version
	CodeIdentityWithoutExternal       Code = "IDENTITY_WITHOUT_EXTERNAL"       // a dependency identity on a dependency that is not external
	CodeInvalidExternalIdentity       Code = "INVALID_EXTERNAL_IDENTITY"       // an external system identity that does not parse
	CodeInvalidWorkloadIdentity       Code = "INVALID_WORKLOAD_IDENTITY"       // a dependency identity that is no SPIFFE ID, or one without a ref
	CodeEnvironmentExpired            Code = "ENVIRONMENT_EXPIRED"             // a temporary environment past its expires
	// Values for a tiered offering (its configuration schema declares
	// x-pacto-tier) outside its parameter space.
	CodeTierNotTunable       Code = Code(refusal.TierNotTunable)       // an environment sets a field the offering does not mark x-pacto-tier: tunable
	CodeParameterOutOfRange  Code = Code(refusal.ParameterOutOfRange)  // a value outside the offering's bounds, enum, type or pattern
	CodeParameterNotDeclared Code = Code(refusal.ParameterNotDeclared) // a field the offering's schema does not declare
	CodeClassNotOffered      Code = Code(refusal.ClassNotOffered)      // a class the offering does not offer
	CodeParameterSensitive   Code = Code(refusal.ParameterSensitive)   // a literal value for a writeOnly or sensitive-named field, which a Secret reference sets
	CodeParameterRequired    Code = Code(refusal.ParameterRequired)    // a parameter the offering requires is missing
	// Values outside an installation list (x-pacto-allowed) or an
	// offering's coded rule (x-pacto-refusal), and the two notes of a check
	// that could not read what it needs.
	CodeHostNotAllowed              Code = Code(refusal.HostNotAllowed)              // a host outside the installation's allowed domains
	CodeHostHeld                    Code = Code(refusal.HostHeld)                    // a host another serves on the same cluster
	CodeIssuerNotAllowed            Code = Code(refusal.IssuerNotAllowed)            // an issuer outside the installation's allowed issuers
	CodeIdentityProviderNotAllowed  Code = Code(refusal.IdentityProviderNotAllowed)  // an identity provider outside the installation's list
	CodeStorageLocationNotAllowed   Code = Code(refusal.StorageLocationNotAllowed)   // a backup storage location outside the installation's list
	CodePublicRouteWithoutTLS       Code = Code(refusal.PublicRouteWithoutTLS)       // a public route with no TLS
	CodeUIExposedWithoutLogin       Code = Code(refusal.UIExposedWithoutLogin)       // a web UI exposed with no login slot
	CodePublicGatewayWithoutTLS     Code = Code(refusal.PublicGatewayWithoutTLS)     // a public gateway with no TLS
	CodeRoutePortNotAnInterface     Code = Code(refusal.RoutePortNotAnInterface)     // a route naming no interface of its service with a port
	CodeNoPortForPolicy             Code = Code(refusal.NoPortForPolicy)             // a connection a default-deny environment allows with no port
	CodeNoEgressTarget              Code = Code(refusal.NoEgressTarget)              // an external dependency with no cidrs to allow egress to
	CodeEgressUnenforceable         Code = Code(refusal.EgressUnenforceable)         // egress a NetworkPolicy cannot narrow to its target
	CodeWouldDenyObservedFlow       Code = Code(refusal.WouldDenyObservedFlow)       // an observed call default deny would deny
	CodeReplicasNeedPersistence     Code = Code(refusal.ReplicasNeedPersistence)     // more than one cache replica with no persistence
	CodeParameterNotBelow           Code = Code(refusal.ParameterNotBelow)           // a parameter not below the one its x-pacto-below names
	CodeHostsDisagree               Code = Code(refusal.HostsDisagree)               // a route, its certificate and its DNS record on different hosts
	CodeAllowedListUnchecked        Code = Code(refusal.AllowedListUnchecked)        // no installation list was read for the field
	CodeDependencyOfferingUnchecked Code = Code(refusal.DependencyOfferingUnchecked) // the configuration a field names did not resolve
	CodeSecretValueUnchecked        Code = Code(refusal.SecretValueUnchecked)        // a field set from a Secret whose value is never checked
	// An offering a configuration names that declares nothing it gives the
	// workload: no connection is wired.
	CodeConnectionOutputsUndeclared Code = Code(refusal.ConnectionOutputsUndeclared)
	CodeConnectionEnvInvalid        Code = Code(refusal.ConnectionEnvInvalid)   // a configuration's env maps a key its offering does not give, or two keys to one name
	CodeExtensionNotPortable        Code = Code(refusal.ExtensionNotPortable)   // a consumer sets an adapter extension, so it only works where that adapter is bound
	CodeAdapterPartialCoverage      Code = Code(refusal.AdapterPartialCoverage) // an adapter serves only some of the interface's classes
	CodeExtensionNotApplied         Code = Code(refusal.ExtensionNotApplied)    // extension values for an adapter bound only in other environments are dropped
	CodeOfferingNotPortable         Code = Code(refusal.OfferingNotPortable)    // a configuration references an implementing offering instead of its interface
	// A wrapped workload whose render differs from what runs: managing it
	// would change the running workload, so it stays observe-only.
	CodeWrapWouldChangeWorkload Code = Code(refusal.WrapWouldChangeWorkload)
	// A wrapped Helm release whose provider reports no values: whether
	// managing it would change the running workload is unknown.
	CodeWrapValuesUnobservable Code = Code(refusal.WrapValuesUnobservable)

	// Family 1 — confirmed violations (emitted only by Evaluate). Registry: {RuntimeDrift, Error}.
	CodeWorkloadMismatch      Code = "WORKLOAD_MISMATCH"
	CodePersistenceMismatch   Code = "PERSISTENCE_MISMATCH"
	CodeDependencyUnreachable Code = "DEPENDENCY_UNREACHABLE"
	CodeCapabilityAbsent      Code = "CAPABILITY_ABSENT"
	CodeInterfaceAbsent       Code = "INTERFACE_ABSENT"
	CodeConfigurationAbsent   Code = "CONFIGURATION_ABSENT"
	CodeConfigurationMismatch Code = "CONFIGURATION_MISMATCH"
	// Facet violations: a declared facet of an observed assertion contradicts the observed fact.
	CodeInterfaceProtocolMismatch   Code = "INTERFACE_PROTOCOL_MISMATCH"   // interfaces[].type vs the probed protocol
	CodeInterfaceVisibilityMismatch Code = "INTERFACE_VISIBILITY_MISMATCH" // internal interface exposed outside the cluster
	CodeDependencyVersionMismatch   Code = "DEPENDENCY_VERSION_MISMATCH"   // provider version outside dependencies[].compatibility

	// Runtime drift that is not a contract violation. Registry: {RuntimeDrift, Warning}. The contract does not
	// claim its dependency list is exhaustive, so an undeclared peer can never make it non-compliant.
	CodeDependencyUndeclared Code = "DEPENDENCY_UNDECLARED"

	// Family 2 — insufficient/unreliable evidence (emitted by Evaluate). Registry: {Inconclusive, Unknown}.
	CodeEvidenceMissing        Code = "EVIDENCE_MISSING"
	CodeObservationUnsupported Code = "OBSERVATION_UNSUPPORTED"
	CodeCollectionFailed       Code = "COLLECTION_FAILED"
	CodeEvidenceStale          Code = "EVIDENCE_STALE"
	CodeEvidenceInsufficient   Code = "EVIDENCE_INSUFFICIENT"
	// The capability's own health check answered and reports it is not healthy. Compliance stays Unknown:
	// a failing endpoint does not contradict the contract.
	CodeHealthFailing Code = "HEALTH_FAILING"

	// Structural (crossfield) — capability binding. Registry: {InvalidCapability, Error}.
	CodeCapabilityInterfaceUnknown Code = "CAPABILITY_INTERFACE_UNKNOWN" // binding.interface references no declared interface
	CodeCapabilityPathInvalid      Code = "CAPABILITY_PATH_INVALID"      // binding.path fails the net/url SSRF check

)

// codeMeta is the registry row for a code: the category and severity a producer
// must stamp on a finding carrying it. Required-ness is the second axis and has
// its own rows in optionalSeverity, because the published operator reference is
// generated from these rows and a column no producer honours is how the reference
// drifted from what is actually emitted.
type codeMeta struct {
	category Category
	severity Severity
}

var registry = map[Code]codeMeta{
	// Durable v2
	CodeUnsupportedPactoVersion:        {CategoryInvalidVersion, SeverityError},
	CodeNeedsPacto21:                   {CategoryInvalidVersion, SeverityError},
	CodeNeedsPacto22:                   {CategoryInvalidVersion, SeverityError},
	CodeNeedsPacto23:                   {CategoryInvalidVersion, SeverityError},
	CodeNeedsPacto24:                   {CategoryInvalidVersion, SeverityError},
	CodeNeedsPacto25:                   {CategoryInvalidVersion, SeverityError},
	CodeNeedsPacto26:                   {CategoryInvalidVersion, SeverityError},
	CodeContractBehind:                 {CategoryOutdatedVersion, SeverityInfo},
	CodePublishNeedsServiceName:        {CategorySchemaViolation, SeverityError},
	CodePublishNeedsServiceVersion:     {CategoryInvalidVersion, SeverityError},
	CodeSchemaError:                    {CategorySchemaViolation, SeverityError},
	CodeSchemaViolation:                {CategorySchemaViolation, SeverityError},
	CodeYamlParseError:                 {CategorySchemaViolation, SeverityError},
	CodeInvalidSemver:                  {CategoryInvalidVersion, SeverityError},
	CodeInvalidConfigRef:               {CategoryInvalidReference, SeverityError},
	CodeInvalidPolicyRef:               {CategoryInvalidReference, SeverityError},
	CodeInvalidOciRef:                  {CategoryInvalidReference, SeverityError},
	CodeTagNotDigest:                   {CategoryInvalidReference, SeverityWarning},
	CodePublishBuildDeprecated:         {CategoryOutdatedVersion, SeverityWarning},
	CodeDuplicateInterfaceName:         {CategoryDuplicateName, SeverityError},
	CodeDuplicateConfigurationName:     {CategoryDuplicateName, SeverityError},
	CodeDuplicatePolicyName:            {CategoryDuplicateName, SeverityError},
	CodeDuplicateDependencyName:        {CategoryDuplicateName, SeverityError},
	CodeDuplicateTemplatePlugin:        {CategoryDuplicateName, SeverityError},
	CodeDuplicateTemplateSkeleton:      {CategoryDuplicateName, SeverityError},
	CodeDuplicatePartName:              {CategoryDuplicateName, SeverityError},
	CodeInvalidOriginRef:               {CategoryInvalidReference, SeverityError},
	CodeEmptyCompatibility:             {CategoryInvalidDependency, SeverityError},
	CodeDependencyNameRequired:         {CategoryInvalidDependency, SeverityError},
	CodeInvalidCompatibility:           {CategoryInvalidDependency, SeverityError},
	CodeValuesWithoutSchema:            {CategoryMissingConfiguration, SeverityError},
	CodeConfigValuesValidationFailed:   {CategoryConfigurationViolation, SeverityError},
	CodeInvalidInterfaceSpec:           {CategoryInvalidFile, SeverityError},
	CodeInvalidConfigJson:              {CategoryInvalidFile, SeverityError},
	CodeInvalidConfigSchema:            {CategorySchemaViolation, SeverityError},
	CodeInvalidPolicyJson:              {CategoryInvalidFile, SeverityError},
	CodeInvalidPolicySchema:            {CategorySchemaViolation, SeverityError},
	CodeFileNotFound:                   {CategoryInvalidFile, SeverityError},
	CodeStatelessPersistent:            {CategoryStateMismatch, SeverityError},
	CodeInvalidReadinessExpires:        {CategoryInvalidReadiness, SeverityError},
	CodeDuplicateBreakConsumer:         {CategoryDuplicateName, SeverityError},
	CodeBreakNamesSelf:                 {CategoryInvalidReference, SeverityError},
	CodeInvalidBreakExpires:            {CategorySchemaViolation, SeverityError},
	CodeInvalidReadinessRevision:       {CategoryInvalidReadiness, SeverityError},
	CodeDuplicateReadinessId:           {CategoryDuplicateName, SeverityError},
	CodeEmptyReadinessEvidence:         {CategoryMissingEvidence, SeverityError},
	CodeEmptyReadinessDescription:      {CategoryMissingEvidence, SeverityError},
	CodePolicyEnforcementError:         {CategoryPolicyViolation, SeverityError},
	CodePolicyViolation:                {CategoryPolicyViolation, SeverityError},
	CodePolicyRefNotEnforced:           {CategoryUnresolvedReference, SeverityWarning},
	CodePolicyRefUnresolved:            {CategoryUnresolvedReference, SeverityError},
	CodePolicyRefCycle:                 {CategoryReferenceCycle, SeverityError},
	CodeConfigRefUnresolved:            {CategoryUnresolvedReference, SeverityError},
	CodeConfigRefUnverified:            {CategoryUnresolvedReference, SeverityWarning},
	CodeConfigRefNotEnforced:           {CategoryUnresolvedReference, SeverityWarning},
	CodeConfigRefAmbiguous:             {CategoryInvalidReference, SeverityError},
	CodeConfigRefUnknownConfig:         {CategoryInvalidReference, SeverityError},
	CodeConfigRefCycle:                 {CategoryReferenceCycle, SeverityError},
	CodeConfigRefVersionOutsideRange:   {CategoryInvalidReference, SeverityError},
	CodeCapabilityRefInvalid:           {CategoryInvalidCapability, SeverityError},
	CodeDuplicateCapability:            {CategoryDuplicateName, SeverityError},
	CodeDuplicateEnvironmentName:       {CategoryDuplicateName, SeverityError},
	CodeInvalidEnvironmentExpires:      {CategorySchemaViolation, SeverityError},
	CodeBindingsInvalid:                {CategorySchemaViolation, SeverityError},
	CodeEnvironmentExpiresNotTemporary: {CategorySchemaViolation, SeverityError},
	CodeEnvironmentUnknownConfig:       {CategoryInvalidReference, SeverityError},
	CodeEnvironmentValuesInvalid:       {CategoryConfigurationViolation, SeverityError},
	CodeEnvironmentValuesMissing:       {CategoryMissingConfiguration, SeverityError},
	CodeEnvironmentValuesUnverified:    {CategoryUnresolvedReference, SeverityWarning},
	CodeEnvironmentOfferingNotCluster:  {CategoryInvalidReference, SeverityError},
	CodeTierNotTunable:                 {CategoryConfigurationViolation, SeverityError},
	CodeParameterOutOfRange:            {CategoryConfigurationViolation, SeverityError},
	CodeParameterNotDeclared:           {CategoryConfigurationViolation, SeverityError},
	CodeClassNotOffered:                {CategoryConfigurationViolation, SeverityError},
	CodeParameterSensitive:             {CategoryConfigurationViolation, SeverityError},
	CodeParameterRequired:              {CategoryMissingConfiguration, SeverityError},
	CodeHostNotAllowed:                 {CategoryConfigurationViolation, SeverityError},
	CodeHostHeld:                       {CategoryConfigurationViolation, SeverityError},
	CodeIssuerNotAllowed:               {CategoryConfigurationViolation, SeverityError},
	CodeIdentityProviderNotAllowed:     {CategoryConfigurationViolation, SeverityError},
	CodeStorageLocationNotAllowed:      {CategoryConfigurationViolation, SeverityError},
	CodePublicRouteWithoutTLS:          {CategoryConfigurationViolation, SeverityError},
	CodeUIExposedWithoutLogin:          {CategoryConfigurationViolation, SeverityError},
	CodePublicGatewayWithoutTLS:        {CategoryConfigurationViolation, SeverityError},
	CodeRoutePortNotAnInterface:        {CategoryConfigurationViolation, SeverityError},
	CodeNoPortForPolicy:                {CategoryConfigurationViolation, SeverityError},
	CodeNoEgressTarget:                 {CategoryConfigurationViolation, SeverityError},
	CodeEgressUnenforceable:            {CategoryConfigurationViolation, SeverityWarning},
	CodeWouldDenyObservedFlow:          {CategoryRuntimeDrift, SeverityError},
	CodeReplicasNeedPersistence:        {CategoryConfigurationViolation, SeverityError},
	CodeParameterNotBelow:              {CategoryConfigurationViolation, SeverityError},
	CodeHostsDisagree:                  {CategoryConfigurationViolation, SeverityError},
	CodeAllowedListUnchecked:           {CategoryInconclusive, SeverityInfo},
	CodeDependencyOfferingUnchecked:    {CategoryInconclusive, SeverityInfo},
	CodeSecretValueUnchecked:           {CategoryInconclusive, SeverityInfo},
	CodeConnectionOutputsUndeclared:    {CategoryInconclusive, SeverityInfo},
	CodeConnectionEnvInvalid:           {CategoryConfigurationViolation, SeverityError},
	CodeExtensionNotPortable:           {CategoryConfigurationViolation, SeverityWarning},
	CodeAdapterPartialCoverage:         {CategoryConfigurationViolation, SeverityWarning},
	CodeExtensionNotApplied:            {CategoryConfigurationViolation, SeverityWarning},
	CodeOfferingNotPortable:            {CategoryConfigurationViolation, SeverityWarning},
	CodeWrapWouldChangeWorkload:        {CategoryConfigurationViolation, SeverityError},
	CodeWrapValuesUnobservable:         {CategoryInconclusive, SeverityInfo},
	CodeInferredRecordInvalid:          {CategoryInvalidFile, SeverityError},
	CodeDeclarationRangeNotAccepted:    {CategoryInvalidFile, SeverityError},
	CodeDeclarationAcceptedMismatch:    {CategoryInvalidFile, SeverityError},
	CodeDeclarationExternalMismatch:    {CategoryInvalidFile, SeverityError},
	CodeDeclarationOfferingMismatch:    {CategoryInvalidFile, SeverityError},
	CodeCarriedFieldNotDeclared:        {CategoryInvalidFile, SeverityError},
	CodeParseError:                     {CategorySchemaViolation, SeverityError},
	CodeDuplicatePublishArtifact:       {CategoryDuplicateName, SeverityError},
	CodeDuplicateCheckName:             {CategoryDuplicateName, SeverityError},
	CodePublishDeployNotManifests:      {CategorySchemaViolation, SeverityError},
	CodePublishSBOMNotImage:            {CategorySchemaViolation, SeverityError},
	CodePublishSBOMDockerfile:          {CategorySchemaViolation, SeverityError},
	CodePublishDockerfileNotImage:      {CategorySchemaViolation, SeverityError},
	CodeInvalidMCPTools:                {CategoryInvalidFile, SeverityError},
	CodeInvalidInterfaceLifecycle:      {CategorySchemaViolation, SeverityError},
	CodeInterfaceSuccessorUnknown:      {CategoryInvalidReference, SeverityError},
	CodeInvalidServiceLifecycle:        {CategorySchemaViolation, SeverityError},
	CodeServiceSuccessorInvalid:        {CategoryInvalidReference, SeverityError},
	CodeDependencyInterfaceDeprecated:  {CategoryInvalidDependency, SeverityWarning},
	CodeDependencyInterfaceSunset:      {CategoryInvalidDependency, SeverityWarning},
	CodeDependencyServiceDeprecated:    {CategoryInvalidDependency, SeverityWarning},
	CodeDependencyServiceSunset:        {CategoryInvalidDependency, SeverityWarning},
	CodeVersionWithRef:                 {CategoryInvalidDependency, SeverityError},
	CodeVersionWithoutRef:              {CategoryInvalidDependency, SeverityError},
	CodeCompatibilityWithoutRef:        {CategoryInvalidDependency, SeverityError},
	CodeDependencyRefRequired:          {CategoryInvalidDependency, SeverityError},
	CodeExternalVersionRequired:        {CategoryInvalidDependency, SeverityError},
	CodeIdentityWithoutExternal:        {CategoryInvalidDependency, SeverityError},
	CodeInvalidExternalIdentity:        {CategoryInvalidReference, SeverityError},
	CodeInvalidWorkloadIdentity:        {CategoryInvalidReference, SeverityError},
	CodeEnvironmentExpired:             {CategoryOutdatedVersion, SeverityWarning},

	// Family 1 — confirmed violations
	CodeWorkloadMismatch:            {CategoryRuntimeDrift, SeverityError},
	CodePersistenceMismatch:         {CategoryRuntimeDrift, SeverityError},
	CodeDependencyUnreachable:       {CategoryRuntimeDrift, SeverityError},
	CodeCapabilityAbsent:            {CategoryRuntimeDrift, SeverityError},
	CodeInterfaceAbsent:             {CategoryRuntimeDrift, SeverityError},
	CodeConfigurationAbsent:         {CategoryRuntimeDrift, SeverityError},
	CodeConfigurationMismatch:       {CategoryRuntimeDrift, SeverityError},
	CodeInterfaceProtocolMismatch:   {CategoryRuntimeDrift, SeverityError},
	CodeInterfaceVisibilityMismatch: {CategoryRuntimeDrift, SeverityError},
	CodeDependencyVersionMismatch:   {CategoryRuntimeDrift, SeverityError},

	// Runtime drift, never a violation
	CodeDependencyUndeclared: {CategoryRuntimeDrift, SeverityWarning},

	// Family 2 — uncertainty
	CodeEvidenceMissing:        {CategoryInconclusive, SeverityUnknown},
	CodeObservationUnsupported: {CategoryInconclusive, SeverityUnknown},
	CodeCollectionFailed:       {CategoryInconclusive, SeverityUnknown},
	CodeEvidenceStale:          {CategoryInconclusive, SeverityUnknown},
	CodeEvidenceInsufficient:   {CategoryInconclusive, SeverityUnknown},
	CodeHealthFailing:          {CategoryInconclusive, SeverityUnknown},

	// Structural (crossfield) — capability binding
	CodeCapabilityInterfaceUnknown: {CategoryInvalidCapability, SeverityError},
	CodeCapabilityPathInvalid:      {CategoryInvalidCapability, SeverityError},
}

// optionalSeverity holds the registry's required-ness axis: the row a code carries
// when the assertion it reports on was declared OPTIONAL. An optional assertion
// cannot make the contract non-compliant, so a confirmed violation of one is a
// warning. Only the assertions that carry `required` in a contract can reach
// these codes with required=false; every other code has no such axis and keeps its
// registry row whatever the caller passes.
//
// These are registry rows in the same shape for a reason: the published operator
// reference is generated from them, so listing DEPENDENCY_UNREACHABLE here is what
// stops the reference from claiming it is only ever an error.
var optionalSeverity = map[Code]codeMeta{
	CodeDependencyUnreachable:     {CategoryRuntimeDrift, SeverityWarning},
	CodeConfigurationAbsent:       {CategoryRuntimeDrift, SeverityWarning},
	CodeConfigurationMismatch:     {CategoryRuntimeDrift, SeverityWarning},
	CodeDependencyVersionMismatch: {CategoryRuntimeDrift, SeverityWarning},
}

// metaFor resolves the registry row for a code on both axes: the required-ness row
// when the assertion was declared optional, the base row otherwise. It is the one
// lookup, so category and severity can never be read off different rows.
func metaFor(c Code, required bool) (codeMeta, bool) {
	return metaIn(optionalSeverity, c, required)
}

// metaIn is metaFor reading the required-ness rows from optional.
func metaIn(optional map[Code]codeMeta, c Code, required bool) (codeMeta, bool) {
	if !required {
		if m, ok := optional[c]; ok {
			return m, true
		}
	}
	m, ok := registry[c]
	return m, ok
}

// CategoryOf returns the coarse category for a code, or "" if unknown. It is
// CategoryFor for producers with no required-ness axis to report.
func CategoryOf(c Code) Category {
	return CategoryFor(c, true)
}

// CategoryFor returns the category a producer must stamp on a finding for this
// code, given whether the assertion it reports on was declared required. An
// unregistered code has no category: "" rather than a guess, because a consumer
// switching on a fabricated category is worse than one handling the empty case.
func CategoryFor(c Code, required bool) Category {
	m, _ := metaFor(c, required)
	return m.category
}

// SeverityFor returns the severity a producer must stamp on a finding for this
// code, given whether the assertion it reports on was declared required. An
// unregistered code is an error whatever required says: a code nobody declared
// must not be able to downgrade itself into silence, so forgetting a registry row
// for a new drift code fails loudly instead of emitting a warning nobody reads.
// Structural codes have no required-ness axis and pass required=true.
func SeverityFor(c Code, required bool) Severity {
	if m, ok := metaFor(c, required); ok {
		return m.severity
	}
	return SeverityError
}

// CodeInfo is one registry row: the category and severity a finding carrying
// Code is stamped with. Optional marks the row used when the assertion was
// declared optional (see SeverityFor); a code without that axis has no such row.
type CodeInfo struct {
	Code     Code     `json:"code"`
	Category Category `json:"category"`
	Severity Severity `json:"severity"`
	Optional bool     `json:"optional,omitempty"`
	Words
}

// Registry returns every registry row, sorted by code with the required row
// first. It is a fresh copy: the registry itself cannot be changed through it.
func Registry() []CodeInfo {
	out := make([]CodeInfo, 0, len(registry)+len(optionalSeverity))
	for c, m := range registry {
		w, _ := WordsOf(c)
		out = append(out, CodeInfo{Code: c, Category: m.category, Severity: m.severity, Words: w})
	}
	for c, m := range optionalSeverity {
		w, _ := WordsOf(c)
		out = append(out, CodeInfo{Code: c, Category: m.category, Severity: m.severity, Optional: true, Words: w})
	}
	// Stable, so the required row (appended first) stays ahead of the optional one.
	slices.SortStableFunc(out, func(a, b CodeInfo) int { return strings.Compare(string(a.Code), string(b.Code)) })
	return out
}
