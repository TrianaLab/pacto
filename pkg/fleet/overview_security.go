package fleet

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"time"

	"github.com/trianalab/pacto/v5/pkg/semver"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// MaxOverviewAdvisories bounds OverviewSecurity.Advisories: the Security lens
// lists each one and search finds it by id or package.
const MaxOverviewAdvisories = 100

// MaxOverviewExceptions bounds OverviewSecurity.Exceptions.
const MaxOverviewExceptions = 100

// MaxOverviewCarriers bounds OverviewSecurity.Carriers.
const MaxOverviewCarriers = 500

// OverviewSecurity is what the running revisions carry: the open advisories,
// worst first, and how many running services Pacto could not judge.
type OverviewSecurity struct {
	Advisories []OverviewAdvisory  `json:"advisories" doc:"The open advisories a running revision carries, critical first, at most 100"`
	Total      int                 `json:"total" doc:"Every open advisory a running revision carries"`
	Critical   int                 `json:"critical" doc:"The open advisories of critical severity"`
	Services   int                 `json:"services" doc:"Running services with vulnerability evidence read"`
	Unknown    int                 `json:"unknown" doc:"Running services whose worst revision reads unknown (no SBOM, no fresh scan): never clean"`
	Carriers   []string            `json:"carriers" doc:"The services whose running revision carries an open advisory, by name, at most 500: the security lens lists them"`
	Exceptions []OverviewException `json:"exceptions" doc:"The signed, unexpired exceptions on the running revisions, the soonest to expire first, at most 100"`
}

// OverviewException is one exception in force on a running revision: the
// advisory it accepts, the service, when it expires, who signed it and why.
type OverviewException struct {
	ID      string    `json:"id"`
	Service string    `json:"service"`
	Version string    `json:"version,omitempty"`
	Expires time.Time `json:"expires"`
	Signer  string    `json:"signer"`
	Reason  string    `json:"reason,omitempty"`
}

// OverviewAdvisory is one open advisory: the services whose running revision
// carries it, and how many of them run it in production. Production is
// unknown (ProductionKnown false) when no such target names its environment.
type OverviewAdvisory struct {
	ID              string        `json:"id"`
	Package         string        `json:"package,omitempty" doc:"The package that carries it, as the first scan to name it reads"`
	Severity        vuln.Severity `json:"severity" enum:"critical,high,medium,low,unknown"`
	Services        int           `json:"services"`
	Production      int           `json:"production"`
	ProductionKnown bool          `json:"productionKnown"`
}

var prodEnv = regexp.MustCompile(`(?i)prod`)

var vulnSeverityRank = map[vuln.Severity]int{vuln.SeverityCritical: 0, vuln.SeverityUnknown: 1, vuln.SeverityHigh: 2, vuln.SeverityMedium: 3, vuln.SeverityLow: 4}

// securityAgg is one open advisory across the running revisions.
type securityAgg struct {
	sev        vuln.Severity
	pkg        string
	svcs, prod map[ServiceKey]bool
	envKnown   bool
}

// securityWalked is what securityWalk read off the running revisions.
type securityWalked struct {
	byID            map[string]*securityAgg
	judged, unknown map[ServiceKey]bool
	carriers        map[string]bool
	excs            map[string]OverviewException
}

// securityWalk reads the open findings and exceptions of every revision a
// target runs, of the services keep holds (nil: every one): the one walk the
// overview's security block and the security facts (SecurityRows) read.
func (q *Query) securityWalk(now time.Time, keep map[ServiceKey]bool) securityWalked {
	byID, judged, unknown, carriers := map[string]*securityAgg{}, map[ServiceKey]bool{}, map[ServiceKey]bool{}, map[string]bool{}
	excs := map[string]OverviewException{}
	for _, t := range q.snap.Targets {
		rev := q.snap.Revisions[t.ContractRevision]
		if rev == nil || rev.Security == nil || rev.evidence == nil || (keep != nil && !keep[rev.ServiceKey]) {
			continue
		}
		judged[rev.ServiceKey] = true
		if rev.Security.Status == vuln.SecurityUnknown {
			unknown[rev.ServiceKey] = true
		}
		q.addExceptions(excs, rev, now)
		for _, f := range vuln.OpenFindings(*rev.evidence, vuln.Options{Now: now}, rev.exceptions) {
			a := byID[f.ID]
			if a == nil {
				a = &securityAgg{sev: f.Severity, pkg: f.Package.Name, svcs: map[ServiceKey]bool{}, prod: map[ServiceKey]bool{}}
				byID[f.ID] = a
			}
			a.svcs[rev.ServiceKey] = true
			if sv := q.snap.Services[rev.ServiceKey]; sv != nil {
				carriers[sv.Name] = true
			}
			if t.Environment != "" {
				a.envKnown = true
				if prodEnv.MatchString(t.Environment) {
					a.prod[rev.ServiceKey] = true
				}
			}
		}
	}
	return securityWalked{byID: byID, judged: judged, unknown: unknown, carriers: carriers, excs: excs}
}

// SecurityRows are, over the running revisions of the services keep holds
// (nil: every one), the open advisories, worst first, the services that
// carry one by name, and the exceptions in force, the soonest to expire
// first: the order the security lens lists them in, so its list pages these
// rows, each with what the lens draws of it (an advisory's package, severity
// and services, an exception's version, expiry and signer), never dressed
// from the overview's bounded lists. Never bounded; judged is false when no
// running revision has evidence read.
func (q *Query) SecurityRows(now time.Time, keep map[ServiceKey]bool) (advisories []OverviewAdvisory, carriers []string, exceptions, expiring []OverviewException, judged bool) {
	w := q.securityWalk(now, keep)
	exceptions = w.exceptionsSoonestFirst()
	for _, e := range exceptions {
		if e.Expires.Sub(now) <= ExceptionExpiresSoon {
			expiring = append(expiring, e)
		}
	}
	return w.advisoriesWorstFirst(), slices.Sorted(maps.Keys(w.carriers)), exceptions, expiring, len(w.judged) > 0
}

// SecurityUnknown is, over the running revisions of the services keep holds (nil: every one), the services whose
// running revision reads unknown (no SBOM, no fresh scan), by name, sorted: the overview's Unknown, as rows (R17-01: the
// security lens counted it on the client beside the served services with no SBOM).
func (q *Query) SecurityUnknown(now time.Time, keep map[ServiceKey]bool) []string {
	w := q.securityWalk(now, keep)
	names := map[string]bool{}
	for k := range w.unknown {
		if sv := q.snap.Services[k]; sv != nil {
			names[sv.Name] = true
		}
	}
	return slices.Sorted(maps.Keys(names))
}

// advisoriesWorstFirst is the open advisories, the most severe first, then
// the one more services carry, then by ID.
func (w securityWalked) advisoriesWorstFirst() []OverviewAdvisory {
	ids := slices.SortedFunc(maps.Keys(w.byID), func(x, y string) int {
		a, b := w.byID[x], w.byID[y]
		return cmp.Or(cmp.Compare(vulnSeverityRank[a.sev], vulnSeverityRank[b.sev]), cmp.Compare(len(b.svcs), len(a.svcs)), cmp.Compare(x, y))
	})
	out := make([]OverviewAdvisory, 0, len(ids))
	for _, id := range ids {
		a := w.byID[id]
		out = append(out, OverviewAdvisory{ID: id, Package: a.pkg, Severity: a.sev, Services: len(a.svcs), Production: len(a.prod), ProductionKnown: a.envKnown})
	}
	return out
}

// exceptionsSoonestFirst is the exceptions in force, the soonest to expire
// first, then by service and advisory.
func (w securityWalked) exceptionsSoonestFirst() []OverviewException {
	return slices.SortedFunc(maps.Values(w.excs), func(x, y OverviewException) int {
		return cmp.Or(x.Expires.Compare(y.Expires), cmp.Compare(x.Service, y.Service), cmp.Compare(x.ID, y.ID))
	})
}

// ExceptionExpiresSoon is how close an exception's expiry is before it
// expires soon (the security lens's Expiring soon and the fact security.expiringSoon).
const ExceptionExpiresSoon = 7 * 24 * time.Hour

// overviewSecurity reads the open findings of every revision a target runs.
// Nil when no running revision has evidence read.
func (q *Query) overviewSecurity(now time.Time) *OverviewSecurity {
	w := q.securityWalk(now, nil)
	byID, judged, unknown, carriers := w.byID, w.judged, w.unknown, w.carriers
	if len(judged) == 0 {
		return nil
	}
	out := &OverviewSecurity{Advisories: w.advisoriesWorstFirst(), Total: len(byID), Services: len(judged), Unknown: len(unknown)}
	for _, a := range out.Advisories {
		out.Critical += b2i(a.Severity == vuln.SeverityCritical)
	}
	out.Advisories, _, _ = boundSlice(out.Advisories, MaxOverviewAdvisories)
	out.Carriers = append([]string{}, slices.Sorted(maps.Keys(carriers))...)
	out.Carriers, _, _ = boundSlice(out.Carriers, MaxOverviewCarriers)
	out.Exceptions = append([]OverviewException{}, w.exceptionsSoonestFirst()...)
	out.Exceptions, _, _ = boundSlice(out.Exceptions, MaxOverviewExceptions)
	return out
}

// addExceptions puts each signed, unexpired exception of a running revision
// in m, once per service and advisory: the newest running revision's.
func (q *Query) addExceptions(m map[string]OverviewException, rev *ContractRevision, now time.Time) {
	sv := q.snap.Services[rev.ServiceKey]
	if sv == nil {
		return
	}
	for _, e := range rev.exceptions {
		if e.Signer == "" || !now.Before(e.Until) {
			continue
		}
		// two running revisions of the service with the same exception: the newest names it, whatever order the
		// targets are read in
		k := sv.Name + "|" + e.ID
		if old, ok := m[k]; ok && cmp.Or(semver.Compare(old.Version, rev.Version), cmp.Compare(old.Version, rev.Version)) > 0 {
			continue
		}
		m[k] = OverviewException{ID: e.ID, Service: sv.Name, Version: rev.Version, Expires: e.Until, Signer: e.Signer, Reason: e.Reason}
	}
}

// EvidenceTally counts the revisions in view by their evidence state, as
// each revision's security summary reads it: no evidence is unknown (noSbom),
// never scanned.
type EvidenceTally struct {
	Revisions       int            `json:"revisions"`
	Scanned         int            `json:"scanned" doc:"Revisions whose every image has a trusted SBOM and a trusted fresh scan, or that deploy no image"`
	Unknown         int            `json:"unknown"`
	UnknownByReason map[string]int `json:"unknownByReason,omitempty" doc:"Unknown revisions by reason: noSbom, notScanned, scanTooOld, evidenceUnsigned, evidenceUnreadable, sbomTooLarge or indexIncomplete"`
}

// evidenceTally is [EvidenceTally] over every revision the viewer may see.
func (q *Query) evidenceTally() EvidenceTally {
	var out EvidenceTally
	for _, rev := range q.snap.Revisions {
		if rev.Tried() {
			continue // a preview's try is no live revision (TriedVersion)
		}
		out.Revisions++
		s := q.revisionSecurity(rev).Security
		if s.Status != vuln.SecurityUnknown {
			out.Scanned++
			continue
		}
		out.Unknown++
		if out.UnknownByReason == nil {
			out.UnknownByReason = map[string]int{}
		}
		out.UnknownByReason[s.Reason]++
	}
	return out
}
