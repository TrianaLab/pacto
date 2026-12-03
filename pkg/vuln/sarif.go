package vuln

import (
	"encoding/json"
	"strings"
)

// sarifProps holds the security-severity score scanners write on a rule or a
// result, as a number or a string.
type sarifProps struct {
	SecuritySeverity json.RawMessage `json:"security-severity"`
}

// sarifDoc is the part of a SARIF 2.1.0 log Pacto reads.
type sarifDoc struct {
	Runs []struct {
		Tool struct {
			Driver struct {
				Name    string `json:"name"`
				Version string `json:"version"`
				Rules   []struct {
					ID         string     `json:"id"`
					Properties sarifProps `json:"properties"`
				} `json:"rules"`
			} `json:"driver"`
		} `json:"tool"`
		Invocations []struct {
			EndTimeUTC string `json:"endTimeUtc"`
		} `json:"invocations"`
		Results []struct {
			RuleID  string `json:"ruleId"`
			Level   string `json:"level"`
			Message struct {
				Text string `json:"text"`
			} `json:"message"`
			Properties sarifProps `json:"properties"`
		} `json:"results"`
	} `json:"runs"`
}

// parseSARIF reads a SARIF log. The package comes from the message lines
// scanners write ("Package: openssl", "Installed Version: 3.0.7", "Fixed
// Version: 3.0.8"); the severity from security-severity, else the level.
func parseSARIF(body []byte) (*Report, error) {
	var doc sarifDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	r := &Report{Format: FormatSARIF, Findings: []Finding{}}
	for _, run := range doc.Runs {
		if r.Scanner == "" {
			r.Scanner = scanner(run.Tool.Driver.Name, run.Tool.Driver.Version)
		}
		for _, inv := range run.Invocations {
			if t := parseTime(inv.EndTimeUTC); r.ScannedAt.IsZero() && !t.IsZero() {
				r.ScannedAt = t
			}
		}
		rules := map[string]sarifProps{}
		for _, rule := range run.Tool.Driver.Rules {
			rules[rule.ID] = rule.Properties
		}
		for _, res := range run.Results {
			lines := messageLines(res.Message.Text)
			f := Finding{
				ID:       res.RuleID,
				Package:  Package{Name: lines["package"], Version: lines["installed version"]},
				Severity: sarifSeverity(res.Properties, rules[res.RuleID], res.Level),
				FixedIn:  lines["fixed version"],
			}
			if err := addFinding(r, f); err != nil {
				return nil, err
			}
		}
	}
	return r, nil
}

// sarifSeverity reads the result's security-severity, then the rule's, then
// the level. An absent level is unknown, never the SARIF default.
func sarifSeverity(result, rule sarifProps, level string) Severity {
	for _, p := range []sarifProps{result, rule} {
		if s, ok := score(p.SecuritySeverity); ok {
			return severityByScore(s)
		}
	}
	switch level {
	case "error":
		return SeverityHigh
	case "warning":
		return SeverityMedium
	case "note":
		return SeverityLow
	}
	return SeverityUnknown
}

// messageLines reads "Key: value" lines, keys lowercased.
func messageLines(text string) map[string]string {
	out := map[string]string{}
	for line := range strings.SplitSeq(text, "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok {
			out[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	return out
}
