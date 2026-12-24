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
// records.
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
			Completeness: "complete", AsOf: &asOf, PactoVersion: "4.6.0", RecordedAt: at, Repository: "trianalab/orders-service", Ref: "refs/heads/main",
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
			Completeness: "complete", AsOf: &asOf, PactoVersion: "1.9.0", RecordedAt: at, Repository: "trianalab/payments-service", Ref: "refs/heads/main",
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
	kept, at := []runrecord.Record(nil), int64(-1)
	promotions := func() []runrecord.Record {
		if gen == nil {
			return auditPromotionRecords(rd)
		}
		mu.Lock()
		defer mu.Unlock()
		if g := gen(); g != at {
			kept, at = auditPromotionRecords(rd), g
		}
		return kept
	}
	return func(ctx context.Context, services []string) (stats.RecordSet, error) {
		set, err := base(ctx, services)
		if err != nil || rd == nil {
			return set, err
		}
		want := map[string]bool{}
		for _, s := range services {
			want[s] = true
		}
		out := set
		out.Entries = slices.Clone(set.Entries)
		for _, r := range promotions() {
			if services != nil && !want[r.Service] {
				continue
			}
			data, err := runrecord.Encode(r)
			if err != nil {
				continue // ponytail: an event the record schema cannot hold stays an Audit event only
			}
			sum := sha256.Sum256(data)
			out.Entries = append(out.Entries, stats.Entry{Record: r, Digest: "sha256:" + hex.EncodeToString(sum[:]), Anchor: runrecord.AnchorTag(r.Service)})
		}
		return out, nil
	}
}

// auditPromotionRecords reads the Audit log's promotions no run record wrote, each as the promote record the recorder
// would have written: succeeded and verified, on the service's Stage in the event's environment, at the event's time.
func auditPromotionRecords(rd *auditlog.Reader) []runrecord.Record {
	var out []runrecord.Record
	for cur := ""; ; {
		p, err := rd.Read(auditlog.Filter{Actions: []string{"promoted"}, Limit: 1000, Cursor: cur}, nil)
		if err != nil {
			return out
		}
		for _, e := range p.Events {
			if e.Object == "" || e.Environment == "" || e.Time.IsZero() || slices.ContainsFunc(e.Tags, func(t string) bool { return strings.HasPrefix(t, "run-") }) {
				continue
			}
			at := e.Time.UTC().Truncate(time.Second)
			sum := sha256.Sum256([]byte(e.Digest))
			h := hex.EncodeToString(sum[:16])
			out = append(out, runrecord.Record{Version: runrecord.Version, ID: h[0:8] + "-" + h[8:12] + "-4" + h[13:16] + "-8" + h[17:20] + "-" + h[20:32], Kind: runrecord.KindOperation,
				Service: e.Object, Outcome: string(delivery.Succeeded), Verification: string(delivery.Verified), Type: "promote", Environment: e.Environment,
				Stage: &runrecord.StageRef{Namespace: e.Environment, Name: e.Object, Cluster: "demo"}, PactoVersion: "dev", RecordedAt: at, FinishedAt: at.Format(time.RFC3339)})
		}
		if p.Next == "" {
			return out
		}
		cur = p.Next
	}
}

// opLog holds the run records the demo promoter writes as it concludes an
// operation, from the operation itself (runrecord.FromOperation, the one
// function the real promoter's emitter calls): a promotion, rollback or
// restore the tab runs is counted by Metrics, the metric facts and the CLI
// alike, never only drawn. A publish writes none.
type opLog struct {
	mu      sync.Mutex
	entries []stats.Entry
}

// add records a concluded operation's run record.
func (l *opLog) add(r runrecord.Record) {
	data, err := runrecord.Encode(r)
	if err != nil {
		return // a record the format refuses is not written, as the emitter drops it
	}
	sum := sha256.Sum256(data)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, stats.Entry{Record: r, Digest: "sha256:" + hex.EncodeToString(sum[:]), Anchor: runrecord.AnchorTag(r.Service)})
}

// over is read with the operations' run records joined, of the services
// named (every one for nil), as the stats repository the promoter writes to
// would answer.
func (l *opLog) over(read func(context.Context, []string) (stats.RecordSet, error)) func(context.Context, []string) (stats.RecordSet, error) {
	return func(ctx context.Context, services []string) (stats.RecordSet, error) {
		set, err := read(ctx, services)
		if err != nil {
			return set, err
		}
		anchors := map[string]bool{}
		for _, s := range services {
			anchors[runrecord.AnchorTag(s)] = true
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		set.Entries = slices.Clip(set.Entries)
		for _, e := range l.entries {
			if services == nil || anchors[e.Anchor] {
				set.Entries = append(set.Entries, e)
			}
		}
		return set, nil
	}
}
