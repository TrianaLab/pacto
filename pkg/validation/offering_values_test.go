package validation

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/finding"
)

// offeringValuesSchema is a closed offering schema: classes, a tunable
// bounded integer, an untiered enum, a tunable boolean, a nested object and
// sensitive fields.
const offeringValuesSchema = `{
  "type": "object", "additionalProperties": false,
  "properties": {
    "class": {"type": "string", "enum": ["small", "large"]},
    "storageGi": {"type": "integer", "minimum": 10, "maximum": 500, "x-pacto-tier": "tunable"},
    "engine": {"type": "string", "enum": ["postgres"]},
    "backups": {"type": "boolean", "x-pacto-tier": "tunable"},
    "version": {"type": "string", "const": "16"},
    "replicas": {"type": "integer", "exclusiveMinimum": 0},
    "tls": {"type": "object", "additionalProperties": false, "required": ["mode"],
      "properties": {"mode": {"type": "string", "enum": ["off", "require"]}}},
    "label": {"type": "string", "oneOf": [{"type": "string"}, {"minLength": 1}]},
    "zones": {"type": "array", "maxItems": 2, "items": {"type": "string", "enum": ["a", "b", "c"]}},
    "password": {"type": "string", "writeOnly": true},
    "admin": {"type": "object", "writeOnly": true, "additionalProperties": false, "properties": {"user": {"type": "string"}}},
    "dbPassword": {"type": "string"}
  }
}`

func decodeSchema(t *testing.T, text string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

// wantRefusal is the part of an OfferingValueRefusal a row asserts.
type wantRefusal struct {
	code    finding.Code
	field   string
	closest any
	allowed []any
}

func short(rs []OfferingValueRefusal) []wantRefusal {
	var out []wantRefusal
	for _, r := range rs {
		out = append(out, wantRefusal{r.Code, r.Field, r.Closest, r.Allowed})
	}
	return out
}

func TestBlockFindings(t *testing.T) {
	schema := decodeSchema(t, offeringValuesSchema)
	for _, tc := range []struct {
		name   string
		values map[string]any
		perEnv map[string]map[string]any
		want   []wantRefusal
	}{
		{"above the maximum", map[string]any{"storageGi": 900}, nil,
			[]wantRefusal{{finding.CodeParameterOutOfRange, "values.storageGi", float64(500), nil}}},
		{"below the minimum", map[string]any{"storageGi": 2}, nil,
			[]wantRefusal{{finding.CodeParameterOutOfRange, "values.storageGi", float64(10), nil}}},
		{"class not offered", map[string]any{"class": "medium"}, nil,
			[]wantRefusal{{finding.CodeClassNotOffered, "values.class", "small", []any{"small", "large"}}}},
		{"near undeclared name", map[string]any{"storegeGi": 20}, nil,
			[]wantRefusal{{finding.CodeParameterNotDeclared, "values.storegeGi", "storageGi", nil}}},
		{"far undeclared name", map[string]any{"zzz": 1}, nil,
			[]wantRefusal{{finding.CodeParameterNotDeclared, "values.zzz", nil, nil}}},
		{"enum miss", map[string]any{"engine": "mysql"}, nil,
			[]wantRefusal{{finding.CodeParameterOutOfRange, "values.engine", "postgres", []any{"postgres"}}}},
		{"const miss", map[string]any{"version": "15"}, nil,
			[]wantRefusal{{finding.CodeParameterOutOfRange, "values.version", "16", nil}}},
		{"wrong type has no closest", map[string]any{"backups": "yes"}, nil,
			[]wantRefusal{{finding.CodeParameterOutOfRange, "values.backups", nil, nil}}},
		{"exclusive bound has no closest", map[string]any{"replicas": 0}, nil,
			[]wantRefusal{{finding.CodeParameterOutOfRange, "values.replicas", nil, nil}}},
		{"an array bound", map[string]any{"zones": []any{"a", "b", "c"}}, nil,
			[]wantRefusal{{finding.CodeParameterOutOfRange, "values.zones", nil, nil}}},
		{"a keyword no parameter code covers still refuses", map[string]any{"label": "x"}, nil,
			[]wantRefusal{{finding.CodeParameterOutOfRange, "values.label", nil, nil}}},
		{"untiered per environment reads contract", nil, map[string]map[string]any{"prod": {"engine": "postgres"}},
			[]wantRefusal{{finding.CodeTierNotTunable, "environments[prod].values.engine", nil, nil}}},
		{"tunable per environment passes", nil, map[string]map[string]any{"prod": {"storageGi": 50}}, nil},
		{"a missing required value", map[string]any{"tls": map[string]any{}}, nil,
			[]wantRefusal{{finding.CodeParameterRequired, "values.tls.mode", nil, nil}}},
		{"a required value an environment sets is judged merged", map[string]any{"tls": map[string]any{}}, map[string]map[string]any{"prod": {"tls": map[string]any{"mode": "require"}}},
			[]wantRefusal{{finding.CodeTierNotTunable, "environments[prod].values.tls.mode", nil, nil}}},
		{"valid set", map[string]any{"class": "large", "storageGi": 100, "engine": "postgres", "backups": true}, nil, nil},
		{"several bad values in field order", map[string]any{"zzz": 1, "class": "medium", "storageGi": 900},
			map[string]map[string]any{"prod": {"storageGi": 1}, "dev": {"engine": "postgres"}},
			[]wantRefusal{
				{finding.CodeTierNotTunable, "environments[dev].values.engine", nil, nil},
				{finding.CodeParameterOutOfRange, "environments[prod].values.storageGi", float64(10), nil},
				{finding.CodeClassNotOffered, "values.class", "small", []any{"small", "large"}},
				{finding.CodeParameterOutOfRange, "values.storageGi", float64(500), nil},
				{finding.CodeParameterNotDeclared, "values.zzz", nil, nil},
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := short(BlockFindings(schema, tc.values, tc.perEnv, nil, nil))
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %#v\nwant %#v", got, tc.want)
			}
		})
	}
}

func TestCheckOfferingValuesMessages(t *testing.T) {
	schema := decodeSchema(t, offeringValuesSchema)
	got := BlockFindings(schema, map[string]any{"storageGi": 900, "class": "medium", "zzz": 1},
		map[string]map[string]any{"prod": {"engine": "postgres"}}, nil, nil)
	for i, want := range []string{
		"environments[prod].values.engine is contract-tier in this offering, so it cannot change per environment: set it once in values, or ask the offering owner to mark it x-pacto-tier: tunable",
		"values.class names a class this offering does not offer: use one of small, large",
		"values.storageGi is outside this offering's parameters: use a value of type integer, >= 10, <= 500",
		"values.zzz is not a parameter of this offering",
	} {
		if got[i].Message != want {
			t.Errorf("message %d = %q, want %q", i, got[i].Message, want)
		}
	}
}

func TestCheckOfferingValuesRefusesSensitiveLiteral(t *testing.T) {
	schema := decodeSchema(t, offeringValuesSchema)
	got := BlockFindings(schema, map[string]any{
		"password": 12345, "admin": map[string]any{"user": "root-secret"}, "dbPassword": "s3cr3t", "unsetPassword": nil,
	}, map[string]map[string]any{"prod": {"password": "hunter2"}}, nil, nil)
	want := []wantRefusal{
		{finding.CodeParameterSensitive, "environments[prod].values.password", nil, nil},
		{finding.CodeParameterSensitive, "values.admin.user", nil, nil},
		{finding.CodeParameterSensitive, "values.dbPassword", nil, nil},
		{finding.CodeParameterSensitive, "values.password", nil, nil},
		{finding.CodeParameterNotDeclared, "values.unsetPassword", nil, nil}, // a null sets no literal
	}
	if !reflect.DeepEqual(short(got), want) {
		t.Fatalf("got %#v\nwant %#v", short(got), want)
	}
	for _, r := range got[:4] {
		if !strings.HasSuffix(r.Message, " is sensitive: set it through a Secret reference, never a literal") {
			t.Errorf("message %q", r.Message)
		}
		for _, secret := range []string{"hunter2", "root-secret", "s3cr3t"} {
			if strings.Contains(r.Message, secret) {
				t.Errorf("message %q echoes the value", r.Message)
			}
		}
	}
}

// TestCheckOfferingValuesAcceptsSecretReference: a sensitive field set to
// a Secret reference is no literal and no violation, a writeOnly object
// included; a per-environment reference still needs a tunable field, and
// a malformed reference is still refused.
func TestCheckOfferingValuesAcceptsSecretReference(t *testing.T) {
	schema := decodeSchema(t, offeringValuesSchema)
	ref := func(name string) map[string]any {
		return map[string]any{"secretKeyRef": map[string]any{"name": name, "key": "k"}}
	}
	got := BlockFindings(schema, map[string]any{"password": ref("pg"), "admin": ref("admin"), "dbPassword": ref("db")},
		map[string]map[string]any{"prod": {"password": ref("pg-prod")}}, nil, nil)
	want := []wantRefusal{{finding.CodeTierNotTunable, "environments[prod].values.password", nil, nil}}
	if !reflect.DeepEqual(short(got), want) {
		t.Fatalf("got %#v\nwant %#v", short(got), want)
	}
	for _, bad := range []map[string]any{{"name": "pg"}, {"name": "<secret>", "key": "k"}, {"name": "pg", "key": "a/b"}} {
		if got := BlockFindings(schema, map[string]any{"password": map[string]any{"secretKeyRef": bad}}, nil, nil, nil); len(got) == 0 {
			t.Fatalf("%v passed", bad)
		}
	}
}

// TestSecretReferenceHidesConstraint: a Secret reference on a field whose
// schema constrains its value (an enum, a list) is noted, never a pass:
// the value behind the Secret is not read, so it is not checked.
func TestSecretReferenceHidesConstraint(t *testing.T) {
	schema := decodeSchema(t, `{"type":"object","additionalProperties":false,"properties":{
	  "keyAlgorithm":{"type":"string","enum":["RSA","ECDSA"]},
	  "host":{"type":"string","writeOnly":true,"x-pacto-allowed":"domains"},
	  "token":{"type":"string"}}}`)
	ref := map[string]any{"secretKeyRef": map[string]any{"name": "s", "key": "k"}}
	got := BlockFindings(schema, map[string]any{"keyAlgorithm": ref, "host": ref, "token": ref}, nil, nil, &AllowedLists{Domains: []string{"apps.acme.io"}})
	var fields []string
	for _, f := range got {
		if f.Code != finding.CodeSecretValueUnchecked || !strings.Contains(f.Message, "Secret s, whose value Pacto never reads") {
			t.Fatalf("got %+v", got)
		}
		fields = append(fields, f.Field)
	}
	if !reflect.DeepEqual(fields, []string{"values.host", "values.keyAlgorithm"}) {
		t.Fatalf("fields = %v", fields)
	}
}

func TestCheckOfferingValuesNested(t *testing.T) {
	schema := decodeSchema(t, offeringValuesSchema)
	got := short(BlockFindings(schema, map[string]any{"tls": map[string]any{"mode": "strict", "mdoe": "x"}}, nil, nil, nil))
	want := []wantRefusal{
		{finding.CodeParameterNotDeclared, "values.tls.mdoe", "mode", nil},
		{finding.CodeParameterOutOfRange, "values.tls.mode", "off", []any{"off", "require"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v\nwant %#v", got, want)
	}
	// A violation of the whole set names the values themselves.
	root := decodeSchema(t, `{"type": "object", "additionalProperties": false, "maxProperties": 1,
	  "properties": {"a": {"type": "string"}, "b": {"type": "string"}}}`)
	if got := short(BlockFindings(root, map[string]any{"a": "x", "b": "y"}, nil, nil, nil)); !reflect.DeepEqual(got, []wantRefusal{{finding.CodeParameterOutOfRange, "values", nil, nil}}) {
		t.Fatalf("root: got %#v", got)
	}
}

func TestCheckOfferingValuesOpenSchemaRefusesAll(t *testing.T) {
	for name, text := range map[string]string{
		"open":       `{"type": "object", "properties": {"storageGi": {"type": "integer"}}}`,
		"unreadable": `{"type": "object", "additionalProperties": false, "properties": {"size": {"type": "string", "pattern": "("}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			got := BlockFindings(decodeSchema(t, text), map[string]any{"storageGi": 20}, nil, nil, nil)
			if len(got) != 1 || got[0].Code != "OfferingSchemaOpen" || got[0].Field != "values" ||
				!strings.HasSuffix(got[0].Message, ": its owner fixes it before anyone consumes it") {
				t.Fatalf("got %#v", got)
			}
		})
	}
}

// TestTargetOutsideListIsTargetNotAllowed: a value outside the enum of a
// parameter marked x-pacto-provider-config is TargetNotAllowed, naming the
// targets the offering lists; the same enum unmarked is ParameterOutOfRange.
func TestTargetOutsideListIsTargetNotAllowed(t *testing.T) {
	schema := func(marked bool) map[string]any {
		node := map[string]any{"type": "string", "enum": []any{"in-cluster", "prod-eu"}, "x-pacto-tier": "tunable"}
		if marked {
			node["x-pacto-provider-config"] = map[string]any{"apiVersion": "aws.upbound.io/v1beta1", "kind": "ProviderConfig"}
		}
		return map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{"target": node}}
	}
	for marked, code := range map[bool]string{true: "TargetNotAllowed", false: "ParameterOutOfRange"} {
		got := BlockFindings(schema(marked), map[string]any{"target": "prod-us"}, nil, nil, nil)
		if len(got) != 1 || string(got[0].Code) != code || marked && got[0].Message != "values.target names a target this offering does not list: use one of in-cluster, prod-eu" {
			t.Errorf("marked %v: %+v", marked, got)
		}
	}
}
