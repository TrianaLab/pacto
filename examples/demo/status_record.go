package main

import (
	"slices"
	"time"
)

// The status record (R11-04, RC06): one resolved status per object, version
// and environment, advanced only by what reports it: a publish (the version
// exists, in no environment yet), a person's approval of its promote into an
// environment, and the provider's report that the environment's workloads run
// it. What the fleet's targets run (deliveredTargets) is read from these
// records, never written beside them, so every view that reads the fleet reads
// one answer of where a version runs.

// Status phases, in the order a record advances through them.
const (
	statusPublished = "published"
	statusApproved  = "approved"
	statusRunning   = "running"
)

var statusOrder = []string{statusPublished, statusApproved, statusRunning}

// statusKey names one record: a service's version in one environment; a
// publish names no environment.
type statusKey struct{ Service, Version, Environment string }

// statusEvent is one report that advanced a record.
type statusEvent struct {
	Phase, By, Ref string
	At             time.Time
}

// statusRecord is one object's version in one environment: its phase and the
// reports that brought it there, oldest first.
type statusRecord struct {
	statusKey
	Phase  string
	Ref    string
	Events []statusEvent
}

// statusBook holds every record of the tab. The zero value is ready.
type statusBook struct{ recs map[statusKey]*statusRecord }

// advance applies one report to k's record: its event is kept, and its phase
// moves forward only (a late approval never takes a running record back).
func (b *statusBook) advance(k statusKey, e statusEvent) {
	if b.recs == nil {
		b.recs = map[statusKey]*statusRecord{}
	}
	r := b.recs[k]
	if r == nil {
		r = &statusRecord{statusKey: k}
		b.recs[k] = r
	}
	r.Events = append(r.Events, e)
	if slices.Index(statusOrder, e.Phase) >= slices.Index(statusOrder, r.Phase) {
		r.Phase = e.Phase
		if e.Ref != "" {
			r.Ref = e.Ref
		}
	}
}

// running is what each environment's workloads run, by
// "<environment>/<service>": the revision of the newest running report. Only
// running reports date a record: an approval kept after it (advance keeps
// every event) never makes an older running record look newer. Equal
// instants break on the ref, so the answer never follows map order.
func (b *statusBook) running() map[string]string {
	out, at := map[string]string{}, map[string]time.Time{}
	for k, r := range b.recs {
		if r.Phase != statusRunning || k.Environment == "" {
			continue
		}
		var last time.Time
		for _, e := range r.Events {
			if e.Phase == statusRunning && e.At.After(last) {
				last = e.At
			}
		}
		key := k.Environment + "/" + k.Service
		if t, ok := at[key]; !ok || last.After(t) || (last.Equal(t) && r.Ref > out[key]) {
			out[key], at[key] = r.Ref, last
		}
	}
	return out
}

// drop forgets every record of service's version, in every environment: a
// retired revision runs nowhere and is published nowhere.
func (b *statusBook) drop(service, version string) {
	for k := range b.recs {
		if k.Service == service && k.Version == version {
			delete(b.recs, k)
		}
	}
}

// of is the record of service's version in env, and whether there is one.
func (b *statusBook) of(service, version, env string) (statusRecord, bool) {
	r := b.recs[statusKey{service, version, env}]
	if r == nil {
		return statusRecord{}, false
	}
	return *r, true
}
