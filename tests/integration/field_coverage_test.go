//go:build integration

package integration

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestFieldCoverage is the static half of the field coverage inventory
// (pkg/validation/schema/field-coverage.yaml): every schema path gets one valid and
// one invalid contract run through `pacto validate`, and every enum value one valid
// run. An invalid run asserts the exact finding code, so a path whose check moves
// layer (schema to cross-field) shows up here. A field with no static check beyond
// its shape still gets a valid run proving it round-trips without breaking
// validation. Each case starts from fieldCoverageBase, which declares every field.
func TestFieldCoverage(t *testing.T) {
	for _, tc := range fieldCoverageCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			doc := fieldCoverageDoc(t)
			for _, m := range tc.ops {
				applyOp(t, doc, m)
			}
			out := validateDoc(t, doc, tc.resolver)
			if tc.code == "" {
				if !out.Valid {
					t.Fatalf("want valid, got errors %+v", out.Errors)
				}
				return
			}
			if tc.warning {
				if !out.Valid || !hasFindingCode(out.Warnings, tc.code) {
					t.Fatalf("want valid with warning %s, got valid=%v warnings=%+v errors=%+v", tc.code, out.Valid, out.Warnings, out.Errors)
				}
				return
			}
			if out.Valid || !hasFindingCode(out.Errors, tc.code) {
				t.Fatalf("want error %s, got valid=%v errors=%+v", tc.code, out.Valid, out.Errors)
			}
		})
	}
}

type fcCase struct {
	name    string
	ops     []fcOp
	code    string // "" = must validate cleanly
	warning bool   // code is expected as a warning on a valid contract
	// resolver runs the CLI with a bundle store, which is what lets it resolve policy refs.
	resolver bool
}

// fcOp sets path (dotted, numeric segments index arrays) to value, or deletes it when del is set.
type fcOp struct {
	path  string
	value any
	del   bool
}

func set(path string, v any) fcOp { return fcOp{path: path, value: v} }
func del(path string) fcOp        { return fcOp{path: path, del: true} }

func valid(name string, ops ...fcOp) fcCase { return fcCase{name: name, ops: ops} }
func invalid(name, code string, ops ...fcOp) fcCase {
	return fcCase{name: name, ops: ops, code: code}
}

// resolved is c run with a bundle store, so a local ref resolves.
func resolved(c fcCase) fcCase { c.resolver = true; return c }

func warns(name, code string, ops ...fcOp) fcCase {
	return fcCase{name: name, ops: ops, code: code, warning: true}
}

// A value of the wrong YAML shape fails decoding into the contract model before the schema runs, so it
// reports PARSE_ERROR; a well-shaped value the schema rejects reports SCHEMA_VIOLATION.
const (
	schemaViolation = "SCHEMA_VIOLATION"
	parseError      = "PARSE_ERROR"
	needs21         = "NEEDS_PACTO_2_1" // a 2.1-only part in a 2.0 contract
	needs22         = "NEEDS_PACTO_2_2" // a 2.2-only part in a 2.0 or 2.1 contract
	needs23         = "NEEDS_PACTO_2_3" // a 2.3-only part in an older contract
	needs24         = "NEEDS_PACTO_2_4" // a 2.4-only part in an older contract
	needs25         = "NEEDS_PACTO_2_5" // a 2.5-only part in an older contract
	unmet           = "GUARANTEE_UNMET" // a requirement the provider bundle does not meet
	needs26         = "NEEDS_PACTO_2_6" // a 2.6-only part in an older contract
	invalidIface    = "InterfaceInvalid"
	taxonomy        = "InterfaceTaxonomyUnknown"
)

var fieldCoverageCases = []fcCase{
	valid("pactoVersion/valid"),
	invalid("pactoVersion/invalid", parseError, set("pactoVersion", "1.0"), del("service.template"), del("service.origin")),
	valid("pactoVersion=2.5", set("pactoVersion", "2.5"), del("service.template.ladder"), del("service.template.skeletons"), del("service.origin.skeleton"), del("publish.artifacts.3.scan")),
	valid("pactoVersion=2.4", set("pactoVersion", "2.4"), del("interfaces.0.port"), del("breaks"), del("service.template.ladder"), del("service.template.skeletons"), del("service.origin.skeleton"), del("publish.artifacts.3.scan")),
	valid("pactoVersion/absent-is-current", del("pactoVersion")),
	valid("pactoVersion=2.3", set("pactoVersion", "2.3"), del("interfaces.0.port"), del("breaks"), del("environments.0.lifetime"), del("environments.0.expires"), del("environments.0.owner"), del("service.template"), del("service.origin"), del("service.lifecycle"), del("service.domain"), del("service.offering"), del("service.summary"), del("publish.artifacts.3.scan")),
	valid("pactoVersion=2.2", set("pactoVersion", "2.2"), del("interfaces.0.port"), del("breaks"), del("service.template"), del("service.origin"), del("service.lifecycle"), del("service.domain"), del("service.offering"), del("service.summary"), del("environments"), del("publish.artifacts.3.scan")),
	valid("pactoVersion=2.1", set("pactoVersion", "2.1"), del("interfaces.0.port"), del("breaks"), del("service.template"), del("service.origin"), del("service.lifecycle"), del("service.domain"), del("service.offering"), del("service.summary"), del("environments"), del("environments"), del("interfaces.0.lifecycle"), del("interfaces.0.guarantees"), del("interfaces.0.compatibilityEpoch"), del("dependencies.1.requires"), del("publish.artifacts.3.scan")),
	valid("pactoVersion=2.0", set("pactoVersion", "2.0"), del("interfaces.0.port"), del("breaks"), del("service.template"), del("service.origin"), del("service.lifecycle"), del("service.domain"), del("service.offering"), del("service.summary"), del("environments"), del("publish"), del("checks"), del("interfaces.0.lifecycle"), del("interfaces.0.guarantees"), del("interfaces.0.compatibilityEpoch"), del("dependencies.1.requires")),

	valid("service/valid"),
	invalid("service/invalid", parseError, set("service", "orders")),
	valid("service/absent", del("service"), del("policies")), // the base policy requires a service
	valid("service.name/valid", set("service.name", "orders-v2")),
	invalid("service.name/invalid", schemaViolation, set("service.name", "Orders_Service")),
	invalid("service.name/needs-2.5", schemaViolation, set("pactoVersion", "2.4"), del("service.template.ladder"), del("service.template.skeletons"), del("service.origin.skeleton"), del("interfaces.0.port"), del("breaks"), del("service.name")), // only 2.5 may leave it out
	valid("service.version/valid", set("service.version", "2.3.4-rc.1")),
	invalid("service.version/invalid", "INVALID_SEMVER", set("service.version", "abc")),
	invalid("service.version/needs-2.5", schemaViolation, set("pactoVersion", "2.4"), del("service.template.ladder"), del("service.template.skeletons"), del("service.origin.skeleton"), del("interfaces.0.port"), del("breaks"), del("service.version")), // only 2.5 may leave it out
	valid("service.domain/valid", set("service.domain", "payments")),
	invalid("service.domain/invalid", schemaViolation, set("service.domain", "Pay Ments")),
	invalid("service.domain/needs-2.4", needs24, set("pactoVersion", "2.3"), del("interfaces.0.port"), del("breaks"), del("environments.0.lifetime"), del("environments.0.expires"), del("environments.0.owner"), del("service.template"), del("service.origin"), del("service.lifecycle"), del("service.offering"), del("service.summary")),
	valid("service.offering/valid", set("service.offering", "postgresql")),
	invalid("service.offering/invalid", schemaViolation, set("service.offering", "Shared Config")),
	invalid("service.offering/needs-2.4", needs24, set("pactoVersion", "2.3"), del("interfaces.0.port"), del("breaks"), del("environments.0.lifetime"), del("environments.0.expires"), del("environments.0.owner"), del("service.template"), del("service.origin"), del("service.lifecycle"), del("service.domain"), del("service.summary")),
	valid("service.summary/valid", set("service.summary", "Primary database for the storefront")),
	invalid("service.summary/invalid", schemaViolation, set("service.summary", "line\nbreak")),
	invalid("service.summary/needs-2.4", needs24, set("pactoVersion", "2.3"), del("interfaces.0.port"), del("breaks"), del("environments.0.lifetime"), del("environments.0.expires"), del("environments.0.owner"), del("service.template"), del("service.origin"), del("service.lifecycle"), del("service.domain"), del("service.offering")),
	valid("service.lifecycle/valid", del("service.lifecycle.sunset"), del("service.lifecycle.successor")),
	invalid("service.lifecycle/invalid", "INVALID_SERVICE_LIFECYCLE", set("service.lifecycle.sunset", "2025-01-01")),
	invalid("service.lifecycle/needs-2.4", needs24, set("pactoVersion", "2.3"), del("interfaces.0.port"), del("breaks"), del("environments.0.lifetime"), del("environments.0.expires"), del("environments.0.owner"), del("service.template"), del("service.origin"), del("service.domain"), del("service.offering"), del("service.summary")),
	valid("service.lifecycle.deprecated/valid", set("service.lifecycle.deprecated", "2026-06-30")),
	invalid("service.lifecycle.deprecated/invalid", "INVALID_SERVICE_LIFECYCLE", set("service.lifecycle.deprecated", "2026-13-01")),
	valid("service.lifecycle.sunset/valid", del("service.lifecycle.sunset")),
	invalid("service.lifecycle.sunset/invalid", "INVALID_SERVICE_LIFECYCLE", set("service.lifecycle.sunset", "July")),
	valid("service.lifecycle.successor/valid", set("service.lifecycle.successor", "oci://ghcr.io/acme/orders-v2:2.0.0")),
	invalid("service.lifecycle.successor/invalid", "SERVICE_SUCCESSOR_INVALID", set("service.lifecycle.successor", "orders-v2")),
	valid("service.template/valid", set("service.template", map[string]any{})),
	invalid("service.template/invalid", parseError, set("service.template", "x")),
	invalid("service.template/needs-2.4", needs24, set("pactoVersion", "2.3"), del("interfaces.0.port"), del("breaks"), del("environments.0.lifetime"), del("environments.0.expires"), del("environments.0.owner"), del("service.origin"), del("service.lifecycle"), del("service.domain"), del("service.offering"), del("service.summary")),
	valid("service.template.plugins/valid", set("service.template.plugins", manyPlugins(32))),
	invalid("service.template.plugins/invalid", schemaViolation, set("service.template.plugins", []any{})),
	invalid("service.template.plugins/invalid-max", schemaViolation, set("service.template.plugins", manyPlugins(33))),
	valid("service.template.plugins[]/valid", del("service.template.plugins.0.description")),
	invalid("service.template.plugins[]/invalid", parseError, set("service.template.plugins.0", "dockerfile")),
	valid("service.template.plugins[].name/valid", set("service.template.plugins.0.name", "go-dockerfile")),
	invalid("service.template.plugins[].name/invalid", schemaViolation, set("service.template.plugins.0.name", "Docker File")),
	invalid("service.template.plugins[].name/duplicate", "DUPLICATE_TEMPLATE_PLUGIN", set("service.template.plugins.1.name", "dockerfile")),
	valid("service.template.plugins[].description/valid", set("service.template.plugins.0.description", "A Dockerfile")),
	invalid("service.template.plugins[].description/invalid", schemaViolation, set("service.template.plugins.0.description", "a\nb")),
	valid("service.template.plugins[].options/valid", set("service.template.plugins.1.options.lint", "strict")),
	invalid("service.template.plugins[].options/invalid", parseError, set("service.template.plugins.1.options.go-version", map[string]any{"major": "1"})),
	valid("service.template.ladder/valid", set("service.template.ladder", "data")),
	invalid("service.template.ladder/invalid", schemaViolation, set("service.template.ladder", "Data Ladder")),
	valid("service.template.skeletons/valid", set("service.template.skeletons", []any{map[string]any{"id": "go", "ref": "skeletons/go"}})),
	invalid("service.template.skeletons/invalid", schemaViolation, set("service.template.skeletons", []any{})),
	valid("service.template.skeletons[]/valid", del("service.template.skeletons.0.name")),
	invalid("service.template.skeletons[]/invalid", parseError, set("service.template.skeletons.0", "go")),
	valid("service.template.skeletons[].id/valid", set("service.template.skeletons.0.id", "golang")),
	invalid("service.template.skeletons[].id/invalid", schemaViolation, set("service.template.skeletons.0.id", "Go Lang")),
	invalid("service.template.skeletons[].id/duplicate", "DUPLICATE_TEMPLATE_SKELETON", set("service.template.skeletons.1.id", "go")),
	valid("service.template.skeletons[].name/valid", set("service.template.skeletons.1.name", "C#")),
	invalid("service.template.skeletons[].name/invalid", schemaViolation, set("service.template.skeletons.0.name", "a\nb")),
	valid("service.template.skeletons[].ref/valid", set("service.template.skeletons.1.ref", "https://git.example/acme/py#"+strings.Repeat("a", 40))),
	invalid("service.template.skeletons[].ref/invalid", schemaViolation, set("service.template.skeletons.1.ref", "oci://ghcr.io/acme/skeletons/python:1.0.0")),
	valid("service.origin/valid", set("service.origin.ref", "oci://ghcr.io/acme/paths/http-service:1.1.0")),
	invalid("service.origin/invalid", schemaViolation, del("service.origin.digest")),
	invalid("service.origin/needs-2.4", needs24, set("pactoVersion", "2.3"), del("interfaces.0.port"), del("breaks"), del("environments.0.lifetime"), del("environments.0.expires"), del("environments.0.owner"), del("service.template"), del("service.lifecycle"), del("service.domain"), del("service.offering"), del("service.summary")),
	valid("service.origin.ref/valid", set("service.origin.ref", "../paths/http-service")),
	invalid("service.origin.ref/invalid", "INVALID_ORIGIN_REF", set("service.origin.ref", "https://x/y")),
	invalid("service.origin.ref/invalid-empty-oci", "INVALID_ORIGIN_REF", set("service.origin.ref", "oci://")),
	valid("service.origin.skeleton/valid", set("service.origin.skeleton", "dotnet")),
	invalid("service.origin.skeleton/invalid", schemaViolation, set("service.origin.skeleton", ".NET")),
	valid("service.origin.digest/valid", set("service.origin.digest", "sha256:"+strings.Repeat("b", 64))),
	invalid("service.origin.digest/invalid", schemaViolation, set("service.origin.digest", "sha256:abc")),
	valid("service.owner/valid", del("service.owner")),
	invalid("service.owner/invalid", schemaViolation, set("service.owner", map[string]any{})),
	valid("service.owner.team/valid", del("service.owner.dri")),
	invalid("service.owner.team/invalid", schemaViolation, set("service.owner.team", "pay ments")),
	valid("service.owner.dri/valid", del("service.owner.team")),
	invalid("service.owner.dri/invalid", schemaViolation, set("service.owner.dri", "alice smith")),
	valid("service.owner.contacts/valid", del("service.owner.contacts")),
	invalid("service.owner.contacts/invalid", parseError, set("service.owner.contacts", "team@example.com")),
	valid("service.owner.contacts[]/valid"),
	invalid("service.owner.contacts[]/invalid", parseError, set("service.owner.contacts.0", "team@example.com")),
	valid("service.owner.contacts[].type/valid"),
	invalid("service.owner.contacts[].type/invalid", schemaViolation, set("service.owner.contacts.0.type", "fax")),
	valid("service.owner.contacts[].type=email", set("service.owner.contacts.0.type", "email")),
	valid("service.owner.contacts[].type=url", set("service.owner.contacts.0.type", "url")),
	valid("service.owner.contacts[].type=group", set("service.owner.contacts.0.type", "group")),
	valid("service.owner.contacts[].type=oncall", set("service.owner.contacts.0.type", "oncall")),
	valid("service.owner.contacts[].type=chat", set("service.owner.contacts.0.type", "chat")),
	valid("service.owner.contacts[].type=other", set("service.owner.contacts.0.type", "other")),
	valid("service.owner.contacts[].value/valid", set("service.owner.contacts.0.value", "oncall@example.com")),
	invalid("service.owner.contacts[].value/invalid", schemaViolation, del("service.owner.contacts.0.value")),
	valid("service.owner.contacts[].purpose/valid", del("service.owner.contacts.0.purpose")),
	invalid("service.owner.contacts[].purpose/invalid", schemaViolation, set("service.owner.contacts.0.purpose", "billing")),
	valid("service.owner.contacts[].purpose=ownership", set("service.owner.contacts.0.purpose", "ownership")),
	valid("service.owner.contacts[].purpose=support", set("service.owner.contacts.0.purpose", "support")),
	valid("service.owner.contacts[].purpose=escalation", set("service.owner.contacts.0.purpose", "escalation")),
	valid("service.owner.contacts[].purpose=oncall", set("service.owner.contacts.0.purpose", "oncall")),
	valid("service.owner.contacts[].purpose=notifications", set("service.owner.contacts.0.purpose", "notifications")),

	valid("interfaces/valid"),
	invalid("interfaces/invalid", parseError, set("interfaces", "api")),
	valid("interfaces[]/valid"),
	invalid("interfaces[]/invalid", "DUPLICATE_INTERFACE_NAME", set("interfaces.1", map[string]any{"name": "api", "type": "openapi", "ref": "interfaces/openapi.yaml"})),
	valid("interfaces[].name/valid", set("interfaces.0.name", "api"), set("capabilities.0.binding.interface", "api")),
	invalid("interfaces[].name/invalid", schemaViolation, del("interfaces.0.name")),
	valid("interfaces[].type/valid"),
	invalid("interfaces[].type/invalid", schemaViolation, set("interfaces.0.type", "soap")),
	valid("interfaces[].type=openapi", set("interfaces.0.type", "openapi")),
	valid("interfaces[].type=asyncapi", set("interfaces.0.type", "asyncapi"), set("interfaces.0.ref", "interfaces/asyncapi.yaml")),
	valid("interfaces[].type=grpc", set("interfaces.0.type", "grpc"), set("interfaces.0.ref", "interfaces/orders.proto")),
	valid("interfaces[].type=mcp", set("interfaces.0.type", "mcp"), set("interfaces.0.ref", "interfaces/tools.json")),
	invalid("interfaces[].type=mcp/no-tools", "INVALID_MCP_TOOLS", set("interfaces.0.type", "mcp")),
	invalid("interfaces[].type=mcp/invalid-2.0", needs21, set("pactoVersion", "2.0"), del("interfaces.0.port"), del("breaks"), del("service.template"), del("service.origin"), del("service.lifecycle"), del("service.domain"), del("service.offering"), del("service.summary"), del("publish"), del("checks"),
		set("interfaces.0.type", "mcp"), set("interfaces.0.ref", "interfaces/tools.json")),
	valid("interfaces[].ref/valid", set("interfaces.0.ref", "interfaces/asyncapi.yaml")),
	invalid("interfaces[].ref/invalid", "FILE_NOT_FOUND", set("interfaces.0.ref", "interfaces/missing.yaml")),
	valid("interfaces[].guarantees/valid", del("interfaces.0.guarantees")),
	invalid("interfaces[].guarantees/invalid", parseError, set("interfaces.0.guarantees.latency", "1s")),
	invalid("interfaces[].guarantees/invalid-2.1", needs22, set("pactoVersion", "2.1"), del("interfaces.0.port"), del("breaks"), del("service.template"), del("service.origin"), del("service.lifecycle"), del("service.domain"), del("service.offering"), del("service.summary"), del("environments"), del("interfaces.0.lifecycle"), del("interfaces.0.compatibilityEpoch"), del("dependencies.1.requires")),
	valid("interfaces[].guarantees.profile/valid", del("interfaces.0.guarantees.profile")),
	invalid("interfaces[].guarantees.profile/invalid", schemaViolation, set("interfaces.0.guarantees.profile", "2")),
	valid("interfaces[].guarantees.profile=1", set("interfaces.0.guarantees.profile", "1")),
	valid("interfaces[].guarantees.delivery/valid", del("interfaces.0.guarantees.delivery")),
	invalid("interfaces[].guarantees.delivery/invalid", schemaViolation, set("interfaces.0.guarantees.delivery", "exactly-once")),
	valid("interfaces[].guarantees.delivery=at-most-once", set("interfaces.0.guarantees.delivery", "at-most-once")),
	valid("interfaces[].guarantees.delivery=at-least-once", set("interfaces.0.guarantees.delivery", "at-least-once")),
	valid("interfaces[].guarantees.ordering/valid", del("interfaces.0.guarantees.ordering")),
	invalid("interfaces[].guarantees.ordering/invalid", schemaViolation, set("interfaces.0.guarantees.ordering", "total")),
	valid("interfaces[].guarantees.ordering=per-key", set("interfaces.0.guarantees.ordering", "per-key")),
	valid("interfaces[].guarantees.ordering=global", set("interfaces.0.guarantees.ordering", "global")),
	valid("interfaces[].guarantees.dedupeWindow/valid", set("interfaces.0.guarantees.dedupeWindow", "1h30m")),
	invalid("interfaces[].guarantees.dedupeWindow/invalid", schemaViolation, set("interfaces.0.guarantees.dedupeWindow", "5 minutes")),
	valid("interfaces[].guarantees.retention/valid", set("interfaces.0.guarantees.retention", "720h")),
	invalid("interfaces[].guarantees.retention/invalid", schemaViolation, set("interfaces.0.guarantees.retention", "7d")),
	valid("interfaces[].guarantees.idempotent/valid", set("interfaces.0.guarantees.idempotent", false)),
	invalid("interfaces[].guarantees.idempotent/invalid", schemaViolation, set("interfaces.0.guarantees.idempotent", "yes")),
	valid("interfaces[].guarantees.timeout/valid", set("interfaces.0.guarantees.timeout", "250ms")),
	invalid("interfaces[].guarantees.timeout/invalid", schemaViolation, set("interfaces.0.guarantees.timeout", "-1s")),
	valid("interfaces[].compatibilityEpoch/valid", set("interfaces.0.compatibilityEpoch", 3)),
	invalid("interfaces[].compatibilityEpoch/invalid", schemaViolation, set("interfaces.0.compatibilityEpoch", -1)),
	valid("interfaces[].port/valid", set("interfaces.0.port", 65535)),
	invalid("interfaces[].port/invalid", schemaViolation, set("interfaces.0.port", 0)),
	invalid("interfaces[].port/needs-2.5", needs25, set("pactoVersion", "2.4"), del("service.template.ladder"), del("service.template.skeletons"), del("service.origin.skeleton"), del("breaks")),
	invalid("interfaces[].compatibilityEpoch/needs-2.2", needs22, set("pactoVersion", "2.1"), del("interfaces.0.port"), del("breaks"), del("service.template"), del("service.origin"), del("service.lifecycle"), del("service.domain"), del("service.offering"), del("service.summary"), del("environments"), del("interfaces.0.lifecycle"), del("interfaces.0.guarantees"), del("dependencies.1.requires")),
	valid("interfaces[].visibility/valid", del("interfaces.0.visibility")),
	invalid("interfaces[].visibility/invalid", schemaViolation, set("interfaces.0.visibility", "private")),
	valid("interfaces[].visibility=public", set("interfaces.0.visibility", "public")),
	valid("interfaces[].visibility=internal", set("interfaces.0.visibility", "internal")),
	valid("interfaces[].lifecycle/valid", del("interfaces.0.lifecycle")),
	invalid("interfaces[].lifecycle/invalid", schemaViolation, set("interfaces.0.lifecycle", map[string]any{})),
	invalid("interfaces[].lifecycle/invalid-2.1", needs22, set("pactoVersion", "2.1"), del("interfaces.0.port"), del("breaks"), del("service.template"), del("service.origin"), del("service.lifecycle"), del("service.domain"), del("service.offering"), del("service.summary"), del("environments"), del("interfaces.0.compatibilityEpoch"), del("interfaces.0.guarantees"), del("dependencies.1.requires")),
	valid("interfaces[].lifecycle.deprecated/valid", set("interfaces.0.lifecycle.deprecated", "2025-12-01")),
	invalid("interfaces[].lifecycle.deprecated/invalid", "INVALID_INTERFACE_LIFECYCLE", set("interfaces.0.lifecycle.deprecated", "2026-1-15")),
	valid("interfaces[].lifecycle.sunset/valid", del("interfaces.0.lifecycle.sunset")),
	invalid("interfaces[].lifecycle.sunset/invalid", "INVALID_INTERFACE_LIFECYCLE", set("interfaces.0.lifecycle.sunset", "2025-01-01")),
	valid("interfaces[].lifecycle.successor/valid", set("interfaces.1", map[string]any{"name": "api-v2", "type": "openapi", "ref": "interfaces/openapi.yaml"}),
		set("interfaces.0.lifecycle.successor", "api-v2")),
	invalid("interfaces[].lifecycle.successor/invalid", "INTERFACE_SUCCESSOR_UNKNOWN", set("interfaces.0.lifecycle.successor", "api")),

	valid("configurations/valid", del("configurations"), del("environments")),
	invalid("configurations/invalid", parseError, set("configurations", "app")),
	valid("configurations[]/valid"),
	invalid("configurations[]/invalid", "DUPLICATE_CONFIGURATION_NAME", set("configurations.1", map[string]any{"name": "app", "schema": "configuration/schema.json", "required": false})),
	valid("configurations[].name/valid", set("configurations.0.name", "runtime"), set("environments.0.file", "environments/runtime.yaml")),
	invalid("configurations[].name/invalid", schemaViolation, del("configurations.0.name")),
	valid("configurations[].schema/valid", del("configurations.0.values")),
	invalid("configurations[].schema/invalid", "FILE_NOT_FOUND", set("configurations.0.schema", "configuration/missing.json")),
	// Before 2.4 a ref nothing depends on stays valid when it cannot be resolved; from 2.4 it fails closed.
	warns("configurations[].ref/valid", "CONFIG_REF_UNVERIFIED", set("pactoVersion", "2.3"), del("interfaces.0.port"), del("breaks"), del("service.template"), del("service.origin"), del("service.lifecycle"), del("service.domain"), del("service.offering"), del("service.summary"), del("environments"), del("configurations.0.schema"), del("configurations.0.values"), set("configurations.0.ref", "oci://ghcr.io/acme/shared-config-pacto:1.0.0"), del("publish.artifacts.3.scan")),
	invalid("configurations[].ref/unresolved", "CONFIG_REF_UNRESOLVED", del("configurations.0.schema"), del("configurations.0.values"), set("configurations.0.ref", "oci://ghcr.io/acme/shared-config-pacto:1.0.0")),
	invalid("configurations[].ref/invalid", "INVALID_CONFIG_REF", del("configurations.0.schema"), del("configurations.0.values"), set("configurations.0.ref", "oci://")),
	invalid("configurations[].configuration/invalid", schemaViolation, set("configurations.0.configuration", "provisioning")),
	invalid("configurations[].configuration/needs-2.4", needs24, set("pactoVersion", "2.3"), del("interfaces.0.port"), del("breaks"), del("environments.0.lifetime"), del("environments.0.expires"), del("environments.0.owner"), del("service.template"), del("service.origin"), del("service.lifecycle"), del("service.domain"), del("service.offering"), del("service.summary"), set("configurations.0.configuration", "provisioning")),
	valid("configurations[].values/valid", set("configurations.0.values.port", 9090)),
	invalid("configurations[].values/invalid", "CONFIG_VALUES_VALIDATION_FAILED", set("configurations.0.values.port", "eighty")),
	valid("configurations[].required/valid", set("configurations.0.required", false)),
	invalid("configurations[].required/invalid", schemaViolation, del("configurations.0.required")),
	resolved(valid("configurations[].env/valid", envRef(map[string]any{"uri": "DB_URL"})...)),
	invalid("configurations[].env/invalid", schemaViolation, envRef(map[string]any{"uri": "1-bad"})...),
	resolved(invalid("configurations[].env/unknown-key", "ConnectionEnvInvalid", envRef(map[string]any{"host": "DB_HOST"})...)),
	invalid("configurations[].env/needs-2.6", needs26, append(v25(), envRef(map[string]any{"uri": "DB_URL"})...)...),

	resolved(valid("configurations[].partOf/valid", partOfRef("data")...)),
	invalid("configurations[].partOf/invalid", schemaViolation, set("configurations.0.partOf", "data")),
	invalid("configurations[].partOf/needs-2.6", needs26, append(v25(), partOfRef("data")...)...),

	valid("environments/valid", del("environments")),
	invalid("environments/invalid", parseError, set("environments", "staging")),
	invalid("environments/needs-2.3", needs23, set("pactoVersion", "2.2"), del("interfaces.0.port"), del("breaks"), del("service.template"), del("service.origin"), del("service.lifecycle"), del("service.domain"), del("service.offering"), del("service.summary")),
	valid("environments[]/valid", set("environments.1", map[string]any{"name": "production", "file": "environments/production.json"})),
	invalid("environments[]/invalid", parseError, set("environments.0.cluster", "eu-1")),
	valid("environments[].name/valid", set("environments.0.name", "staging-eu-1")),
	invalid("environments[].name/invalid", schemaViolation, set("environments.0.name", "Staging")),
	invalid("environments[].name/duplicate", "DUPLICATE_ENVIRONMENT_NAME", set("environments.1", map[string]any{"name": "staging", "file": "environments/production.json"})),
	valid("environments[].file/valid", set("environments.0.file", "environments/production.json")),
	invalid("environments[].file/invalid", "ENVIRONMENT_VALUES_INVALID", set("environments.0.file", "environments/broken.yaml")),
	invalid("environments[].file/missing", "FILE_NOT_FOUND", set("environments.0.file", "environments/qa.yaml")),
	invalid("environments[].file/unknown-configuration", "ENVIRONMENT_UNKNOWN_CONFIGURATION", set("environments.0.file", "environments/typo.yaml")),
	valid("environments[].file/absent", del("environments.0.file")),
	invalid("environments[].file/absent-before-2.6", schemaViolation, set("pactoVersion", "2.5"), del("service.template.ladder"), del("service.template.skeletons"), del("service.origin.skeleton"), del("environments.0.file")),
	{name: "environments[].offering/valid", ops: []fcOp{set("environments.0.offering", envOffering())}, resolver: true},
	invalid("environments[].offering/invalid", parseError, set("environments.0.offering", "environment-vcluster")),
	invalid("environments[].offering/unknown-key", parseError, set("environments.0.offering", map[string]any{"ref": "env-offering", "compatibility": "^1.0.0", "size": 2})),
	invalid("environments[].offering/needs-2.6", "NEEDS_PACTO_2_6", set("pactoVersion", "2.5"), set("environments.0.offering", envOffering())),
	resolved(invalid("environments[].offering/not-cluster", "ENVIRONMENT_OFFERING_NOT_CLUSTER", set("environments.0.offering", envOffering()), set("environments.0.offering.ref", "plain-offering"))),
	{name: "environments[].offering.ref/valid", ops: []fcOp{set("environments.0.offering", envOffering())}, resolver: true},
	invalid("environments[].offering.ref/invalid", "CONFIG_REF_UNRESOLVED", set("environments.0.offering", envOffering()), set("environments.0.offering.ref", "oci://ghcr.io/acme/environment-vcluster:1.0.0")),
	{name: "environments[].offering.compatibility/valid", ops: []fcOp{set("environments.0.offering", envOffering()), set("environments.0.offering.compatibility", "~1.0.0")}, resolver: true},
	resolved(invalid("environments[].offering.compatibility/invalid", "CONFIG_REF_VERSION_OUTSIDE_RANGE", set("environments.0.offering", envOffering()), set("environments.0.offering.compatibility", "^2.0.0"))),
	invalid("environments[].offering.compatibility/missing", schemaViolation, set("environments.0.offering", envOffering()), del("environments.0.offering.compatibility")),
	{name: "environments[].offering.values/valid", ops: []fcOp{set("environments.0.offering", envOffering()), del("environments.0.offering.values")}, resolver: true},
	resolved(invalid("environments[].offering.values/invalid", "ParameterOutOfRange", set("environments.0.offering", envOffering()), set("environments.0.offering.values.size", 9))),
	valid("environments[].lifetime/valid", set("environments.0.lifetime", "persistent"), del("environments.0.expires")),
	invalid("environments[].lifetime/invalid", schemaViolation, set("environments.0.lifetime", "forever")),
	invalid("environments[].lifetime/needs-2.4", needs24, envNeeds24("lifetime")...),
	valid("environments[].lifetime=temporary", set("environments.0.lifetime", "temporary")),
	valid("environments[].lifetime=persistent", set("environments.0.lifetime", "persistent"), del("environments.0.expires")),
	valid("environments[].expires/valid", set("environments.0.expires", "2099-06-30T12:00:00+02:00")),
	invalid("environments[].expires/invalid", "INVALID_ENVIRONMENT_EXPIRES", set("environments.0.expires", "2099-06-30")),
	invalid("environments[].expires/not-temporary", "ENVIRONMENT_EXPIRES_NOT_TEMPORARY", set("environments.0.lifetime", "persistent")),
	invalid("environments[].expires/needs-2.4", needs24, envNeeds24("expires")...),
	valid("environments[].owner/valid", del("environments.0.owner")),
	invalid("environments[].owner/invalid", schemaViolation, set("environments.0.owner", map[string]any{})),
	invalid("environments[].owner/unknown-key", parseError, set("environments.0.owner.group", "perf")),
	invalid("environments[].owner/needs-2.4", needs24, envNeeds24("owner")...),
	valid("environments[].owner.team/valid", del("environments.0.owner.dri")),
	invalid("environments[].owner.team/invalid", schemaViolation, set("environments.0.owner.team", "per f")),
	valid("environments[].owner.dri/valid", del("environments.0.owner.team")),
	invalid("environments[].owner.dri/invalid", schemaViolation, set("environments.0.owner.dri", "bob smith")),
	valid("environments[].owner.contacts/valid", del("environments.0.owner.contacts")),
	invalid("environments[].owner.contacts/invalid", parseError, set("environments.0.owner.contacts", "perf@example.com")),
	valid("environments[].owner.contacts[]/valid"),
	invalid("environments[].owner.contacts[]/invalid", parseError, set("environments.0.owner.contacts.0", "perf@example.com")),
	valid("environments[].owner.contacts[].type/valid"),
	invalid("environments[].owner.contacts[].type/invalid", schemaViolation, set("environments.0.owner.contacts.0.type", "fax")),
	valid("environments[].owner.contacts[].type=email", set("environments.0.owner.contacts.0.type", "email")),
	valid("environments[].owner.contacts[].type=url", set("environments.0.owner.contacts.0.type", "url")),
	valid("environments[].owner.contacts[].type=group", set("environments.0.owner.contacts.0.type", "group")),
	valid("environments[].owner.contacts[].type=oncall", set("environments.0.owner.contacts.0.type", "oncall")),
	valid("environments[].owner.contacts[].type=chat", set("environments.0.owner.contacts.0.type", "chat")),
	valid("environments[].owner.contacts[].type=other", set("environments.0.owner.contacts.0.type", "other")),
	valid("environments[].owner.contacts[].value/valid", set("environments.0.owner.contacts.0.value", "#perf-oncall")),
	invalid("environments[].owner.contacts[].value/invalid", schemaViolation, del("environments.0.owner.contacts.0.value")),
	valid("environments[].owner.contacts[].purpose/valid", del("environments.0.owner.contacts.0.purpose")),
	invalid("environments[].owner.contacts[].purpose/invalid", schemaViolation, set("environments.0.owner.contacts.0.purpose", "billing")),
	valid("environments[].owner.contacts[].purpose=ownership", set("environments.0.owner.contacts.0.purpose", "ownership")),
	valid("environments[].owner.contacts[].purpose=support", set("environments.0.owner.contacts.0.purpose", "support")),
	valid("environments[].owner.contacts[].purpose=escalation", set("environments.0.owner.contacts.0.purpose", "escalation")),
	valid("environments[].owner.contacts[].purpose=oncall", set("environments.0.owner.contacts.0.purpose", "oncall")),
	valid("environments[].owner.contacts[].purpose=notifications", set("environments.0.owner.contacts.0.purpose", "notifications")),

	valid("policies/valid", del("policies")),
	invalid("policies/invalid", parseError, set("policies", "base")),
	valid("policies[]/valid"),
	invalid("policies[]/invalid", "DUPLICATE_POLICY_NAME", set("policies.1", map[string]any{"name": "base", "schema": "policy/schema.json"})),
	valid("policies[].name/valid", set("policies.0.name", "platform")),
	invalid("policies[].name/invalid", schemaViolation, del("policies.0.name")),
	valid("policies[].schema/valid"),
	invalid("policies[].schema/invalid", "POLICY_VIOLATION", set("policies.0.schema", "policy/strict.json")),
	{name: "policies[].ref/valid", ops: []fcOp{del("policies.0.schema"), set("policies.0.ref", "policy-bundle")}, resolver: true},
	invalid("policies[].ref/invalid", "INVALID_POLICY_REF", del("policies.0.schema"), set("policies.0.ref", "oci://")),
	valid("policies[].target/valid", del("policies.0.target")),
	invalid("policies[].target/invalid", schemaViolation, set("policies.0.target", "service")),
	valid("policies[].target=contract", set("policies.0.target", "contract")),

	valid("dependencies/valid", del("dependencies")),
	invalid("dependencies/invalid", parseError, set("dependencies", "payments")),
	valid("dependencies[]/valid"),
	invalid("dependencies[]/invalid", "DUPLICATE_DEPENDENCY_NAME", set("dependencies.1", map[string]any{"name": "payments", "ref": "oci://ghcr.io/acme/other-pacto:1.0.0", "required": false, "compatibility": "^1.0.0"})),
	valid("dependencies[].name/valid", set("dependencies.0.name", "billing")),
	valid("dependencies[].name/from-ref", del("dependencies.0.name")), // derived from the ref: payments-pacto
	invalid("dependencies[].name/invalid", "DEPENDENCY_NAME_REQUIRED", del("dependencies.0.name"), del("dependencies.0.ref"), del("dependencies.0.compatibility"), set("dependencies.0.external", true), set("dependencies.0.version", "2025-01")),
	invalid("dependencies[].name/needs-2.5", schemaViolation, set("pactoVersion", "2.4"), del("service.template.ladder"), del("service.template.skeletons"), del("service.origin.skeleton"), del("interfaces.0.port"), del("breaks"), del("dependencies.0.name")), // only 2.5 may leave it out
	warns("dependencies[].ref/valid", "TAG_NOT_DIGEST", set("dependencies.0.ref", "oci://ghcr.io/acme/payments-pacto:1.0.0")),
	invalid("dependencies[].ref/invalid", "INVALID_OCI_REF", set("dependencies.0.ref", "oci://")),
	valid("dependencies[].ref/by-name", del("dependencies.0.ref")), // 2.5: resolved by name in the consumer's domain
	invalid("dependencies[].ref/by-name-with-version", "VERSION_WITHOUT_REF", del("dependencies.0.ref"), set("dependencies.0.version", "1")),
	invalid("dependencies[].ref/by-name-needs-2.5", needs25, set("pactoVersion", "2.4"), del("service.template.ladder"), del("service.template.skeletons"), del("service.origin.skeleton"), del("interfaces.0.port"), del("breaks"), del("dependencies.0.ref"), del("publish.artifacts.3.scan")),
	valid("dependencies[].required/valid", set("dependencies.0.required", false)),
	valid("dependencies[].required/absent-is-true", del("dependencies.0.required")),
	invalid("dependencies[].required/invalid", parseError, set("dependencies.0.required", "maybe")),
	invalid("dependencies[].required/needs-2.5", schemaViolation, set("pactoVersion", "2.4"), del("service.template.ladder"), del("service.template.skeletons"), del("service.origin.skeleton"), del("interfaces.0.port"), del("breaks"), del("dependencies.0.required")), // only 2.5 may leave it out
	valid("dependencies[].compatibility/valid", set("dependencies.0.compatibility", ">=1.2.0 <3.0.0")),
	invalid("dependencies[].compatibility/invalid", "INVALID_COMPATIBILITY", set("dependencies.0.compatibility", "not-a-range")),
	valid("dependencies[].compatibility/unknown", set("dependencies.0.compatibility", "unknown")),
	valid("dependencies[].compatibility/by-name", del("dependencies.0.ref"), del("dependencies.0.compatibility")), // reads unknown
	invalid("dependencies[].compatibility/needs-2.5", needs25, set("pactoVersion", "2.4"), del("service.template.ladder"), del("service.template.skeletons"), del("service.origin.skeleton"), del("interfaces.0.port"), del("breaks"), set("dependencies.0.compatibility", "unknown")),
	valid("dependencies[].external/valid", set("dependencies.0.external", true)),
	invalid("dependencies[].external/invalid", "DEPENDENCY_REF_REQUIRED", set("pactoVersion", "2.4"), del("service.template.ladder"), del("service.template.skeletons"), del("service.origin.skeleton"), del("interfaces.0.port"), del("breaks"), del("dependencies.0.ref"), set("dependencies.0.version", "1"), del("publish.artifacts.3.scan")),
	invalid("dependencies[].external/invalid-2.0", needs21, set("pactoVersion", "2.0"), del("interfaces.0.port"), del("breaks"), del("service.template"), del("service.origin"), del("service.lifecycle"), del("service.domain"), del("service.offering"), del("service.summary"), del("publish"), del("checks"), set("dependencies.0.external", true)),
	valid("dependencies[].requires/valid", del("dependencies.1.requires")),
	invalid("dependencies[].requires/invalid", unmet, set("dependencies.1.requires.0.dedupeWindow", "1h")),
	invalid("dependencies[].requires/invalid-2.1", needs22, set("pactoVersion", "2.1"), del("interfaces.0.port"), del("breaks"), del("service.template"), del("service.origin"), del("service.lifecycle"), del("service.domain"), del("service.offering"), del("service.summary"), del("environments"), del("interfaces.0.lifecycle"), del("interfaces.0.compatibilityEpoch"), del("interfaces.0.guarantees")),
	valid("dependencies[].requires[]/valid", set("dependencies.1.requires.1", map[string]any{"interface": "events", "idempotent": true})),
	invalid("dependencies[].requires[]/invalid", parseError, set("dependencies.1.requires.0", "events")),
	valid("dependencies[].requires[].interface/valid", set("dependencies.1.requires.0.interface", "events")),
	invalid("dependencies[].requires[].interface/invalid", unmet, set("dependencies.1.requires.0.interface", "audit")),
	valid("dependencies[].requires[].profile/valid", del("dependencies.1.requires.0.profile")),
	invalid("dependencies[].requires[].profile/invalid", schemaViolation, set("dependencies.1.requires.0.profile", "2")),
	valid("dependencies[].requires[].profile=1", set("dependencies.1.requires.0.profile", "1")),
	valid("dependencies[].requires[].delivery/valid", del("dependencies.1.requires.0.delivery")),
	invalid("dependencies[].requires[].delivery/invalid", unmet, set("dependencies.1.requires.0.delivery", "at-most-once")),
	valid("dependencies[].requires[].delivery=at-least-once", set("dependencies.1.requires.0.delivery", "at-least-once")),
	valid("dependencies[].requires[].ordering/valid", del("dependencies.1.requires.0.ordering")),
	invalid("dependencies[].requires[].ordering/invalid", unmet, set("dependencies.1.requires.0.ordering", "global")),
	valid("dependencies[].requires[].ordering=per-key", set("dependencies.1.requires.0.ordering", "per-key")),
	valid("dependencies[].requires[].dedupeWindow/valid", set("dependencies.1.requires.0.dedupeWindow", "10m")),
	invalid("dependencies[].requires[].dedupeWindow/invalid", unmet, set("dependencies.1.requires.0.dedupeWindow", "1h")),
	valid("dependencies[].requires[].retention/valid", set("dependencies.1.requires.0.retention", "168h")),
	invalid("dependencies[].requires[].retention/invalid", unmet, set("dependencies.1.requires.0.retention", "8760h")),
	valid("dependencies[].requires[].idempotent/valid", set("dependencies.1.requires.0.idempotent", false)),
	invalid("dependencies[].requires[].idempotent/invalid", schemaViolation, set("dependencies.1.requires.0.idempotent", "yes")),
	valid("dependencies[].requires[].timeout/valid", set("dependencies.1.requires.0.timeout", "2s")),
	invalid("dependencies[].requires[].timeout/invalid", unmet, set("dependencies.1.requires.0.timeout", "1ms")),
	valid("dependencies[].version/valid", set("dependencies.1", map[string]any{"name": "model", "required": true, "external": true, "version": "claude-sonnet-4-5"})),
	invalid("dependencies[].version/invalid", "EXTERNAL_VERSION_REQUIRED", set("dependencies.1", map[string]any{"name": "model", "required": true, "external": true})),
	valid("dependencies[].identity/valid", set("dependencies.1", map[string]any{"name": "payments-provider", "required": true, "external": true, "version": "2025-01", "identity": "stripe"})),
	invalid("dependencies[].identity/invalid", "INVALID_EXTERNAL_IDENTITY", set("dependencies.1", map[string]any{"name": "payments-provider", "required": true, "external": true, "version": "2025-01", "identity": "other-egress"})),
	invalid("dependencies[].identity/with-ref", "IDENTITY_WITHOUT_EXTERNAL", set("dependencies.0.identity", "stripe")),
	valid("dependencies[].identity/workload", set("dependencies.0.identity", "spiffe://acme.io/ns/payments/sa/ledger")),
	invalid("dependencies[].identity/workload-without-ref", "INVALID_WORKLOAD_IDENTITY", set("dependencies.1", map[string]any{"name": "payments-provider", "required": true, "external": true, "version": "2025-01", "identity": "spiffe://acme.io/sa/pay"})),
	invalid("dependencies[].identity/needs-2.5", needs25, set("pactoVersion", "2.4"), del("service.template.ladder"), del("service.template.skeletons"), del("service.origin.skeleton"), del("interfaces.0.port"), del("breaks"), set("dependencies.1", map[string]any{"name": "payments-provider", "required": true, "external": true, "version": "2025-01", "identity": "stripe"})),
	valid("dependencies[].cidrs/valid", set("dependencies.1", map[string]any{"name": "payments-provider", "required": true, "external": true, "version": "2025-01", "cidrs": []any{"203.0.113.0/24", "2001:db8::/32"}})),
	invalid("dependencies[].cidrs/invalid", schemaViolation, set("dependencies.1", map[string]any{"name": "payments-provider", "required": true, "external": true, "version": "2025-01", "cidrs": []any{}})),
	valid("dependencies[].cidrs[]/valid", set("dependencies.1", map[string]any{"name": "payments-provider", "required": true, "external": true, "version": "2025-01", "cidrs": []any{"10.0.0.0/8"}})),
	invalid("dependencies[].cidrs[]/invalid", schemaViolation, set("dependencies.1", map[string]any{"name": "payments-provider", "required": true, "external": true, "version": "2025-01", "cidrs": []any{"10.0.0.0"}})),
	valid("service.external/valid", set("service.external", "stripe")),
	invalid("service.external/invalid", "INVALID_EXTERNAL_IDENTITY", set("service.external", "other-egress")),
	invalid("service.external/needs-2.5", needs25, set("pactoVersion", "2.4"), del("service.template.ladder"), del("service.template.skeletons"), del("service.origin.skeleton"), del("interfaces.0.port"), del("breaks"), set("service.external", "stripe")),

	valid("breaks/valid", del("breaks")),
	invalid("breaks/invalid", schemaViolation, set("breaks", []any{})),
	invalid("breaks/needs-2.5", needs25, set("pactoVersion", "2.4"), del("service.template.ladder"), del("service.template.skeletons"), del("service.origin.skeleton"), del("interfaces.0.port")),
	valid("breaks[]/valid", set("breaks.1", map[string]any{"consumers": []any{"billing"}, "reason": "v1 routes go away"})),
	invalid("breaks[]/invalid", parseError, set("breaks.0", "reports")),
	valid("breaks[].consumers/valid", set("breaks.0.consumers", []any{"reports", "billing"})),
	invalid("breaks[].consumers/invalid", schemaViolation, set("breaks.0.consumers", []any{})),
	invalid("breaks[].consumers/duplicate", "DUPLICATE_BREAK_CONSUMER", set("breaks.1", map[string]any{"consumers": []any{"reports"}, "reason": "again"})),
	invalid("breaks[].consumers/self", "BREAK_NAMES_SELF", set("breaks.0.consumers", []any{"orders"})),
	valid("breaks[].consumers[]/valid", set("breaks.0.consumers.0", "billing")),
	invalid("breaks[].consumers[]/invalid", schemaViolation, set("breaks.0.consumers.0", "Reports")),
	valid("breaks[].reason/valid", set("breaks.0.reason", "The v1 routes go away")),
	invalid("breaks[].reason/invalid", schemaViolation, set("breaks.0.reason", "")),
	valid("breaks[].expires/valid", del("breaks.0.expires")),
	invalid("breaks[].expires/invalid", "INVALID_BREAK_EXPIRES", set("breaks.0.expires", "2099-02-30")),

	valid("state/valid", del("state")),
	invalid("state/invalid", parseError, set("state", "stateful")),
	valid("state.type/valid", set("state.type", "hybrid")),
	invalid("state.type/invalid", schemaViolation, set("state.type", "durable")),
	valid("state.type=stateless", set("state.type", "stateless"), set("state.persistence.durability", "ephemeral")),
	invalid("state.type=stateless/persistent", schemaViolation, set("state.type", "stateless")),
	valid("state.type=stateful", set("state.type", "stateful")),
	valid("state.type=hybrid", set("state.type", "hybrid")),
	valid("state.persistence/valid", set("state.persistence", map[string]any{"scope": "shared", "durability": "ephemeral"})),
	invalid("state.persistence/invalid", schemaViolation, del("state.persistence")),
	valid("state.persistence.scope/valid", set("state.persistence.scope", "shared")),
	invalid("state.persistence.scope/invalid", schemaViolation, set("state.persistence.scope", "global")),
	valid("state.persistence.scope=local", set("state.persistence.scope", "local")),
	valid("state.persistence.scope=shared", set("state.persistence.scope", "shared")),
	valid("state.persistence.durability/valid", set("state.persistence.durability", "ephemeral")),
	invalid("state.persistence.durability/invalid", schemaViolation, set("state.persistence.durability", "forever")),
	valid("state.persistence.durability=ephemeral", set("state.persistence.durability", "ephemeral")),
	valid("state.persistence.durability=persistent", set("state.persistence.durability", "persistent")),
	valid("state.dataCriticality/valid", set("state.dataCriticality", "low")),
	invalid("state.dataCriticality/invalid", schemaViolation, del("state.dataCriticality")),
	valid("state.dataCriticality=low", set("state.dataCriticality", "low")),
	valid("state.dataCriticality=medium", set("state.dataCriticality", "medium")),
	valid("state.dataCriticality=high", set("state.dataCriticality", "high")),

	valid("workload/valid", del("workload")),
	invalid("workload/invalid", schemaViolation, set("workload", "daemon")),
	valid("workload=service", set("workload", "service")),
	valid("workload=job", set("workload", "job")),
	valid("workload=scheduled", set("workload", "scheduled")),

	valid("capabilities/valid", del("capabilities")),
	invalid("capabilities/invalid", parseError, set("capabilities", "health")),
	valid("capabilities[]/valid"),
	invalid("capabilities[]/invalid", "DUPLICATE_CAPABILITY", set("capabilities.1", map[string]any{"type": "health"})),
	valid("capabilities[].type/valid", set("capabilities.0.type", "metrics")),
	invalid("capabilities[].type/invalid", schemaViolation, set("capabilities.0.type", "tracing")),
	valid("capabilities[].type=health", set("capabilities.0.type", "health")),
	valid("capabilities[].type=metrics", set("capabilities.0.type", "metrics"), set("capabilities.0.binding.path", "/metrics")),
	valid("capabilities[].type=extension", set("capabilities.1.type", "extension")),
	valid("capabilities[].ref/valid", set("capabilities.1.ref", "acme.io/security/scan")),
	invalid("capabilities[].ref/invalid", "CAPABILITY_REF_INVALID", set("capabilities.1.ref", "backup/plan")),
	valid("capabilities[].binding/valid", del("capabilities.0.binding")),
	invalid("capabilities[].binding/invalid", schemaViolation, set("capabilities.1.binding", map[string]any{"type": "http", "interface": "api"})),
	valid("capabilities[].binding.type/valid"),
	invalid("capabilities[].binding.type/invalid", schemaViolation, set("capabilities.0.binding.type", "grpc")),
	valid("capabilities[].binding.type=http", set("capabilities.0.binding.type", "http")),
	valid("capabilities[].binding.interface/valid", set("capabilities.0.binding.interface", "api")),
	invalid("capabilities[].binding.interface/invalid", "CAPABILITY_INTERFACE_UNKNOWN", set("capabilities.0.binding.interface", "admin")),
	valid("capabilities[].binding.path/valid", del("capabilities.0.binding.path")),
	invalid("capabilities[].binding.path/invalid", "CAPABILITY_PATH_INVALID", set("capabilities.0.binding.path", "/healthz#ready")),

	valid("readiness/valid", del("readiness")),
	invalid("readiness/invalid", parseError, set("readiness", "ready")),
	valid("readiness.minScore/valid", del("readiness.minScore")),
	invalid("readiness.minScore/invalid", schemaViolation, set("readiness.minScore", 101)),
	valid("readiness.expires/valid", set("readiness.expires", "2098-01-31")),
	invalid("readiness.expires/invalid", "INVALID_READINESS_EXPIRES", set("readiness.expires", "not-a-date")),
	valid("readiness.partialCredit/valid", del("readiness.partialCredit")),
	invalid("readiness.partialCredit/invalid", schemaViolation, set("readiness.partialCredit", 2)),
	valid("readiness.history/valid", del("readiness.history")),
	invalid("readiness.history/invalid", parseError, set("readiness.history", "first")),
	valid("readiness.history[]/valid"),
	invalid("readiness.history[]/invalid", parseError, set("readiness.history.0", "first")),
	valid("readiness.history[].date/valid", set("readiness.history.0.date", "2026-02-28")),
	invalid("readiness.history[].date/invalid", "INVALID_READINESS_REVISION", set("readiness.history.0.date", "2026-02-30")),
	valid("readiness.history[].version/valid", set("readiness.history.0.version", "1.1.0")),
	invalid("readiness.history[].version/invalid", "INVALID_READINESS_REVISION", set("readiness.history.0.version", "  ")),
	valid("readiness.history[].author/valid", set("readiness.history.0.author", "bob")),
	invalid("readiness.history[].author/invalid", "INVALID_READINESS_REVISION", set("readiness.history.0.author", "  ")),
	valid("readiness.history[].description/valid", set("readiness.history.0.description", "second assessment")),
	invalid("readiness.history[].description/invalid", "INVALID_READINESS_REVISION", set("readiness.history.0.description", "  ")),
	valid("readiness.claims/valid", set("readiness.claims.1", map[string]any{"id": "runbook", "type": "document", "status": "partial", "evidence": "docs/runbook.md", "weight": 50})),
	invalid("readiness.claims/invalid", schemaViolation, del("readiness.claims")),
	valid("readiness.claims[]/valid"),
	invalid("readiness.claims[]/invalid", "DUPLICATE_READINESS_ID", set("readiness.claims.1", map[string]any{"id": "dashboards", "type": "url", "status": "done", "evidence": "https://example.com/e", "weight": 50})),
	valid("readiness.claims[].id/valid", set("readiness.claims.0.id", "slo.dashboards")),
	invalid("readiness.claims[].id/invalid", schemaViolation, set("readiness.claims.0.id", "Dashboards!")),
	valid("readiness.claims[].type/valid", set("readiness.claims.0.type", "ticket")),
	invalid("readiness.claims[].type/invalid", schemaViolation, set("readiness.claims.0.type", "rumour")),
	valid("readiness.claims[].type=url", set("readiness.claims.0.type", "url")),
	valid("readiness.claims[].type=document", set("readiness.claims.0.type", "document")),
	valid("readiness.claims[].type=ticket", set("readiness.claims.0.type", "ticket")),
	valid("readiness.claims[].type=report", set("readiness.claims.0.type", "report")),
	valid("readiness.claims[].type=artifact", set("readiness.claims.0.type", "artifact")),
	valid("readiness.claims[].type=identifier", set("readiness.claims.0.type", "identifier")),
	valid("readiness.claims[].type=other", set("readiness.claims.0.type", "other")),
	valid("readiness.claims[].category/valid", del("readiness.claims.0.category")),
	invalid("readiness.claims[].category/invalid", schemaViolation, set("readiness.claims.0.category", "vibes")),
	valid("readiness.claims[].category=architecture", set("readiness.claims.0.category", "architecture")),
	valid("readiness.claims[].category=testing", set("readiness.claims.0.category", "testing")),
	valid("readiness.claims[].category=code-quality", set("readiness.claims.0.category", "code-quality")),
	valid("readiness.claims[].category=observability", set("readiness.claims.0.category", "observability")),
	valid("readiness.claims[].category=security", set("readiness.claims.0.category", "security")),
	valid("readiness.claims[].category=documentation", set("readiness.claims.0.category", "documentation")),
	valid("readiness.claims[].category=infrastructure", set("readiness.claims.0.category", "infrastructure")),
	valid("readiness.claims[].category=ci-cd", set("readiness.claims.0.category", "ci-cd")),
	valid("readiness.claims[].category=deployment", set("readiness.claims.0.category", "deployment")),
	valid("readiness.claims[].category=resilience", set("readiness.claims.0.category", "resilience")),
	valid("readiness.claims[].category=backup-recovery", set("readiness.claims.0.category", "backup-recovery")),
	valid("readiness.claims[].category=incident-response", set("readiness.claims.0.category", "incident-response")),
	valid("readiness.claims[].category=compliance", set("readiness.claims.0.category", "compliance")),
	valid("readiness.claims[].category=other", set("readiness.claims.0.category", "other")),
	valid("readiness.claims[].status/valid", set("readiness.claims.0.status", "partial")),
	invalid("readiness.claims[].status/invalid", schemaViolation, set("readiness.claims.0.status", "maybe")),
	valid("readiness.claims[].status=done", set("readiness.claims.0.status", "done")),
	valid("readiness.claims[].status=partial", set("readiness.claims.0.status", "partial")),
	valid("readiness.claims[].status=not-done", set("readiness.claims.0.status", "not-done")),
	valid("readiness.claims[].status=deferred", set("readiness.claims.0.status", "deferred")),
	valid("readiness.claims[].evidence/valid", set("readiness.claims.0.evidence", "JIRA-123")),
	invalid("readiness.claims[].evidence/invalid", "EMPTY_READINESS_EVIDENCE", set("readiness.claims.0.evidence", "  ")),
	valid("readiness.claims[].weight/valid", set("readiness.claims.0.weight", 0)),
	invalid("readiness.claims[].weight/invalid", schemaViolation, set("readiness.claims.0.weight", -1)),
	valid("readiness.claims[].description/valid", del("readiness.claims.0.description")),
	invalid("readiness.claims[].description/invalid", "EMPTY_READINESS_DESCRIPTION", set("readiness.claims.0.description", "  ")),

	valid("publish/valid"),
	invalid("publish/invalid", parseError, set("publish", "ghcr.io")),
	invalid("publish/invalid-2.0", needs21, set("pactoVersion", "2.0"), del("interfaces.0.port"), del("breaks"), del("service.template"), del("service.origin"), del("service.lifecycle"), del("service.domain"), del("service.offering"), del("service.summary")),
	valid("publish.bundle/valid", set("publish.bundle", "oci://registry.example.com:5000/acme/pacto/orders")),
	invalid("publish.bundle/invalid", schemaViolation, set("publish.bundle", "oci://ghcr.io/acme/pacto/orders:1.0.0")),
	valid("publish.deploy/valid", del("publish.deploy")),
	invalid("publish.deploy/invalid", "PUBLISH_DEPLOY_NOT_MANIFESTS", set("publish.deploy", "api")),
	valid("publish.artifacts/valid", del("publish.deploy"), del("publish.artifacts")),
	invalid("publish.artifacts/invalid", parseError, set("publish.artifacts", "api")),
	valid("publish.artifacts[]/valid"),
	invalid("publish.artifacts[]/invalid", "DUPLICATE_PUBLISH_ARTIFACT", set("publish.artifacts.4",
		map[string]any{"name": "api", "type": "image", "ref": "oci://ghcr.io/acme/other", "build": map[string]any{"command": []any{"make"}}})),
	valid("publish.artifacts[].name/valid", set("publish.artifacts.0.name", "api-v2")),
	invalid("publish.artifacts[].name/invalid", schemaViolation, set("publish.artifacts.0.name", "Api")),
	valid("publish.artifacts[].type/valid"),
	invalid("publish.artifacts[].type/invalid", schemaViolation, set("publish.artifacts.1.type", "binary")),
	valid("publish.artifacts[].type=image", set("publish.artifacts.0.type", "image")),
	valid("publish.artifacts[].type=chart", set("publish.artifacts.1.type", "chart")),
	valid("publish.artifacts[].type=manifests", set("publish.artifacts.2.type", "manifests")),
	valid("publish.artifacts[].ref/valid", set("publish.artifacts.0.ref", "oci://ghcr.io/acme/orders-v2")),
	invalid("publish.artifacts[].ref/invalid", schemaViolation, set("publish.artifacts.0.ref", "ghcr.io/acme/orders")),
	valid("publish.artifacts[].build/valid"),
	invalid("publish.artifacts[].build/invalid", schemaViolation, set("publish.artifacts.1.build", map[string]any{})),
	valid("publish.artifacts[].build.dockerfile/valid"),
	invalid("publish.artifacts[].build.dockerfile/invalid", "PUBLISH_DOCKERFILE_NOT_IMAGE",
		set("publish.artifacts.1.build", map[string]any{"dockerfile": map[string]any{"context": "."}})),
	valid("publish.artifacts[].build.dockerfile.context/valid", set("publish.artifacts.0.build.dockerfile.context", "./src")),
	invalid("publish.artifacts[].build.dockerfile.context/invalid", schemaViolation, del("publish.artifacts.0.build.dockerfile.context")),
	valid("publish.artifacts[].build.dockerfile.file/valid", del("publish.artifacts.0.build.dockerfile.file")),
	invalid("publish.artifacts[].build.dockerfile.file/invalid", schemaViolation, set("publish.artifacts.0.build.dockerfile.file", "")),
	valid("publish.artifacts[].build.dockerfile.platforms/valid", del("publish.artifacts.0.build.dockerfile.platforms")),
	invalid("publish.artifacts[].build.dockerfile.platforms/invalid", parseError, set("publish.artifacts.0.build.dockerfile.platforms", "linux/amd64")),
	valid("publish.artifacts[].build.dockerfile.platforms[]/valid", set("publish.artifacts.0.build.dockerfile.platforms.0", "linux/arm64/v8")),
	invalid("publish.artifacts[].build.dockerfile.platforms[]/invalid", schemaViolation, set("publish.artifacts.0.build.dockerfile.platforms.0", "amd64")),
	valid("publish.artifacts[].build.command/valid", set("publish.artifacts.1.build.command", []any{"make", "chart"})),
	invalid("publish.artifacts[].build.command/invalid", schemaViolation, set("publish.artifacts.1.build.command", []any{})),
	valid("publish.artifacts[].build.command[]/valid", set("publish.artifacts.1.build.command.0", "./package.sh")),
	invalid("publish.artifacts[].build.command[]/invalid", schemaViolation, set("publish.artifacts.1.build.command.0", "")),
	valid("publish.artifacts[].sbom/valid", del("publish.artifacts.3.sbom")),
	invalid("publish.artifacts[].sbom/invalid", "PUBLISH_SBOM_NOT_IMAGE", set("publish.artifacts.1.sbom", "sbom/chart.spdx.json")),
	invalid("publish.artifacts[].sbom/dockerfile", "PUBLISH_SBOM_DOCKERFILE", set("publish.artifacts.0.sbom", "sbom/api.spdx.json")),
	valid("publish.artifacts[].scan/valid", set("publish.artifacts.0.scan", "none")),
	invalid("publish.artifacts[].scan/invalid", schemaViolation, set("publish.artifacts.3.scan", "scan/worker.txt")),
	invalid("publish.artifacts[].scan/before-2.6", schemaViolation, set("pactoVersion", "2.5")),
	valid("publish.sign/valid", del("publish.sign")),
	invalid("publish.sign/invalid", schemaViolation, set("publish.sign", map[string]any{})),
	valid("publish.sign.keyless/valid", set("publish.sign", map[string]any{"keyless": true, "identity": "ci@acme.com", "issuer": "https://accounts.google.com"})),
	invalid("publish.sign.keyless/invalid", schemaViolation, set("publish.sign", map[string]any{"keyless": false})),
	valid("publish.sign.identity/valid", set("publish.sign", map[string]any{"keyless": true, "identity": "ci@acme.com", "issuer": "https://accounts.google.com"})),
	invalid("publish.sign.identity/invalid", schemaViolation, set("publish.sign", map[string]any{"keyless": true, "issuer": "https://accounts.google.com"})),
	valid("publish.sign.issuer/valid", set("publish.sign", map[string]any{"keyless": true, "identity": "ci@acme.com", "issuer": "https://accounts.google.com"})),
	invalid("publish.sign.issuer/invalid", schemaViolation, set("publish.sign", map[string]any{"keyless": true, "identity": "ci@acme.com"})),
	valid("publish.sign.key/valid", set("publish.sign.key", "keys/release.key")),
	invalid("publish.sign.key/invalid", schemaViolation, set("publish.sign.kms", "awskms:///alias/release")),
	valid("publish.sign.kms/valid", set("publish.sign", map[string]any{"kms": "awskms:///alias/release"})),
	invalid("publish.sign.kms/invalid", schemaViolation, set("publish.sign", map[string]any{"kms": ""})),
	valid("publish.sign.transparencyLog/valid", del("publish.sign.transparencyLog")),
	invalid("publish.sign.transparencyLog/invalid", parseError, set("publish.sign.transparencyLog", 3)),

	valid("checks/valid", del("checks")),
	invalid("checks/invalid", parseError, set("checks", "evals")),
	invalid("checks/invalid-2.0", needs21, set("pactoVersion", "2.0"), del("interfaces.0.port"), del("breaks"), del("service.template"), del("service.origin"), del("service.lifecycle"), del("service.domain"), del("service.offering"), del("service.summary"), del("publish")),
	valid("checks[]/valid", set("checks.1", map[string]any{"name": "smoke", "file": "evals/suite.yaml"})),
	invalid("checks[]/invalid", "DUPLICATE_CHECK_NAME", set("checks.1", map[string]any{"name": "evals", "file": "evals/suite.yaml"})),
	valid("checks[].name/valid", set("checks.0.name", "refunds")),
	invalid("checks[].name/invalid", schemaViolation, del("checks.0.name")),
	valid("checks[].file/valid", set("checks.0.file", "interfaces/tools.json")),
	invalid("checks[].file/invalid", "FILE_NOT_FOUND", set("checks.0.file", "evals/missing.yaml")),

	valid("metadata/valid", set("metadata.runbook", "https://example.com/runbook")),
	invalid("metadata/invalid", parseError, set("metadata", "gold")),
	valid("extensions/valid", set("extensions.acme", map[string]any{"nested": []any{1, "two"}})),
	invalid("extensions/invalid", parseError, set("extensions", "acme")),

	valid("interface/valid", iface()...),
	invalid("interface/invalid", invalidIface, iface(set("configurations.1.schema", "interface/open-core.json"))...),
	invalid("interface/offering-beside", schemaViolation, iface(set("service.offering", "postgresql"))...),
	invalid("interface/needs-2.6", needs26, iface(v25()...)...),
	valid("interface.apiVersion/valid", iface(set("interface.apiVersion", "catalog.pacto.trianalab.io/v1"))...),
	invalid("interface.apiVersion/invalid", schemaViolation, iface(set("interface.apiVersion", "v1"))...),
	valid("interface.kind/valid", iface(set("interface.kind", "PostgreSQL"))...),
	invalid("interface.kind/invalid", schemaViolation, iface(set("interface.kind", "postgres"))...),
	valid("interface.xrd/valid", iface(set("interface.xrd", "interface/xrd.yaml"))...),
	invalid("interface.xrd/invalid", invalidIface, iface(set("interface.xrd", "interface/missing.yaml"))...),
	valid("interface.category/valid", iface(set("interface.category", "database"))...),
	invalid("interface.category/invalid", taxonomy, iface(set("interface.category", "datastore"))...),
	valid("interface.category=database", iface(set("interface.category", "database"), set("interface.family", "relational"))...),
	valid("interface.category=cache", iface(set("interface.category", "cache"), set("interface.family", "keyValue"))...),
	valid("interface.category=messaging", iface(set("interface.category", "messaging"), set("interface.family", "queue"))...),
	valid("interface.category=storage", iface(set("interface.category", "storage"), set("interface.family", "object"))...),
	valid("interface.category=network", iface(set("interface.category", "network"), set("interface.family", "route"))...),
	valid("interface.category=identity", iface(set("interface.category", "identity"), set("interface.family", "authentication"))...),
	valid("interface.category=security", iface(set("interface.category", "security"), set("interface.family", "secrets"))...),
	valid("interface.category=observability", iface(set("interface.category", "observability"), set("interface.family", "telemetry"))...),
	valid("interface.category=compute", iface(set("interface.category", "compute"), set("interface.family", "cluster"))...),
	valid("interface.category=ai", iface(set("interface.category", "ai"), set("interface.family", "model"))...),
	valid("interface.category=platform", iface(set("interface.category", "platform"), set("interface.family", "controlPlane"))...),
	valid("interface.family/valid", iface(set("interface.family", "document"))...),
	invalid("interface.family/invalid", taxonomy, iface(set("interface.family", "stream"))...),
	valid("interface.outputs/valid", iface(del("interface.outputs.keys"))...),
	invalid("interface.outputs/invalid", schemaViolation, iface(set("interface.outputs", map[string]any{}))...),
	valid("interface.outputs.keys/valid", iface(set("interface.outputs.keys", []any{"uri", "tls.crt"}))...),
	invalid("interface.outputs.keys/invalid", schemaViolation, iface(set("interface.outputs.keys", []any{"uri", "uri"}))...),
	valid("interface.outputs.keys[]/valid", iface(set("interface.outputs.keys.0", "host"))...),
	invalid("interface.outputs.keys[]/invalid", schemaViolation, iface(set("interface.outputs.keys.0", "a b"))...),
	valid("interface.outputs.status/valid", iface(del("interface.outputs.status"))...),
	invalid("interface.outputs.status/invalid", invalidIface, iface(set("interface.outputs.status.1", map[string]any{"path": "restored", "required": false}))...),
	valid("interface.outputs.status[]/valid", iface(set("interface.outputs.status.0", map[string]any{"path": "secretName", "required": false}))...),
	invalid("interface.outputs.status[]/invalid", schemaViolation, iface(set("interface.outputs.status.0", map[string]any{"path": "secretName"}))...),
	valid("interface.outputs.status[].path/valid", iface(set("interface.outputs.status.0.path", "secretName"))...),
	invalid("interface.outputs.status[].path/invalid", schemaViolation, iface(set("interface.outputs.status.0.path", "secret name"))...),
	valid("interface.outputs.status[].required/valid", iface(set("interface.outputs.status.0.required", false))...),
	invalid("interface.outputs.status[].required/invalid", parseError, iface(set("interface.outputs.status.0.required", "always"))...),
	valid("interface.outputs.status[].echoes/valid", iface(set("interface.outputs.status.0.echoes", "storageGi"))...),
	invalid("interface.outputs.status[].echoes/invalid", invalidIface, iface(set("interface.outputs.status.0.echoes", "restore"))...),
	valid("interface.conditions/valid", iface(set("interface.conditions", []any{"Ready", "Synced"}))...),
	invalid("interface.conditions/invalid", schemaViolation, iface(set("interface.conditions", []any{"Synced"}))...),
	valid("interface.conditions[]/valid", iface(set("interface.conditions.0", "Ready"))...),
	invalid("interface.conditions[]/invalid", schemaViolation, iface(set("interface.conditions", []any{"Ready", "synced"}))...),
	valid("interface.network/valid", iface(set("interface.network", map[string]any{"port": 5432}))...),
	invalid("interface.network/invalid", schemaViolation, iface(set("interface.network", map[string]any{"protocol": "TCP"}))...),
	valid("interface.network.port/valid", iface(set("interface.network", map[string]any{"port": 6379}))...),
	invalid("interface.network.port/invalid", schemaViolation, iface(set("interface.network", map[string]any{"port": 70000}))...),
	valid("interface.network.protocol/valid", iface(set("interface.network", map[string]any{"port": 5432, "protocol": "TCP"}))...),
	invalid("interface.network.protocol/invalid", schemaViolation, iface(set("interface.network", map[string]any{"port": 5432, "protocol": "HTTP"}))...),
	valid("interface.network.protocol=TCP", iface(set("interface.network", map[string]any{"port": 5432, "protocol": "TCP"}))...),
	valid("interface.network.protocol=UDP", iface(set("interface.network", map[string]any{"port": 53, "protocol": "UDP"}))...),
	valid("interface.network.protocol=SCTP", iface(set("interface.network", map[string]any{"port": 9899, "protocol": "SCTP"}))...),
	valid("interface.serves/valid", iface(set("interface.serves", []any{serve()}))...),
	invalid("interface.serves/invalid", invalidIface, iface(set("interface.serves", []any{serve(), serve()}))...),
	valid("interface.serves[]/valid", iface(set("interface.serves", []any{serve()}))...),
	invalid("interface.serves[]/invalid", schemaViolation, iface(set("interface.serves", []any{map[string]any{"name": "otlp"}}))...),
	valid("interface.serves[].name/valid", iface(set("interface.serves", []any{serve("name", "otlp-http")}))...),
	invalid("interface.serves[].name/invalid", schemaViolation, iface(set("interface.serves", []any{serve("name", "Otlp")}))...),
	valid("interface.serves[].protocol/valid", iface(set("interface.serves", []any{serve("protocol", "http")}))...),
	invalid("interface.serves[].protocol/invalid", schemaViolation, iface(set("interface.serves", []any{serve("protocol", "tcp")}))...),
	valid("interface.serves[].protocol=http", iface(set("interface.serves", []any{serve("protocol", "http")}))...),
	valid("interface.serves[].protocol=grpc", iface(set("interface.serves", []any{serve("protocol", "grpc")}))...),
	valid("interface.serves[].port/valid", iface(set("interface.serves", []any{serve("port", 4318)}))...),
	invalid("interface.serves[].port/invalid", schemaViolation, iface(set("interface.serves", []any{serve("port", 0)}))...),
	valid("interface.serves[].route/valid", iface(set("configurations.1.schema", "interface/serves-core.json"), set("interface.serves", []any{serve("route", "route")}))...),
	invalid("interface.serves[].route/invalid", invalidIface, iface(set("interface.serves", []any{serve("route", "storageGi")}))...),
	valid("interface.serves[].allow/valid", iface(set("interface.serves", []any{serve("allow", "any")}))...),
	invalid("interface.serves[].allow/invalid", invalidIface, iface(set("interface.serves", []any{serve("allow", "storageGi")}))...),
	valid("interface.attaches/valid", iface(set("interface.attaches", map[string]any{"to": []any{"gateway", "service"}, "hint": "gateway"}))...),
	invalid("interface.attaches/invalid", schemaViolation, iface(set("interface.attaches", map[string]any{"hint": "gateway"}))...),
	valid("interface.attaches.to/valid", iface(set("interface.attaches", map[string]any{"to": []any{"relational", "environment"}}))...),
	invalid("interface.attaches.to/invalid", schemaViolation, iface(set("interface.attaches", map[string]any{"to": []any{"gateway", "gateway"}}))...),
	valid("interface.attaches.to[]/valid", iface(set("interface.attaches", map[string]any{"to": []any{"dns-record"}}))...),
	invalid("interface.attaches.to[]/invalid", schemaViolation, iface(set("interface.attaches", map[string]any{"to": []any{"Gateway"}}))...),
	valid("interface.attaches.hint/valid", iface(set("interface.attaches", map[string]any{"to": []any{"gateway", "postgresql"}, "hint": "postgresql"}))...),
	invalid("interface.attaches.hint/invalid", invalidIface, iface(set("interface.attaches", map[string]any{"to": []any{"gateway"}, "hint": "service"}))...),
	valid("interface.creates/valid", iface(set("interface.creates", []any{map[string]any{"group": "rds.aws.upbound.io"}}))...),
	invalid("interface.creates/invalid", schemaViolation, iface(set("interface.creates", []any{}))...),
	valid("interface.creates[]/valid", iface(set("interface.creates.0", map[string]any{"group": "postgresql.cnpg.io", "kind": "Cluster"}))...),
	invalid("interface.creates[]/invalid", schemaViolation, iface(set("interface.creates.0", map[string]any{"kind": "Cluster"}))...),
	invalid("interface.creates[]/core-secret", "ProducerResourceNotAllowed", iface(set("interface.creates.0", map[string]any{"group": "", "kind": "Secret"}))...),
	valid("interface.creates[].group/valid", iface(set("interface.creates.0.group", ""))...),
	invalid("interface.creates[].group/invalid", schemaViolation, iface(set("interface.creates.0.group", "Bad_Group"))...),
	valid("interface.creates[].kind/valid", iface(set("interface.creates.0.kind", "Cluster"))...),
	invalid("interface.creates[].kind/invalid", schemaViolation, iface(set("interface.creates.0.kind", "cluster"))...),
	valid("service.implements/valid", set("service.implements", map[string]any{"ref": interfaceRef})),
	invalid("service.implements/invalid", schemaViolation, iface(set("service.implements", map[string]any{"ref": interfaceRef}))...),
	invalid("service.implements/needs-2.6", needs26, append(v25(), set("service.implements", map[string]any{"ref": interfaceRef}))...),
	valid("service.implements.ref/valid", set("service.implements", map[string]any{"ref": "oci://registry.acme.io/catalog/interfaces/postgresql:1.0.0"})),
	invalid("service.implements.ref/invalid", schemaViolation, set("service.implements", map[string]any{"ref": ""})),
	valid("service.implements.adapter/valid", del("service.offering"), set("service.implements", map[string]any{"ref": interfaceRef, "adapter": "awsRds"})),
	invalid("service.implements.adapter/invalid", schemaViolation, del("service.offering"), set("service.implements", map[string]any{"ref": interfaceRef, "adapter": "aws-rds"})),
	invalid("service.implements.adapter/offering-beside", schemaViolation, set("service.implements", map[string]any{"ref": interfaceRef, "adapter": "awsRds"})),
	valid("service.parts/valid", set("service.parts", parts())),
	invalid("service.parts/invalid", schemaViolation, set("service.parts", parts()[:1])),
	invalid("service.parts/beside-implements", schemaViolation, set("service.parts", parts()), set("service.implements", map[string]any{"ref": interfaceRef})),
	invalid("service.parts/needs-2.6", needs26, append(v25(), set("service.parts", parts()))...),
	valid("service.parts[]/valid", set("service.parts", parts()), del("service.parts.1.values")),
	invalid("service.parts[]/invalid", schemaViolation, set("service.parts", parts()), del("service.parts.1.ref")),
	valid("service.parts[].name/valid", set("service.parts", parts()), set("service.parts.1.name", "edge-route")),
	invalid("service.parts[].name/invalid", schemaViolation, set("service.parts", parts()), set("service.parts.1.name", "Route")),
	invalid("service.parts[].name/duplicate", "DUPLICATE_PART_NAME", set("service.parts", parts()), set("service.parts.1.name", "db")),
	valid("service.parts[].ref/valid", set("service.parts", parts())),
	invalid("service.parts[].ref/invalid", schemaViolation, set("service.parts", parts()), set("service.parts.1.ref", "oci://registry.acme.io/http-route:1.0.0")),
	valid("service.parts[].values/valid", set("service.parts", parts()), set("service.parts.1.values", map[string]any{"host": "shop.acme.io"})),
	invalid("service.parts[].values/invalid", parseError, set("service.parts", parts()), set("service.parts.1.values", "host")),
	valid("service.parts[].open/valid", set("service.parts", parts()), set("service.parts.1.open", []any{"host"})),
	invalid("service.parts[].open/invalid", schemaViolation, set("service.parts", parts()), set("service.parts.1.open", []any{"host", "host"})),
	valid("service.parts[].open[]/valid", set("service.parts", parts()), set("service.parts.0.open", []any{"storage.sizeGi"})),
	invalid("service.parts[].open[]/invalid", schemaViolation, set("service.parts", parts()), set("service.parts.0.open", []any{""})),
}

// parts is a composed offering's two parts (D3), each pinned by digest.
func parts() []any {
	pin := "@sha256:" + strings.Repeat("a", 64)
	return []any{map[string]any{"name": "db", "ref": "oci://registry.acme.io/postgresql" + pin, "values": map[string]any{"storageGi": 20}, "open": []any{"storageGi"}},
		map[string]any{"name": "route", "ref": "oci://registry.acme.io/http-route" + pin, "values": map[string]any{"gateway": "edge"}}}
}

// partOfRef turns the base contract's first configuration into a part of
// claim: a reference to an offering beside partOf.
func partOfRef(claim string) []fcOp {
	return []fcOp{del("environments"), del("service.offering"), del("configurations.0.schema"), del("configurations.0.values"), set("configurations.0.ref", "plain-offering"), set("configurations.0.partOf", claim)}
}

// interfaceRef is a canonical interface pinned by digest.
const interfaceRef = "oci://ghcr.io/trianalab/pacto/catalog/interfaces/postgresql@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// iface turns the base contract into a canonical interface: no offering, a
// provisioning core and the interface block over the embedded XRD, then
// applies more.
func iface(more ...fcOp) []fcOp {
	return append([]fcOp{del("service.offering"),
		set("configurations.1", map[string]any{"name": "provisioning", "schema": "interface/core.json", "required": false}),
		set("interface", map[string]any{"apiVersion": "catalog.pacto.trianalab.io/v1", "kind": "PostgreSQL", "xrd": "interface/xrd.yaml",
			"category": "database", "family": "relational",
			"outputs":    map[string]any{"keys": []any{"uri"}, "status": []any{map[string]any{"path": "secretName", "required": true}}},
			"conditions": []any{"Ready"}, "creates": []any{map[string]any{"group": "postgresql.cnpg.io"}}})}, more...)
}

// serve is an interface.serves entry, with each key/value pair of kv set.
func serve(kv ...any) map[string]any {
	out := map[string]any{"name": "otlp", "protocol": "grpc", "port": 4317}
	for i := 0; i+1 < len(kv); i += 2 {
		out[kv[i].(string)] = kv[i+1]
	}
	return out
}

// v25 turns the base contract into 2.5, removing the 2.6-only fields it
// declares.
func v25() []fcOp {
	return []fcOp{set("pactoVersion", "2.5"), del("service.template.ladder"), del("service.template.skeletons"), del("service.origin.skeleton"), del("publish.artifacts.3.scan")}
}

// envRef turns the first configuration into a claim of the bundle's
// plain-offering, whose outputs give the key uri, read with env.
func envRef(env map[string]any) []fcOp {
	return []fcOp{del("environments"), del("service.offering"), del("configurations.0.schema"), del("configurations.0.values"), set("configurations.0.ref", "plain-offering"), set("configurations.0.env", env)}
}

// envOffering is an environment offering the bundle's env-offering folder
// holds: a cluster-producing offering with a closed parameter schema.
func envOffering() map[string]any {
	return map[string]any{"ref": "env-offering", "compatibility": "^1.0.0", "values": map[string]any{"target": "in-cluster"}}
}

// envNeeds24 turns the base contract into 2.3, keeping key alone of the
// environment fields 2.4 adds.
func envNeeds24(key string) []fcOp {
	ops := []fcOp{set("pactoVersion", "2.3"), del("interfaces.0.port"), del("breaks"), del("service.template"), del("service.origin"), del("service.lifecycle"),
		del("service.domain"), del("service.offering"), del("service.summary")}
	for _, k := range []string{"lifetime", "expires", "owner"} {
		if k != key {
			ops = append(ops, del("environments.0."+k))
		}
	}
	return ops
}

// manyPlugins returns n distinct service.template plugins.
func manyPlugins(n int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = map[string]any{"name": "p" + strconv.Itoa(i)}
	}
	return out
}

// fieldCoverageBase declares every field of the v2.6 schema at least once
// (publish.sign declares one of its three ways; the cases cover the others; a
// ref configuration with values needs a registry, so the
// configurations[].configuration cases add the selector themselves).
const fieldCoverageBase = `pactoVersion: "2.6"
service:
  name: orders
  version: 1.0.0
  domain: commerce
  offering: shared-config
  summary: Orders API for the storefront
  template:
    plugins:
      - name: dockerfile
        description: A Dockerfile for a Go HTTP service
      - name: github-actions
        description: A CI workflow that validates and publishes the contract
        options: {go-version: "1.27"}
    ladder: web
    skeletons:
      - id: go
        name: Go
        ref: skeletons/go
      - id: python
        ref: oci://ghcr.io/acme/skeletons/python@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
  origin:
    ref: oci://ghcr.io/acme/paths/http-service:1.0.0
    digest: sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
    skeleton: go
  lifecycle:
    deprecated: "2026-01-01"
    sunset: "2027-01-01"
    successor: oci://ghcr.io/acme/orders-v2
  owner:
    team: payments
    dri: alice
    contacts:
      - type: email
        value: team@example.com
        purpose: ownership
interfaces:
  - name: api
    type: openapi
    ref: interfaces/openapi.yaml
    visibility: internal
    lifecycle:
      deprecated: "2026-01-15"
      sunset: "2099-12-31"
      successor: oci://ghcr.io/acme/orders-v2
    guarantees:
      profile: "1"
      delivery: at-least-once
      ordering: per-key
      dedupeWindow: 5m
      retention: 24h
      idempotent: true
      timeout: 2s
    compatibilityEpoch: 1
    port: 8080
configurations:
  - name: app
    schema: configuration/schema.json
    values:
      port: 8080
    required: true
environments:
  - name: staging
    file: environments/staging.yaml
    lifetime: temporary
    expires: 2099-01-01T00:00:00Z
    owner:
      team: perf
      dri: bob
      contacts:
        - type: chat
          value: "#perf"
          purpose: support
policies:
  - name: base
    schema: policy/schema.json
    target: contract
dependencies:
  - name: payments
    ref: oci://ghcr.io/acme/payments-pacto@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
    required: true
    compatibility: ^1.0.0
  - name: ledger
    ref: ./ledger
    required: true
    compatibility: ^1.0.0
    requires:
      - interface: events
        profile: "1"
        delivery: at-least-once
        ordering: per-key
        dedupeWindow: 5m
        retention: 24h
        idempotent: true
        timeout: 5s
breaks:
  - consumers: [reports]
    reason: Amounts move from cents to euros
    expires: "2099-12-31"
state:
  type: stateful
  persistence:
    scope: local
    durability: persistent
  dataCriticality: high
workload: service
capabilities:
  - type: health
    binding:
      type: http
      interface: api
      path: /healthz
  - type: extension
    ref: acme.io/backup
readiness:
  minScore: 50
  expires: "2099-12-31"
  partialCredit: 0.5
  history:
    - date: "2026-01-01"
      version: 1.0.0
      author: alice
      description: first assessment
  claims:
    - id: dashboards
      type: url
      category: observability
      status: done
      evidence: https://example.com/d
      weight: 50
      description: dashboards exist
publish:
  bundle: oci://ghcr.io/acme/pacto/orders
  deploy: manifests
  artifacts:
    - name: api
      type: image
      ref: oci://ghcr.io/acme/orders
      build:
        dockerfile:
          context: .
          file: Dockerfile
          platforms: [linux/amd64]
    - name: chart
      type: chart
      ref: oci://ghcr.io/acme/charts/orders
      build:
        command: [./package-chart.sh]
    - name: manifests
      type: manifests
      ref: oci://ghcr.io/acme/deploy/orders
      build:
        command: [./render.sh]
    - name: worker
      type: image
      ref: oci://ghcr.io/acme/orders-worker
      build:
        command: [./build-worker.sh]
      sbom: sbom/worker.spdx.json
      scan: scan/worker.sarif
  sign:
    key: cosign.key
    transparencyLog: false
checks:
  - name: evals
    file: evals/suite.yaml
metadata:
  tier: gold
extensions:
  acme:
    enabled: true
`

var fieldCoverageFiles = map[string]string{
	"interfaces/openapi.yaml":          "openapi: 3.0.3\ninfo: {title: orders, version: 1.0.0}\npaths: {}\n",
	"interfaces/asyncapi.yaml":         "asyncapi: 2.6.0\ninfo: {title: orders, version: 1.0.0}\nchannels: {}\n",
	"interfaces/orders.proto":          "syntax = \"proto3\";\npackage orders;\n",
	"interfaces/tools.json":            `{"tools":[{"name":"refund","inputSchema":{"type":"object"}}]}`,
	"evals/suite.yaml":                 "cases: []\n",
	"environments/staging.yaml":        "app:\n  port: 9090\n",
	"environments/production.json":     `{"app": {"port": 443}}`,
	"environments/broken.yaml":         "app:\n  port: high\n",
	"environments/typo.yaml":           "apps:\n  port: 9090\n",
	"environments/runtime.yaml":        "runtime:\n  port: 9090\n",
	"configuration/schema.json":        `{"type":"object","additionalProperties":false,"properties":{"port":{"type":"integer"}}}`,
	"policy/schema.json":               `{"type":"object","required":["service"]}`,
	"policy-bundle/pacto.yaml":         "pactoVersion: \"2.0\"\nservice:\n  name: platform-policy\n  version: 1.0.0\n",
	"policy-bundle/policy/schema.json": `{"type":"object","required":["service"]}`,
	"env-offering/pacto.yaml": "pactoVersion: \"2.6\"\nservice:\n  name: environment-vcluster\n  version: 1.0.0\n  offering: environment-vcluster\n" +
		"capabilities:\n  - {type: extension, ref: pacto.trianalab.io/cluster}\nconfigurations:\n  - name: environment\n    schema: configuration/schema.json\n",
	"env-offering/configuration/schema.json":   `{"type":"object","additionalProperties":false,"properties":{"target":{"type":"string","enum":["in-cluster"]},"size":{"type":"integer","minimum":1,"maximum":4}}}`,
	"plain-offering/pacto.yaml":                "pactoVersion: \"2.6\"\nservice:\n  name: postgresql\n  version: 1.0.0\n  offering: postgresql\nconfigurations:\n  - name: db\n    schema: configuration/schema.json\n",
	"plain-offering/configuration/schema.json": `{"type":"object","additionalProperties":false,"properties":{"target":{"type":"string"},"size":{"type":"integer"}}}`,
	"plain-offering/producers.yaml":            "outputs: {keys: [uri], secret: '{name}-app'}\n",
	"ledger/pacto.yaml": "pactoVersion: \"2.2\"\nservice:\n  name: ledger\n  version: 1.0.0\ninterfaces:\n  - name: events\n    type: asyncapi\n    ref: events.yaml\n" +
		"    guarantees: {delivery: at-least-once, ordering: per-key, dedupeWindow: 10m, retention: 168h, idempotent: true, timeout: 2s}\n",
	"interface/core.json": `{"type":"object","additionalProperties":false,"required":["class"],"properties":{` +
		`"class":{"type":"string","enum":["small","large"],"x-pacto-tier":"contract"},` +
		`"storageGi":{"type":"integer","default":10,"x-pacto-tier":"tunable"},"extensions":{"type":"object"}}}`,
	"interface/serves-core.json": `{"type":"object","additionalProperties":false,"required":["class"],"properties":{` +
		`"class":{"type":"string","enum":["small","large"],"x-pacto-tier":"contract"},` +
		`"route":{"type":"string","x-pacto-dependency":"grpc-route","x-pacto-tier":"contract"},"extensions":{"type":"object"}}}`,
	"interface/open-core.json": `{"type":"object","additionalProperties":false,"required":["class"],"properties":{` +
		`"class":{"type":"string","enum":["small","large"],"x-pacto-tier":"contract"}}}`,
	"interface/xrd.yaml": "apiVersion: apiextensions.crossplane.io/v2\nkind: CompositeResourceDefinition\nmetadata: {name: postgresqls.catalog.pacto.trianalab.io}\n" +
		"spec:\n  group: catalog.pacto.trianalab.io\n  names: {kind: PostgreSQL, plural: postgresqls}\n  versions:\n    - name: v1\n      schema:\n        openAPIV3Schema:\n" +
		"          type: object\n          properties:\n            spec: {type: object, properties: {storageGi: {type: integer}, route: {type: string}}}\n" +
		"            status: {type: object, properties: {secretName: {type: string}}}\n",
	"policy/strict.json": `{"type":"object","required":["service"],"properties":{"service":{"required":["owner"],"properties":{"owner":{"required":["oncall"]}}}}}`,
}

func fieldCoverageDoc(t *testing.T) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(fieldCoverageBase), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

// applyOp walks a dotted path through decoded YAML. A numeric segment indexes an array and may append
// one element past the end; the last segment is set or deleted.
func applyOp(t *testing.T, doc map[string]any, op fcOp) {
	t.Helper()
	segs := strings.Split(op.path, ".")
	var parent any = doc
	for _, s := range segs[:len(segs)-1] {
		switch p := parent.(type) {
		case map[string]any:
			parent = p[s]
		case []any:
			i, _ := strconv.Atoi(s)
			parent = p[i]
		}
		if parent == nil {
			t.Fatalf("path %q: segment %q does not exist", op.path, s)
		}
	}
	last := segs[len(segs)-1]
	switch p := parent.(type) {
	case map[string]any:
		if op.del {
			delete(p, last)
		} else {
			p[last] = op.value
		}
	case []any:
		i, _ := strconv.Atoi(last)
		if op.del {
			t.Fatalf("path %q: deleting array items is not supported", op.path)
		}
		if i == len(p) {
			// Appending changes the slice header, so write it back through the grandparent.
			applyOp(t, doc, fcOp{path: strings.Join(segs[:len(segs)-1], "."), value: append(p, op.value)})
			return
		}
		p[i] = op.value
	}
}

type fcResult struct {
	Valid    bool
	Errors   []fcFinding
	Warnings []fcFinding
}

type fcFinding struct {
	Path, Code, Message string
}

func hasFindingCode(fs []fcFinding, code string) bool {
	for _, f := range fs {
		if f.Code == code {
			return true
		}
	}
	return false
}

func validateDoc(t *testing.T, doc map[string]any, resolver bool) fcResult {
	t.Helper()
	dir := t.TempDir()
	data, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"pacto.yaml": string(data)}
	for k, v := range fieldCoverageFiles {
		files[k] = v
	}
	for name, content := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var reg *testRegistry
	if resolver {
		reg = newTestRegistry(t)
	}
	out, _ := runCommand(t, reg, "validate", "--output-format", "json", dir)
	var res fcResult
	if err := json.NewDecoder(bytes.NewReader([]byte(out))).Decode(&res); err != nil {
		t.Fatalf("decode validate output: %v\n%s", err, out)
	}
	return res
}
