//go:build ociindex_scale

package ociindex

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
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

// Scale of the fixture: 10,000 objects (tagged bundles) across three
// registries, each with 100 referrers: 1,000,000 referrers.
const (
	scaleObjects   = 10_000
	scaleReferrers = 100
)

var scaleHosts = []string{"a.io", "b.io", "c.io"}

func scalePaths() []string {
	out := make([]string, len(scaleHosts))
	for i, h := range scaleHosts {
		out[i] = h + "/acme/history"
	}
	return out
}

func scaleFixture(now time.Time) hosts {
	h := hosts{}
	for _, host := range scaleHosts {
		h[host] = newFake()
		h[host].page = 100
	}
	paths := scalePaths()
	span := 80 * 24 * time.Hour // inside the default window: every entry is held in full
	step := span / (scaleObjects * scaleReferrers)
	for o := range scaleObjects {
		path := paths[o%len(paths)]
		f := h[strings.SplitN(path, "/", 2)[0]]
		name := fmt.Sprintf("o%d", o)
		f.tag(path, name, desc(name, "bundle", now.Add(-span)))
		for r := range scaleReferrers {
			at := now.Add(-span + time.Duration(o*scaleReferrers+r)*step)
			f.refer(path, digestOf(name), desc(fmt.Sprintf("%sr%d", name, r), "record", at))
		}
	}
	return h
}

// budgets is testdata/scale-budgets.json: the p95 each measure must stay under.
type budgets struct {
	InitialWalk string `json:"initialWalk"`
	Delta       string `json:"delta"`
	FirstPage   string `json:"firstPage"`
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

func runsOf(env string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(env)); err == nil && n > 0 {
		return n
	}
	return def
}

// TestScaleBudgets runs the 1,000,000-referrer fixture and asserts the p95 of
// the initial walk, a delta and a first page against testdata/scale-budgets.json.
// Run it with make test-ociindex-budgets (nightly); OCIINDEX_SCALE_RUNS sets
// the walks measured.
func TestScaleBudgets(t *testing.T) {
	raw, err := os.ReadFile("testdata/scale-budgets.json")
	if err != nil {
		t.Fatal(err)
	}
	var b budgets
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	reg := scaleFixture(now)
	ctx := t.Context()
	var ix *Index
	walk := measure(t, runsOf("OCIINDEX_SCALE_RUNS", 3), func() {
		ix = New(reg, Options{})
		if err := ix.SyncAll(ctx, scalePaths()); err != nil {
			t.Fatal(err)
		}
	})
	if p, _ := ix.Query(Query{}); !p.Complete {
		t.Fatalf("the walk is incomplete: %v", p.Unknown)
	}
	i := 0
	delta := measure(t, 20, func() {
		path := scalePaths()[i%3]
		name := fmt.Sprintf("new%d", i)
		reg.of(path).tag(path, name, desc(name, "bundle", now))
		i++
		if err := ix.SyncAll(ctx, scalePaths()); err != nil {
			t.Fatal(err)
		}
	})
	page := measure(t, 50, func() {
		if p, err := ix.Query(Query{Kind: "record", Since: now.Add(-7 * 24 * time.Hour)}); err != nil || len(p.Entries) != DefaultLimit {
			t.Fatalf("%d entries, %v", len(p.Entries), err)
		}
	})
	for _, m := range []struct {
		name   string
		got    time.Duration
		budget string
	}{{"initial walk", walk, b.InitialWalk}, {"delta", delta, b.Delta}, {"first page", page, b.FirstPage}} {
		budget, err := time.ParseDuration(m.budget)
		if err != nil {
			t.Fatalf("%s budget: %v", m.name, err)
		}
		t.Logf("%s: p95 %v (budget %v)", m.name, m.got, budget)
		if m.got > budget {
			t.Errorf("%s: p95 %v is past its budget of %v", m.name, m.got, budget)
		}
	}
}
