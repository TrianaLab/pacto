package block

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// maxSchemas is the most schemas one kernel keeps.
const maxSchemas = 64

// schemaKey is one schema read: the kind and the target whose exact
// version it was read at.
type schemaKey struct {
	kind   Kind
	target Target
}

// schemaEntry is one schema read and the version its source answered.
type schemaEntry struct {
	doc     []byte
	version string
}

// schemaOf is spec's schema at the version t names, read once per kind and
// target and kept for the kernel's life. A read that fails is never kept,
// so the next asks again.
// ponytail: map plus FIFO eviction at maxSchemas; an LRU when profiles show churn.
func (k *Kernel) schemaOf(ctx context.Context, spec KindSpec, t Target) ([]byte, string, error) {
	key := schemaKey{spec.Kind, t}
	k.mu.Lock()
	e, ok := k.schemas[key]
	k.mu.Unlock()
	if ok {
		return e.doc, e.version, nil
	}
	doc, version, err := spec.Schema(ctx, k, t)
	if err != nil {
		return nil, "", err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.schemas == nil {
		k.schemas = map[schemaKey]schemaEntry{}
	}
	if _, ok := k.schemas[key]; !ok {
		if len(k.order) == maxSchemas {
			delete(k.schemas, k.order[0])
			k.order = k.order[1:]
		}
		k.order = append(k.order, key)
	}
	k.schemas[key] = schemaEntry{doc, version}
	return doc, version, nil
}

// schemaRead reads spec's schema for the block c names, at the exact ref
// an edit pins, else the change's repository and version: a schema that
// cannot be read refuses the change, as nothing it sets could be judged
// (27i). A schema the cluster serves is ClusterUnreachable, any other
// RegistryUnreadable.
func (k *Kernel) schemaRead(ctx context.Context, spec KindSpec, c Change) []refusal.Refusal {
	if spec.Schema == nil {
		return nil
	}
	t := Target{Ref: Ref{Repo: path.Join(c.Registry, c.Name), Version: c.Version}}
	if c.Edit != nil && c.Edit.Block != nil {
		t.Ref = *c.Edit.Block
	}
	_, _, err := k.schemaOf(ctx, spec, t)
	if err == nil {
		return nil
	}
	return []refusal.Refusal{unreadableSchema(spec, c.Kind, err)}
}

// FieldDetail is one field of a block as a person or an agent writing it
// reads it: its type, enum, bounds, default, description, deprecation and
// whether it is required, the field of the kind's schema a parameter binds
// to and the reference page its schema source declares ("none" when it
// declares none).
type FieldDetail struct {
	Path        string   `json:"path"`
	Type        string   `json:"type,omitempty"`
	Enum        []any    `json:"enum,omitempty"`
	Minimum     *float64 `json:"minimum,omitempty"`
	Maximum     *float64 `json:"maximum,omitempty"`
	Default     any      `json:"default,omitempty"`
	Description string   `json:"description,omitempty"`
	Deprecated  bool     `json:"deprecated,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Binding     string   `json:"binding,omitempty"`
	Reference   string   `json:"reference"`
}

// Page asks for one page from Cursor (the next a page answered), at most
// Limit entries (MaxListPage when unset or larger).
type Page struct {
	Cursor string
	Limit  int
}

// SchemaPage is one page of a block's fields, the cursor of the next (""
// at the end) and why the page may miss fields ("" when the block's
// parameters were read whole).
type SchemaPage struct {
	Fields  []FieldDetail `json:"fields"`
	Next    string        `json:"next,omitempty"`
	Partial string        `json:"partial,omitempty"`
}

// references are the reference pages the schema sources Pacto owns
// declare; every other source declares its own or none.
var references = map[SchemaSource]string{SchemaContract: "https://pacto.run/latest/contract-reference/"}

// Schema is the fields of the block r pins, read from its kind's schema at
// the block's exact version (KB-S7-5): its parameters with the field each
// binds to, or the fields of the kind's schema when the block declares no
// parameters. A field path narrows the page to that field and the fields
// under it; a path that names none is ParameterNotDeclared with the
// closest path. A schema that cannot be read is refused, never answered
// from what was not read.
func (k *Kernel) Schema(ctx context.Context, r Ref, field string, page Page) (SchemaPage, error) {
	b, err := k.resolve(ctx, r)
	if err != nil {
		return SchemaPage{}, err
	}
	return k.schemaPage(ctx, specOf(b.Kind), b, field, page)
}

// schemaPage is Schema over the block b of the kind spec.
func (k *Kernel) schemaPage(ctx context.Context, spec KindSpec, b Block, field string, page Page) (SchemaPage, error) {
	var doc map[string]any
	if spec.Schema != nil {
		raw, _, err := k.schemaOf(ctx, spec, Target{Ref: b.Ref})
		if err != nil {
			r := unreadableSchema(spec, b.Kind, err)
			return SchemaPage{}, &r
		}
		_ = json.Unmarshal(raw, &doc) // a schema that is no JSON object explains no field
	}
	all := fieldsOf(b, spec, doc)
	fields := all
	if field != "" {
		fields = slices.DeleteFunc(slices.Clone(all), func(f FieldDetail) bool { return f.Path != field && !strings.HasPrefix(f.Path, field+".") })
		if len(fields) == 0 {
			paths := make([]string, len(all))
			for i, f := range all {
				paths[i] = f.Path
			}
			return SchemaPage{}, refusal.New(refusal.ParameterNotDeclared, field, "a "+string(b.Kind)+" block "+b.Name+" has no field "+field).
				WithClosest(contract.Closest(field, paths))
		}
	}
	start, err := strconv.Atoi(cmp.Or(page.Cursor, "0"))
	if err != nil || start < 0 || start > len(fields) {
		return SchemaPage{}, refusal.New(refusal.ArgumentInvalid, "cursor",
			fmt.Sprintf("cursor %q is no position in these %d fields: pass the next a page answered", page.Cursor, len(fields)))
	}
	if page.Limit <= 0 || page.Limit > MaxListPage {
		page.Limit = MaxListPage
	}
	out := SchemaPage{Fields: fields[start:min(start+page.Limit, len(fields))], Partial: b.ParamsUnread}
	if end := start + page.Limit; end < len(fields) {
		out.Next = strconv.Itoa(end)
	}
	return out, nil
}

// fieldsOf is every field of b: its parameters, each with the field of doc
// it binds to (whose description and deprecation it inherits when it
// states none), or the fields of doc when b declares no parameters.
func fieldsOf(b Block, spec KindSpec, doc map[string]any) []FieldDetail {
	ref := cmp.Or(references[spec.SchemaSource], "none")
	if len(b.Params) == 0 {
		return walkFields(doc, ref)
	}
	fields := walkFields(b.Params, ref)
	for i, f := range fields {
		bound, ok := "", false
		if spec.Bindings != nil {
			bound, ok = spec.Bindings(b, f.Path)
		}
		if !ok {
			continue
		}
		fields[i].Binding = bound
		at := detailOf(bound, nodeAt(doc, bound), false, ref)
		fields[i].Description = cmp.Or(f.Description, at.Description)
		fields[i].Deprecated = f.Deprecated || at.Deprecated
	}
	return fields
}

// walkFields is the leaf fields of the schema node doc, by dotted path in
// key order: a node with properties holds fields, any other is one.
// ponytail: an array is one field; its items are not walked.
func walkFields(doc map[string]any, ref string) []FieldDetail {
	var out []FieldDetail
	var walk func(prefix string, node map[string]any)
	walk = func(prefix string, node map[string]any) {
		props, _ := node["properties"].(map[string]any)
		required, _ := node["required"].([]any)
		for _, name := range sortedKeys(props) {
			child, ok := props[name].(map[string]any)
			if !ok {
				continue
			}
			if inner, _ := child["properties"].(map[string]any); len(inner) > 0 {
				walk(prefix+name+".", child)
				continue
			}
			out = append(out, detailOf(prefix+name, child, slices.Contains(required, any(name)), ref))
		}
	}
	walk("", doc)
	return out
}

// detailOf is the field at path whose schema node is node; a nil node
// explains nothing beyond its path.
func detailOf(path string, node map[string]any, required bool, ref string) FieldDetail {
	d := FieldDetail{Path: path, Required: required, Reference: ref, Default: node["default"]}
	d.Type, _ = node["type"].(string)
	d.Enum, _ = node["enum"].([]any)
	d.Description, _ = node["description"].(string)
	d.Deprecated, _ = node["deprecated"].(bool)
	if v, ok := number(node["minimum"]); ok {
		d.Minimum = &v
	}
	if v, ok := number(node["maximum"]); ok {
		d.Maximum = &v
	}
	return d
}
