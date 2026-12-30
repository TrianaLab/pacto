package fleet

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// ObservedConsumer is a service, or a caller no contract describes, seen
// calling a provider of an offering at runtime without declaring a use of any
// of its providers. Consumer is set on a service row; Caller on an
// uncontracted row, which may also carry Consumer: the inferred service
// behind the caller.
type ObservedConsumer struct {
	Consumer *EntityRef `json:"consumer,omitempty"`
	Caller   string     `json:"caller,omitempty" doc:"A caller no contract describes"`
	// Uncontracted marks a Caller row: it carries no time, so LastSeen and
	// Stale stay unset and the last sighting is unknown.
	Uncontracted bool      `json:"uncontracted,omitempty"`
	Provider     EntityRef `json:"provider"`
	Provenance   string    `json:"provenance" enum:"observed"`
	// LastSeen is the end of the observation window of the call.
	LastSeen *time.Time `json:"lastSeen,omitempty"`
	// Stale is set when the call was last seen more than 24h before the
	// snapshot's as-of time, or the source gave no time.
	Stale   bool     `json:"stale,omitempty"`
	Sources []string `json:"sources,omitempty"`
	// NextAction is set on an uncontracted row: declare the caller.
	NextAction *NextAction `json:"nextAction,omitempty" doc:"The next step for an uncontracted row: declare a contract for the caller"`
}

// ObservedConsumersPreview is a bounded preview of observed consumers; Total
// counts every one.
type ObservedConsumersPreview struct {
	Total     int                `json:"total"`
	Count     int                `json:"count"`
	Truncated bool               `json:"truncated"`
	Items     []ObservedConsumer `json:"items"`
}

// observedConsumers lists the visible observed callers of providers that
// declare no use of any of them (declared holds those that do), then the
// providers' uncontracted callers, sorted by provider then consumer or caller.
func (q *Query) observedConsumers(providers []*ServiceRecord, declared map[ServiceKey]bool) ObservedConsumersPreview {
	isProvider, keys := map[ServiceKey]*ServiceRecord{}, make([]ServiceKey, 0, len(providers))
	for _, p := range providers {
		isProvider[p.Key], keys = p, append(keys, p.Key)
	}
	var out []ObservedConsumer
	for rel := range q.relsAt(true, keys...) {
		p := isProvider[rel.ToService]
		if p == nil || rel.Provenance != ProvenanceObserved || rel.Hidden || declared[rel.FromService] || rel.FromService == rel.ToService {
			continue
		}
		out = append(out, ObservedConsumer{
			Consumer: new(serviceEntityRef(q.snap.Services[rel.FromService])), Provider: serviceEntityRef(p), Provenance: ProvenanceObserved,
			LastSeen: rel.LastSeen, Stale: rel.LastSeen == nil || q.observedStale(rel.LastSeen), Sources: observedSources(rel),
		})
	}
	for _, c := range q.snap.UncontractedCallers {
		if p := isProvider[c.ToService]; p != nil {
			row := ObservedConsumer{Caller: c.Caller, Uncontracted: true, Provider: serviceEntityRef(p), Provenance: ProvenanceObserved, Sources: c.Sources, NextAction: uncontractedAction(c)}
			if e := q.snap.Services[c.Entity]; e != nil {
				row.Consumer = new(serviceEntityRef(e))
			}
			out = append(out, row)
		}
	}
	slices.SortStableFunc(out, func(a, b ObservedConsumer) int {
		return cmp.Or(cmp.Compare(a.Provider.Key, b.Provider.Key), cmp.Compare(observedConsumerKey(a), observedConsumerKey(b)))
	})
	shown, total, trunc := boundSlice(out, MaxDetailPreview)
	return ObservedConsumersPreview{Total: total, Count: len(shown), Truncated: trunc, Items: shown}
}

// observedConsumerKey sorts service rows before caller rows, each by name.
func observedConsumerKey(c ObservedConsumer) string {
	if c.Uncontracted {
		return "1" + c.Caller
	}
	return "0" + c.Consumer.Key
}

// observedSources is the ids of the sources that witnessed an observed edge.
func observedSources(rel *Relationship) []string {
	if rel.Source != "" {
		return []string{rel.Source}
	}
	out := make([]string, 0, len(rel.ObservedSources))
	for _, s := range rel.ObservedSources {
		out = append(out, s.Source)
	}
	return out
}

// hiddenObservedConsumers counts the distinct hidden callers of providers,
// related or uncontracted, that are not hidden declared consumers already
// counted in OfferingDetailData.HiddenConsumers.
func (q *Query) hiddenObservedConsumers(providers []*ServiceRecord) int {
	callers, consumers := map[ServiceKey]bool{}, map[ServiceKey]bool{}
	for _, p := range providers {
		for k := range q.snap.hiddenDependents[p.Key] {
			callers[k] = true
		}
		for k := range q.snap.hiddenConsumers[p.Key] {
			consumers[k] = true
		}
	}
	n := 0
	for k := range callers {
		if !consumers[k] {
			n++
		}
	}
	return n
}

// Line renders the preview as "Also calling a provider (observed, no
// declaration): a (stale), b; N more", empty when there is none.
func (p ObservedConsumersPreview) Line() string {
	if p.Total == 0 {
		return ""
	}
	names := make([]string, 0, len(p.Items))
	for _, c := range p.Items {
		names = append(names, c.label())
	}
	s := "Also calling a provider (observed, no declaration): " + strings.Join(names, ", ")
	if p.Truncated {
		s += fmt.Sprintf("; %d more", p.Total-p.Count)
	}
	return s
}

// label names c and says what is known of its last sighting.
func (c ObservedConsumer) label() string {
	switch {
	case c.Uncontracted && c.Consumer != nil:
		return c.Consumer.Label + " (no contract, last seen unknown)"
	case c.Uncontracted:
		return c.Caller + " (no contract, last seen unknown)"
	case c.Stale:
		return c.Consumer.Label + " (stale)"
	}
	return c.Consumer.Label
}
