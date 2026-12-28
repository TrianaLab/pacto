package dashboard

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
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
	if want := "Moves in 3 waves of 10%, 50%, 100%, waiting 10m between waves, waiting while less than 20% of the error budget remains (the platform map's; no Stage runs it yet)"; got[2].Rule != want || got[2].Block != "rollout" {
		t.Fatalf("waves = %+v", got[2])
	}
	if g := ladders[1].Segments[0].Gates[0]; g.Block != "" {
		t.Fatalf("another path names no block: %+v", g)
	}
	if ladders[0].Name != "test-prod" || ladders[1].Name != "" {
		t.Fatalf("the map names its ladder, never another: %q %q", ladders[0].Name, ladders[1].Name)
	}
	withMapGates(ladders, nil, nil) // no map read: nothing changes
}

// An approval gate block says who approves, in words.
func TestWithMapGatesSaysWhoApproves(t *testing.T) {
	seg := LadderSegment{}
	nameGate(&seg, "person", map[string]any{"type": "approval", "approvers": []any{"team:payments-leads"}})
	if g := seg.Gates[0]; g.Type != GateTypePerson || !strings.HasPrefix(g.Rule, "A person of team payments-leads approves") {
		t.Fatalf("%+v", g)
	}
}

// A read narrowed to one service lists each step over every Stage, and a
// check is the platform's only when the platform map names its gate block:
// one every Stage runs is still added by the services (U11), and a check only
// Stages the read left out run is listed with no Stage.
func TestMarkPlatformCountsTheWholeStep(t *testing.T) {
	step := func(stages int, gs ...SegmentGate) []DeliveryLadder {
		return []DeliveryLadder{{ID: "test>prod", Segments: []LadderSegment{{From: "test", To: "prod", Stages: stages, Gates: gs}}}}
	}
	wide := step(3, SegmentGate{Type: GateTypeCheck, Stages: 3}, SegmentGate{Type: GateTypeBudget, Stages: 1}, SegmentGate{Type: GateTypeSoak, Stages: 3})
	one := step(1, SegmentGate{Type: GateTypeCheck, Stages: 1}, SegmentGate{Type: GateTypeSoak, Stages: 1}, SegmentGate{Type: GateTypePerson, Block: "person"})
	markPlatform(one, wide)
	got := map[string]SegmentGate{}
	for _, g := range one[0].Segments[0].Gates {
		got[g.Type] = g
	}
	if got[GateTypeCheck].Platform || got[GateTypeSoak].Platform || !got[GateTypePerson].Platform {
		t.Errorf("platform checks: %+v", got)
	}
	if b, ok := got[GateTypeBudget]; !ok || b.Platform || b.Stages != 0 || b.State != GateClear {
		t.Errorf("the budget only another Stage runs: %+v", b)
	}
	markPlatform(wide, wide)
	if g := wide[0].Segments[0].Gates; len(g) != 3 || g[0].Platform || g[1].Platform {
		t.Errorf("unnarrowed: %+v", g)
	}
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

// TestWideSegmentAndBlockRuleEdges: a step is the named ladder's, else the
// first ladder's that takes it, else none; a gate block with no values says no
// rule.
func TestWideSegmentAndBlockRuleEdges(t *testing.T) {
	wide := []DeliveryLadder{{ID: "a", Segments: []LadderSegment{{From: "test", To: "prod", Stages: 1}}}, {ID: "b", Segments: []LadderSegment{{From: "test", To: "prod", Stages: 2}}}}
	if s := wideSegment(wide, "b", "test", "prod"); s == nil || s.Stages != 2 {
		t.Fatalf("the named ladder's step: %+v", s)
	}
	if s := wideSegment(wide, "z", "test", "prod"); s == nil || s.Stages != 1 {
		t.Fatalf("the first ladder's step: %+v", s)
	}
	if s := wideSegment(wide, "a", "dev", "test"); s != nil {
		t.Fatalf("no ladder takes dev to test: %+v", s)
	}
	if r := blockRule(GateTypeWaves, nil); r != "" {
		t.Fatalf("no values, no rule: %q", r)
	}
}

// assertWavesBlockThreshold: a waves block's waves, sizes, wait and budget,
// decoded as mixed number types, are its threshold fields.
func assertWavesBlockThreshold(t *testing.T) {
	t.Helper()
	th := blockThreshold(GateTypeWaves, map[string]any{"waves": float64(3), "sizes": []any{"10%", "50%"}, "wait": "10m", "budget": 20})
	if th == nil || *th.Waves != 3 || *th.BudgetMin != 20 || th.Wait != "10m" || len(th.Sizes) != 2 || th.Sizes[1] != "50%" {
		t.Fatalf("waves threshold = %+v", th)
	}
}

// TestBlockThresholdIsTheBlocksFields (RC10): a progressive gate block's waves, sizes, wait and error budget are served as
// the gate's threshold fields, whatever number type the values decode to; any other block, or one not read, sets none.
func TestBlockThresholdIsTheBlocksFields(t *testing.T) {
	assertWavesBlockThreshold(t)
	if th := blockThreshold(GateTypeWaves, map[string]any{"budget": "x"}); th.Waves != nil || th.BudgetMin != nil {
		t.Errorf("a value that is no number is absent: %+v", th)
	}
	if th := blockThreshold(GateTypePerson, map[string]any{"approvers": []any{"team:a"}}); th == nil || len(th.Approvers) != 1 || th.Approvers[0] != "team:a" {
		t.Errorf("an approval block's approvers = %+v", th)
	}
	// a vulnerability block's tuning is the one its promote judges by (delivery.VulnerabilityGateOf)
	if th := blockThreshold(GateTypeVuln, map[string]any{"type": "vulnerability", "minSeverity": "high", "maxScanAge": "24h"}); th == nil || th.Severity != "high" || th.MaxScanAge != "24h" {
		t.Errorf("a vulnerability block's tuning = %+v", th)
	}
	if blockThreshold(GateTypePerson, map[string]any{}) != nil || blockThreshold(GateTypeImpact, map[string]any{"x": 1}) != nil || blockThreshold(GateTypeWaves, nil) != nil {
		t.Error("a block that sets nothing, of another type, or not read, sets no threshold")
	}
}
