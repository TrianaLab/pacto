package fleet

import (
	"cmp"
	"slices"
)

// firstRiskItems bounds the items of one first-risks line.
const firstRiskItems = 3

// The reasons a first-risks line is unknown.
const (
	// RiskNoTraceSource: no source that can see a runtime call (traces, a
	// mesh, the node agent) is read, so zero undeclared calls means nothing.
	RiskNoTraceSource = "no trace source"
	// RiskNoDeclaredRange: no contract declares a dependency range, so no
	// version can be outside one.
	RiskNoDeclaredRange = "no declared range"
)

// RiskUnownedInferred is the code of a first-risks item that names an
// inferred service no source knows an owner for: no attention item, since
// no contract describes it.
const RiskUnownedInferred = "UNOWNED_INFERRED"

// RiskItem is one item of a first-risks line: the entity it names (what
// pacto_fleet_get {entity: true} reads) and the code of the attention item it comes
// from. pacto_fleet_get {entity: true} answers the rest.
type RiskItem struct {
	Kind EntityKind `json:"kind" enum:"service,revision,target,owner,source,domain,offering,external,repository,environment"`
	Key  string     `json:"key"`
	Code string     `json:"code" doc:"The code of the attention item the entity comes from; UNOWNED_INFERRED for an inferred service no source knows an owner for"`
}

// RiskLine is one first risk: how many attention items it holds, up to three
// of the entities they name (declared before inferred), each as a ref plus
// code, or why Pacto cannot tell.
type RiskLine struct {
	Count   int        `json:"count" doc:"How many attention items of this risk the fleet holds; 0 with unknown set means Pacto cannot tell"`
	Items   []RiskItem `json:"items,omitempty" doc:"Up to three entities the items name, declared before inferred, each its kind, key and code"`
	Unknown string     `json:"unknown,omitempty" doc:"Why Pacto cannot tell this risk, such as no trace source; unknown is never zero"`
}

// FirstRisks names the three risks a platform engineer reads first, with no
// contract written: undeclared calls, dependencies outside their range and
// services with no owner.
type FirstRisks struct {
	UndeclaredCalls RiskLine `json:"undeclaredCalls" doc:"Runtime calls no contract declares, and callers no contract describes"`
	OutOfRange      RiskLine `json:"outOfRange" doc:"Declared dependencies whose running provider version is outside the accepted range"`
	Unowned         RiskLine `json:"unowned" doc:"Services no source knows an owner for; inferred ones (a workload with no team label and no catalog owner) sort after declared ones"`
}

// firstRisks reads the three lines from the overview's attention items, so
// each count is the count of the list its entry point opens.
func (q *Query) firstRisks(items []AttentionItem) FirstRisks {
	var undeclared, outOfRange, unowned []riskRef
	for _, it := range items {
		switch {
		case it.Category == categoryUndeclared:
			ref := it.Entity
			if it.Caller != nil {
				ref = *it.Caller // the inferred caller is the risk, not the service it calls
			}
			undeclared = append(undeclared, riskRef{ref, it.Code})
		case it.Category == categoryOutOfRange:
			outOfRange = append(outOfRange, riskRef{it.Entity, it.Code})
		case it.Code == "UNOWNED_SERVICE":
			unowned = append(unowned, riskRef{it.Entity, it.Code})
		}
	}
	// An inferred service is no attention item, but with no contract written
	// the workloads are the fleet: one no source names an owner for is a risk.
	for _, s := range q.snap.Services {
		if s.Inferred() && s.OwnerProvenance != OwnerProvenanceInferred {
			unowned = append(unowned, riskRef{serviceEntityRef(s), RiskUnownedInferred})
		}
	}
	fr := FirstRisks{UndeclaredCalls: riskLine(undeclared), OutOfRange: riskLine(outOfRange), Unowned: riskLine(unowned)}
	if fr.UndeclaredCalls.Count == 0 && !q.callsObservable() {
		fr.UndeclaredCalls.Unknown = RiskNoTraceSource
	}
	if fr.OutOfRange.Count == 0 && !q.rangesDeclared() {
		fr.OutOfRange.Unknown = RiskNoDeclaredRange
	}
	return fr
}

// riskRef is an entity a first risk names, with the code it comes from.
type riskRef struct {
	EntityRef
	code string
}

// riskLine counts refs and keeps the first three distinct ones, declared
// before inferred, then by label and key (the items come from map walks).
func riskLine(refs []riskRef) RiskLine {
	l := RiskLine{Count: len(refs)}
	slices.SortFunc(refs, func(a, b riskRef) int {
		return cmp.Or(b2i(a.Declaration == DeclarationInferred)-b2i(b.Declaration == DeclarationInferred),
			cmp.Compare(a.Label, b.Label), cmp.Compare(a.Key, b.Key))
	})
	for _, r := range refs {
		if len(l.Items) == firstRiskItems {
			break
		}
		if !slices.ContainsFunc(l.Items, func(o RiskItem) bool { return o.Kind == r.Kind && o.Key == r.Key }) {
			l.Items = append(l.Items, RiskItem{Kind: r.Kind, Key: r.Key, Code: r.code})
		}
	}
	return l
}

// callsObservable reports whether any source read can see a runtime call: one
// reported a call, a detected row reads observed calls, or a trace or Mira
// source is not unavailable. The OTLP receiver and the mesh source run in
// every cluster and read available or partial with nothing to observe, so
// each counts only through its rows: the receiver's once something was sent
// or a Collector is detected, the mesh source's once a mesh is.
// ponytail: a node agent that saw no call reads as no source; a capability
// flag on the kubernetes source would tell it apart.
func (q *Query) callsObservable() bool {
	if len(q.snap.UncontractedCallers) > 0 || len(q.snap.observingSources) > 0 || q.HasObserved() {
		return true
	}
	for _, p := range q.snap.Providers {
		if p.Status != SourceUnavailable && slices.Contains(p.UsedFor, UseObservedEdges) {
			return true
		}
	}
	return slices.ContainsFunc(q.snap.Sources, func(st SourceState) bool {
		return st.Status != SourceUnavailable && slices.Contains([]string{SourceKindTraces, SourceKindMira}, st.Kind)
	})
}

// rangesDeclared reports whether any contract declares a dependency range.
func (q *Query) rangesDeclared() bool {
	return slices.ContainsFunc(q.snap.Relationships, func(r Relationship) bool {
		return r.Type == RelationshipDependency && r.Provenance == ProvenanceDeclared && r.Compatibility != ""
	})
}
