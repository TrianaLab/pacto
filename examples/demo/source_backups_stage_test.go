package main

import (
	"context"
	"os"
	"testing"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestDemoBackUpNowOnAStageOnlyBoxReadsBack is R5-17 (RC51): bookings-api's
// database in dev is delivered by its Stage, and no snapshot observed a
// target there yet. Its Backups read the runs in the Stage's namespace, so
// the page never says "no backup" over a read it could not make, and a Back
// up now concludes into a run the page lists.
func TestDemoBackUpNowOnAStageOnlyBoxReadsBack(t *testing.T) {
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	src := bundlesFS(t)
	snap, byRef, err := buildDemoFleet(src, partners)
	if err != nil {
		t.Fatal(err)
	}
	d, h := demoServerWith(t, func(o *dashboard.Options) {
		q := fleet.NewQuery(snap)
		o.Fleet = func(context.Context) (*fleet.Query, error) { return q, nil }
	})
	d.dataStages(src, byRef)
	d.persona = story.Alice.Name
	const path = "/api/fleet/backups?service=bookings-api&configuration=database&environment=dev"
	var v fleet.BackupsView
	if code := call(t, h, "GET", path, "", &v); code != 200 || v.Unread != "" || v.Namespace != "dev" {
		t.Fatalf("before: %d namespace %q unread %q", code, v.Namespace, v.Unread)
	}
	req := delivery.Request{Namespace: "dev", Stage: "bookings-api", Type: delivery.TypeBackup, Restore: &delivery.RestoreParams{Configuration: "database-backup"}}
	p, err := d.Plan(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	req.IntentDigest = p.IntentDigest
	if o, _, err := d.Propose(t.Context(), req); err != nil || o.Status.Outcome != delivery.Succeeded {
		t.Fatalf("back up now: %+v %v", o, err)
	}
	call(t, h, "GET", path, "", &v)
	if len(v.Runs) != 1 || v.Runs[0].Status != fleet.BackupSucceeded {
		t.Fatalf("the backup Back up now took is not a run of the box: %+v (unread %q)", v.Runs, v.Unread)
	}
}
