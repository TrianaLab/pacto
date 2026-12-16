// Package sbom provides SBOM parsing and diffing for Pacto bundles.
// It supports SPDX 2.3 and CycloneDX 1.5 JSON formats.
package sbom

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

// DefaultDir is the directory inside a bundle where SBOM files are stored.
const DefaultDir = "sbom"

// Package represents a normalized software package extracted from an SBOM.
type Package struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	License  string `json:"license,omitempty"`
	Supplier string `json:"supplier,omitempty"`
	// PURL is the package URL the SBOM records (SPDX externalRefs of type
	// purl, CycloneDX purl), empty when it records none.
	PURL string `json:"purl,omitempty"`
}

// Document represents a parsed SBOM document, independent of format.
type Document struct {
	Format string `json:"format"` // "spdx" or "cyclonedx"
	// Version is the specification version the document declares (SPDX
	// spdxVersion without its "SPDX-" prefix, CycloneDX specVersion), empty
	// when it declares none.
	Version  string    `json:"version,omitempty"`
	Packages []Package `json:"packages"`
}

// ParseFromFS detects and parses an SBOM file from the bundle filesystem.
// It looks for files matching *.spdx.json or *.cdx.json inside the sbom/ directory.
// Returns nil, nil if no SBOM is found.
func ParseFromFS(fsys fs.FS) (*Document, error) {
	if fsys == nil {
		return nil, nil
	}

	entries, err := fs.ReadDir(fsys, DefaultDir)
	if err != nil {
		return nil, nil // sbom/ directory doesn't exist
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		label := suffixLabel(name)
		if label == "" {
			continue
		}
		data, err := fs.ReadFile(fsys, path.Join(DefaultDir, name))
		if err != nil {
			return nil, fmt.Errorf("reading %s file: %w", label, err)
		}
		return Parse(name, data)
	}

	return nil, nil
}

// suffixLabel names the format a file name's suffix declares, or "" when it
// declares none.
func suffixLabel(name string) string {
	switch {
	case strings.HasSuffix(name, ".spdx.json"):
		return "SPDX"
	case strings.HasSuffix(name, ".cdx.json"):
		return "CycloneDX"
	}
	return ""
}

// Parse parses one SBOM document. The name's suffix (*.spdx.json, *.cdx.json)
// picks the format; a name with neither suffix, such as a registry referrer's
// layer, is detected from the content (spdxVersion, or bomFormat CycloneDX).
func Parse(name string, data []byte) (*Document, error) {
	label := suffixLabel(name)
	if label == "" {
		label = contentLabel(data)
	}
	switch label {
	case "SPDX":
		return parseSPDX(data)
	case "CycloneDX":
		return parseCycloneDX(data)
	}
	return nil, fmt.Errorf("unrecognized SBOM format")
}

// contentLabel names the format a JSON document declares about itself.
func contentLabel(data []byte) string {
	var probe struct {
		SPDXVersion string `json:"spdxVersion"`
		BOMFormat   string `json:"bomFormat"`
	}
	if json.Unmarshal(data, &probe) != nil {
		return ""
	}
	switch {
	case probe.SPDXVersion != "":
		return "SPDX"
	case probe.BOMFormat == "CycloneDX":
		return "CycloneDX"
	}
	return ""
}

// parseSPDX parses an SPDX 2.3 JSON document into a Document.
func parseSPDX(data []byte) (*Document, error) {
	var spdx struct {
		SPDXVersion string `json:"spdxVersion"`
		Packages    []struct {
			Name             string `json:"name"`
			VersionInfo      string `json:"versionInfo"`
			Supplier         string `json:"supplier"`
			LicenseConcluded string `json:"licenseConcluded"`
			ExternalRefs     []struct {
				ReferenceType    string `json:"referenceType"`
				ReferenceLocator string `json:"referenceLocator"`
			} `json:"externalRefs"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(data, &spdx); err != nil {
		return nil, fmt.Errorf("parsing SPDX JSON: %w", err)
	}

	packages := make([]Package, 0, len(spdx.Packages))
	for _, p := range spdx.Packages {
		pkg := Package{
			Name:     p.Name,
			Version:  p.VersionInfo,
			License:  p.LicenseConcluded,
			Supplier: normalizeSPDXSupplier(p.Supplier),
		}
		for _, ref := range p.ExternalRefs {
			if ref.ReferenceType == "purl" {
				pkg.PURL = ref.ReferenceLocator
				break
			}
		}
		packages = append(packages, pkg)
	}

	return &Document{Format: "spdx", Version: strings.TrimPrefix(spdx.SPDXVersion, "SPDX-"), Packages: packages}, nil
}

// normalizeSPDXSupplier strips the "Organization: " or "Person: " prefix
// from SPDX supplier strings.
func normalizeSPDXSupplier(s string) string {
	if idx := strings.Index(s, ": "); idx >= 0 {
		return s[idx+2:]
	}
	return s
}

// parseCycloneDX parses a CycloneDX 1.5 JSON document into a Document.
func parseCycloneDX(data []byte) (*Document, error) {
	var cdx struct {
		SpecVersion string         `json:"specVersion"`
		Components  []cdxComponent `json:"components"`
	}
	if err := json.Unmarshal(data, &cdx); err != nil {
		return nil, fmt.Errorf("parsing CycloneDX JSON: %w", err)
	}

	packages := make([]Package, 0, len(cdx.Components))
	for _, c := range cdx.Components {
		pkg := Package{
			Name:    c.Name,
			Version: c.Version,
			PURL:    c.PURL,
		}
		if c.Supplier != nil {
			pkg.Supplier = c.Supplier.Name
		}
		pkg.License = flattenCDXLicenses(c.Licenses)
		packages = append(packages, pkg)
	}

	return &Document{Format: "cyclonedx", Version: cdx.SpecVersion, Packages: packages}, nil
}

type cdxComponent struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	PURL     string `json:"purl"`
	Supplier *struct {
		Name string `json:"name"`
	} `json:"supplier"`
	Licenses []cdxLicenseEntry `json:"licenses"`
}

type cdxLicenseEntry struct {
	License *struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"license"`
	Expression string `json:"expression"`
}

func flattenCDXLicenses(licenses []cdxLicenseEntry) string {
	var parts []string
	for _, lc := range licenses {
		if lc.Expression != "" {
			parts = append(parts, lc.Expression)
		} else if lc.License != nil {
			if lc.License.ID != "" {
				parts = append(parts, lc.License.ID)
			} else if lc.License.Name != "" {
				parts = append(parts, lc.License.Name)
			}
		}
	}
	return strings.Join(parts, " AND ")
}
