package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestDemoSubmittedRestoreStaysOnItsDataPage is cold test 7, blocker 1: a
// restore proposed for a person's approval is read back on its data box from
// its operation record.
func TestDemoSubmittedRestoreStaysOnItsDataPage(t *testing.T) {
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
	at := time.Now().Add(-6 * time.Hour).UTC().Format(time.RFC3339)
	p, err := d.Plan(t.Context(), delivery.Request{Namespace: backupsNamespace, Stage: backupsService, Type: delivery.TypeRestore,
		Restore: &delivery.RestoreParams{Configuration: "database", PointInTime: at}})
	if err != nil {
		t.Fatal(err)
	}
	o, _, err := d.Propose(t.Context(), delivery.Request{Namespace: backupsNamespace, Stage: backupsService, Type: delivery.TypeRestore,
		Restore: &delivery.RestoreParams{Configuration: "database", PointInTime: at}, IntentDigest: p.IntentDigest})
	if err != nil || o.Status.Phase != delivery.PhaseHeld {
		t.Fatalf("propose %+v %v", o, err)
	}
	var v fleet.BackupsView
	if code := call(t, h, "GET", "/api/fleet/backups?service="+backupsService+"&configuration=database", "", &v); code != 200 {
		t.Fatalf("backups %d", code)
	}
	if len(v.Pending) != 1 || v.Pending[0].Name != o.Metadata.Name || !strings.Contains(v.Pending[0].Question, "Asked of") {
		t.Fatalf("pending %+v (namespace %q, unread %q)", v.Pending, v.Namespace, v.Unread)
	}
}
