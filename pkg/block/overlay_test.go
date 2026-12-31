package block

import (
	"encoding/json"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// withOverlay is pg narrowed by the overlay JSON doc.
func withOverlay(t *testing.T, doc string) Block {
	t.Helper()
	b := pg(t)
	if err := json.Unmarshal([]byte(doc), &b.Overlay); err != nil {
		t.Fatal(err)
	}
	return b
}

// TestCheckOverlayOrder: a value outside the publisher's bound is refused
// with that bound as closest; one inside it but outside the overlay's is
// refused with the overlay's bound; one inside both passes.
func TestCheckOverlayOrder(t *testing.T) {
	b := withOverlay(t, `{"properties":{"storageGi":{"maximum":100}}}`)
	for v, want := range map[int][]got{
		900: {{refusal.ParameterOutOfRange, "values.storageGi", "500"}},
		200: {{refusal.ParameterOutOfRange, "values.storageGi", "100"}},
		50:  nil,
	} {
		if g := run(Input{Block: b, Values: map[string]any{"region": "eu", "storageGi": v}}); !slices.Equal(g, want) {
			t.Errorf("storageGi %d: %+v, want %+v", v, g, want)
		}
	}
}

// TestOverlayTierOnlyToContract: an overlay may make a tunable field
// contract, so a per-environment value is refused, and never a contract
// field tunable, which is refused before any value is checked.
func TestOverlayTierOnlyToContract(t *testing.T) {
	env := map[string]map[string]any{"production": {"storageGi": 30}}
	b := withOverlay(t, `{"properties":{"storageGi":{"x-pacto-tier":"contract"}}}`)
	if g := run(Input{Block: b, Values: map[string]any{"region": "eu"}, Environments: env}); len(g) != 1 || g[0].code != refusal.TierNotTunable {
		t.Fatalf("%+v", g)
	}
	b = withOverlay(t, `{"properties":{"engine":{"x-pacto-tier":"tunable"}}}`)
	g := run(Input{Block: b, Values: map[string]any{"region": "eu", "storageGi": 9000}})
	if !slices.Equal(g, []got{{refusal.OverlayWidens, "overlay.properties.engine.x-pacto-tier", ""}}) {
		t.Fatalf("%+v", g)
	}
}

// TestOverlayDefaultPassesBoth: an overlay default the publisher or the
// overlay itself refuses is a widening overlay.
func TestOverlayDefaultPassesBoth(t *testing.T) {
	for _, doc := range []string{
		`{"properties":{"storageGi":{"maximum":900,"default":800}}}`,
		`{"properties":{"storageGi":{"maximum":100,"default":200}}}`,
	} {
		g := run(Input{Block: withOverlay(t, doc), Values: map[string]any{"region": "eu"}})
		if !slices.Equal(g, []got{{refusal.OverlayWidens, "overlay.properties.storageGi.default", ""}}) {
			t.Errorf("%s: %+v", doc, g)
		}
	}
	if g := run(Input{Block: withOverlay(t, `{"properties":{"storageGi":{"maximum":100,"default":50}}}`), Values: map[string]any{"region": "eu"}}); g != nil {
		t.Fatalf("%+v", g)
	}
}

// TestOverlayTooLarge: an overlay past the size bounds is SchemaTooLarge,
// charged before it is compared with the publisher.
func TestOverlayTooLarge(t *testing.T) {
	deep := strings.Repeat(`{"properties":{"a":`, 33) + `{}` + strings.Repeat(`}}`, 33)
	g := run(Input{Block: withOverlay(t, deep), Values: map[string]any{"region": "eu"}})
	if len(g) != 1 || g[0].code != refusal.SchemaTooLarge || g[0].path != "overlay" {
		t.Fatalf("%+v", g)
	}
}

// TestOverlaidNarrowsEveryPart: required lists join, items are narrowed
// in turn, a keyword the overlay sets replaces the publisher's, and an
// overlay on a node with no properties or items keeps its own.
func TestOverlaidNarrowsEveryPart(t *testing.T) {
	pub := schemax.Doc{"type": "object", "required": []any{"a"}, "properties": map[string]any{
		"a": map[string]any{"type": "string"},
		"l": map[string]any{"type": "array", "items": map[string]any{"type": "integer", "maximum": 9}}}}
	got := schemax.Overlaid(pub, schemax.Doc{"required": []any{"a", "l"}, "properties": map[string]any{
		"l": map[string]any{"items": map[string]any{"maximum": 3}}, "x": map[string]any{}}})
	l := got["properties"].(map[string]any)["l"].(map[string]any)
	if !slices.Equal(got["required"].([]any), []any{"a", "l"}) || l["items"].(map[string]any)["maximum"] != 3 ||
		got["properties"].(map[string]any)["x"] != nil || pub["required"].([]any)[0] != "a" || len(pub["required"].([]any)) != 1 {
		t.Fatalf("%+v", got)
	}
	bare := schemax.Overlaid(nil, schemax.Doc{"properties": map[string]any{}, "items": false, "required": []any{}, "maximum": 1})
	if bare["items"] != false || bare["maximum"] != 1 || bare["required"] != nil {
		t.Fatalf("%+v", bare)
	}
}

// TestOverlayCanOnlyNarrow (Decision 4): over 500 seeded random overlays
// and values, no value the publisher refuses passes with the overlay, and
// an overlay either refuses as widening or checks the values against
// both. Seed: 515, 14.
func TestOverlayCanOnlyNarrow(t *testing.T) {
	r := rand.New(rand.NewPCG(515, 14))
	keys := []string{"class", "storageGi", "engine", "region", "password", "extra"}
	pick := func(vals ...any) any { return vals[r.IntN(len(vals))] }
	for i := range 500 {
		props := map[string]any{}
		for _, k := range keys {
			if r.IntN(3) == 0 {
				props[k] = map[string]any{"maximum": pick(5, 50, 600), "enum": pick([]any{"small"}, []any{"xl"}, []any{"postgres", "mysql"}),
					schemax.TierKeyword: pick(schemax.TierTunable, schemax.TierContract)}
			}
		}
		overlay := schemax.Doc{"properties": props}
		if r.IntN(4) == 0 {
			overlay["additionalProperties"] = pick(true, false)
		}
		values := map[string]any{"region": pick("eu", 7), "storageGi": pick(5, 20, 900), "class": pick("small", "xl"), "engine": pick("postgres", "mysql")}
		b := pg(t)
		publisher := Check(t.Context(), Input{Block: b, Values: values})
		b.Overlay = overlay
		narrowed := Check(t.Context(), Input{Block: b, Values: values})
		if len(publisher) > 0 && len(narrowed) == 0 {
			t.Fatalf("draw %d: the publisher refuses %+v and the overlay %v lets it pass", i, publisher, overlay)
		}
	}
}

// TestKernelPlanOverlay: a block the registry resolves with an overlay is
// checked against both schemas on the plan layer too: a widening overlay
// refuses the plan with OverlayWidens, a narrowing one with the overlay's
// bound.
func TestKernelPlanOverlay(t *testing.T) {
	for overlay, want := range map[string]got{
		`{"properties":{"backups":{"type":"boolean"}}}`: {refusal.OverlayWidens, "overlay.properties.backups", ""},
		`{"properties":{"storageGi":{"maximum":100}}}`:  {refusal.ParameterOutOfRange, "values.storageGi", "100"},
	} {
		b := withOverlay(t, overlay)
		b.Ref = pinned("reg.io/acme/postgresql")
		k := NewKernel(Options{Planners: map[Kind]Planner{KindService: &fakePlanner{}}, Registry: (&fakeRegistry{}).add(b)})
		p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "orders", Edit: &Edit{Block: &b.Ref, Values: map[string]any{"region": "eu", "storageGi": 200}}})
		if err == nil || len(p.Refusals) != 1 || (got{p.Refusals[0].Code, p.Refusals[0].Path, p.Refusals[0].Closest}) != want {
			t.Errorf("%s: %+v %v", overlay, p.Refusals, err)
		}
	}
}

// TestOverlayNotesOnce: a rule both schemas carry notes its field once,
// and a rule only the overlay adds notes its field too.
func TestOverlayNotesOnce(t *testing.T) {
	b := pg(t)
	b.Params["properties"].(map[string]any)["host"] = map[string]any{"type": "string", schemax.AllowedKeyword: schemax.AllowedDomains}
	if err := json.Unmarshal([]byte(`{"properties":{"region":{"x-pacto-allowed":"domains"}}}`), &b.Overlay); err != nil {
		t.Fatal(err)
	}
	out, notes := Checked(t.Context(), Input{Block: b, Values: map[string]any{"region": "eu", "host": "a.example.com"}})
	var paths []string
	for _, n := range notes {
		paths = append(paths, n.Path)
	}
	slices.Sort(paths)
	if out != nil || !slices.Equal(paths, []string{"values.host", "values.region"}) {
		t.Fatalf("%+v %+v", out, notes)
	}
}
