package main

import (
	"context"
	"os"
	"slices"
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

// TestDemoReplayedRestoreKeepsItsName is cold test 7, blocker 1, after a
// reload: the restore boot.js replays into a new engine keeps the name it got
// first (x-pacto-name), so its record link, its decision and the address a
// person reloads still find it; a name already taken falls back to the counter.
func TestDemoReplayedRestoreKeepsItsName(t *testing.T) {
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	src := bundlesFS(t)
	_, byRef, err := buildDemoFleet(src, partners)
	if err != nil {
		t.Fatal(err)
	}
	d, _ := demoServerWith(t, nil)
	d.dataStages(src, byRef)
	d.persona = story.Alice.Name
	at := time.Now().Add(-6 * time.Hour).UTC().Format(time.RFC3339)
	req := delivery.Request{Namespace: backupsNamespace, Stage: backupsService, Type: delivery.TypeRestore,
		Restore: &delivery.RestoreParams{Configuration: "database", PointInTime: at}}
	propose := func() string {
		p, err := d.Plan(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		r := req
		r.IntentDigest = p.IntentDigest
		o, _, err := d.Propose(t.Context(), r)
		if err != nil {
			t.Fatal(err)
		}
		return o.Metadata.Name
	}
	writeName = "subscriptions-restore-41"
	defer func() { writeName = "" }()
	if n := propose(); n != "subscriptions-restore-41" {
		t.Fatalf("replayed name %q", n)
	}
	if n := propose(); n == "subscriptions-restore-41" || !strings.HasPrefix(n, "subscriptions-restore-") {
		t.Fatalf("a taken name is never reused: %q", n)
	}
	writeName = ""
	if n := propose(); !strings.HasPrefix(n, "subscriptions-restore-") {
		t.Fatalf("a live write takes the counter: %q", n)
	}
}

// TestDemoPeopleDecideWhatSomeoneElseAsked: the demo has a second person on
// team payments (sam) and one on team billing (lena), who may update the
// workloads of their team's Stages, so a destructive operation alice asked for
// can be decided by somebody else.
func TestDemoPeopleDecideWhatSomeoneElseAsked(t *testing.T) {
	d, _ := demoServerWith(t, nil)
	for _, c := range []struct {
		p  story.Persona
		ns string
		gr string
	}{{story.Sam, story.Prod, "team-payments"}, {story.Lena, backupsNamespace, "team-billing"}} {
		if err := d.SetPersona(c.p.Name, false); err != nil {
			t.Fatal(err)
		}
		if a := d.accessOf(c.p, c.ns, delivery.WorkloadRef{Kind: "Deployment", Name: backupsService}); !a.Allowed {
			t.Fatalf("%s may not update in %s: %+v", c.p.Name, c.ns, a)
		}
		if !slices.Contains(c.p.Groups, c.gr) || displayNames[c.p.Name] == "" || personaOf(c.p.User).Name != c.p.Name {
			t.Fatalf("%s is not a demo person of %s", c.p.Name, c.gr)
		}
	}
}
