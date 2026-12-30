package dashboard

import (
	"cmp"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/vuln"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// WarningAdvisory is the kind of a decision's warning about the open vulnerabilities of the version it promotes.
const WarningAdvisory = "advisory"

// DecisionWarning is a fact a person reads first on a decision, whatever its gates say: it judges no gate (D9).
type DecisionWarning struct {
	Kind     string   `json:"kind" enum:"advisory" doc:"advisory: the open vulnerabilities of the version the change promotes, or that Pacto cannot tell them"`
	Text     string   `json:"text" doc:"The warning, in words"`
	Severity string   `json:"severity" enum:"critical,high,medium,low,unknown" doc:"The most severe open finding; unknown when Pacto cannot tell"`
	IDs      []string `json:"ids,omitempty" maxItems:"16" doc:"The most severe open vulnerability ids, most severe first: the first one's CVE page is where the warning links"`
}

// decisionWarnings is the one rule for the warnings a decision on a change to version serves (D9), from the fleet's
// revision of that version (nil: the fleet holds none). A revision with an open finding serves one advisory warning that
// counts them; one whose evidence is absent or unknown serves one that says Pacto cannot tell, never nothing. It reads
// no gate, and no gate reads it: prod does not block on it by default.
func decisionWarnings(version string, rev *fleet.ContractRevision) []DecisionWarning {
	cannot := "Pacto cannot tell the open vulnerabilities on " + version + ": "
	switch {
	case rev == nil:
		return []DecisionWarning{{Kind: WarningAdvisory, Severity: string(vuln.SeverityUnknown), Text: cannot + "this dashboard's fleet holds no revision of it"}}
	case rev.Security == nil:
		return []DecisionWarning{{Kind: WarningAdvisory, Severity: string(vuln.SeverityUnknown), Text: cannot + "no vulnerability evidence is attached to it"}}
	}
	sec := rev.Security
	o := sec.Open
	n, parts, worst := 0, []string(nil), ""
	for _, c := range []struct {
		n int
		s vuln.Severity
	}{{o.Critical, vuln.SeverityCritical}, {o.High, vuln.SeverityHigh}, {o.Medium, vuln.SeverityMedium}, {o.Low, vuln.SeverityLow}, {o.Unknown, vuln.SeverityUnknown}} {
		if c.n > 0 {
			n, worst = n+c.n, cmp.Or(worst, string(c.s))
			parts = append(parts, strconv.Itoa(c.n)+" "+string(c.s))
		}
	}
	why := ""
	if sec.Status != vuln.SecurityScanned {
		why = cmp.Or(facts.States["vuln.reason"][sec.Reason].Word, sec.Reason)
	}
	switch {
	case n == 0 && why == "":
		return nil
	case n == 0:
		return []DecisionWarning{{Kind: WarningAdvisory, Severity: string(vuln.SeverityUnknown), Text: cannot + why}}
	}
	w := DecisionWarning{Kind: WarningAdvisory, Severity: worst,
		Text: words.Count(n, "open vulnerability", "open vulnerabilities") + " on " + version + ": " + strings.Join(parts, ", ")}
	if why != "" {
		w.Text += "; Pacto cannot tell the rest: " + why
	}
	for _, f := range sec.Findings[:min(len(sec.Findings), vuln.MaxGateIDs)] {
		w.IDs = append(w.IDs, f.ID)
	}
	return []DecisionWarning{w}
}
