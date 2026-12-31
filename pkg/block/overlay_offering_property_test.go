package block

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// genCore is a closed core of n integer fields f0..fn-1, each tunable
// with a bound [lo, hi] and a default inside it.
func genCore(r *rand.Rand, n int) (schemax.Doc, [][2]int) {
	props := map[string]any{}
	bounds := make([][2]int, n)
	for i := range n {
		lo := r.IntN(10)
		hi := lo + 10 + r.IntN(500)
		bounds[i] = [2]int{lo, hi}
		props[fmt.Sprintf("f%d", i)] = map[string]any{"type": "integer", "minimum": lo, "maximum": hi, "default": lo, schemax.TierKeyword: schemax.TierTunable}
	}
	return schemax.Doc{"type": "object", "additionalProperties": false, "properties": props}, bounds
}

// offeringBlock is the offering FromBundle reads from core and a
// producers file setting overlay once and env overlays per environment.
func offeringBlock(t *testing.T, core schemax.Doc, overlay map[string]any, envs map[string]map[string]any) Block {
	t.Helper()
	files := map[string][]byte{"core.json": mustJSON(t, core)}
	binding := map[string]any{}
	if overlay != nil {
		binding["overlay"] = overlay
	}
	for env, ov := range envs {
		ads, _ := binding["adapters"].(map[string]any)
		if ads == nil {
			ads = map[string]any{}
			binding["adapters"] = ads
		}
		ads[env] = map[string]any{"overlay": ov}
	}
	files[ProducersFile] = mustJSON(t, binding) // JSON is YAML
	c := &contract.Contract{Service: contract.Service{Name: "postgresql", Offering: "postgresql"},
		Configurations: []contract.Configuration{{Name: contract.CoreConfiguration, Schema: "core.json"}}}
	return FromBundle(Ref{}, c, files)
}

// TestOfferingOverlayOnlyNarrows (D2): over generated cores and overlays,
// CheckOfferingOverlays passes each narrowing and refuses each widening
// with OverlayWidens, a claim the overlay accepts the core accepts too,
// and a value past the overlay's bound is refused with that bound as
// closest. Seed: 706, 3.
func TestOfferingOverlayOnlyNarrows(t *testing.T) {
	r := rand.New(rand.NewPCG(706, 3))
	for draw := range 300 {
		core, bounds := genCore(r, 1+r.IntN(4))
		i := r.IntN(len(bounds))
		field := fmt.Sprintf("f%d", i)
		lo, hi := bounds[i][0], bounds[i][1]
		max := lo + 1 + r.IntN(hi-lo)
		widen := r.IntN(3) == 0
		node := map[string]any{"maximum": max, "default": lo}
		if widen {
			node["default"] = hi + 1 + r.IntN(50) // a default the core refuses
		}
		overlay := map[string]any{"properties": map[string]any{field: node}}
		refused := CheckOfferingOverlays(core, overlay, nil)
		if widen != (len(refused) == 1 && refused[0].Code == refusal.OverlayWidens && refused[0].Path == "overlay.properties."+field+".default") {
			t.Fatalf("draw %d: widen=%v, refused %+v", draw, widen, refused)
		}
		if widen {
			continue
		}
		b := offeringBlock(t, core, overlay, nil)
		v := r.IntN(hi + 100)
		withOverlay := Check(t.Context(), Input{Block: b, Values: map[string]any{field: v}})
		coreOnly := Check(t.Context(), Input{Block: Block{Kind: KindOffering, Name: "postgresql", Params: core}, Values: map[string]any{field: v}})
		if len(withOverlay) == 0 && len(coreOnly) > 0 {
			t.Fatalf("draw %d: %s=%d passes the overlay and the core refuses it: %+v", draw, field, v, coreOnly)
		}
		if v > max && v <= hi && (len(withOverlay) != 1 || withOverlay[0].Closest != fmt.Sprint(max)) {
			t.Fatalf("draw %d: %s=%d over the overlay's %d: %+v", draw, field, v, max, withOverlay)
		}
	}
}

// TestOfferingEnvOverlay (D2): an environment's overlay narrows the core
// narrowed by the overlay set once; one that widens it is refused at
// adapters.<env>.overlay; values set once are judged in every
// environment that narrows them.
func TestOfferingEnvOverlay(t *testing.T) {
	r := rand.New(rand.NewPCG(706, 4))
	core, _ := genCore(r, 1)
	core["properties"].(map[string]any)["f0"] = map[string]any{"type": "integer", "minimum": 0, "maximum": 500, "default": 10, schemax.TierKeyword: schemax.TierTunable}
	all := map[string]any{"properties": map[string]any{"f0": map[string]any{"maximum": 100}}}
	prod := map[string]any{"properties": map[string]any{"f0": map[string]any{"maximum": 50}}}
	if n := CheckOfferingOverlays(core, all, map[string]schemax.Doc{"prod": prod}); n != nil {
		t.Fatalf("narrowing: %+v", n)
	}
	wide := map[string]any{"properties": map[string]any{"f0": map[string]any{"default": 200}}}
	w := CheckOfferingOverlays(core, all, map[string]schemax.Doc{"prod": wide})
	if len(w) != 1 || w[0].Code != refusal.OverlayWidens || w[0].Path != "adapters.prod.overlay.properties.f0.default" {
		t.Fatalf("widening: %+v", w)
	}
	b := offeringBlock(t, core, all, map[string]map[string]any{"prod": prod})
	if g := run(Input{Block: b, Values: map[string]any{"f0": 70}}); !slices.Equal(g, []got{{refusal.ParameterOutOfRange, "values.f0", "50"}}) {
		t.Fatalf("values once: %+v", g)
	}
	if g := run(Input{Block: b, Values: map[string]any{"f0": 40}}); g != nil {
		t.Fatalf("inside both: %+v", g)
	}
}

// TestOfferingHiddenTakesItsDefault (D2): a hidden field takes its
// default, so a claim that leaves it out passes, a claim that sets it,
// once or per environment, is refused with ParameterHidden and the
// default as closest, and a hidden field with no default is refused.
func TestOfferingHiddenTakesItsDefault(t *testing.T) {
	core := schemax.Doc{"type": "object", "additionalProperties": false, "required": []any{"backups"}, "properties": map[string]any{
		"backups": map[string]any{"type": "integer", "minimum": 1, "maximum": 30, schemax.TierKeyword: schemax.TierTunable},
		"size":    map[string]any{"type": "integer", "default": 5, schemax.TierKeyword: schemax.TierTunable}}}
	hidden := map[string]any{"properties": map[string]any{"backups": map[string]any{"default": 14, schemax.HiddenKeyword: true}}}
	b := offeringBlock(t, core, hidden, nil)
	if g := run(Input{Block: b, Values: map[string]any{"size": 3}}); g != nil {
		t.Fatalf("left out: %+v", g)
	}
	if g := run(Input{Block: b, Values: map[string]any{"backups": 7}}); !slices.Equal(g, []got{{refusal.ParameterHidden, "values.backups", "14"}}) {
		t.Fatalf("set once: %+v", g)
	}
	envs := map[string]map[string]any{"prod": {"backups": 7}}
	if g := run(Input{Block: b, Values: map[string]any{}, Environments: envs}); !slices.Equal(g, []got{{refusal.ParameterHidden, "environments[prod].values.backups", "14"}}) {
		t.Fatalf("set per environment: %+v", g)
	}
	bare := map[string]any{"properties": map[string]any{"backups": map[string]any{schemax.HiddenKeyword: true}}}
	if g := CheckOfferingOverlays(core, bare, nil); len(g) != 1 || g[0].Code != refusal.ParameterHidden || g[0].Path != "overlay.properties.backups" {
		t.Fatalf("hidden with no default: %+v", g)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
