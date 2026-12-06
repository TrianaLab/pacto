package fleet

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"time"

	"github.com/trianalab/pacto/v4/pkg/vuln"
)

// MaxOverviewAdvisories bounds OverviewSecurity.Advisories.
const MaxOverviewAdvisories = 3

// MaxOverviewCarriers bounds OverviewSecurity.Carriers.
const MaxOverviewCarriers = 500

// OverviewSecurity is what the running revisions carry: the open advisories,
// worst first, and how many running services Pacto could not judge.
type OverviewSecurity struct {
	Advisories []OverviewAdvisory `json:"advisories" doc:"The open advisories a running revision carries, critical first, at most 3"`
	Total      int                `json:"total" doc:"Every open advisory a running revision carries"`
	Critical   int                `json:"critical" doc:"The open advisories of critical severity"`
	Services   int                `json:"services" doc:"Running services with vulnerability evidence read"`
	Unknown    int                `json:"unknown" doc:"Running services whose worst revision reads unknown (no SBOM, no fresh scan): never clean"`
	Carriers   []string           `json:"carriers" doc:"The services whose running revision carries an open advisory, by name, at most 500: the security lens lists them"`
}

// OverviewAdvisory is one open advisory: the services whose running revision
// carries it, and how many of them run it in production. Production is
// unknown (ProductionKnown false) when no such target names its environment.
type OverviewAdvisory struct {
	ID              string        `json:"id"`
	Severity        vuln.Severity `json:"severity" enum:"critical,high,medium,low,unknown"`
	Services        int           `json:"services"`
	Production      int           `json:"production"`
	ProductionKnown bool          `json:"productionKnown"`
}

var prodEnv = regexp.MustCompile(`(?i)prod`)

var vulnSeverityRank = map[vuln.Severity]int{vuln.SeverityCritical: 0, vuln.SeverityUnknown: 1, vuln.SeverityHigh: 2, vuln.SeverityMedium: 3, vuln.SeverityLow: 4}

// overviewSecurity reads the open findings of every revision a target runs.
// Nil when no running revision has evidence read.
func (q *Query) overviewSecurity(now time.Time) *OverviewSecurity {
	type agg struct {
		sev        vuln.Severity
		svcs, prod map[ServiceKey]bool
		envKnown   bool
	}
	byID, judged, unknown, carriers := map[string]*agg{}, map[ServiceKey]bool{}, map[ServiceKey]bool{}, map[string]bool{}
	for _, t := range q.snap.Targets {
		rev := q.snap.Revisions[t.ContractRevision]
		if rev == nil || rev.Security == nil || rev.evidence == nil {
			continue
		}
		judged[rev.ServiceKey] = true
		if rev.Security.Status == vuln.SecurityUnknown {
			unknown[rev.ServiceKey] = true
		}
		for _, f := range vuln.OpenFindings(*rev.evidence, vuln.Options{Now: now}, rev.exceptions) {
			a := byID[f.ID]
			if a == nil {
				a = &agg{sev: f.Severity, svcs: map[ServiceKey]bool{}, prod: map[ServiceKey]bool{}}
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
	if len(judged) == 0 {
		return nil
	}
	out := &OverviewSecurity{Advisories: []OverviewAdvisory{}, Total: len(byID), Services: len(judged), Unknown: len(unknown)}
	for id, a := range byID {
		out.Critical += b2i(a.sev == vuln.SeverityCritical)
		out.Advisories = append(out.Advisories, OverviewAdvisory{ID: id, Severity: a.sev, Services: len(a.svcs), Production: len(a.prod), ProductionKnown: a.envKnown})
	}
	slices.SortFunc(out.Advisories, func(x, y OverviewAdvisory) int {
		return cmp.Or(cmp.Compare(vulnSeverityRank[x.Severity], vulnSeverityRank[y.Severity]), cmp.Compare(y.Services, x.Services), cmp.Compare(x.ID, y.ID))
	})
	out.Advisories, _, _ = boundSlice(out.Advisories, MaxOverviewAdvisories)
	out.Carriers = append([]string{}, slices.Sorted(maps.Keys(carriers))...)
	out.Carriers, _, _ = boundSlice(out.Carriers, MaxOverviewCarriers)
	return out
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
	out := EvidenceTally{Revisions: len(q.snap.Revisions)}
	for _, rev := range q.snap.Revisions {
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
