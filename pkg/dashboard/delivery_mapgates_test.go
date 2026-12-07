package dashboard

import (
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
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
