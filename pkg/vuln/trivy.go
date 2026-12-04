package vuln

import "encoding/json"

// trivyDoc is the part of Trivy's JSON report Pacto reads.
type trivyDoc struct {
	CreatedAt string `json:"CreatedAt"`
	Trivy     struct {
		Version string `json:"Version"`
	} `json:"Trivy"`
	Results []struct {
		Type            string `json:"Type"`
		Vulnerabilities []struct {
			VulnerabilityID  string   `json:"VulnerabilityID"`
			VendorIDs        []string `json:"VendorIDs"`
			PkgName          string   `json:"PkgName"`
			InstalledVersion string   `json:"InstalledVersion"`
			FixedVersion     string   `json:"FixedVersion"`
			Severity         string   `json:"Severity"`
			PkgIdentifier    struct {
				PURL string `json:"PURL"`
			} `json:"PkgIdentifier"`
		} `json:"Vulnerabilities"`
	} `json:"Results"`
}

// parseTrivy reads `trivy image|sbom --format json` output.
func parseTrivy(body []byte) (*Report, error) {
	var doc trivyDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	r := &Report{Format: FormatTrivy, Scanner: scanner("trivy", doc.Trivy.Version), ScannedAt: parseTime(doc.CreatedAt), Findings: []Finding{}}
	for _, res := range doc.Results {
		for _, v := range res.Vulnerabilities {
			f := Finding{
				ID:       v.VulnerabilityID,
				Aliases:  v.VendorIDs,
				Package:  Package{Name: v.PkgName, Version: v.InstalledVersion, PURL: v.PkgIdentifier.PURL, Ecosystem: res.Type},
				Severity: severityByName(v.Severity),
				FixedIn:  v.FixedVersion,
			}
			if err := addFinding(r, f); err != nil {
				return nil, err
			}
		}
	}
	return r, nil
}
