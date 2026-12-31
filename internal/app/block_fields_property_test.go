package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// R15-09 (RC05), the field property: every field of every document kind is
// judged by the one plan check. A value the field's schema cannot hold is
// refused at that field with a reason, and a field that names an entry of
// Settings (x-pacto-reference) is a blocking refusal, never a note, when
// Settings cannot be read. The dashboard's field validator is this plan
// check (kit/fieldCheck.svelte.ts), so what this test holds holds on every
// form.

// fieldLeaf is one field of a document schema: its dotted path, its schema
// node and the discriminator values its branch needs (a gate's type).
type fieldLeaf struct {
	path []string
	node map[string]any
	base map[string]any
}

// schemaLeaves is every leaf field of schema: each property that is no
// object of properties, inside every oneOf branch that a const property
// discriminates.
func schemaLeaves(schema map[string]any) []fieldLeaf {
	var out []fieldLeaf
	var walk func(n map[string]any, at []string, base map[string]any)
	walk = func(n map[string]any, at []string, base map[string]any) {
		props, _ := n["properties"].(map[string]any)
		for k, v := range props {
			c, _ := v.(map[string]any)
			if _, isConst := c["const"]; isConst {
				continue
			}
			if sub, ok := c["properties"].(map[string]any); ok && len(sub) > 0 {
				walk(c, append(slices.Clone(at), k), base)
				continue
			}
			out = append(out, fieldLeaf{path: append(slices.Clone(at), k), node: c, base: base})
		}
		branches, _ := n["oneOf"].([]any)
		for _, b := range branches {
			bm, _ := b.(map[string]any)
			disc := map[string]any{}
			bprops, _ := bm["properties"].(map[string]any)
			for k, v := range bprops {
				if c, ok := v.(map[string]any)["const"]; ok {
					disc[k] = c
				}
			}
			walk(bm, at, disc)
		}
	}
	walk(schema, nil, nil)
	return out
}

// invalidFor is a value the field's schema never holds: another JSON type
// than every type it allows.
func invalidFor(node map[string]any) any {
	types := map[string]bool{}
	switch t := node["type"].(type) {
	case string:
		types[t] = true
	case []any:
		for _, x := range t {
			types[fmt.Sprint(x)] = true
		}
	}
	enum, _ := node["enum"].([]any)
	switch {
	case len(enum) > 0 && !types["object"] && !types["array"]:
		return "zzz-not-one-of-the-enum"
	case !types["object"]:
		return map[string]any{"zzz": true}
	default:
		return []any{"zzz"}
	}
}

// valuesAt is base with v set at path.
func valuesAt(base map[string]any, path []string, v any) map[string]any {
	out := map[string]any{}
	for k, x := range base {
		out[k] = x
	}
	m := out
	for _, k := range path[:len(path)-1] {
		n := map[string]any{}
		m[k] = n
		m = n
	}
	m[path[len(path)-1]] = v
	return out
}

// sampleRef is a value a reference field names: a string, or a list of one
// (with the prefix an approver's team carries).
func sampleRef(node map[string]any) any {
	if items, ok := node["items"].(map[string]any); ok {
		p, _ := items["x-pacto-reference-prefix"].(string)
		return []any{p + "zzz-nobody"}
	}
	return "zzz-nobody"
}

// settingsWords is how a schema description names an entry of Settings: a
// field that says it is one of delivery.gates.providers or declare.teams in
// Settings is a reference, whatever it is called.
var settingsWords = regexp.MustCompile(`(of|in) (delivery|declare|sources)\.[a-zA-Z.]+ in Settings`)

// planFieldValues is the refusals of a plan of a kind block named fields with
// values in env: the plan's, else the refusal it returns.
func planFieldValues(t *testing.T, env *settingsEnv, kind block.Kind, values map[string]any) []refusal.Refusal {
	ctx := WithBlockCaller(t.Context(), env.person)
	p, err := env.svc.BlockKernel().PlanChange(ctx, block.Change{Kind: kind, Name: "fields", Registry: env.registry, Edit: &block.Edit{Values: values}})
	if r, ok := refusal.As(err); ok && len(p.Refusals) == 0 {
		return []refusal.Refusal{*r}
	}
	return p.Refusals
}

// referenceOf is a schema leaf's description and whether it declares
// x-pacto-reference, each read off its items when the leaf itself has none.
func referenceOf(node map[string]any) (desc string, marked bool) {
	desc, _ = node["description"].(string)
	if items, ok := node["items"].(map[string]any); ok && desc == "" {
		desc, _ = items["description"].(string)
	}
	_, marked = node["x-pacto-reference"]
	if items, ok := node["items"].(map[string]any); ok && !marked {
		_, marked = items["x-pacto-reference"]
	}
	return desc, marked
}

func TestEveryFieldIsJudgedByThePlanCheck(t *testing.T) {
	// two installations: one whose registry reads (the field checks) and one
	// whose Settings cannot be read (the references)
	e, dark := newSettingsEnv(t), newSettingsEnv(t)
	dark.svc.sys.refusalRepo = func(string) (*remote.Repository, error) { return nil, errors.New("no credentials") }
	refs := 0
	for _, kind := range block.WholeDocumentKinds {
		var schema map[string]any
		if err := json.Unmarshal(block.DocumentOf(kind), &schema); err != nil {
			t.Fatalf("%s schema: %v", kind, err)
		}
		for _, l := range schemaLeaves(schema) {
			at := strings.Join(l.path, ".")
			// a value the field cannot hold is refused there, with a reason
			rs := planFieldValues(t, e, kind, valuesAt(l.base, l.path, invalidFor(l.node)))
			if !slices.ContainsFunc(rs, func(r refusal.Refusal) bool {
				return r.Message != "" && (strings.Contains(r.Path, at) || strings.Contains(r.Message, l.path[len(l.path)-1]))
			}) {
				t.Errorf("%s %s: an invalid value is not refused there with a reason: %+v", kind, at, rs)
			}
			desc, marked := referenceOf(l.node)
			if !marked && !settingsWords.MatchString(desc) {
				continue
			}
			refs++
			if !marked {
				t.Errorf("%s %s names an entry of Settings but declares no x-pacto-reference, so no plan resolves it", kind, at)
			}
			// a name Settings cannot resolve, while Settings cannot be read, blocks: never a note that reads ready
			rs = planFieldValues(t, dark, kind, valuesAt(l.base, l.path, sampleRef(l.node)))
			if !slices.ContainsFunc(rs, func(r refusal.Refusal) bool { return (r.Path == "values."+at || r.Path == at) && r.Message != "" }) {
				t.Errorf("%s %s: an unresolvable reference is not a blocking refusal: %+v", kind, at, rs)
			}
		}
	}
	if refs == 0 {
		t.Fatal("the property sees no reference field: the detector is broken")
	}
}
