package impact

import (
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// MaxConsumerEvidence bounds [AffectedConsumer.Evidence].
const MaxConsumerEvidence = 20

// Evidence kinds (see [Evidence.Kind]).
const (
	EvidenceObservedCall = "observed-call"
	EvidenceTarget       = "target"
	EvidenceUnreachable  = "unreachable"
	// EvidenceInferredRecord: the consumer's own inferred record names the
	// changed service as a dependency, at the file and line it was read from.
	EvidenceInferredRecord = "inferred-record"
)

// tracesFileSource names the source of an observed call read from a traces
// file, which carries no source id of its own.
const tracesFileSource = "traces file"

// Evidence is one fact behind an affected consumer, with its age.
type Evidence struct {
	Kind       string     `json:"kind" enum:"observed-call,target,unreachable,lifecycle,inferred-record" doc:"What the fact is: an observed call to the changed service, a target the consumer runs on, a finding that the consumer cannot reach the changed service, the provider's declared lifecycle or the consumer's inferred record naming the changed service. Provisioning reports are in resources"`
	Source     string     `json:"source,omitempty" doc:"Where the fact comes from: the observation source id, the traces file or the target key"`
	At         *time.Time `json:"at,omitempty" doc:"When the fact was last seen. Empty when the source records no time"`
	Stale      bool       `json:"stale,omitempty" doc:"The fact is older than 24h before the snapshot's asOf, or has no time, so it does not count as current"`
	Provenance string     `json:"provenance" enum:"declared,observed,inferred" doc:"Whether a contract declares the fact, a source observed it or Pacto inferred it from the consumer's repository"`
	Message    string     `json:"message" doc:"The fact in plain words"`
}

// staleAt reports whether evidence seen at at is older than the recent window
// before the snapshot's own time. Evidence with no time is stale.
func staleAt(snap *fleet.FleetSnapshot, at *time.Time) bool {
	return at == nil || at.Before(snap.GeneratedAt.Add(-fleet.RecentEvidenceWindow))
}

// consumerEvidence lists the facts behind the consumer key of changed: the
// targets it runs on, the observed calls to changed and the findings on its
// targets that it cannot reach changed. stale reports that any of them is
// older than the window, which makes the consumer's confidence unknown.
func consumerEvidence(snap *fleet.FleetSnapshot, edges *analysisEdges, key, changed fleet.ServiceKey, observed []resolvedObservedEdge) (out []Evidence, stale bool) {
	if s := snap.Services[key]; s != nil {
		deps := declaredDependencyNames(edges.between(key, changed))
		for _, tk := range s.Targets {
			out = append(out, targetEvidence(snap, snap.Targets[tk], tk, deps)...)
		}
	}
	for _, e := range observed {
		if e.consumer == key && e.provider == changed {
			out = append(out, observedEvidence(e))
		}
	}
	for _, e := range out {
		stale = stale || e.Stale
	}
	return boundEvidence(out), stale
}

// analysisEdges is the snapshot's relationships grouped once per analysis:
// by the service they reach and then the service they leave, and by the
// external system they reach. Every per-consumer step reads its own group, so
// no loop over consumers, revisions or sources scans the whole relationship
// list (O(V·E) at fleet scale; TestNoLoopScansTheSnapshotsRelationships).
type analysisEdges struct {
	into     map[fleet.ServiceKey]map[fleet.ServiceKey][]fleet.Relationship
	external map[fleet.ExternalKey]map[fleet.ServiceKey][]fleet.Relationship
}

// groupEdges is the one scan of an analysis over snap's relationships.
// ponytail: indexes every relationship, not only the subject's; narrow it to
// the analysis' subjects if the copy ever shows in a profile.
func groupEdges(snap *fleet.FleetSnapshot) *analysisEdges {
	e := &analysisEdges{into: map[fleet.ServiceKey]map[fleet.ServiceKey][]fleet.Relationship{},
		external: map[fleet.ExternalKey]map[fleet.ServiceKey][]fleet.Relationship{}}
	for _, r := range snap.Relationships {
		if e.into[r.ToService] == nil {
			e.into[r.ToService] = map[fleet.ServiceKey][]fleet.Relationship{}
		}
		e.into[r.ToService][r.FromService] = append(e.into[r.ToService][r.FromService], r)
		if r.ToExternal != "" {
			if e.external[r.ToExternal] == nil {
				e.external[r.ToExternal] = map[fleet.ServiceKey][]fleet.Relationship{}
			}
			e.external[r.ToExternal][r.FromService] = append(e.external[r.ToExternal][r.FromService], r)
		}
	}
	return e
}

// between is consumer's relationships to provider, in snapshot order.
func (e *analysisEdges) between(consumer, provider fleet.ServiceKey) []fleet.Relationship {
	return e.into[provider][consumer]
}

// declaredDependencyNames are the names under which the consumer's declared
// dependencies in rels (its relationships to changed) reach changed, as an
// unreachable finding names them.
func declaredDependencyNames(rels []fleet.Relationship) map[string]bool {
	out := map[string]bool{}
	for _, r := range rels {
		if r.Type == fleet.RelationshipDependency && r.Provenance == fleet.ProvenanceDeclared {
			out[r.To] = true
		}
	}
	return out
}

// targetEvidence is the target entry for one target of a consumer, followed by
// one entry per finding there that the consumer cannot reach a dependency
// named in deps.
func targetEvidence(snap *fleet.FleetSnapshot, t *fleet.TargetRecord, key fleet.TargetKey, deps map[string]bool) []Evidence {
	if t == nil {
		return []Evidence{{Kind: EvidenceTarget, Source: string(key), Stale: true, Provenance: fleet.ProvenanceObserved,
			Message: "the target is not in the snapshot"}}
	}
	stale := t.Stale || staleAt(snap, t.EvidenceAt)
	msg := "no evidence time"
	if t.EvidenceAt != nil {
		msg = "evidence " + snap.GeneratedAt.Sub(*t.EvidenceAt).Round(time.Minute).String() + " old, window 24h"
	}
	if t.Stale {
		msg += "; the source marks it stale"
	}
	out := []Evidence{{Kind: EvidenceTarget, Source: string(key), At: copyTime(t.EvidenceAt), Stale: stale, Provenance: fleet.ProvenanceObserved, Message: msg}}
	for _, f := range t.Findings {
		if f.Code == finding.CodeDependencyUnreachable && f.Subject.Kind == "dependency" && deps[f.Subject.Name] {
			out = append(out, Evidence{Kind: EvidenceUnreachable, Source: string(key), At: copyTime(t.EvidenceAt), Stale: stale,
				Provenance: fleet.ProvenanceObserved, Message: f.Message})
		}
	}
	return out
}

// observedEvidence is the entry for one observed call to the changed service.
func observedEvidence(e resolvedObservedEdge) Evidence {
	msg := "calls seen"
	if e.count > 0 {
		msg = strconv.Itoa(e.count) + " " + words.Plural(e.count, "call", "calls") + " seen"
	}
	switch {
	case e.lastSeen == nil:
		msg += ", no observation window"
	case e.stale:
		msg += ", last seen more than 24h before asOf"
	}
	return Evidence{Kind: EvidenceObservedCall, Source: e.source, At: copyTime(e.lastSeen), Stale: e.stale, Provenance: fleet.ProvenanceObserved, Message: msg}
}

// boundEvidence keeps the newest MaxConsumerEvidence entries (entries with no
// time last) and says in the last kept entry how many it dropped. Stale
// entries are the oldest, so it keeps a stale target entry and a stale entry
// when it would drop every one: what lowered the consumer's confidence stays
// visible.
func boundEvidence(ev []Evidence) []Evidence {
	newestFirst(ev)
	if len(ev) <= MaxConsumerEvidence {
		return ev
	}
	kept, dropped := ev[:MaxConsumerEvidence], ev[MaxConsumerEvidence:]
	for i, keep := range []func(Evidence) bool{
		func(e Evidence) bool { return e.Kind == EvidenceTarget && e.Stale },
		func(e Evidence) bool { return e.Stale },
	} {
		if j := slices.IndexFunc(dropped, keep); j >= 0 && !slices.ContainsFunc(kept, keep) {
			k := MaxConsumerEvidence - 1 - i
			kept[k], dropped[j] = dropped[j], kept[k]
		}
	}
	newestFirst(kept)
	note := "; " + strconv.Itoa(len(dropped)) + " older entries not shown"
	if n := countFunc(dropped, func(e Evidence) bool { return e.Stale }); n > 0 {
		note += ", " + strconv.Itoa(n) + " of them stale"
	}
	kept[MaxConsumerEvidence-1].Message += note
	return kept
}

// newestFirst sorts ev newest first, entries with no time last.
func newestFirst(ev []Evidence) {
	sort.SliceStable(ev, func(i, j int) bool {
		a, b := ev[i].At, ev[j].At
		if (a == nil) != (b == nil) {
			return a != nil
		}
		return a != nil && a.After(*b)
	})
}

// countFunc counts the entries of ev for which f holds.
func countFunc(ev []Evidence, f func(Evidence) bool) int {
	n := 0
	for _, e := range ev {
		if f(e) {
			n++
		}
	}
	return n
}

func copyTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := *t
	return &v
}
