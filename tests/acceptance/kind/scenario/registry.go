package main

import (
	"bytes"
	"context"
	"fmt"
	"reflect"
	"strings"

	"gopkg.in/yaml.v3"
)

// Typed is a typed step a file of its own registers (register), so batches
// of steps land in separate files without touching the schema or the
// dispatch: its YAML key is its kind, its value decodes strictly into it.
type Typed interface {
	Run(ctx context.Context, r *Runner, s *scope, a Action) error
}

// stepValidator is a Typed step that checks its own fields before anything runs.
type stepValidator interface {
	Validate() []error
}

var typedSteps = map[string]func() Typed{}

// register makes kind an action key whose value decodes into new().
func register(kind string, new func() Typed) {
	if _, dup := typedSteps[kind]; dup || actionFields[kind] {
		panic("scenario: step kind " + kind + " registered twice")
	}
	typedSteps[kind] = new
}

// actionFields are the YAML keys Action declares itself.
var actionFields = func() map[string]bool {
	out := map[string]bool{}
	t := reflect.TypeOf(Action{})
	for i := 0; i < t.NumField(); i++ {
		if name, _, _ := strings.Cut(t.Field(i).Tag.Get("yaml"), ","); name != "" && name != "-" {
			out[name] = true
		}
	}
	return out
}()

// UnmarshalYAML splits a registered step's key off the action's own keys
// and decodes both strictly (an unknown key is an error, as everywhere).
func (a *Action) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: an action is a mapping", n.Line)
	}
	rest := &yaml.Node{Kind: yaml.MappingNode}
	var step Typed
	kind := ""
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		mk, registered := typedSteps[k.Value]
		switch {
		case registered && step != nil:
			return fmt.Errorf("line %d: an action has exactly one kind, this one has %s and %s", k.Line, kind, k.Value)
		case registered:
			step, kind = mk(), k.Value
			if err := decodeStrict(v, step); err != nil {
				return fmt.Errorf("line %d: %s: %w", k.Line, kind, err)
			}
		case !actionFields[k.Value]:
			return fmt.Errorf("line %d: field %s not found in type main.Action", k.Line, k.Value)
		default:
			rest.Content = append(rest.Content, k, v)
		}
	}
	type plain Action
	var p plain
	if err := decodeStrict(rest, &p); err != nil {
		return fmt.Errorf("line %d: %w", n.Line, err)
	}
	*a = Action(p)
	a.Typed, a.TypedKind = step, kind
	return nil
}

// decodeStrict decodes a node refusing unknown keys (a node's own Decode
// does not keep the decoder's KnownFields).
func decodeStrict(n *yaml.Node, out any) error {
	b, _ := yaml.Marshal(n) // a node yaml decoded marshals back
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	return dec.Decode(out)
}
