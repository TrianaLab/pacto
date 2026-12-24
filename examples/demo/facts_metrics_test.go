package main

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestFactBackupsMetricCountsTheBoxRuns is R9-02 (RC13, fact metric.backups):
// the Metrics figure of a data box (its service's backups, the drill kit/
// Metrics opens) counts the backup runs its Backups section lists, never 0
// beside 3 runs: the run records join the runs the cluster keeps.
func TestFactBackupsMetricCountsTheBoxRuns(t *testing.T) {
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	src := bundlesFS(t)
	snap, byRef, err := buildDemoFleet(src, partners)
	if err != nil {
		t.Fatal(err)
	}
	stats, err := demoStats(time.Now(), nil)
	if err != nil {
		t.Fatal(err)
	}
	d, h := demoServerWith(t, func(o *dashboard.Options) {
		q := fleet.NewQuery(snap)
		o.Fleet = func(context.Context) (*fleet.Query, error) { return q, nil }
		o.Stats = stats
	})
	d.dataStages(src, byRef)
	d.persona = story.Alice.Name
	var box fleet.BackupsView
	if code := call(t, h, "GET", "/api/fleet/backups?service="+backupsService+"&configuration=database", "", &box); code != 200 || len(box.Runs) == 0 {
		t.Fatalf("the data box lists no runs: %d %+v", code, box)
	}
	var recs struct{ Total int }
	if code := call(t, h, "GET", "/api/stats/records?metric=backups&window=90d&service="+backupsService, "", &recs); code != 200 {
		t.Fatalf("records: %d", code)
	}
	if recs.Total != len(box.Runs) {
		t.Errorf("the data box lists %d backup runs, its Metrics figure counts %d", len(box.Runs), recs.Total)
	}
}
