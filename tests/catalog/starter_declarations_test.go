package catalog

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// builtInGates are the gate types an installation judges with no provider
// or bundle of its own: the starter catalog ships one gate of each.
var builtInGates = []string{"approval", "impact", "readiness", "vulnerability"}

// TestStarterGatesAreTheBuiltInTypes: the gate entries cover exactly the
// built-in gate types, one gate each, named after its type, and each one
// is a valid policy block.
func TestStarterGatesAreTheBuiltInTypes(t *testing.T) {
	s := source(t)
	var types []string
	for _, e := range entries(s, catalogpack.KindGate) {
		raw, err := s.Declaration(t.Context(), e)
		if err != nil {
			t.Errorf("%s: %v", e.Name, err)
			continue
		}
		var values map[string]any
		_ = yaml.Unmarshal(raw, &values) // Declaration decoded it
		typ, _ := values["type"].(string)
		if typ != e.Name {
			t.Errorf("gate %s is of type %q: a starter gate is named after its type", e.Name, typ)
		}
		types = append(types, typ)
	}
	slices.Sort(types)
	if !slices.Equal(types, builtInGates) {
		t.Errorf("the starter gates are of types %v, want %v", types, builtInGates)
	}
}

// TestStarterLadderOffersWhatGoldenPathsUse: every interface a starter
// golden path's configurations reference resolves, in every environment
// of each starter ladder, to an offering the catalog ships that binds an
// adapter there for the class the configuration chooses; the ladder a golden path names is one the map holds; and
// every gate a step names is a gate entry the catalog ships.
// A golden path or an interface added later is covered with no edit.
func TestStarterLadderOffersWhatGoldenPathsUse(t *testing.T) {
	s := source(t)
	offerings := map[string]bool{}
	for _, e := range entries(s, catalogpack.KindOffering) {
		offerings[e.Name] = true
	}
	binding := func(offering string) (producer.Binding, error) {
		raw, err := os.ReadFile(filepath.Join(tree, "offerings", offering, producer.OfferingFile))
		if err != nil {
			return producer.Binding{}, err
		}
		return producer.ParseBinding(raw)
	}
	ladders := entries(s, catalogpack.KindLadder)
	if len(ladders) == 0 {
		t.Fatal("the starter catalog ships no ladder")
	}
	for _, l := range ladders {
		raw, err := s.Declaration(t.Context(), l)
		if err != nil {
			t.Fatal(err)
		}
		var values map[string]any
		_ = yaml.Unmarshal(raw, &values)
		m, err := block.ParsePlatformMap(values)
		if err != nil {
			t.Fatalf("ladder %s: %v", l.Name, err)
		}
		gates := map[string]bool{}
		for _, g := range entries(s, catalogpack.KindGate) {
			gates[g.Name] = true
		}
		for _, ld := range m.Ladders {
			for step, names := range ld.Gates {
				for _, g := range names {
					if !gates[g] {
						t.Errorf("ladder %s: the step %s of %s names the gate %s, which the catalog does not ship", l.Name, step, ld.Name, g)
					}
				}
			}
		}
		for _, gp := range entries(s, catalogpack.KindGoldenPath) {
			b, err := s.Bundle(t.Context(), gp)
			if err != nil {
				t.Fatal(err)
			}
			if tpl := b.Contract.Service.Template; tpl != nil && tpl.Ladder != "" && !slices.ContainsFunc(m.Ladders, func(x block.MapLadder) bool { return x.Name == tpl.Ladder }) {
				t.Errorf("%s follows ladder %s, which ladder %s does not hold", gp.Name, tpl.Ladder, l.Name)
			}
			for _, c := range b.Contract.Configurations {
				iface, ok := block.InterfaceOf(c.Ref)
				if !ok {
					continue
				}
				class, _ := c.Values[schemax.ClassProperty].(string) // the class a configuration chooses picks its adapter
				for _, env := range m.Environments {
					res, r := block.ResolveInterface(m, env.Name, iface, class, binding)
					switch {
					case r != nil:
						t.Errorf("%s %s: %s in %s: %s", gp.Name, c.Name, iface, env.Name, r.Message)
					case !offerings[res.Offering]:
						t.Errorf("%s %s: %s in %s resolves to %s, which the catalog does not ship", gp.Name, c.Name, iface, env.Name, res.Offering)
					}
				}
			}
		}
	}
}
