package dashboard

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// TestMetricFactIsItsDrillsRecords (R6-06, RC13; convergence round 4, item 16): a metric's figure (GET /api/facts
// metric.<m>, the tile) is the total of the run records its drill opens (GET /api/stats/records with the same metric,
// window, service and environment, the records page), for every metric an object shows, every window and every object
// kind, over real run records. Nothing here seeds a number: both answers are the server's.
func TestMetricFactIsItsDrillsRecords(t *testing.T) {
	srv := statsServer(t, Options{Stats: fixedSet(standardSet()), Fleet: fleetOf(statsFleetQuery(t, false))})
	type obj struct{ service, env string }
	objs := []obj{{}, {service: "orders"}, {service: "orders", env: "production"}, {service: "billing", env: "books-env"}, {env: "production"}}
	metrics := []string{"promotions", "leadTime", "changes", "blocked", "changeFailures", "held", "clear", "unverified", "backups"}
	seen := 0
	for _, w := range []string{"7d", "30d", "90d", "month"} {
		for _, o := range objs {
			for _, m := range metrics {
				fq := url.Values{"keys": {"metric." + m}, "window": {w}, "rows": {"-1"}}
				rq := url.Values{"metric": {m}, "window": {w}}
				if o.service != "" {
					fq.Set("service", o.service)
					rq.Set("service", o.service)
				}
				if o.env != "" {
					fq.Set("env", o.env)
					rq.Set("environment", o.env)
				}
				code, raw := fetch(t, srv, "/api/facts?"+fq.Encode())
				if code != http.StatusOK {
					t.Fatalf("facts %s = %d: %s", fq.Encode(), code, raw)
				}
				var a facts.Answer
				if err := json.Unmarshal([]byte(raw), &a); err != nil || len(a.Facts) != 1 {
					t.Fatalf("facts %s: %v %s", fq.Encode(), err, raw)
				}
				recs, _ := getRecords(t, srv, "?"+rq.Encode())
				name := fmt.Sprintf("%s %s/%s over %s", m, o.service, o.env, w)
				if !a.Facts[0].Known {
					t.Errorf("%s: the tile is unknown over records the drill reads", name)
					continue
				}
				if a.Facts[0].Total != recs.Total {
					t.Errorf("%s: tile %d, drill %d", name, a.Facts[0].Total, recs.Total)
				}
				if recs.Total > 0 {
					seen++
				}
			}
		}
	}
	if seen == 0 {
		t.Fatal("no metric held a record: the check compared only zeros")
	}
}

// TestMetricDrillOfADomainOrCluster (RC13): a domain's or a cluster's metric (GET /api/facts with domain or cluster) is
// the total of the records its drill opens (GET /api/stats/records with the same domain or cluster), never the records
// of a page of the domain's services; with no fleet read the scope holds no service.
func TestMetricDrillOfADomainOrCluster(t *testing.T) {
	// orders is of business domain shop, billing of none
	rev := func(name, domain string, d byte) fleet.RawRevision {
		c := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: name, Version: fmt.Sprintf("1.0.%d", d), Owner: contract.Owner{Team: "t"}, Domain: domain}}
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: c, FS: fstest.MapFS{}}, Digest: sha(d)}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return statsNowAt.Add(-time.Hour) }},
		fleet.NewMemorySource("k8s", "kubernetes", &fleet.Collection{Revisions: []fleet.RawRevision{rev("orders", "shop", 'a'), rev("orders", "shop", 'b'), rev("billing", "", 'c')}}))
	if err != nil {
		t.Fatal(err)
	}
	srv := statsServer(t, Options{Stats: fixedSet(standardSet()), Fleet: fleetOf(fleet.NewQuery(snap))})
	seen := 0
	for _, sc := range []url.Values{{"domain": {"shop"}}, {"domain": {"nowhere"}}, {"cluster": {"nowhere"}}} {
		for _, m := range []string{"promotions", "changes", "blocked", "changeFailures"} {
			fq, rq := url.Values{"keys": {"metric." + m}, "window": {"90d"}, "rows": {"-1"}}, url.Values{"metric": {m}, "window": {"90d"}}
			for k, v := range sc {
				fq[k], rq[k] = v, v
			}
			code, raw := fetch(t, srv, "/api/facts?"+fq.Encode())
			var a facts.Answer
			if err := json.Unmarshal([]byte(raw), &a); code != http.StatusOK || err != nil || len(a.Facts) != 1 || !a.Facts[0].Known {
				t.Fatalf("facts %s = %d: %v %s", fq.Encode(), code, err, raw)
			}
			recs, _ := getRecords(t, srv, "?"+rq.Encode())
			if a.Facts[0].Total != recs.Total {
				t.Errorf("%s %v: tile %d, drill %d", m, sc, a.Facts[0].Total, recs.Total)
			}
			seen += recs.Total
		}
	}
	if seen == 0 {
		t.Fatal("no domain held a record: the check compared only zeros")
	}
	none := statsServer(t, Options{Stats: fixedSet(standardSet())})
	if recs, _ := getRecords(t, none, "?metric=changes&window=90d&domain=shop"); recs.Total != 0 {
		t.Errorf("with no fleet a domain holds no service, drill %d", recs.Total)
	}
}
