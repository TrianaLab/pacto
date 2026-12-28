package block

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// FieldChange is one field a change sets, by dotted path: what it was and
// what it becomes, in plain text ("" before: the field is new; "" after: it
// is removed).
type FieldChange struct {
	Key  string `json:"key" doc:"The field's dotted path"`
	From string `json:"from" doc:"Its published value, empty when the field is new"`
	To   string `json:"to" doc:"Its value after the change, empty when the change removes it"`
	// Weakens says, in plain words, how the change loosens a gate or a
	// safety setting (unified audit R7-34): a reviewing person must see high
	// -> critical, never a bare path. Empty when it loosens nothing.
	Weakens string `json:"weakens,omitempty" doc:"How the change loosens a gate or safety setting, empty when it loosens nothing"`
}

// FieldChanges are the fields that differ between the published document
// was and the changed document now (YAML or JSON), sorted by path: the one
// field-level diff every surface that shows a change reads (cold test 15
// B2), so a page, a dialog, the CLI and MCP never disagree on what a draft
// changes. A document that is no mapping is compared whole, under the key
// name.
func FieldChanges(name string, was, now []byte) []FieldChange {
	var a, b map[string]any
	if yaml.Unmarshal(was, &a) != nil || yaml.Unmarshal(now, &b) != nil {
		if string(was) == string(now) {
			return nil
		}
		return []FieldChange{{Key: name, From: textOr(was, "the published text"), To: textOr(now, "a new text")}}
	}
	return FieldChangesOf(a, b)
}

// FieldChangesOf is FieldChanges over decoded documents: every plan that
// diffs a document (settings, gate, Stage, platform map, golden path) and
// every draft reads it, so a field's before and after and whether it weakens
// a gate are said the same on every surface.
func FieldChangesOf(was, now map[string]any) []FieldChange {
	fa, fb := map[string]any{}, map[string]any{}
	leaves(was, "", fa)
	leaves(now, "", fb)
	var out []FieldChange
	for _, k := range ChangedKeys(was, now) {
		from, to := valueWord(fa[k]), valueWord(fb[k])
		out = append(out, FieldChange{Key: k, From: from, To: to, Weakens: Weakens(k, from, to)})
	}
	return out
}

// textOr is said for a whole document that is no mapping, so a diff of
// prose says that it changed and never prints it; empty when there is none.
func textOr(doc []byte, said string) string {
	if len(doc) == 0 {
		return ""
	}
	return said
}

// valueWord is a leaf in plain text: a list of scalars joined with ", ",
// any other object as JSON.
func valueWord(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			if _, obj := e.(map[string]any); obj {
				return jsonWord(v)
			}
			if _, list := e.([]any); list {
				return jsonWord(v)
			}
			parts[i] = valueWord(e)
		}
		return strings.Join(parts, ", ")
	case map[string]any:
		return jsonWord(v)
	}
	return fmt.Sprint(v)
}

func jsonWord(v any) string {
	b, _ := json.Marshal(v) // decoded YAML always marshals
	return string(b)
}

// FieldsSaid names the fields at keys (dotted paths) the way a form labels
// them, inside a sentence: "the timezone and the min approvers", never the
// keys (timezone, approval.minApprovers). Each reads as its last segment in
// words, as the dashboard's field label rule (kit/labels.ts labelOf) reads
// it, and two keys of one label read once.
func FieldsSaid(keys []string) string {
	var said []string
	for _, k := range keys {
		leaf := k[strings.LastIndex(k, ".")+1:]
		var b strings.Builder
		for i, r := range leaf {
			switch {
			case r == '_' || r == '-':
				b.WriteByte(' ')
			case r >= 'A' && r <= 'Z' && i > 0:
				b.WriteByte(' ')
				b.WriteRune(r + 'a' - 'A')
			default:
				b.WriteRune(r)
			}
		}
		if w := "the " + strings.ToLower(b.String()); !slices.Contains(said, w) {
			said = append(said, w)
		}
	}
	if len(said) < 2 {
		return strings.Join(said, "")
	}
	return strings.Join(said[:len(said)-1], ", ") + " and " + said[len(said)-1]
}
