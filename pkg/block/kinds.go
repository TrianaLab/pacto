package block

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/predicate"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// KindSpec is one block kind and its baseline: the closed JSON Schema of
// its document, who applies it, whether other services consume it, where
// its schema of truth lives, how its parameters bind, what uses a block of
// it, what it writes and grants, who decides and what its publish records.
// A field that does not apply carries its reason in NA; a row a later
// story fills names that story in Pending, and no planner plans it.
type KindSpec struct {
	Kind Kind
	// Purpose is what a block of the kind is, in one line, as the plan tool
	// lists the kinds.
	Purpose string
	// Starts are the starts (Start.Name) the kind's planner takes, so a
	// start another kind takes names it (NoStart).
	Starts []string
	// Document is the closed JSON Schema of the kind's document: the
	// newest contract schema for the kinds a contract describes.
	Document []byte
	// Adapter is who applies the kind: "promoter", "crossplane", "operator",
	// "settings" (the operator, into the installation's own config) or
	// "none".
	Adapter  string
	Consumed bool
	// SchemaSource is where the kind's schema of truth lives and Schema
	// reads it at the exact version the target names.
	SchemaSource SchemaSource
	Schema       func(ctx context.Context, k *Kernel, t Target) (doc []byte, version string, err error)
	// Bindings is the path of the field a block's parameter sets, false
	// when the parameter binds to none.
	Bindings func(b Block, param string) (path string, ok bool)
	// Suite is the kind's own checks beyond the block suite.
	Suite []SuiteCheck
	// InUse is who uses the block r names; an error is "could not read",
	// never "not in use". InUseCode is the one code a delete or retire
	// of a used block is refused with.
	InUse     func(ctx context.Context, k *Kernel, r Ref) ([]Use, error)
	InUseCode refusal.Code
	// RetireKeeps says retiring a block keeps what uses it running, so a
	// retire is never refused in use; only a delete is.
	RetireKeeps bool
	// Writes is the object kinds the adapter writes, for labels and least
	// privilege, and RBAC the grant the kind generates for a block.
	Writes []GVK
	RBAC   func(Block) []PolicyRule
	// Person is the codes a change of the kind always needs a person for.
	Person func(Change) []refusal.Code
	// AuditPredicate is the predicate type of the record a publish writes.
	AuditPredicate string
	// EditPaths are the dotted paths of the kind's document a change sets
	// with Edit.Set, each <name> one segment; none takes no Set.
	EditPaths []string
	// Live says the kind's planner reads what runs: a draft may start from
	// the running values (Start.AdoptLive) and reset keys to their
	// defaults (Edit.Reset).
	Live bool
	// NA is why a baseline field does not apply, by field name.
	NA map[string]string
	// Pending is the story that fills the row; "" once filled.
	Pending string
}

// predicateSigned is the cosign signature predicate; the delivery
// predicates the kernel's kinds write live in pkg/predicate.
const predicateSigned = "https://sigstore.dev/cosign/sign/v1"

// The reasons the kernel's rows record for fields their owners fill.
const (
	noOwnSuite    = "no checks beyond the block suite"
	grantsNothing = "grants nothing"
)

// Kinds is one row per registered block kind, in the order they were
// added; stories append rows and fill pending ones, never remove one.
func Kinds() []KindSpec {
	doc := validation.SchemaBytes()
	// ponytail: the promoter's Flux applier kinds (pkg/delivery FluxApplierObjects) and the Pacto resource it writes from
	// bindings.yaml for a service with no deploy artifact, and the NetworkPolicies of a default-deny environment (Network);
	// an Argo CD applier adds its own when it writes objects.
	promoter := []GVK{{"source.toolkit.fluxcd.io", "v1", "OCIRepository"}, {"kustomize.toolkit.fluxcd.io", "v1", "Kustomization"},
		{"helm.toolkit.fluxcd.io", "v2", "HelmRelease"}, {"pacto.trianalab.io", "v1", "Pacto"}, {"networking.k8s.io", "v1", "NetworkPolicy"}}
	return []KindSpec{
		{Kind: KindService,
			Purpose: "a service's contract: a new service (start scratch, workload or external) " +
				"or a new revision of a published one (edit, no start)",
			Starts:   []string{"scratch", "workload", "external", "revision"},
			Document: doc, Adapter: "promoter", Person: destructive, SchemaSource: SchemaContract, Schema: contractSchema,
			Bindings: unbound,
			InUse:    usesOf(KindService), InUseCode: refusal.VersionInUse, Writes: promoter, AuditPredicate: predicateSigned, EditPaths: append(slices.Clone(ServiceEditPaths), ServiceLifecyclePaths...),
			NA: map[string]string{"Suite": noOwnSuite, "RBAC": grantsNothing}},
		{Kind: KindOffering,
			Purpose:  "infrastructure the platform offers services, bound to an adapter per environment",
			Starts:   []string{"inferred", "wrap", "catalog", "import"},
			Document: doc, Adapter: "crossplane", Consumed: true, Person: destructive, SchemaSource: SchemaProducerCRD,
			Schema: contractSchema, Bindings: offeringBindings, InUse: usesOf(KindOffering), InUseCode: refusal.OfferingInUse, RetireKeeps: true, AuditPredicate: predicateSigned,
			EditPaths: append(slices.Clone(ContractEditPaths), OfferingEditPaths...),
			NA:        map[string]string{"Suite": noOwnSuite, "Writes": "the claim kind comes from each environment's producer", "RBAC": grantsNothing}},
		{Kind: KindGoldenPath,
			Purpose:  "a template services start from, or a new service created from one (start golden_path)",
			Starts:   []string{"golden-path", "inferred", "import", "upgrade-origin"},
			Document: doc, Adapter: "none", Consumed: true, Person: destructive, SchemaSource: SchemaTemplateVars,
			Schema: contractSchema, Bindings: templateBindings, InUse: usesOf(KindGoldenPath), InUseCode: refusal.GoldenPathInUse, RetireKeeps: true,
			AuditPredicate: predicateSigned, EditPaths: GoldenPathEditPaths, Suite: []SuiteCheck{{n: 16, name: "variables render", run: variablesCheck}},
			NA: map[string]string{"Writes": "a golden path writes nothing to a cluster", "RBAC": grantsNothing}},
		{Kind: KindEnvironmentOffering,
			Purpose:  "an environment the platform offers, such as a temporary one, made from an offering",
			Starts:   []string{"import"},
			Document: doc, Adapter: "crossplane", Consumed: true, Person: environmentPerson, SchemaSource: SchemaProducerCRD,
			Schema: contractSchema, Bindings: unbound, InUseCode: refusal.EnvironmentInUse, AuditPredicate: predicate.ProvisionIntent,
			NA: map[string]string{"Suite": noOwnSuite, "RBAC": grantsNothing,
				"InUse":  "an environment is deleted once no accepted revision or rung declares it, or its expiry passes; never by a delete of its own",
				"Writes": "the composite kind comes from the offering's producer"}},
		{Kind: KindLadder,
			Purpose:  "the platform map: each environment's offerings and upstreams, the promotion ladders and their gates",
			Document: ladderDocument, Adapter: "promoter", Person: destructive,
			SchemaSource: SchemaSettings, Schema: embedded(ladderDocument),
			InUse: usesOf(KindLadder), InUseCode: refusal.LadderInUse, AuditPredicate: predicate.Settings, EditPaths: LadderEditPaths,
			NA: installationNA("", "the promoter follows the ladder; the map writes no object of its own")},
		{Kind: KindPolicy,
			Purpose: "a delivery gate a ladder names: policy, impact, readiness, approval, runtime, " +
				"window (a recurring hold by day and hour in a timezone, and freezes), progressive, vulnerability or external",
			Starts:   []string{"import"},
			Document: policyDocument, Adapter: "promoter", Person: destructive,
			SchemaSource: SchemaGateType, Schema: embedded(policyDocument),
			InUse: gateUses, InUseCode: refusal.BlockInUse, AuditPredicate: predicate.Settings, NA: installationNA("", "the promoter evaluates the gate at a transition; it writes no object")},
		{Kind: KindAgentAccess,
			Purpose:  "the tools, namespaces and environments an agent identity may use",
			Document: agentAccessDocument, Adapter: "operator", Person: destructive, SchemaSource: SchemaToolList,
			Schema: embedded(agentAccessDocument), InUse: neverInUse, AuditPredicate: predicate.Settings,
			Writes: []GVK{{"rbac.authorization.k8s.io", "v1", "RoleBinding"}, {"rbac.authorization.k8s.io", "v1", "ClusterRoleBinding"}},
			NA:     installationNA("revoked or replaced, never in use: a grant is the agents' own access", "")},
		{Kind: KindSettings,
			Purpose:  "the installation's own settings, the values its Pacto release runs with",
			Starts:   []string{"revision", "adopt-live"},
			Document: settingsDocument, Adapter: "settings", Person: destructive, SchemaSource: SchemaSettings,
			Schema: embedded(settingsDocument), Writes: []GVK{{Version: "v1", Kind: "ConfigMap"}, {"apps", "v1", "Deployment"}},
			AuditPredicate: predicate.Settings, Live: true, NA: installationNA("revoked or replaced, never in use", "")},
		{Kind: KindAdoption,
			Purpose:  "an object Flux or Argo CD applies, handed over to Pacto one step at a time",
			Document: adoptionDocument, Adapter: "operator", Person: destructive, SchemaSource: SchemaContract, AuditPredicate: predicate.Settings,
			Writes: []GVK{{"argoproj.io", "v1alpha1", "Application"}, {"kustomize.toolkit.fluxcd.io", "v1", "Kustomization"}, {"helm.toolkit.fluxcd.io", "v2", "HelmRelease"}},
			NA: map[string]string{"Schema": "the declaration is two annotation keys pkg/delivery spells; the document names the object and the step",
				"Bindings": "an adoption plan takes no parameters", "Suite": noOwnSuite,
				"InUse": "a revert is a published step back (--step revert); nothing uses an adoption declaration", "RBAC": grantsNothing}},
		{Kind: KindSource,
			Purpose:  "a data source the installation reads, such as an applier (Flux, Argo CD), costs or a child installation",
			Document: sourceDocument(), Adapter: "operator", Person: plannerDecides, SchemaSource: SchemaConnector,
			Schema: func(context.Context, *Kernel, Target) ([]byte, string, error) { return sourceDocument(), "1", nil }, Bindings: unbound,
			InUse: usesOf(KindSource), InUseCode: refusal.BlockInUse, AuditPredicate: predicateSigned,
			NA: map[string]string{"Suite": noOwnSuite, "Writes": "a source writes nothing to a cluster: the operator reads it", "RBAC": grantsNothing}},
		{Kind: KindProducer,
			Purpose: "what makes an offering: a Crossplane provider, function or configuration package, a chart " +
				"or one Pacto hosts, and the members it installs on",
			Starts:   []string{"scratch", "import"},
			Document: producer.SchemaBytes(), Adapter: "producer-installer", Person: destructive,
			SchemaSource: SchemaProducerCRD, Suite: []SuiteCheck{{n: 16, name: "producer document", run: producerDocCheck}},
			InUse: producerInUse, InUseCode: refusal.BlockInUse,
			Writes: producerWrites(), AuditPredicate: predicateSigned, Schema: producerSchema,
			NA: map[string]string{"Bindings": "a producer has no consumer parameters",
				"RBAC": "the installer's ClusterRole is fixed by the chart (KB-S5-2); the generated grant is the cloud policy"}},
		{Kind: KindClusterMember,
			Purpose:  "a cluster that joins this installation as a member, or leaves it",
			Document: memberDocument, Adapter: "operator", Person: destructive, SchemaSource: SchemaChartValues,
			Schema: func(context.Context, *Kernel, Target) ([]byte, string, error) { return memberDocument, "1", nil }, Bindings: unbound,
			InUse: usesOf(KindClusterMember), InUseCode: refusal.EnvironmentInUse, AuditPredicate: predicate.ClusterJoin,
			NA: map[string]string{"Suite": noOwnSuite, "RBAC": grantsNothing,
				"Writes": "the hub writes nothing to a member: the member joins with its own signed snapshot and leaves by a person's signed removal"}},
		catalogKind(),
		{Kind: KindPlacement,
			Purpose:  "where an environment runs: a cluster member, a namespace on one, or an environment offering",
			Document: placementDocument, Adapter: "promoter", Person: destructive, SchemaSource: SchemaSettings,
			Schema: embedded(placementDocument), InUse: usesOf(KindPlacement), InUseCode: refusal.EnvironmentInUse, AuditPredicate: predicate.Settings,
			Writes: []GVK{{Version: "v1", Kind: "Namespace"}, {Version: "v1", Kind: "ResourceQuota"}, {Version: "v1", Kind: "LimitRange"},
				{"networking.k8s.io", "v1", "NetworkPolicy"}},
			NA: installationNA("", "")},
		{Kind: KindInterface,
			Purpose:  "a canonical interface: the core every adapter of it honours, a new one (start scratch) or a new revision of its core (edit, no start)",
			Starts:   []string{"scratch", "import", "catalog", "inferred", "revision"},
			Document: doc, Adapter: "none", Person: destructive, SchemaSource: SchemaContract, Schema: contractSchema,
			Bindings: interfaceBindings, Suite: []SuiteCheck{{n: 16, name: "interface core", run: interfaceCoreCheck}},
			InUse: interfaceInUse, InUseCode: refusal.BlockInUse, AuditPredicate: predicateSigned, EditPaths: InterfaceEditPaths,
			NA: map[string]string{"Writes": "an interface writes nothing: its XRD ships in its own Crossplane package", "RBAC": grantsNothing}},
		{Kind: KindAdapter,
			Purpose:  "one implementation of a canonical interface, a new one (start scratch) or a new revision of its mapping (edit, no start)",
			Starts:   []string{"scratch", "import", "catalog", "inferred", "revision"},
			Document: doc, Adapter: "crossplane", Person: destructive, SchemaSource: SchemaContract, Schema: contractSchema,
			Bindings: adapterBindings, Suite: []SuiteCheck{{n: 16, name: "conformance kit (static)", judge: kitCheck}},
			InUse: adapterInUse, InUseCode: refusal.BlockInUse, AuditPredicate: predicateSigned, EditPaths: AdapterEditPaths,
			NA: map[string]string{"Writes": "the composite kind is the target the adapter's producers.yaml names", "RBAC": grantsNothing}},
		{Kind: KindStage,
			Purpose:  "a Stage: one service in one environment, its candidates, autonomy and gates (vulnerabilities, waves, error budget, verify)",
			Document: stageDocument, Adapter: "promoter", Person: destructive, SchemaSource: SchemaSettings,
			Schema: embedded(stageDocument), InUse: usesOf(KindStage), InUseCode: refusal.BlockInUse, AuditPredicate: predicate.Settings,
			EditPaths: StageEditPaths, Writes: []GVK{{"delivery.pacto.trianalab.io", "v1", "Stage"}}, NA: installationNA("", "")},
	}
}

// StageEditPaths are the paths of a Stage document a change sets over its
// newest declaration: one gate, or one field of a gate, such as
// spec.gates.vulnerabilities.minSeverity; null removes it.
var StageEditPaths = []string{"spec.gates.<gate>", "spec.gates.<gate>.<field>"}

// LadderEditPaths are the paths of the platform map a ladder change sets
// (DM-28): the offerings and upstreams of an environment, the path and the
// gates of a named ladder, keyed by the segment <from>><to>, and the
// assignment rules.
var LadderEditPaths = []string{"environments.<env>.offerings", "environments.<env>.upstreams", "ladders.<ladder>.path",
	"ladders.<ladder>.gates.<from>><to>", "assignments"}

// ladderGatesKey names the form of a gates key, with an example.
const ladderGatesKey = "a gates key is the segment from one environment of the ladder's path to the next, such as ladders.web.gates.staging>production"

// ServiceEditPaths are the fields of a published service revision a change
// sets: pacto_edit's arguments, each its typed JSON value, but the folder it
// reads (path), the dry run and the name, which is the revision's
// repository; and AttachPath, which the service planner resolves through
// Attach into the values pacto_edit then checks.
var ServiceEditPaths = []string{AttachPath, "version", "owner", "domain", "offering", "summary", "add_interfaces", "remove_interfaces",
	"add_dependencies", "remove_dependencies", "add_configuration_refs", "remove_configuration_refs", "add_environments",
	"remove_environments", "set_environment_values", "set_environment_expires", "lifecycle", "template", "add_policy_refs", "workload", "stores_data",
	"data_survives_restart", "data_shared_across_instances", "data_loss_impact", "add_config_properties", "set_metadata",
	"remove_metadata", "set_publish", "set_bindings"}

// AttachPath is the service edit path that attaches configurations:
// [{attachable, target}], each the name of a configuration of the service
// claiming an attachable offering and the configuration it attaches to,
// empty for the service itself.
const AttachPath = "attach"

// OfferingEditPaths are the paths of an offering's binding a change sets
// in its producers.yaml (D8, D9): the interface it implements (a new
// offering's core is copied from it), the default adapter and its platform
// values, the default adapter per class, and per environment the adapter,
// its platform values and its adapter per class, the cloud accounts its
// claims may reach, and the overlay (D2) that narrows the interface's
// fields for teams, once and per environment; or, in place of implements,
// the parts of a composed offering (D3), written on its contract.
var OfferingEditPaths = []string{"implements", "parts", "adapter", "adapterValues.<field>", "adapterByClass.<class>", "adapters.<env>.ref",
	"adapters.<env>.values.<field>", "adapters.<env>.classes.<class>", "allowedAccounts", "overlay", "adapters.<env>.overlay"}

// AdapterEditPaths are the paths a change of an adapter sets: the
// canonical interface it implements (the only one a brownfield adapter
// drafted from an inferred offering takes, D17) and, over its newest
// published revision, its mapping in producers.yaml (the producer package,
// the target composite kind, the Composition per class, the kinds it
// creates and its outputs, such as outputs.keyMap.<key>) and the
// Compositions it carries under crossplane/<name>.yaml; the summary and
// owner of its contract's next version take ContractEditPaths too.
var AdapterEditPaths = append([]string{"implements", "version", "summary", "owner", "producer", "target", "classes.<class>", "creates",
	"outputs.<field>", "outputs.keyMap.<key>", "compositions.<name>"}, ContractEditPaths...)

// InterfaceEditPaths are the paths a change of a canonical interface sets
// over its newest published revision: a field of its interface block
// (outputs, conditions, creates, category, family), a property of its core
// (also declared on the spec of its embedded XRD) or the core's required
// list, null removing it; and the ContractEditPaths of its contract's next
// version.
var InterfaceEditPaths = append([]string{"version", "summary", "owner", "interface.<field>", "core.properties.<property>", "core.required"}, ContractEditPaths...)

// embedded is a Schema that answers doc, the kind's document this Pacto
// carries: the installation's own kinds are read at the version that runs.
func embedded(doc []byte) func(context.Context, *Kernel, Target) ([]byte, string, error) {
	return func(context.Context, *Kernel, Target) ([]byte, string, error) { return doc, "embedded", nil }
}

// GoldenPathEditPaths are the paths of a published golden path a change
// sets in its next version: an offering it bundles, added (set to its ref
// and compatibility) or dropped (set to null), and its summary and owner
// (ContractEditPaths).
var GoldenPathEditPaths = append([]string{"dependencies.<name>"}, ContractEditPaths...)

// ServiceLifecyclePaths are the paths of a published service's contract a
// change sets in its next version without pacto_edit's engine
// (LifecycleDraft): its lifecycle, a dependency it drops (set to null) or
// whose range it sets, and its owner: the team and dri it is reassigned to
// and its contact routes (the whole service.owner.contacts list).
var ServiceLifecyclePaths = append([]string{"service.lifecycle.deprecated", "service.lifecycle.sunset", "service.lifecycle.successor", "dependencies.<name>",
	"dependencies.<name>.compatibility"},
	ContractEditPaths...)

// ContractEditPaths are the paths every published contract's next version
// sets in place (#600 M13c2, Edit): its summary and its owner. An offering
// and a golden path take only these; their values and parameters change in
// their folder.
var ContractEditPaths = []string{"service.summary", "service.owner.team", "service.owner.dri", "service.owner.contacts"}

// installationNA is the reasons a row of the installation's own kinds
// (settings, gates, agent access, the platform map, placements) records:
// its document takes no parameters and it runs no checks beyond the block
// suite, plus who uses a block of it and what it writes. Each publishes a
// signed settings-format declaration (predicate.Settings).
// An empty inUse is a row that fills InUse.
func installationNA(inUse, writes string) map[string]string {
	na := map[string]string{"Bindings": "the document is the change: it takes no parameters", "Suite": noOwnSuite, "InUse": inUse,
		"Writes": writes, "RBAC": grantsNothing}
	if inUse == "" {
		delete(na, "InUse")
	}
	return na
}

// adoptionDocument is the closed document of an adoption plan: which
// declared object (its kind and namespace beside the block's name) and the
// step to plan (the next one when absent).
var adoptionDocument = []byte(`{"type":"object","additionalProperties":false,"properties":{` +
	`"kind":{"type":"string","enum":["Application","Kustomization","HelmRelease"]},` +
	`"namespace":{"type":"string","maxLength":63},` +
	`"step":{"type":"string","enum":["gate","oci","revert"]}}}`)

// catalogKind is a catalog the installation imports, declared whole: its
// name, OCI reference and the identity and issuer its signature carries. It
// is read beside the trust list's (listCatalogs); removing it is refused
// while a block imported from it is in use (CatalogInUse).
func catalogKind() KindSpec {
	return KindSpec{Kind: KindCatalog, Purpose: "a signed catalog the installation imports blocks from",
		Document: catalogDocument, Adapter: "settings", Person: destructive, SchemaSource: SchemaSettings,
		Schema: embedded(catalogDocument), InUse: usesOf(KindCatalog), InUseCode: refusal.CatalogInUse, AuditPredicate: predicate.Settings,
		NA: installationNA("", "a catalog is a list the kernel reads; it writes no object")}
}

// contractSchema is the contract schema at the pactoVersion t names (the
// newest for a block not written yet) and that version, the schema of
// truth of the kinds a contract describes. A version this Pacto holds no
// schema for is unreadable, never answered from another version.
func contractSchema(_ context.Context, _ *Kernel, t Target) ([]byte, string, error) {
	v := cmp.Or(t.Contract, contract.Current())
	doc := validation.SchemaBytesOf(v)
	if doc == nil {
		return nil, "", fmt.Errorf("pactoVersion %s has no schema in this Pacto: upgrade Pacto to read it", v)
	}
	return doc, v, nil
}

// environmentPerson is the person rule of an environment: deleting or
// retiring one needs a person (its plan decides an expiry delete, which
// needs none).
func environmentPerson(c Change) []refusal.Code {
	if c.Action == ActionDelete || c.Action == ActionRetire {
		return []refusal.Code{refusal.EnvironmentDeleteNeedsPerson}
	}
	return nil
}

// plannerDecides is the person rule of a kind whose planner judges each
// change against what it read (see [SourcePerson]).
func plannerDecides(Change) []refusal.Code { return nil }

// destructive is the person rule every kind shares: deleting or retiring a
// block needs a person.
func destructive(c Change) []refusal.Code {
	if c.Action == ActionDelete || c.Action == ActionRetire {
		return []refusal.Code{refusal.DestructiveNeedsPerson}
	}
	return nil
}
