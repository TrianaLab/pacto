package mcp

import (
	"cmp"
	"encoding/json"
	"reflect"
	"strings"

	"github.com/trianalab/pacto/v5/internal/app"
)

// docSchema describes every JSON field of t (a struct, recursing into the
// structs its fields hold, one level of slice or pointer at a time) by its
// doc tag, the one place a field of an answer is explained to an agent: a
// tool's output schema reads it, never its description, which the tool
// budget keeps short. It sets no types, so it constrains no answer.
func docSchema(t reflect.Type) map[string]any {
	props := map[string]any{}
	for _, f := range docFields(t) {
		p := map[string]any{"description": f.doc}
		if inner := structOf(f.typ); inner != nil {
			if sub := docSchema(inner); f.typ.Kind() == reflect.Slice {
				p["items"] = sub
			} else {
				p["properties"] = sub["properties"]
			}
		}
		props[f.name] = p
	}
	return map[string]any{"type": "object", "properties": props}
}

// docField is one JSON field of a struct with its doc tag.
type docField struct {
	name, doc string
	typ       reflect.Type
}

// docFields is every JSON field of struct t, in declaration order.
func docFields(t reflect.Type) []docField {
	var out []docField
	for i := range t.NumField() {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if !f.IsExported() || name == "-" {
			continue
		}
		out = append(out, docField{name: cmp.Or(name, f.Name), doc: f.Tag.Get("doc"), typ: f.Type})
	}
	return out
}

// rawJSON is a field that holds JSON of its own, described as one value.
var rawJSON = reflect.TypeFor[json.RawMessage]()

// structOf is the struct a field of type t holds (t, or what a slice or a
// pointer of it holds), nil for none.
func structOf(t reflect.Type) reflect.Type {
	if t == rawJSON {
		return nil
	}
	for t.Kind() == reflect.Slice || t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() == reflect.Struct {
		return t
	}
	return nil
}

// blockGetOutputSchema is pacto_block_get's output schema: the summary's
// fields (app.BlockView), each explained, and the refusal it answers when
// it refuses.
func blockGetOutputSchema() map[string]any {
	s := docSchema(reflect.TypeFor[app.BlockView]())
	s["properties"].(map[string]any)["refusal"] = refusalSchema()
	return s
}
