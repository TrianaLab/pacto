package ociindex

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// hosts routes each path to the fake registry of its host: three fake
// registries behind one port.
type hosts map[string]*fakeRegistry

func (h hosts) of(path string) *fakeRegistry {
	host, _, _ := strings.Cut(path, "/")
	return h[host]
}

func (h hosts) Tags(ctx context.Context, path string, fn func([]string) error) error {
	return h.of(path).Tags(ctx, path, fn)
}

func (h hosts) Manifest(ctx context.Context, path, ref string) (Descriptor, error) {
	return h.of(path).Manifest(ctx, path, ref)
}

func (h hosts) Referrers(ctx context.Context, path, subject string, fn func([]Descriptor) error) error {
	return h.of(path).Referrers(ctx, path, subject, fn)
}

// scaleReferrers is the referrers of every object of the fixture: 10,000
// objects make the nightly 1,000,000, 30 make the 3,000 every pull request
// runs.
const scaleReferrers = 100

// The fixture's actors, actions and objects: every referrer is one Pacto
// record by one of scaleActors on one of scaleStages.
const scaleActors, scaleStages = 20, 50

var (
	scaleHosts   = []string{"a.io", "b.io", "c.io"}
	scaleActions = []string{"promote", "approve", "verify", "provision"}
)

func scalePaths() []string {
	out := make([]string, len(scaleHosts))
	for i, h := range scaleHosts {
		out[i] = h + "/acme/history"
	}
	return out
}

// scaleFixture is objects tagged bundles across three registries, each with
// scaleReferrers records annotated the way Pacto's records are.
func scaleFixture(now time.Time, objects int) hosts {
	h := hosts{}
	for _, host := range scaleHosts {
		h[host] = newFake()
		h[host].page = 100
	}
	paths := scalePaths()
	span := 80 * 24 * time.Hour // inside the default window: every entry is held in full
	step := span / time.Duration(objects*scaleReferrers)
	for o := range objects {
		path := paths[o%len(paths)]
		f := h[strings.SplitN(path, "/", 2)[0]]
		name := fmt.Sprintf("o%d", o)
		f.tag(path, name, desc(name, "bundle", now.Add(-span)))
		for r := range scaleReferrers {
			i := o*scaleReferrers + r
			d := desc(fmt.Sprintf("%sr%d", name, r), "record", now.Add(-span+time.Duration(i)*step))
			d.Annotations[AnnAction] = scaleActions[i%len(scaleActions)]
			d.Annotations[AnnActor] = fmt.Sprintf("actor-%d", i%scaleActors)
			d.Annotations[AnnObject] = fmt.Sprintf("stage-%d", i/len(scaleActions)%scaleStages)
			f.refer(path, digestOf(name), d)
		}
	}
	return h
}

// budgets is testdata/scale-budgets.json: the p95 each measure must stay under.
type budgets struct {
	InitialWalk string `json:"initialWalk"`
	Delta       string `json:"delta"`
	FirstPage   string `json:"firstPage"`
	// Consumers are the p95 of the reads each consumer of the index makes,
	// by consumer, and the two size bounds below.
	Consumers map[string]string `json:"consumers"`
	// MCPPageBytes bounds the JSON of the largest page an MCP read returns.
	MCPPageBytes int `json:"mcpPageBytes"`
	// HeapBytesPerReferrer bounds the heap the index holds, the dashboard's
	// share of memory, per referrer indexed.
	HeapBytesPerReferrer int `json:"heapBytesPerReferrer"`
}

func readBudgets(t *testing.T) budgets {
	t.Helper()
	raw, err := os.ReadFile("testdata/scale-budgets.json")
	if err != nil {
		t.Fatal(err)
	}
	var b budgets
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	return b
}

func p95(runs []time.Duration) time.Duration {
	slices.Sort(runs)
	return runs[(len(runs)*95+99)/100-1]
}

func measure(t *testing.T, n int, run func()) time.Duration {
	t.Helper()
	runs := make([]time.Duration, n)
	for i := range runs {
		start := time.Now()
		run()
		runs[i] = time.Since(start)
	}
	return p95(runs)
}

// within fails t when got is past the duration budget named name.
func within(t *testing.T, name string, got time.Duration, budget string) {
	t.Helper()
	b, err := time.ParseDuration(budget)
	if err != nil {
		t.Fatalf("%s budget %q: %v", name, budget, err)
	}
	t.Logf("%s: p95 %v (budget %v)", name, got, b)
	if got > b {
		t.Errorf("%s: p95 %v is past its budget of %v", name, got, b)
	}
}

// page answers q or fails t; a page of a complete index is never empty.
func page(t *testing.T, ix *Index, q Query) Page {
	t.Helper()
	p, err := ix.Query(q)
	if err != nil || !p.Complete || len(p.Entries) == 0 {
		t.Fatalf("%+v: %d entries, complete %v, %v", q, len(p.Entries), p.Complete, err)
	}
	return p
}

// consumerReads are the reads each consumer of the shared index makes, by
// the budget key that bounds it (#637 27j): the operator reconciling one
// contract reads every record of its revision; a promotion plan reads the
// newest promote of its Stage (the digest it rolls back to); a contract
// compare reads the two newest revisions of a repository; the Audit log
// paints its first page with the day counts, then changes a filter.
func consumerReads(now time.Time, objects int) map[string]func(*testing.T, *Index, int) {
	return map[string]func(*testing.T, *Index, int){
		"operatorReconcile": func(t *testing.T, ix *Index, i int) {
			if p := page(t, ix, Query{Subject: digestOf(fmt.Sprintf("o%d", i%objects)), Limit: MaxLimit}); len(p.Entries) != scaleReferrers {
				t.Fatalf("%d records of one revision", len(p.Entries))
			}
		},
		"promotionPlan": func(t *testing.T, ix *Index, i int) {
			page(t, ix, Query{Object: fmt.Sprintf("stage-%d", i%scaleStages), Action: "promote", Limit: 1})
		},
		"contractCompare": func(t *testing.T, ix *Index, i int) {
			if p := page(t, ix, Query{Repository: "acme/history", Registry: scaleHosts[i%3], Kind: "bundle", Limit: 2}); len(p.Entries) != 2 {
				t.Fatalf("%d revisions to compare", len(p.Entries))
			}
		},
		"auditFirstPaint": func(t *testing.T, ix *Index, _ int) {
			page(t, ix, Query{})
			if c := ix.Count(Query{Since: now.Add(-30 * 24 * time.Hour)}); len(c.Buckets) == 0 {
				t.Fatal("no day counts")
			}
		},
		"auditFilterChange": func(t *testing.T, ix *Index, i int) {
			page(t, ix, Query{Actor: fmt.Sprintf("actor-%d", i%scaleActors), Since: now.Add(-7 * 24 * time.Hour)})
		},
	}
}

// heap is the live heap after a collection.
func heap() uint64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// assertConsumerBudgets measures every consumer read over ix, a complete
// index of the fixture of objects, and the two size bounds, against b. base
// is the heap before ix was built, with the fixture already live.
func assertConsumerBudgets(t *testing.T, ix *Index, b budgets, now time.Time, objects int, base uint64) {
	t.Helper()
	reads := consumerReads(now, objects)
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for k := range reads {
			if !yield(k) {
				return
			}
		}
	}) {
		budget, ok := b.Consumers[name]
		if !ok {
			t.Errorf("testdata/scale-budgets.json has no consumers.%s budget", name)
			continue
		}
		i := 0
		within(t, name, measure(t, 50, func() { reads[name](t, ix, i); i++ }), budget)
	}
	for name := range b.Consumers {
		if reads[name] == nil {
			t.Errorf("consumers.%s budgets a read no consumer makes", name)
		}
	}
	raw, err := json.Marshal(page(t, ix, Query{Limit: MaxLimit}))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("MCP page: %d bytes (budget %d)", len(raw), b.MCPPageBytes)
	if len(raw) > b.MCPPageBytes {
		t.Errorf("the largest MCP page is %d bytes, past its budget of %d", len(raw), b.MCPPageBytes)
	}
	per := 0
	if h := heap(); h > base {
		per = int(h-base) / (objects * scaleReferrers)
	}
	t.Logf("heap: %d bytes per referrer (budget %d)", per, b.HeapBytesPerReferrer)
	if per > b.HeapBytesPerReferrer {
		t.Errorf("the index holds %d heap bytes per referrer, past its budget of %d", per, b.HeapBytesPerReferrer)
	}
	runtime.KeepAlive(ix)
}

// TestConsumerBudgetsAtPRScale runs the consumer budgets over the 3,000
// referrer fixture on every pull request; TestScaleBudgets runs them over
// 1,000,000 nightly.
func TestConsumerBudgetsAtPRScale(t *testing.T) {
	const objects = 30
	now := time.Now().UTC()
	reg := scaleFixture(now, objects)
	base := heap()
	ix := New(reg, Options{})
	if err := ix.SyncAll(t.Context(), scalePaths()); err != nil {
		t.Fatal(err)
	}
	assertConsumerBudgets(t, ix, readBudgets(t), now, objects, base)
	runtime.KeepAlive(reg)
}
