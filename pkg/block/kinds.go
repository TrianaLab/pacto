package block

import (
	"cmp"
	"context"
	"fmt"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// KindSpec is one block kind and its baseline: the closed JSON Schema of
// its document, who applies it, whether other services consume it, where
// its schema of truth lives, how its parameters bind, what uses a block of
// it, what it writes and grants, who decides and what its publish records.
// A field that does not apply carries its reason in NA; a row a later
// story fills names that story in Pending, and no planner plans it.
type KindSpec struct {
	Kind Kind
	// Document is the closed JSON Schema of the kind's document: the
	// newest contract schema for the kinds a contract describes.
	Document []byte
	// Adapter is who applies the kind: "promoter", "crossplane", "settings"
	// (the operator, into the installation's own config) or "none".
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
	// Writes is the object kinds the adapter writes, for labels and least
	// privilege, and RBAC the grant the kind generates for a block.
	Writes []GVK
	RBAC   func(Block) []PolicyRule
	// Person is the codes a change of the kind always needs a person for.
	Person func(Change) []refusal.Code
	// AuditPredicate is the predicate type of the record a publish writes.
	AuditPredicate string
	// Live says the kind's planner reads what runs: a draft may start from
	// the running values (Start.AdoptLive) and reset keys to their
	// defaults (Edit.Reset).
	Live bool
	// NA is why a baseline field does not apply, by field name.
	NA map[string]string
	// Pending is the story that fills the row; "" once filled.
	Pending string
}

// The predicates the publishes of the kernel's kinds write, spelled here
// so the kernel imports no delivery package.
const (
	predicateSigned     = "https://sigstore.dev/cosign/sign/v1"
	predicateAcceptance = "delivery.pacto.trianalab.io/acceptance/v1"
	// predicateSettings is the signed declaration of the installation's
	// own kinds: settings, which the operator applies to its settings
	// ConfigMap, and the platform map, gates, agent access and placements
	// the promoter and the agent tools read.
	predicateSettings = "delivery.pacto.trianalab.io/settings/v1"
)

// The reasons the kernel's rows record for fields their owners fill.
const (
	noOwnSuite    = "no checks beyond the block suite"
	grantsNothing = "grants nothing"
)

// Kinds is one row per registered block kind, in the order they were
// added; stories append rows and fill pending ones, never remove one.
func Kinds() []KindSpec {
	doc := validation.SchemaBytes()
	// ponytail: the promoter's Flux applier kinds (pkg/delivery FluxApplierObjects); an Argo CD applier adds its own when it writes objects.
	promoter := []GVK{{"source.toolkit.fluxcd.io", "v1", "OCIRepository"}, {"kustomize.toolkit.fluxcd.io", "v1", "Kustomization"},
		{"helm.toolkit.fluxcd.io", "v2", "HelmRelease"}}
	return []KindSpec{
		{Kind: KindService, Document: doc, Adapter: "promoter", Person: destructive, SchemaSource: SchemaContract, Schema: contractSchema,
			Bindings: unbound,
			InUse:    usesOf(KindService), InUseCode: refusal.VersionInUse, Writes: promoter, AuditPredicate: predicateSigned,
			NA: map[string]string{"Suite": noOwnSuite, "RBAC": grantsNothing}},
		{Kind: KindOffering, Document: doc, Adapter: "crossplane", Consumed: true, Person: destructive, SchemaSource: SchemaProducerCRD,
			Schema: contractSchema, Bindings: offeringBindings, InUse: usesOf(KindOffering), InUseCode: refusal.OfferingInUse, AuditPredicate: predicateAcceptance,
			NA: map[string]string{"Schema": "the producer schema: 515-S5b", "Suite": noOwnSuite,
				"Writes": "the claim kind comes from the producer: 515-S5b", "RBAC": grantsNothing}},
		{Kind: KindGoldenPath, Document: doc, Adapter: "none", Consumed: true, Person: destructive, SchemaSource: SchemaTemplateVars,
			Schema: contractSchema, Bindings: unbound, InUseCode: refusal.GoldenPathInUse, AuditPredicate: predicateSigned,
			NA: map[string]string{"Suite": noOwnSuite, "InUse": "pending 515-S8",
				"Writes": "a golden path writes nothing to a cluster", "RBAC": grantsNothing}},
		pending(KindEnvironmentOffering, SchemaProducerCRD, refusal.BlockInUse, "515-S13"),
		{Kind: KindLadder, Document: ladderDocument, Adapter: "promoter", Person: destructive, SchemaSource: SchemaSettings, Schema: embedded(ladderDocument),
			InUseCode: refusal.LadderInUse, AuditPredicate: predicateSettings, NA: installationNA("the services that follow a ladder: 511-S9, the ladder's in-use rule",
				"the promoter follows the ladder; the map writes no object of its own")},
		{Kind: KindPolicy, Document: policyDocument, Adapter: "promoter", Person: destructive, SchemaSource: SchemaGateType, Schema: embedded(policyDocument),
			InUse: gateUses, InUseCode: refusal.BlockInUse, AuditPredicate: predicateSettings, NA: installationNA("", "the promoter evaluates the gate at a transition; it writes no object")},
		{Kind: KindAgentAccess, Document: agentAccessDocument, Adapter: "settings", Person: destructive, SchemaSource: SchemaToolList,
			Schema: embedded(agentAccessDocument), AuditPredicate: predicateSettings, NA: installationNA("revoked or replaced, never in use",
				"the read-only Role per namespace the grant binds to (KB-S9-5)")},
		{Kind: KindSettings, Document: settingsDocument, Adapter: "settings", Person: destructive, SchemaSource: SchemaSettings,
			Schema: embedded(settingsDocument), Writes: []GVK{{Version: "v1", Kind: "ConfigMap"}, {"apps", "v1", "Deployment"}},
			AuditPredicate: predicateSettings, Live: true, NA: installationNA("revoked or replaced, never in use", "")},
		{Kind: KindAdoption, Document: adoptionDocument, Adapter: "none", Person: destructive, SchemaSource: SchemaContract,
			NA: map[string]string{"Schema": "the declaration is two annotation keys pkg/delivery spells; the document names the object and the step",
				"Bindings": "an adoption plan takes no parameters", "Suite": noOwnSuite,
				"InUse":  "a person removes the annotation in Git; nothing uses an adoption plan",
				"Writes": "a plan writes nothing; the operator switches the source through the adopt operation", "RBAC": grantsNothing,
				"AuditPredicate": "nothing is published: a person commits the declaration"}},
		pending(KindSource, SchemaConnector, refusal.BlockInUse, "515-S14"),
		pending(KindProducer, SchemaProducerCRD, refusal.BlockInUse, "515-S5b"),
		pending(KindClusterMember, SchemaChartValues, refusal.BlockInUse, "515-S14"),
		pending(KindCatalog, SchemaConnector, refusal.CatalogInUse, "515-S14"),
		{Kind: KindPlacement, Document: placementDocument, Adapter: "promoter", Person: destructive, SchemaSource: SchemaSettings,
			Schema: embedded(placementDocument), InUseCode: refusal.EnvironmentInUse, AuditPredicate: predicateSettings,
			Writes: []GVK{{Version: "v1", Kind: "Namespace"}, {Version: "v1", Kind: "ResourceQuota"}, {Version: "v1", Kind: "LimitRange"},
				{"networking.k8s.io", "v1", "NetworkPolicy"}},
			NA: installationNA("the services the promoter places on the target: the environment's own in-use rule (EnvironmentInUse on the ladder plan)", "")},
	}
}

// embedded is a Schema that answers doc, the kind's document this Pacto
// carries: the installation's own kinds are read at the version that runs.
func embedded(doc []byte) func(context.Context, *Kernel, Target) ([]byte, string, error) {
	return func(context.Context, *Kernel, Target) ([]byte, string, error) { return doc, "embedded", nil }
}

// installationNA is the reasons a row of the installation's own kinds
// (settings, gates, agent access, the platform map, placements) records:
// its document takes no parameters and it runs no checks beyond the block
// suite, plus who uses a block of it and what it writes. Each publishes a
// signed settings-format declaration (predicateSettings).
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

// pending is a row a later story fills.
func pending(kind Kind, src SchemaSource, inUse refusal.Code, story string) KindSpec {
	return KindSpec{Kind: kind, SchemaSource: src, InUseCode: inUse, Person: destructive, Pending: story}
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

// destructive is the person rule every kind shares: deleting or retiring a
// block needs a person.
func destructive(c Change) []refusal.Code {
	if c.Action == ActionDelete || c.Action == ActionRetire {
		return []refusal.Code{refusal.DestructiveNeedsPerson}
	}
	return nil
}
