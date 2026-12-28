package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestDemoClaimReadsBackEverywhere (W01 RC03): after Take ownership is
// published, the external list Home's External systems fold reads names the
// owner the external's page names, never Unclaimed.
func TestDemoClaimReadsBackEverywhere(t *testing.T) {
	f := &claimFlow{t: t, who: "alice@example.com"}
	f.h, _ = claimDemo(t, &f.who, &f.claims)
	p := f.planInferredFrom()
	f.ask(dashboard.DeclareInput{ClaimInput: claimTeam, IntentDigest: p.IntentDigest})
	f.personSignsAndPublishes(p)
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, _, err := buildDemoFleet(bundlesFS(t), partners, f.claims...)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	h := demoHandler(dashboard.Options{Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/fleet/entities?kinds=external&sort=consumers&limit=60", nil))
	var l fleet.EntityList
	if err := json.Unmarshal(rec.Body.Bytes(), &l); err != nil {
		t.Fatal(err, rec.Body)
	}
	for _, e := range l.Entities {
		if e.Key == "stripe" {
			if e.Unclaimed || e.Owner != snap.Externals["stripe"].Claim.Owner || e.Owner == "" {
				t.Fatalf("stripe row %+v, want owner %q", e, snap.Externals["stripe"].Claim.Owner)
			}
			return
		}
	}
	t.Fatal("no stripe row")
}

// TestDemoOfferingReadsBackInTheBlockList (W01 RC03): a starter offering a
// person publishes is listed by the block list the publish reads back from
// and Build's catalog reads, not only by the fleet Offerings reads.
func TestDemoOfferingReadsBackInTheBlockList(t *testing.T) {
	h, _ := reachDemo(t)
	in := dashboard.BlockChangeInput{}
	in.Kind, in.Name, in.Version, in.Owner = "offering", "queue", "1.0.0", "payments"
	in.Start = map[string]any{"catalog": ""}
	var p dashboard.BlockPlan
	post(t, h, "/api/block/plan", in, &p)
	var pub dashboard.BlockPublished
	post(t, h, "/api/block/publish", dashboard.BlockPublishInput{BlockChangeInput: in, IntentDigest: p.IntentDigest}, &pub)
	var l dashboard.BlockList
	getJSON(t, h, "/api/block/list?kind=offering&q=queue&pageSize=50", &l)
	for _, b := range l.Blocks {
		if b.Name == "queue" && "oci://"+b.Ref == pub.Ref {
			return
		}
	}
	t.Fatalf("published %s, block list %+v", pub.Ref, l.Blocks)
}
