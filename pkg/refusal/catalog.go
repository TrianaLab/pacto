package refusal

import "strings"

// The codes. Every string is the one Pacto already emitted; new codes are
// CamelCase. Append only: testdata/codes.txt pins the list.
const (
	// Write family: the agent write contract, declarations, claims,
	// offering and template acceptance, created services and pull requests.
	PlanStale                  Code = "PlanStale"
	IntentRequired             Code = "IntentRequired"
	WorkloadNotFound           Code = "WorkloadNotFound"
	WorkloadAmbiguous          Code = "WorkloadAmbiguous"
	AlreadyDeclared            Code = "AlreadyDeclared"
	RangeNotProposed           Code = "RangeNotProposed"
	NoRegistry                 Code = "NoRegistry"
	RegistryUnreadable         Code = "RegistryUnreadable"
	IndexMissing               Code = "IndexMissing"
	VersionConflict            Code = "VersionConflict"
	SignerNotAllowed           Code = "SignerNotAllowed"
	SignerUnverified           Code = "SignerUnverified"
	DraftNotFound              Code = "DraftNotFound"
	ExceptionNotFound          Code = "ExceptionNotFound"
	ExecuteNeedsStdio          Code = "ExecuteNeedsStdio"
	BaselineNeedsMigration     Code = "BaselineNeedsMigration"
	BundleRepoMismatch         Code = "BundleRepoMismatch"
	RepositoryUnknown          Code = "RepositoryUnknown"
	RepositoryUnconfirmed      Code = "RepositoryUnconfirmed"
	GitHostUnknown             Code = "GitHostUnknown"
	GitTokenMissing            Code = "GitTokenMissing"
	PullRequestFailed          Code = "PullRequestFailed"
	PullRequestNeedsLocalToken Code = "PullRequestNeedsLocalToken"
	NotAllowed                 Code = "NotAllowed"
	ReviewFailed               Code = "ReviewFailed"
	AcceptNothingProposed      Code = "AcceptNothingProposed"
	NothingToChange            Code = "NothingToChange"
	FieldNotAcceptable         Code = "FieldNotAcceptable"
	BreakNotAnnounced          Code = "BreakNotAnnounced"
	NotPublished               Code = "NotPublished"
	PersonSigningUnavailable   Code = "PersonSigningUnavailable"
	OwnerRequired              Code = "OwnerRequired"
	ExternalMismatch           Code = "ExternalMismatch"
	ExternalUnknown            Code = "ExternalUnknown"
	ClaimRepositoryInferred    Code = "ClaimRepositoryInferred"
	OfferingInvalid            Code = "OfferingInvalid"
	OfferingSchemaOpen         Code = "OfferingSchemaOpen"
	OfferingSourceInvalid      Code = "OfferingSourceInvalid"
	OfferingSourceUnverified   Code = "OfferingSourceUnverified"
	OfferingMismatch           Code = "OfferingMismatch"
	VersionRequired            Code = "VersionRequired"
	TemplateNotFound           Code = "TemplateNotFound"
	TemplateCatalogUnset       Code = "TemplateCatalogUnset"
	TemplateCatalogUnavailable Code = "TemplateCatalogUnavailable"
	TemplateSourceUnverified   Code = "TemplateSourceUnverified"
	ServiceExists              Code = "ServiceExists"
	GoldenPathNotDeclared      Code = "GoldenPathNotDeclared"
	GoldenPathUnknown          Code = "GoldenPathUnknown"
	RepositoryOutsideRegistry  Code = "RepositoryOutsideRegistry"
	DraftNotOffered            Code = "DraftNotOffered"
	OwnerSignerNotPerson       Code = "OWNER_SIGNER_NOT_PERSON"
	OwnerSignerNotAllowed      Code = "OWNER_SIGNER_NOT_ALLOWED"
	OwnerPolicyUnverified      Code = "OWNER_POLICY_UNVERIFIED"
	OwnerSignerUnverified      Code = "OWNER_SIGNER_UNVERIFIED"
	BlockRefNotPinned          Code = "BlockRefNotPinned"
	BlockCycle                 Code = "BlockCycle"
	VersionInUse               Code = "VersionInUse"
	OfferingInUse              Code = "OfferingInUse"
	GoldenPathInUse            Code = "GoldenPathInUse"
	LadderInUse                Code = "LadderInUse"
	EnvironmentInUse           Code = "EnvironmentInUse"
	CatalogInUse               Code = "CatalogInUse"
	BlockInUse                 Code = "BlockInUse"
	NameInvalid                Code = "NameInvalid"
	NameTaken                  Code = "NameTaken"
	OriginUpgradeConflict      Code = "OriginUpgradeConflict"
	TemplateFileSensitive      Code = "TemplateFileSensitive"
	// ClusterInterfaceMissing: an offering declares it produces a cluster
	// and lacks the identity fields Pacto reads (515-S13).
	ClusterInterfaceMissing  Code = "ClusterInterfaceMissing"
	ExportNeedsPerson        Code = "ExportNeedsPerson"
	ExportClusterUnreachable Code = "ExportClusterUnreachable"
	SettingNeedsPerson       Code = "SettingNeedsPerson"
	LadderCycle              Code = "LadderCycle"
	LadderNotLinear          Code = "LadderNotLinear"
	EnvironmentSelfUpstream  Code = "EnvironmentSelfUpstream"
	GateAlreadyOnStep        Code = "GateAlreadyOnStep"
	// Canonical interfaces and their adapters (pactoVersion 2.6): an
	// interface that is malformed, an adapter extension schema that breaks
	// a rule, and an offering or adapter whose interface differs from the
	// one it names.
	InterfaceInvalid Code = "InterfaceInvalid"
	// An interface whose category or family is not in the closed table
	// of the contract schema.
	InterfaceTaxonomyUnknown Code = "InterfaceTaxonomyUnknown"
	// An offering that declares configurations with a ref: it names what
	// it needs in its core, and the service that uses it makes the claims.
	OfferingClaimsDirectly   Code = "OfferingClaimsDirectly"
	ExtensionRequired        Code = "ExtensionRequired"
	ExtensionShadowsCore     Code = "ExtensionShadowsCore"
	AdapterInterfaceMismatch Code = "AdapterInterfaceMismatch"
	// An adapter extension value set by the wrong owner: a consumer sets a
	// platform-owned field, or a binding a consumer-owned one. A write
	// family code until the binding check (CI3) emits it at check and plan.
	ExtensionOwnerMismatch Code = "ExtensionOwnerMismatch"
	// The conformance kit's static leg: an adapter that leaves a core
	// input unmapped, maps a field to a target the target XRD does not
	// declare, or writes the interface's outputs incompletely or with an
	// unprefixed key of its own.
	AdapterCoreUnmapped       Code = "AdapterCoreUnmapped"
	AdapterFieldTargetInvalid Code = "AdapterFieldTargetInvalid"
	AdapterOutputMissing      Code = "AdapterOutputMissing"
	AdapterOutputUndeclared   Code = "AdapterOutputUndeclared"
	// An implementing offering that binds two adapter repositories under
	// one adapter key, and an interface reference no offering of the
	// platform map serves in an environment.
	AdapterKeyConflict Code = "AdapterKeyConflict"
	InterfaceNotServed Code = "InterfaceNotServed"

	// Publish family: the checks pacto publish runs before it writes.
	VersionBumpRequired         Code = "VersionBumpRequired"
	PublishSectionMissing       Code = "PublishSectionMissing"
	SigningNeedsTransparencyLog Code = "SigningNeedsTransparencyLog"
	ArtifactRepositoryShared    Code = "ArtifactRepositoryShared"
	SBOMNotProduced             Code = "SBOMNotProduced"
	RevisionMissing             Code = "RevisionMissing"
	ContractInvalid             Code = "ContractInvalid"
	// NeedsPacto26: a contract older than 2.6 declares an environment
	// offering (515-S13).
	NeedsPacto26          Code = "NEEDS_PACTO_2_6"
	LocalReference        Code = "LocalReference"
	LockMismatch          Code = "LockMismatch"
	BuildOutputNotIgnored Code = "BuildOutputNotIgnored"
	SignerUnavailable     Code = "SignerUnavailable"
	// FluxSignatureUnsupported: an ML-DSA key signs a deploy artifact a
	// Flux OCIRepository verifies, which Flux checks only experimentally.
	FluxSignatureUnsupported Code = "FluxSignatureUnsupported"
	BuilderMissing           Code = "BuilderMissing"
	CheckoutNotClean         Code = "CheckoutNotClean"
	DependencyRangeBroken    Code = "DependencyRangeBroken"
	GuaranteeUnmet           Code = "GuaranteeUnmet"
	ConsumerPolicyFailed     Code = "ConsumerPolicyFailed"
	RangePolicyFailed        Code = "RangePolicyFailed"

	// Apply family: what a Stage's applier refuses to apply.
	ManifestRefused        Code = "ManifestRefused"
	RawInfraInArtifact     Code = "RawInfraInArtifact"
	OtherEnvironmentValues Code = "OtherEnvironmentValues"
	ObjectNotLabeled       Code = "ObjectNotLabeled"
	// WrittenOutsideBlock: an object a published building block declares
	// is written by someone other than the operator that reconciles it
	// from OCI.
	WrittenOutsideBlock Code = "WrittenOutsideBlock"
	// A block whose adapter renders its fixture values unlike the golden
	// render committed beside it (pacto block test check 9).
	RenderDiffers Code = "RenderDiffers"
	// ConnectionContainerAmbiguous: the workload a managed Stage's
	// connection patch targets has several containers and none is named
	// like the service, so Pacto cannot tell which one takes the Secrets.
	ConnectionContainerAmbiguous Code = "ConnectionContainerAmbiguous"
	// ConnectionContainersUnread: Pacto cannot read the containers of that
	// workload from the version, or the connection Secrets the version gives,
	// so pacto.manifests is Unknown for a person and the patch stays.
	ConnectionContainersUnread Code = "ConnectionContainersUnread"
	// A connection a default-deny environment must allow needs a port the interface, route or adapter does not declare.
	NoPortForPolicy Code = "NoPortForPolicy"
	// An external dependency in a default-deny environment with no cidrs and no CNI that enforces FQDN policies.
	NoEgressTarget Code = "NoEgressTarget"
	// Egress Pacto cannot narrow to its target (a warning): an adapter endpoint with no pods or range, or an external dependency only an FQDN policy reaches.
	EgressUnenforceable Code = "EgressUnenforceable"
	// A call Pacto observed that the default-deny environment would deny, since no contract declares it.
	WouldDenyObservedFlow Code = "WouldDenyObservedFlow"

	// Provision family: the provision gate.
	OfferingNotAccepted        Code = "OfferingNotAccepted"
	DestructiveNeedsPerson     Code = "DestructiveNeedsPerson"
	ProviderCannotSatisfy      Code = "ProviderCannotSatisfy"
	ProvisionTooLarge          Code = "ProvisionTooLarge"
	ProvisionNotRunning        Code = "ProvisionNotRunning"
	EnvironmentNotDeclared     Code = "EnvironmentNotDeclared"
	WrapWouldChangeWorkload    Code = "WrapWouldChangeWorkload"
	NamespaceNotOwned          Code = "NamespaceNotOwned"
	ProducerResourceNotAllowed Code = "ProducerResourceNotAllowed"
	ProducerNeedsPerson        Code = "ProducerNeedsPerson"
	// BindingNeedsPerson: an offering binding introduces an adapter
	// target or rebinds an environment that hosts production (D16).
	BindingNeedsPerson   Code = "BindingNeedsPerson"
	ProducerNotInstalled Code = "ProducerNotInstalled"
	SandboxInProduction  Code = "SandboxInProduction"
	RestoreNotAllowed    Code = "RestoreNotAllowed"
	// BackupNotAllowed: a backup names a configuration the running version
	// lacks, or one whose offering keeps no backup.
	BackupNotAllowed Code = "BackupNotAllowed"
	// ProviderConfigMissing and StaticCredentialsRefused: an environment
	// target maps to a ProviderConfig that does not exist, or that holds
	// static keys an installation under profile platform does not allow
	// (515-S13).
	ProviderConfigMissing    Code = "ProviderConfigMissing"
	StaticCredentialsRefused Code = "StaticCredentialsRefused"
	// EnvironmentDeleteNeedsPerson: an environment delete other than the
	// expiry of a temporary, non-production environment (515-S13).
	EnvironmentDeleteNeedsPerson Code = "EnvironmentDeleteNeedsPerson"
	// EnvironmentNeedsPlatform: an environment offering planned against an
	// installation at scope namespace (formerly profile hardened), which runs
	// no promoter, Crossplane adapter or composition installer.
	EnvironmentNeedsPlatform Code = "EnvironmentNeedsPlatform"
	// WrapValuesUnobservable: a wrapped Helm release adopted read-only,
	// whose provider reports no values, so Pacto cannot tell whether
	// managing it would change what runs; a person decides.
	WrapValuesUnobservable Code = "WrapValuesUnobservable"
	// AdapterNotConformant: the adapter a change binds carries no current
	// conformance proof signed by a trusted attester, or the static leg of
	// the kit refuses it again at the gate (D14).
	AdapterNotConformant Code = "AdapterNotConformant"
	// LiveTestNeedsLocalCredentials: the live leg of the conformance kit
	// asked of a surface that holds no caller's own kube credentials (the
	// dashboard HTTP API, the shared HTTP /mcp): it runs only from the CLI
	// or a stdio MCP server, with the caller's kubeconfig (D15).
	LiveTestNeedsLocalCredentials Code = "LiveTestNeedsLocalCredentials"

	// Parameters family: values outside an offering's parameter space.
	ParameterNotDeclared      Code = "ParameterNotDeclared"
	ParameterOutOfRange       Code = "ParameterOutOfRange"
	ParameterSensitive        Code = "ParameterSensitive"
	ClassNotOffered           Code = "ClassNotOffered"
	TierNotTunable            Code = "TierNotTunable"
	OfferingAcceptanceUnknown Code = "OfferingAcceptanceUnknown"
	ParameterRequired         Code = "ParameterRequired"
	BlockSignatureUnverified  Code = "BlockSignatureUnverified"
	BlockPublisherNotTrusted  Code = "BlockPublisherNotTrusted"
	OfferingWithoutProducer   Code = "OfferingWithoutProducer"
	ProducerNotFound          Code = "ProducerNotFound"
	ProducerVersionMissing    Code = "ProducerVersionMissing"
	// SchemaFileMissing: the package a block names holds no file for the
	// schema its kind reads (R10-30: never ClusterUnreachable, nothing to retry).
	SchemaFileMissing   Code = "SchemaFileMissing"
	SlotRequired        Code = "SlotRequired"
	SlotTypeMismatch    Code = "SlotTypeMismatch"
	DefaultOutOfRange   Code = "DefaultOutOfRange"
	ParameterPrivileged Code = "ParameterPrivileged"
	// A value outside the installation list its field names
	// (x-pacto-allowed), or one an offering's coded rule refuses
	// (x-pacto-refusal).
	HostNotAllowed Code = "HostNotAllowed"
	// A host another service, or the same service in another persistent
	// environment, serves on the same cluster (R16-10: one cause, never
	// read as a host outside the allowed list).
	HostHeld                   Code = "HostHeld"
	IssuerNotAllowed           Code = "IssuerNotAllowed"
	IdentityProviderNotAllowed Code = "IdentityProviderNotAllowed"
	StorageLocationNotAllowed  Code = "StorageLocationNotAllowed"
	PublicRouteWithoutTLS      Code = "PublicRouteWithoutTLS"
	// A web UI exposed outside the cluster with no login slot.
	UIExposedWithoutLogin Code = "UIExposedWithoutLogin"
	// A public gateway (class public) with no tls.certificate.
	PublicGatewayWithoutTLS Code = "PublicGatewayWithoutTLS"
	// A route whose interface (x-pacto-interface) is none of the service's
	// interfaces[] with a port.
	RoutePortNotAnInterface Code = "RoutePortNotAnInterface"
	// A use naming a service whose allow list does not admit the consumer
	// in its environment.
	UseNotAllowed Code = "UseNotAllowed"
	// A route, the certificate it names and the DNS record beside it whose
	// hosts differ.
	HostsDisagree Code = "HostsDisagree"
	// An attachable offering (a certificate, a DNS record) attached to a
	// target its interface does not attach to, or whose interface or
	// adapter has no input that consumes it.
	AttachmentNotAccepted Code = "AttachmentNotAccepted"
	// A parameter that must stay below another (x-pacto-below) and does not.
	ParameterNotBelow Code = "ParameterNotBelow"
	// A configuration's env (pactoVersion 2.6) that maps a key its offering
	// does not give the workload, or gives two keys one name.
	ConnectionEnvInvalid Code = "ConnectionEnvInvalid"
	// An offering parameter schema past the size bounds
	// (schemax.CheckBounds).
	SchemaTooLarge Code = "SchemaTooLarge"
	// A consumer's reference to an offering that names no digest.
	OfferingRefNotPinned Code = "OfferingRefNotPinned"
	// EnvironmentOfferingNotCluster: an environment names an offering that
	// produces no cluster (515-S13).
	EnvironmentOfferingNotCluster Code = "ENVIRONMENT_OFFERING_NOT_CLUSTER"
	// TargetNotAllowed: a value outside the target list of a parameter
	// marked x-pacto-provider-config (515-S13).
	TargetNotAllowed Code = "TargetNotAllowed"
	// An import overlay that would widen the publisher's parameter space
	// (schemax.Narrows).
	OverlayWidens Code = "OverlayWidens"
	// A block whose signature verifies, signed by a publisher the
	// installation does not trust (blocks.publishers).
	// A delivery applier (Flux, Argo CD) source that claims a cluster and
	// namespace another applier source claims.
	ApplierOverlap Code = "ApplierOverlap"
	// A cache asked for more than one replica with no persistence: each
	// replica needs a volume, so the request would run one server.
	ReplicasNeedPersistence Code = "ReplicasNeedPersistence"

	// Delivery family: operations, decisions, principals and the dashboard's
	// delivery API.
	NoPrincipal          Code = "NoPrincipal"
	SelfPrincipal        Code = "SelfPrincipal"
	NotAPerson           Code = "NotAPerson"
	AgentsMayNotApprove  Code = "AgentsMayNotApprove"
	ApproveFromCLI       Code = "ApproveFromCLI"
	OverrideFromCLI      Code = "OverrideFromCLI"
	FreshLoginRequired   Code = "FreshLoginRequired"
	AuthTimeUnavailable  Code = "AuthTimeUnavailable"
	NotYourTeam          Code = "NotYourTeam"
	NoOwnerTeam          Code = "NoOwnerTeam"
	OwnChange            Code = "OwnChange"
	CannotUpdateWorkload Code = "CannotUpdateWorkload"
	ApproverUnverified   Code = "ApproverUnverified"
	ApproverMismatch     Code = "ApproverMismatch"
	NoApprovalRights     Code = "NoApprovalRights"
	PolicyUnknown        Code = "PolicyUnknown"
	DecisionsNotServed   Code = "DecisionsNotServed"
	NotHeld              Code = "NotHeld"
	OtherIntent          Code = "OtherIntent"
	NotADecision         Code = "NotADecision"
	AlreadyShipped       Code = "AlreadyShipped"
	NeedsApproval        Code = "NeedsApproval"
	AskedAgain           Code = "AskedAgain"
	TooLate              Code = "TooLate"
	UnknownType          Code = "UnknownType"
	UnknownVersion       Code = "UnknownVersion"
	WrongFacet           Code = "WrongFacet"
	NotPermitted         Code = "NotPermitted"
	NoStage              Code = "NoStage"
	PointerMoved         Code = "PointerMoved"
	PointerBusy          Code = "PointerBusy"
	LevelMoved           Code = "LevelMoved"
	ProvisionFromMoved   Code = "ProvisionFromMoved"
	StageFrozen          Code = "StageFrozen"
	// StagePaused: a decision on a change whose Stage the promoter is down or
	// degraded for (R10-03): nothing applies until it reads the Stage again.
	StagePaused           Code = "StagePaused"
	InvalidDigest         Code = "InvalidDigest"
	FailedDigest          Code = "FailedDigest"
	UnboundRollback       Code = "UnboundRollback"
	NoObservedDigest      Code = "NoObservedDigest"
	NoPublisher           Code = "NoPublisher"
	NoUpstreamRecords     Code = "NoUpstreamRecords"
	InvalidRecord         Code = "InvalidRecord"
	ReasonRequired        Code = "ReasonRequired"
	CauseUnconfirmed      Code = "CauseUnconfirmed"
	ApplierConflict       Code = "ApplierConflict"
	ApplierUnknown        Code = "ApplierUnknown"
	GateFailed            Code = "GateFailed"
	Unplannable           Code = "Unplannable"
	Refused               Code = "Refused"
	ClusterRefused        Code = "ClusterRefused"
	LifecycleInvalid      Code = "LifecycleInvalid"
	LifecycleNotFound     Code = "LifecycleNotFound"
	LifecycleUnresolved   Code = "LifecycleUnresolved"
	DeliveryNotInstalled  Code = "DeliveryNotInstalled"
	ClusterUnreachable    Code = "ClusterUnreachable"
	ClusterUnknown        Code = "ClusterUnknown"
	ClusterNeedsStage     Code = "ClusterNeedsStage"
	ClusterNotReviewable  Code = "ClusterNotReviewable"
	ClusterReviewFailed   Code = "ClusterReviewFailed"
	ClusterKeyMismatch    Code = "ClusterKeyMismatch"
	RemoteClusterReadOnly Code = "RemoteClusterReadOnly"
	RecordsUnreadable     Code = "RecordsUnreadable"
	PermissionCheckFailed Code = "PermissionCheckFailed"
	NotFound              Code = "NotFound"
	OutOfScope            Code = "OutOfScope"
	// Admission: what the chart's delivery admission policies refuse.
	ActorMismatch         Code = "ActorMismatch"
	OperationInvalid      Code = "OperationInvalid"
	WrittenByPacto        Code = "WrittenByPacto"
	PointerGuarded        Code = "PointerGuarded"
	ControllerOutOfBounds Code = "ControllerOutOfBounds"
	// A classical signature on a kind the trust config's requirePostQuantum
	// lists.
	PostQuantumSignatureRequired Code = "PostQuantumSignatureRequired"
	// A signed declaration read under a tag it was not signed for, or older
	// than one the reader verified before.
	DeclarationReplayed Code = "DeclarationReplayed"
	// A credential for a break-glass ServiceAccount other than the
	// promoter's windowed token.
	BreakGlassCredentialRefused Code = "BreakGlassCredentialRefused"
	// A way to make the composition installer ServiceAccount act by anyone
	// but Crossplane core and Pacto's own identities.
	InstallerAccountRefused Code = "InstallerAccountRefused"
	// A member's hand-off intent changing an object another intent stream
	// wrote, or creating one the hub's placement policy does not place on
	// that member.
	HandoffOutOfScope Code = "HandoffOutOfScope"
	// A member's hand-off intent naming an offering or adapter outside the
	// hub's registry.
	HandoffRepositoryNotAllowed Code = "HandoffRepositoryNotAllowed"
	// Adoption: what the operator reports about a declared application.
	AdoptionDeclarationInvalid Code = "AdoptionDeclarationInvalid"
	GateNotReachable           Code = "GateNotReachable"
	SourceOwnedByParent        Code = "SourceOwnedByParent"
	// Adoption plan: why Pacto cannot plan the OCI switch of a declared
	// application.
	ApplierOutsideStageNamespace Code = "ApplierOutsideStageNamespace"
	SourceNotMediated            Code = "SourceNotMediated"
	NoSignedBundle               Code = "NoSignedBundle"
	DeliveryNotEnabled           Code = "DeliveryNotEnabled"
	ReadOnlyProfile              Code = "ReadOnlyProfile"
	SourceURLHasCredentials      Code = "SourceURLHasCredentials"
	SourceNotAllowedByProject    Code = "SourceNotAllowedByProject"
	// PromotionOwned: another tool's promoter owns promotion here, so the
	// operator plans no switch.
	PromotionOwned Code = "PromotionOwned"
	// AdoptionSourceMismatch: the source the promoter recorded to return to
	// differs from the one the adopt carried, so it plans no release.
	AdoptionSourceMismatch Code = "AdoptionSourceMismatch"
	// AdoptionTargetAmbiguous: the name an adoption plan asks for matches
	// more than one Application, Kustomization or HelmRelease.
	AdoptionTargetAmbiguous Code = "AdoptionTargetAmbiguous"
	// Vulnerabilities: what pacto.vulnerabilities refuses or holds a
	// promote with.
	VulnerabilityBlocksPromotion Code = "VulnerabilityBlocksPromotion"
	VulnerabilityUnknown         Code = "VulnerabilityUnknown"
	ScanTooOld                   Code = "ScanTooOld"
	EvidenceUnsigned             Code = "EvidenceUnsigned"
	// Waves: what pacto.waves waits or holds a promote with.
	WavePending  Code = "WavePending"
	WaveFailed   Code = "WaveFailed"
	WavesUnknown Code = "WavesUnknown"
	// Error budget: what pacto.errorbudget holds a promote with.
	ErrorBudgetLow     Code = "ErrorBudgetLow"
	ErrorBudgetUnknown Code = "ErrorBudgetUnknown"
	// ForeignWriter: a promote found its applier's version field holding a
	// value it did not write and froze the Stage.
	ForeignWriter Code = "ForeignWriter"
	// GateRemoved: the gate annotation of an object Pacto gated was
	// removed; the adoptions statement records it as an unverified gate.
	GateRemoved Code = "GateRemoved"

	// Member family: what a member cluster refuses at intake and what the
	// hub refuses a member plan or request with.
	NotForThisCluster        Code = "NotForThisCluster"
	RequestExpired           Code = "RequestExpired"
	AmbiguousStage           Code = "AmbiguousStage"
	OutsideAllowlist         Code = "OutsideAllowlist"
	NotAllowedHere           Code = "NotAllowedHere"
	MemberRequestNeedsPerson Code = "MemberRequestNeedsPerson"
	NotAMember               Code = "NotAMember"
	StageOrMembers           Code = "StageOrMembers"
	MemberRecorderUnknown    Code = "MemberRecorderUnknown"
	DigestRequired           Code = "DigestRequired"
	MemberTakesNoRequests    Code = "MemberTakesNoRequests"
	IssuerNotAccepted        Code = "IssuerNotAccepted"
	PlacementUnknown         Code = "PlacementUnknown"
	MemberNotPlaced          Code = "MemberNotPlaced"
	NoMembers                Code = "NoMembers"

	// Sign-in family: the dashboard's session guard and token sign-in.
	LoginRequired                 Code = "LoginRequired"
	LoginNotConfigured            Code = "LoginNotConfigured"
	BearerRefused                 Code = "BearerRefused"
	TokenAudienceRequired         Code = "TokenAudienceRequired"
	SignInLinkNeedsDashboardToken Code = "SignInLinkNeedsDashboardToken"
	SignInLinkReadsFleet          Code = "SignInLinkReadsFleet"
	IdentityRequired              Code = "IdentityRequired"

	// Call family: Pacto could not finish a call.
	ArgumentInvalid      Code = "ArgumentInvalid"
	InterfaceUnavailable Code = "InterfaceUnavailable"
	CallFailed           Code = "CallFailed"
	CursorExpired        Code = "CursorExpired"
	CursorInvalid        Code = "CursorInvalid"
	FeedbackRateLimited  Code = "FeedbackRateLimited"
	// NoSource: a command that reads a fleet source was given none, so its
	// answer would only say it read nothing (product review #706, C6).
	NoSource Code = "NoSource"
	// ToolNotGranted: the agent-access grant that names the caller lists
	// no such tool (WrittenOutsideBlock's sibling on the MCP side).
	ToolNotGranted Code = "ToolNotGranted"
	// ToolNotServed: the server lists the tool so an agent knows it exists,
	// and another pacto mcp serves it (product review #706, B3).
	ToolNotServed Code = "ToolNotServed"
	// ToolMerged: the tool folded into another, whose argument selects the
	// old answer (decision D10); the old name goes in the next release.
	ToolMerged Code = "ToolMerged"
	// A federated read whose path already holds the child installation, or
	// that went through the most installations a read may.
	FederationCycle         Code = "FederationCycle"
	FederationDepthExceeded Code = "FederationDepthExceeded"
	// BlockUndecodable: the registry answered with the artifact a reference
	// pins, and it does not decode as a block of the kind its repository
	// holds (unified audit W23): never a registry or credentials problem.
	BlockUndecodable Code = "BlockUndecodable"

	// Info family: notes a value check reports beside its refusals.
	AllowedListUnchecked        Code = "ALLOWED_LIST_UNCHECKED"
	DependencyOfferingUnchecked Code = "DEPENDENCY_OFFERING_UNCHECKED"
	SecretValueUnchecked        Code = "SECRET_VALUE_UNCHECKED"
	AvailabilityUnchecked       Code = "AVAILABILITY_UNCHECKED"
	LimitsUnchecked             Code = "LIMITS_UNCHECKED"
	// ConnectionOutputsUndeclared: a consumer's configuration names an
	// offering whose outputs declare nothing a claim gives the workload, so
	// Pacto wires no connection for it.
	ConnectionOutputsUndeclared Code = "ConnectionOutputsUndeclared"
	// ConnectionNowPart: a provision plan's new revision drops connections
	// the running revision gave the workload, because their configuration
	// is now a part of another.
	ConnectionNowPart      Code = "ConnectionNowPart"
	WavesMismatch          Code = "WAVES_MISMATCH"
	ExtensionNotPortable   Code = "EXTENSION_NOT_PORTABLE"
	AdapterPartialCoverage Code = "ADAPTER_PARTIAL_COVERAGE"
	ExtensionNotApplied    Code = "EXTENSION_NOT_APPLIED"
	OfferingNotPortable    Code = "OFFERING_NOT_PORTABLE"
	CompositesUnchecked    Code = "COMPOSITES_UNCHECKED"
	// StageUnread: a Stage plan could not read whether a Stage of its name
	// written by hand runs. StageHandWritten: one runs, and the plan says
	// whether publishing adopts it (adopts names its uid) or leaves it.
	StageUnread      Code = "STAGE_UNREAD"
	StageHandWritten Code = "STAGE_HAND_WRITTEN"
	// PlacementHandWritten: a placement plan read a placement policy pushed
	// by hand at the tag placement beside the delivery policy, and says
	// whether publishing adopts it (adopts names its digest).
	PlacementHandWritten Code = "PLACEMENT_HAND_WRITTEN"
	// RouteServesNoEnvironment: a route through a shared gateway whose
	// gateway and service run in no environment in common, so the route
	// answers nowhere.
	RouteServesNoEnvironment Code = "RouteServesNoEnvironment"
	// VersionOutOfRange: a block the review adds or changes uses a
	// version the service's dependency on it does not accept.
	VersionOutOfRange Code = "VersionOutOfRange"
	// PlannedOnCheckout: a service edit planned on its checkout, whose
	// publish writes the folder (cold test r12 B7).
	PlannedOnCheckout Code = "PlannedOnCheckout"
	// DataKept: a retire deletes the resource of a stateful offering and
	// keeps its data on purpose (deletionPolicy Orphan); the note lists
	// what it keeps and the delete-data operation that removes it.
	DataKept Code = "DATA_KEPT"
	// CertificateNeverServed: a certificate attached to a route through a
	// shared gateway, which serves its own certificate, so the route's is
	// never served (cold test r14 C21). Retired: per-host listeners on the
	// shared gateway serve a route's own certificate, so nothing emits it;
	// it stays because the codes are append only.
	CertificateNeverServed Code = "CERTIFICATE_NEVER_SERVED"
	// StateStillStateless: the change adds a database, a bucket or a volume
	// while the contract still declares a stateless, ephemeral service
	// (cold test r14 M26).
	StateStillStateless Code = "STATE_STILL_STATELESS"
	// GatewayUnknown: a route names a gateway service the registry does not
	// hold, or a service that owns no gateway (cold test r14 M25).
	GatewayUnknown Code = "GatewayUnknown"
	// HostNeedsDnsRecord: a host a certificate or a route serves that Pacto
	// creates no DNS record for (cold test r14 B3, a dashboard check).
	HostNeedsDnsRecord Code = "HostNeedsDnsRecord"
	// GatewayNotRunning: the gateway a route goes through does not run in an
	// environment the service runs in yet (cold test r14 B3, a dashboard check).
	GatewayNotRunning Code = "GatewayNotRunning"
	// WorkloadNeedsTls: a certificate on a block the app connects to that
	// changes the app's workload (cold test 16 C1, a dashboard check).
	WorkloadNeedsTls Code = "WorkloadNeedsTls"
	// GatewayCertMissing: an address through a shared gateway that no
	// certificate of the gateway covers (cold test 16 C1, a dashboard check).
	GatewayCertMissing Code = "GatewayCertMissing"
	// NoBackup: a database that keeps no backup in an environment (cold test
	// r14 C5, a dashboard check).
	NoBackup Code = "NoBackup"
	// ConnectionSecretUnread: a data block the change adds gives the
	// workload a connection Secret it must read (cold test 18 R18-26a).
	ConnectionSecretUnread Code = "ConnectionSecretUnread"
	// GoldenPathRefNotPinned: a golden path named by no digest (cold test r13 C30).
	GoldenPathRefNotPinned Code = "GoldenPathRefNotPinned"
	// SecretInBlock: a building block carries what reads as a credential
	// (a private key, a cloud key, a token, a password in a connection
	// string or on a secret-named field). The refusal names the file, line,
	// detector and a fingerprint, never the value.
	SecretInBlock Code = "SecretInBlock"
	// BudgetExceeded: a plan's monthly estimate, with every claim the
	// installation holds, is over the installation's budget, or part of it
	// has an unknown cost. AllowanceExceeded: a plan draws more of a
	// provider's free allowance than its limit. A person confirms either;
	// an agent never does.
	BudgetExceeded    Code = "BudgetExceeded"
	AllowanceExceeded Code = "AllowanceExceeded"
)

// Plan notes of cold test r18 and unified audit round 2.
const (
	// CertificateUnattached: a certificate attached to the service itself,
	// which no field of the contract records, so the plan's declarations
	// carry no trace of the attachment (cold test r18 R18-1).
	CertificateUnattached Code = "CERTIFICATE_UNATTACHED"
	// AccountExcluded: an offering's allowedAccounts leaves out an account
	// that a current environment's adapter or producer uses (cold test r18
	// R18-14, unified audit V21).
	AccountExcluded Code = "ACCOUNT_EXCLUDED"
	// AccountsUnchecked: an allowedAccounts restriction whose producers name
	// no account Pacto could read, so what it leaves out is unknown.
	AccountsUnchecked Code = "ACCOUNTS_UNCHECKED"
	// AdaptersMustFollow: an interface change of the core that adapters
	// implementing it must follow before an offering binds the new version
	// (unified audit V21).
	AdaptersMustFollow Code = "ADAPTERS_MUST_FOLLOW"
	// DraftMoved: a draft that moved since it was made: a newer version was
	// published than the one it was made on (the plan's note, R15-fields), or
	// another tab or window changed, published or discarded it (unified
	// audit V02).
	DraftMoved Code = "DraftMoved"
	// ConformanceUnknown: the conformance proofs of the adapter a change
	// binds could not be read or verified, so whether it conforms is
	// unknown (R15-fields: the server's code, never a client match of the
	// note's words).
	ConformanceUnknown Code = "ConformanceUnknown"
	// LadderUnassigned: a platform map whose every ladder is ruled by an
	// assignment, with no default rule and no ladder named default, so a
	// service no rule matches follows no ladder.
	LadderUnassigned Code = "LadderUnassigned"
	// NothingToUndo: an operation an undo is asked of left nothing to undo:
	// it moved nothing, or the Stage no longer runs what it changed in a way
	// a rollback or a promote back can undo (R15-fields).
	NothingToUndo Code = "NothingToUndo"
)

// EnvironmentDeclareCLI and EnvironmentDeclareMCP are how a service
// declares the environment an EnvironmentNotDeclared refusal names, the
// one step the catalog and every live refusal fill in (unified audit
// R5-35), with the values its offering requires (the default vcluster's
// class has no default, unified audit R12-34).
const (
	EnvironmentDeclareCLI = "pacto block plan service/<service> --set 'add_environments=[{\"name\":\"<environment>\",\"offering\":{\"ref\":\"<environment offering>\",\"compatibility\":\"<range>\",\"values\":{\"class\":\"<class>\"}}}]' --registry " + RegistryPlaceholder
	EnvironmentDeclareMCP = `pacto_block_plan {"kind":"service","name":"<service>","edit":{"add_environments":[{"name":"<environment>","offering":{"ref":"<environment offering>","compatibility":"<range>","values":{"class":"<class>"}}}]},"registry":"` + RegistryPlaceholder + `"}`
)

// sameCommand and sameTool open the next step of a refusal a corrected
// call fixes: the caller's own command or call with the argument the path
// names, which the CLI (Refusal.ForCommand), MCP and the block planner
// fill in with the caller's own arguments (unified audit R5-35, RC18).
const (
	sameCommand = "the same command"
	sameTool    = "the same tool"
)

// Shared next steps and MCP tools.
const (
	// unpinnedNext and unpinnedMCP are the one next step of an unpinned
	// reference, a block's or an offering's alike (unified audit R9-32):
	// the listing answers every reference pinned to its digest.
	unpinnedNext  = "pin the reference to its digest, oci://<repository>:<version>@sha256:<digest>; the digests: pacto block list --registry " + RegistryPlaceholder + "; every reference of a service folder at once: pacto lock"
	unpinnedMCP   = `pacto_block_list {"registry":"` + RegistryPlaceholder + `"}, which answers every reference pinned to its digest`
	declareDryRun = `pacto_block_plan {"kind":"service","start":{"workload":"<service>"},"registry":"` + RegistryPlaceholder + `"}`
	acceptDryRun  = `pacto_block_plan {"kind":"service","name":"<service>","accept":[]}`
	createDryRun  = `pacto_block_plan {"kind":"golden-path","name":"<service>","start":{"golden_path":"<ref>"}}`
	// replan keeps the caller's flow (cold test r12 C26): an edit is planned
	// again as the same edit, never as a new workload.
	replan   = "pacto_block_plan with the same kind, name and change you planned, then pass the intentDigest it answers"
	opPlan   = "pacto_delivery_operation_plan"
	readOnly = "pacto_delivery_get"
	explain  = "pacto_delivery_explain"
	status   = "pacto_delivery_status"
	// onBehalf: the person an agent acts for is part of its request; only
	// they can say who they are, so the agent asks before it plans again.
	onBehalf = "ask the person you act for which cluster user they are, then pacto_delivery_operation_plan with " +
		"on_behalf_of set to that user and propose with its intent digest"
	nextDeclare   = "pacto block plan service --start workload:<service> --registry " + RegistryPlaceholder
	nextPlan      = "pacto delivery plan --service <service> --environment <environment> --to <digest>"
	nextExplain   = "pacto delivery explain <operation>"
	nextLogin     = "pacto login " + RegistryPlaceholder
	nextMember    = "pacto delivery plan --service <service> --environment <environment> --to <digest> --member <member>"
	nextStatus    = "pacto delivery status --service <service>"
	nextCreate    = "pacto init --from <golden path>"
	nextProvision = "pacto delivery explain <operation>"
	impactNext    = "pacto impact <old> <new>, then keep what the consumers use or coordinate with their owners"
	nextInUse     = "pacto block get <ref>, then move or retire what uses it"
	// nextSeed and askRegistry fill an empty registry (cold test r12 B6):
	// a person imports the starter catalog, or the platform team names the
	// registry that holds the blocks.
	nextSeed    = "pacto block starter --registry " + RegistryPlaceholder + " --sign-key <installation key>, or ask " + PlatformTeam + " which registry holds your blocks"
	askRegistry = "ask the person which registry holds your blocks, or to run pacto block starter --registry " + RegistryPlaceholder + " --sign-key <installation key>; then pacto_block_list {\"registry\":\"" + RegistryPlaceholder + "\"}"
)

// catalog is every entry, grouped by family in Families order.
var catalog = []Entry{
	// write
	{Code: PlanStale, Family: FamilyWrite, Meaning: "Pacto checked that the intent digest passed is the one of the plan as it stands now, and the plan had changed", Next: "plan again, review the fresh plan and pass its intent digest", MCP: replan + ", or " + opPlan + " again for an operation"},
	{Code: IntentRequired, Family: FamilyWrite, Meaning: "Pacto checked that a write carries the intent digest of a reviewed plan, and none was passed", Next: "plan, review the plan, then publish it with the intent digest the plan answers: pacto block plan <kind>/<name>", MCP: replan},
	{Code: WorkloadNotFound, Family: FamilyWrite, Meaning: "Pacto checked the clusters it reads for the workload the declaration names and found none", Next: "pacto fleet search <service>", MCP: "pacto_fleet_search"},
	{Code: WorkloadAmbiguous, Family: FamilyWrite, Meaning: "Pacto checked the clusters it reads for the workload the declaration names and found more than one", Next: "see the namespaces that run it: pacto fleet search <service>, then pacto block plan service --start workload:<service> --namespace <namespace>", MCP: "pacto_fleet_search with the service name to see the namespaces that run it, then pacto_block_plan {\"kind\":\"service\",\"start\":{\"workload\":\"<service>\"}} naming the namespace"},
	{Code: AlreadyDeclared, Family: FamilyWrite, Meaning: "Pacto checked the registry for a declared version of the service and found one", Next: "pacto block plan service/<service> --proposed", MCP: acceptDryRun},
	{Code: RangeNotProposed, Family: FamilyWrite, Meaning: "Pacto checked what the clusters it reads propose for the accepted range and found no proposal", Next: nextDeclare, MCP: declareDryRun},
	{Code: NoRegistry, Family: FamilyWrite, Meaning: "Pacto checked for a registry to write to and none was given or configured", Next: sameCommand + " with --registry " + RegistryPlaceholder, MCP: sameTool + " with registry set to " + RegistryPlaceholder},
	{Code: RegistryUnreadable, Family: FamilyWrite, Meaning: "Pacto checked the registry before writing and could not read it"}, // Next and MCP: UnreadableNext (init)
	{Code: IndexMissing, Family: FamilyWrite, Meaning: "Pacto checked the registry for its organization index and found none, so no block is published there yet", Next: nextSeed, MCP: askRegistry, Person: true, Owner: PlatformTeam},
	{Code: VersionConflict, Family: FamilyWrite, Meaning: "Pacto checked that the version it writes is still free and another write took it first", Next: "plan again on the version the registry now holds", MCP: declareDryRun},
	{Code: SignerNotAllowed, Family: FamilyWrite, Meaning: "Pacto checked that the signer may write this version and it may not", Next: "sign as a publisher the installation allows, or ask its owner to allow the signer", MCP: declareDryRun},
	{Code: SignerUnverified, Family: FamilyWrite, Meaning: "Pacto checked the signature of the version it starts from and could not verify it", Next: nextDeclare + " --verbose", MCP: declareDryRun},
	{Code: DraftNotFound, Family: FamilyWrite, Meaning: "Pacto checked the registry for the draft named and found none", Next: "pacto block plan service/<service> --proposed", MCP: acceptDryRun},
	{Code: ExceptionNotFound, Family: FamilyWrite, Meaning: "Pacto checked the newest published version for an exception of the vulnerability to withdraw and found none in force", Next: "pacto fleet affected <vulnerability>", MCP: "pacto_fleet_affected"},
	{Code: ExecuteNeedsStdio, Family: FamilyWrite, Meaning: "Pacto checked where the write runs: writing with this key runs only over stdio on your machine", Next: "run it from the CLI on your machine, or call it on pacto mcp --transport stdio there", MCP: "ask the person to run it from the CLI on their machine, or to connect you to pacto mcp --transport stdio there, then call again"},
	{Code: BaselineNeedsMigration, Family: FamilyWrite, Meaning: "Pacto checked the version a declaration starts from and it needs a migration first", Next: "pacto migrate", MCP: declareDryRun},
	{Code: BundleRepoMismatch, Family: FamilyWrite, Meaning: "Pacto checked that the bundle belongs to the repository it writes to and it does not", Next: "pass the --registry the service publishes to", MCP: declareDryRun},
	{Code: RepositoryUnknown, Family: FamilyWrite, Meaning: "Pacto checked for the Git repository of the service and found none", Next: "pass --repository <url>", MCP: declareDryRun},
	{Code: RepositoryUnconfirmed, Family: FamilyWrite, Meaning: "Pacto checked that the Git repository of the service is confirmed and it is only inferred", Next: "pass --repository <url> to confirm it", MCP: declareDryRun},
	{Code: GitHostUnknown, Family: FamilyWrite, Meaning: "Pacto checked the Git host of the repository and it knows no pull request API for it", Next: "open the pull request by hand from the written draft", MCP: declareDryRun},
	{Code: GitTokenMissing, Family: FamilyWrite, Meaning: "Pacto checked for a Git token to open the pull request with and found none", Next: "set GITHUB_TOKEN or GITLAB_TOKEN and run the declaration again", MCP: declareDryRun},
	{Code: PullRequestFailed, Family: FamilyWrite, Meaning: "Pacto checked the pull request it opened and the Git host refused it", Next: "open the pull request by hand from the written draft", MCP: declareDryRun},
	{Code: PullRequestNeedsLocalToken, Family: FamilyWrite, Meaning: "Pacto checked where the pull request runs: it runs only where your Git token is", Next: "pacto block publish service --start workload:<service> --pr", MCP: declareDryRun},
	{Code: NotAllowed, Family: FamilyWrite, Meaning: "Pacto checked that the caller may make this change and the cluster says they may not", Next: "ask a person who may update the workload to run the command", MCP: declareDryRun},
	{Code: ReviewFailed, Family: FamilyWrite, Meaning: "Pacto checked who the caller is with the cluster and the review failed", Next: "sign in again, then retry", MCP: declareDryRun},
	{Code: AcceptNothingProposed, Family: FamilyWrite, Meaning: "Pacto checked the draft for proposed changes and found none to accept", Next: nextDeclare, MCP: declareDryRun},
	{Code: NothingToChange, Family: FamilyWrite, Meaning: "Pacto checked the edit against the published version and it changes nothing, so it plans no new version", Next: "set a value that differs from the published one; the published version stays as it is", MCP: "pacto_block_get"},
	{Code: FieldNotAcceptable, Family: FamilyWrite, Meaning: "Pacto checked the fields of the request and one is not accepted for this subject", Next: "drop the field and plan again", MCP: declareDryRun},
	{Code: BreakNotAnnounced, Family: FamilyWrite, Meaning: "Pacto checked whether the accepted change breaks consumers and the break is not announced", Next: "pacto block plan service/<service> --break <provider>@<version> --from <provider checkout>", MCP: acceptDryRun},
	{Code: NotPublished, Family: FamilyWrite, Meaning: "Pacto checked the registry for the published version and found none", Next: "publish it first; a block: pacto block publish --plan plan.json; a service folder: pacto ci --publish <dir>", MCP: "pacto_block_plan, then pacto_block_publish with its intent digest"},
	{Code: PersonSigningUnavailable, Family: FamilyWrite, Meaning: "Pacto checked for a person's signing login and this host offers none", Next: "on your own machine, run pacto block publish service/<service>", MCP: acceptDryRun},
	{Code: OwnerRequired, Family: FamilyWrite, Meaning: "Pacto checked that the claim names its owning team and it names none", Next: "pacto block plan service --start external:<identity> --owner <team>", MCP: declareDryRun},
	{Code: ExternalMismatch, Family: FamilyWrite, Meaning: "Pacto checked the repository of the claim and it holds another external system", Next: "pacto block plan service/<another service> --start external:<identity>", MCP: declareDryRun},
	{Code: ExternalUnknown, Family: FamilyWrite, Meaning: "Pacto checked the external identity the claim names and found none", Next: "pacto fleet search <identity>", MCP: "pacto_fleet_search"},
	{Code: ClaimRepositoryInferred, Family: FamilyWrite, Meaning: "Pacto checked where the claim publishes and it would publish under the inferred namespace", Next: "pass --registry " + RegistryPlaceholder + " outside pacto-inferred", MCP: declareDryRun},
	{Code: OfferingInvalid, Family: FamilyWrite, Meaning: "Pacto checked the offering contract and it does not validate", Next: "pacto validate <offering>", MCP: "pacto_check"},
	{Code: OfferingSchemaOpen, Family: FamilyWrite, Meaning: "Pacto checked that the offering's parameters are a closed space and they are open", Next: "close the offering's parameter schema (additionalProperties: false) and publish it again", MCP: "pacto_check"},
	{Code: OfferingSourceInvalid, Family: FamilyWrite, Meaning: "Pacto checked the source of the offering and it is no contribution", Next: "pass --from <contribution ref>", MCP: declareDryRun},
	{Code: OfferingSourceUnverified, Family: FamilyWrite, Meaning: "Pacto checked the producer signature of the offering and no producer key verified it", Next: "ask the producer to sign the offering with a key the installation trusts", MCP: declareDryRun},
	{Code: OfferingMismatch, Family: FamilyWrite, Meaning: "Pacto checked the name the bundle offers and it is another offering", Next: "accept the offering the bundle names", MCP: declareDryRun},
	{Code: VersionRequired, Family: FamilyWrite, Meaning: "Pacto checked that the acceptance names a version and it names none", Next: "pass --version <semver>", MCP: declareDryRun},
	{Code: TemplateNotFound, Family: FamilyWrite, Meaning: "Pacto checked the template catalog for the template named and found none", Next: "pacto fleet search <template>", MCP: "pacto_fleet_search"},
	{Code: TemplateCatalogUnset, Family: FamilyWrite, Meaning: "Pacto checked for a template catalog to read and none is configured", Next: "configure the installation's template catalog", MCP: "pacto_fleet_search"},
	{Code: TemplateCatalogUnavailable, Family: FamilyWrite, Meaning: "Pacto checked the template catalog and could not read it", Next: "retry once the template catalog is reachable", MCP: "pacto_fleet_search"},
	{Code: TemplateSourceUnverified, Family: FamilyWrite, Meaning: "Pacto checked where the golden path comes from and it is outside the catalog the installation configured", Next: "accept the golden path from the configured catalog", MCP: declareDryRun},
	{Code: ServiceExists, Family: FamilyWrite, Meaning: "Pacto checked the registry for the service name and a service already holds it", Next: "pick another service name", MCP: createDryRun},
	{Code: GoldenPathNotDeclared, Family: FamilyWrite, Meaning: "Pacto checked the golden paths your view declares and the one named is not among them", Next: "pacto fleet search --template", MCP: "pacto_fleet_search"},
	{Code: GoldenPathRefNotPinned, Family: FamilyWrite, Meaning: "Pacto checked the golden path reference and it names no digest, so what it resolves to may change: a service is created only from a golden path pinned by digest", Next: "each golden path with its pinned ref: pacto block list --kind golden-path", MCP: `pacto_block_list {"kind":"golden-path"}`},
	{Code: GoldenPathUnknown, Family: FamilyWrite, Meaning: "Pacto checked the golden path named and could not resolve it", Next: "pacto fleet search --template", MCP: "pacto_fleet_search"},
	{Code: RepositoryOutsideRegistry, Family: FamilyWrite, Meaning: "Pacto checked the repository of the created service and it is outside the installation registry", Next: nextCreate, MCP: createDryRun},
	{Code: DraftNotOffered, Family: FamilyWrite, Meaning: "Pacto checked how a shared dashboard claims: it claims only with the person's own signature, so it offers no draft", Next: "pacto block publish service --start external:<identity> --owner <team> --draft", MCP: declareDryRun},
	{Code: OwnerSignerNotPerson, Family: FamilyWrite, Meaning: "Pacto checked who sets the owner: an agent, CI or workload identity never sets one, whoever it acts for", Next: OwnerTeam + " publishes the plan: " + PersonPublishCommand, Person: true, Owner: OwnerTeam},
	{Code: OwnerSignerNotAllowed, Family: FamilyWrite, Meaning: "Pacto checked the owner policy and the signer is no member of the current owner and no default approver", Next: "a member of the current owning team publishes the plan: " + PersonPublishCommand},
	{Code: OwnerPolicyUnverified, Family: FamilyWrite, Meaning: "Pacto checked for a verified owner policy and read none, so who may set the owner is unknown", Next: "publish a signed owner policy, then plan again", MCP: declareDryRun},
	{Code: OwnerSignerUnverified, Family: FamilyWrite, Meaning: "Pacto checked the signer of the bundle or of the owner before it and could not verify it", Next: nextDeclare + " --verbose", MCP: declareDryRun},
	{Code: BlockRefNotPinned, Family: FamilyWrite, Meaning: "Pacto checked that every block a block requires is pinned to a digest and one names only a tag or a range", Next: unpinnedNext, MCP: unpinnedMCP},
	{Code: BlockCycle, Family: FamilyWrite, Meaning: "Pacto checked what the blocks require of each other and a block requires itself through the others", Next: "remove one requirement of the cycle the path names", MCP: "pacto_block_get"},
	{Code: VersionInUse, Family: FamilyWrite, Meaning: "Pacto checked what uses the service version and something still does", Next: nextInUse, MCP: "pacto_block_get"},
	{Code: OfferingInUse, Family: FamilyWrite, Meaning: "Pacto checked what uses the offering and something still does", Next: nextInUse, MCP: "pacto_block_get"},
	{Code: GoldenPathInUse, Family: FamilyWrite, Meaning: "Pacto checked what uses the golden path and something still does", Next: nextInUse, MCP: "pacto_block_get"},
	{Code: LadderInUse, Family: FamilyWrite, Meaning: "Pacto checked what uses the ladder and something still does", Next: nextInUse, MCP: "pacto_block_get"},
	{Code: EnvironmentInUse, Family: FamilyWrite, Meaning: "Pacto checked what uses the environment and something still does", Next: nextInUse, MCP: "pacto_block_get"},
	{Code: CatalogInUse, Family: FamilyWrite, Meaning: "Pacto checked what uses the shared catalog and something still does", Next: nextInUse, MCP: "pacto_block_get"},
	{Code: BlockInUse, Family: FamilyWrite, Meaning: "Pacto checked what uses the block and something still does", Next: nextInUse, MCP: "pacto_block_get"},
	{Code: NameInvalid, Family: FamilyWrite, Meaning: "Pacto checked the name of the block, service or golden path and no contract can carry it", Next: "pick a lower-case name of letters, digits and dashes, at most 63 characters", MCP: declareDryRun},
	{Code: NameTaken, Family: FamilyWrite, Meaning: "Pacto checked the repository the name points at and it already holds a block of another kind or name, or a service already holds the name", Next: "pick another name or plan a new version of the block that holds it: pacto block plan <kind>/<name>", MCP: declareDryRun},
	{Code: OriginUpgradeConflict, Family: FamilyWrite, Meaning: "Pacto checked the golden path revision the service moves to against the files the team changed, and a change of the path touches a file the team edited, a sensitive file or an offering the service still claims", Next: "merge the listed files by hand, then plan the upgrade again: pacto block plan golden-path --upgrade-origin", MCP: "pacto_block_plan"},
	{Code: TemplateFileSensitive, Family: FamilyWrite, Meaning: "Pacto checked the files a golden path writes and one changes CI, code owners, a Dockerfile or a secret reference, which only a person approves", Next: OwnerTeam + " reviews the listed files, then confirms: pacto init --from <ref> --confirm-sensitive", MCP: "pacto_block_get", Person: true, Owner: OwnerTeam},
	{Code: ClusterInterfaceMissing, Family: FamilyWrite, Meaning: "Pacto checked that an offering that produces a cluster exposes the identity Pacto reads (status.cluster.uid, status.cluster.oidcIssuer, status.cluster.memberKeyID and the kubeconfig connection key) and a field is missing", Next: "add the fields to the composite status schema and the kubeconfig connection key, annotate the definition pacto.trianalab.io/produces: cluster, then accept the offering again", MCP: "pacto_check"},
	{Code: ExportNeedsPerson, Family: FamilyWrite, Meaning: "Pacto checked, with SelfSubjectAccessReviews, that the caller may list and get each kind Pacto writes, a cluster-scoped kind cluster-wide and a namespaced one in every namespace where Pacto's objects live, and some it may not, so the chart would leave them out", Next: NamespaceAdmin + " exports, naming them: pacto export helm --pacto-namespace <namespace>; for cluster-scoped kinds they may not list, pass --allow-partial to list them in the chart's NOTES.txt", MCP: "pacto_export", Person: true, Owner: NamespaceAdmin},
	{Code: ExportClusterUnreachable, Family: FamilyWrite, Meaning: "Pacto checked that it could read every cluster it exports, the hub's approved members included, and could not read one, so the chart would be partial", Next: "fix or add the context that reaches it, or " + sameCommand + " with --allow-partial to list the cluster in the chart's NOTES.txt", MCP: "ask the person to fix or add the context that reaches it, or " + sameTool + " with allow_partial set to true to list the cluster in the chart's NOTES.txt"},
	{Code: SettingNeedsPerson, Family: FamilyWrite, Meaning: "Pacto checked the keys the change sets against the kind's schema, and one is marked x-pacto-tier: sensitive-person (who is trusted, who approves, emergency access, which agents, the write scale), which only a person changes", Next: "hand the plan to " + PlatformTeam + ", who publishes it: " + PersonPublishCommand, Person: true, Owner: PlatformTeam, Sentence: "This setting is one only a person may change, so a person publishes it, signed as themselves; an agent's change waits for them"},
	{Code: LadderCycle, Family: FamilyWrite, Meaning: "Pacto checked the upstreams of the platform map's environments and the paths of its ladders, and an environment takes its versions from itself through the others", Next: "remove one step of the cycle the path names: pacto block plan ladder/<name>", MCP: "pacto_block_plan"},
	{Code: LadderNotLinear, Family: FamilyWrite, Meaning: "Pacto checked that each step of a ladder's path takes its versions from the step before, and one names an environment the map does not hold or one whose upstreams leave the step before out", Next: "add the environment, or the step before to its upstreams: pacto block plan ladder/<name>", MCP: "pacto_block_plan"},
	{Code: EnvironmentSelfUpstream, Family: FamilyWrite, Meaning: "Pacto checked the upstreams of each environment and one names the environment itself", Next: "remove the environment from its own upstreams: pacto block plan ladder/<name>", MCP: "pacto_block_plan"},
	{Code: GateAlreadyOnStep, Family: FamilyWrite, Meaning: "Pacto checked the gates on the promotion step and a gate of the same type is already there: a step holds one gate of each type", Next: "edit the gate already on the step: pacto block plan policy/<gate>", MCP: "pacto_block_plan"},
	{Code: InterfaceInvalid, Family: FamilyWrite, Meaning: "Pacto checked the interface against the rules of a canonical core and it breaks one: the core is open, lacks the reserved extensions property, marks a field x-pacto-owner, leaves a field with neither a tier nor a default or required entry, or is not what its embedded XRD declares", Next: "fix the field the message names in the interface's core or XRD, then plan it again: pacto block plan interface/<name>", MCP: "pacto_block_plan with kind interface and the same name, after you fix the field the message names in the core or XRD"},
	{Code: ExtensionRequired, Family: FamilyWrite, Meaning: "Pacto checked the adapter's extensions schema and it requires a consumer-owned field, so a portable consumer could not use the adapter", Next: "drop the field from required: the adapter's Composition applies its own default when it is absent", MCP: "pacto_check"},
	{Code: ExtensionShadowsCore, Family: FamilyWrite, Meaning: "Pacto checked the adapter's extensions schema against the interface core and an extension carries the name of a core field", Next: "rename the extension field, or map the core field with fields in producers.yaml", MCP: "pacto_check"},
	{Code: AdapterInterfaceMismatch, Family: FamilyWrite, Meaning: "Pacto checked the interface an offering or adapter names and it differs from the one it carries: the offering's vendored core is not a byte-identical copy of the interface core at the pinned digest, or the adapter implements another interface", Next: "copy the interface core at the pinned digest into the offering unchanged, or bind an adapter of the same interface", MCP: "pacto_check"},
	{Code: ExtensionOwnerMismatch, Family: FamilyWrite, Meaning: "Pacto checked who sets the adapter extension field and the field belongs to the other owner: a consumer set a field x-pacto-owner marks platform, or a binding set a consumer-owned one", Next: FieldOwnersRule + " Move the value to its owner's place, then plan again", MCP: "pacto_block_plan again with the value moved to its owner's place: " + FieldOwnersRule},
	{Code: AdapterCoreUnmapped, Family: FamilyWrite, Meaning: "Pacto checked that the adapter maps every input of the interface core to its target and one maps to nothing: fields names no target for it and the target XRD declares no spec field of its name", Next: "map the core field in the adapter's producers.yaml fields, or declare it in the target XRD's spec", MCP: "pacto_block_test"},
	{Code: AdapterFieldTargetInvalid, Family: FamilyWrite, Meaning: "Pacto checked each target of the adapter's fields against the target XRD and one is not a declared, typed spec field: it is absent, sits under preserve-unknown fields or a Crossplane-owned field, receives two sources, has another type or takes a format into a non-string field", Next: "point the field at a declared, typed spec field of the target XRD that no other field maps to", MCP: "pacto_block_test"},
	{Code: AdapterOutputMissing, Family: FamilyWrite, Meaning: "Pacto checked that the adapter writes every output the interface declares and one is missing: a connection key absent from outputs.keys, or a required status path the target XRD's status does not declare", Next: "add the key to outputs.keys, or map the status path in outputs.status to one the target XRD reports", MCP: "pacto_block_test"},
	{Code: AdapterOutputUndeclared, Family: FamilyWrite, Meaning: "Pacto checked the adapter's own outputs and one is not the interface's: an extra connection key without the <adapterKey>. prefix, or a keyMap entry for a key the interface does not declare", Next: "prefix the extra key with the adapter key and a dot, or drop the keyMap entry", MCP: "pacto_block_test"},
	{Code: AdapterKeyConflict, Family: FamilyWrite, Meaning: "Pacto checked the adapters the offering binds and one adapter key names two adapter repositories, so the key would mean two extensions schemas", Next: "bind one adapter repository under the key in every environment, or bind the other adapter under its own key", MCP: "pacto_block_plan"},
	{Code: InterfaceNotServed, Family: FamilyWrite, Meaning: "Pacto checked which offering serves the interface the configuration references in the environment and the platform map names none", Next: "name the offering that serves the interface in that environment under the platform map's interfaces, or reference an offering directly", MCP: "pacto_block_plan"},
	{Code: InterfaceTaxonomyUnknown, Family: FamilyWrite, Meaning: "Pacto checked the interface's category and family against the closed table of the contract schema and one is not there, or the family belongs to another category", Next: "pick the category and one of its families from the table in the contract schema (interface.category, interface.family), then check it again: pacto validate", MCP: "pacto_check"},
	{Code: OfferingClaimsDirectly, Family: FamilyWrite, Meaning: "Pacto checked the offering and it declares configurations with a ref; an offering names what it needs in its core and the service that uses it makes the claims", Next: "move each ref into a core field with x-pacto-dependency and remove the configurations[].ref entries", MCP: "pacto_block_check"},

	// publish
	{Code: VersionBumpRequired, Family: FamilyPublish, Meaning: "Pacto checked that the version is newer than every published one and it is not", Next: "set service.version to a newer version and publish again", MCP: "pacto_publish_plan"},
	{Code: PublishSectionMissing, Family: FamilyPublish, Meaning: "Pacto checked the contract for a publish section and found none", Next: "add a publish section to pacto.yaml", MCP: "pacto_edit"},
	{Code: SigningNeedsTransparencyLog, Family: FamilyPublish, Meaning: "Pacto checked how the bundle is signed and keyless signing needs a transparency log", Next: "turn on the transparency log or sign with a key", MCP: "pacto_publish_plan"},
	{Code: ArtifactRepositoryShared, Family: FamilyPublish, Meaning: "Pacto checked the artifact repository and another service publishes to it", Next: "give the artifact its own repository", MCP: "pacto_publish_plan"},
	{Code: SBOMNotProduced, Family: FamilyPublish, Meaning: "Pacto checked for the SBOM the contract asks for and none was produced", Next: "produce the SBOM in the build, then publish again", MCP: "pacto_publish_plan"},
	{Code: RevisionMissing, Family: FamilyPublish, Meaning: "Pacto checked for the source revision of the build and found none", Next: "publish from a Git checkout or pass --revision", MCP: "pacto_publish_plan"},
	{Code: ContractInvalid, Family: FamilyPublish, Meaning: "Pacto checked the contract and it does not validate", Next: "pacto validate", MCP: "pacto_check"},
	{Code: NeedsPacto26, Family: FamilyPublish, Meaning: "Pacto checked the contract's pactoVersion and it is older than 2.6, which an environment's offering, an interface, service.implements and x-pacto-owner need", Next: "set pactoVersion: \"2.6\", which keeps every older field", MCP: "pacto_check"},
	{Code: LocalReference, Family: FamilyPublish, Meaning: "Pacto checked the dependencies, configurations and policies for local references and found one, which no reader of the published bundle resolves", Next: "point the reference at an OCI artifact (oci://...)", MCP: "pacto_edit"},
	{Code: LockMismatch, Family: FamilyPublish, Meaning: "Pacto checked pacto.lock against the closure it resolves now and they differ", Next: "pacto lock", MCP: "pacto_publish_plan"},
	{Code: BuildOutputNotIgnored, Family: FamilyPublish, Meaning: "Pacto checked that each SBOM the build writes inside the contract directory is left out of the bundle by .pactoignore, and one is not", Next: "add the SBOM path to .pactoignore", MCP: "pacto_publish_plan"},
	{Code: SignerUnavailable, Family: FamilyPublish, Meaning: "Pacto checked the signer the publish uses and it cannot sign here, or its key file would be published inside the bundle", Next: "make the signing key or the OIDC token available, with the key outside the contract directory, or a person publishes the plan: " + PersonPublishCommand},
	{Code: FluxSignatureUnsupported, Family: FamilyPublish, Meaning: "Pacto checked the key the deploy artifact is signed with and it is an ML-DSA key, while the Stage --propose names reads candidates from a Flux OCIRepository, which verifies ML-DSA only experimentally, so the Stage would never record the version as published", Next: "sign the deploy artifact with an ecdsa-p256 key (pacto key generate <name> --algorithm ecdsa-p256), or propose on a Stage whose candidates come from the registry", MCP: "pacto_publish_plan"},
	{Code: BuilderMissing, Family: FamilyPublish, Meaning: "Pacto checked the builders of the artifacts still to build and one is not available here", Next: "install the builder or publish where it runs", MCP: "pacto_publish_plan"},
	{Code: CheckoutNotClean, Family: FamilyPublish, Meaning: "Pacto checked the Git checkout and it has uncommitted changes to tracked files, which the stamped revision would not hold", Next: "commit the changes or pass --revision", MCP: "pacto_publish_plan"},
	{Code: DependencyRangeBroken, Family: FamilyPublish, Meaning: "Pacto checked each running consumer's compatibility range against the new version and one rejects it", Next: impactNext, MCP: "pacto_impact"},
	{Code: GuaranteeUnmet, Family: FamilyPublish, Meaning: "Pacto checked the guarantees each running consumer declares it requires and the new revision does not meet one", Next: impactNext, MCP: "pacto_impact"},
	{Code: ConsumerPolicyFailed, Family: FamilyPublish, Meaning: "Pacto checked each running consumer's contract against the changed service's new policy and one fails it", Next: impactNext, MCP: "pacto_impact"},
	{Code: RangePolicyFailed, Family: FamilyPublish, Meaning: "Pacto checked the BREAKING change against the range policy the run set with --policy and a fail rule holds it", Next: "give each consumer the reason names a compatibility range, describe the caller in a contract, or set that rule to warn", MCP: "pacto_impact"},
	{Code: SecretInBlock, Family: FamilyPublish, Meaning: "Pacto checked every file and value the block carries, archives opened, for private keys, cloud credentials, tokens, kubeconfig credentials, passwords in connection strings and high-entropy values on secret-named fields, and found one: a block is published to OCI, where anyone who reads the registry reads it", Next: "set the value from a Secret reference (secretKeyRef) or an external secret store offering, then plan again; a false positive takes a person's exception in secret-exceptions.yaml naming the file, fingerprint, until and reason", MCP: "pacto_block_plan"},

	// apply
	{Code: ManifestRefused, Family: FamilyApply, Meaning: "Pacto checked the manifests of the version and the applier refused them", Next: nextExplain, MCP: explain},
	{Code: RawInfraInArtifact, Family: FamilyApply, Meaning: "Pacto checked the artifact for raw infrastructure objects and found some", Next: "move the infrastructure into an offering and consume it from the contract", MCP: explain},
	{Code: OtherEnvironmentValues, Family: FamilyApply, Meaning: "Pacto checked the values the applier renders and they belong to another environment", Next: "publish the version with values for this environment", MCP: explain},
	{Code: ObjectNotLabeled, Family: FamilyApply, Meaning: "Pacto checked the labels of an object it writes and one of the labels that tie it to its block, service and environment is missing", Next: "add to the render the labels pacto.trianalab.io/block, block-version, service, environment and app.kubernetes.io/managed-by set to pacto", MCP: explain},
	{Code: WrittenOutsideBlock, Family: FamilyApply, Meaning: "Pacto checked who writes an object a published building block declares and the request does not come from the operator that reconciles it from OCI", Next: "change the block instead: pacto block plan <kind>/<name>, then a person publishes it", MCP: "pacto_block_plan"},
	{Code: RenderDiffers, Family: FamilyApply, Meaning: "Pacto checked the render of the block's fixture values against the golden render committed beside it and they differ", Next: "fix the render, or commit the new golden render when the change is meant", MCP: "pacto_block_test"},
	{Code: ConnectionContainerAmbiguous, Family: FamilyApply, Meaning: "Pacto checked which container of the workload takes the connection Secrets of a managed Stage and the workload has several containers, none named like the service", Next: "rename the container that takes the connection Secrets to the service name and publish again", MCP: explain},
	{Code: ConnectionContainersUnread, Family: FamilyApply, Meaning: "Pacto checked which container of the workload takes the connection Secrets of a managed Stage and could not read the workload's containers, or the Secrets, from the version", Next: "make the version and its offerings readable, with the workload as a plain manifest, or accept the unknown as a person", MCP: explain},
	{Code: NoPortForPolicy, Family: FamilyApply, Meaning: "Pacto checked the port a NetworkPolicy allows a connection on and the interface, route or adapter it reaches declares none", Next: "give the interface a port in interfaces[], name an interface with a port in the route, or give the adapter's outputs.endpoint a port", MCP: "pacto_block_plan"},
	{Code: NoEgressTarget, Family: FamilyApply, Meaning: "Pacto checked where a service's egress to an external dependency goes and the dependency names no cidrs, and the cluster reports no CNI that enforces FQDN policies", Next: "list the address ranges of the dependency in dependencies[].cidrs", MCP: "pacto_block_plan"},
	{Code: EgressUnenforceable, Family: FamilyApply, Meaning: "Pacto checked the egress it renders against its target and the policy cannot narrow it there: the adapter's endpoint names no pods or address range, or only the CNI's FQDN policy reaches the dependency", Next: "give the adapter's outputs.endpoint a selector or cidr, or write the CNI's FQDN policy for the dependency", MCP: "pacto_block_plan"},
	{Code: WouldDenyObservedFlow, Family: FamilyApply, Meaning: "Pacto checked the calls it observed against the connections the contracts declare and one is undeclared, so the default-deny NetworkPolicy would deny it", Next: "declare the dependency in the caller's contract (connect it in the service builder), or stop the call before default deny is on", MCP: "pacto_block_plan"},

	// provision
	{Code: OfferingNotAccepted, Family: FamilyProvision, Meaning: "Pacto checked that the offering is accepted and in the dependency's range, and it is inferred, refused or outside it", Next: "pacto block list --kind offering", MCP: `pacto_block_list {"kind":"offering"}`},
	{Code: DestructiveNeedsPerson, Family: FamilyProvision, Meaning: "Pacto checked the provision change and it deletes, replaces or shrinks a stateful offering, which only a person decides", Next: StageApprover + " approves: pacto delivery approve <operation> --decision approve", MCP: explain, Person: true, Owner: StageApprover, Sentence: "This change deletes, replaces or shrinks stored data, so a person approves it before it runs"},
	{Code: ProviderCannotSatisfy, Family: FamilyProvision, Meaning: "Pacto checked that the offering meets what the dependency requires of it, and it does not", Next: "pick an offering that meets the requirement", MCP: "pacto_fleet_search"},
	{Code: ProvisionTooLarge, Family: FamilyProvision, Meaning: "Pacto checked the size of the provision plan and it asks for more changes in one environment than one plan carries", Next: "split the change across versions", MCP: explain},
	{Code: ProvisionNotRunning, Family: FamilyProvision, Meaning: "Pacto checked that the revision to provision is the one running in the Stage's environment, and it is not", Next: nextProvision, MCP: explain},
	{Code: EnvironmentNotDeclared, Family: FamilyProvision, Meaning: "Pacto checked the environments the contract declares and the one named is not among them", Next: EnvironmentDeclareCLI + ", then publish it", MCP: EnvironmentDeclareMCP + ", then publish it"},
	{Code: WrapWouldChangeWorkload, Family: FamilyProvision, Meaning: "Pacto checked the wrapped workload's render against what runs and managing it would change the workload", Next: "align the wrap's values with what runs; the workload stays observe-only until then", MCP: explain},
	{Code: NamespaceNotOwned, Family: FamilyProvision, Meaning: "Pacto checked who writes a kind the Crossplane adapter may create (a claim or namespaced XR) in a namespace Pacto manages, and it is neither the Crossplane adapter, Crossplane nor emergency access, or Pacto could not tell whether the kind is one; the cluster returns this on kubectl apply", Next: "list the offerings you may consume with pacto block list --kind offering --consumable, add one as a dependency of the service contract and run pacto block plan service/<name>", MCP: "pacto_fleet_entities"},
	{Code: ProducerResourceNotAllowed, Family: FamilyProvision, Meaning: "Pacto checked every object kind the offering's producer can create, at any depth, against the offering's creates list, and one is outside it, grants access or cannot be inventoried", Next: "add the kind to the creates list of the offering, or remove it from the producer", MCP: "pacto_block_get"},
	{Code: ProducerNeedsPerson, Family: FamilyProvision, Meaning: "Pacto checked the members the producer change installs on, upgrades or removes from, and one hosts production or its environments cannot be told, which only a person decides", Next: PlatformTeam + " publishes the plan: " + PersonPublishCommand, Person: true, Owner: PlatformTeam},
	{Code: BindingNeedsPerson, Family: FamilyProvision, Meaning: "Pacto checked the offering binding against the version it edits and it introduces a composite kind no adapter of the offering wrote, or changes the adapter, the platform values or the cloud accounts its claims may reach (allowedAccounts) of an environment that hosts production (or environments Pacto could not read), which only a person decides", Next: PlatformTeam + " publishes the plan: " + PersonPublishCommand, Person: true, Owner: PlatformTeam, Sentence: "This changes which adapter an environment uses, the values the platform sets there or the cloud accounts its claims may reach, so a person on the platform team approves it before it is published"},
	{Code: ProducerNotInstalled, Family: FamilyProvision, Meaning: "Pacto checked the packages a member reports installed and the producer it needs there is not among them", Next: "pacto block get <producer> --detail install --cluster <member>", MCP: "pacto_block_get"},
	{Code: SandboxInProduction, Family: FamilyProvision, Meaning: "Pacto checked the environment a sandbox instance would run in and it is production, where a sandbox never runs", Next: "start the sandbox on a Stage of a development, staging or temporary environment: pacto block test <ref> --sandbox --stage <namespace>/<name>", MCP: "pacto_block_test with sandbox true and stage <namespace>/<name> of a development, staging or temporary environment"},
	{Code: RestoreNotAllowed, Family: FamilyProvision, Meaning: "Pacto checked the restore and the version running in the environment has no such database, its offering keeps no backup or offers no such snapshot or point in time, or it targets an existing namespace other than the one the backup came from", Next: "deliver the version that adds the database first, or restore into the namespace the backup came from or into a new namespace a person names: pacto delivery plan --type restore", MCP: opPlan},
	{Code: BackupNotAllowed, Family: FamilyProvision, Meaning: "Pacto checked the backup against the version running in the environment and that version has no such database, or its offering keeps no backup", Next: "deliver the version that adds the database to the environment first, or name a database whose offering keeps a backup: pacto delivery plan --type backup", MCP: opPlan},
	{Code: ProviderConfigMissing, Family: FamilyProvision, Meaning: "Pacto checked the ProviderConfig an environment target maps to and the installation does not have it", Next: "ask a platform admin to create ProviderConfig '<name>' with federated identity", MCP: "pacto_fleet_get"},
	{Code: StaticCredentialsRefused, Family: FamilyProvision, Meaning: "Pacto checked how the ProviderConfig an environment target maps to holds its credentials and it uses static keys, which profile platform refuses unless an admin allows them", Next: "switch ProviderConfig '<name>' to federated identity, or list it in platform.environments.allowStaticCredentials", MCP: "pacto_fleet_get"},
	{Code: EnvironmentDeleteNeedsPerson, Family: FamilyProvision, Meaning: "Pacto checked why an environment is deleted and it is not the declared expiry of a temporary, non-production environment created temporary", Next: "approve the delete as a person", MCP: "pacto_delivery_inbox"},
	{Code: EnvironmentNeedsPlatform, Family: FamilyProvision, Meaning: "Pacto checked the profile the installation advertises and it runs at scope namespace, where no promoter, Crossplane adapter or composition installer runs, so no environment can be provisioned", Next: "environment offerings need profile platform: plan the environment against an installation that runs profile platform at scope cluster (helm upgrade <release> --set profile=platform --set scope=cluster)", MCP: "pacto_capabilities"},
	{Code: WrapValuesUnobservable, Family: FamilyProvision, Meaning: "Pacto checked the wrapped Helm release and its provider reports no values while it is observe-only, so whether managing it would change what runs is unknown; Pacto shows how the values the wrap renders differ from the ones captured when the draft was made, as evidence only", Next: PlatformTeam + " confirms the release runs the values the wrap renders and approves; where they differ from the values captured at draft, re-capture the draft from what runs now (pacto block plan offering/<name> --start wrap:<source>) or edit the wrap's values to match, and the switch is offered", MCP: explain, Person: true, Owner: PlatformTeam},
	{Code: AdapterNotConformant, Family: FamilyProvision, Meaning: "Pacto checked the conformance proof of the adapter the offering binds for the change and none holds for it: no proof is attached, its signer is not trusted to attest adapters, it is self-attested with no person's binding, it names another adapter, interface or core, or the brownfield platform it was proven on has changed since", Next: "run pacto block test adapter/<name> and have " + PlatformTeam + " the trust policy lists with attests: [adapter] sign the proof; the trust policy is the file the plan and the MCP server read from --trust-file, so a server started without it refuses every proof", MCP: "pacto_block_test", Person: true, Owner: PlatformTeam, Sentence: "Pacto could not confirm that {subject} passes its conformance checks, so a person on the platform team approves this binding before it is used"},
	{Code: LiveTestNeedsLocalCredentials, Family: FamilyProvision, Meaning: "Pacto checked where the live conformance test runs: it provisions with your own kube credentials, so only the CLI and a stdio MCP server on your machine run it", Next: "pacto block test adapter/<name> --live --binding <offering>@<environment>", MCP: "pacto_block_test"},

	// parameters
	{Code: ParameterNotDeclared, Family: FamilyParameters, Meaning: "Pacto checked the value against the offering's parameter schema and the field is not declared", Next: "remove the field or pick one the offering declares; a class the offering no longer declares now selects the adapter per environment, so drop it", MCP: "pacto_check"},
	{Code: ParameterOutOfRange, Family: FamilyParameters, Meaning: "Pacto checked the value against the offering's bounds, enum, type or pattern and it is outside them", Next: "set a value inside the offering's parameter space", MCP: "pacto_check"},
	{Code: ParameterSensitive, Family: FamilyParameters, Meaning: "Pacto checked the value and it is a literal for a sensitive field, which a Secret reference sets", Next: sameCommand + " without the literal; ask the person which Secret holds the field, then set it to {secretKeyRef: {name, key}}", MCP: sameTool + " without the literal; ask the person which Secret holds the field, then set it to {secretKeyRef: {name, key}}"},
	{Code: ClassNotOffered, Family: FamilyParameters, Meaning: "Pacto checked the class against the offering's classes and it is not offered", Next: "pick a class the offering offers", MCP: "pacto_check"},
	{Code: TierNotTunable, Family: FamilyParameters, Meaning: "Pacto checked the field an environment sets and the offering does not mark it tunable", Next: "set the field in configurations[].values and publish a new version", MCP: "pacto_check"},
	{Code: OfferingAcceptanceUnknown, Family: FamilyParameters, Meaning: "Pacto checked the offerings you may consume and the list it read was partial: the offering may exist", Next: "pacto fleet offerings", MCP: "pacto_fleet_search"},
	{Code: ParameterRequired, Family: FamilyParameters, Meaning: "Pacto checked the values against the offering's parameter schema and a required parameter is missing", Next: sameCommand + " with the parameter the path names set", MCP: sameTool + " with the parameter the path names set"},
	{Code: BlockSignatureUnverified, Family: FamilyParameters, Meaning: "Pacto checked the block's signature and could not verify it, so a person decides whether to use it", Next: PlatformTeam + " adds a key that signs the block to the trust config: pacto block plan <kind>/<name> --trust-key <file>, or pacto init --trust <file>", MCP: "pacto_block_get", Person: true, Owner: PlatformTeam},
	{Code: BlockPublisherNotTrusted, Family: FamilyParameters, Meaning: "Pacto checked the block's signer against the publishers this installation trusts", Next: PlatformTeam + " adds the publisher to blocks.publishers or imports once with --trust-publisher and --trust-issuer, or --trust-key", MCP: "pacto_block_get", Person: true, Owner: PlatformTeam},
	{Code: OfferingWithoutProducer, Family: FamilyParameters, Meaning: "Pacto checked what produces the offering and its bundle neither names a producer in producers.yaml nor hosts one", Next: "create it here or pick an existing one: name a producer per environment in producers.yaml, each ref pinned to a digest, then plan again", MCP: "pacto_block_get"},
	{Code: ProducerNotFound, Family: FamilyParameters, Meaning: "Pacto checked the registry for the producer the block names and it holds no such repository", Next: "point the producer ref at a published producer, pinned to its digest", MCP: "pacto_block_get"},
	{Code: ProducerVersionMissing, Family: FamilyParameters, Meaning: "Pacto checked the producer the block names and its repository holds no such version", Next: "pin the producer ref to a version its repository holds", MCP: "pacto_block_get"},
	{Code: SchemaFileMissing, Family: FamilyParameters, Meaning: "Pacto checked the package the block names for the schema file its kind reads and it holds none, so nothing the change sets can be judged; retrying reads the same package: publish a version whose package carries the schema, or pin another", Next: "pacto block get <ref> --detail input_schema", MCP: `pacto_block_get {"ref":"<ref>","detail":"input_schema"}`},
	{Code: SlotRequired, Family: FamilyParameters, Meaning: "Pacto checked the slots the block declares and a required one is empty", Next: "fill the slot with a block of the kind it names, pinned to its digest", MCP: "pacto_block_get"},
	{Code: SlotTypeMismatch, Family: FamilyParameters, Meaning: "Pacto checked the block that fills a slot and it is of another kind than the slot names", Next: "fill the slot with a block of the kind it names", MCP: "pacto_block_get"},
	{Code: DefaultOutOfRange, Family: FamilyParameters, Meaning: "Pacto checked each default of the block's parameters against its own node and one is outside it", Next: "set the default inside the bounds, enum, type or pattern of its node", MCP: "pacto_block_get"},
	{Code: ParameterPrivileged, Family: FamilyParameters, Meaning: "Pacto checked the offering's parameters and one exposes a field that grants access, so a person approves its values", Next: OwnerTeam + " publishes the plan: " + PersonPublishCommand, Person: true, Owner: OwnerTeam, Sentence: "This setting grants access to something, so a person publishes the change, signed as themselves; an agent's change waits for them"},
	{Code: HostNotAllowed, Family: FamilyParameters, Meaning: "Pacto checked the host against the installation's allowed domains and it is outside them", Next: "use a host under the installation's allowed domains, or ask the platform team to add the domain to platform.allowed.domains", MCP: "pacto_check"},
	{Code: HostHeld, Family: FamilyParameters, Meaning: "Pacto checked the hosts other services serve on the same cluster, and the same service in its other environments, and another already serves this host there", Next: "use another host, or release it where it is served now: the message names that service and environment, your own included", MCP: "pacto_check"},
	{Code: IssuerNotAllowed, Family: FamilyParameters, Meaning: "Pacto checked the certificate issuer against the installation's allowed issuers and it is not among them", Next: "use one of the installation's allowed issuers, or ask the platform team to add it to platform.allowed.issuers", MCP: "pacto_check"},
	{Code: IdentityProviderNotAllowed, Family: FamilyParameters, Meaning: "Pacto checked the identity provider against the installation's allowed identity providers and it is not among them", Next: "use one of the installation's allowed identity providers, or ask the platform team to add it to platform.allowed.identityProviders", MCP: "pacto_check"},
	{Code: StorageLocationNotAllowed, Family: FamilyParameters, Meaning: "Pacto checked the backup storage location against the installation's allowed storage locations and it is not among them", Next: "use one of the installation's allowed storage locations, or ask the platform team to add it to platform.allowed.storageLocations", MCP: "pacto_check"},
	{Code: PublicRouteWithoutTLS, Family: FamilyParameters, Meaning: "Pacto checked the route against the offering's rule for public routes and it is public without TLS", Next: "name a certificate configuration in tls.certificate, or make the route internal", MCP: "pacto_check"},
	{Code: SchemaTooLarge, Family: FamilyParameters, Meaning: "Pacto checked the size of the offering's parameter schema before compiling it and it nests deeper than 32 schemas or declares more than 256 properties", Next: "split the offering, or flatten its parameter schema within the bounds", MCP: "pacto_check"},
	{Code: OfferingRefNotPinned, Family: FamilyParameters, Meaning: "Pacto checked the reference to the offering and it names no digest, so what it resolves to may change: an error under the platform profile, a warning elsewhere", Next: unpinnedNext, MCP: unpinnedMCP},
	{Code: UIExposedWithoutLogin, Family: FamilyParameters, Meaning: "Pacto checked the offering's rule for exposed web UIs and the UI is exposed outside the cluster with no login slot", Next: "name an oidc-auth configuration in ui.login, or leave ui.expose off", MCP: "pacto_check"},
	{Code: ParameterNotBelow, Family: FamilyParameters, Meaning: "Pacto checked a parameter the offering keeps below another, such as a certificate's renewBeforeDays below its durationDays, and with the values and defaults it is not below it", Next: "set the parameter below the one the message names, or raise that one", MCP: "pacto_check"},
	{Code: ConnectionEnvInvalid, Family: FamilyParameters, Meaning: "Pacto checked the env of a configuration against the connection keys its offering gives the workload, and it maps a key the offering does not give or gives two keys one name", Next: "map only the keys the message lists, each to its own environment variable name", MCP: "pacto_check"},
	{Code: EnvironmentOfferingNotCluster, Family: FamilyParameters, Meaning: "Pacto checked the offering an environment names and it does not declare that it produces a cluster (capability pacto.trianalab.io/cluster)", Next: "name an offering that produces a cluster; the offerings you may consume: pacto fleet offerings --consumable", MCP: "pacto_fleet_entities"},
	{Code: TargetNotAllowed, Family: FamilyParameters, Meaning: "Pacto checked the value against the target list of the offering's parameter, whose enum names one ProviderConfig per target, and it is not one of them", Next: "pick a target the offering lists; its targets: pacto block get <offering> --detail schema", MCP: "pacto_block_get {\"ref\":\"<offering>\",\"detail\":\"schema\"}, which lists the targets"},
	{Code: OverlayWidens, Family: FamilyParameters, Meaning: "Pacto checked that an import overlay only narrows the publisher's parameter space", Next: "remove the widening part of the overlay and plan the import again", MCP: "pacto_block_plan"},
	{Code: ApplierOverlap, Family: FamilyParameters, Meaning: "Pacto checked the cluster and namespace a delivery applier source claims against the other applier sources and another one claims them", Next: "give each applier its own namespaces, or remove the other source first", MCP: "pacto_block_plan"},
	{Code: ReplicasNeedPersistence, Family: FamilyParameters, Meaning: "Pacto checked the cache against the offering's rule for replicas and it asks for more than one replica without persistence, which would run one server", Next: "set persistence: true, so each replica keeps a volume, or keep replicas at 1", MCP: "pacto_check"},
	{Code: PublicGatewayWithoutTLS, Family: FamilyParameters, Meaning: "Pacto checked the gateway against the offering's rule for public gateways and it is public without TLS", Next: "name a certificate configuration in tls.certificate, or make the gateway's class internal", MCP: "pacto_check"},
	{Code: RoutePortNotAnInterface, Family: FamilyParameters, Meaning: "Pacto checked the interface the route names against the service's interfaces[] and it is none of them, or it declares no port to send requests to", Next: "name one of the service's interfaces in interface, and give that interface a port", MCP: "pacto_check"},
	{Code: UseNotAllowed, Family: FamilyParameters, Meaning: "Pacto checked the service the value names and its allow list does not admit this service in this environment", Next: "ask the owner of the named service to add the entry, or plan the edit its next call names on that service, which its owner reviews and publishes: pacto block plan service/<another service>", MCP: "pacto_block_plan"},
	{Code: HostsDisagree, Family: FamilyParameters, Meaning: "Pacto checked a route, the certificate it names and the DNS record beside it and their hosts differ", Next: "set the same host on the route, its certificate and its DNS record", MCP: "pacto_check"},
	{Code: AttachmentNotAccepted, Family: FamilyParameters, Meaning: "Pacto checked the attachment against what the attachable's interface attaches to and the inputs of the target's interface and adapters, and the target does not accept it", Next: "attach it to a target that accepts it, or choose an adapter that consumes it in every environment", MCP: "pacto_block_plan"},
	{Code: GatewayUnknown, Family: FamilyParameters, Meaning: "Pacto checked the registry for the gateway service a route names and it holds no such service, or one that owns no gateway", Next: "name a service that owns a gateway, or publish one from the shared-gateway golden path", MCP: "pacto_block_list"},

	// delivery
	{Code: NoPrincipal, Family: FamilyDelivery, Meaning: "Pacto checked that an agent names the person it acts for and it names none", Next: "propose again with --on-behalf-of <person>, " + Requester, MCP: onBehalf, Person: true, Owner: Requester},
	{Code: SelfPrincipal, Family: FamilyDelivery, Meaning: "Pacto checked the person an agent acts for and it names itself", Next: "propose again with --on-behalf-of set to " + Requester, MCP: onBehalf, Person: true, Owner: Requester},
	{Code: NotAPerson, Family: FamilyDelivery, Meaning: "Pacto checked the person named and it is a service account, a system user or the promoter", Next: "name " + Requester, MCP: onBehalf, Person: true, Owner: Requester},
	{Code: AgentsMayNotApprove, Family: FamilyDelivery, Meaning: "Pacto checked who decides and an agent never approves", Next: StageApprover + " runs pacto delivery approve <operation> --decision approve", MCP: explain, Person: true, Owner: StageApprover},
	{Code: ApproveFromCLI, Family: FamilyDelivery, Meaning: "Pacto checked where the decision is taken and this dashboard takes it only on the command line", Next: StageApprover + " runs pacto delivery approve <operation> --decision approve", MCP: explain, Person: true, Owner: StageApprover},
	{Code: OverrideFromCLI, Family: FamilyDelivery, Meaning: "Pacto checked the decision and an override is emergency access, taken only on the command line", Next: EmergencyAccess + " runs pacto delivery propose --stage <stage> --type override", MCP: explain, Person: true, Owner: EmergencyAccess},
	{Code: FreshLoginRequired, Family: FamilyDelivery, Meaning: "Pacto checked how old the decider's login is and it is older than the Stage allows", Next: StageApprover + " logs in again: " + nextLogin, MCP: explain, Person: true, Owner: StageApprover},
	{Code: AuthTimeUnavailable, Family: FamilyDelivery, Meaning: "Pacto checked when the decider signed in and the cluster does not say", Next: "pacto delivery approve <operation> --decision approve", MCP: explain},
	{Code: NotYourTeam, Family: FamilyDelivery, Meaning: "Pacto checked the decider's teams and the question is asked of another team", Next: "ask a member of the owning team to decide", MCP: explain},
	{Code: NoOwnerTeam, Family: FamilyDelivery, Meaning: "Pacto checked the owning team of the service and none is declared, so only emergency access overrides", Next: "declare service.owner in the contract and publish it", MCP: explain},
	{Code: OwnChange, Family: FamilyDelivery, Meaning: "Pacto checked who asked for the change and the decider did, so someone else decides", Next: "ask another member of the owning team to decide", MCP: explain},
	{Code: CannotUpdateWorkload, Family: FamilyDelivery, Meaning: "Pacto checked that the decider may update the workload and they may not", Next: "ask a person who may update the workload to decide", MCP: explain},
	{Code: ApproverUnverified, Family: FamilyDelivery, Meaning: "Pacto checked whether the decider may update the workload and could not ask the cluster", Next: "retry once the cluster answers access reviews", MCP: explain},
	{Code: ApproverMismatch, Family: FamilyDelivery, Meaning: "Pacto checked that the Kubernetes user and the signing login are the same person, and they differ", Next: "sign in as the same person on both, then approve again", MCP: explain},
	{Code: NoApprovalRights, Family: FamilyDelivery, Meaning: "Pacto checked that the caller may create Approvals and they may not", Next: "ask a cluster admin for the approver role", MCP: explain},
	{Code: PolicyUnknown, Family: FamilyDelivery, Meaning: "Pacto checked the published identity policy and could not read it", Next: nextStatus, MCP: status},
	{Code: DecisionsNotServed, Family: FamilyDelivery, Meaning: "Pacto checked the session and it may not decide on this dashboard", Next: "pacto delivery approve <operation> --decision approve", MCP: explain},
	{Code: NotHeld, Family: FamilyDelivery, Meaning: "Pacto checked that the operation waits for a decision and it does not", Next: "pacto delivery get <operation>", MCP: readOnly, NoClosest: true},
	{Code: OtherIntent, Family: FamilyDelivery, Meaning: "Pacto checked what the decision answers and it is another operation or an older intent", Next: "pacto delivery get <operation>", MCP: readOnly},
	{Code: NotADecision, Family: FamilyDelivery, Meaning: "Pacto checked the decision and it is none of approve, reject or accept-unknown", Next: "decide with approve, reject or accept-unknown", MCP: explain},
	{Code: AlreadyShipped, Family: FamilyDelivery, Meaning: "Pacto checked the version and it already shipped, so only accept-unknown or reject answers now", Next: "pacto delivery approve <operation> --decision accept-unknown", MCP: explain},
	{Code: NeedsApproval, Family: FamilyDelivery, Meaning: "Pacto checked the change and it needs an approval, not an accepted unknown", Next: "pacto delivery approve <operation> --decision approve", MCP: explain},
	{Code: AskedAgain, Family: FamilyDelivery, Meaning: "Pacto checked when the decision was given and the question was asked again after it", Next: "decide on the question as it stands now", MCP: explain},
	{Code: TooLate, Family: FamilyDelivery, Meaning: "Pacto checked the operation and it already moved the pointer or concluded", Next: "pacto delivery get <operation>", MCP: readOnly},
	{Code: UnknownType, Family: FamilyDelivery, Meaning: "Pacto checked the operation type and it is not one Pacto knows", Next: "pacto delivery types", MCP: "pacto_delivery_operation_types"},
	{Code: UnknownVersion, Family: FamilyDelivery, Meaning: "Pacto checked the version named and it is not a version of the Stage", Next: "pacto delivery status --view candidates --stage <stage>", MCP: "pacto_delivery_status {view: candidates, namespace: <namespace>, stage: <name>}"},
	{Code: WrongFacet, Family: FamilyDelivery, Meaning: "Pacto checked the facet the operation changes and it is not the one its type changes", Next: nextPlan, MCP: opPlan},
	{Code: NotPermitted, Family: FamilyDelivery, Meaning: "Pacto checked the actor class and it may not raise this operation type", Next: "ask a person to propose the change", MCP: explain},
	{Code: NoStage, Family: FamilyDelivery, Meaning: "Pacto checked for the Stage named and found none", Next: "create the Stage or let its ladder place it, then plan again", MCP: status},
	{Code: PointerMoved, Family: FamilyDelivery, Meaning: "Pacto checked that the Stage still runs the version the plan started from, and it moved", Next: nextPlan, MCP: opPlan},
	{Code: PointerBusy, Family: FamilyDelivery, Meaning: "Pacto checked the pointer and another operation holds it", Next: "wait for the operation that holds the pointer, then plan again", MCP: readOnly},
	{Code: LevelMoved, Family: FamilyDelivery, Meaning: "Pacto checked the Stage's level and it changed since the plan", Next: nextPlan, MCP: opPlan},
	{Code: ProvisionFromMoved, Family: FamilyDelivery, Meaning: "Pacto checked the last provision the Stage handed off and it is not the one the plan started from", Next: nextPlan, MCP: opPlan},
	{Code: StageFrozen, Family: FamilyDelivery, Meaning: "Pacto checked the Stage and it is frozen", Next: nextStatus, MCP: status},
	{Code: StagePaused, Family: FamilyDelivery, Meaning: "Pacto checked the Stage and its promoter is paused for it (down, degraded or unable to watch its applier), so nothing applies there and no decision counts until it reads the Stage again", Next: nextStatus, MCP: status},
	{Code: InvalidDigest, Family: FamilyDelivery, Meaning: "Pacto checked the digest and it is no OCI manifest digest", Next: "pass a sha256 manifest digest", MCP: opPlan},
	{Code: FailedDigest, Family: FamilyDelivery, Meaning: "Pacto checked the target digest and it failed on this Stage recently, so it is never promoted again", Next: "publish a fixed version and plan it", MCP: opPlan},
	{Code: UnboundRollback, Family: FamilyDelivery, Meaning: "Pacto checked the rollback against the operation it undoes and they do not match", Next: "pacto delivery undo <operation>", MCP: "pacto_delivery_undo_plan"},
	{Code: NoObservedDigest, Family: FamilyDelivery, Meaning: "Pacto checked the GitOps source for a digest to adopt and it reports none", Next: nextStatus, MCP: status},
	{Code: NoPublisher, Family: FamilyDelivery, Meaning: "Pacto checked the trust operation for the signer it asks a person to confirm and it names none", Next: "pacto delivery trust <service>", MCP: opPlan},
	{Code: NoUpstreamRecords, Family: FamilyDelivery, Meaning: "Pacto checked the Stage and it follows no records of a Stage in another cluster", Next: nextStatus, MCP: status},
	{Code: InvalidRecord, Family: FamilyDelivery, Meaning: "Pacto checked the record named and it is no sha256 id of an upstream stand-in", Next: "pacto delivery record verify --stage <stage>", MCP: "pacto_delivery_record_get"},
	{Code: ReasonRequired, Family: FamilyDelivery, Meaning: "Pacto checked that the operation says what was checked upstream and it says nothing", Next: "pass --reason <what you checked>", MCP: opPlan},
	{Code: CauseUnconfirmed, Family: FamilyDelivery, Meaning: "Pacto checked the cited verdict against the running version and could not confirm the cause", Next: "pacto delivery explain <operation>", MCP: explain},
	{Code: ApplierConflict, Family: FamilyDelivery, Meaning: "Pacto checked the Stage's applier and another writer manages what it would write", Next: nextStatus, MCP: status},
	{Code: ApplierUnknown, Family: FamilyDelivery, Meaning: "Pacto checked for the Stage's applier and could not tell which one applies it", Next: nextStatus, MCP: status},
	{Code: GateFailed, Family: FamilyDelivery, Meaning: "Pacto checked the Stage's gates and one failed", Next: nextExplain, MCP: explain},
	{Code: Unplannable, Family: FamilyDelivery, Meaning: "Pacto checked the request and could not build a plan from it", Next: nextPlan, MCP: opPlan},
	{Code: Refused, Family: FamilyDelivery, Meaning: "Pacto checked the request with the cluster and the cluster refused it", Next: nextExplain, MCP: explain},
	{Code: ClusterRefused, Family: FamilyDelivery, Meaning: "Pacto checked the request with the cluster and the cluster refused it with the reason at the start of the message", Next: nextExplain, MCP: explain},
	{Code: LifecycleInvalid, Family: FamilyDelivery, Meaning: "Pacto checked the lifecycle request and it does not validate", Next: "pacto delivery history --view lifecycle --service <service>", MCP: "pacto_delivery_history {view: lifecycle}"},
	{Code: LifecycleNotFound, Family: FamilyDelivery, Meaning: "Pacto checked for the lifecycle named and found none", Next: "pacto delivery history --view lifecycle --service <service>", MCP: "pacto_delivery_history {view: lifecycle}"},
	{Code: LifecycleUnresolved, Family: FamilyDelivery, Meaning: "Pacto checked the lifecycle and could not resolve it", Next: "pacto delivery history --view lifecycle --service <service>", MCP: "pacto_delivery_history {view: lifecycle}"},
	{Code: DeliveryNotInstalled, Family: FamilyDelivery, Meaning: "Pacto checked the cluster for delivery and it is not installed", Next: "install pacto-operator with delivery.enabled=true", MCP: "pacto_capabilities"},
	{Code: ClusterUnreachable, Family: FamilyDelivery, Meaning: "Pacto checked the cluster and could not reach it", Next: "retry once the cluster answers", MCP: status},
	{Code: ClusterUnknown, Family: FamilyDelivery, Meaning: "Pacto checked the clusters this dashboard reads and the one named is not among them", Next: "pacto cluster list", MCP: "pacto_fleet_clusters"},
	{Code: ClusterNeedsStage, Family: FamilyDelivery, Meaning: "Pacto checked the read and a cluster read names one Stage", Next: "pass the namespace and the Stage with the cluster", MCP: status},
	{Code: ClusterNotReviewable, Family: FamilyDelivery, Meaning: "Pacto checked that it may review the caller on the cluster and it may not", Next: "pacto cluster list", MCP: "pacto_fleet_clusters", NoClosest: true},
	{Code: ClusterReviewFailed, Family: FamilyDelivery, Meaning: "Pacto checked the caller's access on the cluster and the review failed", Next: "retry once the cluster answers access reviews", MCP: "pacto_fleet_clusters"},
	{Code: ClusterKeyMismatch, Family: FamilyDelivery, Meaning: "Pacto checked the cluster's snapshot key against the key you checked and they differ", Next: "pacto cluster list", MCP: "pacto_fleet_clusters"},
	{Code: RemoteClusterReadOnly, Family: FamilyDelivery, Meaning: "Pacto checked the cluster and this dashboard only reads it", Next: "run the command against that cluster with pacto delivery", MCP: readOnly, NoClosest: true},
	{Code: RecordsUnreadable, Family: FamilyDelivery, Meaning: "Pacto checked the records of the Stage and could not read them", Next: "pacto delivery record verify --stage <stage>", MCP: "pacto_delivery_record_get"},
	{Code: PermissionCheckFailed, Family: FamilyDelivery, Meaning: "Pacto checked your Kubernetes permissions and the check failed", Next: "retry once the cluster answers access reviews", MCP: status},
	{Code: NotFound, Family: FamilyDelivery, Meaning: "Pacto checked for what was named and found nothing the caller may see", Next: nextStatus, MCP: status, NoClosest: true},
	{Code: OutOfScope, Family: FamilyDelivery, Meaning: "Pacto checked the namespace against the dashboard's scope and it is outside it", Next: "ask for a dashboard scoped to that namespace", MCP: status, NoClosest: true},
	{Code: ActorMismatch, Family: FamilyDelivery, Meaning: "Pacto checked the user, groups or login an Operation or an Approval records against the user creating it, and they differ", Next: "propose with pacto delivery propose or approve with pacto delivery approve, which record who you are", MCP: readOnly},
	{Code: OperationInvalid, Family: FamilyDelivery, Meaning: "Pacto checked the form of the Operation: a correlation ID of at most 128 printable ASCII characters and the delivery record finalizer", Next: "pacto delivery propose --stage <stage> --type <type>, which sets both", MCP: opPlan},
	{Code: WrittenByPacto, Family: FamilyDelivery, Meaning: "Pacto checked an operation type, a name, a field or a status that only the Pacto delivery promoter or recorder writes, and the request writes it", Next: "leave it to Pacto and read it with pacto delivery get <operation>", MCP: readOnly},
	{Code: PointerGuarded, Family: FamilyDelivery, Meaning: "Pacto checked who changes a delivery pointer, what applies it or the trusted root it verifies against, and only emergency access, the GitOps controller or the promoter changes them", Next: "pacto delivery propose --stage <stage> --to <digest>, or use break-glass", MCP: opPlan},
	{Code: ControllerOutOfBounds, Family: FamilyDelivery, Meaning: "Pacto checked what its own controllers write and the promoter or the recorder reached outside the objects and fields it may change", Next: nextStatus + ", then read the logs of the promoter and the recorder", MCP: status},
	{Code: PostQuantumSignatureRequired, Family: FamilyDelivery, Meaning: "Pacto checked the signature against the trust config's requirePostQuantum rule and a classical key or keyless certificate signed a kind the rule covers", Next: "sign with an ML-DSA key the trust config lists (pacto key generate <name> --algorithm mlDsa65), or remove the kind from requirePostQuantum", MCP: explain},
	{Code: DeclarationReplayed, Family: FamilyDelivery, Meaning: "Pacto checked a signed declaration (settings, platform map, gate block, placement or producer) against the tag it was read under and the declarations it verified before, and it was signed for another tag or version, or is older than one verified before, so it is never used and the last verified one stays", Next: "publish the declaration again as a new version, which signs the next tag: pacto block publish <kind>/<name>", MCP: "pacto_block_plan with the declaration's kind and name, then pacto_block_publish, which keeps it as a draft a person publishes under the next tag"},
	{Code: BreakGlassCredentialRefused, Family: FamilyDelivery, Meaning: "Pacto checked a request in an emergency access namespace for a credential of an emergency access ServiceAccount (a token Secret, a Pod or pod template that runs as it, or a token anyone but the promoter asks for) and refused it, since the only token is the one the promoter hands over for the approved window", Next: "ask for a break-glass window: pacto delivery propose --type delivery.pacto.trianalab.io/break-glass --stage <stage> --role <role> --minutes <n>", MCP: explain},
	{Code: InstallerAccountRefused, Family: FamilyDelivery, Meaning: "Pacto checked a request that would make the composition installer ServiceAccount pacto-composition-installer act (a Flux HelmRelease or Kustomization, a Pod or pod template that runs as it, or a token Secret or a token request for it), or a write where it is bound (a Flux source or release, or a ConfigMap or Secret in an environment's namespace, from anyone but Crossplane core, Pacto, the installer and the vcluster it installs, or a release that runs as it and reads values from a Secret or ConfigMap in a namespace people write), and refused it, since only Crossplane core, for the compositions of accepted offerings, and Pacto's own identities make that account act", Next: "provision through an offering: pacto block plan service/<name>; a release of your own runs as another ServiceAccount", MCP: "pacto_block_plan"},
	{Code: HandoffOutOfScope, Family: FamilyDelivery, Meaning: "Pacto checked a member's hand-off intent on the hub against the stream that wrote the object and the hub's verified placement policy, and another stream (the hub's own or another member's) wrote the object, or no placement rule places the service, environment and namespace on that member, so the hub's adapter leaves it alone", Next: "change the object from the cluster whose intents wrote it, or sign a placement rule that places the service on the member: pacto delivery explain <operation>", MCP: explain},
	{Code: HandoffRepositoryNotAllowed, Family: FamilyDelivery, Meaning: "Pacto checked the offering and adapter repositories a member's hand-off intent names against the hub's registry, and one lies outside it, so the hub's adapter pulls and renders nothing from it", Next: "publish the offering and its adapter under the hub's registry and provision again: pacto delivery explain <operation>", MCP: explain},
	{Code: AdoptionDeclarationInvalid, Family: FamilyDelivery, Meaning: "Pacto checked the adoption annotations of an Argo CD Application, a Flux Kustomization or a Flux HelmRelease and one holds a value Pacto does not accept; Pacto gates the object and switches nothing", Next: "set pacto.trianalab.io/gate: impact or pacto.trianalab.io/delivery: oci in Git, or remove the annotation", MCP: "pacto_block_plan"},
	{Code: GateNotReachable, Family: FamilyDelivery, Meaning: "Pacto checked how Argo CD renders a declared Application and it renders without the Pacto plugin, so the impact gate cannot run in the render", Next: "render the Application with the Pacto plugin, or add the PreSync impact Job from the GitOps guide", MCP: "pacto_impact"},
	{Code: SourceOwnedByParent, Family: FamilyDelivery, Meaning: "Pacto checked who writes the field it would change on a declared Argo CD Application, Flux Kustomization or Flux HelmRelease and another manager, such as the object's parent in Git, owns it, so Pacto leaves it alone", Next: "commit the change in the parent that applies the object, in Git, or remove the field from the parent so Pacto may set it", MCP: readOnly},
	{Code: ApplierOutsideStageNamespace, Family: FamilyDelivery, Meaning: "Pacto checked where the declared application lives and it is outside the namespace of the workload it applies, where its Stage lives, so the promoter may not switch it", Next: "move the Application to the workload namespace (Applications in any namespace) with the YAML the plan prints, in Git", MCP: "pacto_block_plan"},
	{Code: SourceNotMediated, Family: FamilyDelivery, Meaning: "Pacto checked the values the declared application selects and it cannot carry them to the signed bundle", Next: "select one values file of the chart, or one Kustomize overlay, for the environment, in Git", MCP: "pacto_block_plan"},
	{Code: NoSignedBundle, Family: FamilyDelivery, Meaning: "Pacto checked the registry for a signed deploy artifact of the version the application runs and found none an accepted publisher signed", Next: "publish the version the application runs with pacto ci --publish", MCP: "pacto_block_plan"},
	{Code: DeliveryNotEnabled, Family: FamilyDelivery, Meaning: "Pacto checked the installation and delivery is off, so nothing moves the application to its signed bundle", Next: "helm upgrade with delivery.enabled=true", MCP: "pacto_block_plan"},
	{Code: ReadOnlyProfile, Family: FamilyDelivery, Meaning: "Pacto checked the installation and it runs under profile observe, which writes nothing outside its namespace", Next: "helm upgrade with profile=default and delivery.enabled=true", MCP: "pacto_block_plan"},
	{Code: SourceURLHasCredentials, Family: FamilyDelivery, Meaning: "Pacto checked the source URL it would sign into the plan and it carries a user, a query or a fragment, which may hold a credential", Next: "move the credential to the Argo CD repository Secret or the Flux secretRef, in Git", MCP: "pacto_block_plan", NoClosest: true},
	{Code: SourceNotAllowedByProject, Family: FamilyDelivery, Meaning: "Pacto checked the AppProject of the declared Application and its sourceRepos do not allow the signed bundle's OCI repository", Next: "add the OCI repository to the AppProject's sourceRepos, in Git", MCP: "pacto_block_plan"},
	{Code: PromotionOwned, Family: FamilyDelivery, Meaning: "Pacto checked who owns promotion on the cluster and another tool's promoter does, or Pacto could not tell, so Pacto gates and switches no source", Next: "pacto delivery ladder", MCP: status},
	{Code: AdoptionSourceMismatch, Family: FamilyDelivery, Meaning: "Pacto checked the source it recorded to return to against the source the adopt switched from and they differ, so it switches nothing back", Next: "pacto delivery explain <operation>, then restore the source in Git and remove the apply-ref label under emergency access", MCP: explain, NoClosest: true},
	{Code: AdoptionTargetAmbiguous, Family: FamilyDelivery, Meaning: "Pacto checked the Applications, Kustomizations and HelmReleases for the name the adoption plan asks for and found more than one", Next: "pacto block plan adoption/<name> --kind <kind> --namespace <namespace>", MCP: "pacto_block_plan"},
	{Code: VulnerabilityBlocksPromotion, Family: FamilyDelivery, Meaning: "Pacto checked the signed scans of the images the version deploys and found a vulnerability at or above the Stage's minimum severity that no VEX statement or exception covers", Next: "publish a version with the fixed package or attach a VEX statement that covers it", MCP: "pacto_fleet_affected"},
	{Code: VulnerabilityUnknown, Family: FamilyDelivery, Meaning: "Pacto checked the signed evidence attached to the images the version deploys and found no SBOM or fresh scan it could read", Next: "pacto ci scan <bundle-ref>, or " + StageApprover + " accepts the unknown", MCP: explain, Person: true, Owner: StageApprover},
	{Code: ScanTooOld, Family: FamilyDelivery, Meaning: "Pacto checked the time of a scan and it is older than allowed: older than the gate's maxScanAge (the installation's vulnerabilities.scanMaxAge, or a stricter Stage value) or written before the build it describes", Next: "pacto ci scan <bundle-ref>", MCP: explain},
	{Code: EvidenceUnsigned, Family: FamilyDelivery, Meaning: "Pacto checked the signatures of the evidence attached to the images the version deploys and none is signed by an identity the installation trusts", Next: OwnerTeam + " attaches the evidence from the CI identity that publishes the service: pacto ci scan", MCP: explain, Person: true, Owner: OwnerTeam},
	{Code: WavePending, Family: FamilyDelivery, Meaning: "Pacto checked the Stages of the waves before this one and not every one has verified the version yet, or the wait after the last of them has not passed, so the promote waits", Next: nextStatus + ", then let the earlier waves verify", MCP: status},
	{Code: WaveFailed, Family: FamilyDelivery, Meaning: "Pacto checked the Stages of the waves before this one and the version failed on one of them, so the next wave holds for a person", Next: "pacto delivery explain <operation>, then " + StageApprover + " approves the next wave or the version is fixed", MCP: explain, Person: true, Owner: StageApprover},
	{Code: WavesUnknown, Family: FamilyDelivery, Meaning: "Pacto checked the Stages of the service in the environment and could not read them, or when an earlier wave verified, so the promote holds for a person", Next: nextStatus + ", or " + StageApprover + " accepts the unknown", MCP: status, Person: true, Owner: StageApprover},
	{Code: ErrorBudgetLow, Family: FamilyDelivery, Meaning: "Pacto checked the service's remaining error budget in the environment, read from its SLO source, and less remains than the gate needs, so the promote holds for a person", Next: "pacto delivery status --service <service>, then " + StageApprover + " approves the promote or waits for the budget to recover", MCP: status, Person: true, Owner: StageApprover},
	{Code: ErrorBudgetUnknown, Family: FamilyDelivery, Meaning: "Pacto checked the service's remaining error budget and could not read it: no SLO or service-map source is configured, or none answered, so the promote holds for a person", Next: "configure an SLO source in delivery.gates.providers, or " + StageApprover + " accepts the unknown", MCP: status, Person: true, Owner: StageApprover},
	{Code: ForeignWriter, Family: FamilyDelivery, Meaning: "Pacto checked that the applier's version field still holds the version the promote moves from, and someone else wrote another value there, so Pacto leaves it as found and freezes the Stage", Next: OwnerTeam + " hands the field to Pacto: lower the Stage to observe; with the apply-ref label off, pin the field to the digest that runs, take it out of Git and label it again; then adopt that digest: pacto delivery propose --stage <stage> --type delivery.pacto.trianalab.io/autonomy --to advise; and let automation move it: pacto delivery propose --stage <stage> --type unfreeze", MCP: status, Person: true, Owner: OwnerTeam},
	{Code: GateRemoved, Family: FamilyDelivery, Meaning: "Pacto checked a declared Application, Kustomization or HelmRelease it gated and the pacto.trianalab.io/gate annotation was removed, so the object no longer waits on the impact gate; the removal is recorded, attributed to the manager that last wrote the annotations", Next: "set pacto.trianalab.io/gate: impact again in Git if the removal was not intended", MCP: "pacto_block_plan"},
	{Code: BudgetExceeded, Family: FamilyDelivery, Meaning: "Pacto checked the plan's monthly estimate, with every claim the installation holds, against the installation's budget: it is over the budget, or part of it has an unknown cost", Next: OwnerTeam + " reviews the estimate and confirms, or picks a cheaper adapter or class: pacto block plan service/<service>", MCP: "pacto_block_plan", Person: true, Owner: OwnerTeam},
	{Code: AllowanceExceeded, Family: FamilyDelivery, Meaning: "Pacto checked what the plan draws from each provider's free allowance: it draws more than the limit, so that use is billed", Next: "pick a class or adapter inside the allowance, or " + OwnerTeam + " confirms", MCP: "pacto_block_plan", Person: true, Owner: OwnerTeam},

	// member
	{Code: NotForThisCluster, Family: FamilyMember, Meaning: "Pacto checked the member the request names and it is another cluster", Next: nextPlan, MCP: status},
	{Code: RequestExpired, Family: FamilyMember, Meaning: "Pacto checked the request's expiry and it passed", Next: "a person signs the request again: " + nextMember, MCP: status},
	{Code: AmbiguousStage, Family: FamilyMember, Meaning: "Pacto checked the member for the Stage of the service and environment and found more than one", Next: "keep one Stage of the service in the environment on the member", MCP: status},
	{Code: OutsideAllowlist, Family: FamilyMember, Meaning: "Pacto checked the member's allow list and the request is outside it", Next: "a cluster admin of the member widens delivery.remote.allow", MCP: status},
	{Code: NotAllowedHere, Family: FamilyMember, Meaning: "Pacto checked that the requester may propose in the Stage's namespace on the member and they may not", Next: "a cluster admin of the member grants the requester edit in the namespace", MCP: status},
	{Code: MemberRequestNeedsPerson, Family: FamilyMember, Meaning: "Pacto checked who signs member requests and only a person does", Next: PlatformTeam + " signs: pacto delivery propose --member <member> --confirm", MCP: status, Person: true, Owner: PlatformTeam},
	{Code: NotAMember, Family: FamilyMember, Meaning: "Pacto checked the members the hub reads and the one named is not among them", Next: "pacto cluster list --registry " + RegistryPlaceholder, MCP: status},
	{Code: StageOrMembers, Family: FamilyMember, Meaning: "Pacto checked the request and it names both a Stage and members", Next: "name either the Stage or the members", MCP: status},
	{Code: MemberRecorderUnknown, Family: FamilyMember, Meaning: "Pacto checked the member's recorder and the hub knows none", Next: "pacto cluster list --registry " + RegistryPlaceholder, MCP: status},
	{Code: DigestRequired, Family: FamilyMember, Meaning: "Pacto checked the request for a target digest and it names none", Next: "pass --to <sha256 digest>", MCP: status},
	{Code: MemberTakesNoRequests, Family: FamilyMember, Meaning: "Pacto checked the member and it takes no requests", Next: "plan for a member that takes requests", MCP: status},
	{Code: IssuerNotAccepted, Family: FamilyMember, Meaning: "Pacto checked the issuer of the request and the member does not accept it", Next: "a cluster admin of the member accepts the hub's issuer", MCP: status},
	{Code: PlacementUnknown, Family: FamilyMember, Meaning: "Pacto checked where the service is placed and could not read it", Next: "pacto cluster list --registry " + RegistryPlaceholder, MCP: status},
	{Code: MemberNotPlaced, Family: FamilyMember, Meaning: "Pacto checked the member's placement and the service is not placed there", Next: "pacto cluster list --registry " + RegistryPlaceholder, MCP: status},
	{Code: NoMembers, Family: FamilyMember, Meaning: "Pacto checked the members this host reads and it reads none", Next: "run the command on the hub", MCP: status},

	// sign-in
	{Code: LoginRequired, Family: FamilySignIn, Meaning: "Pacto checked the session and nobody is signed in", Next: "sign in to the dashboard", NoClosest: true},
	{Code: LoginNotConfigured, Family: FamilySignIn, Meaning: "Pacto checked the dashboard's sign-in and none is configured, so it takes no decisions", Next: "configure sign-in on the dashboard", NoClosest: true},
	{Code: BearerRefused, Family: FamilySignIn, Meaning: "Pacto checked the bearer token and the dashboard did not accept it", Next: "sign in with a token the cluster accepts", NoClosest: true},
	{Code: TokenAudienceRequired, Family: FamilySignIn, Meaning: "Pacto checked the ServiceAccount token and it was not minted for the dashboard", Next: "kubectl create token <serviceaccount> --audience <dashboard audience>", NoClosest: true},
	{Code: SignInLinkNeedsDashboardToken, Family: FamilySignIn, Meaning: "Pacto checked the sign-in link and it carries a token not minted for the dashboard", Next: "paste your own token in the sign-in form", NoClosest: true},
	{Code: SignInLinkReadsFleet, Family: FamilySignIn, Meaning: "Pacto checked the session and a sign-in link only reads the fleet", Next: "sign in with your own login to write", NoClosest: true},
	{Code: IdentityRequired, Family: FamilySignIn, Meaning: "Pacto checked the session for an identity to write as and found none", Next: "sign in to the dashboard", NoClosest: true},

	// call
	{Code: ArgumentInvalid, Family: FamilyCall, Meaning: "An argument of the call is missing or not valid", Next: "fix the argument the path names and call again", MCP: "the same tool with a valid argument"},
	{Code: InterfaceUnavailable, Family: FamilyCall, Meaning: "The interface the tool calls is not available from this server", Next: "pacto fleet get <service>", MCP: "pacto_fleet_get"},
	{Code: CallFailed, Family: FamilyCall, Meaning: "Pacto could not finish the call; whether it wrote anything is unknown", Next: "a read wrote nothing: run the same command again; after a write, read back what it may have written (pacto delivery get <operation>, pacto block get <kind>/<name>) before you retry", MCP: "the same tool again when it only reads; after a write, pacto_delivery_get or pacto_block_get before you retry"},
	{Code: CursorExpired, Family: FamilyCall, Meaning: "The snapshot the cursor was issued against is gone, so its next page cannot be read", Next: "run the command again without --cursor", MCP: "the same tool without cursor"},
	{Code: CursorInvalid, Family: FamilyCall, Meaning: "The cursor does not decode or was issued for other arguments", Next: "pass the nextCursor value unchanged with the same filters", MCP: "the same tool with the nextCursor value and the same arguments"},
	{Code: FeedbackRateLimited, Family: FamilyCall, Meaning: "Pacto counted this caller's feedback reports in the last hour and the limit is reached", Next: "report again after the time the message names", MCP: "pacto_feedback after the time the message names"},
	{Code: ToolNotGranted, Family: FamilyCall, Meaning: "Pacto checked the agent-access grant the operator applied from OCI and it names the caller without the tool", Next: "call a tool the grant lists, or a person widens its tools: pacto block plan agent-access, then publishes it", MCP: "pacto_block_plan with {\"kind\": \"agent-access\"}, published by a person"},
	{Code: ToolNotServed, Family: FamilyCall, Meaning: "Pacto checked what this server serves and the tool runs on a pacto mcp started with other flags", Next: "a person restarts the server with the flags the message names", MCP: "ask the person to restart this server as the step names; you cannot restart it yourself"},
	{Code: ToolMerged, Family: FamilyCall, Meaning: "Pacto merged this tool into another one, whose argument selects the same answer; the old name is removed in the next release", Next: "call the tool the step names", MCP: "the tool and argument the step names"},
	{Code: FederationCycle, Family: FamilyCall, Meaning: "Pacto checked the installations a federated read went through and this installation is already on its path", Next: "remove the pacto-installation source that points back up the federation", MCP: "pacto_fleet_attention {by_category: true}"},
	{Code: FederationDepthExceeded, Family: FamilyCall, Meaning: "Pacto checked how many installations a federated read went through and it reached the most a read may", Next: "read the deeper installation from a parent closer to it", MCP: "pacto_fleet_attention {by_category: true}"},
	{Code: BlockUndecodable, Family: FamilyCall, Meaning: "The registry answered with the artifact the reference names, and it does not decode as a block of the kind its repository holds", Next: "pacto block list --kind <kind> --registry " + RegistryPlaceholder + ", then read a row it answers", MCP: `pacto_block_list {"kind":"<kind>","registry":"` + RegistryPlaceholder + `"}`},
	{Code: NoSource, Family: FamilyCall, Meaning: "Pacto checked where this command reads from and no source is configured, so an answer would only say it read nothing", Next: sameCommand + " with --local <dir> (a folder that holds a pacto.yaml), --k8s or --registry " + RegistryPlaceholder, MCP: sameTool + " on a server started with --local <dir>, --k8s or --registry " + RegistryPlaceholder},
	// info
	{Code: AllowedListUnchecked, Family: FamilyInfo, Meaning: "Pacto checked for the installation list a field names and read none: the Stage gate checks the value against the list of the installation each environment targets", Next: "nothing to do before publishing: the Stage gate checks this value against the allowed list of the installation each environment targets before the change reaches it, and refuses a value the list lacks; ask the platform team which values it allows", MCP: "pacto_check", Sentence: "This value is not checked here against your platform's allowed list; each environment checks it before the change reaches it. Ask the platform team which values it allows if you are unsure"},
	{Code: DependencyOfferingUnchecked, Family: FamilyInfo, Meaning: "Pacto checked the configuration a field names and could not resolve it, so whether it provides the offering the field asks for is unknown", Next: "resolve the configuration's ref, then pacto validate --closure", MCP: "pacto_check"},
	{Code: SecretValueUnchecked, Family: FamilyInfo, Meaning: "Pacto checked a field set from a Secret reference: it never reads the value behind it, so the field's constraints were not checked against that value", Next: "a person checks the Secret's value against the field's constraints", MCP: "pacto_check"},
	{Code: AvailabilityUnchecked, Family: FamilyInfo, Meaning: "Pacto checked for the platform map that says which offerings each environment of a ladder offers and read none, so whether a golden path's bundled offerings, or an offering's producers per environment, cover every environment is unknown", Next: "publish the platform map's ladders and their offerings, then plan again", MCP: "pacto_block_get", Sentence: "Pacto could not read the platform map, which says which offerings each environment provides, so it cannot confirm every environment offers this. Ask the platform team to publish the platform map, then plan again"},
	{Code: LimitsUnchecked, Family: FamilyInfo, Meaning: "Pacto checked an environment's limits against its target cluster and could not read that cluster's OpenAPI, so whether the cluster accepts them is unknown", Next: "plan the placement again from a context that reaches the target cluster", MCP: "pacto_block_plan"},
	{Code: ConnectionOutputsUndeclared, Family: FamilyInfo, Meaning: "Pacto checked what the offering a configuration names gives the workload and its outputs declare no keys and Secret, identity or secrets-store, so the offering gives the workload no keys and Pacto wires no connection", Next: "if the workload reads keys from it, declare outputs.keys and outputs.secret (with {name} for the resource name) in the producers.yaml of the offering, or of the adapter it binds", MCP: "pacto_check"},
	{Code: ConnectionNowPart, Family: FamilyInfo, Meaning: "Pacto checked the connections the running revision gives the workload and the new revision drops some because their configuration is now a part", Next: "declare a claim of your own with no need naming it if the workload reads these keys", MCP: "pacto_block_plan"},
	{Code: WavesMismatch, Family: FamilyInfo, Meaning: "Pacto checked the waves the Stages of the service in the environment declare and they differ, so each Stage splits the rollout its own way and the waves do not hold across them", Next: "declare the same gates.waves on every Stage of the service in the environment, or declare the waves once with a progressive gate block on the ladder step", MCP: "pacto_delivery_operation_plan"},
	{Code: ExtensionNotPortable, Family: FamilyInfo, Meaning: "Pacto checked the consumer's values and they set an adapter extension, so the configuration only works where that adapter is bound and is no longer portable across the offering's adapters", Next: "keep the extension when the adapter is required, or drop values.extensions to stay portable", MCP: "pacto_check"},
	{Code: AdapterPartialCoverage, Family: FamilyInfo, Meaning: "Pacto checked the classes the adapter serves against the interface's classes and it serves only some, so a consumer of another class has no adapter in the environments it is bound", Next: "bind another adapter for the classes it leaves out (adapterByClass or adapters.<env>.classes), or keep consumers on the classes it serves", MCP: "pacto_block_test"},
	{Code: ExtensionNotApplied, Family: FamilyInfo, Meaning: "Pacto checked the consumer's extension values against the adapter bound in the environment and they name an adapter bound only elsewhere, so they are dropped there", Next: "keep them for the environments that bind that adapter, or drop values.extensions.<adapterKey> to stay portable", MCP: "pacto_check"},
	{Code: OfferingNotPortable, Family: FamilyInfo, Meaning: "Pacto checked the configuration's reference and it names an offering that implements a canonical interface instead of the interface, so it only works where that offering is available and is no longer portable", Next: "reference the interface and a version range to stay portable, or keep the offering when the service needs it", MCP: "pacto_check"},
	{Code: CompositesUnchecked, Family: FamilyInfo, Meaning: "Pacto checked for a cluster to read the composite resources a catalog package's Compositions serve and had none, so whether the package drops a Composition still in use is unknown", Next: "plan the catalog again from a context that reaches the cluster", MCP: "pacto_block_plan"},
	{Code: StageUnread, Family: FamilyInfo, Meaning: "Pacto checked for a cluster to read whether a Stage of the block's name was written by hand and had none, so whether publishing adopts or leaves one is unknown", Next: "plan the Stage again from a context that reaches the cluster", MCP: "pacto_block_plan"},
	{Code: StageHandWritten, Family: FamilyInfo, Meaning: "Pacto checked the cluster for a Stage of the block's name and read one written by hand: the promoter applies the block over it only when the document's adopts names its uid, and otherwise leaves it as it is", Next: "set adopts to the uid the note names to adopt it, or name the block another way", MCP: "pacto_block_plan"},
	{Code: PlacementHandWritten, Family: FamilyInfo, Meaning: "Pacto checked the tag placement beside the delivery policy and read a placement policy pushed by hand: publishing a placement block whose adopts names its digest adopts it, so where services run is a block in OCI, signed and audited like every other", Next: "set adopts to the digest the note names to adopt it", MCP: "pacto_block_plan"},
	{Code: RouteServesNoEnvironment, Family: FamilyInfo, Warning: true, Meaning: "Pacto checked where the gateway and the service run and they share no environment, so the route answers nowhere", Next: "ask the gateway's team to run it in an environment the service runs in, or route through a gateway that runs there", MCP: "pacto_fleet_get"},
	{Code: VersionOutOfRange, Family: FamilyInfo, Warning: true, Meaning: "Pacto checked the version the block uses against the range the service accepts for it and it is outside that range", Next: "pick a version inside the range, or accept the version in the service's contract", MCP: "pacto_check"},
	{Code: PlannedOnCheckout, Family: FamilyInfo, Meaning: "Pacto checked what the service ref names and it is a checkout: the change is planned on the folder, a person's publish of the plan writes it there (an agent, a key or an ambient token writes a draft outside it), and pacto publish pushes it", Next: "pacto publish <dir>", MCP: "pacto_block_publish"},
	{Code: DataKept, Family: FamilyInfo, Meaning: "Pacto checked the delete of a stateful offering's resource and its deletionPolicy Orphan keeps the data on purpose: the plan lists every object it keeps, and nothing deletes them until a person approves a delete-data operation", Next: "pacto delivery plan --stage <stage> --type delete-data --configuration <configuration>, then a person approves it", MCP: opPlan},
	{Code: CertificateNeverServed, Family: FamilyInfo, Warning: true, Meaning: "Pacto checked the certificate attached to a route and the route goes through a shared gateway, which serves its own certificate, so the route's certificate is never served", Next: "drop the attach from the route; to change the certificate the host is served with, ask the gateway's team to attach one to the gateway", MCP: "pacto_block_plan", Sentence: "The certificate is never served: this route goes through a shared gateway that serves its own certificate. Remove it from the route, or ask the gateway's team for a certificate"},
	{Code: StateStillStateless, Family: FamilyInfo, Warning: true, Meaning: "Pacto checked the contract's state against the offerings its configurations claim and one keeps data (a database, a bucket or a volume) while state still declares a stateless service with ephemeral durability", Next: "if the service keeps its data there, say so with the edit {\"stores_data\": true, \"data_survives_restart\": true} (--set stores_data=true --set data_survives_restart=true); if it only reads and writes through it, keep state as it is. A state change is breaking, so that edit raises the version to the next major and a consumer whose range stops below it needs a new range", MCP: "pacto_block_plan", Sentence: "The service now stores data, but its contract still says it keeps none. Mark it as storing data so its data is protected"},
	{Code: HostNeedsDnsRecord, Family: FamilyInfo, Warning: true, Meaning: "Pacto checked the host a certificate or a route serves and Pacto creates no DNS record for it, so the address answers only once a DNS record points the host at the gateway", Next: "ask the platform team for a DNS record that points the host at the gateway, or serve a host under the gateway's base domain", MCP: "pacto_fleet_get"},
	{Code: GatewayNotRunning, Family: FamilyInfo, Warning: true, Meaning: "Pacto checked where the gateway a route goes through runs and it does not run yet in an environment the service runs in, so the route's address does not answer there", Next: "deliver the gateway to that environment first, or route through a gateway that runs there", MCP: "pacto_fleet_get"},
	{Code: WorkloadNeedsTls, Family: FamilyInfo, Warning: true, Meaning: "Pacto checked a certificate on a block the app connects to, and the app's workload must mount its CA and read its TLS variables before the connection verifies it", Next: "apply the workload change the dashboard lists, which mounts the certificate's ca.crt and sets the connection's TLS variables", MCP: "pacto_fleet_get"},
	{Code: GatewayCertMissing, Family: FamilyInfo, Warning: true, Meaning: "Pacto checked the address a route serves through a shared gateway and no certificate of the gateway covers it, so HTTPS fails for that address", Next: "ask the owner of the gateway for a certificate that covers the address, or serve an address one of its certificates covers", MCP: "pacto_fleet_get"},
	{Code: NoBackup, Family: FamilyInfo, Warning: true, Meaning: "Pacto checked the database's backups in an environment and it keeps none there: no backup policy and no backup bucket, so its data cannot be restored if it is lost", Next: "attach a backup to the database, or set a backup bucket for point-in-time restore", MCP: "pacto_fleet_get"},
	{Code: ConnectionSecretUnread, Family: FamilyInfo, Warning: true, Meaning: "Pacto checked the blocks the change adds and one keeps data, so it gives the workload a connection Secret: until a version of the service whose workload reads it runs, Pacto flags that the workload does not read its connection Secret", Next: "make the workload read the keys of the block's Secret, or map them to the names it reads", MCP: "pacto_block_plan"},
	{Code: CertificateUnattached, Family: FamilyInfo, Warning: true, Meaning: "Pacto checked where the certificate is attached and it is attached to the service itself, which the contract records nowhere: nothing serves it unless the app mounts its Secret and serves TLS", Next: "attach it to the route that serves the app, or keep it on the service only when the app itself serves TLS", MCP: "pacto_block_plan", Sentence: "The certificate is attached to the service itself, so nothing serves it unless your app serves TLS. Attach it to the route that serves the app instead"},
	{Code: AccountExcluded, Family: FamilyInfo, Warning: true, Meaning: "Pacto checked the accounts an offering's claims may reach against the accounts its current environments use, and the restriction leaves one out, so that environment's claims lose access to it", Next: "add the account to allowedAccounts, or move that environment to an allowed account first", MCP: "pacto_block_plan", Sentence: "An environment uses a cloud account this restriction leaves out, so its databases and other resources lose access. Add that account, or move the environment first"},
	{Code: AccountsUnchecked, Family: FamilyInfo, Meaning: "Pacto checked the accounts the producer bound to the offering runs as and read none: no producer is bound to the offering yet, no producer the registry holds pins the package its adapter installs, or the bound producer names no account Pacto reads, so whether allowedAccounts leaves one out is unknown. A producer the offering does not bind is never judged", Next: "bind a producer to the offering through its adapter with pacto block plan offering/<name> --set adapter=<adapter ref> --registry " + RegistryPlaceholder + ", or read the bound producer's identity with pacto block get producer/<name> --detail install --registry " + RegistryPlaceholder, MCP: "pacto_block_plan", Sentence: "Pacto cannot tell whether this restriction leaves out a cloud account: no producer is bound to this offering yet, or its producer names no account Pacto can read. Bind a producer to the offering, or check its accounts with the platform team before publishing"},
	{Code: AdaptersMustFollow, Family: FamilyInfo, Warning: true, Meaning: "Pacto checked the adapters that implement the interface, and a change of its core needs each of them to follow before an offering binds the new version", Next: "plan each adapter the note names against the new interface version, then bind it", MCP: "pacto_block_plan", Sentence: "Changing the interface means every adapter that implements it must be updated before offerings use the new version"},
	{Code: DraftMoved, Family: FamilyInfo, Meaning: "Pacto checked the draft against the newest published version and the copy this tab keeps, and it moved since it was made: a newer version was published, or another tab or window changed, published or discarded it", Next: "review the plan, which is against the newest version, or reload the page to continue from the newest copy of the draft", MCP: replan},
	{Code: ConformanceUnknown, Family: FamilyInfo, Warning: true, Meaning: "Pacto checked the conformance proofs of the adapter the change binds and could not read or verify them, so whether the adapter conforms is unknown", Next: "pass the plan and the MCP server the trust list that reads its proofs with --trust-file and run pacto block test adapter/<name>, or " + PlatformTeam + " approves the binding", MCP: "pacto_block_test", Person: true, Owner: PlatformTeam, Sentence: "Conformance unknown: Pacto could not read or verify the adapter's conformance proofs, so it cannot say the adapter conforms until it reads them"},
	{Code: LadderUnassigned, Family: FamilyInfo, Warning: true, Meaning: "Pacto checked the platform map's assignments and every ladder is ruled by one, with no default rule and no ladder named default, so a service no rule matches follows no ladder", Next: "mark one assignment default: true, or name one ladder default", MCP: "pacto_block_plan"},
	{Code: NothingToUndo, Family: FamilyInfo, Meaning: "Pacto checked the operation and there is nothing to undo: it moved nothing, or the Stage no longer runs what it changed", Next: nextStatus, MCP: status},
}

// A parameter refusal a caller fixes itself is answered, on every surface
// that holds the caller's call, with that call corrected at the path it
// names (pkg/block's corrected call, MCP's sameCall): its catalog MCP step
// says so, the same tool after the fix its Next names, rather than a check
// tool the live answer never names (unified audit R5-35, RC18).
// ponytail: one rule over the family instead of rewording each entry.
func init() {
	generate()
	for i, e := range catalog {
		if e.Family == FamilyParameters && !e.Person && e.MCP == "pacto_check" && !strings.HasPrefix(e.Next, sameCommand) && !strings.HasPrefix(e.Next, "pacto ") {
			catalog[i].MCP = sameTool + " after you " + e.Next
		}
	}
}

// generate fills the catalog fields one record per code derives rather
// than a hand-written row (unified audit R6-17, RC18): the unreadable
// registry's next step on both surfaces (UnreadableNext), the MCP step of
// every code a person clears by publishing the plan (PersonHandoffMCP:
// the agent keeps a draft for them, never a read that changes nothing)
// and every entry's agent form of its next step (AgentStep).
func generate() {
	for i := range catalog {
		e := &catalog[i]
		if e.Code == RegistryUnreadable {
			e.Next, e.MCP = UnreadableNext(RegistryPlaceholder, "")
		}
		if strings.Contains(e.Next, PersonPublishCommand) {
			e.MCP = PersonHandoffMCP
		}
		e.Agent = AgentStep(e.Next)
	}
}
