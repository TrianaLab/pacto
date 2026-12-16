package vuln

import "time"

// The statuses of a revision for a query, worst first.
const (
	StatusAffected           = "affected"
	StatusUnderInvestigation = "underInvestigation"
	StatusUnknown            = "unknown"
	StatusNotAffected        = "notAffected"
	StatusNotFound           = "notFound"
)

// The reasons a revision reads unknown.
const (
	ReasonNoSbom             = "noSbom"
	ReasonNotScanned         = "notScanned"
	ReasonScanTooOld         = "scanTooOld"
	ReasonEvidenceUnsigned   = "evidenceUnsigned"
	ReasonEvidenceUnreadable = "evidenceUnreadable"
	ReasonSbomTooLarge       = "sbomTooLarge"
	ReasonVersionUnreadable  = "versionUnreadable"
	ReasonIndexIncomplete    = "indexIncomplete"
)

// What took an affected finding off a revision, or accepted it.
const (
	CoveredByVEX       = "vex"
	CoveredByException = "exception"
)

// maxPackages caps the matching packages a verdict lists.
const maxPackages = 10

// Verdict is one revision's status for one query. Reason is set when Status
// is unknown. CoveredBy is vex when a trusted VEX statement takes the finding
// off (Status notAffected) and exception when a person accepted it (Status
// stays affected); Exception is then the exception that covers it.
type Verdict struct {
	Status    string     `json:"status"`
	Reason    string     `json:"reason,omitempty"`
	Packages  []Package  `json:"packages,omitempty"`
	Severity  Severity   `json:"severity,omitempty"`
	FixedIn   string     `json:"fixedIn,omitempty"`
	VEX       *Statement `json:"vex,omitempty"`
	CoveredBy string     `json:"coveredBy,omitempty"`
	Exception *Exception `json:"exception,omitempty"`
	LastScan  time.Time  `json:"lastScan,omitzero"`
	Scanner   string     `json:"scanner,omitempty"`
}

// Evaluate judges one revision's evidence against a query. Only verified
// evidence counts. notFound comes only from a trusted SBOM or a trusted,
// fresh scan: absent, unsigned, unreadable or stale evidence reads unknown
// with its reason. VEX and exceptions apply to vulnerability queries only.
func Evaluate(e Evidence, q Query, o Options, ex []Exception) Verdict {
	switch {
	case e.NoImage:
		return Verdict{Status: StatusNotFound}
	case e.Err != "":
		return Verdict{Status: StatusUnknown, Reason: e.errReason()}
	}
	var out Verdict
	for i, v := range views(e) {
		var iv Verdict
		if q.Kind == KindPackage {
			iv = evalPackage(v, q)
		} else {
			iv = evalVulnerability(v, q, o, ex)
		}
		out = worse(out, iv, i == 0)
	}
	return out
}

func evalVulnerability(v imageView, q Query, o Options, ex []Exception) Verdict {
	if why := v.scanUnknown(o); why != "" {
		return Verdict{Status: StatusUnknown, Reason: why, LastScan: v.scanTime}
	}
	out := Verdict{Status: StatusNotFound, LastScan: v.scanTime, Scanner: v.scan.Scanner}
	ids := []string{q.ID}
	for _, f := range v.scan.Findings {
		if !matchesAny(f.ID, f.Aliases, []string{q.ID}) {
			continue
		}
		out.Packages = addPackage(out.Packages, f.Package)
		out.Severity = maxSeverity(out.Severity, f.Severity)
		out.FixedIn = firstOf(out.FixedIn, f.FixedIn)
		ids = append(append(ids, f.ID), f.Aliases...)
	}
	if len(out.Packages) == 0 {
		return out
	}
	out.Status = StatusAffected
	if s := v.cover(ids); s != nil {
		out.VEX = s
		switch {
		case clears(s):
			out.Status, out.CoveredBy = StatusNotAffected, CoveredByVEX
		case s.Status == VEXUnderInvestigation:
			out.Status = StatusUnderInvestigation
		}
	}
	if out.Status == StatusAffected {
		if x := exceptionFor(ex, ids, o.Now); x != nil {
			out.CoveredBy, out.Exception = CoveredByException, x
		}
	}
	return out
}

func evalPackage(v imageView, q Query) Verdict {
	if len(v.inv) == 0 {
		return Verdict{Status: StatusUnknown, Reason: v.invReason}
	}
	out := Verdict{Status: StatusNotFound}
	unreadable := false
	for _, inv := range v.inv {
		for _, p := range inv.Packages {
			if !q.matchesPackage(p) {
				continue
			}
			ok, err := q.matchesVersion(p.Version)
			unreadable = unreadable || err != nil
			if ok {
				out.Packages = addPackage(out.Packages, p)
			}
		}
	}
	switch {
	case len(out.Packages) > 0:
		out.Status = StatusAffected
	case unreadable:
		out.Status, out.Reason = StatusUnknown, ReasonVersionUnreadable
	}
	return out
}

// statusRank orders statuses worst first.
var statusRank = map[string]int{
	StatusAffected:           0,
	StatusUnderInvestigation: 1,
	StatusUnknown:            2,
	StatusNotAffected:        3,
	StatusNotFound:           4,
}

// StatusRank orders statuses worst first: affected is 0, notFound 4.
func StatusRank(s string) int { return statusRank[s] }

// worse folds one image's verdict into the revision's: the worst status
// wins, and images sharing it pool their packages and severity.
func worse(acc, v Verdict, first bool) Verdict {
	switch {
	case first || statusRank[v.Status] < statusRank[acc.Status]:
		return v
	case v.Status == acc.Status:
		for _, p := range v.Packages {
			acc.Packages = addPackage(acc.Packages, p)
		}
		acc.Severity = maxSeverity(acc.Severity, v.Severity)
		acc.FixedIn = firstOf(acc.FixedIn, v.FixedIn)
	}
	return acc
}

func addPackage(ps []Package, p Package) []Package {
	if len(ps) >= maxPackages {
		return ps
	}
	for _, have := range ps {
		if have == p {
			return ps
		}
	}
	return append(ps, p)
}

// severityRank orders severities for display: unknown sits just below
// critical so it never hides a known critical.
var severityRank = map[Severity]int{
	SeverityCritical: 5,
	SeverityUnknown:  4,
	SeverityHigh:     3,
	SeverityMedium:   2,
	SeverityLow:      1,
}

// SeverityRank orders severities for display, highest first when sorted
// descending: critical, then unknown, then high, medium and low; 0 for none.
func SeverityRank(s Severity) int { return severityRank[s] }

func maxSeverity(a, b Severity) Severity {
	if severityRank[b] > severityRank[a] {
		return b
	}
	return a
}
