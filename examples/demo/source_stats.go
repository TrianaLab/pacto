package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

// demoStats is the browser demo's stats repository, in memory: the story's
// run records placed before now, plus the weekly coverage trend ending at
// coverage when one is given, plus extra (the scale fixture's generated fleet). It generates once, so the numbers hold still
// for a session, and lists each record as a registry read would: under its
// service's anchor tag, keyed by the digest of its encoding. A read naming
// services lists only their anchors, as a registry read of named anchors does.
func demoStats(now time.Time, coverage *runrecord.Coverage, extra ...runrecord.Record) (func(context.Context, []string) (stats.RecordSet, error), error) {
	records, err := story.RunRecords(now, story.StatsServices())
	if err != nil {
		return nil, err
	}
	org, err := orgStats(now) // the organization's runs (source_org.go)
	if err != nil {
		return nil, err
	}
	records = append(append(append(append(records, org...), retiredActionRuns(now)...), ordersServiceRuns(now)...), extra...)
	if coverage != nil {
		records = append(records, story.CoverageRecords(now, *coverage)...)
	}
	records = withCIRuns(records)
	var set stats.RecordSet
	for _, r := range records {
		data, err := runrecord.Encode(r)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(data)
		set.Entries = append(set.Entries, stats.Entry{Record: r, Digest: "sha256:" + hex.EncodeToString(sum[:]), Anchor: runrecord.AnchorTag(r.Service)})
	}
	return func(_ context.Context, services []string) (stats.RecordSet, error) {
		if services == nil {
			return set, nil
		}
		anchors := map[string]bool{}
		for _, s := range services {
			anchors[runrecord.AnchorTag(s)] = true
		}
		var named stats.RecordSet
		for _, e := range set.Entries {
			if anchors[e.Anchor] {
				named.Entries = append(named.Entries, e)
			}
		}
		return named, nil
	}, nil
}

// withCIRuns stamps each diff, impact and publish record with the URL of the
// CI run that wrote it, as pacto-actions does: those run in the service's CI.
// A publish that published also names the image its bundle deploys, as
// <repository>@<digest>, the way the recorder writes it.
func withCIRuns(records []runrecord.Record) []runrecord.Record {
	for i, r := range records {
		if r.CIRunURL == "" && (r.Kind == runrecord.KindDiff || r.Kind == runrecord.KindImpact || r.Kind == runrecord.KindPublish) {
			records[i].CIRunURL = fmt.Sprintf("https://github.com/acme/%s/actions/runs/%d", r.Service, 7700000+i)
		}
		if r.Kind == runrecord.KindPublish && r.BundleDigest != "" && len(r.Images) == 0 {
			records[i].Images = []string{"ghcr.io/acme/" + r.Service + "@" + orgDigest("image", r.Service, r.NewRevision)}
		}
	}
	return records
}

// ordersServiceRuns are the CI gate records orders-service's own workflow
// wrote this month: the impact checks of 1.1.0 → 1.2.0 and 1.2.0 → 1.2.1,
// both clear, each with its CI run, so its page lists recent runs with their
// records. Each gates the step into test, the first of the organization's path
// (statsOn), so it counts under that environment.
func ordersServiceRuns(now time.Time) []runrecord.Record {
	out := make([]runrecord.Record, 0, 2)
	for i, r := range []struct {
		from, to, class, reason string
		verdict, outcome        string
		consumers               runrecord.Consumers
		daysAgo                 int
	}{
		{"1.2.0", "1.2.1", "NON_BREAKING", "NOT_BREAKING", runrecord.VerdictClear, runrecord.OutcomePassed, runrecord.Consumers{Compatible: 2}, 9},
		{"1.1.0", "1.2.0", "NON_BREAKING", "NOT_BREAKING", runrecord.VerdictClear, runrecord.OutcomePassed, runrecord.Consumers{Compatible: 2}, 16},
	} {
		at := now.Add(-time.Duration(r.daysAgo) * 24 * time.Hour).UTC().Truncate(time.Second)
		old, next := orgDigest("orders-run", "orders-service", r.from), orgDigest("orders-run", "orders-service", r.to)
		asOf, consumers := at.Add(-time.Minute), r.consumers
		out = append(out, runrecord.Record{Version: runrecord.Version, ID: runrecord.ID(runrecord.KindImpact, "orders-service", old, next), Kind: runrecord.KindImpact,
			Service: "orders-service", OldRevision: old, NewRevision: next, Classification: r.class, Outcome: r.outcome,
			Gate: &runrecord.Gate{Verdict: r.verdict, Reason: r.reason}, Consumers: &consumers,
			Completeness: "complete", AsOf: &asOf, Environment: story.Test, PactoVersion: "4.6.0", RecordedAt: at, Repository: "trianalab/orders-service", Ref: "refs/heads/main",
			CIRunURL: fmt.Sprintf("https://github.com/trianalab/orders-service/actions/runs/%d", 8800000+i)})
	}
	return out
}

// retiredActionRuns are the plans payments-service's repository ran on the
// retired pacto-actions, every few days until four months ago: fourteen
// impact runs on main, each with its CI run, so its repository page lists
// more runs than one page holds. They are older than the longest Metrics
// window (90 days), so no Metrics figure counts them.
func retiredActionRuns(now time.Time) []runrecord.Record {
	out := make([]runrecord.Record, 0, 14)
	for i := range 14 {
		at := now.Add(-time.Duration(100+3*i) * 24 * time.Hour).UTC().Truncate(time.Second)
		old, next := orgDigest("retired-run", "payments-service", fmt.Sprint(i)), orgDigest("retired-run", "payments-service", fmt.Sprint(i+1))
		asOf := at.Add(-time.Minute)
		out = append(out, runrecord.Record{Version: runrecord.Version, ID: runrecord.ID(runrecord.KindImpact, "payments-service", old, next), Kind: runrecord.KindImpact,
			Service: "payments-service", OldRevision: old, NewRevision: next, Classification: "NON_BREAKING", Outcome: runrecord.OutcomePassed,
			Gate: &runrecord.Gate{Verdict: runrecord.VerdictClear, Reason: "NOT_BREAKING"}, Consumers: &runrecord.Consumers{Compatible: 2},
			Completeness: "complete", AsOf: &asOf, Environment: story.Test, PactoVersion: "1.9.0", RecordedAt: at, Repository: "trianalab/payments-service", Ref: "refs/heads/main",
			CIRunURL: fmt.Sprintf("https://github.com/trianalab/payments-service/actions/runs/%d", 6100000+i)})
	}
	return out
}

// withAuditPromotions is the one store Metrics reads (R4-10, RC13): the run records, plus a promotion record for every
// promotion the Audit log holds that no run record wrote (a promotion seeded into a contract's history, the story's, a
// person's in this tab). Every metric, its drill and every per-view Metrics section count the promotions the Audit log
// shows for the same service, environment and window, and a promotion recorded later counts from its next read on.
// The promotions run records wrote are tagged run-<n> (promotions), so none counts twice.
// gen is the log's generation: the promotions are read once per generation, never on every Metrics read (the x100
// stress leg spent a third of a service page in it); nil reads them every time.
func withAuditPromotions(base func(context.Context, []string) (stats.RecordSet, error), rd *auditlog.Reader, gen func() int64) func(context.Context, []string) (stats.RecordSet, error) {
	var mu sync.Mutex
	kept, at := []stats.Entry(nil), int64(-1)
	var whole merged
	// promotions are the log's promotions as entries, each encoded and digested once per generation (R16-12, RC23):
	// never once per Metrics read, which at x1000 encoded thousands of records per fact.
	promotions := func() ([]stats.Entry, int64) {
		if gen == nil {
			return auditPromotionEntries(rd), -1
		}
		mu.Lock()
		defer mu.Unlock()
		if g := gen(); g != at {
			kept, at = auditPromotionEntries(rd), g
		}
		return kept, at
	}
	return func(ctx context.Context, services []string) (stats.RecordSet, error) {
		set, err := base(ctx, services)
		if err != nil || rd == nil {
			return set, err
		}
		extra, g := promotions()
		if services == nil {
			return whole.of(set, extra, g >= 0, g), nil
		}
		want := map[string]bool{}
		for _, s := range services {
			want[s] = true
		}
		out := set
		out.Entries = slices.Clone(set.Entries)
		for _, e := range extra {
			if want[e.Record.Service] {
				out.Entries = append(out.Entries, e)
			}
		}
		return out, nil
	}
}

// merged is a whole-fleet read with entries appended, made once per base read and version of what is appended
// (R16-12, RC23): every Metrics fact reads the whole fleet's records, and a copy per read of tens of thousands of
// records was the garbage that stopped the tab's engine at x1000. A read hands out the one slice, clipped, so no
// caller's append reaches it.
type merged struct {
	mu      sync.Mutex
	base    []stats.Entry
	version int64
	out     stats.RecordSet
}

// of is set with extra appended, at version: the kept answer while set's entries and version are the ones it was
// made from (keep false makes it anew every time).
func (m *merged) of(set stats.RecordSet, extra []stats.Entry, keep bool, version int64) stats.RecordSet {
	if len(extra) == 0 {
		return set
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if keep && m.out.Entries != nil && m.version == version && sameEntries(m.base, set.Entries) {
		return m.out
	}
	out := set
	out.Entries = slices.Clip(append(slices.Clip(set.Entries), extra...))
	m.base, m.version, m.out = set.Entries, version, out
	return out
}

// sameEntries is whether a and b are one slice: the same backing array and length.
func sameEntries(a, b []stats.Entry) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

// auditPromotionEntries is auditPromotionRecords as the stats repository lists them.
func auditPromotionEntries(rd *auditlog.Reader) []stats.Entry {
	var out []stats.Entry
	for _, r := range auditPromotionRecords(rd) {
		data, err := runrecord.Encode(r)
		if err != nil {
			continue // ponytail: an event the record schema cannot hold stays an Audit event only
		}
		sum := sha256.Sum256(data)
		out = append(out, stats.Entry{Record: r, Digest: "sha256:" + hex.EncodeToString(sum[:]), Anchor: runrecord.AnchorTag(r.Service)})
	}
	return out
}

// auditPromotionRecords reads the Audit log's promotions no run record wrote, each as the promote record the recorder
// would have written: succeeded and verified, on the service's Stage in the event's environment, at the event's time.
func auditPromotionRecords(rd *auditlog.Reader) []runrecord.Record {
	var out []runrecord.Record
	// one pass over the log (Every), never one per page of 1000: each page's read tallies the whole log again (R16-12)
	events, _ := rd.Every(auditlog.Filter{Actions: []string{"promoted"}}, nil)
	for _, e := range events {
		// a promotion that names its run (Run, the run record that wrote it) is that run's, already counted
		if e.Object == "" || e.Environment == "" || e.Time.IsZero() || e.Run != "" || slices.ContainsFunc(e.Tags, func(t string) bool { return strings.HasPrefix(t, "run-") }) {
			continue
		}
		at := e.Time.UTC().Truncate(time.Second)
		out = append(out, runrecord.Record{Version: runrecord.Version, ID: demoUID(e.Digest), Kind: runrecord.KindOperation,
			Service: e.Object, Outcome: string(delivery.Succeeded), Verification: string(delivery.Verified), Type: "promote", Environment: e.Environment,
			Stage: &runrecord.StageRef{Namespace: e.Environment, Name: e.Object, Cluster: "demo"}, PactoVersion: "dev", RecordedAt: at, FinishedAt: at.Format(time.RFC3339)})
	}
	return out
}

// demoUID is a stable Kubernetes-UID-shaped id for s, the id an operation
// record carries.
func demoUID(s string) string {
	sum := sha256.Sum256([]byte(s))
	h := hex.EncodeToString(sum[:16])
	return h[0:8] + "-" + h[8:12] + "-4" + h[13:16] + "-8" + h[17:20] + "-" + h[20:32]
}

// emitRun writes the run record of o, which concluded at at, through
// runrecord.FromOperation, the constructor the cluster's runstats emitter
// uses: a backup, a restore, an extension, a discard and a promote each
// leave one, so Metrics count what the tab did (R11-02, RC13). The caller
// holds the lock.
func (d *demoDelivery) emitRun(o *delivery.OperationObject, at time.Time) {
	if !d.emitting {
		return
	}
	r, ok := runrecord.FromOperation(runrecord.OperationInput{UID: demoUID(o.Metadata.UID), Namespace: o.Metadata.Namespace,
		Spec: o.Spec, Status: o.Status, ClusterID: clusterID, PactoVersion: "dev", RecordedAt: at})
	if !ok {
		return
	}
	d.keepRun(r)
}

// emitPublish writes the publish record of rev, a revision a person
// published in the tab, as `pacto publish` writes one: a preview's extend and
// discard are publishes too, so each leaves its record.
func (d *demoDelivery) emitPublish(rev fleet.RawRevision) {
	if rev.Bundle == nil || rev.Bundle.Contract == nil {
		return
	}
	c := rev.Bundle.Contract.Service
	r := runrecord.Record{Version: runrecord.Version, ID: runrecord.ID(runrecord.KindPublish, c.Name, "", c.Version), Kind: runrecord.KindPublish,
		Service: c.Name, NewRevision: c.Version, BundleDigest: rev.Digest, Outcome: runrecord.OutcomePublished, PactoVersion: "dev"}
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.emitting {
		return
	}
	r.RecordedAt = d.clock().UTC().Truncate(time.Second)
	d.keepRun(r)
}

// keepRun keeps r, as the stats repository lists it, in runs; a record the
// schema refuses is dropped, as the cluster's emitter drops it. The caller
// holds the lock.
func (d *demoDelivery) keepRun(r runrecord.Record) {
	data, err := runrecord.Encode(r)
	if err != nil {
		return
	}
	sum := sha256.Sum256(data)
	d.runs = append(d.runs, stats.Entry{Record: r, Digest: "sha256:" + hex.EncodeToString(sum[:]), Anchor: runrecord.AnchorTag(r.Service)})
}

// withRuns reads base and then the run records the tab's promoter wrote
// (emitRun), of the services named, every one when services is nil.
func (d *demoDelivery) withRuns(base func(context.Context, []string) (stats.RecordSet, error)) func(context.Context, []string) (stats.RecordSet, error) {
	var whole merged
	return func(ctx context.Context, services []string) (stats.RecordSet, error) {
		set, err := base(ctx, services)
		if err != nil {
			return set, err
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		if services == nil {
			// the runs only grow, so their count is the version of what a whole-fleet read appends
			return whole.of(set, d.runs, true, int64(len(d.runs))), nil
		}
		if len(d.runs) == 0 {
			return set, nil // nothing written yet: the repository's read as it is, uncopied
		}
		set.Entries = slices.Clone(set.Entries)
		for _, e := range d.runs {
			if slices.Contains(services, e.Record.Service) {
				set.Entries = append(set.Entries, e)
			}
		}
		return set, nil
	}
}
