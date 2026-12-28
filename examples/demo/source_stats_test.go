package main

import (
	"context"
	"reflect"
	"slices"
	"sort"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

// The port serves the generator's records, read as a registry read would
// list them, plus the coverage trend when a newest point is given.
func TestDemoStatsServesTheStory(t *testing.T) {
	want, err := story.RunRecords(story.Now, story.StatsServices())
	if err != nil {
		t.Fatal(err)
	}
	org, err := orgStats(story.Now) // the organization's runs follow the story's
	want = append(want, org...)
	if err != nil {
		t.Fatal(err)
	}
	want = append(append(withCIRuns(want), retiredActionRuns(story.Now)...), ordersServiceRuns(story.Now)...)
	if i := slices.IndexFunc(want, func(r runrecord.Record) bool { return r.Kind == runrecord.KindPublish }); i < 0 || want[i].CIRunURL == "" {
		t.Fatal("no publish record names the CI run that wrote it")
	}
	if i := slices.IndexFunc(want, func(r runrecord.Record) bool { return r.Kind == runrecord.KindPublish && r.BundleDigest != "" }); i < 0 || len(want[i].Images) != 1 {
		t.Fatal("no published record names the image it deploys")
	}
	for _, tc := range []struct {
		name     string
		coverage *runrecord.Coverage
		extra    int
	}{
		{"without coverage", nil, 0},
		{"with coverage", &runrecord.Coverage{Services: 8, SnapshotAsOf: story.Now, Completeness: "partial"}, len(story.CoverageRecords(story.Now, runrecord.Coverage{}))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			port, err := demoStats(story.Now, tc.coverage)
			if err != nil {
				t.Fatal(err)
			}
			set, err := port(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			checkStatsSet(t, set, want, tc.extra)
		})
	}
}

func checkStatsSet(t *testing.T, set stats.RecordSet, want []runrecord.Record, extra int) {
	t.Helper()
	if len(set.Entries) != len(want)+extra {
		t.Fatalf("entries = %d, want %d", len(set.Entries), len(want)+extra)
	}
	for i, r := range want {
		e := set.Entries[i]
		if !reflect.DeepEqual(e.Record, r) {
			t.Fatalf("entry %d = %+v, want %+v", i, e.Record, r)
		}
		if e.Anchor != runrecord.AnchorTag(r.Service) || e.Digest == "" {
			t.Fatalf("entry %d anchor %q digest %q", i, e.Anchor, e.Digest)
		}
	}
	for _, e := range set.Entries[len(want):] {
		if e.Record.Kind != runrecord.KindCoverage {
			t.Fatalf("extra entry kind %q", e.Record.Kind)
		}
	}
	if set.Truncated != "" || set.RepositoryMissing || len(set.Skipped) != 0 {
		t.Fatalf("set reads as incomplete: %+v", set)
	}
}

// A read naming services lists only their anchors, as a registry read does.
func TestDemoStatsReadsNamedServices(t *testing.T) {
	port, err := demoStats(story.Now, &runrecord.Coverage{Services: 8, SnapshotAsOf: story.Now, Completeness: "partial"})
	if err != nil {
		t.Fatal(err)
	}
	all, err := port(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	svc := all.Entries[0].Record.Service
	named, err := port(context.Background(), []string{svc})
	if err != nil {
		t.Fatal(err)
	}
	if len(named.Entries) == 0 || len(named.Entries) == len(all.Entries) {
		t.Fatalf("a read naming %q lists %d of %d entries", svc, len(named.Entries), len(all.Entries))
	}
	for _, e := range named.Entries {
		if e.Anchor != runrecord.AnchorTag(svc) {
			t.Fatalf("a read naming %q lists anchor %q", svc, e.Anchor)
		}
	}
}

// Decision 2: the Stages the records name are the Stages the delivery views
// draw, with the same upstream kind, so the SPEC 21 paths in Metrics match.
func TestStatsTopologyMatchesDemoStages(t *testing.T) {
	d, err := newDemoDelivery(func() time.Time { return story.Now }, func(func()) {})
	if err != nil {
		t.Fatal(err)
	}
	stages, err := d.Stages(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	var got, want []string
	for _, s := range stages {
		if s.Metadata.Namespace == selfNamespace { // Pacto's own Stages keep no records in the story, and the map folds them apart
			continue
		}
		got = append(got, s.Metadata.Namespace+"/"+s.Metadata.Name+" "+upstreamKind(s.Spec.Candidates))
	}
	for _, svc := range story.StatsServices() {
		for _, s := range svc.Stages {
			want = append(want, s.Namespace+"/"+s.Name+" "+s.Upstream)
		}
	}
	// The refunds story's Stages have run nothing yet, so no run record
	// names them and the records' topology does not list them.
	for _, svc := range []string{"payments-api", "refunds-worker"} {
		upstream := "artifact"
		for _, env := range storyLadder {
			want = append(want, env+"/"+svc+" "+upstream)
			upstream = "stage:" + env + "/" + svc
		}
	}
	// Nor do team bookings' Stages, which the canvas's rooms draw (source_canvas_stacks.go).
	for _, room := range stackEnvironments() {
		for _, svc := range room.names {
			want = append(want, room.env+"/"+svc+" artifact")
		}
	}
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("demo Stages and story.StatsServices differ:\n got %v\nwant %v", got, want)
	}
}

func upstreamKind(c delivery.Candidates) string {
	switch {
	case c.UpstreamStage != nil:
		return "stage:" + c.UpstreamStage.Namespace + "/" + c.UpstreamStage.Name
	case c.UpstreamRecords != nil:
		return "records"
	case c.OCIRepositoryRef != nil || c.Registry != nil:
		return "artifact"
	}
	return "none"
}

// statsPromotions counts the promotions set holds per service since since.
func statsPromotions(set stats.RecordSet, since time.Time) map[string]int {
	n := map[string]int{}
	for _, e := range set.Entries {
		if e.Record.Kind == runrecord.KindOperation && e.Record.Type == "promote" && !e.Record.RecordedAt.Before(since) {
			n[e.Record.Service]++
		}
	}
	return n
}

// auditPromotions counts the promotions the Audit log lists per service
// since since, every page read.
func auditPromotions(t *testing.T, rd *auditlog.Reader, since time.Time) map[string]int {
	t.Helper()
	n := map[string]int{}
	for cur := ""; ; {
		p, err := rd.Read(auditlog.Filter{Actions: []string{"promoted"}, Since: since, Limit: auditlog.MaxLimit, Cursor: cur}, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range p.Events {
			if e.Environment != "" && !e.Time.IsZero() {
				n[e.Object]++
			}
		}
		if cur = p.Next; cur == "" {
			return n
		}
	}
}

// R4-10 (RC13), property test S3: Metrics read one store with the Audit log. For every service, the promotions the stats
// read counts (its tile, its drill and its per-view Metrics section) equal the promotions the Audit log lists for it, the
// seeded contract history's included, so a service page never shows 0 promotions beside an Audit section with one.
func TestEveryServicePromotionsEqualItsAuditLog(t *testing.T) {
	now := story.Now
	q := fleet.NewQuery(demoFleet(t))
	base, err := demoStats(now, nil)
	if err != nil {
		t.Fatal(err)
	}
	set, err := base(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	a := newDemoAudit(now, auditServices(q), auditVersions(q), orgAudit(q)...)
	recs := make([]runrecord.Record, 0, len(set.Entries))
	for _, e := range set.Entries {
		recs = append(recs, e.Record)
	}
	if err := a.promotions(recs, []string{story.Alice.User}, nil); err != nil {
		t.Fatal(err)
	}
	read := withAuditPromotions(base, a.reader, a.generation)
	// one window on both sides, as a page's Metrics and its Audit section read the same window
	since := now.Add(-30 * 24 * time.Hour)
	all, err := read(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	inStats := statsPromotions(all, since)
	inAudit := auditPromotions(t, a.reader, since)
	if len(inAudit) < 10 {
		t.Fatalf("the Audit log lists promotions of %d services", len(inAudit))
	}
	for svc, n := range inAudit {
		if inStats[svc] != n {
			t.Errorf("%s: the Audit log lists %d promotions, Metrics count %d", svc, n, inStats[svc])
		}
		// a read naming the service counts the same
		one, err := read(t.Context(), []string{svc})
		if err != nil {
			t.Fatal(err)
		}
		if k := statsPromotions(one, since)[svc]; k != n {
			t.Errorf("%s: a read naming it counts %d promotions, the Audit log %d", svc, k, n)
		}
	}
}
