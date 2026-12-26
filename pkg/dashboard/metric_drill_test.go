package dashboard

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/facts"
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
