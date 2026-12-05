package vuln

import "encoding/json"

// osvRecord is the part of an OSV advisory record Pacto reads.
type osvRecord struct {
	ID       string        `json:"id"`
	Aliases  []string      `json:"aliases"`
	Affected []osvAffected `json:"affected"`
	DBSpec   struct {
		Severity string `json:"severity"`
	} `json:"database_specific"`
}

type osvAffected struct {
	Package struct {
		Name      string `json:"name"`
		Ecosystem string `json:"ecosystem"`
		PURL      string `json:"purl"`
	} `json:"package"`
	Ranges []struct {
		Events []struct {
			Fixed string `json:"fixed"`
		} `json:"events"`
	} `json:"ranges"`
}

// fixed is the first version a range event names as fixed.
func (a osvAffected) fixed() string {
	for _, r := range a.Ranges {
		for _, e := range r.Events {
			if e.Fixed != "" {
				return e.Fixed
			}
		}
	}
	return ""
}

// parseOSV reads one bare OSV record: an advisory, so each finding names the
// affected package and no installed version.
func parseOSV(body []byte) (*Report, error) {
	var rec osvRecord
	if err := json.Unmarshal(body, &rec); err != nil {
		return nil, err
	}
	r := &Report{Format: FormatOSV, Scanner: "osv", Findings: []Finding{}}
	for _, a := range rec.Affected {
		f := Finding{
			ID:       rec.ID,
			Aliases:  rec.Aliases,
			Package:  Package{Name: a.Package.Name, PURL: a.Package.PURL, Ecosystem: a.Package.Ecosystem},
			Severity: severityByName(rec.DBSpec.Severity),
			FixedIn:  a.fixed(),
		}
		if err := addFinding(r, f); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// osvScannerDoc is the part of `osv-scanner --format json` output Pacto reads.
type osvScannerDoc struct {
	Results []struct {
		Packages []struct {
			Package struct {
				Name      string `json:"name"`
				Version   string `json:"version"`
				Ecosystem string `json:"ecosystem"`
			} `json:"package"`
			Vulnerabilities []osvRecord `json:"vulnerabilities"`
			Groups          []struct {
				IDs         []string        `json:"ids"`
				MaxSeverity json.RawMessage `json:"max_severity"`
			} `json:"groups"`
		} `json:"packages"`
	} `json:"results"`
}

// parseOSVScanner reads osv-scanner output. A finding's severity is its
// group's max_severity, a CVSS score.
func parseOSVScanner(body []byte) (*Report, error) {
	var doc osvScannerDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	r := &Report{Format: FormatOSVScanner, Scanner: "osv-scanner", Findings: []Finding{}}
	for _, res := range doc.Results {
		for _, p := range res.Packages {
			sev := map[string]Severity{}
			for _, g := range p.Groups {
				s, _ := score(g.MaxSeverity)
				for _, id := range g.IDs {
					sev[id] = severityByScore(s)
				}
			}
			for _, v := range p.Vulnerabilities {
				f := Finding{
					ID:       v.ID,
					Aliases:  v.Aliases,
					Package:  Package{Name: p.Package.Name, Version: p.Package.Version, Ecosystem: p.Package.Ecosystem},
					Severity: SeverityUnknown,
				}
				if s, ok := sev[v.ID]; ok {
					f.Severity = s
				}
				for _, a := range v.Affected {
					if f.FixedIn = a.fixed(); f.FixedIn != "" {
						break
					}
				}
				if err := addFinding(r, f); err != nil {
					return nil, err
				}
			}
		}
	}
	return r, nil
}
