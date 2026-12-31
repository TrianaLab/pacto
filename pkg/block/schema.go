package block

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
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
// RegistryUnreadable. A producer fills no block: the schemas of the
// packages it moves between are read by producerUpgrade.
func (k *Kernel) schemaRead(ctx context.Context, spec KindSpec, c Change) []refusal.Refusal {
	if spec.Schema == nil || c.Kind == KindProducer {
		return nil
	}
	t := Target{Ref: Ref{Repo: k.repoOf(ctx, c), Version: c.Version}}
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
	// Owner and Tier are the field's x-pacto-owner (who sets it: platform
	// or consumer) and x-pacto-tier (tunable, contract, sensitive-person),
	// "" when its schema marks none (unified audit W25).
	Owner string `json:"owner,omitempty"`
	Tier  string `json:"tier,omitempty"`
	// When is the branch of a tagged oneOf the field belongs to, as
	// "type: readiness": the field applies only when the document's
	// discriminator holds that value (unified audit R9-33).
	When string `json:"when,omitempty"`
	// Constraints is every other validation keyword the field's schema
	// node carries (pattern, minItems, uniqueItems, ...), read from the
	// node the validator reads, so the explanation never leaves out a bound
	// a refusal enforces (unified audit R11-33, RC19).
	Constraints map[string]any `json:"constraints,omitempty"`
	Reference   string         `json:"reference"`
}

// constraintKeys are the JSON Schema validation keywords FieldDetail
// carries in Constraints: every one besides type, enum, minimum and
// maximum, which it carries by name.
var constraintKeys = []string{"const", "exclusiveMinimum", "exclusiveMaximum", "multipleOf", "pattern", "format", "minLength", "maxLength",
	"minItems", "maxItems", "uniqueItems", "minContains", "maxContains", "minProperties", "maxProperties"}

// Page asks for one page from Cursor (the next a page answered), at most
// Limit entries (MaxListPage when unset or larger).
type Page struct {
	Cursor string
	Limit  int
}

// SchemaPage is one page of a block's fields, the cursor of the next (""
// at the end), why the page may miss fields ("" when the block's
// parameters and its kind's schema were read whole) and the version of the
// kind's schema it was read from.
type SchemaPage struct {
	Fields  []FieldDetail `json:"fields"`
	Next    string        `json:"next,omitempty"`
	Partial string        `json:"partial,omitempty"`
	Version string        `json:"schemaVersion,omitempty"`
}

// SchemaDetail is one page of a block's field details as pacto block get
// --detail schema, pacto_block_get {detail: schema} and GET
// /api/block/get?detail=schema answer it: when it was read, whether the
// block's parameters and its kind's schema were read whole, the version of
// that schema and the cursor of the next page.
type SchemaDetail struct {
	Fields        []FieldDetail `json:"fields"`
	Next          string        `json:"next,omitempty" doc:"The cursor of the next page; absent on the last one"`
	AsOf          string        `json:"asOf"`
	Completeness  string        `json:"completeness" enum:"complete,partial" doc:"partial when the block's parameters or its kind's schema were not read whole"`
	Partial       string        `json:"partial,omitempty" doc:"What was not read whole, when completeness is partial"`
	SchemaVersion string        `json:"schemaVersion,omitempty"`
}

// SchemaDetail is [Kernel.Schema] stamped with now and its completeness.
func (k *Kernel) SchemaDetail(ctx context.Context, r Ref, field string, page Page, now time.Time) (SchemaDetail, error) {
	p, err := k.Schema(ctx, r, field, page)
	if err != nil {
		return SchemaDetail{}, err
	}
	out := SchemaDetail{Fields: p.Fields, Next: p.Next, AsOf: now.UTC().Format(time.RFC3339), Completeness: completenessComplete, Partial: p.Partial, SchemaVersion: p.Version}
	if p.Partial != "" {
		out.Completeness = completenessPartial
	}
	return out, nil
}

// references are the reference pages the schema sources Pacto owns
// declare; every other source declares its own or none.
var references = map[SchemaSource]string{SchemaContract: "https://pacto.run/latest/contract-reference/"}

// Schema is the fields of the block r pins, read from its kind's schema at
// the block's exact version (KB-S7-5): its parameters with the field each
// binds to, or, for a kind whose schema is the contract, the contract's
// fields when the block declares no parameters. A field path narrows the
// page to that field and the fields under it (an array's items read as
// name[].field, and name.field names them too); a path that names none is
// ParameterNotDeclared with the closest path, only when every field was
// read. A schema that cannot be read is refused, never answered from what
// was not read.
func (k *Kernel) Schema(ctx context.Context, r Ref, field string, page Page) (SchemaPage, error) {
	b, err := k.resolve(ctx, r)
	if err != nil {
		return SchemaPage{}, err
	}
	return k.schemaPage(ctx, specOf(b.Kind), b, field, page)
}

// schemaTarget is where the schema of b's kind is read: b's exact ref at
// the pactoVersion it declares.
func schemaTarget(b Block) Target { return Target{Ref: b.Ref, Contract: b.Contract} }

// schemaPage is Schema over the block b of the kind spec.
func (k *Kernel) schemaPage(ctx context.Context, spec KindSpec, b Block, field string, page Page) (SchemaPage, error) {
	doc, version, err := k.schemaDoc(ctx, spec, b)
	if err != nil {
		return SchemaPage{}, err
	}
	all, skipped := fieldsOf(b, spec, doc)
	fields := all
	want := strings.ReplaceAll(field, "[]", "")
	skipped = slices.DeleteFunc(skipped, func(s string) bool { return !overlaps(s, want) })
	partial := b.ParamsUnread
	if len(skipped) > 0 {
		for i := range skipped {
			skipped[i] = cmp.Or(skipped[i], "the root")
		}
		partial = cmp.Or(partial, "the oneOf, anyOf or allOf branches at "+strings.Join(skipped, ", ")+" were not read")
	}
	if field != "" {
		fields = slices.DeleteFunc(slices.Clone(all), func(f FieldDetail) bool { return !under(strings.ReplaceAll(f.Path, "[]", ""), want) })
		if len(fields) == 0 && partial == "" {
			paths := make([]string, len(all))
			for i, f := range all {
				paths[i] = f.Path
			}
			return SchemaPage{}, refusal.New(refusal.ParameterNotDeclared, field, A(b.Kind)+" block "+b.Name+" has no field "+field).
				WithClosest(contract.Closest(field, paths))
		}
	}
	return pageFields(fields, page, partial, version)
}

// schemaDoc is the schema document b's fields are explained from and its
// version: a kind's bare name explains the kind's own document, never a
// block's package (unified audit R14-31, RC80: producer read a package
// file); else the kind's schema at b's ref, if it has one.
func (k *Kernel) schemaDoc(ctx context.Context, spec KindSpec, b Block) (map[string]any, string, error) {
	var doc map[string]any
	if KindSchemaRef(b.Ref) != nil && DocumentRef(b.Ref) == nil {
		_ = json.Unmarshal(spec.Document, &doc)
		return doc, "", nil
	}
	if spec.Schema == nil {
		return nil, "", nil
	}
	raw, v, err := k.schemaOf(ctx, spec, schemaTarget(b))
	if err != nil {
		r := unreadableSchema(spec, b.Kind, err)
		return nil, "", &r
	}
	_ = json.Unmarshal(raw, &doc) // a schema that is no JSON object explains no field
	return doc, v, nil
}

// pageFields is one page of fields from page's cursor.
func pageFields(fields []FieldDetail, page Page, partial, version string) (SchemaPage, error) {
	start, err := strconv.Atoi(cmp.Or(page.Cursor, "0"))
	if err != nil || start < 0 || start > len(fields) {
		return SchemaPage{}, refusal.New(refusal.ArgumentInvalid, "cursor",
			fmt.Sprintf("The argument cursor %q is no position in these %s: pass the next a page answered", page.Cursor, words.Count(len(fields), "field", "fields")))
	}
	if page.Limit <= 0 || page.Limit > MaxListPage {
		page.Limit = MaxListPage
	}
	out := SchemaPage{Fields: fields[start:min(start+page.Limit, len(fields))], Partial: partial, Version: version}
	if end := start + page.Limit; end < len(fields) {
		out.Next = strconv.Itoa(end)
	}
	return out, nil
}

// under is whether the field at path p is want or under it.
func under(p, want string) bool {
	return p == want || strings.HasPrefix(p, want+".") || strings.HasPrefix(p, want+"[]")
}

// overlaps is whether the node at s, not walked, may hold fields at or
// under want: s is the root, want is empty, or either is under the other.
func overlaps(s, want string) bool {
	s = strings.ReplaceAll(s, "[]", "")
	return s == "" || want == "" || under(s, want) || under(want, s)
}

// fieldsOf is every field of b and the nodes not walked ("" for the root):
// its parameters, each with the field of doc it binds to (whose
// description and deprecation it inherits when it states none), or the
// fields of doc when b declares no parameters and its kind's schema is the
// contract. Any other kind with no parameters holds no field.
func fieldsOf(b Block, spec KindSpec, doc map[string]any) ([]FieldDetail, []string) {
	ref := cmp.Or(references[spec.SchemaSource], "none")
	if len(b.Params) == 0 {
		if spec.SchemaSource != SchemaContract || b.ParamsUnread != "" {
			return nil, nil
		}
		return walkFields(doc, ref)
	}
	fields, skipped := walkFields(b.Params, ref)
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
	return fields, skipped
}

// branching are the schema keywords whose branches walkFields does not
// walk.
var branching = []string{"oneOf", "anyOf", "allOf"}

// walkFields is the leaf fields of the schema node doc, by dotted path in
// key order, and the nodes whose branches it did not walk ("" for the
// root): a node with properties holds fields, an array whose items are a
// schema is one field and its items' fields (name[].field), any other node
// is one field.
// ponytail: oneOf, anyOf and allOf branches are not walked; the answer says
// where, so a field under one reads unknown, never absent.
func walkFields(doc map[string]any, ref string) ([]FieldDetail, []string) {
	var out []FieldDetail
	var skipped []string
	var walk func(prefix string, node map[string]any)
	walk = func(prefix string, node map[string]any) {
		if key, branches := taggedUnion(node); key != "" {
			// a tagged union (a gate's type) is walked branch by branch: each
			// field says the branch it belongs to (unified audit R9-33)
			consts := make([]any, len(branches))
			for i, b := range branches {
				consts[i] = b.tag
			}
			out = append(out, FieldDetail{Path: prefix + key, Type: "string", Enum: consts, Required: true, Reference: ref,
				Description: "Which branch the document is: each other field below applies only to the branch its when names."})
			for _, b := range branches {
				fs, sk := walkFields(b.node, ref)
				for _, f := range fs {
					if f.Path == key {
						continue
					}
					f.Path, f.When = prefix+f.Path, key+": "+fmt.Sprint(b.tag)
					out = append(out, f)
				}
				for _, x := range sk {
					skipped = append(skipped, strings.TrimSuffix(prefix+x, "."))
				}
			}
		} else if slices.ContainsFunc(branching, func(k string) bool { return node[k] != nil }) {
			skipped = append(skipped, strings.TrimSuffix(prefix, "."))
		}
		props, _ := node["properties"].(map[string]any)
		required, _ := node["required"].([]any)
		for _, name := range slices.Sorted(maps.Keys(props)) {
			child, ok := props[name].(map[string]any)
			if !ok {
				continue
			}
			if inner, _ := child["properties"].(map[string]any); len(inner) > 0 {
				walk(prefix+name+".", child)
				continue
			}
			out = append(out, detailOf(prefix+name, child, slices.Contains(required, any(name)), ref))
			if items, _ := child["items"].(map[string]any); items != nil {
				if inner, _ := items["properties"].(map[string]any); len(inner) == 0 {
					// a list of plain values: each item is one field, with the
					// constraints the validator enforces on it (R11-33)
					out = append(out, detailOf(prefix+name+"[]", items, false, ref))
				}
				walk(prefix+name+"[].", items)
			} else if slices.ContainsFunc(branching, func(k string) bool { return child[k] != nil }) {
				skipped = append(skipped, prefix+name)
			}
		}
	}
	walk("", doc)
	return out, skipped
}

// unionBranch is one branch of a tagged union: its discriminator value and
// its schema.
type unionBranch struct {
	tag  any
	node map[string]any
}

// taggedUnion is the discriminator key and branches of node when node is a
// oneOf whose every branch is an object that fixes the same property to a
// const (a gate block's type), else "".
func taggedUnion(node map[string]any) (string, []unionBranch) {
	raw, _ := node["oneOf"].([]any)
	var key string
	var out []unionBranch
	for _, x := range raw {
		b, _ := x.(map[string]any)
		props, _ := b["properties"].(map[string]any)
		found := ""
		for _, k := range slices.Sorted(maps.Keys(props)) {
			if p, _ := props[k].(map[string]any); p != nil && p["const"] != nil && (key == "" || key == k) {
				found = k
				break
			}
		}
		if found == "" {
			return "", nil
		}
		key = found
		out = append(out, unionBranch{tag: props[key].(map[string]any)["const"], node: b})
	}
	if len(out) < 2 {
		return "", nil
	}
	return key, out
}

// detailOf is the field at path whose schema node is node; a nil node
// explains nothing beyond its path.
func detailOf(path string, node map[string]any, required bool, ref string) FieldDetail {
	d := FieldDetail{Path: path, Required: required, Reference: ref, Default: node["default"]}
	d.Type, _ = node["type"].(string)
	d.Enum, _ = node["enum"].([]any)
	d.Description, _ = node["description"].(string)
	d.Deprecated, _ = node["deprecated"].(bool)
	d.Owner, _ = node["x-pacto-owner"].(string)
	d.Tier, _ = node["x-pacto-tier"].(string)
	if v, ok := number(node["minimum"]); ok {
		d.Minimum = &v
	}
	if v, ok := number(node["maximum"]); ok {
		d.Maximum = &v
	}
	for _, k := range constraintKeys {
		if v, ok := node[k]; ok {
			if d.Constraints == nil {
				d.Constraints = map[string]any{}
			}
			d.Constraints[k] = v
		}
	}
	return d
}
