package block

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// OfferingOverlays are the overlays an offering's producers file sets
// (D2): once (overlay) and per environment (adapters.<env>.overlay).
func OfferingOverlays(b producer.Binding) (schemax.Doc, map[string]schemax.Doc) {
	var envs map[string]schemax.Doc
	for env, a := range b.Adapters {
		if a.Overlay != nil {
			if envs == nil {
				envs = map[string]schemax.Doc{}
			}
			envs[env] = a.Overlay
		}
	}
	return b.Overlay, envs
}

// CheckOfferingOverlays refuses an offering's overlays (D2) that do more
// than narrow its interface's core: the overlay set once against the core,
// each environment's against the core that overlay narrows, both with the
// rule imports use (CheckOverlay, OverlayWidens), and a field hidden with
// no default to take (ParameterHidden). nil when every one only narrows.
func CheckOfferingOverlays(core, all schemax.Doc, envs map[string]schemax.Doc) []refusal.Refusal {
	var out []refusal.Refusal
	base := core
	if all != nil {
		out = append(out, CheckOverlay(Block{Name: "the interface", Params: core, Overlay: all})...)
		out = append(out, hiddenWithoutDefault(core, all, "overlay")...)
		base = schemax.Overlaid(core, all)
	}
	for _, env := range slices.Sorted(maps.Keys(envs)) {
		at := "adapters." + env + ".overlay"
		for _, r := range CheckOverlay(Block{Name: "the interface in " + env, Params: base, Overlay: envs[env]}) {
			r.Path = at + r.Path[len("overlay"):]
			out = append(out, r)
		}
		out = append(out, hiddenWithoutDefault(base, envs[env], at)...)
	}
	return out
}

// hiddenWithoutDefault refuses each field ov hides that neither ov nor
// pub gives a default: it would take nothing.
func hiddenWithoutDefault(pub, ov map[string]any, at string) []refusal.Refusal {
	var out []refusal.Refusal
	pubProps, _ := pub["properties"].(map[string]any)
	ovProps, _ := ov["properties"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(ovProps)) {
		node, _ := ovProps[name].(map[string]any)
		pubNode, _ := pubProps[name].(map[string]any)
		path := at + ".properties." + name
		_, own := node["default"]
		_, inherited := pubNode["default"]
		if node[schemax.HiddenKeyword] == true && !own && !inherited {
			out = append(out, *refusal.New(refusal.ParameterHidden, path, "The overlay hides "+name+" and gives it no default, so it would take nothing: give it a default or show it"))
		}
		out = append(out, hiddenWithoutDefault(pubNode, node, path)...)
	}
	return out
}

// DraftOverlayRefusals is the one overlay check (D2) every offering binding
// planner runs on the bundle it drafted (files, its contract at
// contractPath): its producers file's overlays judged against the
// interface core the draft copied (CheckOfferingOverlays). nil when it sets
// none, each narrows, or the files do not read (the planner refuses that).
// Planners run it before anything else of the binding, so what teams fill
// is refused where it is set, whatever the binding still lacks.
func DraftOverlayRefusals(files map[string][]byte, contractPath string) []refusal.Refusal {
	b, err := producer.ParseBinding(files[producer.OfferingFile])
	c, cerr := contract.Parse(bytes.NewReader(files[contractPath]))
	if err != nil || cerr != nil {
		return nil
	}
	all, envs := OfferingOverlays(b)
	if all == nil && len(envs) == 0 {
		return nil
	}
	var core schemax.Doc
	_ = json.Unmarshal(files[c.SchemaOf(contract.CoreConfiguration)], &core) // the copy implement wrote
	return CheckOfferingOverlays(core, all, envs)
}
