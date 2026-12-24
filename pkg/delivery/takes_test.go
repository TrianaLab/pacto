package delivery

import "testing"

// TestTakes: one answer per level, with spec.approval.always handing every
// automatic level to a person, as the promoter's plan does.
func TestTakes(t *testing.T) {
	for _, c := range []struct {
		level  Level
		always bool
		want   string
	}{
		{LevelObserve, false, "gitops"}, {LevelAdvise, false, "person"}, {LevelAutoNonBreaking, false, "nonbreaking"},
		{LevelAutonomous, false, "own"}, {LevelAutonomous, true, "person"}, {LevelAutoNonBreaking, true, "person"},
	} {
		var spec StageSpec
		spec.Approval.Always = c.always
		if got := Takes(spec, StageStatus{Level: c.level}); got != c.want {
			t.Errorf("%s always=%v: %s, want %s", c.level, c.always, got, c.want)
		}
		row := RowOf(StageObject{Spec: spec, Status: StageStatus{Level: c.level}}, RowInput{})
		if row.Takes != c.want {
			t.Errorf("the row of %s always=%v takes %s, want %s", c.level, c.always, row.Takes, c.want)
		}
	}
}
