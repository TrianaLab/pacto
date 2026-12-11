package vuln

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/pkg/sbom"
)

// ErrUnknownFormat reports a document Parse cannot place.
var ErrUnknownFormat = errors.New("unrecognized vulnerability evidence format")

// Parse detects a document's format from its content and parses it. The
// result is a *Report (OSV, osv-scanner, Trivy, Grype, SARIF), a *VEX (OpenVEX,
// CycloneDX VEX) or an *Inventory (SPDX, CycloneDX SBOM). A body or a list
// over its bound is ErrTooLarge, returned with the detected format so a
// caller can tell an oversized SBOM from an oversized scan.
func Parse(body []byte) (any, Format, error) {
	if len(body) > MaxBodyBytes {
		return nil, "", ErrTooLarge
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrUnknownFormat, err)
	}
	format := detect(top)
	var (
		v   any
		err error
	)
	switch format {
	case FormatOpenVEX:
		v, err = parseOpenVEX(body)
	case FormatCycloneDXVEX:
		v, err = parseCycloneDXVEX(body)
	case FormatSARIF:
		v, err = parseSARIF(body)
	case FormatTrivy:
		v, err = parseTrivy(body)
	case FormatGrype:
		v, err = parseGrype(body)
	case FormatOSVScanner:
		v, err = parseOSVScanner(body)
	case FormatOSV:
		v, err = parseOSV(body)
	case FormatSPDX, FormatCycloneDX:
		v, err = parseInventory(body)
	default:
		return nil, "", ErrUnknownFormat
	}
	if err != nil {
		return nil, format, err
	}
	return v, format, nil
}

// detect reads the keys each format declares about itself. Keys are matched
// exactly: encoding/json would fold Trivy's Results onto osv-scanner's results.
func detect(top map[string]json.RawMessage) Format {
	switch {
	case strings.HasPrefix(str(top["@context"]), "https://openvex.dev/ns"):
		return FormatOpenVEX
	case str(top["bomFormat"]) == "CycloneDX":
		if hasAnalysis(top["vulnerabilities"]) {
			return FormatCycloneDXVEX
		}
		return FormatCycloneDX
	case str(top["spdxVersion"]) != "":
		return FormatSPDX
	case str(top["version"]) == "2.1.0" && top["runs"] != nil:
		return FormatSARIF
	case top["SchemaVersion"] != nil && top["Results"] != nil:
		return FormatTrivy
	case top["matches"] != nil && isGrype(top["descriptor"]):
		return FormatGrype
	case top["results"] != nil:
		return FormatOSVScanner
	case top["id"] != nil && top["affected"] != nil:
		return FormatOSV
	}
	return ""
}

// str reads a JSON string, "" for anything else.
func str(raw json.RawMessage) string {
	var s string
	_ = json.Unmarshal(raw, &s)
	return s
}

// hasAnalysis reports whether any CycloneDX vulnerability carries an analysis,
// which is what makes the document a VEX rather than an SBOM.
func hasAnalysis(raw json.RawMessage) bool {
	var vulns []struct {
		Analysis json.RawMessage `json:"analysis"`
	}
	_ = json.Unmarshal(raw, &vulns)
	for _, v := range vulns {
		if len(v.Analysis) > 0 && !bytes.Equal(v.Analysis, []byte("null")) {
			return true
		}
	}
	return false
}

func isGrype(raw json.RawMessage) bool {
	var d struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(raw, &d)
	return d.Name == "grype"
}

// parseInventory reads an SBOM through pkg/sbom.
func parseInventory(body []byte) (*Inventory, error) {
	doc, err := sbom.Parse("", body)
	if err != nil {
		return nil, err
	}
	return InventoryOf(doc)
}

// InventoryOf turns a parsed SBOM into an Inventory. An SBOM listing more
// than MaxPackages packages is ErrTooLarge.
func InventoryOf(doc *sbom.Document) (*Inventory, error) {
	if len(doc.Packages) > MaxPackages {
		return nil, ErrTooLarge
	}
	inv := &Inventory{Format: Format(doc.Format), Version: doc.Version, Packages: make([]Package, 0, len(doc.Packages))}
	for _, p := range doc.Packages {
		inv.Packages = append(inv.Packages, Package{Name: p.Name, Version: p.Version, PURL: p.PURL, Ecosystem: purlType(p.PURL)})
	}
	return inv, nil
}

// purlType is a package URL's type (pkg:npm/... is npm), "" for anything else.
func purlType(purl string) string {
	rest, ok := strings.CutPrefix(purl, "pkg:")
	if !ok {
		return ""
	}
	typ, _, _ := strings.Cut(rest, "/")
	return typ
}

// severityByName maps a scanner's severity name onto a band.
func severityByName(name string) Severity {
	switch strings.ToLower(name) {
	case "critical":
		return SeverityCritical
	case "high":
		return SeverityHigh
	case "medium", "moderate":
		return SeverityMedium
	case "low", "negligible":
		return SeverityLow
	}
	return SeverityUnknown
}

// severityByScore maps a CVSS score onto a band; a score Pacto cannot read
// is unknown. Pacto never computes a score from a vector.
func severityByScore(score float64) Severity {
	switch {
	case score >= 9:
		return SeverityCritical
	case score >= 7:
		return SeverityHigh
	case score >= 4:
		return SeverityMedium
	case score > 0:
		return SeverityLow
	}
	return SeverityUnknown
}

// score reads a number written as a JSON number or a JSON string.
func score(raw json.RawMessage) (float64, bool) {
	s := strings.Trim(string(raw), `"`)
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil
}

// pickID makes the CVE the id when the record or its aliases name one, and
// keeps every other id, once, as an alias.
func pickID(id string, aliases []string) (string, []string) {
	all := append([]string{id}, aliases...)
	primary := id
	for _, a := range all {
		if strings.HasPrefix(strings.ToUpper(a), "CVE-") {
			primary = a
			break
		}
	}
	var rest []string
	seen := map[string]bool{strings.ToUpper(primary): true}
	for _, a := range all {
		if k := strings.ToUpper(a); a != "" && !seen[k] {
			seen[k] = true
			rest = append(rest, a)
		}
	}
	return primary, rest
}

// parseTime reads an RFC 3339 timestamp; anything else is the zero time.
func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}

// scanner joins a tool's name and version.
func scanner(name, version string) string {
	return strings.TrimSpace(name + " " + version)
}

// addFinding appends a finding, refusing a report over MaxFindings.
func addFinding(r *Report, f Finding) error {
	if len(r.Findings) >= MaxFindings {
		return ErrTooLarge
	}
	id, aliases := pickID(f.ID, f.Aliases)
	f.ID, f.Aliases = id, aliases
	r.Findings = append(r.Findings, f)
	return nil
}

// addStatement appends a statement, refusing a document over MaxStatements.
func addStatement(v *VEX, s Statement) error {
	if len(v.Statements) >= MaxStatements {
		return ErrTooLarge
	}
	id, aliases := pickID(s.Vulnerability, s.Aliases)
	s.Vulnerability, s.Aliases = id, aliases
	v.Statements = append(v.Statements, s)
	return nil
}
