<!--
  GENERATED FILE -- DO NOT EDIT.
  Produced by release/scripts/gen_integration_docs.py from pkg/validation/schema/field-coverage.yaml.
  Regenerate with `make docs-generate`; drift is a CI failure (`make docs-check`).
-->

# Field coverage

For every field you can write in a contract, this page says what checks it: `pacto validate` alone, a runtime check against the running service or nothing. Use it to answer "if I declare this, will Pacto notice when reality disagrees?" Each field also names the tests that prove its rule.

[Runtime conformance](../../runtime-conformance.md) runs three ways, and they do not see the same things: the Kubernetes operator also reads the cluster API, while `pacto agent` and `pacto run` see only the host. Every runtime-checked field says, per way, whether its evidence is `verified`, `partial` or `unverified` and why.

The page is generated from `pkg/validation/schema/field-coverage.yaml`. `pkg/validation/fieldcoverage_test.go` fails when a schema path or enum value is missing from that file, when an entry names no schema path and when a referenced test does not exist. Paths use `[]` for array items.

## Runtime classes

| Class | Meaning | Fields |
| --- | --- | --- |
| `verified` | A runtime fact can both satisfy and contradict the declaration. | 4 |
| `partial` | A runtime fact exists, but some values or environments stay unverified. | 16 |
| `static-only` | Checked by `pacto validate` only; nothing at runtime reads it. | 191 |
| `not-applicable` | Identity, container or open object with nothing to verify. | 15 |

A runtime check never turns "could not look" into a violation. A check with no usable fact is listed in `status.evaluationCoverage.unverified` and leaves the contract status unchanged.

## Summary

| Field | Runtime | Kubernetes | `pacto agent` | `pacto run` | Outcomes |
| --- | --- | --- | --- | --- | --- |
| `pactoVersion` | `not-applicable` | - | - | - | PARSE_ERROR when unsupported |
| `service` | `not-applicable` | - | - | - | PARSE_ERROR or SCHEMA_VIOLATION when malformed |
| `service.name` | `static-only` | - | - | - | SCHEMA_VIOLATION; PUBLISH_NEEDS_SERVICE_NAME when publishing without it |
| `service.version` | `static-only` | - | - | - | INVALID_SEMVER; PUBLISH_NEEDS_SERVICE_VERSION when publishing without it |
| `service.domain` | `static-only` | - | - | - | NEEDS_PACTO_2_4 in an older contract; SCHEMA_VIOLATION for a value that is not a slug |
| `service.offering` | `static-only` | - | - | - | NEEDS_PACTO_2_4 in an older contract; SCHEMA_VIOLATION for a value that is not a slug |
| `service.summary` | `static-only` | - | - | - | NEEDS_PACTO_2_4 in an older contract; SCHEMA_VIOLATION for an empty, long or multi-line value |
| `service.lifecycle` | `static-only` | - | - | - | SCHEMA_VIOLATION; NEEDS_PACTO_2_4 under 2.0 to 2.3; INVALID_SERVICE_LIFECYCLE; SERVICE_SUCCESSOR_INVALID; DEPENDENCY_SERVICE_DEPRECATED or DEPENDENCY_SERVICE_SUNSET (warnings) for a consumer |
| `service.lifecycle.deprecated` | `static-only` | - | - | - | SCHEMA_VIOLATION, INVALID_SERVICE_LIFECYCLE |
| `service.lifecycle.sunset` | `static-only` | - | - | - | INVALID_SERVICE_LIFECYCLE; DEPENDENCY_SERVICE_SUNSET (warning) for a consumer from that date on |
| `service.lifecycle.successor` | `static-only` | - | - | - | SERVICE_SUCCESSOR_INVALID |
| `service.template` | `static-only` | - | - | - | SCHEMA_VIOLATION; NEEDS_PACTO_2_4 under 2.0 to 2.3 |
| `service.template.plugins` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `service.template.plugins[]` | `static-only` | - | - | - | SCHEMA_VIOLATION when not an object |
| `service.template.plugins[].name` | `static-only` | - | - | - | SCHEMA_VIOLATION; DUPLICATE_TEMPLATE_PLUGIN |
| `service.template.plugins[].description` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `service.template.plugins[].options` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `service.template.ladder` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `service.template.skeletons` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `service.template.skeletons[]` | `static-only` | - | - | - | SCHEMA_VIOLATION when not an object |
| `service.template.skeletons[].id` | `static-only` | - | - | - | SCHEMA_VIOLATION; DUPLICATE_TEMPLATE_SKELETON |
| `service.template.skeletons[].name` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `service.template.skeletons[].ref` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `service.origin` | `static-only` | - | - | - | SCHEMA_VIOLATION; NEEDS_PACTO_2_4 under 2.0 to 2.3 |
| `service.origin.ref` | `static-only` | - | - | - | SCHEMA_VIOLATION; INVALID_ORIGIN_REF |
| `service.origin.digest` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `service.origin.skeleton` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `service.external` | `not-applicable` | - | - | - | SCHEMA_VIOLATION, INVALID_EXTERNAL_IDENTITY, NEEDS_PACTO_2_5 before 2.5 |
| `service.implements` | `static-only` | - | - | - | SCHEMA_VIOLATION, NEEDS_PACTO_2_6 before 2.6 |
| `service.implements.ref` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `service.implements.adapter` | `static-only` | - | - | - | SCHEMA_VIOLATION, ExtensionRequired, OfferingSchemaOpen |
| `service.parts` | `static-only` | - | - | - | SCHEMA_VIOLATION, DUPLICATE_PART_NAME, NEEDS_PACTO_2_6 before 2.6 |
| `service.parts[]` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `service.parts[].name` | `static-only` | - | - | - | SCHEMA_VIOLATION, DUPLICATE_PART_NAME |
| `service.parts[].ref` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `service.parts[].values` | `static-only` | - | - | - | PARSE_ERROR for values that are no mapping |
| `service.parts[].open` | `static-only` | - | - | - | SCHEMA_VIOLATION, ParameterHidden at plan time |
| `service.parts[].open[]` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `service.owner` | `static-only` | - | - | - | SCHEMA_VIOLATION when empty |
| `service.owner.team` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `service.owner.dri` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `service.owner.contacts` | `static-only` | - | - | - | PARSE_ERROR when not a list |
| `service.owner.contacts[]` | `static-only` | - | - | - | PARSE_ERROR when not an object |
| `service.owner.contacts[].type` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `service.owner.contacts[].value` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `service.owner.contacts[].purpose` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interface` | `static-only` | - | - | - | SCHEMA_VIOLATION, InterfaceInvalid, NEEDS_PACTO_2_6 before 2.6 |
| `interface.apiVersion` | `static-only` | - | - | - | SCHEMA_VIOLATION, InterfaceInvalid |
| `interface.kind` | `static-only` | - | - | - | SCHEMA_VIOLATION, InterfaceInvalid |
| `interface.xrd` | `static-only` | - | - | - | SCHEMA_VIOLATION, InterfaceInvalid |
| `interface.category` | `static-only` | - | - | - | SCHEMA_VIOLATION, InterfaceTaxonomyUnknown |
| `interface.family` | `static-only` | - | - | - | SCHEMA_VIOLATION, InterfaceTaxonomyUnknown |
| `interface.outputs` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interface.outputs.keys` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interface.outputs.keys[]` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interface.outputs.status` | `static-only` | - | - | - | InterfaceInvalid |
| `interface.outputs.status[]` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interface.outputs.status[].path` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interface.outputs.status[].required` | `static-only` | - | - | - | PARSE_ERROR |
| `interface.outputs.status[].echoes` | `static-only` | - | - | - | SCHEMA_VIOLATION, InterfaceInvalid |
| `interface.conditions` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interface.conditions[]` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interface.network` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interface.network.port` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interface.network.protocol` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interface.serves` | `static-only` | - | - | - | SCHEMA_VIOLATION, InterfaceInvalid |
| `interface.serves[]` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interface.serves[].name` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interface.serves[].protocol` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interface.serves[].port` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interface.serves[].route` | `static-only` | - | - | - | InterfaceInvalid |
| `interface.serves[].allow` | `static-only` | - | - | - | InterfaceInvalid |
| `interface.attaches` | `static-only` | - | - | - | SCHEMA_VIOLATION, InterfaceInvalid, AttachmentNotAccepted |
| `interface.attaches.to` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interface.attaches.to[]` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interface.attaches.hint` | `static-only` | - | - | - | SCHEMA_VIOLATION, InterfaceInvalid |
| `interface.creates` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interface.creates[]` | `static-only` | - | - | - | SCHEMA_VIOLATION, ProducerResourceNotAllowed |
| `interface.creates[].group` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interface.creates[].kind` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `interfaces` | `not-applicable` | - | - | - | PARSE_ERROR when not a list |
| `interfaces[]` | `verified` | `verified` | `verified` | `verified` | Compliant when present; INTERFACE_ABSENT (error) when absent; OBSERVATION_UNSUPPORTED when unbound; EVIDENCE_STALE or COLLECTION_FAILED when the node agent is stale or failed; DUPLICATE_INTERFACE_NAME statically |
| `interfaces[].name` | `not-applicable` | - | - | - | SCHEMA_VIOLATION, DUPLICATE_INTERFACE_NAME |
| `interfaces[].type` | `partial` | `partial` | `partial` | `partial` | Compliant; INTERFACE_PROTOCOL_MISMATCH (error); listed in evaluationCoverage.unverified otherwise; SCHEMA_VIOLATION statically |
| `interfaces[].ref` | `static-only` | - | - | - | FILE_NOT_FOUND, INVALID_INTERFACE_SPEC, INVALID_MCP_TOOLS |
| `interfaces[].guarantees` | `static-only` | - | - | - | PARSE_ERROR for an unknown guarantee; NEEDS_PACTO_2_2 under 2.0 and 2.1 |
| `interfaces[].guarantees.profile` | `static-only` | - | - | - | SCHEMA_VIOLATION when unknown |
| `interfaces[].guarantees.delivery` | `static-only` | - | - | - | SCHEMA_VIOLATION when unknown |
| `interfaces[].guarantees.ordering` | `static-only` | - | - | - | SCHEMA_VIOLATION when unknown |
| `interfaces[].guarantees.dedupeWindow` | `static-only` | - | - | - | SCHEMA_VIOLATION when not a duration |
| `interfaces[].guarantees.retention` | `static-only` | - | - | - | SCHEMA_VIOLATION when not a duration |
| `interfaces[].guarantees.idempotent` | `static-only` | - | - | - | SCHEMA_VIOLATION when not a boolean |
| `interfaces[].guarantees.timeout` | `static-only` | - | - | - | SCHEMA_VIOLATION when not a duration |
| `interfaces[].compatibilityEpoch` | `static-only` | - | - | - | SCHEMA_VIOLATION, NEEDS_PACTO_2_2 |
| `interfaces[].port` | `static-only` | - | - | - | SCHEMA_VIOLATION, NEEDS_PACTO_2_5 |
| `interfaces[].visibility` | `partial` | `partial` | `unverified` | `unverified` | Compliant; INTERFACE_VISIBILITY_MISMATCH (error); listed in evaluationCoverage.unverified otherwise; SCHEMA_VIOLATION statically |
| `interfaces[].lifecycle` | `static-only` | - | - | - | SCHEMA_VIOLATION; NEEDS_PACTO_2_2 under 2.0 and 2.1; DEPENDENCY_INTERFACE_DEPRECATED or DEPENDENCY_INTERFACE_SUNSET (warnings) for a consumer |
| `interfaces[].lifecycle.deprecated` | `static-only` | - | - | - | SCHEMA_VIOLATION, INVALID_INTERFACE_LIFECYCLE |
| `interfaces[].lifecycle.sunset` | `static-only` | - | - | - | INVALID_INTERFACE_LIFECYCLE; DEPENDENCY_INTERFACE_SUNSET (warning) for a consumer from that date on |
| `interfaces[].lifecycle.successor` | `static-only` | - | - | - | INTERFACE_SUCCESSOR_UNKNOWN |
| `configurations` | `not-applicable` | - | - | - | PARSE_ERROR when not a list |
| `configurations[]` | `partial` | `partial` | `unverified` | `unverified` | Compliant; CONFIGURATION_ABSENT or CONFIGURATION_MISMATCH (error, warning when optional); OBSERVATION_UNSUPPORTED when a required one is unbound; OBSERVATION_UNSUPPORTED with the missing grant when the operator may not read the bound Secret; DUPLICATE_CONFIGURATION_NAME statically |
| `configurations[].name` | `not-applicable` | - | - | - | SCHEMA_VIOLATION, DUPLICATE_CONFIGURATION_NAME |
| `configurations[].schema` | `verified` | `verified` | `unverified` | `unverified` | Compliant or CONFIGURATION_MISMATCH; FILE_NOT_FOUND, INVALID_CONFIG_JSON, INVALID_CONFIG_SCHEMA statically |
| `configurations[].ref` | `partial` | `partial` | `unverified` | `unverified` | INVALID_CONFIG_REF; CONFIG_REF_UNRESOLVED (validate) or CONFIG_REF_UNVERIFIED (fleet, delivery, operator); CONFIG_REF_AMBIGUOUS; CONFIG_REF_UNKNOWN_CONFIGURATION; CONFIG_REF_CYCLE; CONFIG_REF_VERSION_OUTSIDE_RANGE; at runtime Compliant or CONFIGURATION_MISMATCH for a bound ConfigMap, Insufficient when the ref could not be resolved |
| `configurations[].configuration` | `static-only` | - | - | - | NEEDS_PACTO_2_4; CONFIG_REF_UNKNOWN_CONFIGURATION; CONFIG_REF_AMBIGUOUS |
| `configurations[].values` | `static-only` | - | - | - | CONFIG_VALUES_VALIDATION_FAILED; values beside a ref under 2.0 to 2.3 are NEEDS_PACTO_2_4; ENVIRONMENT_VALUES_MISSING for a required ref configuration only in 2.4; ParameterOutOfRange, ParameterNotDeclared or ClassNotOffered for values outside a tiered offering's parameters (its schema declares x-pacto-tier) |
| `configurations[].env` | `static-only` | - | - | - | NEEDS_PACTO_2_6 in an older contract; SCHEMA_VIOLATION for an invalid name or beside a schema; ConnectionEnvInvalid for a key the offering does not give or a name another key is read as |
| `configurations[].partOf` | `static-only` | - | - | - | SCHEMA_VIOLATION, NEEDS_PACTO_2_6 before 2.6 |
| `configurations[].required` | `partial` | `partial` | `unverified` | `unverified` | EVIDENCE_MISSING and friends only when required; CONFIGURATION_* as warning when optional; SCHEMA_VIOLATION when omitted |
| `environments` | `static-only` | - | - | - | NEEDS_PACTO_2_3 in a 2.0, 2.1 or 2.2 contract; the environments stage skips with no environments declared |
| `environments[]` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `environments[].name` | `not-applicable` | - | - | - | SCHEMA_VIOLATION, DUPLICATE_ENVIRONMENT_NAME |
| `environments[].file` | `static-only` | - | - | - | FILE_NOT_FOUND, ENVIRONMENT_UNKNOWN_CONFIGURATION, ENVIRONMENT_VALUES_INVALID, ENVIRONMENT_VALUES_MISSING; ENVIRONMENT_VALUES_UNVERIFIED (warning) for a configuration whose schema is behind a ref; SCHEMA_VIOLATION when absent before 2.6; for a tiered offering (its schema declares x-pacto-tier) TierNotTunable for a field it does not mark tunable and ParameterOutOfRange, ParameterNotDeclared or ClassNotOffered for values outside its parameters, and ENVIRONMENT_VALUES_UNVERIFIED (warning) when the offering is inferred |
| `environments[].lifetime` | `static-only` | - | - | - | SCHEMA_VIOLATION; NEEDS_PACTO_2_4 in an older contract |
| `environments[].expires` | `static-only` | - | - | - | INVALID_ENVIRONMENT_EXPIRES, ENVIRONMENT_EXPIRES_NOT_TEMPORARY; NEEDS_PACTO_2_4 in an older contract |
| `environments[].owner` | `static-only` | - | - | - | SCHEMA_VIOLATION when empty; NEEDS_PACTO_2_4 in an older contract |
| `environments[].owner.team` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `environments[].owner.dri` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `environments[].owner.contacts` | `static-only` | - | - | - | PARSE_ERROR when not a list |
| `environments[].owner.contacts[]` | `static-only` | - | - | - | PARSE_ERROR when not an object |
| `environments[].owner.contacts[].type` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `environments[].owner.contacts[].value` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `environments[].owner.contacts[].purpose` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `environments[].offering` | `static-only` | - | - | - | NEEDS_PACTO_2_6 in an older contract; ENVIRONMENT_OFFERING_NOT_CLUSTER when the offering produces no cluster; PARSE_ERROR for an unknown key or a non-object |
| `environments[].offering.ref` | `static-only` | - | - | - | CONFIG_REF_UNRESOLVED for a strict caller, CONFIG_REF_UNVERIFIED otherwise |
| `environments[].offering.compatibility` | `static-only` | - | - | - | CONFIG_REF_VERSION_OUTSIDE_RANGE; SCHEMA_VIOLATION when absent |
| `environments[].offering.values` | `static-only` | - | - | - | ParameterOutOfRange, ParameterNotDeclared, ParameterRequired and the other parameter codes |
| `policies` | `static-only` | - | - | - | PARSE_ERROR when not a list |
| `policies[]` | `static-only` | - | - | - | DUPLICATE_POLICY_NAME |
| `policies[].name` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `policies[].schema` | `static-only` | - | - | - | POLICY_VIOLATION, FILE_NOT_FOUND, INVALID_POLICY_JSON, INVALID_POLICY_SCHEMA |
| `policies[].ref` | `static-only` | - | - | - | INVALID_POLICY_REF, POLICY_REF_UNRESOLVED, POLICY_REF_CYCLE, POLICY_REF_NOT_ENFORCED (warning) |
| `policies[].target` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `dependencies` | `not-applicable` | - | - | - | PARSE_ERROR when not a list |
| `dependencies[]` | `verified` | `verified` | `verified` | `partial` | Compliant; DEPENDENCY_UNREACHABLE (error, warning when optional); OBSERVATION_UNSUPPORTED when the provider is not a Pacto target; DEPENDENCY_UNDECLARED (warning) for reachable peers no entry names |
| `dependencies[].name` | `not-applicable` | - | - | - | SCHEMA_VIOLATION before 2.5, DEPENDENCY_NAME_REQUIRED with neither name nor ref, DUPLICATE_DEPENDENCY_NAME |
| `dependencies[].ref` | `partial` | `partial` | `unverified` | `unverified` | OBSERVATION_UNSUPPORTED when no sibling matches; INVALID_OCI_REF and TAG_NOT_DIGEST (warning) statically; from 2.5 a dependency by name may leave it out (VERSION_WITHOUT_REF beside a version); NEEDS_PACTO_2_5 for one under 2.1 to 2.4; DEPENDENCY_REF_REQUIRED when missing on a dependency that is neither external nor by name |
| `dependencies[].required` | `partial` | `partial` | `partial` | `partial` | DEPENDENCY_UNREACHABLE or DEPENDENCY_VERSION_MISMATCH as warning when optional; SCHEMA_VIOLATION when omitted before 2.5, where absent means true |
| `dependencies[].compatibility` | `partial` | `partial` | `unverified` | `unverified` | Compliant; DEPENDENCY_VERSION_MISMATCH (error, warning when optional); listed in evaluationCoverage.unverified otherwise; INVALID_COMPATIBILITY statically; NEEDS_PACTO_2_5 for unknown under 2.0 to 2.4; optional on a dependency by name, where an absent range reads unknown |
| `dependencies[].external` | `static-only` | - | - | - | DEPENDENCY_REF_REQUIRED; NEEDS_PACTO_2_1 under 2.0 |
| `dependencies[].requires` | `static-only` | - | - | - | GUARANTEE_UNMET, an error on a required dependency and a warning on an optional one; GUARANTEE_UNVERIFIED, a warning, when the provider bundle cannot be read; NEEDS_PACTO_2_2 under 2.0 and 2.1 |
| `dependencies[].requires[]` | `static-only` | - | - | - | PARSE_ERROR when not an object; GUARANTEE_UNMET, an error on a required dependency and a warning on an optional one; GUARANTEE_UNVERIFIED, a warning, when the provider bundle cannot be read |
| `dependencies[].requires[].interface` | `static-only` | - | - | - | GUARANTEE_UNMET when the provider declares none |
| `dependencies[].requires[].profile` | `static-only` | - | - | - | SCHEMA_VIOLATION when unknown; GUARANTEE_UNMET when the provider offers less |
| `dependencies[].requires[].delivery` | `static-only` | - | - | - | SCHEMA_VIOLATION when unknown; GUARANTEE_UNMET when the provider offers less |
| `dependencies[].requires[].ordering` | `static-only` | - | - | - | SCHEMA_VIOLATION when unknown; GUARANTEE_UNMET when the provider offers less |
| `dependencies[].requires[].dedupeWindow` | `static-only` | - | - | - | SCHEMA_VIOLATION when not a duration; GUARANTEE_UNMET when the provider offers less |
| `dependencies[].requires[].retention` | `static-only` | - | - | - | SCHEMA_VIOLATION when not a duration; GUARANTEE_UNMET when the provider offers less |
| `dependencies[].requires[].idempotent` | `static-only` | - | - | - | SCHEMA_VIOLATION when not a boolean; GUARANTEE_UNMET when the provider offers less |
| `dependencies[].requires[].timeout` | `static-only` | - | - | - | SCHEMA_VIOLATION when not a duration; GUARANTEE_UNMET when the provider offers less |
| `dependencies[].version` | `static-only` | - | - | - | EXTERNAL_VERSION_REQUIRED, VERSION_WITH_REF, COMPATIBILITY_WITHOUT_REF |
| `dependencies[].identity` | `static-only` | - | - | - | IDENTITY_WITHOUT_EXTERNAL, INVALID_EXTERNAL_IDENTITY, INVALID_WORKLOAD_IDENTITY, NEEDS_PACTO_2_5 before 2.5, NEEDS_PACTO_2_6 for a SPIFFE ID before 2.6 |
| `dependencies[].cidrs` | `static-only` | - | - | - | SCHEMA_VIOLATION, NoEgressTarget at plan time |
| `dependencies[].cidrs[]` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `breaks` | `static-only` | - | - | - | SCHEMA_VIOLATION, NEEDS_PACTO_2_5 |
| `breaks[]` | `static-only` | - | - | - | SCHEMA_VIOLATION, PARSE_ERROR |
| `breaks[].consumers` | `static-only` | - | - | - | SCHEMA_VIOLATION, DUPLICATE_BREAK_CONSUMER, BREAK_NAMES_SELF |
| `breaks[].consumers[]` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `breaks[].reason` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `breaks[].expires` | `static-only` | - | - | - | INVALID_BREAK_EXPIRES |
| `state` | `not-applicable` | - | - | - | PARSE_ERROR when not an object |
| `state.type` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `state.persistence` | `not-applicable` | - | - | - | SCHEMA_VIOLATION when missing |
| `state.persistence.scope` | `partial` | `partial` | `unverified` | `unverified` | Compliant; PERSISTENCE_MISMATCH (error) at state.persistence.scope; listed in evaluationCoverage.unverified otherwise; SCHEMA_VIOLATION statically |
| `state.persistence.durability` | `partial` | `partial` | `unverified` | `unverified` | Compliant; PERSISTENCE_MISMATCH (error) at state.persistence.durability; Unknown codes when unobservable; SCHEMA_VIOLATION statically |
| `state.dataCriticality` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `workload` | `verified` | `verified` | `unverified` | `unverified` | Compliant; WORKLOAD_MISMATCH (error); Unknown codes when no workload target; SCHEMA_VIOLATION statically |
| `capabilities` | `not-applicable` | - | - | - | PARSE_ERROR when not a list |
| `capabilities[]` | `partial` | `partial` | `partial` | `partial` | Compliant; CAPABILITY_ABSENT (error); HEALTH_FAILING (unknown) when the health check answers and reports it is not healthy; OBSERVATION_UNSUPPORTED when unbound; extensions listed under coverage.unverified until a granted producer reports them; DUPLICATE_CAPABILITY statically |
| `capabilities[].type` | `partial` | `partial` | `partial` | `partial` | Compliant, CAPABILITY_ABSENT or Unknown codes; SCHEMA_VIOLATION statically |
| `capabilities[].ref` | `static-only` | - | - | - | CAPABILITY_REF_INVALID, SCHEMA_VIOLATION |
| `capabilities[].binding` | `partial` | `partial` | `partial` | `partial` | OBSERVATION_UNSUPPORTED when missing; SCHEMA_VIOLATION on an extension |
| `capabilities[].binding.type` | `partial` | `partial` | `partial` | `partial` | SCHEMA_VIOLATION for anything else |
| `capabilities[].binding.interface` | `partial` | `partial` | `partial` | `partial` | CAPABILITY_INTERFACE_UNKNOWN statically; OBSERVATION_UNSUPPORTED at runtime when the interface is unbound |
| `capabilities[].binding.path` | `partial` | `partial` | `partial` | `partial` | CAPABILITY_PATH_INVALID statically (SSRF guard); EVIDENCE_INSUFFICIENT on a tier B path mismatch |
| `readiness` | `static-only` | - | - | - | PARSE_ERROR when not an object |
| `readiness.minScore` | `static-only` | - | - | - | SCHEMA_VIOLATION; gate result in pacto validate --readiness and the operator ReadinessSatisfied condition |
| `readiness.expires` | `static-only` | - | - | - | INVALID_READINESS_EXPIRES; an expired assessment scores 0 |
| `readiness.partialCredit` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `readiness.history` | `static-only` | - | - | - | PARSE_ERROR when not a list |
| `readiness.history[]` | `static-only` | - | - | - | PARSE_ERROR when not an object |
| `readiness.history[].date` | `static-only` | - | - | - | INVALID_READINESS_REVISION |
| `readiness.history[].version` | `static-only` | - | - | - | INVALID_READINESS_REVISION |
| `readiness.history[].author` | `static-only` | - | - | - | INVALID_READINESS_REVISION |
| `readiness.history[].description` | `static-only` | - | - | - | INVALID_READINESS_REVISION |
| `readiness.claims` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `readiness.claims[]` | `static-only` | - | - | - | DUPLICATE_READINESS_ID |
| `readiness.claims[].id` | `static-only` | - | - | - | SCHEMA_VIOLATION, DUPLICATE_READINESS_ID |
| `readiness.claims[].type` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `readiness.claims[].category` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `readiness.claims[].status` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `readiness.claims[].evidence` | `static-only` | - | - | - | EMPTY_READINESS_EVIDENCE |
| `readiness.claims[].weight` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `readiness.claims[].description` | `static-only` | - | - | - | EMPTY_READINESS_DESCRIPTION |
| `publish` | `static-only` | - | - | - | PARSE_ERROR when not a map; SCHEMA_VIOLATION under 2.0 |
| `publish.bundle` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `publish.deploy` | `static-only` | - | - | - | PUBLISH_DEPLOY_NOT_MANIFESTS |
| `publish.artifacts` | `static-only` | - | - | - | PARSE_ERROR when not a list |
| `publish.artifacts[]` | `static-only` | - | - | - | DUPLICATE_PUBLISH_ARTIFACT |
| `publish.artifacts[].name` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `publish.artifacts[].type` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `publish.artifacts[].ref` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `publish.artifacts[].build` | `static-only` | - | - | - | SCHEMA_VIOLATION, NEEDS_PACTO_2_5, PUBLISH_BUILD_DEPRECATED |
| `publish.artifacts[].build.dockerfile` | `static-only` | - | - | - | PUBLISH_DOCKERFILE_NOT_IMAGE |
| `publish.artifacts[].build.dockerfile.context` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `publish.artifacts[].build.dockerfile.file` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `publish.artifacts[].build.dockerfile.platforms` | `static-only` | - | - | - | PARSE_ERROR when not a list |
| `publish.artifacts[].build.dockerfile.platforms[]` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `publish.artifacts[].build.command` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `publish.artifacts[].build.command[]` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `publish.artifacts[].sbom` | `static-only` | - | - | - | PUBLISH_SBOM_NOT_IMAGE |
| `publish.artifacts[].scan` | `static-only` | - | - | - | SCHEMA_VIOLATION; ScanTooOld when the file was written before the build |
| `publish.sign` | `static-only` | - | - | - | SCHEMA_VIOLATION; pacto publish refuses when omitted |
| `publish.sign.keyless` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `publish.sign.identity` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `publish.sign.issuer` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `publish.sign.key` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `publish.sign.kms` | `static-only` | - | - | - | SCHEMA_VIOLATION |
| `publish.sign.transparencyLog` | `static-only` | - | - | - | PARSE_ERROR when not a boolean |
| `checks` | `static-only` | - | - | - | PARSE_ERROR when not a list; NEEDS_PACTO_2_1 under 2.0 |
| `checks[]` | `static-only` | - | - | - | SCHEMA_VIOLATION, DUPLICATE_CHECK_NAME |
| `checks[].name` | `static-only` | - | - | - | SCHEMA_VIOLATION, DUPLICATE_CHECK_NAME |
| `checks[].file` | `static-only` | - | - | - | FILE_NOT_FOUND |
| `metadata` | `not-applicable` | - | - | - | PARSE_ERROR when not a map |
| `extensions` | `not-applicable` | - | - | - | PARSE_ERROR when not a map |

## Fields

### `pactoVersion`

| Key | Value |
| --- | --- |
| Meaning | Contract format version; selects the JSON Schema the contract is validated against. |
| Runtime | `not-applicable` |
| Evidence | none: the field has no runtime counterpart |
| Rule | parse rejects anything but "2.0", "2.1", "2.2", "2.3", "2.4", "2.5" and "2.6" before any other layer runs; the version selects the schema; an absent version is the newest the CLI supports, and pack, push and publish write it into the bundled pacto.yaml |
| Outcomes | PARSE_ERROR when unsupported |
| Limitations | 2.0, 2.1, 2.2, 2.3, 2.4 and 2.5 have their own schemas without the fields and relaxations later versions add; this inventory walks 2.6, the superset |
| Tests | unit: `pkg/contract/parse_test.go:TestParse_UnsupportedVersion`, `pkg/contract/parse_test.go:TestParseImplicitVersionIsCurrent`, `pkg/contract/pin_test.go:TestPinVersionAddsLine`, `pkg/validation/structural_test.go:TestValidateStructuralRaw_UnsupportedVersion_V10`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/pactoVersion/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/pactoVersion/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/pactoVersion/absent-is-current` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `2.6` | `static-only` | the newest Operational Contract format; 2.0, 2.1, 2.2, 2.3, 2.4 and 2.5 contracts keep working unchanged | - | - | - | unit: `pkg/validation/structural_test.go:TestValidateStructural_V26AcceptsV25Body`, `pkg/validation/structural_test.go:TestValidateStructural_V25AcceptsV24Body`, `pkg/validation/structural_test.go:TestPactoVersion24`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/pactoVersion/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/pactoVersion=2.5`, `tests/integration/field_coverage_test.go:TestFieldCoverage/pactoVersion=2.4`, `tests/integration/field_coverage_test.go:TestFieldCoverage/pactoVersion=2.3`, `tests/integration/field_coverage_test.go:TestFieldCoverage/pactoVersion=2.2`, `tests/integration/field_coverage_test.go:TestFieldCoverage/pactoVersion=2.1`, `tests/integration/field_coverage_test.go:TestFieldCoverage/pactoVersion=2.0` |

### `service`

| Key | Value |
| --- | --- |
| Meaning | Identity block of the service the contract describes. |
| Runtime | `not-applicable` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: object with name and version; optional in 2.5, where an empty contract is valid |
| Outcomes | PARSE_ERROR or SCHEMA_VIOLATION when malformed |
| Limitations | container only; its children carry the semantics |
| Tests | unit: `pkg/contract/parse_test.go:TestParse_ValidFull_Service`, `pkg/validation/structural_test.go:TestValidateStructural_EmptyIsValid`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service/absent` |

### `service.name`

| Key | Value |
| --- | --- |
| Meaning | DNS-style service name; the identity of the contract everywhere. |
| Runtime | `static-only` |
| Evidence | used as the subject name of service-scoped evidence (workload, persistence), never checked against a runtime name |
| Rule | schema pattern; required before 2.5; in 2.5 it may be absent, pack, push and publish refuse an undeclared one and readers of published bundles reject it |
| Outcomes | SCHEMA_VIOLATION; PUBLISH_NEEDS_SERVICE_NAME when publishing without it |
| Limitations | the operator binds a runtime target by the Pacto CR, not by this name |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V24StillRequiresName`, `pkg/validation/structural_test.go:TestValidateStructural_ServiceOnlyNameIsValid`, `pkg/validation/evaluate_test.go:TestEvaluate_ServiceScopedMatchByServiceName`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.name/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.name/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.name/needs-2.5` |

### `service.version`

| Key | Value |
| --- | --- |
| Meaning | Semantic version of this contract revision. |
| Runtime | `static-only` |
| Evidence | consumers read it from the provider's Pacto status as DependencyObservation.Version for their compatibility check |
| Rule | cross-field: valid semver; required before 2.5; in 2.5 it may be absent and pack, push and publish refuse an undeclared one |
| Outcomes | INVALID_SEMVER; PUBLISH_NEEDS_SERVICE_VERSION when publishing without it |
| Limitations | the running image version is never compared with it; it is the provider-side input of dependencies[].compatibility |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateServiceVersion_InvalidSemver`, `pkg/validation/structural_test.go:TestValidateStructuralRaw_VersionMustBeOnePathComponent`, `pkg/validation/crossfield_test.go:TestValidateServiceVersionEmptySkipped`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.version/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.version/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.version/needs-2.5`; e2e: `tests/acceptance/kind/runtime-conformance.sh:dependency-version-mismatch` |

### `service.domain`

| Key | Value |
| --- | --- |
| Meaning | The business domain the service belongs to (pactoVersion 2.4). |
| Runtime | `static-only` |
| Evidence | none: the operational graph groups services by it |
| Rule | schema: lowercase slug, at most 63 characters; an older pactoVersion refuses it |
| Outcomes | NEEDS_PACTO_2_4 in an older contract; SCHEMA_VIOLATION for a value that is not a slug |
| Limitations | a grouping key; the domain differs from the registry path in the service key |
| Tests | unit: `pkg/validation/structural_test.go:TestNeeds24`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.domain/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.domain/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.domain/needs-2.4` |

### `service.offering`

| Key | Value |
| --- | --- |
| Meaning | The kind of platform offering the service provides to other teams (pactoVersion 2.4). |
| Runtime | `static-only` |
| Evidence | none: the operational graph lists providers of the same offering together |
| Rule | schema: lowercase slug, at most 63 characters; an older pactoVersion refuses it |
| Outcomes | NEEDS_PACTO_2_4 in an older contract; SCHEMA_VIOLATION for a value that is not a slug |
| Limitations | an open slug; Pacto attaches no provider semantics to it |
| Tests | unit: `pkg/validation/structural_test.go:TestNeeds24`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.offering/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.offering/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.offering/needs-2.4` |

### `service.summary`

| Key | Value |
| --- | --- |
| Meaning | One line that says what the service is for (pactoVersion 2.4). |
| Runtime | `static-only` |
| Evidence | none: search and the operational graph show it |
| Rule | schema: one line of 1 to 200 characters; an older pactoVersion refuses it |
| Outcomes | NEEDS_PACTO_2_4 in an older contract; SCHEMA_VIOLATION for an empty, long or multi-line value |
| Limitations | display text; never an identity |
| Tests | unit: `pkg/validation/structural_test.go:TestNeeds24`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.summary/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.summary/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.summary/needs-2.4` |

### `service.lifecycle`

| Key | Value |
| --- | --- |
| Meaning | Marks the whole service deprecated and schedules its retirement; pactoVersion 2.4 only. |
| Runtime | `static-only` |
| Evidence | none: a declared schedule |
| Rule | schema: object with deprecated; cross-field: the interface lifecycle rules with an absolute URL successor |
| Outcomes | SCHEMA_VIOLATION; NEEDS_PACTO_2_4 under 2.0 to 2.3; INVALID_SERVICE_LIFECYCLE; SERVICE_SUCCESSOR_INVALID; DEPENDENCY_SERVICE_DEPRECATED or DEPENDENCY_SERVICE_SUNSET (warnings) for a consumer |
| Limitations | a declared schedule; Pacto retires nothing |
| Tests | unit: `pkg/validation/structural_test.go:TestNeeds24`, `pkg/validation/lifecycle_test.go:TestValidateServiceLifecycle`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.lifecycle/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.lifecycle/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.lifecycle/needs-2.4` |

### `service.lifecycle.deprecated`

| Key | Value |
| --- | --- |
| Meaning | Date the service was deprecated (YYYY-MM-DD). |
| Runtime | `static-only` |
| Evidence | none: a date the provider declares |
| Rule | schema: required; cross-field: a canonical YYYY-MM-DD date |
| Outcomes | SCHEMA_VIOLATION, INVALID_SERVICE_LIFECYCLE |
| Limitations | no check that the date is in the past |
| Tests | unit: `pkg/validation/lifecycle_test.go:TestValidateServiceLifecycle`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.lifecycle.deprecated/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.lifecycle.deprecated/invalid` |

### `service.lifecycle.sunset`

| Key | Value |
| --- | --- |
| Meaning | Date from which the service may be retired (YYYY-MM-DD). |
| Runtime | `static-only` |
| Evidence | none: a date the provider declares |
| Rule | cross-field: a canonical date not before deprecated |
| Outcomes | INVALID_SERVICE_LIFECYCLE; DEPENDENCY_SERVICE_SUNSET (warning) for a consumer from that date on |
| Limitations | read in UTC |
| Tests | unit: `pkg/validation/lifecycle_test.go:TestValidateServiceLifecycle`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.lifecycle.sunset/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.lifecycle.sunset/invalid` |

### `service.lifecycle.successor`

| Key | Value |
| --- | --- |
| Meaning | The service that replaces this one, as an absolute URL. |
| Runtime | `static-only` |
| Evidence | none: a pointer for consumers |
| Rule | cross-field: an absolute URL with a host, such as an oci:// reference |
| Outcomes | SERVICE_SUCCESSOR_INVALID |
| Limitations | a successor is not fetched |
| Tests | unit: `pkg/validation/lifecycle_test.go:TestValidateServiceLifecycle`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.lifecycle.successor/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.lifecycle.successor/invalid` |

### `service.template`

| Key | Value |
| --- | --- |
| Meaning | Marks the contract as a golden path that pacto init --from copies into a new service; pactoVersion 2.4 only. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it at creation and in the fleet |
| Rule | schema: object, may be empty |
| Outcomes | SCHEMA_VIOLATION; NEEDS_PACTO_2_4 under 2.0 to 2.3 |
| Limitations | a self-declared marker; the fleet treats a service that runs in a target as a service |
| Tests | unit: `pkg/validation/structural_test.go:TestNeeds24Template`, `pkg/contract/parse_test.go:TestParse_Version24Template`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template/needs-2.4` |

### `service.template.plugins`

| Key | Value |
| --- | --- |
| Meaning | Generate plugins the golden path offers to run when a service is created from it. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it at creation and in the fleet |
| Rule | schema: 1 to 32 items |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | plugins run only when the person creating the service names them |
| Tests | unit: `pkg/validation/structural_test.go:TestServiceTemplate24`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.plugins/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.plugins/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.plugins/invalid-max` |

### `service.template.plugins[]`

| Key | Value |
| --- | --- |
| Meaning | One plugin entry. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it at creation and in the fleet |
| Rule | schema: object with name |
| Outcomes | SCHEMA_VIOLATION when not an object |
| Limitations | a plugin is never fetched or installed |
| Tests | unit: `pkg/contract/parse_test.go:TestParse_Version24Template`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.plugins[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.plugins[]/invalid` |

### `service.template.plugins[].name`

| Key | Value |
| --- | --- |
| Meaning | The plugin name; Pacto runs the pacto-plugin-&lt;name&gt; binary it finds. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it at creation and in the fleet |
| Rule | schema: slug pattern, at most 63 characters; cross-field: unique in the list |
| Outcomes | SCHEMA_VIOLATION; DUPLICATE_TEMPLATE_PLUGIN |
| Limitations | the binary is found on the machine that creates the service |
| Tests | unit: `pkg/validation/template_test.go:TestValidateTemplate`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.plugins[].name/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.plugins[].name/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.plugins[].name/duplicate` |

### `service.template.plugins[].description`

| Key | Value |
| --- | --- |
| Meaning | What the plugin adds, in one line. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it at creation and in the fleet |
| Rule | schema: 1 to 200 characters without control characters |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | shown to the person creating the service |
| Tests | unit: `pkg/contract/parse_test.go:TestParse_Version24Template`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.plugins[].description/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.plugins[].description/invalid` |

### `service.template.plugins[].options`

| Key | Value |
| --- | --- |
| Meaning | Options passed to the plugin. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it at creation and in the fleet |
| Rule | schema: at most 32 string values of up to 1024 characters |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the plugin interprets them |
| Tests | unit: `pkg/contract/parse_test.go:TestParse_Version24Template`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.plugins[].options/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.plugins[].options/invalid` |

### `service.template.ladder`

| Key | Value |
| --- | --- |
| Meaning | The ladder services created from the golden path follow; pactoVersion 2.6. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it at creation and in the fleet |
| Rule | schema: slug pattern, at most 63 characters |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the platform map stores the assignment rule; a created contract never names its ladder |
| Tests | unit: `pkg/validation/template_test.go:TestValidateTemplateSkeletons`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.ladder/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.ladder/invalid` |

### `service.template.skeletons`

| Key | Value |
| --- | --- |
| Meaning | The languages a service created from the golden path may start from; pactoVersion 2.6. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it at creation and in the fleet |
| Rule | schema: 1 to 16 items |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | pacto init --from --language picks one |
| Tests | unit: `pkg/validation/template_test.go:TestValidateTemplateSkeletons`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.skeletons/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.skeletons/invalid` |

### `service.template.skeletons[]`

| Key | Value |
| --- | --- |
| Meaning | One skeleton entry. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it at creation and in the fleet |
| Rule | schema: object with id and ref |
| Outcomes | SCHEMA_VIOLATION when not an object |
| Limitations | a remote skeleton is not fetched by validation |
| Tests | unit: `pkg/validation/template_test.go:TestValidateTemplateSkeletons`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.skeletons[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.skeletons[]/invalid` |

### `service.template.skeletons[].id`

| Key | Value |
| --- | --- |
| Meaning | The skeleton id, the value of --language. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it at creation and in the fleet |
| Rule | schema: slug pattern, at most 63 characters; cross-field: unique in the list |
| Outcomes | SCHEMA_VIOLATION; DUPLICATE_TEMPLATE_SKELETON |
| Limitations | none |
| Tests | unit: `pkg/validation/template_test.go:TestValidateTemplateSkeletons`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.skeletons[].id/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.skeletons[].id/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.skeletons[].id/duplicate` |

### `service.template.skeletons[].name`

| Key | Value |
| --- | --- |
| Meaning | The language as people read it. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it at creation and in the fleet |
| Rule | schema: 1 to 63 characters without control characters |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | shown to the person creating the service |
| Tests | unit: `pkg/validation/template_test.go:TestValidateTemplateSkeletons`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.skeletons[].name/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.skeletons[].name/invalid` |

### `service.template.skeletons[].ref`

| Key | Value |
| --- | --- |
| Meaning | Where the skeleton files are, a bundle folder, an oci:// reference pinned by digest or a git repository pinned by commit. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it at creation and in the fleet |
| Rule | schema: skeletons/&lt;id&gt;, oci://...@sha256:<64 hex> or https://...#<40 hex> |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | a tag or branch is refused; validation does not fetch it |
| Tests | unit: `pkg/validation/template_test.go:TestValidateTemplateSkeletons`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.skeletons[].ref/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.template.skeletons[].ref/invalid` |

### `service.origin`

| Key | Value |
| --- | --- |
| Meaning | The golden path the service was created from; declared provenance, pactoVersion 2.4 only. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it at creation and in the fleet |
| Rule | schema: object with ref and digest |
| Outcomes | SCHEMA_VIOLATION; NEEDS_PACTO_2_4 under 2.0 to 2.3 |
| Limitations | Pacto records it at creation as declared provenance and does not attest it |
| Tests | unit: `pkg/validation/structural_test.go:TestNeeds24Template`, `pkg/contract/parse_test.go:TestParse_Version24Template`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.origin/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.origin/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.origin/needs-2.4` |

### `service.origin.ref`

| Key | Value |
| --- | --- |
| Meaning | The oci:// reference or directory the service was created from. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it at creation and in the fleet |
| Rule | schema: 1 to 512 characters without control characters; cross-field: an oci:// reference or a directory path |
| Outcomes | SCHEMA_VIOLATION; INVALID_ORIGIN_REF |
| Limitations | a directory path resolves only on the machine that holds it |
| Tests | unit: `pkg/validation/template_test.go:TestValidateOrigin`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.origin.ref/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.origin.ref/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.origin.ref/invalid-empty-oci` |

### `service.origin.digest`

| Key | Value |
| --- | --- |
| Meaning | The content digest of the golden path bundle, as pacto.lock records it. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it at creation and in the fleet |
| Rule | schema: sha256 followed by 64 lowercase hex characters |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the fleet links the service to the golden path revision with the same content digest |
| Tests | unit: `pkg/validation/structural_test.go:TestServiceTemplate24`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.origin.digest/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.origin.digest/invalid` |

### `service.origin.skeleton`

| Key | Value |
| --- | --- |
| Meaning | The skeleton the service started from; pactoVersion 2.6. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it at creation and in the fleet |
| Rule | schema: slug pattern, at most 63 characters |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | declared provenance, not attested |
| Tests | unit: `pkg/validation/template_test.go:TestValidateTemplateSkeletons`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.origin.skeleton/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.origin.skeleton/invalid` |

### `service.external`

| Key | Value |
| --- | --- |
| Meaning | Canonical identity of the external system the contract describes; pactoVersion 2.5. |
| Runtime | `not-applicable` |
| Evidence | identity only; joins the fleet External node |
| Rule | schema: identity pattern, at most 253 characters, pactoVersion 2.5; cross-field: it must parse as an identity (other-egress is reserved); diff: any change is non-breaking |
| Outcomes | SCHEMA_VIOLATION, INVALID_EXTERNAL_IDENTITY, NEEDS_PACTO_2_5 before 2.5 |
| Limitations | Pacto never observes the external system here; the identity only names the node the contract joins |
| Tests | unit: `pkg/validation/serviceexternal_test.go:TestServiceExternalValid`, `pkg/validation/serviceexternal_test.go:TestServiceExternalNeeds25`, `pkg/validation/serviceexternal_test.go:TestServiceExternalPattern`, `pkg/validation/serviceexternal_test.go:TestServiceExternalReservedRefused`, `pkg/diff/inferredsurface_test.go:TestDiffServiceExternalNonBreaking`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.external/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.external/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.external/needs-2.5` |

### `service.implements`

| Key | Value |
| --- | --- |
| Meaning | The canonical interface the contract implements; pactoVersion 2.6. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | schema: ref required, never beside interface, pactoVersion 2.6; lock: the ref is pinned like a configuration reference; diff: added non-breaking, removed potentially breaking |
| Outcomes | SCHEMA_VIOLATION, NEEDS_PACTO_2_6 before 2.6 |
| Limitations | the vendored core equality (AdapterInterfaceMismatch) is judged where the interface is pulled, at plan |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestCanonicalBlocksInTheContractSchema`, `pkg/diff/canonical_test.go:TestDiffImplements`, `pkg/contract/contract_test.go:TestContract_ReferenceRefs_Implements`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.implements/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.implements/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.implements/needs-2.6` |

### `service.implements.ref`

| Key | Value |
| --- | --- |
| Meaning | The oci:// reference of the interface. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | schema: 1 to 512 characters with no control characters; diff: a new digest is graded by the vendored core diff |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | an unpinned reference is pinned by pacto lock |
| Tests | unit: `pkg/diff/canonical_test.go:TestDiffImplements`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.implements.ref/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.implements.ref/invalid` |

### `service.implements.adapter`

| Key | Value |
| --- | --- |
| Meaning | The adapter key, lowerCamelCase; only an adapter carries it. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | schema: lowerCamelCase, no service.offering beside it; check: the adapter extensions schema rules (ExtensionRequired, OfferingSchemaOpen); diff: any change is breaking |
| Outcomes | SCHEMA_VIOLATION, ExtensionRequired, OfferingSchemaOpen |
| Limitations | shadowing of a core field is judged by the conformance kit, which reads the interface |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestCanonicalBlocksInTheContractSchema`, `pkg/diff/canonical_test.go:TestDiffImplements`, `pkg/validation/offering_interface_test.go:TestAdapterExtensionsChecked`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.implements.adapter/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.implements.adapter/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.implements.adapter/offering-beside` |

### `service.parts`

| Key | Value |
| --- | --- |
| Meaning | The offerings a composed offering is made of (D3), in place of implements; pactoVersion 2.6. |
| Runtime | `static-only` |
| Evidence | none: the service plan expands a claim of the composed offering into one configuration per part; nothing at runtime reads it |
| Rule | schema: two to 32 parts, never beside implements or interface, pactoVersion 2.6; check: each part named once (DUPLICATE_PART_NAME) |
| Outcomes | SCHEMA_VIOLATION, DUPLICATE_PART_NAME, NEEDS_PACTO_2_6 before 2.6 |
| Limitations | the plan engine pulls each part: an open path the part's schema lacks and a cycle are refused there (ParameterNotDeclared, BlockCycle) |
| Tests | unit: `pkg/validation/parts_test.go:TestComposedOfferingParts`, `internal/app/block_compose_test.go:TestComposedOfferingPlansAndAServiceClaimsItsParts`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.parts/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.parts/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.parts/beside-implements`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.parts/needs-2.6` |

### `service.parts[]`

| Key | Value |
| --- | --- |
| Meaning | One part: its name, pinned offering, the composer's defaults and the fields teams fill. |
| Runtime | `static-only` |
| Evidence | none: the service plan expands a claim of the composed offering into one configuration per part; nothing at runtime reads it |
| Rule | schema: name and ref required |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the plan engine pulls each part: an open path the part's schema lacks and a cycle are refused there (ParameterNotDeclared, BlockCycle) |
| Tests | unit: `pkg/validation/parts_test.go:TestComposedOfferingParts`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.parts[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.parts[]/invalid` |

### `service.parts[].name`

| Key | Value |
| --- | --- |
| Meaning | The part's name; a service claims it as &lt;claim&gt;-&lt;name&gt;. |
| Runtime | `static-only` |
| Evidence | none: the service plan expands a claim of the composed offering into one configuration per part; nothing at runtime reads it |
| Rule | schema: DNS label of at most 63 characters; check: listed once |
| Outcomes | SCHEMA_VIOLATION, DUPLICATE_PART_NAME |
| Limitations | the plan engine pulls each part: an open path the part's schema lacks and a cycle are refused there (ParameterNotDeclared, BlockCycle) |
| Tests | unit: `pkg/validation/parts_test.go:TestComposedOfferingParts`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.parts[].name/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.parts[].name/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.parts[].name/duplicate` |

### `service.parts[].ref`

| Key | Value |
| --- | --- |
| Meaning | The oci:// reference of the part's offering, pinned by digest. |
| Runtime | `static-only` |
| Evidence | none: the service plan expands a claim of the composed offering into one configuration per part; nothing at runtime reads it |
| Rule | schema: oci:// with a sha256 digest |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the plan engine pulls each part: an open path the part's schema lacks and a cycle are refused there (ParameterNotDeclared, BlockCycle) |
| Tests | unit: `pkg/validation/parts_test.go:TestComposedOfferingParts`, `internal/app/block_compose_test.go:TestComposedOfferingPlansAndAServiceClaimsItsParts`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.parts[].ref/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.parts[].ref/invalid` |

### `service.parts[].values`

| Key | Value |
| --- | --- |
| Meaning | The defaults the composer set for the part. |
| Runtime | `static-only` |
| Evidence | none: the service plan expands a claim of the composed offering into one configuration per part; nothing at runtime reads it |
| Rule | schema: an object; plan: validated against the part's schema where the service claims it |
| Outcomes | PARSE_ERROR for values that are no mapping |
| Limitations | the plan engine pulls each part: an open path the part's schema lacks and a cycle are refused there (ParameterNotDeclared, BlockCycle) |
| Tests | unit: `pkg/validation/parts_test.go:TestComposedOfferingParts`, `internal/app/block_compose_test.go:TestComposedOfferingPlansAndAServiceClaimsItsParts`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.parts[].values/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.parts[].values/invalid` |

### `service.parts[].open`

| Key | Value |
| --- | --- |
| Meaning | The field paths of the part teams fill; any other field is the composer's. |
| Runtime | `static-only` |
| Evidence | none: the service plan expands a claim of the composed offering into one configuration per part; nothing at runtime reads it |
| Rule | schema: unique strings, at most 64; plan: a value for a field not open is refused (ParameterHidden) |
| Outcomes | SCHEMA_VIOLATION, ParameterHidden at plan time |
| Limitations | the plan engine pulls each part: an open path the part's schema lacks and a cycle are refused there (ParameterNotDeclared, BlockCycle) |
| Tests | unit: `pkg/validation/parts_test.go:TestComposedOfferingParts`, `internal/app/block_compose_test.go:TestComposedOfferingPlansAndAServiceClaimsItsParts`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.parts[].open/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.parts[].open/invalid` |

### `service.parts[].open[]`

| Key | Value |
| --- | --- |
| Meaning | One dotted field path of the part. |
| Runtime | `static-only` |
| Evidence | none: the service plan expands a claim of the composed offering into one configuration per part; nothing at runtime reads it |
| Rule | schema: 1 to 253 characters |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the plan engine pulls each part: an open path the part's schema lacks and a cycle are refused there (ParameterNotDeclared, BlockCycle) |
| Tests | unit: `pkg/validation/parts_test.go:TestComposedOfferingParts`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.parts[].open[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.parts[].open[]/invalid` |

### `service.owner`

| Key | Value |
| --- | --- |
| Meaning | Who owns the service. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: at least one of team or dri |
| Outcomes | SCHEMA_VIOLATION when empty |
| Limitations | ownership is metadata for routing and dashboards |
| Tests | unit: `pkg/contract/owner_test.go:TestOwner_IsEmpty`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner/invalid` |

### `service.owner.team`

| Key | Value |
| --- | --- |
| Meaning | Owning team identifier. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema pattern |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | not checked against any directory |
| Tests | unit: `pkg/contract/owner_test.go:TestOwnerKey_TeamAndDRINamespacesNeverCollide`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.team/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.team/invalid` |

### `service.owner.dri`

| Key | Value |
| --- | --- |
| Meaning | Directly responsible individual. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema pattern |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | not checked against any directory |
| Tests | unit: `pkg/contract/owner_test.go:TestOwner_DisplayString`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.dri/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.dri/invalid` |

### `service.owner.contacts`

| Key | Value |
| --- | --- |
| Meaning | Ways to reach the owner. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: array of contact objects |
| Outcomes | PARSE_ERROR when not a list |
| Limitations | treated as a set; order is irrelevant |
| Tests | unit: `pkg/contract/owner_test.go:TestOwner_EqualComparesContactsAsASet`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts/invalid` |

### `service.owner.contacts[]`

| Key | Value |
| --- | --- |
| Meaning | One contact entry. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: object with type and value |
| Outcomes | PARSE_ERROR when not an object |
| Limitations | never contacted or verified |
| Tests | unit: `pkg/contract/owner_test.go:TestOwner_ContactSetOrdersByTypeThenValueThenPurpose`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts[]/invalid` |

### `service.owner.contacts[].type`

| Key | Value |
| --- | --- |
| Meaning | Channel of the contact. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema enum |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the value is not checked to match the channel (an email type may hold a URL) |
| Tests | unit: `pkg/contract/owner_test.go:TestOwner_YAMLRoundTrip`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts[].type/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts[].type/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `email` | `static-only` | an email address | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts[].type=email` |
| `url` | `static-only` | a web page or form | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts[].type=url` |
| `group` | `static-only` | a mailing list or directory group | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts[].type=group` |
| `oncall` | `static-only` | a paging rotation | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts[].type=oncall` |
| `chat` | `static-only` | a chat channel | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts[].type=chat` |
| `other` | `static-only` | any other channel | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts[].type=other` |

### `service.owner.contacts[].value`

| Key | Value |
| --- | --- |
| Meaning | Address of the contact. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: required, non-empty |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | never validated as reachable |
| Tests | unit: `pkg/contract/owner_test.go:TestOwner_YAMLRoundTrip`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts[].value/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts[].value/invalid` |

### `service.owner.contacts[].purpose`

| Key | Value |
| --- | --- |
| Meaning | Why to use this contact. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema enum |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | informational |
| Tests | unit: `pkg/contract/owner_test.go:TestOwner_YAMLRoundTrip`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts[].purpose/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts[].purpose/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `ownership` | `static-only` | accountable owner | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts[].purpose=ownership` |
| `support` | `static-only` | day-to-day questions | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts[].purpose=support` |
| `escalation` | `static-only` | when support does not answer | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts[].purpose=escalation` |
| `oncall` | `static-only` | operational incidents | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts[].purpose=oncall` |
| `notifications` | `static-only` | announcements and change notices | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/service.owner.contacts[].purpose=notifications` |

### `interface`

| Key | Value |
| --- | --- |
| Meaning | Marks the contract as a canonical interface, the common core every adapter honours; pactoVersion 2.6. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | schema: apiVersion, kind, xrd, outputs, conditions and creates required, no service.offering or service.implements beside it, pactoVersion 2.6; check: the provisioning core is closed, reserves extensions, tiers and defaults every field and is a subset of the embedded XRD (InterfaceInvalid); diff: removed is breaking |
| Outcomes | SCHEMA_VIOLATION, InterfaceInvalid, NEEDS_PACTO_2_6 before 2.6 |
| Limitations | the provider adapter and the conformance kit read it from later phases of release C |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestCanonicalBlocksInTheContractSchema`, `pkg/validation/offering_interface_test.go:TestInterfaceCoreRules`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface/offering-beside`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface/needs-2.6` |

### `interface.apiVersion`

| Key | Value |
| --- | --- |
| Meaning | The group and version of the embedded XRD. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | schema: &lt;group&gt;/v&lt;major&gt;; check: equals the XRD group and a version it serves (InterfaceInvalid); diff: modified is breaking |
| Outcomes | SCHEMA_VIOLATION, InterfaceInvalid |
| Limitations | the provider adapter and the conformance kit read it from later phases of release C |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestInterfaceCoreRules`, `pkg/diff/canonical_test.go:TestDiffCanonicalOutputsConditionsAndCreates`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.apiVersion/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.apiVersion/invalid` |

### `interface.kind`

| Key | Value |
| --- | --- |
| Meaning | The composite kind the embedded XRD defines. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | schema: an upper-case kind; check: equals the XRD kind (InterfaceInvalid); diff: modified is breaking |
| Outcomes | SCHEMA_VIOLATION, InterfaceInvalid |
| Limitations | the provider adapter and the conformance kit read it from later phases of release C |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestInterfaceCoreRules`, `pkg/diff/canonical_test.go:TestDiffCanonicalOutputsConditionsAndCreates`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.kind/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.kind/invalid` |

### `interface.xrd`

| Key | Value |
| --- | --- |
| Meaning | The path of the embedded XRD in the bundle. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | check: the file reads as an XRD (InterfaceInvalid); diff: modified is non-breaking |
| Outcomes | SCHEMA_VIOLATION, InterfaceInvalid |
| Limitations | the provider adapter and the conformance kit read it from later phases of release C |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestInterfaceCoreRules`, `pkg/diff/canonical_test.go:TestDiffCanonicalOutputsConditionsAndCreates`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.xrd/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.xrd/invalid` |

### `interface.category`

| Key | Value |
| --- | --- |
| Meaning | What the interface is, from the closed category table. |
| Runtime | `static-only` |
| Evidence | none: a classification Pacto reads for catalog filters, policy selectors and fleet search |
| Rule | schema: one of the closed categories (InterfaceTaxonomyUnknown) |
| Outcomes | SCHEMA_VIOLATION, InterfaceTaxonomyUnknown |
| Limitations | the catalog filters, policy selectors and fleet facets read it from later phases of release C |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestCanonicalBlocksInTheContractSchema`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.category/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.category/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `database` | `static-only` | a database: relational, document, keyValue, wideColumn, graph or timeSeries | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.category=database` |
| `cache` | `static-only` | a cache: keyValue | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.category=cache` |
| `messaging` | `static-only` | messaging: queue or stream | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.category=messaging` |
| `storage` | `static-only` | storage: object, block, file or backup | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.category=storage` |
| `network` | `static-only` | network: route, dns or gateway | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.category=network` |
| `identity` | `static-only` | identity: authentication, oidc or workloadIdentity | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.category=identity` |
| `security` | `static-only` | security: certificate, secrets or policy | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.category=security` |
| `observability` | `static-only` | observability: telemetry | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.category=observability` |
| `compute` | `static-only` | compute: cluster or sandbox | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.category=compute` |
| `ai` | `static-only` | ai: model or agent | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.category=ai` |
| `platform` | `static-only` | a platform: controlPlane | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.category=platform` |

### `interface.family`

| Key | Value |
| --- | --- |
| Meaning | The family within the category, from the closed list of the category. |
| Runtime | `static-only` |
| Evidence | none: a classification Pacto reads for catalog filters, policy selectors and fleet search |
| Rule | schema: one of the families of its category (InterfaceTaxonomyUnknown) |
| Outcomes | SCHEMA_VIOLATION, InterfaceTaxonomyUnknown |
| Limitations | the catalog filters, policy selectors and fleet facets read it from later phases of release C |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestCanonicalBlocksInTheContractSchema`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.family/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.family/invalid` |

### `interface.outputs`

| Key | Value |
| --- | --- |
| Meaning | What a consumer reads from every adapter. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | schema: at least one of keys and status |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the provider adapter and the conformance kit read it from later phases of release C |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestCanonicalBlocksInTheContractSchema`, `pkg/diff/canonical_test.go:TestDiffCanonicalOutputsConditionsAndCreates`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.outputs/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.outputs/invalid` |

### `interface.outputs.keys`

| Key | Value |
| --- | --- |
| Meaning | The connection Secret keys every adapter writes. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | schema: unique Secret key names; diff: a key removed is breaking, added non-breaking |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the provider adapter and the conformance kit read it from later phases of release C |
| Tests | unit: `pkg/diff/canonical_test.go:TestDiffCanonicalOutputsConditionsAndCreates`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.outputs.keys/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.outputs.keys/invalid` |

### `interface.outputs.keys[]`

| Key | Value |
| --- | --- |
| Meaning | One connection Secret key. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | schema: a Secret key name |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the provider adapter and the conformance kit read it from later phases of release C |
| Tests | unit: `pkg/diff/canonical_test.go:TestDiffCanonicalOutputsConditionsAndCreates`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.outputs.keys[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.outputs.keys[]/invalid` |

### `interface.outputs.status`

| Key | Value |
| --- | --- |
| Meaning | The status paths every adapter reports. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | check: each path is in the XRD status (InterfaceInvalid); diff: a required path removed or added is breaking, an optional one added non-breaking |
| Outcomes | InterfaceInvalid |
| Limitations | the provider adapter and the conformance kit read it from later phases of release C |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestInterfaceCoreRules`, `pkg/diff/canonical_test.go:TestDiffCanonicalOutputsConditionsAndCreates`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.outputs.status/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.outputs.status/invalid` |

### `interface.outputs.status[]`

| Key | Value |
| --- | --- |
| Meaning | One status output. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | schema: path and required required |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the provider adapter and the conformance kit read it from later phases of release C |
| Tests | unit: `pkg/diff/canonical_test.go:TestDiffCanonicalOutputsConditionsAndCreates`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.outputs.status[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.outputs.status[]/invalid` |

### `interface.outputs.status[].path`

| Key | Value |
| --- | --- |
| Meaning | The dotted path under the composite status. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | schema: dotted property names, at most 8 segments |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the provider adapter and the conformance kit read it from later phases of release C |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestInterfaceCoreRules`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.outputs.status[].path/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.outputs.status[].path/invalid` |

### `interface.outputs.status[].required`

| Key | Value |
| --- | --- |
| Meaning | Whether every adapter writes the path. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | schema: boolean; diff: turning required is breaking, optional potentially breaking |
| Outcomes | PARSE_ERROR |
| Limitations | the provider adapter and the conformance kit read it from later phases of release C |
| Tests | unit: `pkg/diff/canonical_test.go:TestDiffCanonicalOutputsConditionsAndCreates`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.outputs.status[].required/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.outputs.status[].required/invalid` |

### `interface.outputs.status[].echoes`

| Key | Value |
| --- | --- |
| Meaning | The core input the path echoes. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | check: names a core field (InterfaceInvalid) |
| Outcomes | SCHEMA_VIOLATION, InterfaceInvalid |
| Limitations | the provider adapter and the conformance kit read it from later phases of release C |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestInterfaceCoreRules`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.outputs.status[].echoes/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.outputs.status[].echoes/invalid` |

### `interface.conditions`

| Key | Value |
| --- | --- |
| Meaning | The conditions every adapter reports. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | schema: unique, contains Ready; diff: a condition removed is breaking |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the provider adapter and the conformance kit read it from later phases of release C |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestCanonicalBlocksInTheContractSchema`, `pkg/diff/canonical_test.go:TestDiffCanonicalOutputsConditionsAndCreates`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.conditions/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.conditions/invalid` |

### `interface.conditions[]`

| Key | Value |
| --- | --- |
| Meaning | One condition type. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | schema: an upper-case condition type |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the provider adapter and the conformance kit read it from later phases of release C |
| Tests | unit: `pkg/diff/canonical_test.go:TestDiffCanonicalOutputsConditionsAndCreates`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.conditions[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.conditions[]/invalid` |

### `interface.network`

| Key | Value |
| --- | --- |
| Meaning | The port and protocol a consumer reaches every adapter of the interface on. |
| Runtime | `static-only` |
| Evidence | none: the NetworkPolicy Pacto renders from it is the plan's render, never a runtime fact |
| Rule | schema: an object with a port; an adapter endpoint that names no port takes this one |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | rendered only where the environment''s placement sets limits.defaultDeny |
| Tests | unit: `pkg/block/network_test.go:TestDataEndpoints`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.network/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.network/invalid` |

### `interface.network.port`

| Key | Value |
| --- | --- |
| Meaning | The port a consumer connects to. |
| Runtime | `static-only` |
| Evidence | none: the NetworkPolicy Pacto renders from it is the plan's render, never a runtime fact |
| Rule | schema: 1-65535 |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | rendered only where the environment''s placement sets limits.defaultDeny |
| Tests | unit: `pkg/block/network_test.go:TestDataEndpoints`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.network.port/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.network.port/invalid` |

### `interface.network.protocol`

| Key | Value |
| --- | --- |
| Meaning | The transport protocol, as a NetworkPolicy port names it; TCP when absent. |
| Runtime | `static-only` |
| Evidence | none: the NetworkPolicy Pacto renders from it is the plan's render, never a runtime fact |
| Rule | schema: TCP, UDP or SCTP |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | rendered only where the environment''s placement sets limits.defaultDeny |
| Tests | unit: `pkg/block/network_test.go:TestDataEndpoints`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.network.protocol/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.network.protocol/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `TCP` | `static-only` | the TCP transport, which every starter interface uses | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.network.protocol=TCP` |
| `UDP` | `static-only` | the UDP transport | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.network.protocol=UDP` |
| `SCTP` | `static-only` | the SCTP transport | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.network.protocol=SCTP` |

### `interface.serves`

| Key | Value |
| --- | --- |
| Meaning | What the interface offers to uses in other services, by served name. |
| Runtime | `static-only` |
| Evidence | none: what an interface serves is catalog data the plan reads, never a runtime fact |
| Rule | schema: at most 8 entries; a name served twice is InterfaceInvalid |
| Outcomes | SCHEMA_VIOLATION, InterfaceInvalid |
| Limitations | the plan reads it when it resolves a use; nothing checks it in the cluster |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestServesNamesAreUnique`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.serves/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.serves/invalid` |

### `interface.serves[]`

| Key | Value |
| --- | --- |
| Meaning | One served name with its protocol, port, route and allow list. |
| Runtime | `static-only` |
| Evidence | none: what an interface serves is catalog data the plan reads, never a runtime fact |
| Rule | schema: name, protocol and port required; nothing else |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the plan reads it when it resolves a use; nothing checks it in the cluster |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestServesSchemaRefusesBadEntries`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.serves[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.serves[]/invalid` |

### `interface.serves[].name`

| Key | Value |
| --- | --- |
| Meaning | The served name a use names with x-pacto-service. |
| Runtime | `static-only` |
| Evidence | none: what an interface serves is catalog data the plan reads, never a runtime fact |
| Rule | schema: a DNS label of at most 63 characters starting with a letter |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the plan reads it when it resolves a use; nothing checks it in the cluster |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestServesSchemaRefusesBadEntries`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.serves[].name/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.serves[].name/invalid` |

### `interface.serves[].protocol`

| Key | Value |
| --- | --- |
| Meaning | The protocol the name is served on. |
| Runtime | `static-only` |
| Evidence | none: what an interface serves is catalog data the plan reads, never a runtime fact |
| Rule | schema: http or grpc |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the plan reads it when it resolves a use; nothing checks it in the cluster |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestServesSchemaRefusesBadEntries`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.serves[].protocol/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.serves[].protocol/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `http` | `static-only` | served over HTTP | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.serves[].protocol=http` |
| `grpc` | `static-only` | served over gRPC | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.serves[].protocol=grpc` |

### `interface.serves[].port`

| Key | Value |
| --- | --- |
| Meaning | The port of the Kubernetes Service the adapter composes for the name. |
| Runtime | `static-only` |
| Evidence | none: what an interface serves is catalog data the plan reads, never a runtime fact |
| Rule | schema: 1-65535 |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the plan reads it when it resolves a use; nothing checks it in the cluster |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestServesSchemaRefusesBadEntries`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.serves[].port/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.serves[].port/invalid` |

### `interface.serves[].route`

| Key | Value |
| --- | --- |
| Meaning | The core path of the need that names the route exposing the name. |
| Runtime | `static-only` |
| Evidence | none: what an interface serves is catalog data the plan reads, never a runtime fact |
| Rule | the path must name a need (x-pacto-dependency) of the core |
| Outcomes | InterfaceInvalid |
| Limitations | the plan reads it when it resolves a use; nothing checks it in the cluster |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestServesRouteMustNameANeed`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.serves[].route/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.serves[].route/invalid` |

### `interface.serves[].allow`

| Key | Value |
| --- | --- |
| Meaning | Who may use the name: the core path of an allow list, or any; absent, only its own service. |
| Runtime | `static-only` |
| Evidence | none: what an interface serves is catalog data the plan reads, never a runtime fact |
| Rule | any, or the path of a string list whose items pattern refuses * |
| Outcomes | InterfaceInvalid |
| Limitations | the plan reads it when it resolves a use; nothing checks it in the cluster |
| Tests | unit: `pkg/validation/offering_interface_test.go:TestServesAllowIsAnyOrAStringListPath`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.serves[].allow/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.serves[].allow/invalid` |

### `interface.attaches`

| Key | Value |
| --- | --- |
| Meaning | What a configuration of the interface attaches to. |
| Runtime | `static-only` |
| Evidence | none: the block plan and the canvas read it from the bundle, never a runtime fact |
| Rule | schema: an object with to; check: hint is one of to (InterfaceInvalid); plan: a pair the target does not accept (AttachmentNotAccepted) |
| Outcomes | SCHEMA_VIOLATION, InterfaceInvalid, AttachmentNotAccepted |
| Limitations | a target accepts an attachable only through an input marked x-pacto-dependency |
| Tests | unit: `pkg/block/attach_test.go:TestAttach`, `pkg/validation/offering_interface_test.go:TestInterfaceCoreRules`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.attaches/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.attaches/invalid` |

### `interface.attaches.to`

| Key | Value |
| --- | --- |
| Meaning | The targets it attaches to, each an interface name, a family, service or environment. |
| Runtime | `static-only` |
| Evidence | none: the block plan and the canvas read it from the bundle, never a runtime fact |
| Rule | schema: 1-32 unique lower-case words |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | a target accepts an attachable only through an input marked x-pacto-dependency |
| Tests | unit: `pkg/block/attach_test.go:TestAttach`, `pkg/validation/offering_interface_test.go:TestInterfaceCoreRules`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.attaches.to/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.attaches.to/invalid` |

### `interface.attaches.to[]`

| Key | Value |
| --- | --- |
| Meaning | One target, an interface name, a family, service or environment. |
| Runtime | `static-only` |
| Evidence | none: the block plan and the canvas read it from the bundle, never a runtime fact |
| Rule | schema: a lower-case word |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | a target accepts an attachable only through an input marked x-pacto-dependency |
| Tests | unit: `pkg/block/attach_test.go:TestAttach`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.attaches.to[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.attaches.to[]/invalid` |

### `interface.attaches.hint`

| Key | Value |
| --- | --- |
| Meaning | The target a canvas offers first. |
| Runtime | `static-only` |
| Evidence | none: the block plan and the canvas read it from the bundle, never a runtime fact |
| Rule | schema: a lower-case word; check: one of to (InterfaceInvalid) |
| Outcomes | SCHEMA_VIOLATION, InterfaceInvalid |
| Limitations | a target accepts an attachable only through an input marked x-pacto-dependency |
| Tests | unit: `pkg/block/attach_test.go:TestAttach`, `pkg/validation/offering_interface_test.go:TestInterfaceCoreRules`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.attaches.hint/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.attaches.hint/invalid` |

### `interface.creates`

| Key | Value |
| --- | --- |
| Meaning | The ceiling of kinds any adapter may compose. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | schema: at least one entry; diff: an entry removed is breaking, added non-breaking |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the provider adapter and the conformance kit read it from later phases of release C |
| Tests | unit: `pkg/diff/canonical_test.go:TestDiffCanonicalOutputsConditionsAndCreates`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.creates/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.creates/invalid` |

### `interface.creates[]`

| Key | Value |
| --- | --- |
| Meaning | One group, and optionally kind, an adapter may compose. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | schema: group required; a core Secret is refused, since a Secret comes through outputs.keys |
| Outcomes | SCHEMA_VIOLATION, ProducerResourceNotAllowed |
| Limitations | the provider adapter and the conformance kit read it from later phases of release C |
| Tests | unit: `pkg/diff/canonical_test.go:TestDiffCanonicalOutputsConditionsAndCreates`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.creates[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.creates[]/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.creates[]/core-secret` |

### `interface.creates[].group`

| Key | Value |
| --- | --- |
| Meaning | The API group, empty for the core group. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | schema: a DNS subdomain or empty |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the provider adapter and the conformance kit read it from later phases of release C |
| Tests | unit: `pkg/diff/canonical_test.go:TestDiffCanonicalOutputsConditionsAndCreates`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.creates[].group/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.creates[].group/invalid` |

### `interface.creates[].kind`

| Key | Value |
| --- | --- |
| Meaning | The kind; absent allows every kind of the group. |
| Runtime | `static-only` |
| Evidence | none: Pacto reads it from the bundle; the conformance kit and the provider adapter read it from release C on |
| Rule | schema: an upper-case kind |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the provider adapter and the conformance kit read it from later phases of release C |
| Tests | unit: `pkg/diff/canonical_test.go:TestDiffCanonicalOutputsConditionsAndCreates`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.creates[].kind/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interface.creates[].kind/invalid` |

### `interfaces`

| Key | Value |
| --- | --- |
| Meaning | The interfaces the service exposes. |
| Runtime | `not-applicable` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: array |
| Outcomes | PARSE_ERROR when not a list |
| Limitations | container; each item is a runtime assertion |
| Tests | unit: `pkg/contract/parse_test.go:TestParse_ValidFull_Interfaces`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces/invalid` |

### `interfaces[]`

| Key | Value |
| --- | --- |
| Meaning | One exposed interface. Its availability is always a required runtime assertion. |
| Runtime | `verified` |
| Evidence | InterfaceObserved.Present from ready EndpointSlice endpoints on the bound Service port, refined by the node agent's LISTEN sockets in the backing pods |
| Rule | Present=false beyond the stabilization window contradicts the declaration; endpoints ready but no pod listening on the target port (complete kernel coverage) is also Present=false |
| Outcomes | Compliant when present; INTERFACE_ABSENT (error) when absent; OBSERVATION_UNSUPPORTED when unbound; EVIDENCE_STALE or COLLECTION_FAILED when the node agent is stale or failed; DUPLICATE_INTERFACE_NAME statically |
| Limitations | needs a spec.target.interfaceBindings entry (or name-match discovery); hostNetwork pods are unattributable to the kernel and keep the Kubernetes result |
| Tests | unit: `pkg/validation/evaluate_test.go:TestEvaluate_ContradictionPerDimension`, `pkg/validation/evaluate_test.go:TestEvaluate_UnknownCodesAndMessages`, `pkg/validation/crossfield_test.go:TestValidateInterfaceNamesUnique_Duplicate`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[]/invalid`; e2e: `tests/acceptance/kind/runtime-conformance.sh:conforming-workload`, `tests/acceptance/kind/runtime-conformance.sh:listener-absent`, `tests/acceptance/kind/runtime-conformance.sh:unbound-interface`, `tests/acceptance/kind/runtime-conformance.sh:agent-stopped-stale`, `tests/acceptance/kind/runtime-conformance.sh:agent-failed`, `tests/acceptance/kind/runtime-conformance.sh:pod-restart`, `tests/acceptance/kind/runtime-conformance.sh:rollout-replacement`, `tests/acceptance/kind/runtime-conformance.sh:same-node-attribution` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `verified` | ready EndpointSlice endpoints, refined by the node agent's listeners in the backing pods | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `verified` | the kernel's listeners of the bound container, unit or process on the bound port | `tests/acceptance/local/runtime-docker.sh:docker-served`, `tests/acceptance/local/runtime-docker.sh:docker-deaf`, `tests/acceptance/local/runtime-docker.sh:docker-hostnet-served`, `tests/acceptance/local/runtime-docker.sh:docker-hostnet-deaf` |
| `pacto run` (one wrapped command) | `verified` | the command tree's listeners, in full in both eBPF and unprivileged mode | `tests/acceptance/local/runtime-run.sh:run-ebpf-served`, `tests/acceptance/local/runtime-run.sh:run-ebpf-deaf`, `tests/acceptance/local/runtime-run.sh:run-unprivileged-served`, `tests/acceptance/local/runtime-run.sh:run-unprivileged-deaf` |

### `interfaces[].name`

| Key | Value |
| --- | --- |
| Meaning | Interface identifier; the subject name of its evidence and the key of the CR binding. |
| Runtime | `not-applicable` |
| Evidence | identity only: it names the InterfaceObserved subject; the runtime check lives on interfaces[] |
| Rule | schema: required; cross-field: unique |
| Outcomes | SCHEMA_VIOLATION, DUPLICATE_INTERFACE_NAME |
| Limitations | a renamed interface without a renamed binding becomes unbound (Unsupported) |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateInterfaceNamesUnique_Duplicate`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].name/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].name/invalid` |

### `interfaces[].type`

| Key | Value |
| --- | --- |
| Meaning | Interface specification family. |
| Runtime | `partial` |
| Evidence | InterfaceObservation.Protocol from the active protocol probe (h2c preface; classifies http1, http2, tls, other) |
| Rule | OpenAPI is satisfied by http1 or http2 and contradicted by other; gRPC is satisfied by http2 and contradicted by http1 or other; tls, an empty protocol and AsyncAPI leave the facet unverified |
| Outcomes | Compliant; INTERFACE_PROTOCOL_MISMATCH (error); listed in evaluationCoverage.unverified otherwise; SCHEMA_VIOLATION statically |
| Limitations | requires --enable-probing; TLS hides the protocol; AsyncAPI names no wire protocol; judged only when the interface is Observed and present |
| Tests | unit: `pkg/validation/evaluate_test.go:TestEvaluate_InterfaceTypeFacet`, `pkg/validation/evaluate_test.go:TestEvaluate_InterfaceFacetsNeedPresentObservation`, `pkg/validation/structural_test.go:TestStructural_V20InterfaceTypes`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].type/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].type/invalid`; e2e: `tests/acceptance/kind/runtime-conformance.sh:conforming-workload`, `tests/acceptance/kind/runtime-conformance.sh:protocol-mismatch` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `partial` | protocol probe on the Service port with controller.probing (or the namespace label pacto.trianalab.io/observe=probing); tls and asyncapi stay unverified | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `partial` | protocol probe on the bound port with --enable-probing; tls and asyncapi stay unverified | `internal/runtimewatch/evalsink/sink_test.go:TestEvaluate_Compliant` |
| `pacto run` (one wrapped command) | `partial` | protocol probe on --host at the bound port with --enable-probing; tls and asyncapi stay unverified | `internal/runtimewatch/evalsink/sink_test.go:TestEvaluate_Compliant` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `openapi` | `verified` | HTTP API described by an OpenAPI document. | http1 or http2 satisfies; other contradicts | Compliant or INTERFACE_PROTOCOL_MISMATCH | tls or no probe answer is unverified | unit: `pkg/validation/evaluate_test.go:TestEvaluate_InterfaceTypeFacet`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].type=openapi`; e2e: `tests/acceptance/kind/runtime-conformance.sh:conforming-workload`, `tests/acceptance/kind/runtime-conformance.sh:protocol-mismatch` |
| `grpc` | `verified` | gRPC service; HTTP/2 on the wire. | http2 satisfies; http1 or other contradicts | Compliant or INTERFACE_PROTOCOL_MISMATCH | tls or no probe answer is unverified | unit: `pkg/validation/evaluate_test.go:TestEvaluate_InterfaceTypeFacet`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].type=grpc`; e2e: `tests/acceptance/kind/runtime-conformance.sh:protocol-mismatch` |
| `asyncapi` | `static-only` | Message-driven API described by an AsyncAPI document. | no wire protocol is implied, so nothing satisfies or contradicts it | always listed as unverified when the interface is present | brokers and protocols vary (Kafka, AMQP, MQTT, WebSocket) | unit: `pkg/validation/evaluate_test.go:TestEvaluate_InterfaceTypeFacet`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].type=asyncapi` |
| `mcp` | `static-only` | The tools a service exposes, as an MCP tools/list result (pactoVersion 2.1). | cross-field: the file lists tools, each named once; diff compares tool by tool | INVALID_MCP_TOOLS; always listed as unverified when the interface is present | MCP runs over stdio or HTTP, so no wire protocol is implied; descriptions are not compared | unit: `pkg/validation/crossfield_test.go:TestValidateMCPInterfaces`, `pkg/diff/mcp_test.go:TestDiffMCP`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].type=mcp`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].type=mcp/no-tools` |

### `interfaces[].ref`

| Key | Value |
| --- | --- |
| Meaning | Path of the interface specification inside the bundle. |
| Runtime | `static-only` |
| Evidence | none: request and response conformance against the spec is not observed (no payload capture) |
| Rule | cross-field: file exists; YAML or JSON parses (.proto is not parsed) |
| Outcomes | FILE_NOT_FOUND, INVALID_INTERFACE_SPEC, INVALID_MCP_TOOLS |
| Limitations | only the protocol family is checked at runtime, through interfaces[].type |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateInterfaceFiles_FileNotFound`, `pkg/validation/crossfield_test.go:TestValidateInterfaceFileContent_InvalidYAML`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].ref/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].ref/invalid` |

### `interfaces[].guarantees`

| Key | Value |
| --- | --- |
| Meaning | Behavior consumers may rely on from the interface, in a closed vocabulary. |
| Runtime | `static-only` |
| Evidence | none: no runtime fact shows how an interface delivers, orders, deduplicates, retains or answers |
| Rule | schema: object of the known guarantees; pactoVersion 2.2 only; pacto diff classifies removing or weakening one as breaking |
| Outcomes | PARSE_ERROR for an unknown guarantee; NEEDS_PACTO_2_2 under 2.0 and 2.1 |
| Limitations | a declaration: Pacto never measures whether the interface keeps it |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V22Guarantees`, `pkg/validation/structural_test.go:TestNeeds22`, `pkg/diff/guarantee_test.go:TestDiffGuarantees`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees/invalid-2.1` |

### `interfaces[].guarantees.profile`

| Key | Value |
| --- | --- |
| Meaning | Version of the guarantee vocabulary; omitted means 1. |
| Runtime | `static-only` |
| Evidence | none: no runtime fact shows how an interface delivers, orders, deduplicates, retains or answers |
| Rule | schema: enum; pacto diff compares it with the old value |
| Outcomes | SCHEMA_VIOLATION when unknown |
| Limitations | only 1 exists, so profiles are not compared yet; a declaration: Pacto never measures whether the interface keeps it |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V22Guarantees`, `pkg/diff/guarantee_test.go:TestDiffGuarantees`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees.profile/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees.profile/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `1` | `static-only` | the first guarantee vocabulary | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees.profile=1` |

### `interfaces[].guarantees.delivery`

| Key | Value |
| --- | --- |
| Meaning | What happens to an event when a delivery fails partway. |
| Runtime | `static-only` |
| Evidence | none: no runtime fact shows how an interface delivers, orders, deduplicates, retains or answers |
| Rule | schema: enum; pacto diff compares it with the old value |
| Outcomes | SCHEMA_VIOLATION when unknown |
| Limitations | the two values trade loss for duplicates, so neither satisfies the other; a declaration: Pacto never measures whether the interface keeps it |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V22Guarantees`, `pkg/diff/guarantee_test.go:TestDiffGuarantees`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees.delivery/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees.delivery/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `at-most-once` | `static-only` | an event is never delivered twice and may be lost | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees.delivery=at-most-once` |
| `at-least-once` | `static-only` | an event is never lost and may be delivered more than once | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees.delivery=at-least-once` |

### `interfaces[].guarantees.ordering`

| Key | Value |
| --- | --- |
| Meaning | Scope in which events arrive in the order sent; global also orders every key. |
| Runtime | `static-only` |
| Evidence | none: no runtime fact shows how an interface delivers, orders, deduplicates, retains or answers |
| Rule | schema: enum; pacto diff compares it with the old value |
| Outcomes | SCHEMA_VIOLATION when unknown |
| Limitations | per-key does not name the key; a declaration: Pacto never measures whether the interface keeps it |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V22Guarantees`, `pkg/diff/guarantee_test.go:TestDiffGuarantees`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees.ordering/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees.ordering/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `per-key` | `static-only` | events with the same key arrive in order | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees.ordering=per-key` |
| `global` | `static-only` | every event arrives in order | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees.ordering=global` |

### `interfaces[].guarantees.dedupeWindow`

| Key | Value |
| --- | --- |
| Meaning | How long a repeated event is recognised and dropped; longer is stronger. |
| Runtime | `static-only` |
| Evidence | none: no runtime fact shows how an interface delivers, orders, deduplicates, retains or answers |
| Rule | schema: Go duration with ms, s, m or h units; pacto diff compares it with the old value |
| Outcomes | SCHEMA_VIOLATION when not a duration |
| Limitations | days are written in hours; a declaration: Pacto never measures whether the interface keeps it |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V22Guarantees`, `pkg/diff/guarantee_test.go:TestDiffGuarantees`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees.dedupeWindow/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees.dedupeWindow/invalid` |

### `interfaces[].guarantees.retention`

| Key | Value |
| --- | --- |
| Meaning | How long an event stays available for replay; longer is stronger. |
| Runtime | `static-only` |
| Evidence | none: no runtime fact shows how an interface delivers, orders, deduplicates, retains or answers |
| Rule | schema: Go duration with ms, s, m or h units; pacto diff compares it with the old value |
| Outcomes | SCHEMA_VIOLATION when not a duration |
| Limitations | days are written in hours; a declaration: Pacto never measures whether the interface keeps it |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V22Guarantees`, `pkg/diff/guarantee_test.go:TestDiffGuarantees`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees.retention/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees.retention/invalid` |

### `interfaces[].guarantees.idempotent`

| Key | Value |
| --- | --- |
| Meaning | Repeating a call has the effect of making it once. |
| Runtime | `static-only` |
| Evidence | none: no runtime fact shows how an interface delivers, orders, deduplicates, retains or answers |
| Rule | schema: boolean; pacto diff compares it with the old value |
| Outcomes | SCHEMA_VIOLATION when not a boolean |
| Limitations | applies to every operation of the interface; a declaration: Pacto never measures whether the interface keeps it |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V22Guarantees`, `pkg/diff/guarantee_test.go:TestDiffGuarantees`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees.idempotent/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees.idempotent/invalid` |

### `interfaces[].guarantees.timeout`

| Key | Value |
| --- | --- |
| Meaning | The longest a call takes to answer; shorter is stronger. |
| Runtime | `static-only` |
| Evidence | none: no runtime fact shows how an interface delivers, orders, deduplicates, retains or answers |
| Rule | schema: Go duration with ms, s, m or h units; pacto diff compares it with the old value |
| Outcomes | SCHEMA_VIOLATION when not a duration |
| Limitations | a declared latency budget; Pacto never measures whether the interface keeps it |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V22Guarantees`, `pkg/diff/guarantee_test.go:TestDiffGuarantees`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees.timeout/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].guarantees.timeout/invalid` |

### `interfaces[].compatibilityEpoch`

| Key | Value |
| --- | --- |
| Meaning | Raised when the interface's behavior changes incompatibly while its spec stays the same; absent means 0. |
| Runtime | `static-only` |
| Evidence | none: a behavior change no spec shows has no runtime counterpart |
| Rule | schema: integer, minimum 0, pactoVersion 2.2; pacto diff reports any change to it as BREAKING |
| Outcomes | SCHEMA_VIOLATION, NEEDS_PACTO_2_2 |
| Limitations | validation sees one contract, so a lowered epoch is caught by pacto diff only |
| Tests | unit: `pkg/validation/structural_test.go:TestNeeds22Epoch`, `pkg/diff/interfaces_test.go:TestDiffInterfaces_CompatibilityEpoch`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].compatibilityEpoch/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].compatibilityEpoch/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].compatibilityEpoch/needs-2.2` |

### `interfaces[].port`

| Key | Value |
| --- | --- |
| Meaning | The port the interface listens on; absent means not declared. |
| Runtime | `static-only` |
| Evidence | none: comparing it with observed container ports is later runtime work |
| Rule | schema: integer from 1 to 65535, pactoVersion 2.5; several interfaces may share one port; diff: declared or dropped is non-breaking, moved is potentially breaking |
| Outcomes | SCHEMA_VIOLATION, NEEDS_PACTO_2_5 |
| Limitations | a declared port is not yet compared with the ports the workload listens on |
| Tests | unit: `pkg/validation/structural_test.go:TestPortRange`, `pkg/validation/structural_test.go:TestNeeds25Port`, `pkg/diff/interfaces_test.go:TestDiffPortModifiedPotentialBreaking`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].port/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].port/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].port/needs-2.5` |

### `interfaces[].visibility`

| Key | Value |
| --- | --- |
| Meaning | Intended audience of the interface; omitted means internal (the schema default, applied by the engine). |
| Runtime | `partial` |
| Evidence | InterfaceObservation.Exposure: external only on a public address (a public spec.externalIPs entry, a LoadBalancer without an internal-LB annotation whose status carries a public IP or a hostname not starting with internal-, or an Ingress routing to the port whose status carries one); internal only for a ClusterIP Service no Ingress or HTTPRoute routes to; unknown otherwise (NodePort, internal or address-less LoadBalancer or Ingress, any HTTPRoute, a read error) |
| Rule | internal is satisfied by internal and contradicted by external; public is satisfied by external; public with internal exposure and an unknown exposure are unverified |
| Outcomes | Compliant; INTERFACE_VISIBILITY_MISMATCH (error); listed in evaluationCoverage.unverified otherwise; SCHEMA_VIOLATION statically |
| Limitations | node and gateway addresses are not read, so NodePort and HTTPRoute exposure is unknown; exposure through a gateway the operator cannot see (cloud load balancer outside the cluster, service mesh ingress) is invisible; judged only when the interface is Observed and present |
| Tests | unit: `pkg/validation/evaluate_test.go:TestEvaluate_InterfaceVisibilityFacet`, `integrations/kubernetes/internal/observer/exposure_test.go:TestInterfaceExposure`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].visibility/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].visibility/invalid`; e2e: `tests/acceptance/kind/runtime-conformance.sh:conforming-workload`, `tests/acceptance/kind/runtime-conformance.sh:visibility-mismatch` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `partial` | exposure from Service, Ingress and load balancer status; NodePort and HTTPRoute stay unknown | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `unverified` | no source off Kubernetes: a host does not know who can reach a port, so the facet is listed in coverage.unverified | - |
| `pacto run` (one wrapped command) | `unverified` | no source off Kubernetes: a host does not know who can reach a port, so the facet is listed in coverage.unverified | - |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `internal` | `verified` | Only callers inside the cluster may reach it. | internal satisfies; external contradicts | Compliant or INTERFACE_VISIBILITY_MISMATCH | unknown exposure is unverified | unit: `pkg/validation/evaluate_test.go:TestEvaluate_InterfaceVisibilityFacet`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].visibility=internal`; e2e: `tests/acceptance/kind/runtime-conformance.sh:conforming-workload`, `tests/acceptance/kind/runtime-conformance.sh:visibility-mismatch` |
| `public` | `partial` | Meant to be reachable from outside the cluster. | external satisfies; internal and unknown are unverified, never a violation | Compliant or unverified | a public interface behind an external gateway looks internal | unit: `pkg/validation/evaluate_test.go:TestEvaluate_InterfaceVisibilityFacet`, `integrations/kubernetes/internal/observer/exposure_test.go:TestInterfaceFacts_ProtocolAndExposure`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].visibility=public`; e2e: `tests/acceptance/kind/runtime-conformance.sh:visibility-mismatch` |

### `interfaces[].lifecycle`

| Key | Value |
| --- | --- |
| Meaning | Marks the interface deprecated and schedules its removal; pactoVersion 2.2 only. |
| Runtime | `static-only` |
| Evidence | none: a declared schedule |
| Rule | schema: object with deprecated; diff: deprecating is non-breaking, removing before the sunset says so in the reason; a consumer resolving the contract with --closure is warned |
| Outcomes | SCHEMA_VIOLATION; NEEDS_PACTO_2_2 under 2.0 and 2.1; DEPENDENCY_INTERFACE_DEPRECATED or DEPENDENCY_INTERFACE_SUNSET (warnings) for a consumer |
| Limitations | a dependency does not say which interfaces it calls, so a consumer is warned about every deprecated interface of its provider |
| Tests | unit: `pkg/validation/lifecycle_test.go:TestNeeds22Lifecycle`, `pkg/validation/lifecycle_test.go:TestDeprecatedInterfaceWarnings`, `pkg/diff/interfaces_test.go:TestDiffInterfaces_Lifecycle`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].lifecycle/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].lifecycle/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].lifecycle/invalid-2.1` |

### `interfaces[].lifecycle.deprecated`

| Key | Value |
| --- | --- |
| Meaning | Date the interface was deprecated (YYYY-MM-DD). |
| Runtime | `static-only` |
| Evidence | none: a date the provider declares |
| Rule | schema: required; cross-field: a canonical YYYY-MM-DD date |
| Outcomes | SCHEMA_VIOLATION, INVALID_INTERFACE_LIFECYCLE |
| Limitations | no check that the date is in the past |
| Tests | unit: `pkg/validation/lifecycle_test.go:TestValidateInterfaceLifecycle`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].lifecycle.deprecated/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].lifecycle.deprecated/invalid` |

### `interfaces[].lifecycle.sunset`

| Key | Value |
| --- | --- |
| Meaning | Date from which the interface may be removed (YYYY-MM-DD). |
| Runtime | `static-only` |
| Evidence | none: a date the provider declares |
| Rule | cross-field: a canonical date not before deprecated; diff: an earlier sunset is potentially breaking |
| Outcomes | INVALID_INTERFACE_LIFECYCLE; DEPENDENCY_INTERFACE_SUNSET (warning) for a consumer from that date on |
| Limitations | read in UTC |
| Tests | unit: `pkg/validation/lifecycle_test.go:TestValidateInterfaceLifecycle`, `pkg/contract/contract_test.go:TestInterfaceLifecycle_SunsetReached`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].lifecycle.sunset/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].lifecycle.sunset/invalid` |

### `interfaces[].lifecycle.successor`

| Key | Value |
| --- | --- |
| Meaning | The interface that replaces this one, named locally or as an absolute URL. |
| Runtime | `static-only` |
| Evidence | none: a pointer for consumers |
| Rule | cross-field: names another interface of the service, or is an absolute URL with a host |
| Outcomes | INTERFACE_SUCCESSOR_UNKNOWN |
| Limitations | a URL successor is not fetched |
| Tests | unit: `pkg/validation/lifecycle_test.go:TestValidateInterfaceLifecycle`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].lifecycle.successor/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/interfaces[].lifecycle.successor/invalid` |

### `configurations`

| Key | Value |
| --- | --- |
| Meaning | Configuration inputs the service consumes. |
| Runtime | `not-applicable` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: array |
| Outcomes | PARSE_ERROR when not a list |
| Limitations | container; each item is a runtime assertion |
| Tests | unit: `pkg/contract/contract_test.go:TestContract_Configurations`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations/invalid` |

### `configurations[]`

| Key | Value |
| --- | --- |
| Meaning | One configuration input. Required ones are runtime assertions. |
| Runtime | `partial` |
| Evidence | ConfigurationPresent from the bound ConfigMap or Secret key (spec.target.configBindings) |
| Rule | absent contradicts; present but failing the declared schema contradicts |
| Outcomes | Compliant; CONFIGURATION_ABSENT or CONFIGURATION_MISMATCH (error, warning when optional); OBSERVATION_UNSUPPORTED when a required one is unbound; OBSERVATION_UNSUPPORTED with the missing grant when the operator may not read the bound Secret; DUPLICATE_CONFIGURATION_NAME statically |
| Limitations | needs a configBinding; environment variables set directly on the pod are not read |
| Tests | unit: `pkg/validation/evaluate_test.go:TestEvaluate_ContradictionPerDimension`, `pkg/validation/crossfield_test.go:TestValidateConfigurationNamesUnique_Duplicate`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[]/invalid`; e2e: `tests/acceptance/kind/runtime-conformance.sh:configuration-absent`, `tests/acceptance/kind/runtime-conformance.sh:configuration-mismatch`, `tests/acceptance/kind/runtime-conformance.sh:configuration-optional` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `partial` | presence of the ConfigMap or Secret key bound in spec.target.configBindings | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `unverified` | no source off Kubernetes; a required configuration reads EVIDENCE_MISSING (Unknown) | - |
| `pacto run` (one wrapped command) | `unverified` | no source off Kubernetes; a required configuration reads EVIDENCE_MISSING (Unknown) | - |

### `configurations[].name`

| Key | Value |
| --- | --- |
| Meaning | Configuration identifier; subject of its evidence and key of the CR binding. |
| Runtime | `not-applicable` |
| Evidence | identity only; the runtime check lives on configurations[] |
| Rule | schema: required; cross-field: unique |
| Outcomes | SCHEMA_VIOLATION, DUPLICATE_CONFIGURATION_NAME |
| Limitations | a rename without a rebind leaves it unbound |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateConfigurationNamesUnique_Duplicate`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].name/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].name/invalid` |

### `configurations[].schema`

| Key | Value |
| --- | --- |
| Meaning | JSON Schema the configuration must satisfy. |
| Runtime | `verified` |
| Evidence | ConfigurationObservation.Conformant: the live bound content validated against this schema |
| Rule | content failing the schema contradicts |
| Outcomes | Compliant or CONFIGURATION_MISMATCH; FILE_NOT_FOUND, INVALID_CONFIG_JSON, INVALID_CONFIG_SCHEMA statically |
| Limitations | an inline contract has no bundle filesystem, so conformance is Insufficient |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateConfigFiles_FileNotFound`, `pkg/validation/crossfield_test.go:TestValidateConfigSchemaContent_InvalidSchema`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].schema/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].schema/invalid`; e2e: `tests/acceptance/kind/runtime-conformance.sh:configuration-mismatch` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `verified` | the bound content validated against the schema | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `unverified` | no configuration content is read off Kubernetes | - |
| `pacto run` (one wrapped command) | `unverified` | no configuration content is read off Kubernetes | - |

### `configurations[].ref`

| Key | Value |
| --- | --- |
| Meaning | OCI reference to a configuration defined by another bundle. |
| Runtime | `partial` |
| Evidence | ConfigurationObservation.Conformant: the operator pulls the referenced bundle and validates the bound ConfigMap content against the selected configuration's schema; a Secret stays metadata-only |
| Rule | cross-field: valid OCI reference; configuration-refs: resolves to the referenced contract and selects one configuration |
| Outcomes | INVALID_CONFIG_REF; CONFIG_REF_UNRESOLVED (validate) or CONFIG_REF_UNVERIFIED (fleet, delivery, operator); CONFIG_REF_AMBIGUOUS; CONFIG_REF_UNKNOWN_CONFIGURATION; CONFIG_REF_CYCLE; CONFIG_REF_VERSION_OUTSIDE_RANGE; at runtime Compliant or CONFIGURATION_MISMATCH for a bound ConfigMap, Insufficient when the ref could not be resolved |
| Limitations | before 2.4 a ref that no value or ranged dependency depends on is CONFIG_REF_UNVERIFIED (a warning) when it cannot be resolved, and an ambiguous or unknown selection is a warning; local-only validation resolves nothing and warns CONFIG_REF_NOT_ENFORCED; the operator pulls a ref on the host of spec.contractRef with that ref's credentials and any other host anonymously, and a failed pull leaves the runtime check Insufficient |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateConfigRef_InvalidOCI`, `pkg/validation/crossfield_test.go:TestValidateConfigRef_ValidOCI`, `pkg/validation/configref_test.go:TestResolveConfigRefs`, `pkg/validation/configref_test.go:TestSelectConfiguration`, `pkg/validation/configref_test.go:TestResolveConfigRefs_FollowsAChainAndCatchesACycle`, `pkg/validation/configref_test.go:TestConfigRefStage`, `internal/app/validate_test.go:TestValidate_ConfigRefUnresolvable`, `integrations/kubernetes/internal/loader/resolver_test.go:TestResolver_OtherHostIsAnonymous`, `integrations/kubernetes/internal/controller/reconcile_configref_test.go:TestReconcileConfigRefValues`, `integrations/kubernetes/internal/observer/configurations_test.go:TestConfigMapAgainstResolvedRefSchema`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].ref/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].ref/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].ref/unresolved`; e2e: `integrations/kubernetes/test/e2e/e2e_test.go:TestConfigurations/ref_configmap_conforms_resolved_schema_compliant`, `integrations/kubernetes/test/e2e/e2e_test.go:TestConfigurations/ref_configmap_violates_resolved_schema_noncompliant_CONFIGURATION_MISMATCH` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `partial` | a bound ConfigMap validated against the resolved provider schema; a Secret stays metadata-only | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `unverified` | no configuration content is read off Kubernetes | - |
| `pacto run` (one wrapped command) | `unverified` | no configuration content is read off Kubernetes | - |

### `configurations[].configuration`

| Key | Value |
| --- | --- |
| Meaning | Which configuration of the referenced contract a ref configuration takes values for (pactoVersion 2.4). |
| Runtime | `static-only` |
| Evidence | none: it selects the provider configuration schema validation reads |
| Rule | selects the referenced contract's configuration; only beside a ref; an older pactoVersion refuses it |
| Outcomes | NEEDS_PACTO_2_4; CONFIG_REF_UNKNOWN_CONFIGURATION; CONFIG_REF_AMBIGUOUS |
| Limitations | required only when the referenced contract declares more than one configuration |
| Tests | unit: `pkg/validation/structural_test.go:TestPactoVersion24`, `pkg/validation/structural_test.go:TestNeeds24`, `pkg/validation/configref_test.go:TestSelectConfiguration`, `pkg/validation/configref_test.go:TestSelectConfiguration_SeverityFollowsTheConsumerVersion`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].configuration/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].configuration/needs-2.4` |

### `configurations[].values`

| Key | Value |
| --- | --- |
| Meaning | Declared configuration values, validated against the schema. |
| Runtime | `static-only` |
| Evidence | none: the runtime check reads live content, not these declared values |
| Rule | cross-field: values satisfy the schema; configuration-refs: or the referenced contract's selected configuration schema (2.4) |
| Outcomes | CONFIG_VALUES_VALIDATION_FAILED; values beside a ref under 2.0 to 2.3 are NEEDS_PACTO_2_4; ENVIRONMENT_VALUES_MISSING for a required ref configuration only in 2.4; ParameterOutOfRange, ParameterNotDeclared or ClassNotOffered for values outside a tiered offering's parameters (its schema declares x-pacto-tier) |
| Limitations | the operator may merge spec.overrides into them before validation, and validates the merged values against the resolved schema of a ref; values for a ref that cannot be resolved stay unchecked (CONFIG_REF_UNVERIFIED in lenient callers) |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateConfigValues_WithSchema_Invalid`, `pkg/validation/configref_test.go:TestConfigRefStage`, `pkg/validation/configref_test.go:TestEnvironmentStageConfigRef`, `internal/app/validate_test.go:TestValidate_ConfigRefValues`, `integrations/kubernetes/internal/controller/reconcile_configref_test.go:TestReconcileConfigRefValues`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].values/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].values/invalid` |

### `configurations[].env`

| Key | Value |
| --- | --- |
| Meaning | The environment variable the workload reads each connection key of the referenced offering as (pactoVersion 2.6); a key left out keeps its own name. |
| Runtime | `static-only` |
| Evidence | none: the promoter's connection patch reads it, and Resources reads whether the workload references the Secret |
| Rule | schema: only beside a ref, each name a valid environment variable name; configuration-refs: each key one the offering gives the workload (its interface's outputs.keys, else its producers file's keys and keyMap), each name read by no other key |
| Outcomes | NEEDS_PACTO_2_6 in an older contract; SCHEMA_VIOLATION for an invalid name or beside a schema; ConnectionEnvInvalid for a key the offering does not give or a name another key is read as |
| Limitations | an implementing offering is judged by its interface's keys, so an adapter's own keys are not mapped; a ref Pacto cannot read the keys of is not judged |
| Tests | unit: `pkg/validation/connection_env_test.go:TestCheckConnectionEnv`, `pkg/validation/connection_env_test.go:TestConnectionEnvNeeds26`, `pkg/delivery/connection_test.go:TestConnectionEnvNamesKeys`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].env/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].env/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].env/unknown-key`, `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].env/needs-2.6` |

### `configurations[].partOf`

| Key | Value |
| --- | --- |
| Meaning | The claim of a composed offering this configuration is a part of (D3); pactoVersion 2.6. |
| Runtime | `static-only` |
| Evidence | none: the service plan expands a claim of the composed offering into one configuration per part; nothing at runtime reads it |
| Rule | schema: DNS label, only beside a ref, pactoVersion 2.6; plan: the parts index (PartsOf) groups each part under the claim it names |
| Outcomes | SCHEMA_VIOLATION, NEEDS_PACTO_2_6 before 2.6 |
| Limitations | a configuration a person writes with partOf is grouped as one the service plan expanded |
| Tests | unit: `pkg/validation/parts_test.go:TestComposedOfferingParts`, `pkg/block/parts_test.go:TestPartsOfReadsPartOf`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].partOf/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].partOf/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].partOf/needs-2.6` |

### `configurations[].required`

| Key | Value |
| --- | --- |
| Meaning | Whether the service cannot run without it. |
| Runtime | `partial` |
| Evidence | decides the severity axis of the configuration evidence |
| Rule | required: a gap is Unknown and a contradiction an error; optional: a gap is silent and a contradiction a warning |
| Outcomes | EVIDENCE_MISSING and friends only when required; CONFIGURATION_* as warning when optional; SCHEMA_VIOLATION when omitted |
| Limitations | not shown by pacto diff |
| Tests | unit: `pkg/validation/schema_binding_test.go:TestSchema_ConfigurationMissingRequired_Rejected`, `pkg/contract/contract_test.go:TestRequired_SerializationRoundTrip`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].required/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/configurations[].required/invalid`; e2e: `tests/acceptance/kind/runtime-conformance.sh:configuration-optional` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `partial` | sets the severity axis of the configuration evidence | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `unverified` | no source off Kubernetes; required makes the missing configuration read EVIDENCE_MISSING (Unknown) instead of being skipped | - |
| `pacto run` (one wrapped command) | `unverified` | no source off Kubernetes; required makes the missing configuration read EVIDENCE_MISSING (Unknown) instead of being skipped | - |

### `environments`

| Key | Value |
| --- | --- |
| Meaning | The environments the service runs in, each with the configuration values it uses there (pactoVersion 2.3) and optionally its lifetime, expiry and owner (pactoVersion 2.4). |
| Runtime | `static-only` |
| Evidence | none: pacto validate checks the declared values against the configuration schemas |
| Rule | schema: array; an older pactoVersion refuses it |
| Outcomes | NEEDS_PACTO_2_3 in a 2.0, 2.1 or 2.2 contract; the environments stage skips with no environments declared |
| Limitations | container; each item names one values file |
| Tests | unit: `pkg/validation/structural_test.go:TestNeeds23`, `pkg/validation/environments_test.go:TestEnvironmentStage_NoEnvironments`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments/invalid` |

### `environments[]`

| Key | Value |
| --- | --- |
| Meaning | One environment and the bundle file holding its configuration values. |
| Runtime | `static-only` |
| Evidence | none: the values are checked when the contract is validated |
| Rule | schema: object with name and file, and in 2.4 lifetime, expires and owner; no other key |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | values hold references to secrets; secret material stays out of the file |
| Tests | unit: `pkg/validation/structural_test.go:TestNeeds23`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[]/invalid` |

### `environments[].name`

| Key | Value |
| --- | --- |
| Meaning | Environment identifier. |
| Runtime | `not-applicable` |
| Evidence | identity only |
| Rule | schema: DNS label; cross-field: unique |
| Outcomes | SCHEMA_VIOLATION, DUPLICATE_ENVIRONMENT_NAME |
| Limitations | identity only |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateEnvironmentFiles`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].name/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].name/invalid` |

### `environments[].file`

| Key | Value |
| --- | --- |
| Meaning | Bundle file mapping each configuration name to the values this environment uses for it; optional from 2.6. |
| Runtime | `static-only` |
| Evidence | none: the values are checked against each configuration schema when the contract is validated |
| Rule | cross-field: a path in the bundle and the file exists; environments stage: every configuration it names is declared and its values merged over the defaults, a null removing its key, satisfy the schema; a required configuration it omits is satisfied by its defaults; absent (2.6): no values of its own, checked on the defaults |
| Outcomes | FILE_NOT_FOUND, ENVIRONMENT_UNKNOWN_CONFIGURATION, ENVIRONMENT_VALUES_INVALID, ENVIRONMENT_VALUES_MISSING; ENVIRONMENT_VALUES_UNVERIFIED (warning) for a configuration whose schema is behind a ref; SCHEMA_VIOLATION when absent before 2.6; for a tiered offering (its schema declares x-pacto-tier) TierNotTunable for a field it does not mark tunable and ParameterOutOfRange, ParameterNotDeclared or ClassNotOffered for values outside its parameters, and ENVIRONMENT_VALUES_UNVERIFIED (warning) when the offering is inferred |
| Limitations | a configuration declared by ref has no schema in the bundle, so its values stay unverified |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateEnvironmentFiles`, `pkg/validation/environments_test.go:TestEnvironmentStage_InvalidValueIsLocatedInTheValuesFile`, `pkg/validation/environments_test.go:TestEnvironmentStage_Unverified`, `pkg/validation/environments_test.go:TestEnvironmentStage_NullDeletesAKey`, `pkg/validation/structural_test.go:TestValidateStructural_V26AllowsFilelessEnvironment`, `pkg/validation/structural_test.go:TestValidateStructural_V25StillRequiresEnvironmentFile`, `pkg/contract/environment_test.go:TestEnvironmentFileOmittedWhenEmpty`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].file/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].file/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].file/absent`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].file/absent-before-2.6` |

### `environments[].lifetime`

| Key | Value |
| --- | --- |
| Meaning | How long the environment is meant to live, temporary or persistent (pactoVersion 2.4); absent reads not declared, never persistent. |
| Runtime | `static-only` |
| Evidence | none: declared only |
| Rule | schema enum |
| Outcomes | SCHEMA_VIOLATION; NEEDS_PACTO_2_4 in an older contract |
| Limitations | nothing creates or deletes an environment for its lifetime |
| Tests | unit: `pkg/validation/structural_test.go:TestNeeds24EnvironmentFields`, `pkg/contract/environment_test.go:TestEnvironmentSummary`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].lifetime/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].lifetime/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].lifetime/needs-2.4` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `temporary` | `static-only` | meant to end, such as a preview; may carry expires | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].lifetime=temporary` |
| `persistent` | `static-only` | meant to stay, such as production; carries no expires | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].lifetime=persistent` |

### `environments[].expires`

| Key | Value |
| --- | --- |
| Meaning | The RFC 3339 time a temporary environment is meant to end (pactoVersion 2.4). |
| Runtime | `static-only` |
| Evidence | none: declared only |
| Rule | cross-field: an RFC 3339 time, only with lifetime temporary |
| Outcomes | INVALID_ENVIRONMENT_EXPIRES, ENVIRONMENT_EXPIRES_NOT_TEMPORARY; NEEDS_PACTO_2_4 in an older contract |
| Limitations | Pacto deletes nothing when it passes |
| Tests | unit: `pkg/validation/crossfield_test.go:TestEnvironmentLifetimeChecks`, `pkg/contract/environment_test.go:TestEnvironmentExpiresAt`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].expires/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].expires/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].expires/not-temporary`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].expires/needs-2.4` |

### `environments[].owner`

| Key | Value |
| --- | --- |
| Meaning | Who owns the environment when that is not the service owner (pactoVersion 2.4); the service owner is shown, labelled inferred, when it is absent. |
| Runtime | `static-only` |
| Evidence | none: declared only |
| Rule | schema: at least one of team or dri |
| Outcomes | SCHEMA_VIOLATION when empty; NEEDS_PACTO_2_4 in an older contract |
| Limitations | ownership is metadata; no CRD or cluster object carries it |
| Tests | unit: `pkg/validation/fieldcoverage_test.go:TestEnvironmentOwnerSchemaMatchesServiceOwner`, `pkg/validation/structural_test.go:TestNeeds24EnvironmentFields`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner/unknown-key`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner/needs-2.4` |

### `environments[].owner.team`

| Key | Value |
| --- | --- |
| Meaning | Owning team identifier. |
| Runtime | `static-only` |
| Evidence | none: declared only |
| Rule | schema pattern |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | not checked against any directory |
| Tests | unit: `pkg/contract/owner_test.go:TestOwnerKey_TeamAndDRINamespacesNeverCollide`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.team/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.team/invalid` |

### `environments[].owner.dri`

| Key | Value |
| --- | --- |
| Meaning | Directly responsible individual. |
| Runtime | `static-only` |
| Evidence | none: declared only |
| Rule | schema pattern |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | not checked against any directory |
| Tests | unit: `pkg/contract/owner_test.go:TestOwner_DisplayString`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.dri/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.dri/invalid` |

### `environments[].owner.contacts`

| Key | Value |
| --- | --- |
| Meaning | Ways to reach the owner. |
| Runtime | `static-only` |
| Evidence | none: declared only |
| Rule | schema: array of contact objects |
| Outcomes | PARSE_ERROR when not a list |
| Limitations | treated as a set; order is irrelevant |
| Tests | unit: `pkg/contract/owner_test.go:TestOwner_EqualComparesContactsAsASet`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts/invalid` |

### `environments[].owner.contacts[]`

| Key | Value |
| --- | --- |
| Meaning | One contact entry. |
| Runtime | `static-only` |
| Evidence | none: declared only |
| Rule | schema: object with type and value |
| Outcomes | PARSE_ERROR when not an object |
| Limitations | never contacted or verified |
| Tests | unit: `pkg/contract/owner_test.go:TestOwner_ContactSetOrdersByTypeThenValueThenPurpose`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts[]/invalid` |

### `environments[].owner.contacts[].type`

| Key | Value |
| --- | --- |
| Meaning | Channel of the contact. |
| Runtime | `static-only` |
| Evidence | none: declared only |
| Rule | schema enum |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the value is not checked to match the channel (an email type may hold a URL) |
| Tests | unit: `pkg/contract/owner_test.go:TestOwner_YAMLRoundTrip`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts[].type/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts[].type/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `email` | `static-only` | an email address | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts[].type=email` |
| `url` | `static-only` | a web page or form | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts[].type=url` |
| `group` | `static-only` | a mailing list or directory group | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts[].type=group` |
| `oncall` | `static-only` | a paging rotation | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts[].type=oncall` |
| `chat` | `static-only` | a chat channel | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts[].type=chat` |
| `other` | `static-only` | any other channel | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts[].type=other` |

### `environments[].owner.contacts[].value`

| Key | Value |
| --- | --- |
| Meaning | Address of the contact. |
| Runtime | `static-only` |
| Evidence | none: declared only |
| Rule | schema: required, non-empty |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | never validated as reachable |
| Tests | unit: `pkg/contract/owner_test.go:TestOwner_YAMLRoundTrip`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts[].value/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts[].value/invalid` |

### `environments[].owner.contacts[].purpose`

| Key | Value |
| --- | --- |
| Meaning | Why to use this contact. |
| Runtime | `static-only` |
| Evidence | none: declared only |
| Rule | schema enum |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | informational |
| Tests | unit: `pkg/contract/owner_test.go:TestOwner_YAMLRoundTrip`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts[].purpose/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts[].purpose/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `ownership` | `static-only` | accountable owner | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts[].purpose=ownership` |
| `support` | `static-only` | day-to-day questions | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts[].purpose=support` |
| `escalation` | `static-only` | when support does not answer | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts[].purpose=escalation` |
| `oncall` | `static-only` | operational incidents | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts[].purpose=oncall` |
| `notifications` | `static-only` | announcements and change notices | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].owner.contacts[].purpose=notifications` |

### `environments[].offering`

| Key | Value |
| --- | --- |
| Meaning | The accepted offering that produces this environment's cluster, the versions it accepts and the values it sets (pactoVersion 2.6); Pacto plans the environment through it. |
| Runtime | `static-only` |
| Evidence | none: declared; the environment plan reads it |
| Rule | schema: ref and compatibility required, no other key; environments stage: the offering declares capability pacto.trianalab.io/cluster |
| Outcomes | NEEDS_PACTO_2_6 in an older contract; ENVIRONMENT_OFFERING_NOT_CLUSTER when the offering produces no cluster; PARSE_ERROR for an unknown key or a non-object |
| Limitations | the environment is planned and created by the delivery side, not by validation |
| Tests | unit: `pkg/validation/environment_offering_test.go:TestEnvironmentOfferingNeeds26`, `pkg/validation/environment_offering_test.go:TestEnvironmentOfferingNotClusterRefused`, `pkg/contract/environment_test.go:TestEnvironmentOfferingRoundTrip`, `pkg/diff/environments_test.go:TestDiffEnvironmentOffering`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].offering/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].offering/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].offering/unknown-key`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].offering/needs-2.6`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].offering/not-cluster` |

### `environments[].offering.ref`

| Key | Value |
| --- | --- |
| Meaning | The OCI reference of the environment offering's contract; pacto lock pins its digest. |
| Runtime | `static-only` |
| Evidence | none: resolved at validation and pinned by pacto lock |
| Rule | configuration-refs stage: resolves to a contract |
| Outcomes | CONFIG_REF_UNRESOLVED for a strict caller, CONFIG_REF_UNVERIFIED otherwise |
| Limitations | resolution needs a registry or a local bundle |
| Tests | unit: `pkg/validation/environment_offering_test.go:TestEnvironmentOfferingUnresolvedIsNotAccepted`, `pkg/validation/environment_offering_test.go:TestResolveConfigRefsEnvironmentOfferingKeptApart`, `pkg/contract/environment_test.go:TestReferenceRefsListsEnvironmentOffering`, `internal/app/lock_identity_test.go:TestLockPinsEnvironmentOffering`, `pkg/fleet/configref_test.go:TestSnapshotResolverResolvesEnvironmentOffering`, `pkg/fleet/configref_test.go:TestEnvironmentOfferingIsNotAConfigEdge`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].offering.ref/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].offering.ref/invalid` |

### `environments[].offering.compatibility`

| Key | Value |
| --- | --- |
| Meaning | A semver range of the offering versions this environment accepts. |
| Runtime | `static-only` |
| Evidence | none: checked against the resolved offering |
| Rule | configuration-refs stage: the resolved version is inside the range |
| Outcomes | CONFIG_REF_VERSION_OUTSIDE_RANGE; SCHEMA_VIOLATION when absent |
| Limitations | a range that does not parse is unknown and reports nothing |
| Tests | unit: `pkg/validation/environment_offering_test.go:TestEnvironmentOfferingResolves`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].offering.compatibility/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].offering.compatibility/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].offering.compatibility/missing` |

### `environments[].offering.values`

| Key | Value |
| --- | --- |
| Meaning | The values this environment sets on the offering's parameters. |
| Runtime | `static-only` |
| Evidence | none: checked against the offering's closed parameter schema |
| Rule | block.Check: inside the offering's parameters |
| Outcomes | ParameterOutOfRange, ParameterNotDeclared, ParameterRequired and the other parameter codes |
| Limitations | an unresolved offering leaves them unchecked |
| Tests | unit: `pkg/validation/environment_offering_test.go:TestEnvironmentOfferingValuesChecked`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].offering.values/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/environments[].offering.values/invalid` |

### `policies`

| Key | Value |
| --- | --- |
| Meaning | Policies the contract itself must satisfy. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: array |
| Outcomes | PARSE_ERROR when not a list |
| Limitations | policies constrain the contract document, not the running service |
| Tests | unit: `pkg/contract/parse_test.go:TestParse_ValidFull_Policies`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/policies/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/policies/invalid` |

### `policies[]`

| Key | Value |
| --- | --- |
| Meaning | One policy source. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | cross-field: unique name; schema: exactly one of schema or ref |
| Outcomes | DUPLICATE_POLICY_NAME |
| Limitations | never evaluated at runtime |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidatePolicyNamesUnique_Duplicate`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/policies[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/policies[]/invalid` |

### `policies[].name`

| Key | Value |
| --- | --- |
| Meaning | Policy identifier. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: required; cross-field: unique |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | used to name the policy in findings |
| Tests | unit: `pkg/contract/contract_test.go:TestPolicy_NameField`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/policies[].name/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/policies[].name/invalid` |

### `policies[].schema`

| Key | Value |
| --- | --- |
| Meaning | JSON Schema in the bundle the contract must satisfy. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | policy layer: the raw contract is validated against it |
| Outcomes | POLICY_VIOLATION, FILE_NOT_FOUND, INVALID_POLICY_JSON, INVALID_POLICY_SCHEMA |
| Limitations | evaluated by pacto validate and by the operator before observation |
| Tests | unit: `pkg/validation/policy_test.go:TestEnforcePolicies_SinglePolicyViolated`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/policies[].schema/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/policies[].schema/invalid` |

### `policies[].ref`

| Key | Value |
| --- | --- |
| Meaning | Reference to a bundle whose policies apply. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | policy layer: resolved recursively with a resolver; without one it is reported, not enforced |
| Outcomes | INVALID_POLICY_REF, POLICY_REF_UNRESOLVED, POLICY_REF_CYCLE, POLICY_REF_NOT_ENFORCED (warning) |
| Limitations | the operator validates without a resolver, so a ref-based policy is only a warning there |
| Tests | unit: `pkg/validation/policy_test.go:TestResolvePoliciesWithResolver_Resolved`, `pkg/validation/crossfield_test.go:TestValidatePolicyFields_InvalidRef`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/policies[].ref/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/policies[].ref/invalid` |

### `policies[].target`

| Key | Value |
| --- | --- |
| Meaning | What the policy applies to; omitted means contract. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema enum |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | only one target exists and nothing reads the value |
| Tests | unit: `pkg/contract/contract_test.go:TestPolicy_Target`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/policies[].target/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/policies[].target/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `contract` | `static-only` | the policy validates the contract document | schema enum; the only value | no runtime outcome; only the static result below | not observed at runtime | unit: `pkg/contract/contract_test.go:TestPolicy_Target`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/policies[].target=contract` |

### `dependencies`

| Key | Value |
| --- | --- |
| Meaning | Services this service calls. |
| Runtime | `not-applicable` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: array |
| Outcomes | PARSE_ERROR when not a list |
| Limitations | the list is not claimed to be exhaustive; undeclared peers are drift warnings, not reported while any entry resolves to no Pacto target by ref or name (a local or non-OCI ref, or an unresolved OCI ref) |
| Tests | unit: `pkg/validation/evaluate_test.go:TestEvaluate_UndeclaredDependency`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies/invalid`; e2e: `tests/acceptance/kind/runtime-conformance.sh:dependency-undeclared` |

### `dependencies[]`

| Key | Value |
| --- | --- |
| Meaning | One dependency; required ones are runtime assertions. |
| Runtime | `verified` |
| Evidence | DependencyReachable from the provider Pacto's Service endpoints and, with the node agent, the latest TCP connect success and failure timestamps from the target pods to the provider, per peer address |
| Rule | a peer is positive when its latest success is within the staleness bound and not older than its latest failure, negative when its latest failure is within the bound and newer than its latest success; timestamps from before the pod started are ignored; any positive peer makes the dependency reachable, otherwise any negative peer is a windowed contradiction; zero ready provider endpoints beyond the window contradict; a kernel positive never overrides a Kubernetes negative (Insufficient); kernel silence never contradicts |
| Outcomes | Compliant; DEPENDENCY_UNREACHABLE (error, warning when optional); OBSERVATION_UNSUPPORTED when the provider is not a Pacto target; DEPENDENCY_UNDECLARED (warning) for reachable peers no entry names |
| Limitations | the provider must be a sibling Pacto target in the cluster; external services are Unsupported |
| Tests | unit: `pkg/validation/evaluate_test.go:TestEvaluate_ContradictionPerDimension`, `pkg/validation/evaluate_test.go:TestEvaluate_UndeclaredDependency`, `pkg/validation/crossfield_test.go:TestValidateDependencyNamesUnique_Duplicate`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[]/invalid`; e2e: `tests/acceptance/kind/runtime-conformance.sh:dependency-reachable-kernel`, `tests/acceptance/kind/runtime-conformance.sh:dependency-refused`, `tests/acceptance/kind/runtime-conformance.sh:dependency-undeclared` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `verified` | provider endpoints and, with the node agent, the latest connection success and failure | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `verified` | the kernel's latest connection success and failure to the bound host:port, ignoring timestamps from before the workload started; a reachable checked workload no entry names is DEPENDENCY_UNDECLARED, by the same suppression rule | `internal/runtimewatch/evalsink/sink_test.go:TestEvaluate_UndeclaredPeers`, `internal/runtimewatch/evalsink/sink_test.go:TestEvaluate_BindingStart`, `tests/acceptance/local/runtime-docker.sh:docker-dependency-reachable`, `tests/acceptance/local/runtime-docker.sh:docker-dependency-refused`, `tests/acceptance/local/runtime-docker.sh:docker-dependency-undeclared` |
| `pacto run` (one wrapped command) | `partial` | eBPF mode sees successes and failures; unprivileged mode never sees a failure, so it never confirms unreachable | `tests/acceptance/local/runtime-run.sh:run-ebpf-dependency-reachable`, `tests/acceptance/local/runtime-run.sh:run-ebpf-dependency-refused`, `tests/acceptance/local/runtime-run.sh:run-unprivileged-dependency-reachable`, `tests/acceptance/local/runtime-run.sh:run-unprivileged-dependency-refused` |

### `dependencies[].name`

| Key | Value |
| --- | --- |
| Meaning | Dependency identifier; subject of its evidence. |
| Runtime | `not-applicable` |
| Evidence | identity only; the runtime check lives on dependencies[] |
| Rule | schema: required before 2.5; 2.5 derives it from the last path segment of ref when absent; cross-field: unique, and present or derivable |
| Outcomes | SCHEMA_VIOLATION before 2.5, DEPENDENCY_NAME_REQUIRED with neither name nor ref, DUPLICATE_DEPENDENCY_NAME |
| Limitations | the provider is found by ref, not by name; a name derived from ref resolves only to a service published at that repository |
| Tests | unit: `pkg/contract/contract_test.go:TestDependency_NameField`, `pkg/contract/contract_test.go:TestDependencyNameFromRef`, `pkg/validation/crossfield_test.go:TestDependencyNameRequiredWithoutRef`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].name/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].name/from-ref`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].name/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].name/needs-2.5` |

### `dependencies[].ref`

| Key | Value |
| --- | --- |
| Meaning | Reference to the provider's contract bundle. |
| Runtime | `partial` |
| Evidence | resolution key: matched against sibling Pacto status.contract.resolvedRef to find the provider Service |
| Rule | a ref that matches no sibling cannot be observed |
| Outcomes | OBSERVATION_UNSUPPORTED when no sibling matches; INVALID_OCI_REF and TAG_NOT_DIGEST (warning) statically; from 2.5 a dependency by name may leave it out (VERSION_WITHOUT_REF beside a version); NEEDS_PACTO_2_5 for one under 2.1 to 2.4; DEPENDENCY_REF_REQUIRED when missing on a dependency that is neither external nor by name |
| Limitations | a ref without a scheme is a local path and gets no static check; a dependency by name resolves only in the consumer's domain, and the catalog closure cannot follow it (DEPENDENCY_BY_NAME) |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateDependencyRefs_InvalidOCI`, `pkg/validation/crossfield_test.go:TestValidateDependencyRefs_TagNotDigestWarning`, `pkg/validation/byname_test.go:TestRefLessDependencyValidIn25`, `pkg/validation/byname_test.go:TestRefLessDependencyWithVersionRefused`, `pkg/validation/byname_test.go:TestRefLessDependencyNeeds25`, `pkg/fleet/byname_test.go:TestRefLessDependencyResolvesByName`, `pkg/catalog/byname_test.go:TestCatalogByNameIsPartial`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].ref/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].ref/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].ref/by-name`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].ref/by-name-with-version`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].ref/by-name-needs-2.5`; e2e: `tests/acceptance/kind/runtime-conformance.sh:dependency-reachable-kernel` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `partial` | resolution key matched against sibling Pacto resolvedRef to find the provider Service | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `unverified` | the binding names the address; the ref is never resolved to a running provider | - |
| `pacto run` (one wrapped command) | `unverified` | --dep names the address; the ref is never resolved to a running provider | - |

### `dependencies[].required`

| Key | Value |
| --- | --- |
| Meaning | Whether the service cannot work without the provider. |
| Runtime | `partial` |
| Evidence | decides the severity axis of the dependency evidence |
| Rule | required: a gap is Unknown and a contradiction an error; optional: a gap is silent and a contradiction a warning |
| Outcomes | DEPENDENCY_UNREACHABLE or DEPENDENCY_VERSION_MISMATCH as warning when optional; SCHEMA_VIOLATION when omitted before 2.5, where absent means true |
| Limitations | none beyond the parent |
| Tests | unit: `pkg/validation/evaluate_test.go:TestEvaluate_OptionalDependency`, `pkg/validation/schema_binding_test.go:TestSchema_DependencyMissingRequired_Rejected`, `pkg/contract/contract_test.go:TestDependencyRequiredDefaultsTrue`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].required/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].required/absent-is-true`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].required/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].required/needs-2.5`; e2e: `tests/acceptance/kind/runtime-conformance.sh:dependency-optional-warning` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `partial` | sets the severity axis of the dependency evidence | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `partial` | sets the severity of a bound dependency's evidence; an unbound one is unsupported | `tests/acceptance/local/runtime-docker.sh:docker-dependency-refused` |
| `pacto run` (one wrapped command) | `partial` | sets the severity of a bound dependency's evidence; only eBPF mode confirms a failure | `tests/acceptance/local/runtime-run.sh:run-ebpf-dependency-refused` |

### `dependencies[].compatibility`

| Key | Value |
| --- | --- |
| Meaning | Semver range of provider versions this service accepts, or unknown when the versions that work are not known yet. |
| Runtime | `partial` |
| Evidence | DependencyObservation.Version: the provider Pacto's status.contract.version; when several targets match the ref, the only one inside the range is the target (none or several is Insufficient) |
| Rule | a version inside the range satisfies; outside contradicts; an unknown or non-semver version is unverified; compatibility unknown (pactoVersion 2.5) is valid and never counted as compatible, so it is always unverified |
| Outcomes | Compliant; DEPENDENCY_VERSION_MISMATCH (error, warning when optional); listed in evaluationCoverage.unverified otherwise; INVALID_COMPATIBILITY statically; NEEDS_PACTO_2_5 for unknown under 2.0 to 2.4; optional on a dependency by name, where an absent range reads unknown |
| Limitations | the provider's contract version is trusted as its deployed version; judged only when the dependency is Observed |
| Tests | unit: `pkg/validation/evaluate_test.go:TestEvaluate_DependencyCompatibilityFacet`, `pkg/validation/crossfield_test.go:TestValidateDependencyRefs_InvalidCompatibility`, `pkg/validation/crossfield_test.go:TestCompatibilityUnknownValid`, `pkg/validation/byname_test.go:TestRefLessDependencyInvalidRange`, `pkg/contract/contract_test.go:TestRefLessDependencyDefaultsToUnknown`, `pkg/validation/structural_test.go:TestNeeds25CompatibilityUnknown`, `pkg/validation/evaluate_test.go:TestVersionVerdictUnknownIsUnverified`, `integrations/kubernetes/internal/observer/regressions_test.go:TestDependency_VersionTieBreak`, `integrations/kubernetes/internal/observer/dependencies_test.go:TestDependencyCompatibilityUnknownIsUnverified`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].compatibility/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].compatibility/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].compatibility/unknown`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].compatibility/by-name`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].compatibility/needs-2.5`; e2e: `tests/acceptance/kind/runtime-conformance.sh:dependency-version-mismatch` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `partial` | the provider Pacto's deployed contract version | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `unverified` | no source off Kubernetes: no provider version is known, so the facet is listed in coverage.unverified | - |
| `pacto run` (one wrapped command) | `unverified` | no source off Kubernetes: no provider version is known, so the facet is listed in coverage.unverified | - |

### `dependencies[].external`

| Key | Value |
| --- | --- |
| Meaning | The dependency is not delivered by this Pacto system (it may still run in the same company). |
| Runtime | `static-only` |
| Evidence | none: it only changes expectations; Pacto does not expect to see it running and never moves it first |
| Rule | cross-field: a dependency without ref must be external with a version; pactoVersion 2.1 only |
| Outcomes | DEPENDENCY_REF_REQUIRED; NEEDS_PACTO_2_1 under 2.0 |
| Limitations | with a ref it is compared like any other dependency; reachability is still checked when bound |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateDependencyForm`, `pkg/graph/resolver_test.go:TestResolve_ExternalDependency`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].external/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].external/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].external/invalid-2.0` |

### `dependencies[].requires`

| Key | Value |
| --- | --- |
| Meaning | Behavior this service relies on from the provider interfaces. |
| Runtime | `static-only` |
| Evidence | none: checked against the provider contract |
| Rule | pacto validate reads the provider bundle of the dependency and checks each requirement against the named interface guarantees; pactoVersion 2.2 only |
| Outcomes | GUARANTEE_UNMET, an error on a required dependency and a warning on an optional one; GUARANTEE_UNVERIFIED, a warning, when the provider bundle cannot be read; NEEDS_PACTO_2_2 under 2.0 and 2.1 |
| Limitations | only direct dependencies are checked; pacto graph and pacto impact report the rest |
| Tests | unit: `internal/app/validate_guarantee_test.go:TestValidate_Guarantees`, `pkg/contract/guarantee_test.go:TestUnmet`, `pkg/validation/structural_test.go:TestNeeds22`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires/invalid-2.1` |

### `dependencies[].requires[]`

| Key | Value |
| --- | --- |
| Meaning | One requirement on one provider interface. |
| Runtime | `static-only` |
| Evidence | none: checked against the provider contract |
| Rule | pacto validate reads the provider bundle of the dependency and checks each requirement against the named interface guarantees |
| Outcomes | PARSE_ERROR when not an object; GUARANTEE_UNMET, an error on a required dependency and a warning on an optional one; GUARANTEE_UNVERIFIED, a warning, when the provider bundle cannot be read |
| Limitations | every unmet guarantee is reported at once |
| Tests | unit: `internal/app/validate_guarantee_test.go:TestValidate_Guarantees`, `pkg/contract/guarantee_test.go:TestUnmet`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[]/invalid` |

### `dependencies[].requires[].interface`

| Key | Value |
| --- | --- |
| Meaning | Name of the provider interface the requirement is about. |
| Runtime | `static-only` |
| Evidence | none: checked against the provider contract |
| Rule | schema: required; the provider must declare an interface with this name |
| Outcomes | GUARANTEE_UNMET when the provider declares none |
| Limitations | interface names are matched exactly |
| Tests | unit: `pkg/contract/guarantee_test.go:TestUnmet`, `pkg/validation/structural_test.go:TestValidateStructural_V22Guarantees`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].interface/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].interface/invalid` |

### `dependencies[].requires[].profile`

| Key | Value |
| --- | --- |
| Meaning | Requires: version of the guarantee vocabulary; omitted means 1. |
| Runtime | `static-only` |
| Evidence | none: checked against the provider contract |
| Rule | schema: enum; the provider must offer this value or a stronger one |
| Outcomes | SCHEMA_VIOLATION when unknown; GUARANTEE_UNMET when the provider offers less |
| Limitations | only 1 exists, so profiles are not compared yet |
| Tests | unit: `pkg/contract/guarantee_test.go:TestUnmet`, `pkg/validation/structural_test.go:TestValidateStructural_V22Guarantees`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].profile/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].profile/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `1` | `static-only` | the first guarantee vocabulary | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].profile=1` |

### `dependencies[].requires[].delivery`

| Key | Value |
| --- | --- |
| Meaning | Requires: what happens to an event when a delivery fails partway. |
| Runtime | `static-only` |
| Evidence | none: checked against the provider contract |
| Rule | schema: enum; the provider must offer this value or a stronger one |
| Outcomes | SCHEMA_VIOLATION when unknown; GUARANTEE_UNMET when the provider offers less |
| Limitations | the two values trade loss for duplicates, so neither satisfies the other |
| Tests | unit: `pkg/contract/guarantee_test.go:TestUnmet`, `pkg/validation/structural_test.go:TestValidateStructural_V22Guarantees`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].delivery/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].delivery/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `at-most-once` | `static-only` | requires that an event is never delivered twice | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].delivery/invalid` |
| `at-least-once` | `static-only` | requires that an event is never lost | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].delivery=at-least-once` |

### `dependencies[].requires[].ordering`

| Key | Value |
| --- | --- |
| Meaning | Requires: scope in which events arrive in the order sent; global also orders every key. |
| Runtime | `static-only` |
| Evidence | none: checked against the provider contract |
| Rule | schema: enum; the provider must offer this value or a stronger one |
| Outcomes | SCHEMA_VIOLATION when unknown; GUARANTEE_UNMET when the provider offers less |
| Limitations | per-key does not name the key |
| Tests | unit: `pkg/contract/guarantee_test.go:TestUnmet`, `pkg/validation/structural_test.go:TestValidateStructural_V22Guarantees`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].ordering/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].ordering/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `per-key` | `static-only` | requires events with the same key in order | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].ordering=per-key` |
| `global` | `static-only` | requires every event in order | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].ordering/invalid` |

### `dependencies[].requires[].dedupeWindow`

| Key | Value |
| --- | --- |
| Meaning | Requires: how long a repeated event is recognised and dropped; longer is stronger. |
| Runtime | `static-only` |
| Evidence | none: checked against the provider contract |
| Rule | schema: Go duration with ms, s, m or h units; the provider must offer this value or a stronger one |
| Outcomes | SCHEMA_VIOLATION when not a duration; GUARANTEE_UNMET when the provider offers less |
| Limitations | days are written in hours |
| Tests | unit: `pkg/contract/guarantee_test.go:TestUnmet`, `pkg/validation/structural_test.go:TestValidateStructural_V22Guarantees`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].dedupeWindow/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].dedupeWindow/invalid` |

### `dependencies[].requires[].retention`

| Key | Value |
| --- | --- |
| Meaning | Requires: how long an event stays available for replay; longer is stronger. |
| Runtime | `static-only` |
| Evidence | none: checked against the provider contract |
| Rule | schema: Go duration with ms, s, m or h units; the provider must offer this value or a stronger one |
| Outcomes | SCHEMA_VIOLATION when not a duration; GUARANTEE_UNMET when the provider offers less |
| Limitations | days are written in hours |
| Tests | unit: `pkg/contract/guarantee_test.go:TestUnmet`, `pkg/validation/structural_test.go:TestValidateStructural_V22Guarantees`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].retention/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].retention/invalid` |

### `dependencies[].requires[].idempotent`

| Key | Value |
| --- | --- |
| Meaning | Requires: repeating a call has the effect of making it once. |
| Runtime | `static-only` |
| Evidence | none: checked against the provider contract |
| Rule | schema: boolean; the provider must offer this value or a stronger one |
| Outcomes | SCHEMA_VIOLATION when not a boolean; GUARANTEE_UNMET when the provider offers less |
| Limitations | applies to every operation of the interface |
| Tests | unit: `pkg/contract/guarantee_test.go:TestUnmet`, `pkg/validation/structural_test.go:TestValidateStructural_V22Guarantees`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].idempotent/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].idempotent/invalid` |

### `dependencies[].requires[].timeout`

| Key | Value |
| --- | --- |
| Meaning | Requires: the longest a call takes to answer; shorter is stronger. |
| Runtime | `static-only` |
| Evidence | none: checked against the provider contract |
| Rule | schema: Go duration with ms, s, m or h units; the provider must offer this value or a stronger one |
| Outcomes | SCHEMA_VIOLATION when not a duration; GUARANTEE_UNMET when the provider offers less |
| Limitations | a declared latency budget that Pacto never measures |
| Tests | unit: `pkg/contract/guarantee_test.go:TestUnmet`, `pkg/validation/structural_test.go:TestValidateStructural_V22Guarantees`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].timeout/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].requires[].timeout/invalid` |

### `dependencies[].version`

| Key | Value |
| --- | --- |
| Meaning | Free-text version an external dependency with no ref runs against. |
| Runtime | `static-only` |
| Evidence | none: no contract to compare it with, so anything relying on it is Unknown |
| Rule | cross-field: required for an external dependency without ref, refused beside a ref; diff: any change is potentially breaking |
| Outcomes | EXTERNAL_VERSION_REQUIRED, VERSION_WITH_REF, COMPATIBILITY_WITHOUT_REF |
| Limitations | shown in the graph and in diffs only; compatibility can never be confirmed |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateDependencyForm`, `pkg/diff/dependency_test.go:TestDiffDependencies_External`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].version/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].version/invalid` |

### `dependencies[].identity`

| Key | Value |
| --- | --- |
| Meaning | Canonical identity of the external system a dependency with no ref calls, when its name is not a catalog alias; on a dependency with a ref, the SPIFFE ID the provider's workload presents (pactoVersion 2.6). |
| Runtime | `static-only` |
| Evidence | identity only; joins the fleet External node, and the dashboard shows a SPIFFE ID on the dependency |
| Rule | schema: identity pattern or a spiffe:// URI, pactoVersion 2.5 (spiffe:// 2.6); cross-field: an identity only on an external dependency with no ref, and it must parse as an identity (other-egress is reserved); a SPIFFE ID only on a dependency with a ref, as spiffe://<trust domain>/&lt;path&gt;; diff: any change is non-breaking |
| Outcomes | IDENTITY_WITHOUT_EXTERNAL, INVALID_EXTERNAL_IDENTITY, INVALID_WORKLOAD_IDENTITY, NEEDS_PACTO_2_5 before 2.5, NEEDS_PACTO_2_6 for a SPIFFE ID before 2.6 |
| Limitations | Pacto never observes the external system here; the identity only names the node consumers join |
| Tests | unit: `pkg/validation/crossfield_test.go:TestIdentityWithoutExternal`, `pkg/validation/crossfield_test.go:TestIdentityWithRef`, `pkg/validation/crossfield_test.go:TestIdentityInvalid`, `pkg/validation/crossfield_test.go:TestIdentityReserved`, `pkg/validation/crossfield_test.go:TestIdentityValid`, `pkg/validation/crossfield_test.go:TestWorkloadIdentity`, `pkg/validation/structural_test.go:TestIdentityNeeds25`, `pkg/diff/dependency_test.go:TestDiffDependencyIdentityNonBreaking`, `pkg/fleet/external_test.go:TestJoinIdentityOverridesAlias`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].identity/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].identity/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].identity/with-ref`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].identity/workload`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].identity/workload-without-ref`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].identity/needs-2.5` |

### `dependencies[].cidrs`

| Key | Value |
| --- | --- |
| Meaning | The address ranges an external dependency is reached at. |
| Runtime | `static-only` |
| Evidence | none: the NetworkPolicy Pacto renders from it is the plan's render, never a runtime fact |
| Rule | schema: unique CIDR strings, at least one; read only on an external dependency, where a default-deny environment allows egress to them (NoEgressTarget without them) |
| Outcomes | SCHEMA_VIOLATION, NoEgressTarget at plan time |
| Limitations | rendered only where the environment''s placement sets limits.defaultDeny |
| Tests | unit: `pkg/block/network_test.go:TestNetworkExternalEgress`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].cidrs/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].cidrs/invalid` |

### `dependencies[].cidrs[]`

| Key | Value |
| --- | --- |
| Meaning | One address range, such as 203.0.113.0/24. |
| Runtime | `static-only` |
| Evidence | none: the NetworkPolicy Pacto renders from it is the plan's render, never a runtime fact |
| Rule | schema: an address and a prefix length |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | rendered only where the environment''s placement sets limits.defaultDeny |
| Tests | unit: `pkg/block/network_test.go:TestNetworkExternalEgress`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].cidrs[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/dependencies[].cidrs[]/invalid` |

### `breaks`

| Key | Value |
| --- | --- |
| Meaning | Deliberate breaking changes this version announces to named consumers. |
| Runtime | `static-only` |
| Evidence | none: an announcement has no runtime counterpart |
| Rule | schema: non-empty list, pactoVersion 2.5; diff: every change is non-breaking |
| Outcomes | SCHEMA_VIOLATION, NEEDS_PACTO_2_5 |
| Limitations | what an announced break does to a gate is decided by the gate, not by validation |
| Tests | unit: `pkg/validation/structural_test.go:TestNeeds25Breaks`, `pkg/diff/breaks_test.go:TestDiffBreaksAddedRemoved`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/breaks/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/breaks/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/breaks/needs-2.5` |

### `breaks[]`

| Key | Value |
| --- | --- |
| Meaning | One announcement, naming the consumers it affects, why and until when. |
| Runtime | `static-only` |
| Evidence | none: an announcement has no runtime counterpart |
| Rule | schema: consumers and reason required, expires optional, nothing else; diff: keyed by its sorted consumers |
| Outcomes | SCHEMA_VIOLATION, PARSE_ERROR |
| Limitations | what an announced break does to a gate is decided by the gate, not by validation |
| Tests | unit: `pkg/diff/breaks_test.go:TestDiffBreaksKeyIgnoresConsumerOrder`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/breaks[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/breaks[]/invalid` |

### `breaks[].consumers`

| Key | Value |
| --- | --- |
| Meaning | The services the break affects, by service name. |
| Runtime | `static-only` |
| Evidence | none: identity only |
| Rule | schema: non-empty, unique; cross-field: a consumer appears in one entry at most and never names the service itself |
| Outcomes | SCHEMA_VIOLATION, DUPLICATE_BREAK_CONSUMER, BREAK_NAMES_SELF |
| Limitations | a consumer name is not checked against the fleet |
| Tests | unit: `pkg/validation/crossfield_test.go:TestBreaksDuplicateConsumer`, `pkg/validation/crossfield_test.go:TestBreaksNamesSelf`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/breaks[].consumers/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/breaks[].consumers/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/breaks[].consumers/duplicate`, `tests/integration/field_coverage_test.go:TestFieldCoverage/breaks[].consumers/self` |

### `breaks[].consumers[]`

| Key | Value |
| --- | --- |
| Meaning | One consumer, by service name. |
| Runtime | `static-only` |
| Evidence | none: identity only |
| Rule | schema: the service-name pattern |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | a consumer name is not checked against the fleet |
| Tests | unit: `pkg/validation/structural_test.go:TestNeeds25Breaks`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/breaks[].consumers[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/breaks[].consumers[]/invalid` |

### `breaks[].reason`

| Key | Value |
| --- | --- |
| Meaning | Why the break is needed and what the consumers change. |
| Runtime | `static-only` |
| Evidence | none: free text |
| Rule | schema: required non-empty string; diff: a changed reason is non-breaking |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | what an announced break does to a gate is decided by the gate, not by validation |
| Tests | unit: `pkg/diff/breaks_test.go:TestDiffBreaksReasonAndExpires`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/breaks[].reason/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/breaks[].reason/invalid` |

### `breaks[].expires`

| Key | Value |
| --- | --- |
| Meaning | Date the announcement stops applying. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | cross-field: canonical YYYY-MM-DD date (the schema format is not asserted); diff: non-breaking |
| Outcomes | INVALID_BREAK_EXPIRES |
| Limitations | what an announced break does to a gate is decided by the gate, not by validation |
| Tests | unit: `pkg/validation/crossfield_test.go:TestBreaksInvalidExpires`, `pkg/diff/breaks_test.go:TestDiffBreaksReasonAndExpires`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/breaks[].expires/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/breaks[].expires/invalid` |

### `state`

| Key | Value |
| --- | --- |
| Meaning | How the service holds state. |
| Runtime | `not-applicable` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: object with type, persistence and dataCriticality |
| Outcomes | PARSE_ERROR when not an object |
| Limitations | declaring it makes the operator produce a persistence observation |
| Tests | unit: `pkg/contract/parse_test.go:TestParse_ValidFull_State`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/state/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/state/invalid` |

### `state.type`

| Key | Value |
| --- | --- |
| Meaning | Statefulness of the service. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema enum; stateless forces ephemeral durability |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | no runtime signal distinguishes stateful from hybrid; durability and scope carry the checkable part |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateStatePersistenceInvariants_StatelessPersistent`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/state.type/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/state.type/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `stateless` | `static-only` | keeps no state between requests; durability must be ephemeral | schema enum (stateless also requires ephemeral durability) | no runtime outcome; only the static result below | not observed at runtime | unit: `pkg/validation/structural_test.go:TestStructural_V20RejectsBadEnumsAndRanges`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/state.type=stateless` |
| `stateful` | `static-only` | owns state that outlives a request | schema enum (stateless also requires ephemeral durability) | no runtime outcome; only the static result below | not observed at runtime | unit: `pkg/validation/structural_test.go:TestStructural_V20RejectsBadEnumsAndRanges`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/state.type=stateful` |
| `hybrid` | `static-only` | mixes stateless serving with some owned state | schema enum (stateless also requires ephemeral durability) | no runtime outcome; only the static result below | not observed at runtime | unit: `pkg/validation/structural_test.go:TestStructural_V20RejectsBadEnumsAndRanges`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/state.type=hybrid` |

### `state.persistence`

| Key | Value |
| --- | --- |
| Meaning | Where and how long state lives. |
| Runtime | `not-applicable` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: required object with scope and durability |
| Outcomes | SCHEMA_VIOLATION when missing |
| Limitations | container |
| Tests | unit: `pkg/contract/parse_test.go:TestParse_ValidFull_State`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/state.persistence/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/state.persistence/invalid` |

### `state.persistence.scope`

| Key | Value |
| --- | --- |
| Meaning | Whether state is private to a replica or shared between replicas. |
| Runtime | `partial` |
| Evidence | PersistenceObservation.Shared from the pod template: one writable PVC claim is shared when more than one pod runs at once (Deployment, ReplicaSet or StatefulSet replicas, Job parallelism); StatefulSet volumeClaimTemplates give each replica its own claim; a claim opened read-only or mounted read-only by every container is ignored |
| Rule | local is satisfied by not shared and contradicted by shared; shared is satisfied by shared; shared with per-replica storage and an unknown value are unverified |
| Outcomes | Compliant; PERSISTENCE_MISMATCH (error) at state.persistence.scope; listed in evaluationCoverage.unverified otherwise; SCHEMA_VIOLATION statically |
| Limitations | a shared store outside the cluster (managed database) is invisible; checked for ephemeral durability too, without asserting durability |
| Tests | unit: `pkg/validation/evaluate_test.go:TestEvaluate_PersistenceScopeFacet`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/state.persistence.scope/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/state.persistence.scope/invalid`; e2e: `tests/acceptance/kind/runtime-conformance.sh:persistence-scope` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `partial` | writable volume claims shared by more than one running pod | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `unverified` | no source off Kubernetes: no volume claims, so the facet is listed in coverage.unverified | - |
| `pacto run` (one wrapped command) | `unverified` | no source off Kubernetes: no volume claims, so the facet is listed in coverage.unverified | - |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `local` | `verified` | Each replica owns its state. | false satisfies; true contradicts | Compliant or PERSISTENCE_MISMATCH | no PVC gives no fact (unverified) | unit: `pkg/validation/evaluate_test.go:TestEvaluate_PersistenceScopeFacet`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/state.persistence.scope=local`; e2e: `tests/acceptance/kind/runtime-conformance.sh:persistence-scope` |
| `shared` | `partial` | Replicas share one state store. | true satisfies; false is unverified, never a violation | Compliant or unverified | the shared store may live outside the cluster | unit: `pkg/validation/evaluate_test.go:TestEvaluate_PersistenceScopeFacet`, `integrations/kubernetes/internal/observer/exposure_test.go:TestSharedClaim`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/state.persistence.scope=shared`; e2e: `tests/acceptance/kind/runtime-conformance.sh:persistence-scope` |

### `state.persistence.durability`

| Key | Value |
| --- | --- |
| Meaning | Whether state must survive a restart. |
| Runtime | `partial` |
| Evidence | PersistenceObservation.Durable from the workload's volumes (a PVC or a non-ephemeral volume) |
| Rule | persistent with no durable binding contradicts; ephemeral is never asserted |
| Outcomes | Compliant; PERSISTENCE_MISMATCH (error) at state.persistence.durability; Unknown codes when unobservable; SCHEMA_VIOLATION statically |
| Limitations | requires a workload target; a volume claim proves storage exists, not that the application writes to it |
| Tests | unit: `pkg/validation/evaluate_test.go:TestEvaluate_ContradictionPerDimension`, `pkg/validation/evaluate_test.go:TestEvaluate_EphemeralStateNeverAssertsDurability`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/state.persistence.durability/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/state.persistence.durability/invalid`; e2e: `tests/acceptance/kind/runtime-conformance.sh:persistence-durability` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `partial` | the workload's volumes | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `unverified` | no source off Kubernetes; persistent durability reads EVIDENCE_MISSING (Unknown) | - |
| `pacto run` (one wrapped command) | `unverified` | no source off Kubernetes; persistent durability reads EVIDENCE_MISSING (Unknown) | - |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `persistent` | `verified` | State must survive restarts and rescheduling. | a durable volume binding satisfies; none contradicts | Compliant or PERSISTENCE_MISMATCH (required assertion) | durability semantics of the storage class are not checked | unit: `pkg/validation/evaluate_test.go:TestEvaluate_ContradictionPerDimension`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/state.persistence.durability=persistent`; e2e: `tests/acceptance/kind/runtime-conformance.sh:persistence-durability` |
| `ephemeral` | `static-only` | State may be lost on restart. | never asserted: keeping a volume is not a contradiction | no durability finding; scope is still judged | nothing to observe | unit: `pkg/validation/evaluate_test.go:TestEvaluate_EphemeralStateNeverAssertsDurability`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/state.persistence.durability=ephemeral` |

### `state.dataCriticality`

| Key | Value |
| --- | --- |
| Meaning | Business impact of losing the data. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema enum, required |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | no runtime signal for criticality |
| Tests | unit: `pkg/validation/structural_test.go:TestStructural_V20RejectsBadEnumsAndRanges`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/state.dataCriticality/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/state.dataCriticality/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `low` | `static-only` | loss is an inconvenience | schema enum | no runtime outcome; only the static result below | not observed at runtime | unit: `pkg/validation/structural_test.go:TestStructural_V20RejectsBadEnumsAndRanges`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/state.dataCriticality=low` |
| `medium` | `static-only` | loss hurts but is recoverable | schema enum | no runtime outcome; only the static result below | not observed at runtime | unit: `pkg/validation/structural_test.go:TestStructural_V20RejectsBadEnumsAndRanges`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/state.dataCriticality=medium` |
| `high` | `static-only` | loss is a serious incident | schema enum | no runtime outcome; only the static result below | not observed at runtime | unit: `pkg/validation/structural_test.go:TestStructural_V20RejectsBadEnumsAndRanges`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/state.dataCriticality=high` |

### `workload`

| Key | Value |
| --- | --- |
| Meaning | Execution pattern of the workload. |
| Runtime | `verified` |
| Evidence | WorkloadObserved.Type mapped from the target workload kind (Deployment, StatefulSet, ReplicaSet to service; Job to job; CronJob to scheduled) |
| Rule | a different mapped type contradicts |
| Outcomes | Compliant; WORKLOAD_MISMATCH (error); Unknown codes when no workload target; SCHEMA_VIOLATION statically |
| Limitations | requires a workload reference on the Pacto CR |
| Tests | unit: `pkg/validation/evaluate_test.go:TestEvaluate_ContradictionPerDimension`, `pkg/contract/contract_test.go:TestWorkloadConstants`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/workload/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/workload/invalid`; e2e: `tests/acceptance/kind/runtime-conformance.sh:conforming-workload`, `tests/acceptance/kind/runtime-conformance.sh:workload-mismatch`, `tests/acceptance/kind/runtime-conformance.sh:workload-job`, `tests/acceptance/kind/runtime-conformance.sh:workload-scheduled` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `verified` | the target workload kind | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `unverified` | no source off Kubernetes; a declared workload reads EVIDENCE_MISSING (Unknown) | - |
| `pacto run` (one wrapped command) | `unverified` | no source off Kubernetes; a declared workload reads EVIDENCE_MISSING (Unknown) | - |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `service` | `verified` | Long-running server. | Deployment, StatefulSet or ReplicaSet satisfies | Compliant or WORKLOAD_MISMATCH | none | unit: `pkg/validation/evaluate_test.go:TestEvaluate_ContradictionPerDimension`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/workload=service`; e2e: `tests/acceptance/kind/runtime-conformance.sh:conforming-workload`, `tests/acceptance/kind/runtime-conformance.sh:workload-mismatch` |
| `job` | `verified` | Run-to-completion task. | Job satisfies | Compliant or WORKLOAD_MISMATCH | none | unit: `pkg/validation/evaluate_test.go:TestEvaluate_ContradictionPerDimension`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/workload=job`; e2e: `tests/acceptance/kind/runtime-conformance.sh:workload-job` |
| `scheduled` | `verified` | Task run on a schedule. | CronJob satisfies | Compliant or WORKLOAD_MISMATCH | none | unit: `pkg/validation/evaluate_test.go:TestEvaluate_ContradictionPerDimension`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/workload=scheduled`; e2e: `tests/acceptance/kind/runtime-conformance.sh:workload-scheduled` |

### `capabilities`

| Key | Value |
| --- | --- |
| Meaning | Operational capabilities the service offers. |
| Runtime | `not-applicable` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: array |
| Outcomes | PARSE_ERROR when not a list |
| Limitations | container |
| Tests | unit: `pkg/contract/parse_test.go:TestParse_ValidFull_Capabilities`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities/invalid` |

### `capabilities[]`

| Key | Value |
| --- | --- |
| Meaning | One capability; each is a required runtime assertion. |
| Runtime | `partial` |
| Evidence | CapabilityObserved from a health probe or a metrics scrape on the bound endpoint |
| Rule | an absent endpoint contradicts |
| Outcomes | Compliant; CAPABILITY_ABSENT (error); HEALTH_FAILING (unknown) when the health check answers and reports it is not healthy; OBSERVATION_UNSUPPORTED when unbound; extensions listed under coverage.unverified until a granted producer reports them; DUPLICATE_CAPABILITY statically |
| Limitations | extension capabilities have no built-in evaluator; a granted producer's report checks them |
| Tests | unit: `pkg/validation/evaluate_test.go:TestEvaluate_ContradictionPerDimension`, `pkg/validation/evaluate_health_test.go:TestEvaluateHealthFailingIsUnknown`, `pkg/validation/crossfield_test.go:TestValidateCapabilities_DuplicateStandard`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities[]/invalid`; e2e: `tests/acceptance/kind/runtime-conformance.sh:health-capability`, `tests/acceptance/kind/runtime-conformance.sh:health-failing`, `tests/acceptance/kind/runtime-conformance.sh:metrics-capability` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `partial` | health probe or metrics scrape on the bound endpoint; a 5xx or a failing readiness probe reports HEALTH_FAILING | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `partial` | health probe or metrics scrape at the target's host and bound port; a health 5xx reports HEALTH_FAILING; metrics has no reliable negative | `internal/runtimewatch/evalsink/sink_test.go:TestEvaluate_Compliant`, `internal/runtimewatch/evalsink/sink_test.go:TestEvaluate_NegativesAfterTheWindow`, `internal/runtimewatch/evalsink/sink_test.go:TestObserveHealth5xxFailing` |
| `pacto run` (one wrapped command) | `partial` | health probe or metrics scrape on --host at the bound port; a health 5xx reports HEALTH_FAILING; metrics has no reliable negative | `internal/runtimewatch/evalsink/sink_test.go:TestEvaluate_Compliant`, `internal/runtimewatch/evalsink/sink_test.go:TestObserveHealth5xxFailing`, `internal/cli/run_internal_test.go:TestRunCommand_Unprivileged` |

### `capabilities[].type`

| Key | Value |
| --- | --- |
| Meaning | Kind of capability. |
| Runtime | `partial` |
| Evidence | CapabilityObservation.Present |
| Rule | health and metrics are observed; an extension is checked by a granted producer's report |
| Outcomes | Compliant, CAPABILITY_ABSENT or Unknown codes; SCHEMA_VIOLATION statically |
| Limitations | metrics needs --enable-metrics-observation |
| Tests | unit: `pkg/validation/structural_test.go:TestStructural_V20CapabilityTypes`, `pkg/contract/contract_test.go:TestCapability_StandardTypes`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities[].type/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities[].type/invalid`; e2e: `tests/acceptance/kind/runtime-conformance.sh:health-capability`, `tests/acceptance/kind/runtime-conformance.sh:health-failing`, `tests/acceptance/kind/runtime-conformance.sh:metrics-capability` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `partial` | health: absence confirmed by a 404, a 5xx or a failing readiness probe reports HEALTH_FAILING; metrics: presence only | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `partial` | health: absence confirmed by a 404, a 5xx reports HEALTH_FAILING; metrics: presence only | `internal/runtimewatch/evalsink/sink_test.go:TestEvaluate_NegativesAfterTheWindow`, `internal/runtimewatch/evalsink/sink_test.go:TestEvaluate_InconclusiveProbes`, `internal/runtimewatch/evalsink/sink_test.go:TestObserveHealth5xxFailing`, `internal/runtimewatch/evalsink/sink_test.go:TestObserveHealth5xxClosesWindow` |
| `pacto run` (one wrapped command) | `partial` | health: absence confirmed by a 404, a 5xx reports HEALTH_FAILING; metrics: presence only | `internal/runtimewatch/evalsink/sink_test.go:TestEvaluate_NegativesAfterTheWindow`, `internal/runtimewatch/evalsink/sink_test.go:TestObserveHealth5xxFailing` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `health` | `verified` | A health endpoint. | tier A: an active probe of binding.path answers; tier B (probing off): an httpGet readiness probe on the bound port whose path equals binding.path, with ready endpoints. A 5xx other than 501, or that readiness probe with no ready endpoint, reports HEALTH_FAILING: the check answered and reports it is not healthy | Compliant, CAPABILITY_ABSENT, HEALTH_FAILING (compliance Unknown) or EVIDENCE_INSUFFICIENT | tier B infers health from the readiness probe instead of calling it | unit: `pkg/validation/evaluate_test.go:TestEvaluate_ContradictionPerDimension`, `pkg/validation/evaluate_health_test.go:TestEvaluateHealthFailingIsUnknown`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities[].type=health`; e2e: `tests/acceptance/kind/runtime-conformance.sh:health-capability`, `tests/acceptance/kind/runtime-conformance.sh:health-failing` |
| `metrics` | `partial` | A Prometheus metrics endpoint. | a scrape of the discovered endpoint (ServiceMonitor, PodMonitor, annotations, named port, then binding.path) returns metrics | Compliant, CAPABILITY_ABSENT or Unknown codes | only with --enable-metrics-observation; only the first metrics capability is observed | unit: `pkg/validation/evaluate_test.go:TestEvaluate_ContradictionPerDimension`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities[].type=metrics`; e2e: `tests/acceptance/kind/runtime-conformance.sh:metrics-capability` |
| `extension` | `static-only` | A namespaced, vendor-defined capability. | a producer the trust config grants the ref reports present or absent | listed under coverage.unverified as capabilities[ref=&lt;ref&gt;] until a granted producer reports it; Compliant when reported present; CAPABILITY_ABSENT (error) when reported absent; Unknown when the report is not Observed | Pacto has no built-in evaluator for an extension; without a granted producer's report a Compliant verdict says nothing about it, so read coverage.unverified | unit: `pkg/validation/evaluate_test.go:TestEvaluate_ExtensionCapability`, `pkg/validation/evaluate_test.go:TestEvaluateExtensionObservedTable`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities[].type=extension` |

### `capabilities[].ref`

| Key | Value |
| --- | --- |
| Meaning | Namespaced identifier of an extension capability. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: required for extension and forbidden otherwise; cross-field: domain-qualified |
| Outcomes | CAPABILITY_REF_INVALID, SCHEMA_VIOLATION |
| Limitations | identity only |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateCapabilities_Extension_InvalidRef`, `pkg/validation/evaluate_test.go:TestEvaluate_ExtensionIdentityByRef`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities[].ref/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities[].ref/invalid` |

### `capabilities[].binding`

| Key | Value |
| --- | --- |
| Meaning | Where the capability is served. |
| Runtime | `partial` |
| Evidence | decides whether the capability can be observed at all |
| Rule | health or metrics without a binding cannot be probed |
| Outcomes | OBSERVATION_UNSUPPORTED when missing; SCHEMA_VIOLATION on an extension |
| Limitations | none beyond the parent |
| Tests | unit: `pkg/validation/schema_binding_test.go:TestSchema_CapabilityBinding_UnboundHealthValid`, `pkg/validation/schema_binding_test.go:TestSchema_ExtensionWithBinding_Rejected`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities[].binding/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities[].binding/invalid`; e2e: `tests/acceptance/kind/runtime-conformance.sh:health-capability` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `partial` | decides whether the capability can be probed at all | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `partial` | an http binding on a bound interface is probed; anything else is unsupported | `internal/runtimewatch/evalsink/sink_test.go:TestEvaluate_UnprobeableCapabilities` |
| `pacto run` (one wrapped command) | `partial` | an http binding on a bound interface is probed; anything else is unsupported | `internal/runtimewatch/evalsink/sink_test.go:TestEvaluate_UnprobeableCapabilities` |

### `capabilities[].binding.type`

| Key | Value |
| --- | --- |
| Meaning | Transport of the capability endpoint. |
| Runtime | `partial` |
| Evidence | selects the probe; only http exists |
| Rule | http is probed |
| Outcomes | SCHEMA_VIOLATION for anything else |
| Limitations | no other transport can be observed |
| Tests | unit: `pkg/validation/schema_binding_test.go:TestSchema_CapabilityBinding_UnknownTransportRejected`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities[].binding.type/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities[].binding.type/invalid`; e2e: `tests/acceptance/kind/runtime-conformance.sh:health-capability` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `partial` | selects the probe; only http exists | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `partial` | selects the probe; only http exists | `internal/runtimewatch/evalsink/sink_test.go:TestEvaluate_UnprobeableCapabilities` |
| `pacto run` (one wrapped command) | `partial` | selects the probe; only http exists | `internal/runtimewatch/evalsink/sink_test.go:TestEvaluate_UnprobeableCapabilities` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `http` | `partial` | Plain HTTP endpoint. | probed over HTTP | observed through capabilities[].type | the only transport | unit: `pkg/validation/schema_binding_test.go:TestSchema_CapabilityBinding_Valid`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities[].binding.type=http`; e2e: `tests/acceptance/kind/runtime-conformance.sh:health-capability` |

### `capabilities[].binding.interface`

| Key | Value |
| --- | --- |
| Meaning | Declared interface that owns the endpoint. |
| Runtime | `partial` |
| Evidence | mapped through the interface binding to the Service port that is probed |
| Rule | an unbound interface cannot be probed |
| Outcomes | CAPABILITY_INTERFACE_UNKNOWN statically; OBSERVATION_UNSUPPORTED at runtime when the interface is unbound |
| Limitations | none beyond the interface binding |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateCapabilities_BindingInterfaceUnknown`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities[].binding.interface/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities[].binding.interface/invalid`; e2e: `tests/acceptance/kind/runtime-conformance.sh:health-capability` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `partial` | mapped through the interface binding to the probed Service port | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `partial` | mapped to the interface's bound port; an unbound interface leaves the capability unsupported | `internal/runtimewatch/evalsink/sink_test.go:TestEvaluate_UnprobeableCapabilities` |
| `pacto run` (one wrapped command) | `partial` | mapped to the interface's --bind port; an unbound interface leaves the capability unsupported | `internal/runtimewatch/evalsink/sink_test.go:TestEvaluate_UnprobeableCapabilities` |

### `capabilities[].binding.path`

| Key | Value |
| --- | --- |
| Meaning | Application path of the endpoint on its interface. |
| Runtime | `partial` |
| Evidence | tier A probes this path; tier B compares it with the readiness probe path; metrics falls back to it last |
| Rule | a tier B path that differs from the readiness probe path is insufficient, not a violation |
| Outcomes | CAPABILITY_PATH_INVALID statically (SSRF guard); EVIDENCE_INSUFFICIENT on a tier B path mismatch |
| Limitations | without probing, the path is only compared, never called |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateCapabilities_BindingPathInvalid`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities[].binding.path/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/capabilities[].binding.path/invalid`; e2e: `tests/acceptance/kind/runtime-conformance.sh:health-capability`, `tests/acceptance/kind/runtime-conformance.sh:metrics-capability` |

| Platform | Evidence | Why | Tests |
| --- | --- | --- | --- |
| Kubernetes (the operator with its node agent) | `partial` | probed directly, or compared with the readiness probe path | the e2e scenarios above |
| `pacto agent` (a Docker host or a server) | `partial` | probed directly at the bound port; there is no readiness probe to fall back on | `internal/runtimewatch/evalsink/sink_test.go:TestEvaluate_Compliant` |
| `pacto run` (one wrapped command) | `partial` | probed directly at the bound port; there is no readiness probe to fall back on | `internal/runtimewatch/evalsink/sink_test.go:TestEvaluate_Compliant` |

### `readiness`

| Key | Value |
| --- | --- |
| Meaning | Production-readiness self-assessment. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: object with expires and claims |
| Outcomes | PARSE_ERROR when not an object |
| Limitations | readiness claims are unverified attestations scored by pkg/readiness, never observed |
| Tests | unit: `pkg/contract/contract_test.go:TestContract_Readiness`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness/invalid` |

### `readiness.minScore`

| Key | Value |
| --- | --- |
| Meaning | Score the assessment must reach to pass the gate (default 100). |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: 0 to 100; gate: score >= minScore |
| Outcomes | SCHEMA_VIOLATION; gate result in pacto validate --readiness and the operator ReadinessSatisfied condition |
| Limitations | readiness claims are unverified attestations scored by pkg/readiness, never observed |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructuralRaw_V20_MinScoreOutOfRange`, `pkg/readiness/readiness_test.go:TestEvaluate_PassingGate`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.minScore/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.minScore/invalid` |

### `readiness.expires`

| Key | Value |
| --- | --- |
| Meaning | Date after which the assessment no longer counts. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | cross-field: canonical date (the schema format is not asserted) |
| Outcomes | INVALID_READINESS_EXPIRES; an expired assessment scores 0 |
| Limitations | readiness claims are unverified attestations scored by pkg/readiness, never observed |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateReadiness_InvalidExpires`, `pkg/readiness/readiness_test.go:TestEvaluate_Expired`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.expires/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.expires/invalid` |

### `readiness.partialCredit`

| Key | Value |
| --- | --- |
| Meaning | Credit a partial claim earns (default 0.5). |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: 0 to 1 |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | readiness claims are unverified attestations scored by pkg/readiness, never observed |
| Tests | unit: `pkg/readiness/readiness_test.go:TestEvaluate_CustomPartialCredit`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.partialCredit/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.partialCredit/invalid` |

### `readiness.history`

| Key | Value |
| --- | --- |
| Meaning | Revisions of the assessment. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: array |
| Outcomes | PARSE_ERROR when not a list |
| Limitations | display only |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateReadiness_AllRevisionFields`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.history/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.history/invalid` |

### `readiness.history[]`

| Key | Value |
| --- | --- |
| Meaning | One revision. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: object with date, version, author and description |
| Outcomes | PARSE_ERROR when not an object |
| Limitations | display only |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateReadiness_AllRevisionFields`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.history[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.history[]/invalid` |

### `readiness.history[].date`

| Key | Value |
| --- | --- |
| Meaning | Date of the revision. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: required; cross-field: non-blank canonical date |
| Outcomes | INVALID_READINESS_REVISION |
| Limitations | display only |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateReadiness_InvalidRevisionDate`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.history[].date/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.history[].date/invalid` |

### `readiness.history[].version`

| Key | Value |
| --- | --- |
| Meaning | Service version assessed. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: required; cross-field: non-blank |
| Outcomes | INVALID_READINESS_REVISION |
| Limitations | display only |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateReadiness_BlankRevisionFields`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.history[].version/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.history[].version/invalid` |

### `readiness.history[].author`

| Key | Value |
| --- | --- |
| Meaning | Who wrote the revision. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: required; cross-field: non-blank |
| Outcomes | INVALID_READINESS_REVISION |
| Limitations | display only |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateReadiness_BlankRevisionFields`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.history[].author/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.history[].author/invalid` |

### `readiness.history[].description`

| Key | Value |
| --- | --- |
| Meaning | What changed. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: required; cross-field: non-blank |
| Outcomes | INVALID_READINESS_REVISION |
| Limitations | display only |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateReadiness_BlankRevisionFields`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.history[].description/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.history[].description/invalid` |

### `readiness.claims`

| Key | Value |
| --- | --- |
| Meaning | Readiness claims. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: required, at least one |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | readiness claims are unverified attestations scored by pkg/readiness, never observed |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructuralRaw_V20_ReadinessEmptyClaims`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims/invalid` |

### `readiness.claims[]`

| Key | Value |
| --- | --- |
| Meaning | One claim. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | cross-field: unique id |
| Outcomes | DUPLICATE_READINESS_ID |
| Limitations | readiness claims are unverified attestations scored by pkg/readiness, never observed |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateReadiness_DuplicateClaimID`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[]/invalid` |

### `readiness.claims[].id`

| Key | Value |
| --- | --- |
| Meaning | Claim identifier. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema pattern; cross-field: unique |
| Outcomes | SCHEMA_VIOLATION, DUPLICATE_READINESS_ID |
| Limitations | readiness claims are unverified attestations scored by pkg/readiness, never observed |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructuralRaw_V20_ReadinessMissingID`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].id/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].id/invalid` |

### `readiness.claims[].type`

| Key | Value |
| --- | --- |
| Meaning | Kind of evidence the claim points at. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema enum |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the evidence is not fetched or checked against its type |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructuralRaw_V20_ReadinessInvalidType`, `pkg/contract/contract_test.go:TestEvidenceTypeConstants`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].type/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].type/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `url` | `static-only` | a web page | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].type=url` |
| `document` | `static-only` | a document in the repository or a wiki | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].type=document` |
| `ticket` | `static-only` | an issue tracker entry | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].type=ticket` |
| `report` | `static-only` | a generated report | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].type=report` |
| `artifact` | `static-only` | a build or scan artifact | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].type=artifact` |
| `identifier` | `static-only` | an external identifier | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].type=identifier` |
| `other` | `static-only` | anything else | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].type=other` |

### `readiness.claims[].category`

| Key | Value |
| --- | --- |
| Meaning | Area of readiness the claim covers. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema enum |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | used for grouping in the dashboard only |
| Tests | unit: `pkg/contract/contract_test.go:TestReadinessCategoryConstants`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].category/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].category/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `architecture` | `static-only` | readiness area: architecture | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].category=architecture` |
| `testing` | `static-only` | readiness area: testing | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].category=testing` |
| `code-quality` | `static-only` | readiness area: code-quality | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].category=code-quality` |
| `observability` | `static-only` | readiness area: observability | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].category=observability` |
| `security` | `static-only` | readiness area: security | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].category=security` |
| `documentation` | `static-only` | readiness area: documentation | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].category=documentation` |
| `infrastructure` | `static-only` | readiness area: infrastructure | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].category=infrastructure` |
| `ci-cd` | `static-only` | readiness area: ci-cd | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].category=ci-cd` |
| `deployment` | `static-only` | readiness area: deployment | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].category=deployment` |
| `resilience` | `static-only` | readiness area: resilience | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].category=resilience` |
| `backup-recovery` | `static-only` | readiness area: backup-recovery | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].category=backup-recovery` |
| `incident-response` | `static-only` | readiness area: incident-response | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].category=incident-response` |
| `compliance` | `static-only` | readiness area: compliance | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].category=compliance` |
| `other` | `static-only` | readiness area: other | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].category=other` |

### `readiness.claims[].status`

| Key | Value |
| --- | --- |
| Meaning | Self-reported state of the claim. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema enum; scored by pkg/readiness |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | readiness claims are unverified attestations scored by pkg/readiness, never observed |
| Tests | unit: `pkg/contract/contract_test.go:TestReadinessStatusConstants`, `pkg/readiness/readiness_test.go:TestEvaluate_ScoringWithStatuses`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].status/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].status/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `done` | `static-only` | earns its full weight | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].status=done` |
| `partial` | `static-only` | earns weight times partialCredit | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].status=partial` |
| `not-done` | `static-only` | earns nothing | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].status=not-done` |
| `deferred` | `static-only` | excluded from the score | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].status=deferred` |

### `readiness.claims[].evidence`

| Key | Value |
| --- | --- |
| Meaning | Pointer to the evidence for the claim. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | cross-field: non-blank |
| Outcomes | EMPTY_READINESS_EVIDENCE |
| Limitations | never dereferenced |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateReadiness_EmptyEvidence`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].evidence/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].evidence/invalid` |

### `readiness.claims[].weight`

| Key | Value |
| --- | --- |
| Meaning | Weight of the claim in the score. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: non-negative integer |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | readiness claims are unverified attestations scored by pkg/readiness, never observed |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructuralRaw_V20_BadReadinessWeight`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].weight/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].weight/invalid` |

### `readiness.claims[].description`

| Key | Value |
| --- | --- |
| Meaning | Human description of the claim. |
| Runtime | `static-only` |
| Evidence | none: the field has no runtime counterpart |
| Rule | cross-field: non-blank when present |
| Outcomes | EMPTY_READINESS_DESCRIPTION |
| Limitations | display only |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateReadiness_BlankDescription`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].description/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/readiness.claims[].description/invalid` |

### `publish`

| Key | Value |
| --- | --- |
| Meaning | What the service publishes, where each artifact goes and how it is built. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: object with bundle; pactoVersion 2.1 only |
| Outcomes | PARSE_ERROR when not a map; SCHEMA_VIOLATION under 2.0 |
| Limitations | read by pacto publish only |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish/invalid` |

### `publish.bundle`

| Key | Value |
| --- | --- |
| Meaning | The repository the contract bundle is published to. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: oci://host/path, no tag or digest |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the tag is always service.version |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.bundle/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.bundle/invalid` |

### `publish.deploy`

| Key | Value |
| --- | --- |
| Meaning | The manifests or chart artifact an applier deploys; tagged last. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | cross-field: names a manifests or chart artifact |
| Outcomes | PUBLISH_DEPLOY_NOT_MANIFESTS |
| Limitations | a chart is packaged as written, never rendered |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidatePublish`, `pkg/validation/crossfield_test.go:TestDeployMayNameAChart`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.deploy/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.deploy/invalid` |

### `publish.artifacts`

| Key | Value |
| --- | --- |
| Meaning | The artifacts published beside the contract, built in order. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: array |
| Outcomes | PARSE_ERROR when not a list |
| Limitations | none |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts/invalid` |

### `publish.artifacts[]`

| Key | Value |
| --- | --- |
| Meaning | One artifact. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | cross-field: names unique |
| Outcomes | DUPLICATE_PUBLISH_ARTIFACT |
| Limitations | none |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidatePublish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[]/invalid` |

### `publish.artifacts[].name`

| Key | Value |
| --- | --- |
| Meaning | The artifact name; later builds read its digest as PACTO_DIGEST_&lt;NAME&gt;. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: lower-case name |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | none |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].name/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].name/invalid` |

### `publish.artifacts[].type`

| Key | Value |
| --- | --- |
| Meaning | What the artifact is. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema enum |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | none |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].type/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].type/invalid` |

| Value | Runtime | Meaning | Rule | Outcomes | Limitations | Tests |
| --- | --- | --- | --- | --- | --- | --- |
| `image` | `static-only` | a container image, pushed from an OCI image layout | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].type=image` |
| `chart` | `static-only` | a Helm chart, published but never deployed | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].type=chart` |
| `manifests` | `static-only` | a directory of Kubernetes manifests, packaged as a Flux artifact | - | - | - | integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].type=manifests` |

### `publish.artifacts[].ref`

| Key | Value |
| --- | --- |
| Meaning | The repository the artifact is published to. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: oci://host/path, no tag or digest |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | the tag is always service.version |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].ref/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].ref/invalid` |

### `publish.artifacts[].build`

| Key | Value |
| --- | --- |
| Meaning | How the artifact is built: exactly one builder. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: exactly one of dockerfile or command; optional and deprecated in 2.5 |
| Outcomes | SCHEMA_VIOLATION, NEEDS_PACTO_2_5, PUBLISH_BUILD_DEPRECATED |
| Limitations | builders never push |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`, `pkg/validation/structural_test.go:TestBuildOptionalIn25Only`, `pkg/validation/crossfield_test.go:TestBuildDeprecatedWarning`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].build/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].build/invalid` |

### `publish.artifacts[].build.dockerfile`

| Key | Value |
| --- | --- |
| Meaning | Build an image with docker buildx into an OCI image layout. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | cross-field: images only |
| Outcomes | PUBLISH_DOCKERFILE_NOT_IMAGE |
| Limitations | needs docker buildx on the publishing host |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidatePublish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].build.dockerfile/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].build.dockerfile/invalid` |

### `publish.artifacts[].build.dockerfile.context`

| Key | Value |
| --- | --- |
| Meaning | The build context. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: non-empty string |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | relative to the contract directory |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].build.dockerfile.context/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].build.dockerfile.context/invalid` |

### `publish.artifacts[].build.dockerfile.file`

| Key | Value |
| --- | --- |
| Meaning | The Dockerfile. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: non-empty string |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | relative to the contract directory |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].build.dockerfile.file/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].build.dockerfile.file/invalid` |

### `publish.artifacts[].build.dockerfile.platforms`

| Key | Value |
| --- | --- |
| Meaning | The platforms to build. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: array |
| Outcomes | PARSE_ERROR when not a list |
| Limitations | defaults to the builder platform |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].build.dockerfile.platforms/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].build.dockerfile.platforms/invalid` |

### `publish.artifacts[].build.dockerfile.platforms[]`

| Key | Value |
| --- | --- |
| Meaning | One platform, such as linux/amd64. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: os/arch[/variant] |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | none |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].build.dockerfile.platforms[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].build.dockerfile.platforms[]/invalid` |

### `publish.artifacts[].build.command`

| Key | Value |
| --- | --- |
| Meaning | A command that writes the artifact to $PACTO_OUT. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: non-empty array |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | runs in the contract directory; Pacto never edits its output |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].build.command/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].build.command/invalid` |

### `publish.artifacts[].build.command[]`

| Key | Value |
| --- | --- |
| Meaning | One argument. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: non-empty string |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | not run through a shell |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].build.command[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].build.command[]/invalid` |

### `publish.artifacts[].sbom`

| Key | Value |
| --- | --- |
| Meaning | The SPDX or CycloneDX JSON file the build writes; Pacto attaches it as a referrer and signs it. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: a .spdx.json or .cdx.json path; cross-field: images only |
| Outcomes | PUBLISH_SBOM_NOT_IMAGE |
| Limitations | Pacto never makes the SBOM; publish refuses a missing file or one that is not the format its name says |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidatePublish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].sbom/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].sbom/invalid` |

### `publish.artifacts[].scan`

| Key | Value |
| --- | --- |
| Meaning | The scan result the build writes, attached and signed like the SBOM, or none to turn off SBOM generation and scanning. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: none, or a .json or .sarif path |
| Outcomes | SCHEMA_VIOLATION; ScanTooOld when the file was written before the build |
| Limitations | Pacto never scans; absent, publish runs a scanner on PATH and attaches nothing when none is there |
| Tests | unit: `pkg/publish/scan_test.go:TestScanNoneOptsOut`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].scan/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.artifacts[].scan/invalid` |

### `publish.sign`

| Key | Value |
| --- | --- |
| Meaning | How each published digest is signed, with sigstore-go. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: exactly one of keyless, key and kms |
| Outcomes | SCHEMA_VIOLATION; pacto publish refuses when omitted |
| Limitations | the signature is a Sigstore bundle referrer that cosign verify and Flux check |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.sign/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.sign/invalid` |

### `publish.sign.keyless`

| Key | Value |
| --- | --- |
| Meaning | Sign with the ambient OIDC identity. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: true only |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | needs identity and issuer, so Pacto can tell its own signature from anyone else's |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.sign.keyless/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.sign.keyless/invalid` |

### `publish.sign.identity`

| Key | Value |
| --- | --- |
| Meaning | The certificate identity keyless signing produces. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: non-empty string, required with keyless |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | matched exactly when Pacto verifies; Flux needs its own matchOIDCIdentity |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.sign.identity/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.sign.identity/invalid` |

### `publish.sign.issuer`

| Key | Value |
| --- | --- |
| Meaning | The OIDC issuer of the keyless identity. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: non-empty string, required with keyless |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | matched exactly when Pacto verifies |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.sign.issuer/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.sign.issuer/invalid` |

### `publish.sign.key`

| Key | Value |
| --- | --- |
| Meaning | A PEM private key file, such as a cosign key. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: non-empty string |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | relative to the contract directory; the password comes from COSIGN_PASSWORD |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.sign.key/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.sign.key/invalid` |

### `publish.sign.kms`

| Key | Value |
| --- | --- |
| Meaning | A KMS key URI. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: non-empty string |
| Outcomes | SCHEMA_VIOLATION |
| Limitations | awskms://, gcpkms://, azurekms:// or hashivault:// |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.sign.kms/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.sign.kms/invalid` |

### `publish.sign.transparencyLog`

| Key | Value |
| --- | --- |
| Meaning | Upload signatures to the transparency log. |
| Runtime | `static-only` |
| Evidence | none: pacto publish reads it; nothing at runtime does |
| Rule | schema: boolean |
| Outcomes | PARSE_ERROR when not a boolean |
| Limitations | false is for private registries; keyless signing needs the log |
| Tests | unit: `pkg/validation/structural_test.go:TestValidateStructural_V21Publish`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.sign.transparencyLog/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/publish.sign.transparencyLog/invalid` |

### `checks`

| Key | Value |
| --- | --- |
| Meaning | Test or eval suites shipped with the version; a delivery gate hands one to a runner. |
| Runtime | `static-only` |
| Evidence | none: a suite gate in delivery asks a runner to run a suite, bound to its sha256 |
| Rule | schema: non-empty list; pactoVersion 2.1 only |
| Outcomes | PARSE_ERROR when not a list; NEEDS_PACTO_2_1 under 2.0 |
| Limitations | Pacto never reads a suite; its format is the runner's |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateChecks`, `pkg/diff/checks_test.go:TestDiffChecks`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/checks/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/checks/invalid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/checks/invalid-2.0` |

### `checks[]`

| Key | Value |
| --- | --- |
| Meaning | One suite, by name and file. |
| Runtime | `static-only` |
| Evidence | none: a suite gate runs it by name |
| Rule | schema: name and file, nothing else; cross-field: names are unique; diff: added is non-breaking, removed or changed is potentially breaking |
| Outcomes | SCHEMA_VIOLATION, DUPLICATE_CHECK_NAME |
| Limitations | the diff cannot tell a stricter suite from a weaker one |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateChecks`, `pkg/diff/checks_test.go:TestDiffChecksSuiteContent`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/checks[]/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/checks[]/invalid` |

### `checks[].name`

| Key | Value |
| --- | --- |
| Meaning | The suite's name; a delivery gate names it to run it. |
| Runtime | `static-only` |
| Evidence | none: identity only |
| Rule | schema: required non-empty string; cross-field: unique |
| Outcomes | SCHEMA_VIOLATION, DUPLICATE_CHECK_NAME |
| Limitations | none |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateChecks`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/checks[].name/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/checks[].name/invalid` |

### `checks[].file`

| Key | Value |
| --- | --- |
| Meaning | The suite's file in the bundle; a runner reads it, Pacto only hashes it. |
| Runtime | `static-only` |
| Evidence | none: the suite gate sends its path and sha256 and accepts only a verdict about that digest |
| Rule | cross-field: file exists in the bundle |
| Outcomes | FILE_NOT_FOUND |
| Limitations | the file's format is the runner's |
| Tests | unit: `pkg/validation/crossfield_test.go:TestValidateChecks`, `pkg/delivery/eval_test.go:TestEvalSuiteBinding`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/checks[].file/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/checks[].file/invalid` |

### `metadata`

| Key | Value |
| --- | --- |
| Meaning | Free-form key/value annotations. |
| Runtime | `not-applicable` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: object |
| Outcomes | PARSE_ERROR when not a map |
| Limitations | open object; displayed, never checked |
| Tests | unit: `pkg/contract/parse_test.go:TestParse_OptionalFields`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/metadata/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/metadata/invalid` |

### `extensions`

| Key | Value |
| --- | --- |
| Meaning | Free-form vendor extension data. |
| Runtime | `not-applicable` |
| Evidence | none: the field has no runtime counterpart |
| Rule | schema: object |
| Outcomes | PARSE_ERROR when not a map |
| Limitations | open object; no Pacto code reads it |
| Tests | unit: `pkg/contract/parse_test.go:TestParse_OptionalFields`; integration: `tests/integration/field_coverage_test.go:TestFieldCoverage/extensions/valid`, `tests/integration/field_coverage_test.go:TestFieldCoverage/extensions/invalid` |
