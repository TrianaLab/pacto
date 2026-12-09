package vuln

import "encoding/json"

// grypeDoc is the part of Grype's JSON report Pacto reads.
type grypeDoc struct {
	Descriptor struct {
		Version   string `json:"version"`
		Timestamp string `json:"timestamp"`
	} `json:"descriptor"`
	Matches []struct {
		Vulnerability struct {
			ID       string `json:"id"`
			Severity string `json:"severity"`
			Fix      struct {
				Versions []string `json:"versions"`
			} `json:"fix"`
		} `json:"vulnerability"`
		RelatedVulnerabilities []struct {
			ID string `json:"id"`
		} `json:"relatedVulnerabilities"`
		Artifact struct {
			Name    string `json:"name"`
			Version string `json:"version"`
			Type    string `json:"type"`
			PURL    string `json:"purl"`
		} `json:"artifact"`
	} `json:"matches"`
}

// parseGrype reads `grype -o json` output.
func parseGrype(body []byte) (*Report, error) {
	var doc grypeDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	r := &Report{Format: FormatGrype, Scanner: scanner("grype", doc.Descriptor.Version), ScannedAt: parseTime(doc.Descriptor.Timestamp), Findings: []Finding{}}
	for _, m := range doc.Matches {
		f := Finding{
			ID:       m.Vulnerability.ID,
			Package:  Package{Name: m.Artifact.Name, Version: m.Artifact.Version, PURL: m.Artifact.PURL, Ecosystem: m.Artifact.Type},
			Severity: severityByName(m.Vulnerability.Severity),
		}
		for _, rv := range m.RelatedVulnerabilities {
			f.Aliases = append(f.Aliases, rv.ID)
		}
		if len(m.Vulnerability.Fix.Versions) > 0 {
			f.FixedIn = m.Vulnerability.Fix.Versions[0]
		}
		if err := addFinding(r, f); err != nil {
			return nil, err
		}
	}
	return r, nil
}
