// Package contract defines the core data model for Pacto service contracts (pactoVersion 2.0 and later):
// the in-memory representation of a pacto.yaml and the types for service identity,
// interfaces, dependencies, configurations, policies, state, capabilities, and
// readiness. It also provides YAML parsing along with OCI-reference and semver-range
// helpers shared by the CLI, dashboard, and operator.
package contract

import (
	"net/url"
	"path"
	"strings"
	"time"
)

// Contract is the root aggregate — the parsed in-memory representation of a pacto.yaml.
type Contract struct {
	PactoVersion string  `yaml:"pactoVersion" json:"pactoVersion"`
	Service      Service `yaml:"service" json:"service"`
	// Interface marks the contract as a canonical interface (pactoVersion
	// 2.6). Nil for every other contract.
	Interface      *CanonicalInterface `yaml:"interface,omitempty" json:"interface,omitempty"`
	Interfaces     []Interface         `yaml:"interfaces,omitempty" json:"interfaces,omitempty"`
	Configurations []Configuration     `yaml:"configurations,omitempty" json:"configurations,omitempty"`
	Environments   []Environment       `yaml:"environments,omitempty" json:"environments,omitempty"`
	Dependencies   []Dependency        `yaml:"dependencies,omitempty" json:"dependencies,omitempty"`
	Breaks         []Break             `yaml:"breaks,omitempty" json:"breaks,omitempty"`
	State          *State              `yaml:"state,omitempty" json:"state,omitempty"`
	Workload       string              `yaml:"workload,omitempty" json:"workload,omitempty"`
	Capabilities   []Capability        `yaml:"capabilities,omitempty" json:"capabilities,omitempty"`
	Policies       []Policy            `yaml:"policies,omitempty" json:"policies,omitempty"`
	Readiness      *Readiness          `yaml:"readiness,omitempty" json:"readiness,omitempty"`
	Publish        *Publish            `yaml:"publish,omitempty" json:"publish,omitempty"`
	Checks         []Check             `yaml:"checks,omitempty" json:"checks,omitempty"`
	Metadata       map[string]any      `yaml:"metadata,omitempty" json:"metadata,omitempty"`
	Extensions     map[string]any      `yaml:"extensions,omitempty" json:"extensions,omitempty"`
}

// Break announces a deliberate breaking change to named consumers
// (pactoVersion 2.5). It changes no interface; what it does to a gate is
// decided where the gate reads it.
type Break struct {
	// Consumers are the services the break affects, by service name.
	Consumers []string `yaml:"consumers" json:"consumers"`
	// Reason says why the break is needed and what consumers change.
	Reason string `yaml:"reason" json:"reason"`
	// Expires is the YYYY-MM-DD date the announcement stops applying.
	Expires string `yaml:"expires,omitempty" json:"expires,omitempty"`
}

// Check is one test or eval suite the version ships (pactoVersion 2.1).
// Pacto never reads the file: it packs it in the bundle, records its sha256
// and hands file and digest to the runner a delivery gate names, taking only
// a verdict about that exact digest.
type Check struct {
	Name string `yaml:"name" json:"name"`
	// File is the suite's path in the bundle.
	File string `yaml:"file" json:"file"`
}

// Publish declares what the service publishes, where and how each artifact is
// built (pactoVersion 2.1). `pacto publish` reads it; every tag is the
// service version.
type Publish struct {
	// Bundle is the repository the contract bundle goes to (oci://, no tag).
	Bundle string `yaml:"bundle" json:"bundle"`
	// Deploy names the artifact an applier deploys: a manifests or chart
	// artifact. Pacto annotates it with the contract and tags it last.
	Deploy    string            `yaml:"deploy,omitempty" json:"deploy,omitempty"`
	Artifacts []PublishArtifact `yaml:"artifacts,omitempty" json:"artifacts,omitempty"`
	Sign      *PublishSign      `yaml:"sign,omitempty" json:"sign,omitempty"`
}

// PublishArtifact is one artifact a service publishes.
type PublishArtifact struct {
	Name string `yaml:"name" json:"name"`
	Type string `yaml:"type" json:"type"`
	Ref  string `yaml:"ref" json:"ref"`
	// Build is how the artifact is built. Optional and deprecated from
	// pactoVersion 2.5: absent, publish detects it.
	Build PublishBuild `yaml:"build,omitempty" json:"build,omitzero"`
	// SBOM is the SPDX (.spdx.json) or CycloneDX (.cdx.json) file the build
	// writes, relative to the contract directory. Pacto attaches it to the
	// image and signs it. Absent, it makes one with a generator on PATH
	// unless scan is none.
	SBOM string `yaml:"sbom,omitempty" json:"sbom,omitempty"`
	// Scan is the scan result the build writes (.json or .sarif), relative
	// to the contract directory, attached and signed like the SBOM, or none,
	// which turns off SBOM generation and scanning for the artifact
	// (pactoVersion 2.6). Absent, publish scans the SBOM with a scanner on
	// PATH. Pacto never scans itself: it runs a scanner on PATH.
	Scan string `yaml:"scan,omitempty" json:"scan,omitempty"`
}

// ScanNone is the publish.artifacts[].scan value that turns off SBOM
// generation and scanning for an artifact.
const ScanNone = "none"

// Publish artifact types.
const (
	ArtifactImage     = "image"
	ArtifactChart     = "chart"
	ArtifactManifests = "manifests"
)

// PublishBuild is how an artifact is built: exactly one of the two, or
// neither from pactoVersion 2.5, where publish detects the build: the
// folder's build tool for an image, Pacto's own assembly for manifests or a
// chart.
type PublishBuild struct {
	Dockerfile *DockerfileBuild `yaml:"dockerfile,omitempty" json:"dockerfile,omitempty"`
	// Command writes the artifact to $PACTO_OUT.
	Command []string `yaml:"command,omitempty" json:"command,omitempty"`
}

// DockerfileBuild builds an image with docker buildx.
type DockerfileBuild struct {
	Context   string   `yaml:"context" json:"context"`
	File      string   `yaml:"file,omitempty" json:"file,omitempty"`
	Platforms []string `yaml:"platforms,omitempty" json:"platforms,omitempty"`
}

// PublishSign is how every published digest is signed: exactly one of
// Keyless, Key and KMS. Keyless names the Identity and Issuer its certificate
// carries, so Pacto can tell its own signature from anyone else's.
type PublishSign struct {
	Keyless bool `yaml:"keyless,omitempty" json:"keyless,omitempty"`
	// Identity is the certificate identity keyless signing produces.
	Identity string `yaml:"identity,omitempty" json:"identity,omitempty"`
	// Issuer is the OIDC issuer of that identity.
	Issuer string `yaml:"issuer,omitempty" json:"issuer,omitempty"`
	Key    string `yaml:"key,omitempty" json:"key,omitempty"`
	KMS    string `yaml:"kms,omitempty" json:"kms,omitempty"`
	// TransparencyLog is nil for the default (upload).
	TransparencyLog *bool `yaml:"transparencyLog,omitempty" json:"transparencyLog,omitempty"`
}

// Readiness declares operational readiness evidence for the service.
// It is an optional, provider-neutral section. Each claim declares its completion
// status (done/partial/not-done/deferred) and points at evidence (a dashboard,
// runbook, ticket, report, etc.) without Pacto verifying the target content. The
// whole assessment expires on a single date; once expired, every in-scope claim
// earns zero weight.
type Readiness struct {
	// MinScore is the gate: the derived readiness score must be >= this value for
	// the contract to be considered ready. It is on the same 0..100 scale as the
	// score. Omitted means 100 (every weighted claim must be done); set lower to
	// tolerate partial completion. Enforced by `pacto validate --readiness` and
	// the operator.
	MinScore *int `yaml:"minScore,omitempty" json:"minScore,omitempty"`
	// Expires is the single assessment-level freshness boundary (YYYY-MM-DD).
	// After this date every in-scope claim earns zero weight and the gate fails.
	Expires string `yaml:"expires" json:"expires"`
	// PartialCredit is the fraction of a claim's weight earned when its status is
	// "partial". Omitted means 0.5.
	PartialCredit *float64 `yaml:"partialCredit,omitempty" json:"partialCredit,omitempty"`
	// History records the revision log of the readiness assessment.
	History []ReadinessRevision `yaml:"history,omitempty" json:"history,omitempty"`
	Claims  []ReadinessClaim    `yaml:"claims,omitempty" json:"claims,omitempty"`
}

// ReadinessRevision is a single entry in the readiness revision history.
type ReadinessRevision struct {
	Date        string `yaml:"date" json:"date"`
	Version     string `yaml:"version" json:"version"`
	Author      string `yaml:"author" json:"author"`
	Description string `yaml:"description" json:"description"`
}

// ReadinessClaim is a single declared readiness requirement.
// ID identifies the organizational requirement (e.g. dashboard, runbook),
// Type classifies the evidence pointer, Category groups the claim into a
// software domain, Status declares its completion state, Evidence is the
// pointer itself, and Weight contributes to the readiness score. The service
// owner is declared at the contract level, so readiness claims deliberately
// carry no per-claim owner. A claim is a declared, unverified attestation.
type ReadinessClaim struct {
	ID          string `yaml:"id" json:"id"`
	Type        string `yaml:"type" json:"type"`
	Category    string `yaml:"category,omitempty" json:"category,omitempty"`
	Status      string `yaml:"status" json:"status"`
	Evidence    string `yaml:"evidence" json:"evidence"`
	Weight      int    `yaml:"weight" json:"weight"`
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
}

// Declared per-check completion status.
const (
	StatusDone     = "done"
	StatusPartial  = "partial"
	StatusNotDone  = "not-done"
	StatusDeferred = "deferred"
)

// Readiness check software-domain categories.
const (
	CategoryArchitecture     = "architecture"
	CategoryTesting          = "testing"
	CategoryCodeQuality      = "code-quality"
	CategoryObservability    = "observability"
	CategorySecurity         = "security"
	CategoryDocumentation    = "documentation"
	CategoryInfrastructure   = "infrastructure"
	CategoryCICD             = "ci-cd"
	CategoryDeployment       = "deployment"
	CategoryResilience       = "resilience"
	CategoryBackupRecovery   = "backup-recovery"
	CategoryIncidentResponse = "incident-response"
	CategoryCompliance       = "compliance"
	CategoryOther            = "other"
)

// Evidence type constants for ReadinessCheck.Type. These classify the kind of
// evidence pointer, not the organizational requirement (which is the ID).
// "other" exists for forward compatibility.
const (
	EvidenceTypeURL        = "url"
	EvidenceTypeDocument   = "document"
	EvidenceTypeTicket     = "ticket"
	EvidenceTypeReport     = "report"
	EvidenceTypeArtifact   = "artifact"
	EvidenceTypeIdentifier = "identifier"
	EvidenceTypeOther      = "other"
)

// Service holds service identification fields.
type Service struct {
	Name    string `yaml:"name" json:"name"`
	Version string `yaml:"version" json:"version"`
	Owner   Owner  `yaml:"owner,omitempty" json:"owner,omitempty"`
	// Domain is the business domain the service belongs to (pactoVersion 2.4).
	Domain string `yaml:"domain,omitempty" json:"domain,omitempty"`
	// Offering is the kind of platform offering the service provides to other
	// teams (pactoVersion 2.4).
	Offering string `yaml:"offering,omitempty" json:"offering,omitempty"`
	// Summary is a one-line purpose of the service (pactoVersion 2.4).
	Summary string `yaml:"summary,omitempty" json:"summary,omitempty"`
	// Lifecycle (pactoVersion 2.4): the retirement schedule of the whole
	// service; Successor is an absolute URL.
	Lifecycle *InterfaceLifecycle `yaml:"lifecycle,omitempty" json:"lifecycle,omitempty"`
	// Template marks the contract as a golden path (pactoVersion 2.4).
	Template *Template `yaml:"template,omitempty" json:"template,omitempty"`
	// Origin is the golden path the service was created from (pactoVersion
	// 2.4): declared provenance.
	Origin *Origin `yaml:"origin,omitempty" json:"origin,omitempty"`
	// External is the canonical identity of the external system the contract
	// describes (pactoVersion 2.5), for example stripe: the inferred contracts
	// Pacto's operator publishes under pacto-inferred carry it, and so does a
	// contract a person declares for an external system.
	External string `yaml:"external,omitempty" json:"external,omitempty"`
	// Implements is the canonical interface the contract implements
	// (pactoVersion 2.6): an adapter names its adapter key, an offering
	// that implements the interface names none.
	Implements *Implements `yaml:"implements,omitempty" json:"implements,omitempty"`
	// Parts (pactoVersion 2.6) makes the contract a composed offering (D3):
	// the offerings it is made of, each pinned, in place of implements. A
	// service that adds it claims each part as a configuration of its own,
	// named <claim>-<part> and carrying partOf: <claim>.
	Parts []Part `yaml:"parts,omitempty" json:"parts,omitempty"`
}

// Part is one offering of a composed offering: its name, its pinned
// oci:// reference, the defaults the composer set and the field paths
// teams fill (every other field is the composer's).
type Part struct {
	Name   string         `yaml:"name" json:"name"`
	Ref    string         `yaml:"ref" json:"ref"`
	Values map[string]any `yaml:"values,omitempty" json:"values,omitempty"`
	Open   []string       `yaml:"open,omitempty" json:"open,omitempty"`
}

// Implements names the canonical interface a contract implements: its
// oci:// reference and, on an adapter, the adapter key (lowerCamelCase).
type Implements struct {
	Ref     string `yaml:"ref" json:"ref"`
	Adapter string `yaml:"adapter,omitempty" json:"adapter,omitempty"`
}

// CanonicalInterface is the interface block of a canonical interface
// (pactoVersion 2.6): the group and version and the kind of its embedded
// XRD, the XRD's path in the bundle, its category and family (a
// classification from the closed table of the schema; portability comes
// from the interface), the outputs every adapter writes, the conditions it reports
// and the ceiling of kinds any adapter may compose. Its core is the
// configuration named CoreConfiguration.
type CanonicalInterface struct {
	APIVersion string              `yaml:"apiVersion" json:"apiVersion"`
	Kind       string              `yaml:"kind" json:"kind"`
	XRD        string              `yaml:"xrd" json:"xrd"`
	Category   string              `yaml:"category" json:"category"`
	Family     string              `yaml:"family" json:"family"`
	Outputs    InterfaceOutputs    `yaml:"outputs" json:"outputs"`
	Conditions []string            `yaml:"conditions" json:"conditions"`
	Creates    []InterfaceResource `yaml:"creates" json:"creates"`
	// Network is the port and protocol a consumer reaches every adapter on;
	// nil when the interface names none.
	Network *InterfaceNetwork `yaml:"network,omitempty" json:"network,omitempty"`
	// Serves is what the interface offers to uses: a use in another
	// service's core names a served name.
	Serves []InterfaceServe `yaml:"serves,omitempty" json:"serves,omitempty"`
	// Attaches is what a configuration of the interface attaches to; nil
	// when it attaches to nothing.
	Attaches *InterfaceAttaches `yaml:"attaches,omitempty" json:"attaches,omitempty"`
}

// InterfaceServe is one name a canonical interface serves: the protocol
// and port of the Kubernetes Service an adapter composes for it, the core
// path of the need that names the route exposing it, and who may use it
// (the core path of an allow list, or ServeAllowAny). An entry with no
// Allow serves only its own service.
type InterfaceServe struct {
	Name     string `yaml:"name" json:"name" doc:"The name a consumer reaches"`
	Protocol string `yaml:"protocol" json:"protocol" doc:"Its protocol"`
	Port     int    `yaml:"port" json:"port" doc:"Its port"`
	Route    string `yaml:"route,omitempty" json:"route,omitempty" doc:"The route it serves under, when one"`
	Allow    string `yaml:"allow,omitempty" json:"allow,omitempty" doc:"Who may reach it, when narrowed"`
}

// ServeAllowAny is the InterfaceServe.Allow that admits every service.
const ServeAllowAny = "any"

// InterfaceAttaches is what an attachable interface (a certificate, a DNS
// record) attaches to: each entry of To a target interface name, a family
// or the reserved AttachService or AttachEnvironment, and Hint the one of
// To a canvas offers first. A target accepts it through an input of its
// core or of its adapter's extensions marked x-pacto-dependency.
type InterfaceAttaches struct {
	To   []string `yaml:"to" json:"to"`
	Hint string   `yaml:"hint,omitempty" json:"hint,omitempty"`
}

// The reserved targets of InterfaceAttaches.To: the consuming service
// itself and an environment.
const (
	AttachService     = "service"
	AttachEnvironment = "environment"
)

// InterfaceNetwork is a canonical interface's port and protocol (TCP when
// empty).
type InterfaceNetwork struct {
	Port     int    `yaml:"port" json:"port"`
	Protocol string `yaml:"protocol,omitempty" json:"protocol,omitempty"`
}

// CoreConfiguration is the configuration of a canonical interface that
// holds its core, and ExtensionsConfiguration the one of an adapter that
// holds its extensions.
const (
	CoreConfiguration       = "provisioning"
	ExtensionsConfiguration = "extensions"
)

// SchemaOf is the clean bundle path of the schema of c's configuration
// named name, "" when it has none: the one lookup of an interface's core
// and an adapter's extensions.
// IsAgent reports whether c describes an AI agent: the contract's own definition, the one pacto_schema documents ("An AI
// agent is a service ... The tools it exposes are an interface of type mcp"). Every place that recognises an agent service
// (a golden path's skeleton, the agents' autonomy, the Settings > Agents list) asks this one rule (R17-12).
func (c *Contract) IsAgent() bool {
	if c == nil {
		return false
	}
	for _, i := range c.Interfaces {
		if i.Type == InterfaceTypeMCP {
			return true
		}
	}
	return false
}

func (c *Contract) SchemaOf(name string) string {
	for _, cfg := range c.Configurations {
		if cfg.Name == name && cfg.Schema != "" {
			return path.Clean(cfg.Schema)
		}
	}
	return ""
}

// InterfaceOutputs is what a consumer reads from every adapter: the keys
// of the connection Secret and the status paths.
type InterfaceOutputs struct {
	Keys   []string          `yaml:"keys,omitempty" json:"keys,omitempty"`
	Status []InterfaceStatus `yaml:"status,omitempty" json:"status,omitempty"`
}

// InterfaceStatus is one status path every adapter reports, or may report
// when not Required; Echoes names the core input the path echoes.
type InterfaceStatus struct {
	Path     string `yaml:"path" json:"path"`
	Required bool   `yaml:"required" json:"required"`
	Echoes   string `yaml:"echoes,omitempty" json:"echoes,omitempty"`
}

// InterfaceResource is one group, and optionally one kind, an adapter may
// compose; an empty Kind allows every kind of the group.
type InterfaceResource struct {
	Group string `yaml:"group" json:"group"`
	Kind  string `yaml:"kind,omitempty" json:"kind,omitempty"`
}

// Template marks a contract as a golden path: an organization's starting point
// that pacto init --from copies into a new service. It may be empty.
type Template struct {
	Plugins []TemplatePlugin `yaml:"plugins,omitempty" json:"plugins,omitempty"`
	// Ladder is the ladder the services created from the path follow
	// (pactoVersion 2.6); the platform map stores the assignment.
	Ladder string `yaml:"ladder,omitempty" json:"ladder,omitempty"`
	// Skeletons are the languages a service created from the path may
	// start from (pactoVersion 2.6).
	Skeletons []TemplateSkeleton `yaml:"skeletons,omitempty" json:"skeletons,omitempty"`
}

// TemplateSkeleton is one language a golden path offers: its id (the
// value of --language), its name and where its files are, a folder of the
// bundle (skeletons/<id>), an oci:// reference pinned by digest or a git
// repository pinned by commit.
type TemplateSkeleton struct {
	ID   string `yaml:"id" json:"id"`
	Name string `yaml:"name,omitempty" json:"name,omitempty"`
	Ref  string `yaml:"ref" json:"ref"`
}

// TemplatePlugin is a generate plugin a golden path offers to run when a
// service is created from it.
type TemplatePlugin struct {
	Name        string            `yaml:"name" json:"name"`
	Description string            `yaml:"description,omitempty" json:"description,omitempty"`
	Options     map[string]string `yaml:"options,omitempty" json:"options,omitempty"`
}

// Origin is the golden path a service was created from: the oci:// reference
// or directory and the content digest of the path bundle.
type Origin struct {
	Ref    string `yaml:"ref" json:"ref"`
	Digest string `yaml:"digest" json:"digest"`
	// Skeleton is the skeleton the service started from (pactoVersion 2.6).
	Skeleton string `yaml:"skeleton,omitempty" json:"skeleton,omitempty"`
}

// Interface describes a service interface declaration.
type Interface struct {
	Name       string `yaml:"name" json:"name"`
	Type       string `yaml:"type" json:"type"`
	Ref        string `yaml:"ref" json:"ref"`
	Visibility string `yaml:"visibility,omitempty" json:"visibility,omitempty"`
	// Lifecycle marks the interface deprecated and schedules its removal
	// (pactoVersion 2.2). Nil for an interface that is not deprecated.
	Lifecycle *InterfaceLifecycle `yaml:"lifecycle,omitempty" json:"lifecycle,omitempty"`
	// Guarantees is the behavior consumers may rely on (pactoVersion 2.2).
	Guarantees *Guarantees `yaml:"guarantees,omitempty" json:"guarantees,omitempty"`
	// CompatibilityEpoch (2.2) is raised when the interface's behavior changes
	// incompatibly while its spec stays the same, such as an amount switching
	// from cents to euros. Absent is 0.
	CompatibilityEpoch int `yaml:"compatibilityEpoch,omitempty" json:"compatibilityEpoch,omitempty"`
	// Port is the port the interface listens on (pactoVersion 2.5). Absent
	// is 0: not declared.
	Port int `yaml:"port,omitempty" json:"port,omitempty"`
}

// InterfaceLifecycle is the retirement schedule of a deprecated interface.
// Deprecated and Sunset are YYYY-MM-DD dates. Successor names the interface of
// the same service that replaces this one, or holds an absolute URL (such as
// another service's oci:// reference) when the replacement lives elsewhere.
// The service lifecycle (Service.Lifecycle) reuses it with a URL successor.
type InterfaceLifecycle struct {
	Deprecated string `yaml:"deprecated" json:"deprecated"`
	Sunset     string `yaml:"sunset,omitempty" json:"sunset,omitempty"`
	Successor  string `yaml:"successor,omitempty" json:"successor,omitempty"`
}

// String renders the schedule as "deprecated D, sunset S, successor X",
// leaving out the parts that are not set.
func (l *InterfaceLifecycle) String() string {
	s := "deprecated " + l.Deprecated
	if l.Sunset != "" {
		s += ", sunset " + l.Sunset
	}
	if l.Successor != "" {
		s += ", successor " + l.Successor
	}
	return s
}

// SunsetReached reports whether now (read in UTC) is on or after the sunset
// date. A missing or unreadable sunset is never reached.
func (l *InterfaceLifecycle) SunsetReached(now time.Time) bool {
	sunset, err := time.Parse(time.DateOnly, l.Sunset)
	return err == nil && !now.UTC().Before(sunset)
}

// InterfaceType constants.
const (
	InterfaceTypeOpenAPI  = "openapi"
	InterfaceTypeAsyncAPI = "asyncapi"
	InterfaceTypeGRPC     = "grpc"
	// InterfaceTypeMCP is the tools a service exposes over the Model Context
	// Protocol; its ref is a tools/list result ({"tools": [...]}).
	InterfaceTypeMCP = "mcp"
)

// Visibility constants.
const (
	VisibilityPublic   = "public"
	VisibilityInternal = "internal"
)

// Configuration declares a named configuration scope.
// Each entry is an independent scope with no implicit merge semantics.
// Name is required and must be unique within the configurations array.
// Exactly one of Schema or Ref must be set. Values validate against the local
// schema or, for a Ref, against the referenced contract's selected
// configuration (values beside a ref need pactoVersion 2.4).
type Configuration struct {
	Name   string `yaml:"name" json:"name"`
	Schema string `yaml:"schema,omitempty" json:"schema,omitempty"`
	Ref    string `yaml:"ref,omitempty" json:"ref,omitempty"`
	// ProviderConfiguration (pactoVersion 2.4) names the configuration of the
	// referenced contract this entry takes values for.
	ProviderConfiguration string         `yaml:"configuration,omitempty" json:"configuration,omitempty"`
	Values                map[string]any `yaml:"values,omitempty" json:"values,omitempty"`
	// Env (pactoVersion 2.6) names, per connection key the offering gives
	// the workload, the environment variable the workload reads it as: a
	// key left out keeps its own name.
	Env map[string]string `yaml:"env,omitempty" json:"env,omitempty"`
	// PartOf (pactoVersion 2.6) names the claim of a composed offering this
	// configuration is a part of: the head every part of one claim shares.
	PartOf   string `yaml:"partOf,omitempty" json:"partOf,omitempty"`
	Required bool   `yaml:"required" json:"required"` // MANDATORY in schema; true = confirmed absence is a violation
}

// Policy declares a named policy constraint source.
// Each entry provides either a local JSON Schema file or a reference to an
// external contract. When resolving a ref, if the referenced contract declares
// its own policies[] entries, those schemas are used directly (supporting custom
// paths and multiple schemas). Otherwise, the fixed path policy/schema.json is
// used as a backward-compatible fallback.
// A policy schema validates the contract itself, enabling platform teams to
// enforce organizational standards. Schema and Ref are mutually exclusive.
// Name is required and must be unique within the policies array.
type Policy struct {
	Name   string `yaml:"name" json:"name"`
	Schema string `yaml:"schema,omitempty" json:"schema,omitempty"`
	Ref    string `yaml:"ref,omitempty" json:"ref,omitempty"`
	Target string `yaml:"target,omitempty" json:"target,omitempty"`
}

// Dependency represents a named dependency on another service.
// Name is required and must be unique within the dependencies array.
//
// External (pactoVersion 2.1) marks a dependency this Pacto system does not
// deliver: Pacto does not expect to see it running and never moves it. With a
// Ref it is compared by Compatibility like any other; without one it carries
// a free-text Version instead, which nothing can check, so anything relying
// on it is Unknown.
type Dependency struct {
	Name          string `yaml:"name" json:"name"`
	Ref           string `yaml:"ref,omitempty" json:"ref,omitempty"`
	Required      bool   `yaml:"required" json:"required"`
	Compatibility string `yaml:"compatibility,omitempty" json:"compatibility,omitempty"`
	External      bool   `yaml:"external,omitempty" json:"external,omitempty"`
	Version       string `yaml:"version,omitempty" json:"version,omitempty"`
	// Identity is the canonical identity of the external system this
	// dependency calls (pactoVersion 2.5), for example "stripe" or
	// "host/corp-legacy.example". Only on an external dependency with no Ref,
	// and needed only when Name is not an alias the external catalog knows.
	Identity string `yaml:"identity,omitempty" json:"identity,omitempty"`
	// CIDRs are the address ranges an external dependency is reached at
	// (pactoVersion 2.6), which a default-deny environment allows egress to.
	CIDRs []string `yaml:"cidrs,omitempty" json:"cidrs,omitempty"`
	// Requires is the behavior this service relies on from the provider's
	// interfaces (pactoVersion 2.2); see [Unmet].
	Requires []Requirement `yaml:"requires,omitempty" json:"requires,omitempty"`
	// NameFromRef marks a Name the parser derived from Ref because the contract
	// declares none (pactoVersion 2.5). A derived name is a guess from a path,
	// so it never resolves like a declared one.
	NameFromRef bool `yaml:"-" json:"nameFromRef,omitempty"`
}

// CompatibilityUnknown is the compatibility of a dependency whose working
// versions are not known yet (pactoVersion 2.5). It is valid, and it is never
// counted as compatible: every range check reads it as unknown.
const CompatibilityUnknown = "unknown"

// IsRange reports whether a dependency's compatibility is a range to check
// versions against: declared and other than [CompatibilityUnknown].
func IsRange(compatibility string) bool {
	return compatibility != "" && compatibility != CompatibilityUnknown
}

// Reference kinds for ReferenceRef.Kind.
const (
	ReferenceKindPolicy = "policy"
	ReferenceKindConfig = "config"
	// ReferenceKindEnvironmentOffering is the offering an environment is
	// built from, named by the environment (pactoVersion 2.6).
	ReferenceKindEnvironmentOffering = "environment-offering"
	// ReferenceKindImplements is the canonical interface the contract
	// implements (pactoVersion 2.6), named "implements".
	ReferenceKindImplements = "implements"
)

// ReferenceRef is one declared config, policy or environment-offering
// reference: its kind, declared name (the environment's for an offering) and the raw ref string from the declaring contract.
type ReferenceRef struct {
	Kind string
	Name string
	Ref  string
}

// ReferenceRefs returns the contract's declared references in a stable order
// (policies, configurations, environment offerings, then the implemented
// interface), skipping entries that
// declare an inline schema rather than a ref (empty Ref). Both the lockfile
// builder and the demo lock generator resolve exactly this set.
func (c *Contract) ReferenceRefs() []ReferenceRef {
	var out []ReferenceRef
	for i := range c.Policies {
		if c.Policies[i].Ref != "" {
			out = append(out, ReferenceRef{Kind: ReferenceKindPolicy, Name: c.Policies[i].Name, Ref: c.Policies[i].Ref})
		}
	}
	for i := range c.Configurations {
		if c.Configurations[i].Ref != "" {
			out = append(out, ReferenceRef{Kind: ReferenceKindConfig, Name: c.Configurations[i].Name, Ref: c.Configurations[i].Ref})
		}
	}
	for _, env := range c.Environments {
		if env.Offering != nil && env.Offering.Ref != "" {
			out = append(out, ReferenceRef{Kind: ReferenceKindEnvironmentOffering, Name: env.Name, Ref: env.Offering.Ref})
		}
	}
	if c.Service.Implements != nil && c.Service.Implements.Ref != "" {
		out = append(out, ReferenceRef{Kind: ReferenceKindImplements, Name: ReferenceKindImplements, Ref: c.Service.Implements.Ref})
	}
	return out
}

// OCIRefs are the OCI references c names: its [Contract.ReferenceRefs],
// then its dependencies' refs.
func (c *Contract) OCIRefs() []string {
	var out []string
	for _, r := range c.ReferenceRefs() {
		out = append(out, r.Ref)
	}
	for _, d := range c.Dependencies {
		if d.Ref != "" {
			out = append(out, d.Ref)
		}
	}
	return out
}

// Declaration kinds [Contract.DuplicateDeclarations] reports besides the
// reference kinds (ReferenceKindPolicy and ReferenceKindConfig).
const (
	DeclarationKindInterface  = "interface"
	DeclarationKindDependency = "dependency"
)

// Duplicate is one name a contract declares more than once under one kind:
// the kind it was declared under, the name, the index of the repeat and the
// index of the declaration it repeats.
type Duplicate struct {
	Kind  string
	Name  string
	Index int
	First int
}

// DuplicateDeclarations returns every policy, configuration, interface or
// dependency name this contract declares more than once, in that kind order
// and then in declaration order. Uniqueness is per kind: a configuration and a
// policy may share a name, because they are looked up under different kinds.
//
// This is the single statement of the rule, and it is stated over the DECLARED
// entries rather than over ReferenceRefs: a name declared once with an inline
// schema and once with a ref is still declared twice, and the ref half of that
// pair is the only half a reference walk can see.
//
// Two callers read it. Canonical validation reports the duplicates as
// DUPLICATE_POLICY_NAME, DUPLICATE_CONFIGURATION_NAME, DUPLICATE_INTERFACE_NAME
// and DUPLICATE_DEPENDENCY_NAME; `pacto lock` refuses to build a closure over a
// contract that repeats a policy or configuration name, because a lock entry is
// identified by (declaring contract, kind, name) and two declarations of one
// name are indistinguishable in it.
func (c *Contract) DuplicateDeclarations() []Duplicate {
	var out []Duplicate
	for _, k := range []struct {
		kind  string
		names []string
	}{
		{ReferenceKindPolicy, namesOf(c.Policies, func(p Policy) string { return p.Name })},
		{ReferenceKindConfig, namesOf(c.Configurations, func(x Configuration) string { return x.Name })},
		{DeclarationKindInterface, namesOf(c.Interfaces, func(i Interface) string { return i.Name })},
		{DeclarationKindDependency, namesOf(c.Dependencies, func(d Dependency) string { return d.Name })},
	} {
		seen := make(map[string]int, len(k.names))
		for i, name := range k.names {
			if prev, dup := seen[name]; dup {
				out = append(out, Duplicate{Kind: k.kind, Name: name, Index: i, First: prev})
			}
			seen[name] = i
		}
	}
	return out
}

func namesOf[T any](items []T, name func(T) string) []string {
	out := make([]string, len(items))
	for i, x := range items {
		out[i] = name(x)
	}
	return out
}

// Workload type constants.
const (
	WorkloadService   = "service"
	WorkloadJob       = "job"
	WorkloadScheduled = "scheduled"
)

// State describes the state semantics of the service.
type State struct {
	Type            string      `yaml:"type" json:"type"`
	Persistence     Persistence `yaml:"persistence" json:"persistence"`
	DataCriticality string      `yaml:"dataCriticality" json:"dataCriticality"`
}

// StateType constants.
const (
	StateStateless = "stateless"
	StateStateful  = "stateful"
	StateHybrid    = "hybrid"
)

// DataCriticality constants.
const (
	DataCriticalityLow    = "low"
	DataCriticalityMedium = "medium"
	DataCriticalityHigh   = "high"
)

// Persistence represents the persistence requirements.
type Persistence struct {
	Scope      string `yaml:"scope" json:"scope"`
	Durability string `yaml:"durability" json:"durability"`
}

// Scope constants.
const (
	ScopeLocal  = "local"
	ScopeShared = "shared"
)

// Durability constants.
const (
	DurabilityEphemeral  = "ephemeral"
	DurabilityPersistent = "persistent"
)

// Capability describes a service capability. Standard types (health, metrics) may declare a binding to a
// declared interface; extension requires a namespaced ref (no binding).
type Capability struct {
	Type    string             `yaml:"type" json:"type"`
	Ref     string             `yaml:"ref,omitempty" json:"ref,omitempty"`         // extension only
	Binding *CapabilityBinding `yaml:"binding,omitempty" json:"binding,omitempty"` // standard types only
}

// CapabilityBinding binds a standard capability endpoint (health/metrics) to a declared interface for
// probing. binding.type is a CLOSED set — only "http" is supported (an unknown transport fails structural
// validation). binding.interface names the declared interface that provides the ADDRESS/PORT anchor for the
// probe — the platform-neutral counterpart of the Kubernetes CR's spec.target.interfaceBindings[]; it does
// NOT claim the capability path is part of that interface's OpenAPI/AsyncAPI/gRPC specification. binding.path
// is relative to the resolved endpoint.
type CapabilityBinding struct {
	Type      string `yaml:"type" json:"type"`                     // "http" (the only supported transport)
	Interface string `yaml:"interface" json:"interface"`           // declared interface providing the address/port anchor
	Path      string `yaml:"path,omitempty" json:"path,omitempty"` // relative to the resolved endpoint; must start with "/" (INV-6)
}

// ValidCapabilityPath enforces INV-6 (SSRF-safe): an application path must start with a single "/" and
// carry no scheme, authority/host, userinfo, fragment or opaque component. The validation crossfield check
// built on it is AUTHORITATIVE for INV-6; the JSON-schema pattern is defense-in-depth. The collector additionally builds
// the probe URL with net/url using the host from the trusted binding, never from this path.
func ValidCapabilityPath(path string) bool {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return false
	}
	u, err := url.Parse(path)
	if err != nil {
		return false
	}
	// u.Path is decoded, so a leading "//" also catches encoded-authority forms
	// like /%2Fevil.example and /%2f%2fevil.example (INV-6 MUST-reject set).
	if strings.HasPrefix(u.Path, "//") {
		return false
	}
	return u.Scheme == "" && u.Host == "" && u.User == nil && u.Fragment == "" && u.Opaque == ""
}

// CapabilityBindingType constants.
const (
	CapabilityBindingHTTP = "http"
)

// CapabilityType constants.
const (
	CapabilityHealth    = "health"
	CapabilityMetrics   = "metrics"
	CapabilityExtension = "extension"
)

// AssertionKey returns the canonical assertion identity for a capability: the namespaced ref for an
// extension, otherwise the standard type. This is the single identity rule used everywhere — Evidence
// Subject.Name, finding subjects, coverage counting, uniqueness validation and (in S6) collector /
// evaluator registration — so two distinct extensions never collapse to the same "extension" identity.
func (cap Capability) AssertionKey() string {
	if cap.Type == CapabilityExtension {
		return cap.Ref
	}
	return cap.Type
}

// NamespacedRef reports whether ref is a namespaced identity: it holds a "/" and its first segment
// holds a ".". It is the namespaced identity an extension capability and a trust-config extension
// grant share.
func NamespacedRef(ref string) bool {
	first, _, ok := strings.Cut(ref, "/")
	return ok && strings.Contains(first, ".")
}

// PolicyTarget constants.
const (
	PolicyTargetContract = "contract"
)
