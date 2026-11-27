package block

import (
	"encoding/json"

	"github.com/trianalab/pacto/v4/pkg/validation"
)

// secretRef is the schema a writeOnly parameter takes in an input schema:
// a reference to a Secret key, never the literal.
func secretRef() map[string]any {
	str := map[string]any{"type": "string", "maxLength": 253}
	return map[string]any{"type": "object", "additionalProperties": false, "required": []any{"secretKeyRef"},
		"properties": map[string]any{"secretKeyRef": map[string]any{"type": "object", "additionalProperties": false,
			"required": []any{"name", "key"}, "properties": map[string]any{"name": str, "key": str}}}}
}

// InputSchema is the JSON Schema of the values a consumer gives b, the
// form a person fills and the input an agent sends: b's closed parameters
// with tiers, enums and bounds kept, every writeOnly node turned into a
// Secret reference and a default kept only where it validates against its
// own node.
func InputSchema(b Block) []byte {
	var doc any
	data, _ := json.Marshal(b.Params) // a decoded JSON document always marshals
	_ = json.Unmarshal(data, &doc)
	out, _ := json.Marshal(inputNode(doc)) // and so does its copy
	return out
}

// inputNode is node rewritten for an input schema (see InputSchema).
func inputNode(node any) any {
	m, ok := node.(map[string]any)
	if !ok {
		if list, isList := node.([]any); isList {
			for i, v := range list {
				list[i] = inputNode(v)
			}
		}
		return node
	}
	if m["writeOnly"] == true {
		return secretRef()
	}
	if d, has := m["default"]; has && !validation.ValueAccepted(m, d) {
		delete(m, "default")
	}
	for k, v := range m {
		if k != "default" && k != "enum" && k != "const" && k != "examples" {
			m[k] = inputNode(v)
		}
	}
	return m
}
