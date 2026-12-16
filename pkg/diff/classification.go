package diff

import "regexp"

var indexRe = regexp.MustCompile(`\[[^\]]*\]`)

// classificationKey maps a field path and change type to a classification.
type classificationKey struct {
	Path string
	Type ChangeType
}

// rules is the deterministic lookup table for change classification.
// Each entry maps (field path, change type) → classification.
var rules = map[classificationKey]Classification{
	// Schema version
	{"pactoVersion", Modified}: NonBreaking,
	{"pactoVersion", Added}:    NonBreaking,
	{"pactoVersion", Removed}:  NonBreaking,

	// Service identity (no image/chart in v2)
	{"service.name", Modified}:           Breaking,
	{"service.version", Modified}:        NonBreaking,
	{"service.owner.team", Modified}:     NonBreaking,
	{"service.owner.team", Added}:        NonBreaking,
	{"service.owner.team", Removed}:      NonBreaking,
	{"service.owner.dri", Modified}:      NonBreaking,
	{"service.owner.dri", Added}:         NonBreaking,
	{"service.owner.dri", Removed}:       NonBreaking,
	{"service.owner.contacts", Modified}: NonBreaking,
	{"service.owner.contacts", Added}:    NonBreaking,
	{"service.owner.contacts", Removed}:  NonBreaking,
	{"service.domain", Added}:            NonBreaking,
	{"service.domain", Modified}:         NonBreaking,
	{"service.domain", Removed}:          NonBreaking,
	{"service.offering", Added}:          NonBreaking,
	{"service.offering", Modified}:       NonBreaking,
	{"service.offering", Removed}:        NonBreaking,
	{"service.summary", Added}:           NonBreaking,
	{"service.summary", Modified}:        NonBreaking,
	{"service.summary", Removed}:         NonBreaking,

	// Service lifecycle (2.4): the same grades as an interface lifecycle.
	{"service.lifecycle", Added}:               NonBreaking,
	{"service.lifecycle", Removed}:             NonBreaking,
	{"service.lifecycle.deprecated", Modified}: NonBreaking,
	{"service.lifecycle.sunset", Added}:        NonBreaking,
	{"service.lifecycle.sunset", Removed}:      NonBreaking,
	{"service.lifecycle.sunset", Modified}:     PotentialBreaking,
	{"service.lifecycle.successor", Added}:     NonBreaking,
	{"service.lifecycle.successor", Modified}:  NonBreaking,
	{"service.lifecycle.successor", Removed}:   NonBreaking,

	// Golden path marker and declared origin (2.4): neither changes anything
	// a consumer calls.
	{"service.template", Added}:            NonBreaking,
	{"service.template", Removed}:          NonBreaking,
	{"service.template.plugins", Modified}: NonBreaking,
	{"service.origin", Added}:              NonBreaking,
	{"service.origin", Modified}:           NonBreaking,
	{"service.origin", Removed}:            NonBreaking,

	// Canonical interfaces (2.6). service.implements names the interface an
	// offering or adapter implements; the vendored core's own diff grades a
	// move to another digest. The interface block's outputs, conditions and
	// creates ceiling are what every consumer and adapter relies on; status
	// outputs are graded in diffStatus.
	{"service.implements", Added}:            NonBreaking,
	{"service.implements", Removed}:          PotentialBreaking,
	{"service.implements.ref", Modified}:     NonBreaking,
	{"service.implements.adapter", Added}:    Breaking,
	{"service.implements.adapter", Removed}:  Breaking,
	{"service.implements.adapter", Modified}: Breaking,
	{"interface", Added}:                     NonBreaking,
	{"interface", Removed}:                   Breaking,
	{"interface.apiVersion", Modified}:       Breaking,
	{"interface.kind", Modified}:             Breaking,
	{"interface.xrd", Modified}:              NonBreaking,
	{"interface.outputs.keys", Added}:        NonBreaking,
	{"interface.outputs.keys", Removed}:      Breaking,
	{"interface.serves", Added}:              NonBreaking,
	{"interface.serves", Removed}:            Breaking,
	{"interface.serves", Modified}:           PotentialBreaking,
	{"interface.conditions", Added}:          PotentialBreaking,
	{"interface.conditions", Removed}:        Breaking,
	{"interface.creates", Added}:             NonBreaking,
	{"interface.creates", Removed}:           Breaking,

	// Workload (top-level in v2)
	{"workload", Modified}: Breaking,
	{"workload", Added}:    NonBreaking,
	{"workload", Removed}:  NonBreaking,

	// State (top-level in v2)
	{"state.type", Modified}:                   Breaking,
	{"state.persistence.scope", Modified}:      Breaking,
	{"state.persistence.durability", Modified}: Breaking,
	{"state.dataCriticality", Modified}:        PotentialBreaking,
	{"state.dataCriticality", Added}:           NonBreaking,
	{"state.dataCriticality", Removed}:         NonBreaking,

	// Capabilities (v2: health/metrics/extension)
	{"capabilities", Added}:   NonBreaking,
	{"capabilities", Removed}: PotentialBreaking,

	// Readiness — operational maturity, never consumer-facing (claims not checks)
	{"readiness", Added}:                  NonBreaking,
	{"readiness", Removed}:                NonBreaking,
	{"readiness.minScore", Modified}:      NonBreaking,
	{"readiness.minScore", Added}:         NonBreaking,
	{"readiness.minScore", Removed}:       NonBreaking,
	{"readiness.expires", Modified}:       NonBreaking,
	{"readiness.expires", Added}:          NonBreaking,
	{"readiness.expires", Removed}:        NonBreaking,
	{"readiness.partialCredit", Modified}: NonBreaking,
	{"readiness.partialCredit", Added}:    NonBreaking,
	{"readiness.partialCredit", Removed}:  NonBreaking,
	{"readiness.claims", Added}:           NonBreaking,
	{"readiness.claims", Removed}:         NonBreaking,
	{"readiness.claims", Modified}:        NonBreaking,

	// Interfaces
	{"interfaces", Added}:               NonBreaking,
	{"interfaces", Removed}:             Breaking,
	{"interfaces.type", Modified}:       Breaking,
	{"interfaces.ref", Modified}:        PotentialBreaking,
	{"interfaces.visibility", Modified}: PotentialBreaking,
	// A compatibilityEpoch change is the provider saying the interface's
	// behavior changed incompatibly where no spec diff can see it. Lowering it
	// is no undo: consumers that adapted to the raised epoch break in turn.
	{"interfaces.compatibilityEpoch", Modified}: Breaking,
	// A port declared or dropped changes no listener (2.5). One that moves is
	// PotentialBreaking (the default): consumers may dial the old port.
	{"interfaces.port", Added}:   NonBreaking,
	{"interfaces.port", Removed}: NonBreaking,

	// Announced breaks (2.5) change no interface; what one does to a gate is
	// decided where the gate reads it.
	{"breaks", Added}:            NonBreaking,
	{"breaks", Removed}:          NonBreaking,
	{"breaks.reason", Modified}:  NonBreaking,
	{"breaks.expires", Added}:    NonBreaking,
	{"breaks.expires", Modified}: NonBreaking,
	{"breaks.expires", Removed}:  NonBreaking,

	// Interface lifecycle (2.2): notices, except a sunset moved earlier, which
	// diffLifecycleAt downgrades to NonBreaking when it moves later instead.
	{"interfaces.lifecycle", Added}:               NonBreaking,
	{"interfaces.lifecycle", Removed}:             NonBreaking,
	{"interfaces.lifecycle.deprecated", Modified}: NonBreaking,
	{"interfaces.lifecycle.sunset", Added}:        NonBreaking,
	{"interfaces.lifecycle.sunset", Removed}:      NonBreaking,
	{"interfaces.lifecycle.sunset", Modified}:     PotentialBreaking,
	{"interfaces.lifecycle.successor", Added}:     NonBreaking,
	{"interfaces.lifecycle.successor", Modified}:  NonBreaking,
	{"interfaces.lifecycle.successor", Removed}:   NonBreaking,

	// Interface guarantees. A consumer may rely on any guarantee, so one that
	// is removed or weakened breaks it; diffGuarantees decides the direction
	// with contract.Unmet, the same check a consumer's requirement gets.
	{"interfaces.guarantees", Added}:                 NonBreaking,
	{"interfaces.guarantees", Removed}:               Breaking,
	{"interfaces.guarantees.weakened", Modified}:     Breaking,
	{"interfaces.guarantees.strengthened", Modified}: NonBreaking,

	// Configurations (name-indexed). A source that gains a schema where it had
	// none is deliberately absent: it newly constrains a consumer who was
	// unconstrained, which is the PotentialBreaking default, and a row restating
	// the default is one nothing detects the deletion of. Dropping a schema is
	// the row that has to be here, because Breaking is not the default.
	{"configurations", Added}:           NonBreaking,
	{"configurations", Removed}:         Breaking,
	{"configurations.schema", Modified}: PotentialBreaking,
	{"configurations.schema", Removed}:  Breaking,
	{"configurations.ref", Modified}:    PotentialBreaking,
	{"configurations.ref", Added}:       NonBreaking,
	{"configurations.ref", Removed}:     Breaking,
	// A selector (2.4) names which provider configuration a ref takes values
	// for. Changing it points the values at another schema; removing it may
	// leave the ref ambiguous when the provider declares more than one.
	{"configurations.configuration", Added}:    NonBreaking,
	{"configurations.configuration", Modified}: PotentialBreaking,
	{"configurations.configuration", Removed}:  PotentialBreaking,
	// The provider side of the same ambiguity: a contract with one
	// configuration that gains another leaves a reference without a selector
	// ambiguous, a hard error for a 2.4 consumer.
	{"configurations.default", Removed}: Breaking,

	// Environments (name-indexed): a new one only adds values to check; the
	// environment a removed one names may still run the service. Value changes
	// are NonBreaking (diffEnvironments).
	{"environments", Added}:   NonBreaking,
	{"environments", Removed}: PotentialBreaking,
	// An environment's declared fields (pactoVersion 2.4 lifetime, expires and
	// owner, and the file its values live in) are this service's own metadata:
	// no consumer reads them, so every change is NonBreaking.
	{"environments.file", Modified}:     NonBreaking,
	{"environments.lifetime", Added}:    NonBreaking,
	{"environments.lifetime", Modified}: NonBreaking,
	{"environments.lifetime", Removed}:  NonBreaking,
	{"environments.expires", Added}:     NonBreaking,
	{"environments.expires", Modified}:  NonBreaking,
	{"environments.expires", Removed}:   NonBreaking,
	{"environments.owner", Added}:       NonBreaking,
	{"environments.owner", Modified}:    NonBreaking,
	{"environments.owner", Removed}:     NonBreaking,
	// The offering an environment is built from (pactoVersion 2.6): adding
	// one only plans an environment; removing it or pointing it elsewhere
	// may retire or replace a cluster something runs in. The values are
	// judged by the plan's gates.
	{"environments.offering", Added}:                  NonBreaking,
	{"environments.offering", Removed}:                PotentialBreaking,
	{"environments.offering.ref", Modified}:           PotentialBreaking,
	{"environments.offering.compatibility", Modified}: NonBreaking,
	{"environments.offering.values", Modified}:        NonBreaking,

	// Policies (name-indexed). policies.schema Added and Removed are absent for
	// the reason above: both are the PotentialBreaking default.
	{"policies", Added}:           NonBreaking,
	{"policies", Removed}:         PotentialBreaking,
	{"policies.schema", Modified}: PotentialBreaking,
	{"policies.ref", Modified}:    PotentialBreaking,
	{"policies.ref", Added}:       NonBreaking,
	{"policies.ref", Removed}:     PotentialBreaking,

	// Dependencies (name-indexed)
	{"dependencies", Added}:                  NonBreaking,
	{"dependencies", Removed}:                Breaking,
	{"dependencies.ref", Modified}:           PotentialBreaking,
	{"dependencies.compatibility", Modified}: PotentialBreaking,
	// From compatibility: unknown to a range only narrows what nobody knew;
	// from a range to unknown drops what the service said works.
	{"dependencies.compatibility.declared", Modified}: NonBreaking,
	{"dependencies.compatibility.unknown", Modified}:  PotentialBreaking,
	{"dependencies.required", Modified}:               PotentialBreaking,
	// external only changes what Pacto expects to see running, not what the
	// service needs. A new free-text version of an external dependency is
	// something nobody can check: PotentialBreaking (the default).
	{"dependencies.external", Modified}: NonBreaking,
	// identity only moves which external node the consumer joins, never what
	// the consumer offers.
	{"dependencies.identity", Added}:    NonBreaking,
	{"dependencies.identity", Removed}:  NonBreaking,
	{"dependencies.identity", Modified}: NonBreaking,
	// service.external only moves which external node the contract joins:
	// consumers reference the contract by its ref.
	{"service.external", Added}:    NonBreaking,
	{"service.external", Removed}:  NonBreaking,
	{"service.external", Modified}: NonBreaking,
	// Dropping every requirement can refuse no provider. Adding or changing
	// one is the PotentialBreaking default.
	{"dependencies.requires", Removed}: NonBreaking,

	// OpenAPI paths
	{"openapi.paths", Added}:   NonBreaking,
	{"openapi.paths", Removed}: Breaking,

	// OpenAPI methods
	{"openapi.methods", Added}:   NonBreaking,
	{"openapi.methods", Removed}: Breaking,

	// OpenAPI parameters
	{"openapi.parameters", Added}:    PotentialBreaking,
	{"openapi.parameters", Removed}:  Breaking,
	{"openapi.parameters", Modified}: PotentialBreaking,

	// OpenAPI responses. There is no Modified rule: a status code present on both
	// sides is deep-diffed by diffJSON, which classifies each inner difference
	// with classifySchemaChange, so a Modified rule here would never be
	// consulted. openapi.request-body has no rows at all — a body appearing or
	// disappearing is the PotentialBreaking default, and its inner changes go the
	// same deep-diff route.
	{"openapi.responses", Added}:   NonBreaking,
	{"openapi.responses", Removed}: Breaking,

	// AsyncAPI channels and operations — the consumer-facing event surface.
	// A removed channel or operation strips a subscriber's feed outright.
	// There is deliberately no Modified rule: a channel or operation present on
	// both sides is deep-diffed by diffJSON, which classifies each inner
	// difference with classifySchemaChange, so a Modified rule here would never
	// be consulted.
	{"asyncapi.channels", Added}:     NonBreaking,
	{"asyncapi.channels", Removed}:   Breaking,
	{"asyncapi.operations", Added}:   NonBreaking,
	{"asyncapi.operations", Removed}: Breaking,
	// An AsyncAPI 2.x operation lives inside its channel, so the deep diff
	// reaches it. Adding one is as harmless as adding a channel. Removing one,
	// which is also how a publish/subscribe flip reads, changes who sends.
	{"asyncapi.channels.publish", Added}:     NonBreaking,
	{"asyncapi.channels.subscribe", Added}:   NonBreaking,
	{"asyncapi.channels.publish", Removed}:   Breaking,
	{"asyncapi.channels.subscribe", Removed}: Breaking,
	// A 3.x operation whose action flips changes who sends, and one linked to
	// another channel changes where the consumer listens.
	{"asyncapi.operations.action", Modified}:       Breaking,
	{"asyncapi.operations.channel.$ref", Modified}: Breaking,

	// gRPC service surface. proto3 has no `required`, so an added rpc, message
	// or field is always wire-compatible. Everything else here is Breaking:
	// removing a service, rpc, message or field breaks every caller, and a
	// changed rpc signature or a retyped/renumbered field breaks the wire format
	// for clients built against the old descriptor — that is why field Modified
	// is Breaking rather than PotentialBreaking.
	{"grpc.services", Added}:           NonBreaking,
	{"grpc.services", Removed}:         Breaking,
	{"grpc.rpcs", Added}:               NonBreaking,
	{"grpc.rpcs", Removed}:             Breaking,
	{"grpc.rpcs", Modified}:            Breaking,
	{"grpc.messages", Added}:           NonBreaking,
	{"grpc.messages", Removed}:         Breaking,
	{"grpc.messages.fields", Added}:    NonBreaking,
	{"grpc.messages.fields", Removed}:  Breaking,
	{"grpc.messages.fields", Modified}: Breaking,
	// A proto enum may sit in a request, a response or a stream, and the text
	// scan cannot tell which. A value appearing breaks a reader that switches
	// exhaustively over the enum only when the enum reaches it, so it is
	// POTENTIAL_BREAKING: Pacto does not claim a contradiction it cannot see.
	{"grpc.enums", Added}:           NonBreaking,
	{"grpc.enums", Removed}:         Breaking,
	{"grpc.enums.values", Added}:    PotentialBreaking,
	{"grpc.enums.values", Removed}:  Breaking,
	{"grpc.enums.values", Modified}: Breaking,

	// MCP tools a service exposes. A tool on both sides is deep-diffed by
	// diffJSON (input as a request, output as a response), so there is no
	// Modified rule.
	{"mcp.tools", Added}:   NonBreaking,
	{"mcp.tools", Removed}: Breaking,

	// Checks: a suite added only adds a check; one removed or changed can
	// loosen the check the release ships behind, so it is PotentialBreaking
	// (the default).
	{"checks", Added}: NonBreaking,
}

// classify returns the classification for a given path and change type.
// Bracketed keys like "configs[0].schema" or "service.owner.contacts[slack:#c]"
// are normalised to "configs.schema" / "service.owner.contacts" before lookup.
// Unknown paths default to PotentialBreaking.
func classify(path string, ct ChangeType) Classification {
	if c, ok := rules[classificationKey{path, ct}]; ok {
		return c
	}
	// Strip array indices so "configs[0].schema" matches "configs.schema".
	norm := indexRe.ReplaceAllString(path, "")
	if c, ok := rules[classificationKey{norm, ct}]; ok {
		return c
	}
	return PotentialBreaking
}
