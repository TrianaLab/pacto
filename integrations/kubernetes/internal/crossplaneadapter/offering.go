/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package crossplaneadapter

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/runtime"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/schemax"
)

// offeringSchema is what the adapter reads from the offering an intent pins:
// its class enum, the only classes that select a Composition, and the
// sensitive paths (writeOnly or format password) a mismatch never lists,
// and its version, which labels what the adapter writes.
type offeringSchema struct {
	classes   []string
	sensitive map[string]bool
	version   string
	// identityField is the claim field an identity output of the offering's
	// producers file binds the workload's ServiceAccount to, "" for none.
	identityField string
	// doc is the schema, read for the fields that name another of the
	// consumer's configurations (x-pacto-dependency).
	doc map[string]any
}

// readOffering reads the configuration schemas the offering bundle b
// declares. ponytail: every schema of the offering counts (an offering
// declares one); key them by the consumer's configuration if one declares more.
func readOffering(b *contract.Bundle) (offeringSchema, error) {
	out := offeringSchema{sensitive: map[string]bool{}, version: b.Contract.Service.Version}
	read := 0
	for _, c := range b.Contract.Configurations {
		if c.Schema == "" {
			continue
		}
		data, err := fs.ReadFile(b.FS, c.Schema)
		var doc map[string]any
		if err == nil {
			err = json.Unmarshal(data, &doc)
		}
		if err != nil {
			return offeringSchema{}, fmt.Errorf("the offering schema %s: %w", c.Schema, err)
		}
		read++
		out.doc = doc
		for _, p := range schemax.Parameters(doc) {
			if p.Path != classKey {
				continue
			}
			for _, v := range p.Enum {
				if s, ok := v.(string); ok && !slices.Contains(out.classes, s) {
					out.classes = append(out.classes, s)
				}
			}
		}
		sensitivePaths(doc, "", out.sensitive)
	}
	if read == 0 {
		return offeringSchema{}, errors.New("the offering declares no configuration schema")
	}
	if data, err := fs.ReadFile(b.FS, producer.OfferingFile); err == nil {
		bind, err := producer.ParseBinding(data)
		if err != nil {
			return offeringSchema{}, fmt.Errorf("the offering's %s: %w", producer.OfferingFile, err)
		}
		if bind.Outputs.Identity != nil {
			out.identityField = bind.Outputs.Identity.ServiceAccountField
		}
	}
	return out, nil
}

// sensitivePaths adds to out the dot path, under prefix, of every property of
// node that is writeOnly or of format password.
func sensitivePaths(node map[string]any, prefix string, out map[string]bool) {
	props, _ := node["properties"].(map[string]any)
	for k, v := range props {
		sub, _ := v.(map[string]any)
		path := k
		if prefix != "" {
			path = prefix + "." + k
		}
		if sub["writeOnly"] == true || sub["format"] == "password" {
			out[path] = true
			continue
		}
		sensitivePaths(sub, path, out)
	}
}

// resolveDependencyRefs is values with each value of a field doc closes
// with x-pacto-dependency, a configuration of the same consumer, replaced by
// the object rendered names for it in the same environment. A configuration
// rendered names none of is a ParameterOutOfRange refusal: the plan said it
// exists, so it is not provisioned there.
func resolveDependencyRefs(values map[string]any, doc map[string]any, env string,
	rendered func(configuration string) (string, bool)) (map[string]any, error) {
	out, _ := runtime.DeepCopyJSONValue(values).(map[string]any) // values are JSON-decoded from the intent
	return out, substitute(doc, out, nil, env, rendered)
}

// substitute replaces, in set, each value of a property of node closed
// with x-pacto-dependency (at path at below the root).
func substitute(node, set map[string]any, at []string, env string, rendered func(string) (string, bool)) error {
	props, _ := node["properties"].(map[string]any)
	for _, k := range slices.Sorted(maps.Keys(props)) {
		sub, _ := props[k].(map[string]any)
		p := append(slices.Clone(at), k)
		if child, ok := set[k].(map[string]any); ok {
			if err := substitute(sub, child, p, env, rendered); err != nil {
				return err
			}
			continue
		}
		name, isString := set[k].(string)
		if _, dep := schemax.Dependency(sub); !dep || !isString {
			continue
		}
		object, ok := rendered(name)
		if !ok {
			return fmt.Errorf("%s: %s names %s, which is not provisioned in %s", refusal.ParameterOutOfRange, strings.Join(p, "."), name, env)
		}
		set[k] = object
	}
	return nil
}
