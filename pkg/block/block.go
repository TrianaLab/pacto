// Package block is the kernel every building block goes through: one
// description of a block (its kind, closed parameters, outputs,
// requirements, suite and provenance), the facts of the installation it is
// checked against and the one validator, Check. It is Kubernetes-free and
// never imports pkg/delivery, internal/* or an adapter: the delivery gate,
// the CLI and the create path call it, never the reverse.
package block

import (
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/schemax"
	"github.com/trianalab/pacto/v4/pkg/validation"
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
)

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
type Ref struct{ Repo, Version, Digest string }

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
}

// Output is one thing a block produces: an interface, a capability or a
// connection key, by name.
type Output struct{ Kind, Name string }

// Requirement is one thing a block needs from elsewhere: a dependency, an
// external system or a provider configuration. Ref is the OCI reference of
// a required block; Readiness is the claim that checks an external
// requirement once it is set up, and Provider the SetupProviders entry its
// setup steps are for (generic when empty).
type Requirement struct{ Kind, Name, Ref, Readiness, Provider string }

// RequirementExternal is the kind of a requirement on an external system.
const RequirementExternal = "external"

// Trust is whose signatures the installation accepts on a block.
type Trust struct{ Signers []string }

// Provenance is who published a block and where it came from. Signer is
// set only when the block's signature verified.
type Provenance struct {
	Origin            Origin
	Signer, Publisher string
}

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
	// Allowed are the lists of the installation the values target; nil when
	// none was read, which leaves every field closed against one unchecked.
	Allowed *validation.AllowedLists
}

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
