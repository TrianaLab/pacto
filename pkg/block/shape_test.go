package block

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestChangeShape: a ladder change sets the platform map's paths (DM-28)
// and any other path is refused at it naming the paths; adopt_live and
// reset go only with a kind that reads what runs (A36).
func TestChangeShape(t *testing.T) {
	ladder := KindSpec{Kind: KindLadder, EditPaths: LadderEditPaths}
	for _, key := range []string{"environments.dev.offerings", "ladders.default.gates.dev>production", "assignments"} {
		if r := shapeOf(ladder, Change{Edit: &Edit{Set: map[string]any{key: true}}}); r != nil {
			t.Errorf("%s: %v", key, r)
		}
	}
	live := KindSpec{Kind: KindSettings, Live: true}
	for _, c := range []struct {
		spec KindSpec
		c    Change
		path string
	}{
		{ladder, Change{Edit: &Edit{Set: map[string]any{"environments.dev.offerings.extra": 1}}}, "edit.environments.dev.offerings.extra"},
		{ladder, Change{Edit: &Edit{Set: map[string]any{"environments..offerings": 1}}}, "edit.environments..offerings"},
		{ladder, Change{Edit: &Edit{Set: map[string]any{"ladders.web.gates.production": 1}}}, "edit.ladders.web.gates.production"},
		{ladder, Change{Edit: &Edit{Set: map[string]any{"ladders.web.gates.staging/production": 1}}}, "edit.ladders.web.gates.staging/production"},
		{KindSpec{Kind: KindService}, Change{Edit: &Edit{Set: map[string]any{"a": 1}}}, "edit.a"},
		{KindSpec{Kind: KindService}, Change{Start: &Start{AdoptLive: true}}, "start.adopt_live"},
		{KindSpec{Kind: KindService}, Change{Edit: &Edit{Reset: []string{"replicas"}}}, "edit.reset"},
		{live, Change{Start: &Start{AdoptLive: true}, Edit: &Edit{Reset: []string{"replicas"}}}, ""},
	} {
		r := shapeOf(c.spec, c.c)
		if c.path == "" && r != nil || c.path != "" && (r == nil || r.Code != refusal.ArgumentInvalid || r.Path != c.path) {
			t.Errorf("%s %+v: %v", c.spec.Kind, c.c, r)
		}
	}
	if why := editPathsWhy(ladder); why != "a ladder change sets only environments.<env>.offerings, environments.<env>.upstreams, ladders.<ladder>.path, ladders.<ladder>.gates.<from>><to>, assignments; "+
		"a gates key is the segment from one environment of the ladder's path to the next, such as ladders.web.gates.staging>production" {
		t.Error(why)
	}
}

// TestKernelRefusesShapeBeforePlanning: a change of a kind that takes no
// edit paths is refused at the path before its planner runs.
func TestKernelRefusesShapeBeforePlanning(t *testing.T) {
	pl := &recordingPlanner{}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindService: pl}})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindService, Name: "orders", Edit: &Edit{Set: map[string]any{"environments.dev.offerings": []any{"pg"}}}})
	if r, ok := refusal.As(err); !ok || r.Path != "edit.environments.dev.offerings" || pl.planned {
		t.Fatalf("%v %+v", err, p)
	}
}

// recordingPlanner records whether it planned.
type recordingPlanner struct{ planned bool }

func (r *recordingPlanner) Plan(_ context.Context, _ Change) (Plan, error) {
	r.planned = true
	return Plan{}, nil
}

func (r *recordingPlanner) Publish(context.Context, Plan, Approval) (Ref, error) { return Ref{}, nil }

// TestChangeArgsEdit: edit reaches the kernel as paths set and keys
// reset, adopt_live as the live start; a reset that lists no strings is
// refused at edit.reset.
func TestChangeArgsEdit(t *testing.T) {
	c, err := ChangeArgs{Kind: "ladder", Edit: map[string]any{"environments.dev.offerings": []any{"pg"}, "reset": []any{"replicas"}},
		Start: json.RawMessage(`{"adopt_live":true}`)}.Change()
	if err != nil || c.Edit.Set["environments.dev.offerings"] == nil || len(c.Edit.Reset) != 1 || !c.Start.AdoptLive || c.Start.Name() != "adopt-live" {
		t.Fatalf("%v %+v %+v", err, c.Edit, c.Start)
	}
	for _, reset := range []any{"replicas", []any{1}, nil} {
		if _, err := (ChangeArgs{Kind: "settings", Edit: map[string]any{"reset": reset}}).Change(); err == nil {
			t.Errorf("reset %v accepted", reset)
		}
	}
}
