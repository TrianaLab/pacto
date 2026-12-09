package schemax

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
)

func schemaDoc(t *testing.T, s string) any {
	t.Helper()
	var doc any
	if err := json.Unmarshal([]byte(s), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestOpenPathsNamesEachOpenPath(t *testing.T) {
	doc := schemaDoc(t, `{"type":"object","properties":{
		"backups":{"type":"object","properties":{"days":{"type":"integer"}}},
		"tags":{"description":"anything"},
		"class":{"type":"string"},
		"labels":{"type":"object","additionalProperties":false,"patternProperties":{"^x-":{"type":"string"}}},
		"extra":{"type":"object","additionalProperties":false,"x-kubernetes-preserve-unknown-fields":true},
		"zones":{"type":"array","items":{"type":"object"}},
		"pair":{"type":"array","prefixItems":[{"type":"string"},true]},
		"anyList":{"type":"array"},
		"trueList":{"type":["array","null"],"items":true},
		"tuple":{"type":"array","prefixItems":[{"type":"string"}],"items":false},
		"mode":{"anyOf":[{"const":"a"},{"type":"object","additionalProperties":false}]},
		"never":false,
		"size":{"enum":["s","m"]}
	}}`)
	want := []string{"schema", "schema.properties.anyList.items", "schema.properties.backups", "schema.properties.class", "schema.properties.extra",
		"schema.properties.labels", "schema.properties.pair.items", "schema.properties.pair.prefixItems[1]", "schema.properties.tags",
		"schema.properties.trueList.items", "schema.properties.zones.items"}
	if got := OpenPaths(doc); !slices.Equal(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
}

// TestOpenPathsClassClosedByAnInstallationList: a class with no enum is
// closed by an installation list (a model name each adapter serves), and
// open with an unknown list or no bound.
func TestOpenPathsClassClosedByAnInstallationList(t *testing.T) {
	for class, open := range map[string]bool{
		`{"type":"string","maxLength":63,"x-pacto-allowed":"models"}`:  false,
		`{"type":"string","maxLength":63,"x-pacto-allowed":"colours"}`: true,
		`{"type":"string","x-pacto-allowed":"models"}`:                 true,
	} {
		doc := schemaDoc(t, `{"type":"object","additionalProperties":false,"properties":{"class":`+class+`}}`)
		if got := OpenPaths(doc); (len(got) > 0) != open {
			t.Errorf("%s: open paths %v", class, got)
		}
	}
}

func TestOpenPathsClosedSchemaEmpty(t *testing.T) {
	doc := schemaDoc(t, `{"type":"object","additionalProperties":false,"required":["class"],"properties":{
		"class":{"type":"string","enum":["small","large"]},
		"storageGB":{"type":"integer","minimum":1,"maximum":100},
		"backup":{"type":"object","additionalProperties":false,"properties":{"on":{"type":"boolean"}}},
		"zones":{"type":"array","items":{"type":"string"}}
	}}`)
	if got := OpenPaths(doc); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestOpenPathsUntypedJunctorMembersOfATypedNodeClosed(t *testing.T) {
	doc := schemaDoc(t, `{"type":"object","additionalProperties":false,
		"properties":{"a":{"type":"string"},"b":{"type":"string"}},
		"oneOf":[{"required":["a"]},{"required":["b"]}],
		"allOf":[{"properties":{"a":{"maxLength":3}}}]}`)
	if got := OpenPaths(doc); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
	if got := OpenPaths(schemaDoc(t, `{"anyOf":[{}]}`)); !slices.Equal(got, []string{"schema.anyOf[0]"}) {
		t.Fatalf("an untyped node's junctor members still count: got %v", got)
	}
}

// TestOpenPathsBoundedMap: a map with bounded keys and count is as closed
// as its value schema; dropping either bound opens it.
func TestOpenPathsBoundedMap(t *testing.T) {
	labels := `{"type":"object","additionalProperties":false,"properties":{"labels":{"type":"object",` +
		`"propertyNames":{"type":"string","maxLength":63},"maxProperties":16,"additionalProperties":%s}}}`
	if got := OpenPaths(schemaDoc(t, fmt.Sprintf(labels, `{"type":"string"}`))); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
	if got := OpenPaths(schemaDoc(t, fmt.Sprintf(labels, `{}`))); !slices.Equal(got, []string{"schema.properties.labels.additionalProperties"}) {
		t.Fatalf("an open value schema stays open: got %v", got)
	}
	unbounded := `{"type":"object","additionalProperties":false,"properties":{"labels":{"type":"object","maxProperties":16,"additionalProperties":{"type":"string"}}}}`
	if got := OpenPaths(schemaDoc(t, unbounded)); !slices.Equal(got, []string{"schema.properties.labels"}) {
		t.Fatalf("a map with unbounded keys is open: got %v", got)
	}
}
