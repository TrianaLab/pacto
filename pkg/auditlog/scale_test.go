//go:build auditlog_scale

package auditlog

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/ociindex"
)

// The Audit log fixture of amendment 26j: 10,000 objects across three
// registries, each with 100 referrers, all inside the hot window: 1,010,000
// events.
const (
	scaleObjects   = 10_000
	scaleReferrers = 100
)

var (
	scalePaths   = []string{"a.io/acme/history", "b.io/acme/history", "c.io/acme/history"}
	scaleActions = []string{"signed", "approved", "promoted", "evidence recorded", "held", "refused"}
	scaleActors  = []string{"ci", "alice@acme.io", "bob@acme.io", "agent:claude on behalf of ana@acme.io"}
)

func scaleFixture(t *testing.T) Reader {
	t.Helper()
	f := &fakeRegistry{tags: map[string]map[string]ociindex.Descriptor{}}
	for _, p := range scalePaths {
		f.tags[p] = map[string]ociindex.Descriptor{}
	}
	span := 80 * 24 * time.Hour
	step := span / (scaleObjects * scaleReferrers)
	for o := range scaleObjects {
		path, name := scalePaths[o%len(scalePaths)], fmt.Sprintf("o%d", o)
		base := now.Add(-span + time.Duration(o*scaleReferrers)*step)
		f.tags[path][name] = desc(name, "contract", "published", "ci", name, "", base)
		for r := range scaleReferrers {
			id := fmt.Sprintf("%sr%d", name, r)
			f.tags[path][id] = desc(id, "record", scaleActions[r%len(scaleActions)], scaleActors[(o+r)%len(scaleActors)], name, dig(name), base.Add(time.Duration(r+1)*step))
		}
	}
	ix := ociindex.New(f, ociindex.Options{Now: func() time.Time { return now }})
	if err := ix.SyncAll(t.Context(), scalePaths); err != nil {
		t.Fatal(err)
	}
	return Reader{Index: ix, Paths: scalePaths}
}

// scaleBudgets is testdata/scale-budgets.json.
type scaleBudgets struct {
	FirstPage   string `json:"firstPage"`
	Filter      string `json:"filter"`
	ChainZoom   string `json:"chainZoom"`
	MCPPageSize int    `json:"mcpPageBytes"`
}

func p95(t *testing.T, n int, run func()) time.Duration {
	t.Helper()
	runs := make([]time.Duration, n)
	for i := range runs {
		start := time.Now()
		run()
		runs[i] = time.Since(start)
	}
	slices.Sort(runs)
	return runs[(n*95+99)/100-1]
}

// TestAuditScaleBudgets reads the 1,010,000-event fixture and asserts the
// p95 of the Audit log's first page, a filter change and a chain zoom, and the
// size of one full MCP page, against testdata/scale-budgets.json. Run it with
// make test-ociindex-budgets (nightly).
func TestAuditScaleBudgets(t *testing.T) {
	raw, err := os.ReadFile("testdata/scale-budgets.json")
	if err != nil {
		t.Fatal(err)
	}
	var b scaleBudgets
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	rd := scaleFixture(t)
	read := func(f Filter) Page {
		p, err := rd.Read(f, nil)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := read(Filter{}); p.Total != scaleObjects*(scaleReferrers+1) || p.Completeness != Complete {
		t.Fatalf("the fixture reads %d events, %s", p.Total, p.Completeness)
	}
	i := 0
	got := map[string]time.Duration{
		"firstPage": p95(t, 10, func() { read(Filter{Since: now.AddDate(0, 0, -30), Limit: 50}) }),
		"filter": p95(t, 20, func() {
			i++
			read(Filter{Since: now.AddDate(0, 0, -30), Actions: []string{scaleActions[i%len(scaleActions)]}, Actors: []string{scaleActors[i%len(scaleActors)]}, Limit: 50})
		}),
		"chainZoom": p95(t, 20, func() { i++; read(Filter{Objects: []string{fmt.Sprintf("o%d", i*37%scaleObjects)}, Limit: 500}) }),
	}
	for name, limit := range map[string]string{"firstPage": b.FirstPage, "filter": b.Filter, "chainZoom": b.ChainZoom} {
		d, err := time.ParseDuration(limit)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s p95 %v (budget %v)", name, got[name], d)
		if got[name] > d {
			t.Errorf("%s p95 %v over its budget %v", name, got[name], d)
		}
	}
	page, err := json.Marshal(read(Filter{Limit: 200})) // pacto_fleet_audit's largest page
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("MCP page %d bytes (budget %d)", len(page), b.MCPPageSize)
	if len(page) > b.MCPPageSize {
		t.Errorf("a full MCP page is %d bytes, over its budget %d", len(page), b.MCPPageSize)
	}
}
