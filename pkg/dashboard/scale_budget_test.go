//go:build !race

package dashboard

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

// scaleKeysOf picks the entities the page reads name from a generated fleet and
// the delivery fake.
func scaleKeysOf(t *testing.T, q *fleet.Query, c *countingDelivery) scaleKeys {
	t.Helper()
	first := func(kind fleet.EntityKind, f fleet.EntityFilter) string {
		f.Kinds, f.Limit = []fleet.EntityKind{kind}, 2
		r, err := q.Entities(f)
		if err != nil || len(r.Entities) == 0 {
			t.Fatalf("no %s in the generated fleet: %v", kind, err)
		}
		return r.Entities[0].Key
	}
	k := scaleKeys{deep: deepService(q), service: first(fleet.KindService, fleet.EntityFilter{})}
	k.target = first(fleet.KindTarget, fleet.EntityFilter{})
	k.owner = first(fleet.KindOwner, fleet.EntityFilter{})
	m, _ := q.Map(fleet.MapQuery{})
	k.group = m.Groups[0].Key
	k.offering = first(fleet.KindOffering, fleet.EntityFilter{})
	k.repo = first(fleet.KindRepository, fleet.EntityFilter{})
	if own, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindService}, OwnerKey: k.owner, Limit: 30}); err == nil {
		var names []string
		for _, e := range own.Entities {
			names = append(names, e.Label)
		}
		k.services = strings.Join(names, ",")
	}
	svc := q.SnapshotForSerialization().Services[fleet.ServiceKey(k.deep)]
	k.revision, k.oldRevision = string(svc.Revisions[len(svc.Revisions)-1]), string(svc.Revisions[0])
	for _, s := range q.SnapshotForSerialization().Services {
		k.dri = max(k.dri, s.Owner.DRI)
	}
	st := c.stages[0]
	k.ns, k.stage = st.Metadata.Namespace, st.Metadata.Name
	k.op, k.opNS = c.ops[0].Metadata.Name, c.ops[0].Metadata.Namespace
	return k
}

// TestDashboardReadsWithinBudget: every dashboard read a page sends answers
// within its row, as the fastest of 7 after a warm-up, over 3000 generated
// services and, with PACTO_SCALE_FULL=1, 10000; delivery reads go to the large
// fake world. It runs through make test-fleet-budgets.
func TestDashboardReadsWithinBudget(t *testing.T) {
	sizes := []int{3000}
	if os.Getenv("PACTO_SCALE_FULL") == "1" {
		sizes = append(sizes, 10000)
	}
	for _, n := range sizes {
		q := genQuery(t, n)
		c, _ := largeCluster(t)
		// The Stage's blame and undo answers, so their labels and names are read.
		st := c.stages[0].Status
		c.blame = &delivery.Blame{Digest: st.Pointer, Stage: delivery.StageNow{Pointer: st.Pointer},
			Change: &delivery.HistoryEntry{From: st.Published[29], To: st.Pointer, Actor: "alice"}}
		c.undo = &delivery.Undo{Operation: c.ops[0].Metadata.Name, Kind: "rollback"}
		base := mapServer(t, Options{Fleet: fleetOf(q), Now: func() time.Time { return mapNow }, Stats: fixedSet(scaleRecords(q)), Audit: scaleAudit(t, q),
			Auth:     (&authed{state: AuthState{SignedIn: true}}).auth(false, true),
			Delivery: func(*http.Request) (DeliveryAPI, error) { return c, nil }})
		k := scaleKeysOf(t, q, c)
		for _, r := range httpBudgets {
			ms := r.ms3000
			if n > 3000 {
				ms = r.ms10000
			}
			path := r.path(k)
			t.Run(fmt.Sprintf("%d/%s", n, r.read), func(t *testing.T) {
				took, size := fastest(func() (time.Duration, int) { return timedGet(t, base, path) })
				t.Logf("%s: %v, %d bytes", path, took.Round(time.Millisecond), size)
				if took > time.Duration(ms)*time.Millisecond || size > r.bytes {
					t.Errorf("%v and %d bytes, budget %dms and %d", took, size, ms, r.bytes)
				}
			})
		}
	}
}

// scaleRecords is a run record per generated service: what the Metrics page
// reads at real volume.
func scaleRecords(q *fleet.Query) stats.RecordSet {
	var recs []runrecord.Record
	i := 0
	for k := range q.SnapshotForSerialization().Services {
		recs = append(recs, opRec(string(k), "ns", string(k), scaleEnvs[i%len(scaleEnvs)], ago(i%720)))
		i++
	}
	return recordSet(recs...)
}

// TestImpactPostWithinBudget: the Change analysis read (POST
// /api/fleet/impact) costs the handler no more than a page read over 3000
// generated services and, with PACTO_SCALE_FULL=1, 10000, so its route fits
// the browser budget. The provider answers at once: the analysis itself is
// budgeted by the pacto_impact row.
func TestImpactPostWithinBudget(t *testing.T) {
	sizes := map[int]time.Duration{3000: 100 * time.Millisecond}
	if os.Getenv("PACTO_SCALE_FULL") == "1" {
		sizes[10000] = 300 * time.Millisecond
	}
	for n, budget := range sizes {
		q := genQuery(t, n)
		id := q.SnapshotID()
		base := mapServer(t, Options{Fleet: fleetOf(q),
			Impact: func(context.Context, *fleet.FleetSnapshot, string, string, bool) (*impact.Result, error) {
				return &impact.Result{SnapshotID: id}, nil
			}})
		svc := q.SnapshotForSerialization().Services[fleet.ServiceKey(deepService(q))]
		body := fmt.Sprintf(`{"fromRevisionKey":%q,"toRevisionKey":%q}`, svc.Revisions[0], svc.Revisions[len(svc.Revisions)-1])
		took, _ := fastest(func() (time.Duration, int) {
			start := time.Now()
			resp, err := http.Post(base+"/api/fleet/impact", "application/json", strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("POST /api/fleet/impact: %d %s", resp.StatusCode, b)
			}
			return time.Since(start), len(b)
		})
		t.Logf("%d services: %v", n, took.Round(time.Millisecond))
		if took > budget {
			t.Errorf("%d services: %v, budget %v", n, took, budget)
		}
	}
}

// scaleAudit is an Audit log of three events per service of q (a publish, an
// approval referring to it and a promotion), in three registries.
func scaleAudit(t *testing.T, q *fleet.Query) *auditlog.Reader {
	t.Helper()
	reg := auditRegistry{}
	paths := []string{"ghcr.io/acme/svc", "eu.acme.io/acme/svc", "harbor.acme.io/acme/svc"}
	i := 0
	for _, sv := range q.SnapshotForSerialization().Services {
		path := paths[i%len(paths)]
		if reg[path] == nil {
			reg[path] = map[string]ociindex.Descriptor{}
		}
		for j, action := range []string{"published", "approved", "promoted"} {
			d := auditDesc("a", action, sv.Name, mapNow.Add(-time.Duration(i*3+j)*time.Minute))
			d.Digest = fmt.Sprintf("sha256:%064d", i*3+j)
			if j > 0 {
				d.Subject = fmt.Sprintf("sha256:%064d", i*3)
			}
			reg[path][fmt.Sprint(i*3+j)] = d
		}
		i++
	}
	ix := ociindex.New(reg, ociindex.Options{Now: func() time.Time { return mapNow }})
	if err := ix.SyncAll(t.Context(), paths); err != nil {
		t.Fatal(err)
	}
	return &auditlog.Reader{Index: ix, Paths: paths}
}
