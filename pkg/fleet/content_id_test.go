package fleet_test

import (
	"context"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/internal/fleetgen"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// TestContentIDIgnoresClock: two builds of the same sources at different
// clocks share a ContentID while their SnapshotIDs differ, and other content
// gets another ContentID.
func TestContentIDIgnoresClock(t *testing.T) {
	col := fleetgen.Collection(40, 1, scaleNow)
	build := func(at time.Time, c *fleet.Collection) *fleet.Query {
		snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return at }},
			fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, c))
		if err != nil {
			t.Fatal(err)
		}
		return fleet.NewQuery(snap)
	}
	a, b := build(scaleNow, col), build(scaleNow.Add(time.Second), col)
	if a.SnapshotID() == b.SnapshotID() {
		t.Fatal("the fixture must differ in SnapshotID across clocks")
	}
	if a.ContentID() != b.ContentID() {
		t.Errorf("ContentID changed with the clock: %s != %s", a.ContentID(), b.ContentID())
	}
	if other := build(scaleNow, fleetgen.Collection(41, 1, scaleNow)); other.ContentID() == a.ContentID() {
		t.Error("other content must get another ContentID")
	}
}
