package dashboard

import (
	"context"
	"errors"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestWithMapGates: a gate the Stages run takes the name of the gate block
// the platform map lists for it, a progressive block no Stage runs is added
// as a waves gate in words, and a ladder of another path is left alone.
func TestWithMapGates(t *testing.T) {
	ladders := []DeliveryLadder{
		{Stations: []string{"test", "prod"}, Segments: []LadderSegment{{From: "test", To: "prod", Gates: []SegmentGate{{Type: GateTypeCheck}, {Type: GateTypeImpact}, {Type: GateTypePerson}}}}},
		{Stations: []string{"test", "prod-eu"}, Segments: []LadderSegment{{From: "test", To: "prod-eu", Gates: []SegmentGate{{Type: GateTypeImpact}}}}},
	}
	m := &block.PlatformMap{Ladders: []block.MapLadder{{Name: "test-prod", Path: []string{"test", "prod"}, Gates: map[string][]string{"test>prod": {"no-breaks", "rollout", "two-approvers", "nothing"}}}}}
	gates := map[string]map[string]any{
		"no-breaks":     {"type": "impact"},
		"rollout":       {"type": "progressive", "waves": 3, "sizes": []any{"10%", "50%"}, "wait": "10m", "budget": 20},
		"two-approvers": {"type": "approval"},
		"nothing":       {"type": "nonsense"},
	}
	withMapGates(ladders, m, gates)
	got := ladders[0].Segments[0].Gates
	if len(got) != 4 || got[1].Block != "no-breaks" || got[2].Type != GateTypeWaves || got[3].Block != "two-approvers" || got[0].Block != "" {
		t.Fatalf("gates = %+v", got)
	}
	if want := "Moves in 3 waves of 10%, 50%, 100%, waiting 10m between waves, holding while less than 20% of the error budget remains (the platform map's; no Stage runs it yet)"; got[2].Rule != want || got[2].Block != "rollout" {
		t.Fatalf("waves = %+v", got[2])
	}
	if g := ladders[1].Segments[0].Gates[0]; g.Block != "" {
		t.Fatalf("another path names no block: %+v", g)
	}
	withMapGates(ladders, nil, nil) // no map read: nothing changes
}

// kindBlocks is testBlocks whose List of kind fails with err.
type kindBlocks struct {
	testBlocks
	kind block.Kind
}

func (f *kindBlocks) List(ctx context.Context, q block.ListQuery) (block.ListPage, error) {
	if q.Kind == f.kind {
		return block.ListPage{}, errors.New("down")
	}
	return f.testBlocks.List(ctx, q)
}

// TestMapGatesReadsThePublishedMap: the platform map and its gate blocks
// are read as the viewer may see them; with no kernel, a view that cannot
// be opened, a list that fails or a map that does not parse no step names
// a gate block, and with no map published the gate blocks are still read.
func TestMapGatesReadsThePublishedMap(t *testing.T) {
	doc := func(kind block.Kind, name, yaml string) block.Block {
		return block.Block{Kind: kind, Name: name, Ref: block.Ref{Repo: "reg.io/acme/" + name, Digest: "sha256:" + name},
			Files: map[string][]byte{string(kind) + ".yaml": []byte(yaml)}}
	}
	policy := doc(block.KindPolicy, "no-breaks", "type: impact\n")
	pm := doc(block.KindLadder, "platform-map", "ladders:\n  - name: default\n    path: [test, prod]\n    gates:\n      test>prod: [no-breaks]\n")
	gatesOf := func(o Options) (*block.PlatformMap, map[string]map[string]any, bool) {
		return NewServer(o).mapGates(t.Context())
	}
	reg := func(r block.Resolver) *block.Kernel { return block.NewKernel(block.Options{Registry: r}) }
	m, gates, ok := gatesOf(Options{Blocks: reg(&testBlocks{blocks: []block.Block{policy, policy, pm}})})
	if !ok || m == nil || len(m.Ladders) != 1 || gates["no-breaks"]["type"] != "impact" {
		t.Fatalf("published: %+v %v %v", m, gates, ok)
	}
	if m, gates, ok := gatesOf(Options{Blocks: reg(&testBlocks{blocks: []block.Block{policy}})}); !ok || m != nil || len(gates) != 1 {
		t.Fatalf("no map: %+v %v %v", m, gates, ok)
	}
	broken := doc(block.KindLadder, "platform-map", "ladders: nope\n")
	for name, o := range map[string]Options{
		"no kernel":     {},
		"no view":       {Blocks: reg(&testBlocks{}), Fleet: fleetOf(fleet.NewQuery(&fleet.FleetSnapshot{})), View: func(context.Context, *fleet.Query) (*fleet.Query, error) { return nil, errors.New("denied") }},
		"ladders down":  {Blocks: reg(&kindBlocks{kind: block.KindLadder})},
		"policies down": {Blocks: reg(&kindBlocks{kind: block.KindPolicy})},
		"broken map":    {Blocks: reg(&testBlocks{blocks: []block.Block{broken}})},
	} {
		if _, _, ok := gatesOf(o); ok {
			t.Errorf("%s: read", name)
		}
	}
	ladders := []DeliveryLadder{{Stations: []string{"test", "prod"}, Segments: []LadderSegment{{From: "test", To: "prod", Gates: []SegmentGate{{Type: GateTypeImpact}}}}}}
	if !NewServer(Options{Blocks: reg(&testBlocks{blocks: []block.Block{policy, pm}})}).namedGates(t.Context(), ladders) || ladders[0].Segments[0].Gates[0].Block != "no-breaks" {
		t.Fatalf("named: %+v", ladders)
	}
}

// TestWithMapGatesNamesARunningWavesGate: a waves gate a Stage runs takes
// the progressive block's name and its rule in words before its own.
func TestWithMapGatesNamesARunningWavesGate(t *testing.T) {
	seg := LadderSegment{Gates: []SegmentGate{{Type: GateTypeWaves, Rule: "the Stage's"}}}
	nameGate(&seg, "rollout", map[string]any{"type": "progressive", "waves": 2})
	if g := seg.Gates[0]; g.Block != "rollout" || g.Rule != "Moves in 2 waves; the Stage's" {
		t.Fatalf("%+v", g)
	}
}
