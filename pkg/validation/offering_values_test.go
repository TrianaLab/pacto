package validation

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6/kind"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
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
			[]wantRefusal{{finding.CodeClassNotOffered, "values.class", nil, []any{"small", "large"}}}},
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
				{finding.CodeClassNotOffered, "values.class", nil, []any{"small", "large"}},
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
		"The field environments[prod].values.engine is contract-tier in this offering, so it cannot change per environment: set it once in values, or ask the offering owner to mark it x-pacto-tier: tunable.",
		"The field values.class names a class this offering does not offer: use one of small, large.",
		"The field values.storageGi is outside this offering's parameters: use a value of type integer, >= 10, <= 500.",
		"The field values.zzz is not a parameter of this offering.",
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
		if !strings.HasSuffix(r.Message, " is sensitive: set it through a Secret reference, never a literal.") {
			t.Errorf("message %q", r.Message)
		}
		for _, secret := range []string{"hunter2", "root-secret", "s3cr3t"} {
			if strings.Contains(r.Message, secret) {
				t.Errorf("message %q echoes the value", r.Message)
			}
		}
	}
}

// TestCheckOfferingValuesNumberIsNoCredentialByName: a key whose name reads
// as sensitive (maxContextTokens holds "token") with a number or a flag is no
// credential: only a string literal is refused by its name; a writeOnly field
// is refused whatever it holds.
func TestCheckOfferingValuesNumberIsNoCredentialByName(t *testing.T) {
	schema := decodeSchema(t, `{"type": "object", "additionalProperties": false, "properties": {
    "maxContextTokens": {"type": "integer"}, "rotateKeys": {"type": "boolean"}, "apiToken": {"type": "string"}}}`)
	got := BlockFindings(schema, map[string]any{"maxContextTokens": 8192, "rotateKeys": true, "apiToken": "abc"}, nil, nil, nil)
	want := []wantRefusal{{finding.CodeParameterSensitive, "values.apiToken", nil, nil}}
	if !reflect.DeepEqual(short(got), want) {
		t.Fatalf("got %#v\nwant %#v", short(got), want)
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
	  "cert":{"type":"string","writeOnly":true,"x-pacto-dependency":"certificate"},
	  "token":{"type":"string"}}}`)
	ref := map[string]any{"secretKeyRef": map[string]any{"name": "s", "key": "k"}}
	got := BlockFindings(schema, map[string]any{"keyAlgorithm": ref, "host": ref, "token": ref, "cert": ref}, nil, nil, &AllowedLists{Domains: []string{"apps.acme.io"}})
	var fields []string
	for _, f := range got {
		if f.Code != finding.CodeSecretValueUnchecked || !strings.Contains(f.Message, "Secret s, whose value Pacto never reads") {
			t.Fatalf("got %+v", got)
		}
		fields = append(fields, f.Field)
	}
	if !reflect.DeepEqual(fields, []string{"values.cert", "values.host", "values.keyAlgorithm"}) {
		t.Fatalf("fields = %v", fields)
	}
}

func TestCheckOfferingValuesNested(t *testing.T) {
	schema := decodeSchema(t, offeringValuesSchema)
	got := short(BlockFindings(schema, map[string]any{"tls": map[string]any{"mode": "strict", "mdoe": "x"}}, nil, nil, nil))
	want := []wantRefusal{
		{finding.CodeParameterNotDeclared, "values.tls.mdoe", "mode", nil},
		{finding.CodeParameterOutOfRange, "values.tls.mode", nil, []any{"off", "require"}},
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
				!strings.HasSuffix(got[0].Message, ": its owner fixes it before anyone consumes it.") {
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
		if len(got) != 1 || string(got[0].Code) != code || marked && got[0].Message != "The field values.target names a target this offering does not list: use one of in-cluster, prod-eu." {
			t.Errorf("marked %v: %+v", marked, got)
		}
	}
}

// TestBlockFindingsRefuseABadKeyAtTheKey: a key that breaks its object's
// propertyNames is refused at that key, once in each object holding it,
// naming the form of the keys with an example.
func TestBlockFindingsRefuseABadKeyAtTheKey(t *testing.T) {
	schema := map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{"ladders": map[string]any{"type": "array", "items": map[string]any{
		"type": "object", "additionalProperties": false, "properties": map[string]any{"name": map[string]any{"type": "string"}, "gates": map[string]any{"type": "object",
			"additionalProperties": map[string]any{"type": "string"}, "maxProperties": 20,
			"propertyNames": map[string]any{"pattern": "^[a-z]+>[a-z]+$", "description": "<from>><to>", "examples": []any{"staging>production"}}}}}}}}
	values := map[string]any{"ladders": []any{map[string]any{"name": "a", "gates": map[string]any{"production": "g"}},
		map[string]any{"name": "b", "gates": map[string]any{"production": "g", "dev>staging": "g"}}}}
	got := BlockFindings(schema, values, nil, ConfigRefs{}, nil)
	want := " is not a key this offering's parameters take: use a key <from>><to>, matching ^[a-z]+>[a-z]+$, such as staging>production."
	if len(got) != 2 || got[0].Field != "values.ladders.0.gates.production" || got[1].Field != "values.ladders.1.gates.production" ||
		got[0].Code != finding.CodeParameterOutOfRange || got[0].Message != "The field "+got[0].Field+want {
		t.Fatalf("%+v", got)
	}
}

// TestKeyHolders: the objects holding a key are walked from the schema
// path through properties and items; any other keyword falls back to the
// reported location.
func TestKeyHolders(t *testing.T) {
	values := map[string]any{"bad": 1, "l": []any{map[string]any{"g": map[string]any{"bad": 1}}, map[string]any{"g": map[string]any{"ok": 1}}}}
	if got := keyHolders(values, "s.json#/properties/l/items/properties/g/propertyNames", "bad", nil); len(got) != 1 || strings.Join(got[0], ".") != "l.0.g" {
		t.Fatalf("items: %v", got)
	}
	if got := keyHolders(values, "s.json#/propertyNames", "bad", nil); len(got) != 1 || len(got[0]) != 0 {
		t.Fatalf("root: %v", got)
	}
	if got := keyHolders(values, "s.json#/$defs/g/propertyNames", "bad", []string{"x"}); len(got) != 1 || got[0][0] != "x" {
		t.Fatalf("fallback: %v", got)
	}
}

// TestKeyBound: the keys an object takes, from its propertyNames, or the
// schema when it says nothing.
func TestKeyBound(t *testing.T) {
	doc := map[string]any{"properties": map[string]any{"m": map[string]any{"propertyNames": map[string]any{"maxLength": 3.0}}}}
	if got := keyBound(doc, []string{"m"}); got != "at most 3 characters long" {
		t.Fatalf("got %q", got)
	}
	if got := keyBound(doc, nil); got != "the schema allows" {
		t.Fatalf("got %q", got)
	}
	r := ResolvedConfigRef{Ref: "oci://r/pg:1.0.0", Offering: &contract.Contract{Service: contract.Service{Name: "pg"}}}
	if got := nextStep(string(finding.CodeParameterOutOfRange), r, 0, doc, []string{"m", "abcd"}, "", &kind.PropertyNames{Property: "abcd"}); got != "rename it to a key at most 3 characters long; pacto block get oci://r/pg:1.0.0 --detail input_schema lists the parameters" {
		t.Fatalf("got %q", got)
	}
}

// TestRequiredDefaultCountsAsGiven: a required parameter with a schema
// default is never missing, as the starter vcluster's kubernetesVersion
// (cold test r11 C26); one with no default still is.
func TestRequiredDefaultCountsAsGiven(t *testing.T) {
	doc := map[string]any{"type": "object", "additionalProperties": false, "required": []any{"class", "kubernetesVersion"}, "properties": map[string]any{
		"class":             map[string]any{"type": "string", "enum": []any{"small"}},
		"kubernetesVersion": map[string]any{"type": "string", "enum": []any{"1.36"}, "default": "1.36"},
	}}
	if got := BlockFindings(doc, map[string]any{"class": "small"}, nil, nil, nil); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	if got := BlockFindings(doc, map[string]any{}, map[string]map[string]any{"test": {}}, nil, nil); len(got) != 1 || got[0].Field != "environments[test].values.class" {
		t.Fatalf("%+v", got)
	}
}
