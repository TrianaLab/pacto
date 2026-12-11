// Package vuln is Pacto's one model of vulnerability evidence: the findings a
// scanner reports, the VEX statements a team writes and the package
// inventories an SBOM lists. Pacto never scans: every value here comes from a
// document some other tool produced, parsed by content and bounded.
package vuln

import (
	"errors"
	"time"
)

// Severity is a finding's severity band. A scanner value Pacto cannot place
// is SeverityUnknown, which counts as at or above every threshold.
type Severity string

// The severity bands, highest first.
const (
	SeverityCritical Severity = "critical"
	SeverityHigh     Severity = "high"
	SeverityMedium   Severity = "medium"
	SeverityLow      Severity = "low"
	SeverityUnknown  Severity = "unknown"
)

// Format names the document a value was parsed from.
type Format string

// The formats Parse detects.
const (
	FormatOSV          Format = "osv"
	FormatOSVScanner   Format = "osvScanner"
	FormatTrivy        Format = "trivy"
	FormatGrype        Format = "grype"
	FormatSARIF        Format = "sarif"
	FormatOpenVEX      Format = "openvex"
	FormatCycloneDXVEX Format = "cyclonedxVex"
	FormatSPDX         Format = "spdx"
	FormatCycloneDX    Format = "cyclonedx"
)

// Bounds every parser enforces. A document over one is refused with
// ErrTooLarge; it is never truncated.
const (
	MaxBodyBytes  = 4 << 20
	MaxPackages   = 20000
	MaxFindings   = 10000
	MaxStatements = 5000
)

// ErrTooLarge reports a document over one of the bounds above.
var ErrTooLarge = errors.New("vulnerability evidence over its size bound")

// Package is one installed package.
type Package struct {
	Name      string `json:"name"`
	Version   string `json:"version,omitempty"`
	PURL      string `json:"purl,omitempty"`
	Ecosystem string `json:"ecosystem,omitempty"`
}

// Finding is one vulnerability a scanner reports on one package. ID is the
// CVE when the record or its aliases name one; Aliases keeps the other ids.
type Finding struct {
	ID       string   `json:"id"`
	Aliases  []string `json:"aliases,omitempty"`
	Package  Package  `json:"package"`
	Severity Severity `json:"severity"`
	FixedIn  string   `json:"fixedIn,omitempty"`
}

// Report is one scan result. ScannedAt is the scanner's own timestamp, zero
// when the document carries none.
type Report struct {
	Format    Format    `json:"format"`
	Scanner   string    `json:"scanner,omitempty"`
	ScannedAt time.Time `json:"scannedAt,omitzero"`
	Findings  []Finding `json:"findings"`
}

// VEXStatus is what a VEX statement says about a vulnerability.
type VEXStatus string

// The VEX statuses.
const (
	VEXNotAffected        VEXStatus = "notAffected"
	VEXAffected           VEXStatus = "affected"
	VEXFixed              VEXStatus = "fixed"
	VEXUnderInvestigation VEXStatus = "underInvestigation"
)

// Statement is one VEX statement: a vulnerability, the products it speaks
// about and its status.
type Statement struct {
	Vulnerability string    `json:"vulnerability"`
	Aliases       []string  `json:"aliases,omitempty"`
	Products      []string  `json:"products,omitempty"`
	Status        VEXStatus `json:"status"`
	Justification string    `json:"justification,omitempty"`
	Timestamp     time.Time `json:"timestamp,omitzero"`
}

// VEX is one VEX document.
type VEX struct {
	Format     Format      `json:"format"`
	Statements []Statement `json:"statements"`
}

// Inventory is the package list of one SBOM.
type Inventory struct {
	Format Format `json:"format"`
	// Version is the specification version the SBOM declares, empty when it declares none.
	Version  string    `json:"version,omitempty"`
	Packages []Package `json:"packages"`
}
