package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"time"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

// tabRuns are the run records the tab's own changes write, as the recorder
// and the CLI write them (unified audit RC13): an operation a person or an
// agent asked for leaves its operation record when it concludes
// (runrecord.FromOperation, the promoter's recorder), and a publish leaves its
// publish record. Metrics, their drills and every Metrics section read them
// with the seeded ones, so a change made in the tab counts from its next read.
type tabRuns struct {
	mu   sync.Mutex
	recs []runrecord.Record
	// on: the tab's own changes are recorded (wireRuns); the history replayed at load is seeded
	on bool
}

// add keeps r once the tab's own changes are recorded; before that (the history replayed at load, seeded with its own
// records) it keeps nothing, so a publish or a change replayed at load is never counted twice. Every writer goes through it.
func (t *tabRuns) add(r runrecord.Record) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.on {
		t.recs = append(t.recs, r)
	}
}

// start turns the tab's own records on (wireRuns).
func (t *tabRuns) start() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.on = true
}

func (t *tabRuns) all() []runrecord.Record {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]runrecord.Record(nil), t.recs...)
}

// runUID is a record id for a demo object name, in the uuid form a record
// carries (the demo's operations are named op-<n>, never a uuid).
func runUID(name string) string {
	sum := sha256.Sum256([]byte(name))
	h := hex.EncodeToString(sum[:16])
	return h[0:8] + "-" + h[8:12] + "-4" + h[13:16] + "-8" + h[17:20] + "-" + h[20:32]
}

// operationRun is the record the promoter's recorder writes for o once it
// concluded at at; false for one with no Stage policy.
func operationRun(o *delivery.OperationObject, at time.Time) (runrecord.Record, bool) {
	return runrecord.FromOperation(runrecord.OperationInput{UID: runUID(o.Metadata.Namespace + "/" + o.Metadata.Name), Namespace: o.Metadata.Namespace,
		Spec: o.Spec, Status: o.Status, ClusterID: clusterID, PactoVersion: "dev", RecordedAt: at})
}

// publishRun is the record pacto publish writes for service moving from old
// to version (the bundle digest), as the CLI writes it.
func publishRun(service, old, version, digest string, at time.Time) runrecord.Record {
	r := runrecord.Record{Version: runrecord.Version, Kind: runrecord.KindPublish, Service: service, OldRevision: old, NewRevision: version,
		Outcome: runrecord.OutcomePublished, BundleDigest: digest, PactoVersion: "dev", RecordedAt: at.UTC().Truncate(time.Second)}
	r.ID = runrecord.ID(r.Kind, r.Service, r.OldRevision, r.NewRevision)
	return r
}

// withTabRuns is base with the tab's own run records added, each under its
// service's anchor; a record the schema cannot hold is left out.
func withTabRuns(base func(context.Context, []string) (stats.RecordSet, error), t *tabRuns) func(context.Context, []string) (stats.RecordSet, error) {
	return func(ctx context.Context, services []string) (stats.RecordSet, error) {
		set, err := base(ctx, services)
		if err != nil {
			return set, err
		}
		want := map[string]bool{}
		for _, s := range services {
			want[s] = true
		}
		out := set
		for _, r := range t.all() {
			if services != nil && !want[r.Service] {
				continue
			}
			data, err := runrecord.Encode(r)
			if err != nil {
				continue // ponytail: a record the schema refuses stays out, as the recorder drops it
			}
			sum := sha256.Sum256(data)
			out.Entries = append(append([]stats.Entry(nil), out.Entries...), stats.Entry{Record: r, Digest: "sha256:" + hex.EncodeToString(sum[:]), Anchor: runrecord.AnchorTag(r.Service)})
		}
		return out, nil
	}
}

// wireRuns has the Metrics opts reads count the tab's own run records too;
// call it once opts.Stats is set.
func (d *demoDelivery) wireRuns(opts *dashboard.Options) {
	if opts.Stats != nil {
		opts.Stats = withTabRuns(opts.Stats, &d.runs)
	}
	d.runs.start()
}
