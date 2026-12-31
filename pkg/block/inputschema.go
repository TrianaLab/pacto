package block

import (
	"encoding/json"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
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
func InputSchema(b Block) []byte { return InputSchemaFor(b, nil) }

// InputSchemaFor is InputSchema with each field closed against an
// installation list (x-pacto-allowed) reading lists, the installation's,
// as its schema (cold test r2 C4): an issuer, identity provider or model as
// an enum of the values the list allows, a host with the allowed domains in
// its description, since a host may sit under one. A list that is nil or
// empty leaves the field as published. A block with no consumer parameters
// (a producer, a service) answers its kind's document, what a plan of it
// takes as values (unified audit R14-31, RC80): every kind's input schema
// reads on every surface, never null.
func InputSchemaFor(b Block, lists *validation.AllowedLists) []byte {
	var doc any
	var data []byte
	if len(b.Params) > 0 {
		data, _ = json.Marshal(b.Params) // a decoded JSON document always marshals
	} else {
		data = DocumentOf(b.Kind)
	}
	_ = json.Unmarshal(data, &doc)
	out, _ := json.Marshal(allowedNode(inputNode(doc), lists)) // and so does its copy
	return out
}

// allowedNode is node with its properties read against lists (see
// InputSchemaFor).
// ponytail: properties only, as the plan's keyword rules read them.
func allowedNode(node any, lists *validation.AllowedLists) any {
	m, _ := node.(map[string]any)
	props, _ := m["properties"].(map[string]any)
	if lists == nil {
		return node
	}
	for _, v := range props {
		p, _ := v.(map[string]any)
		list, ok := schemax.Allowed(p)
		vals := lists.Named(list)
		switch {
		case !ok || len(vals) == 0:
		case list == schemax.AllowedDomains:
			d, _ := p["description"].(string)
			p["description"] = strings.TrimSpace(d + " " + validation.AllowedHostsSentence(vals))
		default:
			p["enum"] = vals
		}
		allowedNode(p, lists)
	}
	return node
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
