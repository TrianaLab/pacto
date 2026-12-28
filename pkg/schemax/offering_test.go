package schemax

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

const tieredSchema = `{"type":"object","additionalProperties":false,"properties":{
"class":{"enum":["small","large"],"x-pacto-tier":"tunable"},
"storageGB":{"type":"integer","minimum":10,"maximum":500},
"backup":{"type":"object","x-pacto-tier":"tunable","properties":{"window":{"type":"string"},"keep":{"type":"integer","x-pacto-tier":"contract"}}},
"labels":{"type":"object","x-pacto-tier":"tunable","additionalProperties":{"type":"string"}},
"shared":{"$ref":"#/$defs/s"},
"mixed":{"type":"object","x-pacto-tier":"tunable","properties":{"a":{"oneOf":[{"type":"string"}]}}},
"odd":{"type":"string","x-pacto-tier":"Tunable"}}}`

func decode(t *testing.T, s string) any {
	t.Helper()
	var doc any
	if err := json.Unmarshal([]byte(s), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestTierAtUntieredIsContract(t *testing.T) {
	doc := decode(t, tieredSchema)
	for _, p := range [][]string{{"storageGB"}, {}, {"nope"}} {
		if tier, declared := TierAt(doc, p); tier != TierContract || declared {
			t.Fatalf("%v: got %s %v", p, tier, declared)
		}
	}
	if tier, _ := TierAt("not a schema", []string{"x"}); tier != TierContract {
		t.Fatalf("got %s", tier)
	}
}

func TestTierAtNearestAncestorDecides(t *testing.T) {
	doc := decode(t, tieredSchema)
	for _, tc := range []struct {
		path []string
		want string
	}{
		{[]string{"class"}, TierTunable},
		{[]string{"backup"}, TierTunable},
		{[]string{"backup", "window"}, TierTunable},
		{[]string{"backup", "keep"}, TierContract},
		{[]string{"labels", "team"}, TierTunable},
		{[]string{"labels", "team", "deeper"}, TierTunable},
	} {
		if tier, declared := TierAt(doc, tc.path); tier != tc.want || !declared {
			t.Fatalf("%v: got %s %v", tc.path, tier, declared)
		}
	}
}

func TestTierAtBehindRefIsContract(t *testing.T) {
	doc := decode(t, tieredSchema)
	for _, p := range [][]string{{"shared"}, {"shared", "x"}, {"mixed", "a"}} {
		if tier, declared := TierAt(doc, p); tier != TierContract || declared {
			t.Fatalf("%v: got %s %v", p, tier, declared)
		}
	}
}

func TestTierUnknownValueIsContract(t *testing.T) {
	if tier, declared := TierAt(decode(t, tieredSchema), []string{"odd"}); tier != TierContract || !declared {
		t.Fatalf("got %s %v", tier, declared)
	}
	if Tier(map[string]any{TierKeyword: TierTunable}) != TierTunable || Tier(nil) != TierContract {
		t.Fatal("Tier")
	}
}

// TestOpenPathsUnknownKeywordValues: a Pacto keyword whose value no rule
// reads is open at the keyword, wherever it sits; the values the rules read
// are closed, and a property named like a keyword or a value holding one is
// no keyword.
func TestOpenPathsUnknownKeywordValues(t *testing.T) {
	doc := decode(t, `{"type":"object","additionalProperties":false,"properties":{
"host":{"type":"string","x-pacto-allowed":"domains"},
"zone":{"type":"string","x-pacto-allowed":"zones"},
"cert":{"type":"string","x-pacto-dependency":"certificate"},
"bad":{"type":"string","x-pacto-dependency":"Not A Label"},
"renew":{"type":"integer","x-pacto-below":"duration"},
"lower":{"type":"integer","x-pacto-below":"no such-name"},
"gateway":{"type":"string","x-pacto-service":"gateway"},
"edge":{"type":"string","x-pacto-service":"gateway"},
"db":{"type":"string","x-pacto-service":"postgresql"},
"backend":{"type":"string","x-pacto-service":"otlp","x-pacto-fills":{"endpoint":"endpoints.otlp"}},
"odd":{"type":"string","x-pacto-service":3},
"lone":{"type":"string","x-pacto-fills":{"endpoint":"endpoints.otlp"}},
"mixed":{"type":"string","x-pacto-service":"otlp","x-pacto-fills":{"endpoint":7}},
"interface":{"type":"string","x-pacto-interface":"port"},
"api":{"type":"string","x-pacto-interface":"no such-name"},
"x-pacto-allowed":{"type":"string","default":{"x-pacto-allowed":"nope"}},
"tls":{"type":"object","additionalProperties":false,"properties":{"certificate":{"type":"string"}}}},
"allOf":[{"if":{"required":["host"]},"then":{"required":["tls"],"x-pacto-refusal":"PublicRouteWithoutTLS","description":"d"}},
{"if":{"required":["zone"]},"then":{"required":["tls"],"x-pacto-refusal":"MadeUpCode"}},
{"then":{"x-pacto-refusal":"ALLOWED_LIST_UNCHECKED"}}]}`)
	want := []string{"schema.allOf[1].then.x-pacto-refusal", "schema.allOf[2].then.x-pacto-refusal", "schema.properties.api.x-pacto-interface",
		"schema.properties.bad.x-pacto-dependency", "schema.properties.lone.x-pacto-fills", "schema.properties.lower.x-pacto-below",
		"schema.properties.mixed.x-pacto-fills", "schema.properties.odd.x-pacto-service", "schema.properties.zone.x-pacto-allowed"}
	if got := OpenPaths(doc); !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
}

// TestRefusalKeywordUsesCatalog: x-pacto-refusal reads exactly the codes of
// the parameters family, with the node's description as the next step.
func TestRefusalKeywordUsesCatalog(t *testing.T) {
	for _, c := range refusal.CodesOf(refusal.FamilyParameters) {
		if got, _, ok := Refusal(map[string]any{RefusalKeyword: string(c)}); !ok || got != c {
			t.Errorf("%s not read", c)
		}
	}
	if c, next, ok := Refusal(map[string]any{RefusalKeyword: "PublicRouteWithoutTLS", "description": "add tls"}); !ok || c != refusal.PublicRouteWithoutTLS || next != "add tls" {
		t.Fatalf("%v %q %v", c, next, ok)
	}
	for _, v := range []any{"OfferingSchemaOpen", "ALLOWED_LIST_UNCHECKED", 7, nil} {
		if _, _, ok := Refusal(map[string]any{RefusalKeyword: v}); ok {
			t.Errorf("%v read as a parameters code", v)
		}
	}
}

// TestServiceAndInterfaceKeywords: x-pacto-service reads any string, a
// served name, x-pacto-interface a sibling property name.
func TestServiceAndInterfaceKeywords(t *testing.T) {
	if got, ok := Service(map[string]any{ServiceKeyword: "gateway"}); !ok || got != "gateway" {
		t.Error(got)
	}
	if got, ok := Service(map[string]any{ServiceKeyword: "otlp"}); !ok || got != "otlp" {
		t.Error(got)
	}
	if _, ok := Service(map[string]any{ServiceKeyword: 3}); ok {
		t.Error("a number read as a served name")
	}
	if got, ok := Interface(map[string]any{InterfaceKeyword: "port"}); !ok || got != "port" {
		t.Error(got)
	}
	if _, ok := Interface(map[string]any{}); ok {
		t.Error("no keyword read as a sibling")
	}
}

func TestAllowedAndDependencyKeywords(t *testing.T) {
	for _, l := range AllowedListNames {
		if got, ok := Allowed(map[string]any{AllowedKeyword: l}); !ok || got != l {
			t.Errorf("%s", l)
		}
	}
	if _, ok := Allowed(map[string]any{}); ok {
		t.Error("no keyword read as a list")
	}
	if got, ok := Dependency(map[string]any{DependencyKeyword: "oidc-auth"}); !ok || got != "oidc-auth" {
		t.Error(got)
	}
	if _, ok := Dependency(map[string]any{DependencyKeyword: "-x"}); ok {
		t.Error("a non-label read")
	}
}

// TestTierAtRuleOnlyAllOfIsNoReference: an allOf holding only if/then rules
// (how a node carries two coded rules) leaves the fields' tiers readable;
// an allOf with any other member still reads contract and undeclared.
func TestTierAtRuleOnlyAllOfIsNoReference(t *testing.T) {
	doc := decode(t, `{"type":"object","properties":{"path":{"type":"string","x-pacto-tier":"tunable"}},
"allOf":[{"if":{"required":["a"]},"then":{"required":["b"]}},{"if":{"required":["c"]},"then":{"required":["d"]},"else":{}}]}`)
	if tier, declared := TierAt(doc, []string{"path"}); tier != TierTunable || !declared {
		t.Fatalf("got %s %v", tier, declared)
	}
	for _, allOf := range []any{[]any{map[string]any{"if": true, "properties": map[string]any{}}}, []any{}, []any{"x"}} {
		doc.(map[string]any)["allOf"] = allOf
		if tier, declared := TierAt(doc, []string{"path"}); tier != TierContract || declared {
			t.Fatalf("%v: got %s %v", allOf, tier, declared)
		}
	}
}

// TestRestores: only the known restore sources under RestoreKeyword count;
// a schema that is no object or lists none restores nothing.
func TestRestores(t *testing.T) {
	doc := decode(t, `{"x-pacto-restore":["snapshot","bogus",3,"pointInTime","namespace"]}`)
	if got := Restores(doc); !slices.Equal(got, []string{RestoreSnapshot, RestorePointInTime, RestoreNamespace}) {
		t.Fatalf("got %v", got)
	}
	if got := Restores(decode(t, `{"type":"object"}`)); got != nil {
		t.Fatalf("no keyword: got %v", got)
	}
	if got := Restores("not an object"); got != nil {
		t.Fatalf("no object: got %v", got)
	}
}

// TestNodeAtAndTierAtShareTheWalk: NodeAt follows the same properties path
// TierAt reads a tier along.
func TestNodeAtAndTierAtShareTheWalk(t *testing.T) {
	doc := map[string]any{"properties": map[string]any{"size": map[string]any{
		TierKeyword: TierTunable, "properties": map[string]any{"cpu": map[string]any{"type": "integer"}}}}}
	for _, tc := range []struct {
		path []string
		node bool
		tier string
	}{
		{nil, true, TierContract},
		{[]string{"size"}, true, TierTunable},
		{[]string{"size", "cpu"}, true, TierTunable},
		{[]string{"size", "gone"}, false, TierTunable},
		{[]string{"gone", "deeper"}, false, TierContract},
	} {
		if got := NodeAt(doc, tc.path); (got != nil) != tc.node {
			t.Errorf("NodeAt(%v) = %v", tc.path, got)
		}
		if tier, _ := TierAt(doc, tc.path); tier != tc.tier {
			t.Errorf("TierAt(%v) = %s, want %s", tc.path, tier, tc.tier)
		}
	}
	if NodeAt("not a map", []string{"x"}) != nil {
		t.Fatal("NodeAt of a non-map")
	}
}

// TestNodeAtFollowsListItems: a list index reads the list's items, a
// property named like an index wins, and a non-index never reads items.
func TestNodeAtFollowsListItems(t *testing.T) {
	doc := map[string]any{"properties": map[string]any{
		"tools": map[string]any{"type": "array", "items": map[string]any{"pattern": "^pacto_"}},
		"byKey": map[string]any{"properties": map[string]any{"0": map[string]any{"type": "integer"}}, "items": map[string]any{"type": "string"}},
	}}
	if got := NodeAt(doc, []string{"tools", "3"}); got["pattern"] != "^pacto_" {
		t.Errorf("tools.3 = %v", got)
	}
	if got := NodeAt(doc, []string{"byKey", "0"}); got["type"] != "integer" {
		t.Errorf("byKey.0 = %v", got)
	}
	for _, path := range [][]string{{"tools", "x"}, {"tools", "-1"}, {"gone", "0"}} {
		if got := NodeAt(doc, path); got != nil {
			t.Errorf("NodeAt(%v) = %v", path, got)
		}
	}
}

// TestRouteFits: a gRPC route sends only to a grpc interface, an HTTP
// route to any other.
func TestRouteFits(t *testing.T) {
	if !RouteFits(GRPCRouteOffering, "grpc") || RouteFits(GRPCRouteOffering, "openapi") || !RouteFits("http-route", "openapi") || RouteFits("http-route", "grpc") {
		t.Fatal("RouteFits")
	}
}

// TestInterfaceSiblings: a route's schema closes a root property with
// x-pacto-interface, as a Doc or a decoded map; a data schema closes none.
func TestInterfaceSiblings(t *testing.T) {
	route := `{"properties":{"interface":{"type":"string","x-pacto-interface":"port"},"host":{"type":"string"}}}`
	doc, _ := Parse([]byte(route), "s.json")
	if got := InterfaceSiblings(doc); !slices.Equal(got, []string{"port"}) {
		t.Fatalf("doc: %v", got)
	}
	if got := InterfaceSiblings(decode(t, route)); !slices.Equal(got, []string{"port"}) {
		t.Fatalf("map: %v", got)
	}
	if got := InterfaceSiblings(decode(t, `{"properties":{"backend":{"type":"string","x-pacto-service":"otlp"}}}`)); got != nil {
		t.Fatalf("data: %v", got)
	}
}

// TestValidPropertyName (R15-forms): a parameter name is a letter, then
// letters or digits, at most 63 characters.
func TestValidPropertyName(t *testing.T) {
	for name, want := range map[string]bool{"retentionDays": true, "a": true, "retention-days": false, "1st": false, "": false, "abbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb": false} {
		if ValidPropertyName(name) != want {
			t.Errorf("%q: want %v", name, want)
		}
	}
}
