package vuln

import (
	"cmp"
	"slices"
	"time"
)

// The states of a revision's security summary.
const (
	SecurityScanned = "scanned"
	SecurityUnknown = "unknown"
)

// Counts are open vulnerabilities by severity.
type Counts struct {
	Critical int `json:"critical"`
	High     int `json:"high"`
	Medium   int `json:"medium"`
	Low      int `json:"low"`
	Unknown  int `json:"unknown"`
}

func (c *Counts) add(s Severity) {
	switch s {
	case SeverityCritical:
		c.Critical++
	case SeverityHigh:
		c.High++
	case SeverityMedium:
		c.Medium++
	case SeverityLow:
		c.Low++
	default:
		c.Unknown++
	}
}

// VEXCounts are trusted VEX statements by status.
type VEXCounts struct {
	NotAffected        int `json:"notAffected"`
	UnderInvestigation int `json:"underInvestigation"`
	Affected           int `json:"affected"`
	Fixed              int `json:"fixed"`
}

func (c *VEXCounts) add(s VEXStatus) {
	switch s {
	case VEXNotAffected:
		c.NotAffected++
	case VEXUnderInvestigation:
		c.UnderInvestigation++
	case VEXAffected:
		c.Affected++
	case VEXFixed:
		c.Fixed++
	}
}

// Summary is one revision's security state. Status is scanned only when
// every image has a trusted SBOM and a trusted, fresh scan; otherwise it is
// unknown with the first image's reason. LastScan is the oldest of the
// images' newest scans. Untrusted counts evidence that was there and not
// used.
type Summary struct {
	Packages   int    `json:"packages"`
	SBOMFormat Format `json:"sbomFormat,omitempty" enum:"spdx,cyclonedx"`
	// SBOMVersion is the specification version the SBOM of SBOMFormat declares.
	SBOMVersion string    `json:"sbomVersion,omitempty" doc:"The specification version the SBOM declares (SPDX 2.3, CycloneDX 1.5), empty when it declares none"`
	SBOMRef     string    `json:"sbomRef,omitempty" doc:"Where the SBOM is attached, as oci://<repository>@<digest>; empty for the bundle's own sbom/ file"`
	Open        Counts    `json:"open"`
	VEX         VEXCounts `json:"vex"`
	Exceptions  int       `json:"exceptions"`
	LastScan    time.Time `json:"lastScan,omitzero"`
	Scanner     string    `json:"scanner,omitempty"`
	Status      string    `json:"status" enum:"scanned,unknown"`
	Reason      string    `json:"reason,omitempty" enum:"noSbom,notScanned,scanTooOld,evidenceUnsigned,evidenceUnreadable,sbomTooLarge,indexIncomplete" doc:"Why the status is unknown"`
	Untrusted   int       `json:"untrusted" doc:"Evidence documents attached and not verified: listed, never used"`
	// Findings are the open vulnerabilities Open counts, most severe first,
	// at most MaxSummaryFindings: what a service page draws per package.
	Findings []OpenFinding `json:"findings,omitempty" doc:"The open vulnerabilities, most severe first, at most 20: the package each one is in and the version that fixes it"`
}

// MaxSummaryFindings bounds Summary.Findings.
const MaxSummaryFindings = 20

// OpenFinding is one open vulnerability of a revision and the package it is in.
type OpenFinding struct {
	ID       string   `json:"id"`
	Package  string   `json:"package"`
	Version  string   `json:"version,omitempty"`
	Severity Severity `json:"severity"`
	FixedIn  string   `json:"fixedIn,omitempty"`
}

// Summarize counts one revision's evidence. A vulnerability is counted once
// per revision: cleared by a trusted VEX it is not open, accepted by a signed
// unexpired exception it counts under Exceptions.
func Summarize(e Evidence, o Options, ex []Exception) Summary {
	s := Summary{Status: SecurityScanned, Untrusted: untrusted(e)}
	if e.NoImage {
		return s
	}
	if e.Err != "" {
		s.Status, s.Reason = SecurityUnknown, e.errReason()
	}
	seen, pkgs := map[string]bool{}, map[string]bool{}
	for _, v := range views(e) {
		s.addImage(v, o, ex, seen, pkgs)
	}
	slices.SortStableFunc(s.Findings, func(a, b OpenFinding) int {
		return cmp.Or(cmp.Compare(SeverityRank(b.Severity), SeverityRank(a.Severity)), cmp.Compare(a.ID, b.ID))
	})
	if len(s.Findings) > MaxSummaryFindings {
		s.Findings = s.Findings[:MaxSummaryFindings]
	}
	return s
}

// addImage adds one image; seen holds the findings and pkgs the packages
// already counted, so a package two images share (the bundle's own SBOM
// read for both) counts once.
func (s *Summary) addImage(v imageView, o Options, ex []Exception, seen, pkgs map[string]bool) {
	if why := v.gateUnknown(o); why != "" && s.Status == SecurityScanned {
		s.Status, s.Reason = SecurityUnknown, why
	}
	if len(v.inv) > 0 {
		for _, p := range v.inv[0].Packages {
			if k := firstOf(p.PURL, p.Name+"@"+p.Version); !pkgs[k] {
				pkgs[k], s.Packages = true, s.Packages+1
			}
		}
		if s.SBOMFormat == "" {
			s.SBOMFormat, s.SBOMVersion, s.SBOMRef = v.inv[0].Format, v.inv[0].Version, v.invRef
		}
	}
	for _, st := range v.vex {
		s.VEX.add(st.Status)
	}
	if v.scan == nil {
		return
	}
	if s.LastScan.IsZero() || v.scanTime.Before(s.LastScan) {
		s.LastScan = v.scanTime
	}
	s.Scanner = firstOf(s.Scanner, v.scan.Scanner)
	for _, f := range v.scan.Findings {
		all := append([]string{f.ID}, f.Aliases...)
		switch {
		case seen[f.ID] || clears(v.cover(all)):
			continue
		case excepted(ex, all, o.Now):
			s.Exceptions++
		default:
			s.Open.add(f.Severity)
			s.Findings = append(s.Findings, OpenFinding{ID: f.ID, Package: f.Package.Name, Version: f.Package.Version, Severity: f.Severity, FixedIn: f.FixedIn})
		}
		seen[f.ID] = true
	}
}

// untrusted counts the evidence documents not verified.
func untrusted(e Evidence) int {
	n := countUntrusted(e.Bundle)
	for _, img := range e.Images {
		n += countUntrusted(img.Inventories) + countUntrusted(img.Reports) + countUntrusted(img.VEX)
	}
	return n
}

func countUntrusted[T any](items []Item[T]) int {
	n := 0
	for _, it := range items {
		if it.Verdict != Verified {
			n++
		}
	}
	return n
}

// OpenFindings is each vulnerability open in one revision's evidence, once
// per id: the findings Summarize counts under Open (not cleared by a trusted
// VEX statement, not covered by an exception).
func OpenFindings(e Evidence, o Options, ex []Exception) []Finding {
	if e.NoImage {
		return nil
	}
	var out []Finding
	seen := map[string]bool{}
	for _, v := range views(e) {
		if v.scan == nil {
			continue
		}
		for _, f := range v.scan.Findings {
			all := append([]string{f.ID}, f.Aliases...)
			// A VEX statement clears a finding for its own image only, as in addImage.
			if seen[f.ID] || clears(v.cover(all)) {
				continue
			}
			if !excepted(ex, all, o.Now) {
				out = append(out, f)
			}
			seen[f.ID] = true
		}
	}
	return out
}
