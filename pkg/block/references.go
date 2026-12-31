package block

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/anypath"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// A document field that names an entry of Settings says so in its schema:
// "x-pacto-reference" is the dotted path of the Settings list it names
// (each entry's name) or map (each key), on the field or on its items, and
// "x-pacto-reference-prefix" the prefix an item carries when only some of
// a list's items are references (an approver's team:<name>).
// "x-pacto-reference-when-listed" says the names are judged only once
// Settings lists any: declare.teams lists no teams until a person declares
// them, so with none listed (or no Settings published) any team stands; a
// Settings that cannot be read is never "none listed".

// SettingsRead is the newest Settings declaration a plan resolves names
// against, read once and only when a field names something: Values nil
// with Why set when it could not be read, with Why empty when none is
// published.
type SettingsRead func() (values map[string]any, why string)

// CheckReferences refuses each name values sets on a reference field of
// doc that Settings does not hold, at values.<field>. A name it cannot
// resolve, because Settings is unpublished or unreadable, is refused too:
// an unresolved reference blocks, never reads ready (R15-09).
func CheckReferences(doc []byte, values map[string]any, settings SettingsRead) []refusal.Refusal {
	var schema map[string]any
	_ = json.Unmarshal(doc, &schema) // the embedded documents are JSON objects
	schema, _ = branch(schema, values)
	props, _ := schema["properties"].(map[string]any)
	var out []refusal.Refusal
	read, loaded := map[string]any(nil), false
	why := ""
	for _, field := range slices.Sorted(maps.Keys(props)) {
		node, _ := props[field].(map[string]any)
		list, whenListed, names := referenceOf(node, values[field])
		if list == "" || len(names) == 0 {
			continue
		}
		if !loaded {
			read, why = settings()
			loaded = true
		}
		at := "values." + field
		if read == nil && why == "" && whenListed {
			continue // no Settings published, so none listed
		}
		if read == nil {
			msg := "No Settings declaration is published under the registry, so " + list + " holds no " + strings.Join(names, ", ") + ": publish Settings with it first (a person does), then name it."
			code := refusal.NotFound
			if why != "" {
				code = refusal.RegistryUnreadable
				msg = "The Settings declaration cannot be read (" + why + "), so Pacto cannot tell whether " + strings.Join(names, ", ") + " is one of " + list + ": it is not taken until Settings reads."
			}
			out = append(out, *refusal.New(code, at, msg))
			continue
		}
		held := heldNames(read, list)
		if whenListed && len(held) == 0 {
			continue // Settings lists none, so none is judged
		}
		for _, n := range notHeld(list, held, names) {
			out = append(out, *refusal.New(refusal.NotFound, at, "The "+strings.TrimSuffix(lastSegment(list), "s")+" "+n+" is not one of "+list+" in Settings: add it there first (a person does), or name one that is."))
		}
	}
	return out
}

// referenceOf is the Settings path field names into, whether its names
// are judged only once Settings lists any, and the names v sets there, each
// without the prefix its items carry ("" when the field names nothing).
func referenceOf(node map[string]any, v any) (list string, whenListed bool, names []string) {
	if l, ok := node["x-pacto-reference"].(string); ok {
		whenListed, _ = node["x-pacto-reference-when-listed"].(bool)
		if s, ok := v.(string); ok && s != "" {
			names = []string{s}
		}
		return l, whenListed, names
	}
	items, _ := node["items"].(map[string]any)
	l, ok := items["x-pacto-reference"].(string)
	if !ok {
		return "", false, nil
	}
	whenListed, _ = items["x-pacto-reference-when-listed"].(bool)
	prefix, _ := items["x-pacto-reference-prefix"].(string)
	xs, _ := v.([]any)
	for _, x := range xs {
		s, _ := x.(string)
		if n, ok := strings.CutPrefix(s, prefix); ok && n != "" {
			names = append(names, n)
		}
	}
	return l, whenListed, names
}

// heldNames is each name Settings holds at the dotted path list: a list's
// entry names or a map's keys.
// notHeld is each of names that held, the names list holds in Settings, lacks. A team is read in one form on both sides
// (RC38): team:payments-team names the payments team Settings declares as payments.
func notHeld(list string, held, names []string) []string {
	if list == "declare.teams" {
		return teamsNotHeld(held, names)
	}
	var out []string
	for _, n := range names {
		if !slices.Contains(held, n) {
			out = append(out, n)
		}
	}
	return out
}

func teamsNotHeld(teams, named []string) []string {
	var out []string
	for _, team := range named {
		if !slices.ContainsFunc(teams, func(h string) bool { return contract.SameTeam(h, team) }) {
			out = append(out, team)
		}
	}
	return out
}

func heldNames(settings map[string]any, list string) []string {
	switch v := anypath.Get(settings, strings.Split(list, ".")...).(type) {
	case map[string]any:
		return slices.Sorted(maps.Keys(v))
	case []any:
		var out []string
		for _, e := range v {
			if e, ok := e.(map[string]any); ok {
				name, _ := e["name"].(string)
				out = append(out, name)
			}
		}
		return out
	}
	return nil
}

func lastSegment(path string) string { return path[strings.LastIndex(path, ".")+1:] }
