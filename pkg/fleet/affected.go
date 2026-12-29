package fleet

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// affectedStatuses are the statuses an AffectedQuery filters on.
var affectedStatuses = []string{vuln.StatusAffected, vuln.StatusUnderInvestigation, vuln.StatusUnknown, vuln.StatusNotAffected, vuln.StatusNotFound}

// Bounds on one AffectedItem's lists.
const (
	MaxAffectedRunsIn    = 10
	MaxAffectedConsumers = 10
	// MaxAffectedDependents bounds AffectedSummary.Dependents.
	MaxAffectedDependents = 50
)

// AffectedQuery asks which revisions a vulnerability or a package range
// affects. Query is a vulnerability id (CVE-..., GHSA-...) or package@range
// (a name or a pkg: purl, with a semver range or =<exact version>). Status
// keeps only the items with one of these statuses; Running keeps only the
// revisions a target runs. MaxScanAge is how old a scan may be before it
// reads scanTooOld; zero is vuln.DefaultMaxScanAge. Each surface passes the
// caller's value, else the installation's (InstallationScanMaxAge). Offset and Limit page
// the items; a zero Limit reads every item. A surface's cursor digests the
// query with Offset and Limit zero, so every surface pages the same list.
type AffectedQuery struct {
	Query      string
	Status     []string
	Running    bool
	MaxScanAge time.Duration
	Offset     int
	Limit      int
}

// AffectedAnswer answers an [AffectedQuery] over every revision the viewer
// may see. Completeness is partial when the snapshot is: a revision Pacto
// could not read may be affected. Unknown items are explicit rows, so
// nothing reads clear while Summary.Unknown is above zero.
type AffectedAnswer struct {
	Query        string          `json:"query"`
	Kind         string          `json:"kind" enum:"vulnerability,package"`
	AsOf         time.Time       `json:"asOf"`
	Completeness Completeness    `json:"completeness" enum:"complete,partial"`
	Summary      AffectedSummary `json:"summary"`
	Total        int             `json:"total" doc:"The items the status filter keeps, over every page"`
	MaxScanAge   string          `json:"maxScanAge" doc:"The scan age applied, a Go duration: the query's, else the installation's vulnerabilities.scanMaxAge, else 168h"`
	Items        []AffectedItem  `json:"items"`
	// GatesUnread is why each item's Gates are absent (R15-fields): the
	// surface could not read the Stages' vulnerability gates.
	GatesUnread string `json:"gatesUnread,omitempty" doc:"Why no item names its vulnerability gates: the Stages or the installation's vulnerability settings could not be read; absent when they were read"`
	NextOffset  *int   `json:"-"`
}

// AffectedSummary counts the revisions in scope by status (before the
// status filter, so a filtered answer still says how many read unknown) and,
// over the affected and under-investigation ones, the distinct services,
// owners and consumers: the blast radius.
type AffectedSummary struct {
	Affected           int            `json:"affected"`
	NotAffected        int            `json:"notAffected"`
	UnderInvestigation int            `json:"underInvestigation"`
	NotFound           int            `json:"notFound"`
	Unknown            int            `json:"unknown"`
	UnknownByReason    map[string]int `json:"unknownByReason,omitempty"`
	Services           int            `json:"services"`
	Owners             int            `json:"owners"`
	Consumers          int            `json:"consumers"`
	// Dependents are the consumers Consumers counts, each once by service
	// key, at most MaxAffectedDependents: the list a "who depends" figure
	// draws, so its count and its drawing are one query.
	Dependents []AffectedConsumer `json:"dependents" doc:"The distinct services that depend on an affected or under-investigation revision, by key, at most 50: the services consumers counts"`
	// MissingSBOM is the distinct services with a revision in scope that
	// reads unknown for want of an SBOM: the services whose exposure no scan
	// can tell (the sbom.missing figure).
	MissingSBOM int `json:"missingSbom" doc:"The distinct services with a revision unknown for want of an SBOM"`
}

// AffectedItem is one revision's verdict, where it runs, its owner and the
// services that depend on it.
type AffectedItem struct {
	Service     string             `json:"service"`
	ServiceKey  ServiceKey         `json:"serviceKey"`
	Revision    AffectedRevision   `json:"revision"`
	Status      string             `json:"status" enum:"affected,underInvestigation,unknown,notAffected,notFound"`
	Reason      string             `json:"reason,omitempty" enum:"noSbom,notScanned,scanTooOld,evidenceUnsigned,evidenceUnreadable,sbomTooLarge,versionUnreadable" doc:"Why the status is unknown"`
	Packages    []vuln.Package     `json:"packages,omitempty" doc:"The matching packages, at most 10"`
	Severity    vuln.Severity      `json:"severity,omitempty" enum:"critical,high,medium,low,unknown"`
	FixedIn     string             `json:"fixedIn,omitempty"`
	VEX         *AffectedVEX       `json:"vex,omitempty" doc:"The trusted VEX statement that speaks about the finding"`
	CoveredBy   string             `json:"coveredBy,omitempty" enum:"vex,exception" doc:"vex when a trusted VEX statement takes the finding off (status notAffected); exception when a person accepted it (status stays affected)"`
	Exception   *AffectedException `json:"exception,omitempty" doc:"The exception that covers the finding when coveredBy is exception"`
	RunsIn      []AffectedTarget   `json:"runsIn"`
	RunsInTotal int                `json:"runsInTotal"`
	Production  bool               `json:"production,omitempty" doc:"A target that runs the revision is in production by its environment's name (ProductionEnvironment, the one production predicate), over every target, not only those runsIn lists; absent when none is"`
	Owner       string             `json:"owner,omitempty"`
	Consumers   AffectedConsumers  `json:"consumers"`
	LastScan    time.Time          `json:"lastScan,omitzero"`
	Scanner     string             `json:"scanner,omitempty"`
	// Gates are the promotion gate's own verdicts (R15-fields): set by
	// delivery.AffectedGates.Judge, never by Affected.
	Gates []AffectedGate `json:"gates,omitempty" doc:"What pacto.vulnerabilities says of the revision on each Stage of its service that runs it (its gates.vulnerabilities, or a vulnerability gate block on the platform map's step into it), once per environment: the verdict a promote there gets now, the worst when both run"`

	rev       *ContractRevision
	consumers []ServiceKey
}

// AffectedRevision names the revision of an [AffectedItem].
type AffectedRevision struct {
	Key     RevisionKey `json:"key"`
	Version string      `json:"version,omitempty"`
	Digest  string      `json:"digest,omitempty"`
}

// AffectedVEX is the VEX statement of an [AffectedItem].
type AffectedVEX struct {
	Status        vuln.VEXStatus `json:"status" enum:"notAffected,affected,fixed,underInvestigation"`
	Justification string         `json:"justification,omitempty"`
}

// AffectedException is the exception of an [AffectedItem]: the id it
// names, the last day it covers (YYYY-MM-DD, UTC), the person who signed it
// and why.
type AffectedException struct {
	ID     string `json:"id"`
	Until  string `json:"until" doc:"The last day the exception covers, YYYY-MM-DD"`
	Signer string `json:"signer"`
	Reason string `json:"reason,omitempty"`
}

// AffectedTarget is one place an affected revision runs.
type AffectedTarget struct {
	Target      TargetKey `json:"target"`
	Environment string    `json:"environment,omitempty"`
	Cluster     string    `json:"cluster,omitempty"`
}

// AffectedGate is what the vulnerability gate into one environment says of
// an [AffectedItem]'s revision: the result, its refusal catalog code, the
// gate's message and the limits it applied.
type AffectedGate struct {
	Environment string `json:"environment"`
	Production  bool   `json:"production,omitempty" doc:"The environment is production by its name (ProductionEnvironment); absent when it is not"`
	Result      string `json:"result" enum:"Pass,Fail,Unknown"`
	Code        string `json:"code,omitempty" enum:"VulnerabilityBlocksPromotion,VulnerabilityUnknown,ScanTooOld,EvidenceUnsigned" doc:"The refusal catalog code of a Fail or an Unknown"`
	Message     string `json:"message" doc:"What the gate says, in words"`
	MinSeverity string `json:"minSeverity" doc:"The lowest severity that refuses: the installation's, or the Stage's where stricter"`
	MaxScanAge  string `json:"maxScanAge" doc:"How old a scan may be: the installation's, or the Stage's where stricter"`
}

// Evidence is the signed evidence and the exceptions read for the item's
// revision: what the promotion gate judges.
func (it AffectedItem) Evidence() (vuln.Evidence, []vuln.Exception) {
	return revisionEvidence(it.rev), it.rev.exceptions
}

// Contract is the item's revision's contract, nil when it was not read:
// the ladder a promote of it follows is the one its service names.
func (it AffectedItem) Contract() *contract.Contract {
	if it.rev == nil {
		return nil
	}
	return it.rev.Contract
}

// AffectedConsumers are the services that declare a dependency on the
// revision's service, at most MaxAffectedConsumers of Total.
type AffectedConsumers struct {
	Total int                `json:"total"`
	Items []AffectedConsumer `json:"items"`
}

// AffectedConsumer is one consumer and its owner.
type AffectedConsumer struct {
	Service ServiceKey `json:"service"`
	Owner   string     `json:"owner,omitempty"`
	Via     string     `json:"via,omitempty" doc:"On a dependent: the first affected service, by name, it depends on"`
}

// Affected judges every revision the viewer may see against aq, sorted by
// status (affected, underInvestigation, unknown, notAffected, notFound),
// running first, then severity, service and newest revision. A malformed
// query, status or scan age is an [InvalidQueryError].
func (q *Query) Affected(aq AffectedQuery) (AffectedAnswer, error) {
	vq, err := vuln.ParseQuery(aq.Query)
	if err != nil {
		return AffectedAnswer{}, &InvalidQueryError{Field: "query", Value: aq.Query, Reason: err.Error()}
	}
	if err := validatePaging(aq.Limit, aq.Offset); err != nil {
		return AffectedAnswer{}, err
	}
	if aq.MaxScanAge < 0 {
		return AffectedAnswer{}, &InvalidQueryError{Field: "maxScanAge", Value: aq.MaxScanAge.String(), Reason: "must not be negative"}
	}
	for _, st := range aq.Status {
		if !slices.Contains(affectedStatuses, st) {
			return AffectedAnswer{}, &InvalidQueryError{Field: "status", Value: st, Reason: "want affected, underInvestigation, unknown, notAffected or notFound"}
		}
	}
	items := q.affectedItems(aq, vq)
	out := AffectedAnswer{
		Query: strings.TrimSpace(aq.Query), Kind: vq.Kind, AsOf: q.snap.GeneratedAt,
		Completeness: CompletenessComplete, Summary: q.affectedSummary(items), Items: []AffectedItem{},
		MaxScanAge: vuln.DurationText(cmp.Or(aq.MaxScanAge, vuln.DefaultMaxScanAge)),
	}
	if q.snap.Completeness != CompletenessComplete {
		out.Completeness = CompletenessPartial
	}
	for _, it := range items {
		if len(aq.Status) == 0 || slices.Contains(aq.Status, it.Status) {
			out.Items = append(out.Items, it)
		}
	}
	out.Total = len(out.Items)
	out.Items = out.Items[min(aq.Offset, out.Total):]
	if aq.Limit > 0 && len(out.Items) > aq.Limit {
		out.Items = out.Items[:aq.Limit]
		next := aq.Offset + aq.Limit
		out.NextOffset = &next
	}
	return out, nil
}

// affectedMemo is the question Affected last judged and its sorted items.
type affectedMemo struct {
	key   string
	items []AffectedItem
}

// affectedItems judges every revision (only those a target runs when
// aq.Running) against vq, sorted. A budgeted read pages one answer by
// asking again at smaller pages, so the last question's items are kept and
// read again while the question is the same.
//
// ponytail: one remembered question per query; a small LRU if agents
// interleave affected questions on one snapshot.
func (q *Query) affectedItems(aq AffectedQuery, vq vuln.Query) []AffectedItem {
	key := strings.Join([]string{strings.TrimSpace(aq.Query), aq.MaxScanAge.String(), strconv.FormatBool(aq.Running)}, "\x00")
	if q.affected != nil {
		if m := q.affected.Load(); m != nil && m.key == key {
			return m.items
		}
	}
	o := vuln.Options{Now: q.snap.GeneratedAt, MaxScanAge: aq.MaxScanAge}
	running := q.runningByRevision()
	var items []AffectedItem
	for _, rev := range q.snap.Revisions {
		if ts := running[rev.Key]; !rev.Tried() && (!aq.Running || len(ts) > 0) { // a preview's try is affected nowhere live
			items = append(items, q.affectedItem(rev, ts, vq, o))
		}
	}
	sortAffected(items)
	if q.affected != nil {
		q.affected.Store(&affectedMemo{key: key, items: items})
	}
	return items
}

// runningByRevision lists the targets linked to each revision, by key.
func (q *Query) runningByRevision() map[RevisionKey][]*TargetRecord {
	out := map[RevisionKey][]*TargetRecord{}
	for _, t := range q.snap.Targets {
		if t.ContractRevision != "" {
			out[t.ContractRevision] = append(out[t.ContractRevision], t)
		}
	}
	return out
}

func (q *Query) affectedItem(rev *ContractRevision, targets []*TargetRecord, vq vuln.Query, o vuln.Options) AffectedItem {
	v := vuln.Evaluate(revisionEvidence(rev), vq, o, rev.exceptions)
	it := AffectedItem{
		Service: rev.Service, ServiceKey: rev.ServiceKey,
		Revision: AffectedRevision{Key: rev.Key, Version: rev.Version, Digest: rev.Digest},
		Status:   v.Status, Reason: v.Reason, Packages: v.Packages, Severity: v.Severity, FixedIn: v.FixedIn,
		CoveredBy: v.CoveredBy, LastScan: v.LastScan, Scanner: v.Scanner,
		Owner: q.serviceOwner(rev.ServiceKey), rev: rev, consumers: q.snap.reverseDeps[rev.ServiceKey],
	}
	if x := v.Exception; x != nil {
		it.Exception = &AffectedException{ID: x.ID, Until: x.Until.AddDate(0, 0, -1).Format(time.DateOnly), Signer: x.Signer, Reason: x.Reason}
	}
	if v.VEX != nil {
		it.VEX = &AffectedVEX{Status: v.VEX.Status, Justification: v.VEX.Justification}
	}
	runs := make([]AffectedTarget, 0, len(targets))
	for _, t := range targets {
		runs = append(runs, AffectedTarget{Target: t.Key, Environment: t.Environment, Cluster: t.Cluster})
		it.Production = it.Production || ProductionEnvironment(t.Environment, nil)
	}
	slices.SortFunc(runs, func(a, b AffectedTarget) int { return cmp.Compare(a.Target, b.Target) })
	it.RunsIn, it.RunsInTotal, _ = boundSlice(runs, MaxAffectedRunsIn)
	cons := make([]AffectedConsumer, 0, len(it.consumers))
	for _, k := range it.consumers {
		cons = append(cons, AffectedConsumer{Service: k, Owner: q.serviceOwner(k)})
	}
	it.Consumers.Items, it.Consumers.Total, _ = boundSlice(cons, MaxAffectedConsumers)
	return it
}

func (q *Query) serviceOwner(k ServiceKey) string {
	if s := q.snap.Services[k]; s != nil {
		return s.Owner.KeyString()
	}
	return ""
}

// sortAffected orders items by compareAffected. Each service's revisions are
// ranked newest first once, so the sort's last tie-break compares two ranks
// and never parses a version: a fleet of thousands of revisions sorts in
// milliseconds.
func sortAffected(items []AffectedItem) {
	by := map[ServiceKey][]*ContractRevision{}
	for _, it := range items {
		by[it.ServiceKey] = append(by[it.ServiceKey], it.rev)
	}
	newest := make(map[*ContractRevision]int, len(items))
	for _, revs := range by {
		slices.SortFunc(revs, newerRevisionFirst)
		for i, r := range revs {
			newest[r] = i
		}
	}
	slices.SortFunc(items, func(a, b AffectedItem) int {
		return cmp.Or(compareAffected(a, b), cmp.Compare(newest[a.rev], newest[b.rev]))
	})
}

// compareAffected orders two items by everything but their revision: two
// revisions of one service compare equal (sortAffected ranks them).
func compareAffected(a, b AffectedItem) int {
	return cmp.Or(
		cmp.Compare(vuln.StatusRank(a.Status), vuln.StatusRank(b.Status)),
		cmp.Compare(min(b.RunsInTotal, 1), min(a.RunsInTotal, 1)),
		cmp.Compare(vuln.SeverityRank(b.Severity), vuln.SeverityRank(a.Severity)),
		cmp.Compare(a.Service, b.Service),
		cmp.Compare(a.ServiceKey, b.ServiceKey),
	)
}

// newerRevisionFirst orders two distinct revisions of one service newest first.
func newerRevisionFirst(a, b *ContractRevision) int {
	if LessRevisionChrono(b, a) {
		return -1
	}
	return 1
}

func (q *Query) affectedSummary(items []AffectedItem) AffectedSummary {
	var s AffectedSummary
	services, owners, consumers, noSBOM := map[ServiceKey]bool{}, map[string]bool{}, map[ServiceKey]string{}, map[ServiceKey]bool{}
	for _, it := range items {
		switch it.Status {
		case vuln.StatusAffected:
			s.Affected++
		case vuln.StatusUnderInvestigation:
			s.UnderInvestigation++
		case vuln.StatusNotAffected:
			s.NotAffected++
			continue
		case vuln.StatusNotFound:
			s.NotFound++
			continue
		default:
			s.Unknown++
			if s.UnknownByReason == nil {
				s.UnknownByReason = map[string]int{}
			}
			s.UnknownByReason[it.Reason]++
			if it.Reason == vuln.ReasonNoSbom {
				noSBOM[it.ServiceKey] = true
			}
			continue
		}
		services[it.ServiceKey] = true
		if it.Owner != "" {
			owners[it.Owner] = true
		}
		for _, c := range it.consumers {
			if _, seen := consumers[c]; !seen {
				consumers[c] = it.Service
			}
		}
	}
	s.Services, s.Owners, s.Consumers, s.MissingSBOM = len(services), len(owners), len(consumers), len(noSBOM)
	s.Dependents = []AffectedConsumer{}
	for _, k := range slices.Sorted(maps.Keys(consumers))[:min(len(consumers), MaxAffectedDependents)] {
		s.Dependents = append(s.Dependents, AffectedConsumer{Service: k, Owner: q.serviceOwner(k), Via: consumers[k]})
	}
	return s
}

// AffectedDependents is every service that depends on a revision aq affects
// or that is under investigation, each once, sorted by key: the full set
// AffectedSummary.Consumers counts and Dependents pages at
// MaxAffectedDependents.
func (q *Query) AffectedDependents(aq AffectedQuery) ([]ServiceKey, error) {
	aq.Offset, aq.Limit = 0, 0 // every item
	a, err := q.Affected(aq)
	if err != nil {
		return nil, err
	}
	seen := map[ServiceKey]bool{}
	for _, it := range a.Items {
		if it.Status != vuln.StatusAffected && it.Status != vuln.StatusUnderInvestigation {
			continue
		}
		for _, c := range it.consumers {
			seen[c] = true
		}
	}
	return slices.Sorted(maps.Keys(seen)), nil
}

// ExceptionCovers is the one scope of a vulnerability exception on service
// over items, one advisory's affected revisions: the versions the advisory
// finds affected (status affected: neither cleared by a trusted VEX
// statement, still under investigation, unknown nor not found), sorted and
// each once. With withdraw it is the versions an exception covers now. A
// planner sets it as the plan's Covers, so the review, the record and the
// Audit log name the same revisions (R16-09).
func ExceptionCovers(items []AffectedItem, service string, withdraw bool) []string {
	var out []string
	for _, it := range items {
		if it.Service != service || it.Revision.Version == "" {
			continue
		}
		if withdraw && it.Exception != nil || !withdraw && it.Status == vuln.StatusAffected {
			out = append(out, it.Revision.Version)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
