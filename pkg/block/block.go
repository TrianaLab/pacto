// Package block is the kernel every building block goes through: one
// description of a block (its kind, closed parameters, outputs,
// requirements, suite and provenance), the facts of the installation it is
// checked against and the one validator, Check. It is Kubernetes-free and
// never imports pkg/delivery, internal/* or an adapter: the delivery gate,
// the CLI, the MCP block tools and the /api/block routes call it, never the
// reverse.
package block

import (
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// Kind names what a block is. Kinds are data: each is a row of Kinds().
type Kind string

// The block kinds. Rows land in Kinds() with the story that plans the kind.
const (
	KindService             Kind = "service"
	KindOffering            Kind = "offering"
	KindGoldenPath          Kind = "golden-path"
	KindEnvironmentOffering Kind = "environment-offering"
	KindSettings            Kind = "settings"
	KindPolicy              Kind = "policy"
	KindAgentAccess         Kind = "agent-access"
	KindAdoption            Kind = "adoption"
	KindLadder              Kind = "ladder"
	KindSource              Kind = "source"
	KindProducer            Kind = "producer"
	KindClusterMember       Kind = "cluster-member"
	KindCatalog             Kind = "catalog"
	KindPlacement           Kind = "placement"
	// KindInterface is a canonical interface (pactoVersion 2.6): the core
	// every adapter of it honours. KindAdapter is one implementation of
	// one interface. Neither is consumed: consumers reference an offering.
	KindInterface Kind = "interface"
	KindAdapter   Kind = "adapter"
	// KindStage is one Stage: a service in one environment and its gates,
	// the object the promoter applies from the Stage's signed declaration.
	KindStage Kind = "stage"
)

// SchemaSource is where a kind's schema of truth lives, read at the exact
// version in use.
type SchemaSource string

// The schema sources (KB-S7-1).
const (
	SchemaContract       SchemaSource = "contract"
	SchemaProducerCRD    SchemaSource = "producer-crd"
	SchemaChartValues    SchemaSource = "chart-values"
	SchemaClusterOpenAPI SchemaSource = "cluster-openapi"
	SchemaGateType       SchemaSource = "gate-type"
	SchemaTemplateVars   SchemaSource = "template-vars"
	SchemaToolList       SchemaSource = "tool-list"
	SchemaSettings       SchemaSource = "settings"
	SchemaConnector      SchemaSource = "connector"
)

// GVK names a Kubernetes object kind without importing Kubernetes: an
// adapter converts.
type GVK struct {
	Group   string `json:"group,omitempty"`
	Version string `json:"version"`
	Kind    string `json:"kind"`
}

// PolicyRule is one rule of the grant a kind generates, the Kubernetes
// shape without importing Kubernetes: an adapter converts.
type PolicyRule struct{ APIGroups, Resources, Verbs, ResourceNames []string }

// Target is where a kind's schema is read: the block at its exact version
// and, for a schema the cluster serves, the cluster and namespace. Contract
// is the pactoVersion the block declares, which a contract-sourced schema
// is read at; empty for a block not written yet, read at the newest.
type Target struct {
	Ref                Ref
	Cluster, Namespace string
	Contract           string
}

// Use is one place that uses a block: a service in an environment, or a
// place named otherwise (a ladder, a cluster). A Hidden use is one the
// caller may not see: it is counted, never named. Revision is the block's
// version the use was made from, when the kind records one (a golden
// path's service.origin).
type Use struct {
	Service, Environment, Place string
	Hidden                      bool
	Revision                    string `json:",omitempty"`
	// Via is where a use (schemax.SlotUse) of another service sets it,
	// "<configuration>.<path>" ("ingest-route.gateway"), "" for any other
	// use; Serves is the name it uses and Cluster the cluster its
	// environment runs in, "" when none is known.
	Via     string `json:",omitempty"`
	Serves  string `json:",omitempty"`
	Cluster string `json:",omitempty"`
}

// Object is one Kubernetes object as unstructured JSON, without importing
// Kubernetes.
type Object = map[string]any

// Origin says where a block's draft came from.
type Origin string

// The origins of a block.
const (
	OriginAuthored Origin = "authored"
	OriginInferred Origin = "inferred"
	OriginWrapped  Origin = "wrapped"
	OriginCatalog  Origin = "catalog"
	OriginImported Origin = "imported"
)

// Ref is a block's published reference; Digest is set once resolved.
type Ref struct {
	Repo    string `json:"repo"`
	Version string `json:"version,omitempty"`
	Digest  string `json:"digest,omitempty"`
}

// Block is one building block as the kernel reads it.
type Block struct {
	Ref  Ref
	Kind Kind
	// Name is the name consumers know the block by: service.offering for an
	// offering, the service name otherwise.
	Name string
	// Version is the version the bundle declares (service.version), which
	// the reference's tag need not spell.
	Version string
	// Contract is the pactoVersion the bundle declares, the version its
	// kind's contract schema is read at.
	Contract string
	// Params is the block's closed parameter schema, tiers included.
	Params schemax.Doc
	// ParamsUnread, when set, is why the parameter space was not read in
	// full (a configuration whose schema is a ref, or more than one): the
	// parameter checks are not run, never passed on what was not read.
	ParamsUnread string
	Produces     []Output
	Requires     []Requirement
	Suite        []contract.Check
	Provenance   Provenance
	// Files are the block's bundle files by path, as published.
	Files map[string][]byte
	// Overlay, when set, is the consumer's narrowing of Params, a JSON
	// Schema signed with the import's acceptance: values are checked
	// against both, so it can only refuse more (see [Check]).
	Overlay schemax.Doc
	// EnvOverlays are an offering's overlays per environment (D2,
	// producers.yaml adapters.<env>.overlay): values are judged in each
	// against Params narrowed by it too.
	EnvOverlays map[string]schemax.Doc
}

// Values is the declaration of an installation document a listing answers
// (a whole-document kind: settings, a gate, agent access, a placement or the platform map) as decoded values; nil for any
// other kind.
func (b Block) Values() map[string]any {
	var v map[string]any
	if slices.Contains(WholeDocumentKinds, b.Kind) {
		_ = yaml.Unmarshal(b.Files[string(b.Kind)+".yaml"], &v) // the kernel wrote it from decoded values
	}
	return v
}

// Declarations is the block's declarations as published: the document of a
// kind declared whole (settings, agent access, a placement...), a
// producer's declaration, its contract otherwise.
func (b Block) Declarations() []byte {
	if slices.Contains(WholeDocumentKinds, b.Kind) {
		return b.Files[string(b.Kind)+".yaml"]
	}
	return b.Files[declarationsFile(b.Kind)]
}

// Output is one thing a block produces: an interface, a capability or a
// connection key, by name.
type Output struct {
	Kind string `json:"kind" doc:"interface, capability or connection key"`
	Name string `json:"name" doc:"Its name"`
}

// Requirement is one thing a block needs from elsewhere: a dependency, an
// external system, a provider configuration, a producer or a slot. Ref is
// the OCI reference of a required block; Readiness is the claim that checks
// an external requirement once it is set up, and Provider the
// SetupProviders entry its setup steps are for (generic when empty). A
// requirement whose Kind names a block kind is a slot, filled by Ref and
// required unless Optional. Observed is the detection that observed a
// producer Pacto never installs.
type Requirement struct {
	Kind      string `json:"kind" doc:"dependency, external, a provider configuration, producer or a block kind for a slot"`
	Name      string `json:"name" doc:"The name of what it needs"`
	Ref       string `json:"ref,omitempty" doc:"The OCI reference of a required block, or the block that fills a slot"`
	Readiness string `json:"readiness,omitempty" doc:"The claim that checks an external requirement once it is set up"`
	Provider  string `json:"provider,omitempty" doc:"The setup provider its steps are for; generic when empty"`
	Optional  bool   `json:"optional,omitempty" doc:"A slot that need not be filled"`
	Observed  string `json:"observed,omitempty" doc:"The detection that observed a producer Pacto never installs"`
	// Cost is what a producer says its instances cost: CostNone, or "" when
	// it says nothing, which is a cost.
	Cost string `json:"cost,omitempty" doc:"What a producer says its instances cost; empty when it says nothing"`
	// Environments are the environments a producer makes the offering in
	// (DM-11), none when it makes it in every one.
	Environments []string `json:"environments,omitempty" doc:"The environments a producer makes the offering in; none means every one"`
}

// The requirement kinds the kernel reads beyond slots.
const (
	RequirementExternal = "external"
	RequirementProducer = "producer"
)

// Trust is whose signatures the installation accepts on a block: Signers
// for check 1, and the publishers and catalogs its settings list
// (blocks.publishers, blocks.catalogs), read by [ParseTrust]. Empty
// Publishers trusts no publisher: every import waits for a person.
type Trust struct {
	Signers    []string    `json:"-" yaml:"-"`
	Publishers []Publisher `json:"publishers,omitempty" yaml:"publishers,omitempty"`
	Catalogs   []Catalog   `json:"catalogs,omitempty" yaml:"catalogs,omitempty"`
	// Sources is the installation's data source settings (the chart's
	// sources values), read with the trust list from the same file.
	Sources SourceSettings `json:"sources,omitzero" yaml:"sources,omitempty"`
	// HelmRepositories (blocks.helmRepositories) are the Helm https
	// repositories a person lists for a producer import, each with
	// allowPrivate to let the import dial it on a loopback, private or
	// link-local address. Any other repository is dialed on public addresses
	// only.
	HelmRepositories []HelmRepository `json:"helmRepositories,omitempty" yaml:"helmRepositories,omitempty"`
	// RequirePostQuantum (blocks.requirePostQuantum) accepts only ML-DSA
	// signatures by a publisher or a catalog: a classical key or a keyless
	// identity is refused with PostQuantumSignatureRequired.
	RequirePostQuantum bool `json:"requirePostQuantum,omitempty" yaml:"requirePostQuantum,omitempty"`
	// Budget (the chart's budget values) is the installation's monthly
	// ceiling, read by the planner. Unset is no ceiling.
	Budget Budget `json:"budget,omitzero" yaml:"budget,omitempty"`
}

// Provenance is who published a block and where it came from. Signer is
// set only when the block's signature verified.
//
// A catalog listing also sets Catalog, the catalog an entry is listed in;
// Trust, how the installation judges the entry's publisher (TrustTrusted,
// or the code that would hold its import); and Verdict, the publisher's own
// suite verdict, shown beside the local one and never used for it.
// Verdicts, read with the block, are the newest verdict of each signer the
// installation trusts.
type Provenance struct {
	Origin            Origin
	Signer, Publisher string
	Catalog           string
	Trust             string
	Verdict           string
	Verdicts          []Verdict `json:",omitempty"`
}

// Verdict is one signer's suite verdict on a block, from the newest
// block-test referrer it signed (At, RFC 3339): shown, never used.
type Verdict struct{ Signer, Verdict, At string }

// Facts are the installation facts a check reads, given explicitly so the
// same input gives the same answer on every surface.
type Facts struct {
	// Consumable is the offerings the caller may consume, by name; nil when
	// the caller does not judge acceptance (pacto check reads no installation).
	Consumable []string
	// Read is whether the facts were read whole. A rule that needs a fact
	// the read missed answers its Unknown code, never a pass.
	Read    bool
	Profile string
	// Trust is whose signatures are accepted; nil when no trust policy was
	// read, which leaves every signature unknown.
	Trust *Trust
	// TrustFromCluster is whether Trust is the installation's own
	// advertisement read from the cluster (a k8s: detection, the operator's
	// ConfigMap), never a file on the caller's machine (--trust-file or a
	// file --detected names): only the cluster's raises a key it lists to
	// the organization's release signer (sec-c SEC-C3-AGENT-01,
	// SEC-C3-AGENT-04). A caller's file still judges imports, catalogs and
	// sources.
	TrustFromCluster bool
	// Producers is the packages installed on each member, by member name;
	// nil when unread, which leaves whether a producer is installed unknown.
	Producers map[string][]InstalledProducer
	// Availability is the environments each offering is available in, by
	// offering name; nil when unread (the platform map, 511-S9), which
	// leaves an environment without a producer unknown.
	Availability map[string][]string
	// Placements is the members each environment is placed on, by
	// environment name; nil when the installation's placements were not
	// read, which leaves install suggestions to the members a producer
	// names (DM-33).
	Placements map[string][]string
	// Allowed are the lists of the installation the values target; nil when
	// none was read, which leaves every field closed against one unchecked.
	Allowed *validation.AllowedLists
	// Map is the installation's platform map, which says the offerings each
	// environment makes available; nil when none was read, which leaves
	// every environment unjudged.
	Map *PlatformMap
	// Flows are the calls between services the installation observed, and
	// FlowsRead whether any were read: with none read, the calls default
	// deny would deny are a partial list.
	Flows     []Flow
	FlowsRead bool
	// FQDNEgress says the cluster's CNI enforces FQDN egress policies, so
	// an external dependency with no cidrs is that policy's to allow.
	FQDNEgress bool
	// Claims are the offering instances the installation holds, with what
	// each costs; nil when unread, which the budget rule counts as an
	// unknown cost.
	Claims []Claim
}

// InstalledProducer is one package a member's inventory reports installed,
// Pacto's or not: its name, package, digest and health. A hosted producer
// carries Source instead, the producer artifact (repository@digest) whose
// CompositeResourceDefinitions and Compositions the cluster holds with the
// same content.
type InstalledProducer struct{ Name, Package, Digest, Health, Source string }

// Input is everything one check needs: the block, the values a consumer
// sets once and per environment, the facts and the consumer's other
// configurations, resolved, which a field naming one of them is judged
// against (nil when not read).
type Input struct {
	Block        Block
	Values       map[string]any
	Environments map[string]map[string]any
	Facts        Facts
	Refs         validation.ConfigRefs
}
