package vuln

import (
	"encoding/json"
	"errors"
)

// openvexDoc is the part of an OpenVEX document Pacto reads. Version 0.2
// writes the vulnerability and products as objects, version 0.0.1 as strings.
type openvexDoc struct {
	Timestamp  string `json:"timestamp"`
	Statements []struct {
		Vulnerability json.RawMessage   `json:"vulnerability"`
		Products      []json.RawMessage `json:"products"`
		Status        string            `json:"status"`
		Justification string            `json:"justification"`
		Timestamp     string            `json:"timestamp"`
	} `json:"statements"`
}

// openvexNamed is a vulnerability or product written as an object.
type openvexNamed struct {
	Name    string   `json:"name"`
	ID      string   `json:"@id"`
	Aliases []string `json:"aliases"`
}

// openvexStatus maps OpenVEX statuses; an unknown status covers nothing and
// its statement is dropped.
var openvexStatus = map[string]VEXStatus{
	"not_affected":        VEXNotAffected,
	"affected":            VEXAffected,
	"fixed":               VEXFixed,
	"under_investigation": VEXUnderInvestigation,
}

// errNoVulnerability reports a statement that names no vulnerability.
var errNoVulnerability = errors.New("VEX statement names no vulnerability")

// parseOpenVEX reads an OpenVEX document.
func parseOpenVEX(body []byte) (*VEX, error) {
	var doc openvexDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	v := &VEX{Format: FormatOpenVEX, Statements: []Statement{}}
	for _, st := range doc.Statements {
		status, ok := openvexStatus[st.Status]
		if !ok {
			continue
		}
		vuln := named(st.Vulnerability)
		if vuln.Name == "" {
			return nil, errNoVulnerability
		}
		s := Statement{Vulnerability: vuln.Name, Aliases: vuln.Aliases, Status: status, Justification: st.Justification, Timestamp: parseTime(st.Timestamp)}
		if s.Timestamp.IsZero() {
			s.Timestamp = parseTime(doc.Timestamp)
		}
		for _, p := range st.Products {
			if id := named(p).ID; id != "" {
				s.Products = append(s.Products, id)
			}
		}
		if err := addStatement(v, s); err != nil {
			return nil, err
		}
	}
	return v, nil
}

// named reads a value written as a bare string or as an object. A bare
// string is both its name and its id.
func named(raw json.RawMessage) openvexNamed {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return openvexNamed{Name: s, ID: s}
	}
	var n openvexNamed
	_ = json.Unmarshal(raw, &n)
	if n.Name == "" {
		n.Name = n.ID
	}
	return n
}
