package fleet

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// The five parts of an entity's status strip, in strip order.
const (
	PartContract     = "contract"
	PartRuntime      = "runtime"
	PartDependencies = "dependencies"
	PartHealth       = "health"
	PartReadiness    = "readiness"
)

// The states of one part. Unknown is never ok: a part Pacto cannot judge is
// unknown, whatever the other parts say.
const (
	PartOK      = "ok"
	PartWarn    = "warn"
	PartErr     = "err"
	PartUnknown = "unknown"
)

// partRank orders part states, worst highest: a confirmed contradiction,
// then a confirmed warning, then what Pacto cannot tell. A confirmed problem
// leads the strip, so a failing check is never hidden behind evidence Pacto
// lacks; unknown still outranks ok.
var partRank = map[string]int{PartOK: 0, PartUnknown: 1, PartWarn: 2, PartErr: 3}

// StatusPart is one part of an entity's status strip.
type StatusPart struct {
	Name   string     `json:"name" enum:"contract,runtime,dependencies,health,readiness"`
	State  string     `json:"state" enum:"ok,warn,err,unknown"`
	Reason string     `json:"reason" doc:"Why the part is in its state, in words"`
	Code   string     `json:"code,omitempty" doc:"The attention code of the fact behind the state, when an attention item carries the same fact"`
	Drill  *EntityRef `json:"drill,omitempty" doc:"Where the reason comes from: the revision, target or service to open"`
	Checks []string   `json:"checks,omitempty" doc:"Readiness: the ids of the checks that earn no full credit"`
	Count  int        `json:"count,omitempty" doc:"Owner, domain and offering: how many of their services are in this part's state"`
	Field  string     `json:"field,omitempty" doc:"Contract: the block and field of the first error, <configuration>.<key>, that a person's editor opens; empty when the error names no configuration"`
	// Score and MinScore are the readiness score and minimum the reason
	// names, so a reader says them from the fields, never from the reason's
	// words (R15-fields).
	Score    *int `json:"score,omitempty" doc:"Readiness: the score the contract's readiness reaches, when it declares one"`
	MinScore *int `json:"minScore,omitempty" doc:"Readiness: the minimum score the contract asks for, when it declares one"`
}

// invalidReason is the reason an invalid revision's contract part and
// attention item give: its first error, at its contract path, in the words
// the plan refuses it with (validation.InvalidAt), and the block and field
// it is about (validation.FieldOf). A revision whose errors were not kept
// says only that it is invalid.
func invalidReason(r *ContractRevision, label string) (reason, field string) {
	for _, f := range r.Validation {
		if f.Severity == finding.SeverityError {
			at := cmp.Or(f.ContractPath, "pacto.yaml")
			return validation.InvalidAt(label, at, f.Message), validation.FieldOf(r.Contract, f.ContractPath, f.Message)
		}
	}
	return "the contract " + label + " is not valid", ""
}

// EntityStatus is the one status of an entity: five parts and the reason of
// the worst. Every view, the map and the attention severity read it.
type EntityStatus struct {
	Parts  [5]StatusPart `json:"parts"`
	Worst  int           `json:"worst" doc:"The index in parts of the worst part, the first one on a tie"`
	Reason string        `json:"reason" doc:"The worst part's reason"`
	// Services tallies an owner's, a domain's or an offering's services by
	// their own worst state.
	Services *StatusTally `json:"services,omitempty" doc:"Owner, domain and offering: their services by their own worst state"`
}

// StatusTally counts services by the state of their worst part.
type StatusTally struct {
	OK      int `json:"ok"`
	Warn    int `json:"warn"`
	Err     int `json:"err"`
	Unknown int `json:"unknown"`
}

func (t *StatusTally) add(state string) {
	switch state {
	case PartOK:
		t.OK++
	case PartWarn:
		t.Warn++
	case PartErr:
		t.Err++
	default:
		t.Unknown++
	}
}

// statusScope is what one entity's strip judges: the revisions whose
// validity and dependencies count, the revision whose readiness counts and
// the targets whose compliance and health count.
type statusScope struct {
	svc     *ServiceRecord
	revs    []*ContractRevision
	current *ContractRevision
	targets []*TargetRecord
	// unlinked is set for a target whose revision Pacto cannot resolve.
	unlinked bool
}

// StatusOf is the status strip of the entity kind and key names: a service,
// a revision, a target, or an owner, a domain or an offering over their
// services. It is nil for any other kind and for a key the query does not
// hold.
func (q *Query) StatusOf(kind EntityKind, key string) *EntityStatus {
	switch kind {
	case KindService:
		if s := q.snap.Services[ServiceKey(key)]; s != nil {
			return q.serviceStrip(s)
		}
	case KindRevision:
		if r := q.snap.Revisions[RevisionKey(key)]; r != nil {
			return q.strip(q.revisionScope(r))
		}
	case KindTarget:
		if t := q.snap.Targets[TargetKey(key)]; t != nil {
			return q.strip(q.targetScope(t))
		}
	case KindOwner:
		return q.groupStrip(func(s *ServiceRecord) bool { return q.ownerClaimsOf(s).hasKey(key) })
	case KindDomain:
		return q.groupStrip(func(s *ServiceRecord) bool { return key != "" && s.BusinessDomain == key })
	case KindOffering:
		return q.groupStrip(func(s *ServiceRecord) bool { return key != "" && s.Offering == key })
	}
	return nil
}

func (q *Query) serviceStrip(s *ServiceRecord) *EntityStatus {
	sc := statusScope{svc: s, current: q.currentRevision(s)}
	for _, rk := range s.Revisions {
		sc.revs = append(sc.revs, q.snap.Revisions[rk])
	}
	for _, tk := range s.Targets {
		// A quarantined target has conflicting identity claims and never
		// drives the service (targetAggregateStatus).
		if t := q.snap.Targets[tk]; t != nil && !t.Quarantined {
			sc.targets = append(sc.targets, t)
		}
	}
	return q.strip(sc)
}

func (q *Query) revisionScope(r *ContractRevision) statusScope {
	s := q.snap.Services[r.ServiceKey]
	sc := statusScope{svc: s, revs: []*ContractRevision{r}, current: r}
	for _, tk := range s.Targets {
		if t := q.snap.Targets[tk]; t != nil && !t.Quarantined && t.ContractRevision == r.Key {
			sc.targets = append(sc.targets, t)
		}
	}
	return sc
}

func (q *Query) targetScope(t *TargetRecord) statusScope {
	sc := statusScope{svc: q.snap.Services[t.ServiceKey], targets: []*TargetRecord{t}, unlinked: true}
	if r := q.snap.Revisions[t.ContractRevision]; r != nil {
		sc.revs, sc.current, sc.unlinked = []*ContractRevision{r}, r, false
	}
	return sc
}

// strip computes the five parts of sc.
func (q *Query) strip(sc statusScope) *EntityStatus {
	st := &EntityStatus{Parts: [5]StatusPart{
		q.contractPart(sc), q.runtimePart(sc), q.dependenciesPart(sc), q.healthPart(sc), q.readinessPart(sc),
	}}
	st.Worst = worstOf(st.Parts[:])
	st.Reason = st.Parts[st.Worst].Reason
	return st
}

// worstOf is the index of the worst part, the first one on a tie.
func worstOf(parts []StatusPart) int {
	w := 0
	for i, p := range parts {
		if partRank[p.State] > partRank[parts[w].State] {
			w = i
		}
	}
	return w
}

// worse keeps the worse of two candidates for one part, a on a tie.
func worse(a, b StatusPart) StatusPart {
	if partRank[b.State] > partRank[a.State] {
		return b
	}
	return a
}

// inferredPart is the part every contract-read part takes for a service
// only an inferred contract describes: inferred never clears a gate.
func inferredPart(name string) StatusPart {
	return StatusPart{Name: name, State: PartUnknown, Reason: "only an inferred contract describes this service"}
}

// unreadPart is the part a contract-read part takes when Pacto has no
// readable contract for the scope, and false when it has one.
func unreadPart(name string, sc statusScope) (StatusPart, bool) {
	switch {
	case sc.svc.Inferred():
		return inferredPart(name), true
	case sc.unlinked:
		return StatusPart{Name: name, State: PartUnknown, Reason: "Pacto cannot tell which contract revision this target runs"}, true
	case sc.current == nil:
		return StatusPart{Name: name, State: PartUnknown, Reason: "Pacto knows no contract revision of this service"}, true
	case sc.current.Contract == nil:
		ref := revisionEntityRef(sc.current)
		return StatusPart{Name: name, State: PartUnknown, Reason: "Pacto cannot read the contract", Drill: &ref}, true
	}
	return StatusPart{}, false
}

// contractPart: a structurally invalid revision is an error (the
// INVALID_CONTRACT attention item); a readable, validated contract is ok.
func (q *Query) contractPart(sc statusScope) StatusPart {
	for _, r := range sc.revs {
		if r.validated && !r.Valid {
			ref := revisionEntityRef(r)
			reason, field := invalidReason(r, ref.Label)
			return StatusPart{Name: PartContract, State: PartErr, Code: "INVALID_CONTRACT", Drill: &ref, Reason: reason, Field: field}
		}
	}
	if p, unread := unreadPart(PartContract, sc); unread {
		return p
	}
	ref := revisionEntityRef(sc.current)
	if !sc.current.validated {
		return StatusPart{Name: PartContract, State: PartUnknown, Reason: "Pacto has not validated the contract", Drill: &ref}
	}
	return StatusPart{Name: PartContract, State: PartOK, Reason: "the contract is valid", Drill: &ref}
}

// runtimePart is the worst compliance of the scope's targets, by the rule
// of the target attention items: confirmed drift is an error, unknown or
// stale evidence is unknown.
func (q *Query) runtimePart(sc statusScope) StatusPart {
	if sc.svc.Contribution != nil {
		return StatusPart{Name: PartRuntime, State: PartUnknown, Reason: "no operational target speaks for a contributed service"}
	}
	if len(sc.targets) == 0 {
		return q.noTargets(PartRuntime, sc.svc)
	}
	p := StatusPart{Name: PartRuntime, State: PartOK, Reason: "every operational target conforms to its contract"}
	for _, t := range sc.targets {
		p = worse(p, q.targetCompliance(t))
	}
	return q.hiddenTargets(p, sc.svc)
}

// targetCompliance is one target's runtime candidate.
func (q *Query) targetCompliance(t *TargetRecord) StatusPart {
	ref := targetEntityRef(t)
	state, code, reason := PartUnknown, "", "no source evaluated the target against its contract"
	switch {
	case t.Quarantined:
		reason = "its identity claims conflict, so Pacto cannot tell what runs there"
	case t.Compliance == StatusNonCompliant:
		state, code, reason = PartErr, "NON_COMPLIANT", "the target has confirmed compliance drift against its contract"
	case t.Compliance == StatusInvalid:
		state, reason = PartErr, "the target runs an invalid contract"
	case t.Compliance == StatusUnknown:
		code, reason = q.dominantUnknown(t)
	case t.Stale:
		code, reason = "STALE_EVIDENCE", "the most recent evidence is older than the freshness window"
	case t.Compliance == StatusWarning:
		state, reason = PartWarn, "the target reports a warning"
	case t.Compliance == StatusCompliant:
		state, reason = PartOK, "the target conforms to its contract"
	}
	return StatusPart{Name: PartRuntime, State: state, Code: code, Reason: t.DisplayName() + ": " + reason, Drill: &ref}
}

// noTargets is the part of a runtime part with no target to judge.
func (q *Query) noTargets(name string, s *ServiceRecord) StatusPart {
	if q.snap.targetsHidden[s.Key] {
		return StatusPart{Name: name, State: PartUnknown, Reason: "every operational target of this service is hidden from you"}
	}
	return StatusPart{Name: name, State: PartUnknown, Reason: "published, not running yet: no operational target reports this service"}
}

// hiddenTargets turns an ok part unknown when some targets of s are hidden
// from the viewer: a hidden target may say otherwise.
func (q *Query) hiddenTargets(p StatusPart, s *ServiceRecord) StatusPart {
	if p.State == PartOK && q.snap.targetsHidden[s.Key] {
		return StatusPart{Name: p.Name, State: PartUnknown, Reason: "some operational targets of this service are hidden from you"}
	}
	return p
}

// healthPart is the worst health the scope's targets report, by the rule of
// the health attention item: a failing check is a warning, a check Pacto
// cannot read is unknown, and a contract that declares no check is unknown.
func (q *Query) healthPart(sc statusScope) StatusPart {
	if len(sc.targets) == 0 {
		return q.noTargets(PartHealth, sc.svc)
	}
	p := StatusPart{Name: PartHealth, State: PartUnknown, Reason: "the contract declares no health check"}
	judged := false
	for _, t := range sc.targets {
		state, applies := q.targetHealth(t)
		if !applies {
			continue
		}
		c := q.healthCandidate(t, state)
		if !judged {
			p, judged = c, true
			continue
		}
		p = worse(p, c)
	}
	return q.hiddenTargets(p, sc.svc)
}

// healthCandidate is the health part of one target whose check applies.
func (q *Query) healthCandidate(t *TargetRecord, state AvailabilityState) StatusPart {
	ref := targetEntityRef(t)
	switch state {
	case AvailabilityUnavailable:
		f, _ := healthFindings(t)
		return StatusPart{Name: PartHealth, State: PartWarn, Code: string(f.Code), Reason: t.DisplayName() + ": " + f.Message, Drill: &ref}
	case AvailabilityUnknown:
		return StatusPart{Name: PartHealth, State: PartUnknown, Reason: t.DisplayName() + ": Pacto cannot tell what its health check reports", Drill: &ref}
	}
	return StatusPart{Name: PartHealth, State: PartOK, Reason: "every declared health check passes on fresh evidence", Drill: &ref}
}

// dependenciesPart is the worst fit of the scope's declared dependencies,
// by the rule of the unresolved and out-of-range attention items. A range
// Pacto cannot read is unknown; an unresolved dependency is unknown, never
// ok.
func (q *Query) dependenciesPart(sc statusScope) StatusPart {
	if p, unread := unreadPart(PartDependencies, sc); unread {
		return p
	}
	p := StatusPart{Name: PartDependencies, State: PartOK, Reason: "the contract declares no dependencies"}
	declared := false
	for _, r := range sc.revs {
		for _, rel := range q.declaredDeps()[r.Key] {
			if !declared {
				p.Reason, declared = "every declared dependency resolves inside its range", true
			}
			p = worse(p, q.dependencyPart(rel, sc.svc))
		}
	}
	if p.State == PartOK && sc.svc.HiddenDependencies > 0 {
		return StatusPart{Name: PartDependencies, State: PartUnknown, Reason: "some dependencies of this service are hidden from you"}
	}
	return p
}

// dependencyPart is one declared dependency's candidate.
func (q *Query) dependencyPart(rel *Relationship, svc *ServiceRecord) StatusPart {
	ref := revisionEntityRef(q.snap.Revisions[rel.FromRevision])
	if code, reason, category, ok := q.dependencyProblem(*rel, svc); ok {
		state := PartWarn
		if category == categoryUnresolved {
			state = PartUnknown
		}
		return StatusPart{Name: PartDependencies, State: state, Code: code, Reason: reason, Drill: &ref}
	}
	if rel.RangeStatus == RangeUnknown {
		return StatusPart{Name: PartDependencies, State: PartUnknown, Reason: "the fleet has no single version of " + rel.To + " to check against the range " + rel.Compatibility, Drill: &ref}
	}
	return StatusPart{Name: PartDependencies, State: PartOK, Drill: &ref}
}

// buildDeclaredDeps indexes the declared dependency relationships by the
// revision that declares them, memoized as Query.declaredDeps; an external
// one is no fit Pacto judges.
func (q *Query) buildDeclaredDeps() map[RevisionKey][]*Relationship {
	out := map[RevisionKey][]*Relationship{}
	for i := range q.snap.Relationships {
		rel := &q.snap.Relationships[i]
		if rel.Type == RelationshipDependency && rel.Provenance == ProvenanceDeclared && !rel.External && rel.ToExternal == "" {
			out[rel.FromRevision] = append(out[rel.FromRevision], rel)
		}
	}
	return out
}

// readinessPart judges the scope's current revision against its own
// readiness minimum: an expired assessment or a score below the minimum is a
// warning, and a contract that declares no readiness is unknown.
func (q *Query) readinessPart(sc statusScope) StatusPart {
	if p, unread := unreadPart(PartReadiness, sc); unread {
		return p
	}
	return q.revisionReadiness(sc.current)
}

// revisionReadiness is r's readiness part; the readiness attention items
// are its warnings.
func (q *Query) revisionReadiness(r *ContractRevision) StatusPart {
	ref := revisionEntityRef(r)
	res := r.Readiness
	switch {
	case res == nil:
		return StatusPart{Name: PartReadiness, State: PartUnknown, Code: "MISSING_READINESS", Reason: "the contract declares no readiness", Drill: &ref}
	case res.Expired:
		return StatusPart{Name: PartReadiness, State: PartWarn, Code: codeReadinessExpired, Reason: expiredReason(res.Expires, q.snap.GeneratedAt), Drill: &ref}
	case !res.Passing:
		checks := missingChecks(res)
		reason := fmt.Sprintf("readiness scores %d, below its minimum of %d", res.Score, res.MinScore)
		if len(checks) > 0 {
			reason += "; checks without full credit: " + joinWords(checks)
		}
		return StatusPart{Name: PartReadiness, State: PartWarn, Code: codeReadinessBelow, Reason: reason, Checks: checks, Drill: &ref, Score: &res.Score, MinScore: &res.MinScore}
	}
	return StatusPart{Name: PartReadiness, State: PartOK, Reason: fmt.Sprintf("readiness scores %d, at or above its minimum of %d", res.Score, res.MinScore), Drill: &ref, Score: &res.Score, MinScore: &res.MinScore}
}

// groupStrip is the strip of the services member keeps (no inferred
// service, no golden path and no interface or adapter): each part is the worst over them, naming the
// service, with how many share that state. Nil when member keeps none.
func (q *Query) groupStrip(member func(*ServiceRecord) bool) *EntityStatus {
	var keys []ServiceKey
	for k, s := range q.snap.Services {
		if !s.Inferred() && !s.Template && s.listed() && member(s) {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	slices.Sort(keys)
	out := &EntityStatus{Services: &StatusTally{}}
	for i, k := range keys {
		s := q.snap.Services[k]
		st := q.serviceStrip(s)
		out.Services.add(st.Parts[st.Worst].State)
		for j, p := range st.Parts {
			out.Parts[j] = groupPart(out.Parts[j], p, s.Name, i == 0)
		}
	}
	out.Worst = worstOf(out.Parts[:])
	out.Reason = out.Parts[out.Worst].Reason
	return out
}

// groupPart folds one service's part p into the group's part g.
func groupPart(g, p StatusPart, name string, first bool) StatusPart {
	p.Reason = name + ": " + p.Reason
	switch {
	case first || partRank[p.State] > partRank[g.State]:
		p.Count = 1
		return p
	case p.State == g.State:
		g.Count++
	}
	return g
}

// joinWords joins words with commas and a final "and", no serial comma.
func joinWords(ws []string) string {
	switch len(ws) {
	case 0:
		return ""
	case 1:
		return ws[0]
	}
	out := ws[0]
	for _, w := range ws[1 : len(ws)-1] {
		out += ", " + w
	}
	return out + " and " + ws[len(ws)-1]
}

// itoaDays words a day count.
func itoaDays(n int) string {
	if n == 1 {
		return "1 day"
	}
	return words.Count(n, "day", "days") + ""
}
