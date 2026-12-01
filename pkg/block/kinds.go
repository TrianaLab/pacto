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
	// Adapter is who applies the kind: "promoter", "crossplane" or "none".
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
		pending(KindLadder, SchemaSettings, refusal.LadderInUse, "511-S9"),
		pending(KindPolicy, SchemaGateType, refusal.BlockInUse, "511-S9"),
		pending(KindAgentAccess, SchemaToolList, "", "511-S9"),
		pending(KindSettings, SchemaSettings, "", "511-S9"),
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
		pending(KindPlacement, SchemaSettings, refusal.EnvironmentInUse, "511-S9"),
	}
}

// adoptionDocument is the closed document of an adoption plan: which
// declared object (its kind and namespace beside the block's name) and the
// step to plan (the next one when absent).
var adoptionDocument = []byte(`{"type":"object","additionalProperties":false,"properties":{` +
	`"kind":{"type":"string","enum":["Application","Kustomization","HelmRelease"]},` +
	`"namespace":{"type":"string","maxLength":63},` +
	`"step":{"type":"string","enum":["gate","oci","revert"]}}}`)

// pending is a row a later story fills: a kind with no in-use code is one
// a person revokes or replaces, never one in use.
func pending(kind Kind, src SchemaSource, inUse refusal.Code, story string) KindSpec {
	s := KindSpec{Kind: kind, SchemaSource: src, InUseCode: inUse, Person: destructive, Pending: story}
	if inUse == "" {
		s.NA = map[string]string{"InUse": "revoked or replaced, never in use"}
	}
	return s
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
