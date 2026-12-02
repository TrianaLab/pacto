package schemax

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestSchemaxClose(t *testing.T) {
	var doc map[string]any
	if err := json.Unmarshal([]byte(`{
	  "type": "object",
	  "properties": {
	    "nested": {"type": "object", "properties": {"deep": {"type": ["object", "null"]}}},
	    "list": {"type": "array", "items": {"type": "object"}},
	    "tuple": {"type": "array", "prefixItems": [{"type": "object"}]},
	    "map": {"type": "object", "additionalProperties": {"type": "object"}},
	    "open": {"type": "object", "additionalProperties": true},
	    "untyped": {"properties": {"x": {"type": "string"}}},
	    "scalar": {"type": "string"},
	    "neg": {"not": {"type": "object"}}
	  },
	  "patternProperties": {"^p": {"type": "object"}},
	  "$defs": {"d": {"type": "object"}},
	  "definitions": {"e": {"type": "object"}},
	  "allOf": [{"type": "object"}, "not-a-schema"],
	  "anyOf": [{"type": "object"}],
	  "oneOf": [{"type": "object"}]
	}`), &doc); err != nil {
		t.Fatal(err)
	}
	Close(doc)
	at := func(path ...any) map[string]any {
		var n any = doc
		for _, p := range path {
			switch k := p.(type) {
			case string:
				n = n.(map[string]any)[k]
			case int:
				n = n.([]any)[k]
			}
		}
		return n.(map[string]any)
	}
	closed := [][]any{
		{}, {"properties", "nested"}, {"properties", "nested", "properties", "deep"}, {"properties", "list", "items"},
		{"properties", "tuple", "prefixItems", 0}, {"properties", "map", "additionalProperties"},
		{"properties", "neg", "not"}, {"patternProperties", "^p"}, {"$defs", "d"}, {"definitions", "e"},
		{"allOf", 0}, {"anyOf", 0}, {"oneOf", 0},
	}
	for _, p := range closed {
		if got := at(p...)["additionalProperties"]; got != false {
			t.Errorf("%v: additionalProperties = %v, want false", p, got)
		}
	}
	if _, ok := at("properties", "map")["additionalProperties"].(map[string]any); !ok {
		t.Error("an explicit schema-valued additionalProperties was replaced")
	}
	if got := at("properties", "open")["additionalProperties"]; got != true {
		t.Errorf("explicit additionalProperties: true became %v", got)
	}
	if u := at("properties", "untyped"); u["type"] != "object" || u["additionalProperties"] != false {
		t.Errorf("an untyped node with properties stayed open: %v", u)
	}
	for _, p := range [][]any{{"properties", "scalar"}, {"properties", "tuple"}} {
		if _, set := at(p...)["additionalProperties"]; set {
			t.Errorf("%v: a node that is no object was closed", p)
		}
	}
	Close("not a schema") // no panic
}

// TestCloseLeavesNoOpenPath: Close types and closes an untyped node that
// declares properties or keeps unknown fields, leaves a junctor member's
// shape alone, and returns exactly the paths still open after it.
func TestCloseLeavesNoOpenPath(t *testing.T) {
	doc := schemaDoc(t, `{"properties":{
		"extra":{"x-kubernetes-preserve-unknown-fields":true},
		"typed":{"type":"object","x-kubernetes-preserve-unknown-fields":true},
		"kept":{"type":"object","additionalProperties":true},
		"free":{"description":"anything"},
		"mode":{"type":"object","properties":{"a":{"type":"string"},"b":{"type":"string"}},"oneOf":[{"properties":{"a":{"minLength":1}}}]}
	}}`)
	got := Close(doc)
	if !slices.Equal(got, OpenPaths(doc)) || !slices.Equal(got, []string{"schema.properties.free", "schema.properties.kept"}) {
		t.Fatalf("Close returned %v, OpenPaths reads %v", got, OpenPaths(doc))
	}
	props := doc.(map[string]any)["properties"].(map[string]any)
	for _, name := range []string{"extra", "typed"} {
		if n := props[name].(map[string]any); n["type"] != "object" || n["additionalProperties"] != false || n[preserveUnknown] != nil {
			t.Errorf("%s: %v", name, n)
		}
	}
	if m := props["mode"].(map[string]any)["oneOf"].([]any)[0].(map[string]any); m["type"] != nil || m["additionalProperties"] != nil {
		t.Errorf("a oneOf member was closed: %v", m)
	}
	if got := Close(schemaDoc(t, `{"type":"object","additionalProperties":false}`)); got != nil {
		t.Errorf("a closed schema reads open at %v", got)
	}
}

// TestWalkVisitsEverySubschema: Walk reaches junctor members as well as
// properties, items and additionalProperties.
func TestWalkVisitsEverySubschema(t *testing.T) {
	doc := schemaDoc(t, `{"properties":{"a":{"title":"a"}},"items":{"title":"i"},"additionalProperties":{"title":"x"},
		"oneOf":[{"title":"o"}],"not":{"title":"n"}}`)
	var seen []string
	Walk(doc, func(m map[string]any) {
		if s, ok := m["title"].(string); ok {
			seen = append(seen, s)
		}
	})
	slices.Sort(seen)
	if !slices.Equal(seen, []string{"a", "i", "n", "o", "x"}) {
		t.Fatalf("got %v", seen)
	}
}
