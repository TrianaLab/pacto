package main

import (
	"time"

	"github.com/trianalab/pacto/v4/examples/demo/orgfleet"
	"github.com/trianalab/pacto/v4/pkg/vuln"
)

// The demo's vulnerability evidence, the advisories the approved mockup draws:
// CVE-2026-48213 (critical, jsonkit < 1.9.4) and CVE-2026-39120 (high,
// httpkit >= 2.0.0 < 2.4.2). Each is a signed SBOM, a signed scan and, where
// the owner says so, a VEX statement attached to a generated service's image.
// The generated contracts are built in process, so no published demo bundle
// changes. Together they answer each status:
//   - payments-reconciler's revisions up to production carry jsonkit 1.9.1:
//     affected, critical; its next revision carries 1.9.4 and is fixed;
//   - payments-ledger carries jsonkit 1.9.1 too, but its owner's VEX
//     statement says the vulnerable code never runs: not affected;
//   - payments-batch carries httpkit 2.3.0: affected, high;
//   - payments-worker's image ships no SBOM and no scan: unknown
//     (noSbom), never safe.
var (
	vulnJSONKit      = vuln.Package{Name: "jsonkit", Version: "1.9.1", PURL: "pkg:golang/github.com/jsonkit/jsonkit@1.9.1", Ecosystem: "golang"}
	vulnJSONKitFixed = vuln.Package{Name: "jsonkit", Version: "1.9.4", PURL: "pkg:golang/github.com/jsonkit/jsonkit@1.9.4", Ecosystem: "golang"}
	vulnHTTPKit      = vuln.Package{Name: "httpkit", Version: "2.3.0", PURL: "pkg:golang/github.com/httpkit/httpkit@2.3.0", Ecosystem: "golang"}
	vulnCVE48213     = vuln.Finding{ID: "CVE-2026-48213", Aliases: []string{"GHSA-7q4x-2m9c-jv3p"}, Package: vulnJSONKit, Severity: vuln.SeverityCritical, FixedIn: "1.9.4"}
	vulnCVE39120     = vuln.Finding{ID: "CVE-2026-39120", Aliases: []string{"GHSA-3f8w-qq2r-x5hm"}, Package: vulnHTTPKit, Severity: vuln.SeverityHigh, FixedIn: "2.4.2"}
)

// vulnGated are the services orgEvidence answers for: their production Stages declare the vulnerability gate.
var vulnGated = map[string]bool{orgShowcase: true, "payments-ledger": true, "payments-batch": true, "payments-worker": true}

// orgEvidence is the vulnerability evidence of service s's revision m minors
// past production (m < 0 before it), or nil when the demo reads none for it.
func orgEvidence(s orgfleet.Service, version string, m int) *vuln.Evidence {
	scanned := demoNow().Add(-time.Duration(3+s.I%5) * time.Hour)
	switch s.Name {
	case orgShowcase:
		if version == orgfleet.HeldMajor || m > 0 {
			return demoImageEvidence(s.Name, version, scanned, []vuln.Package{vulnJSONKitFixed, vulnHTTPKit}, nil, nil)
		}
		return demoImageEvidence(s.Name, version, scanned, []vuln.Package{vulnJSONKit}, []vuln.Finding{vulnCVE48213}, nil)
	case "payments-ledger":
		return demoImageEvidence(s.Name, version, scanned, []vuln.Package{vulnJSONKit}, []vuln.Finding{vulnCVE48213},
			[]vuln.Statement{{Vulnerability: vulnCVE48213.ID, Status: vuln.VEXNotAffected, Justification: "vulnerable_code_not_in_execute_path"}})
	case "payments-batch":
		return demoImageEvidence(s.Name, version, scanned, []vuln.Package{vulnHTTPKit}, []vuln.Finding{vulnCVE39120}, nil)
	case "payments-worker":
		// an image with nothing attached: no SBOM, so no scan can be read either
		return &vuln.Evidence{Images: []vuln.Image{{Repository: "ghcr.io/acme/" + s.Name, Digest: orgDigest("image", s.Name, version)}}}
	}
	return nil
}

// demoImageEvidence is one image of service name at version: a verified SBOM
// of pkgs, a verified Grype scan at scanned reporting findings and, when
// statements are given, a verified OpenVEX document.
func demoImageEvidence(name, version string, scanned time.Time, pkgs []vuln.Package, findings []vuln.Finding, statements []vuln.Statement) *vuln.Evidence {
	repo := "ghcr.io/acme/" + name
	digest := orgDigest("image", name, version)
	img := vuln.Image{Repository: repo, Digest: digest,
		Inventories: []vuln.Item[vuln.Inventory]{{Digest: orgDigest("sbom", name, version), Time: scanned, Verdict: vuln.Verified, Value: vuln.Inventory{Format: vuln.FormatSPDX, Packages: pkgs}}},
		Reports:     []vuln.Item[vuln.Report]{{Digest: orgDigest("scan", name, version), Time: scanned, Verdict: vuln.Verified, Value: vuln.Report{Format: vuln.FormatGrype, Scanner: "grype 0.84.0", ScannedAt: scanned, Findings: findings}}},
	}
	if len(statements) > 0 {
		for i := range statements {
			statements[i].Products, statements[i].Timestamp = []string{repo + "@" + digest}, scanned
		}
		img.VEX = []vuln.Item[vuln.VEX]{{Digest: orgDigest("vex", name, version), Time: scanned, Verdict: vuln.Verified, Value: vuln.VEX{Format: vuln.FormatOpenVEX, Statements: statements}}}
	}
	return &vuln.Evidence{Images: []vuln.Image{img}}
}
