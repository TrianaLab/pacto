package block

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// The closed documents of the installation's own kinds. settings is the
// chart's values.schema.json with its references inlined and the subtrees
// another chart or Kubernetes validates closed to the keys Pacto declares
// (TestSettingsSchemaCopyMatchesChart regenerates it with -update).
var (
	//go:embed schema/settings.schema.json
	settingsDocument []byte
	//go:embed schema/policy.schema.json
	policyDocument []byte
	//go:embed schema/agent-access.schema.json
	agentAccessDocument []byte
	//go:embed schema/ladder.schema.json
	ladderDocument []byte
	//go:embed schema/placement.schema.json
	placementDocument []byte
	//go:embed schema/catalog.schema.json
	catalogDocument []byte
	//go:embed schema/stage.schema.json
	stageDocument []byte
	//go:embed schema/tools.txt
	agentTools string
)

// AgentTools is every tool a Pacto MCP server lists at this version
// (tools/list over the widest composition), which an agent-access grant's
// tools bind to. TestAgentToolsMatchToolsList in internal/mcp regenerates
// it with -update.
func AgentTools() []string { return strings.Fields(agentTools) }

// TierSensitivePerson marks a node of a kind's document whose change only a
// person makes (SettingNeedsPerson), the node and everything under it.
const TierSensitivePerson = "sensitive-person"

// RestartKeyword marks a node of the settings document whose change the
// operator applies only by rolling its own Deployment, the node and
// everything under it.
const RestartKeyword = "x-pacto-restart"

// SensitiveKeys are the dotted paths of the nodes of doc that carry
// x-pacto-tier: sensitive-person, sorted; "" is the document itself. The
// list is read from the schema only: no key needs a person unless its
// schema says so.
func SensitiveKeys(doc []byte) []string {
	return marked(doc, schemax.TierKeyword, TierSensitivePerson)
}

// RestartKeys are the dotted paths of the nodes of doc that carry
// x-pacto-restart: true, sorted, read from the schema only.
func RestartKeys(doc []byte) []string { return marked(doc, RestartKeyword, true) }

// marked are the dotted paths of the nodes of doc whose keyword is value,
// sorted; "" is the document itself.
func marked(doc []byte, keyword string, value any) []string {
	var root map[string]any
	_ = json.Unmarshal(doc, &root) // the embedded documents are JSON objects
	var out []string
	var walk func(node map[string]any, path string)
	walk = func(node map[string]any, path string) {
		if node[keyword] == value {
			out = append(out, path)
		}
		props, _ := node["properties"].(map[string]any)
		for name, sub := range props {
			if m, ok := sub.(map[string]any); ok {
				walk(m, strings.TrimPrefix(path+"."+name, "."))
			}
		}
	}
	walk(root, "")
	slices.Sort(out)
	return out
}

// DocumentOf is the closed document of kind's row, nil for a kind with no
// row.
func DocumentOf(kind Kind) []byte {
	i := slices.IndexFunc(Kinds(), func(s KindSpec) bool { return s.Kind == kind })
	if i < 0 {
		return nil
	}
	return Kinds()[i].Document
}

// WholeDocumentKinds take their values as the kind's whole closed
// document, with no block or start to fill.
var WholeDocumentKinds = []Kind{KindSettings, KindPolicy, KindAgentAccess, KindLadder, KindPlacement, KindCatalog, KindStage}

// WholeDocumentKindList is WholeDocumentKinds as help says it: "settings,
// policy, ... or stage", so the help of pacto block get never lists fewer
// kinds than a bare name reads (unified audit R4-38).
func WholeDocumentKindList() string {
	names := make([]string, len(WholeDocumentKinds))
	for i, k := range WholeDocumentKinds {
		names[i] = string(k)
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

// DocumentRef is the closed document of the whole-document kind r names
// when r is only that kind's name (no tag, no digest), decoded; nil for any
// other reference.
func DocumentRef(r Ref) schemax.Doc {
	if r.Version != "" || r.Digest != "" || !slices.Contains(WholeDocumentKinds, Kind(r.Repo)) {
		return nil
	}
	var doc schemax.Doc
	_ = json.Unmarshal(DocumentOf(Kind(r.Repo)), &doc) // the embedded documents always decode (TestSettingsSchemaIsClosed)
	return doc
}

// KindSchemaRef is the closed document of the block kind r names when r is
// only a registered kind's name (no tag, no digest), decoded; nil for any
// other reference. Every kind's schema reads by its bare name on every
// surface (pacto block get <kind> --detail input_schema, pacto_block_get
// {ref: <kind>}), producer included, from the kind's document and never a
// package file (unified audit R14-31, RC80). A whole-document kind's is
// DocumentRef's.
func KindSchemaRef(r Ref) schemax.Doc {
	if r.Version != "" || r.Digest != "" || strings.Contains(r.Repo, "/") || DocumentOf(Kind(r.Repo)) == nil {
		return nil
	}
	var doc schemax.Doc
	_ = json.Unmarshal(DocumentOf(Kind(r.Repo)), &doc) // a kind's document is embedded and always decodes
	return doc
}

// ChangedKeys are the dotted paths of the leaves that differ between was
// and now, sorted: a scalar, a list or an empty object is a leaf.
func ChangedKeys(was, now map[string]any) []string {
	a, b := map[string]any{}, map[string]any{}
	leaves(was, "", a)
	leaves(now, "", b)
	var out []string
	for k := range maps.Keys(b) {
		if !reflect.DeepEqual(a[k], b[k]) {
			out = append(out, k)
		}
	}
	for k := range maps.Keys(a) {
		if _, ok := b[k]; !ok {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// leaves flattens m under prefix into out.
func leaves(m map[string]any, prefix string, out map[string]any) {
	for k, v := range m {
		p := strings.TrimPrefix(prefix+"."+k, ".")
		if sub, ok := v.(map[string]any); ok && len(sub) > 0 {
			leaves(sub, p, out)
			continue
		}
		out[p] = v
	}
}

// Covered are the changed keys one of marked covers (the key itself, a key
// under it, or a changed subtree holding it), sorted: the keys that need a
// person among the sensitive ones, or a restart among the restart ones.
func Covered(marked, changed []string) []string {
	var out []string
	for _, c := range changed {
		if slices.ContainsFunc(marked, func(s string) bool {
			return s == "" || c == s || strings.HasPrefix(c, s+".") || strings.HasPrefix(s, c+".")
		}) {
			out = append(out, c)
		}
	}
	return out
}

// CheckDocument is [Check] over values against doc, a kind's closed
// document: only the properties values names (and those a node requires)
// are kept, so a document past the schema size bounds, such as the
// chart's, is judged in the part a change touches.
func CheckDocument(ctx context.Context, doc []byte, values map[string]any) []refusal.Refusal {
	var schema map[string]any
	_ = json.Unmarshal(doc, &schema) // the embedded documents are JSON objects
	schema, values = branch(schema, values)
	// A key's name says nothing about these documents: writeOnly marks each
	// credential, so the name rule of Check is dropped for it, and a
	// sensitive literal is that one mistake, never also its type.
	sensitive := sensitiveLiterals(schema, values, "values")
	out := slices.DeleteFunc(Check(ctx, Input{Block: Block{Params: prune(schema, values)}, Values: values}), func(r refusal.Refusal) bool {
		return r.Code == refusal.ParameterSensitive || slices.ContainsFunc(sensitive, func(s refusal.Refusal) bool {
			return r.Path == s.Path || strings.HasPrefix(r.Path, s.Path+".")
		})
	})
	out = append(out, sensitive...)
	// a change window (x-pacto-window) that is open at every moment holds
	// nothing, so a gate of it can never be used (R16-08, RC05)
	if schema["x-pacto-window"] == true && len(out) == 0 && windowAlwaysOpen(values) {
		out = append(out, *refusal.New(refusal.ParameterRequired, "values.days",
			"A change window that is open every day at every hour holds nothing: choose the days or the hours it is open, or add a freeze."))
	}
	// a list the schema marks rising (x-pacto-rising) whose items hold their
	// shape: each item covers more than the one before it
	props, _ := schema["properties"].(map[string]any)
	for _, field := range slices.Sorted(maps.Keys(props)) {
		if node, _ := props[field].(map[string]any); node["x-pacto-rising"] != true || slices.ContainsFunc(out, func(r refusal.Refusal) bool { return strings.HasPrefix(r.Path, "values."+field) }) {
			continue
		}
		if why := notRising(values[field]); why != "" {
			out = append(out, *refusal.New(refusal.ParameterOutOfRange, "values."+field, validation.Sentence("The field values."+field+" "+why)))
		}
	}
	return out
}

// windowAlwaysOpen says a change window's values open it at every moment:
// every day (none named, or all seven), every hour (none named, or a range
// that starts where it ends) and no freeze.
func windowAlwaysOpen(values map[string]any) bool {
	days, _ := values["days"].([]any)
	hours, _ := values["hours"].(string)
	start, end, _ := strings.Cut(hours, "-")
	freezes, _ := values["freezes"].([]any)
	return (len(days) == 0 || len(days) >= 7) && start == end && len(freezes) == 0
}

// notRising says why the items of a rising list (counts such as 2, or
// percentages such as 25%, which the schema keeps under 100) do not each
// cover more than the one before of the same kind, or "".
func notRising(v any) string {
	items, _ := v.([]any)
	prev, prevPct := -1, false
	for i, x := range items {
		s, _ := x.(string)
		pct := strings.HasSuffix(s, "%")
		n, err := strconv.Atoi(strings.TrimSuffix(s, "%"))
		switch {
		case err != nil:
			return ""
		case i > 0 && pct == prevPct && n <= prev:
			return "rises: " + s + " covers no more than " + fmt.Sprint(items[i-1]) + " before it"
		}
		prev, prevPct = n, pct
	}
	return ""
}

// sensitiveLiterals refuses, with ParameterSensitive at its path, each
// value under a writeOnly node of node that is not a Secret reference
// ({secretKeyRef: {name, key}}), and each string that is a URL carrying a
// credential (schemax.SensitiveValue), lists included, so a settings
// declaration never carries a secret into the registry.
func sensitiveLiterals(node map[string]any, v any, path string) []refusal.Refusal {
	if node["writeOnly"] == true {
		if v == nil || secretKeyRef(v) {
			return nil
		}
		return []refusal.Refusal{*refusal.New(refusal.ParameterSensitive, path, "The field "+path+" is a credential: set it through a Secret reference, {secretKeyRef: {name, key}}, never a literal")}
	}
	var out []refusal.Refusal
	switch v := v.(type) {
	case string:
		if schemax.SensitiveValue(v) {
			out = append(out, *refusal.New(refusal.ParameterSensitive, path, "The field "+path+" holds a URL that carries a credential"))
		}
	case map[string]any:
		props, _ := node["properties"].(map[string]any)
		for _, k := range slices.Sorted(maps.Keys(v)) {
			child, _ := props[k].(map[string]any)
			if child == nil {
				child, _ = node["additionalProperties"].(map[string]any)
			}
			out = append(out, sensitiveLiterals(child, v[k], path+"."+k)...)
		}
	case []any:
		items, _ := node["items"].(map[string]any)
		for i, e := range v {
			out = append(out, sensitiveLiterals(items, e, path+"."+strconv.Itoa(i))...)
		}
	}
	return out
}

// secretKeyRef reports whether v is exactly {secretKeyRef: {name, key}}
// with two non-empty strings.
func secretKeyRef(v any) bool {
	m, _ := v.(map[string]any)
	ref, _ := m["secretKeyRef"].(map[string]any)
	name, _ := ref["name"].(string)
	key, _ := ref["key"].(string)
	return len(m) == 1 && len(ref) == 2 && name != "" && key != ""
}

// branch is the member of schema's oneOf whose type constant values name,
// so a gate is judged against its own type alone; a type no member names
// is judged against the list of types, its other fields unread. A schema
// with no oneOf is itself.
func branch(schema, values map[string]any) (map[string]any, map[string]any) {
	members, ok := schema["oneOf"].([]any)
	if !ok {
		return schema, values
	}
	var types []any
	for _, m := range members {
		member, _ := m.(map[string]any)
		props, _ := member["properties"].(map[string]any)
		typ, _ := props["type"].(map[string]any)
		if typ["const"] == values["type"] {
			return member, values
		}
		types = append(types, typ["const"])
	}
	return map[string]any{"type": "object", "additionalProperties": false, "required": []any{"type"},
		"properties": map[string]any{"type": map[string]any{"type": "string", "enum": types}}}, map[string]any{"type": values["type"]}
}

// prune is node keeping, at each object, the properties values names and
// those it requires; a property values does not name is not walked.
func prune(node map[string]any, values map[string]any) map[string]any {
	props, ok := node["properties"].(map[string]any)
	if !ok {
		return node
	}
	required, _ := node["required"].([]any)
	kept := map[string]any{}
	for name, sub := range props {
		v, named := values[name]
		if !named && !slices.Contains(required, any(name)) {
			continue
		}
		m, isObj := sub.(map[string]any)
		vm, _ := v.(map[string]any)
		if isObj {
			sub = prune(m, vm)
		}
		kept[name] = sub
	}
	out := maps.Clone(node)
	out["properties"] = kept
	return out
}
