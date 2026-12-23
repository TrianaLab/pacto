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
