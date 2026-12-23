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
	"path"
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/runtime"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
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
	// implements is the interface ref of an offering that implements one,
	// "" for a standalone offering.
	implements string
	// cost is what the offering's producers file says an instance costs;
	// unset, an unknown cost, with no file.
	cost producer.Cost
}

// readOffering reads the configuration schemas the offering bundle b
// declares. ponytail: every schema of the offering counts (an offering
// declares one); key them by the consumer's configuration if one declares more.
func readOffering(b *contract.Bundle) (offeringSchema, error) {
	out := offeringSchema{sensitive: map[string]bool{}, version: b.Contract.Service.Version}
	if im := b.Contract.Service.Implements; im != nil {
		out.implements = im.Ref
	}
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
		out.classes = addClasses(out.classes, doc)
		for _, p := range schemax.SensitivePaths(doc) {
			out.sensitive[p] = true
		}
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
		out.cost = bind.Cost
	}
	return out, nil
}

// adapterSchema is what the provider adapter reads from the adapter bundle
// a change renders through: its producers file (target, classes, fields
// and outputs), the sensitive paths of its extensions as source paths
// (extensions.<key>.<path>) and the interface it implements.
type adapterSchema struct {
	binding    producer.Binding
	sensitive  []string
	implements string
}

// readAdapter reads the adapter bundle b through the one loader of a bound
// adapter (validation.ReadOfferingAdapter): a bundle that is no adapter or
// names no target is why the adapter writes nothing.
func readAdapter(b *contract.Bundle) (adapterSchema, error) {
	ad, bind, err := validation.ReadOfferingAdapter(b.Contract, b.FS)
	if err != nil {
		return adapterSchema{}, err
	}
	if bind.Target == nil {
		return adapterSchema{}, fmt.Errorf("%s: the adapter names no target composite kind in %s", refusal.AdapterInterfaceMismatch, producer.OfferingFile)
	}
	out := adapterSchema{binding: bind, implements: b.Contract.Service.Implements.Ref}
	for _, p := range schemax.SensitivePaths(ad.Ext) {
		out.sensitive = append(out.sensitive, schemax.ExtensionsProperty+"."+ad.Key+"."+p)
	}
	return out, nil
}

// implementsOf is why the adapter a may not render for an offering that
// implements iface: the offering implements no interface, or another one
// than a (another digest, or another slug where either names no digest);
// "" when it may.
func (a adapterSchema) implementsOf(iface string) string {
	arepo, _, ad := contract.SplitOCIRef(contract.TrimOCIScheme(a.implements))
	orepo, _, od := contract.SplitOCIRef(contract.TrimOCIScheme(iface))
	switch {
	case iface == "":
		return fmt.Sprintf("%s: the change renders through an adapter of %s, and its offering implements no interface", refusal.AdapterInterfaceMismatch, a.implements)
	case ad != "" && od != "" && ad != od, (ad == "" || od == "") && path.Base(arepo) != path.Base(orepo):
		return fmt.Sprintf("%s: the adapter implements %s, and its offering implements %s", refusal.AdapterInterfaceMismatch, a.implements, iface)
	}
	return ""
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

// addClasses is classes with every class value doc's class parameter
// enumerates that it does not hold yet.
func addClasses(classes []string, doc map[string]any) []string {
	for _, p := range schemax.Parameters(doc) {
		if p.Path != classKey {
			continue
		}
		for _, v := range p.Enum {
			if s, ok := v.(string); ok && !slices.Contains(classes, s) {
				classes = append(classes, s)
			}
		}
	}
	return classes
}
