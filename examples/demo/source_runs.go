package main

import (
	"time"

	"github.com/trianalab/pacto/v5/pkg/runrecord"
)

// publishRun is the record pacto publish writes for service moving from old
// to version (the bundle digest), as the CLI writes it.
func publishRun(service, old, version, digest string, at time.Time) runrecord.Record {
	r := runrecord.Record{Version: runrecord.Version, Kind: runrecord.KindPublish, Service: service, OldRevision: old, NewRevision: version,
		Outcome: runrecord.OutcomePublished, BundleDigest: digest, PactoVersion: "dev", RecordedAt: at.UTC().Truncate(time.Second)}
	r.ID = runrecord.ID(r.Kind, r.Service, r.OldRevision, r.NewRevision)
	return r
}

// keepPublish keeps a story publish's record r once the tab's own changes
// are recorded (emitting): a publish replayed with the seeded history is
// never counted twice beside its seeded record.
func (d *demoDelivery) keepPublish(r runrecord.Record) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.emitting {
		d.keepRun(r)
	}
}
