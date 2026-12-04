package vuln

import "encoding/json"

// cdxVEXDoc is the part of a CycloneDX VEX document Pacto reads.
type cdxVEXDoc struct {
	Metadata struct {
		Timestamp string `json:"timestamp"`
	} `json:"metadata"`
	Vulnerabilities []struct {
		ID         string `json:"id"`
		References []struct {
			ID string `json:"id"`
		} `json:"references"`
		Analysis *struct {
			State         string `json:"state"`
			Justification string `json:"justification"`
			LastUpdated   string `json:"lastUpdated"`
		} `json:"analysis"`
		Affects []struct {
			Ref string `json:"ref"`
		} `json:"affects"`
	} `json:"vulnerabilities"`
}

// cdxState maps CycloneDX analysis states onto VEX statuses.
var cdxState = map[string]VEXStatus{
	"not_affected":           VEXNotAffected,
	"false_positive":         VEXNotAffected,
	"resolved":               VEXFixed,
	"resolved_with_pedigree": VEXFixed,
	"exploitable":            VEXAffected,
	"in_triage":              VEXUnderInvestigation,
}

// parseCycloneDXVEX reads the analysed vulnerabilities of a CycloneDX
// document; one with no analysis or an unknown state says nothing.
func parseCycloneDXVEX(body []byte) (*VEX, error) {
	var doc cdxVEXDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	v := &VEX{Format: FormatCycloneDXVEX, Statements: []Statement{}}
	for _, cv := range doc.Vulnerabilities {
		if cv.Analysis == nil {
			continue
		}
		status, ok := cdxState[cv.Analysis.State]
		if !ok {
			continue
		}
		if cv.ID == "" {
			return nil, errNoVulnerability
		}
		s := Statement{Vulnerability: cv.ID, Status: status, Justification: cv.Analysis.Justification, Timestamp: parseTime(cv.Analysis.LastUpdated)}
		if s.Timestamp.IsZero() {
			s.Timestamp = parseTime(doc.Metadata.Timestamp)
		}
		for _, ref := range cv.References {
			s.Aliases = append(s.Aliases, ref.ID)
		}
		for _, a := range cv.Affects {
			s.Products = append(s.Products, a.Ref)
		}
		if err := addStatement(v, s); err != nil {
			return nil, err
		}
	}
	return v, nil
}
