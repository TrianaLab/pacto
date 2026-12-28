package dashboard

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
)

// TestFactPortability: impact.rebinds and impact.portLines are the portability section of the very impact answer the
// changes page reads (POST /api/fleet/impact), one row per rebind and per consumer line; an object that names no change
// is refused, never counted.
func TestFactPortability(t *testing.T) {
	q := twoDomainDashboardQuery(t)
	from := revKeyForDomain(t, q, "domain-a")
	res := &impact.Result{SnapshotID: q.SnapshotID(), Service: "a", NewVersion: "2.0.0", Portability: &impact.PortabilityImpact{Offering: "pg",
		Rebinds: []impact.Rebind{{At: "spec.adapters.default", From: "cnpg", To: "rds"}},
		Lines:   []impact.PortabilityLine{{Code: "EXTENSION_NOT_APPLIED", Consumer: "orders", Configuration: "db"}, {Code: "OFFERING_NOT_PORTABLE", Consumer: "billing", Configuration: "db", Breaking: true}}}}
	base, cancel := startFleetTestServer(t, func(context.Context) (*fleet.Query, error) { return q, nil }, staticImpact(res))
	defer cancel()
	var a struct {
		Facts []struct {
			Key   string
			Total int
			Known bool
			Rows  []string
		}
	}
	getJSON(t, base+"/api/facts?rows=-1&keys=impact.rebinds,impact.portLines&object="+url.QueryEscape("|"+from+"|"+from), http.StatusOK, &a)
	got := map[string]int{}
	for _, f := range a.Facts {
		if f.Known {
			got[f.Key] = f.Total
		}
	}
	if got["impact.rebinds"] != 1 || got["impact.portLines"] != 2 {
		t.Fatalf("portability facts = %+v", a.Facts)
	}
	if _, _, err := (&Server{}).factPortability(t.Context(), q)("no change"); err == nil {
		t.Fatal("an object that names no change is counted")
	}
	if _, _, err := (&Server{}).factPortability(t.Context(), q)("no-such-service|no-such-from|no-such-to"); err == nil {
		t.Fatal("a change the impact answer refuses is counted")
	}
}
