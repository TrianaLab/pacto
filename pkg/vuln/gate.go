package vuln

import (
	"fmt"
	"sort"
	"strings"
)

// The results of a gate decision.
const (
	ResultPass    = "pass"
	ResultFail    = "fail"
	ResultUnknown = "unknown"
)

// The refusal catalog codes a decision cites.
const (
	CodeVulnerabilityBlocksPromotion = "VulnerabilityBlocksPromotion"
	CodeVulnerabilityUnknown         = "VulnerabilityUnknown"
	CodeScanTooOld                   = "ScanTooOld"
	CodeEvidenceUnsigned             = "EvidenceUnsigned"
)

// maxGateIDs caps the vulnerability ids a failing decision names.
const maxGateIDs = 16

// GateDecision is the promotion gate's judgement of one revision. Code is the
// refusal catalog code of a fail or an unknown; Reason is the unknown reason.
type GateDecision struct {
	Result  string   `json:"result"`
	Code    string   `json:"code,omitempty"`
	IDs     []string `json:"ids,omitempty"`
	Reason  string   `json:"reason,omitempty"`
	Message string   `json:"message"`
}

// ParseSeverity reads a gate threshold: critical, high, medium or low.
func ParseSeverity(s string) (Severity, error) {
	switch sev := Severity(s); sev {
	case SeverityCritical, SeverityHigh, SeverityMedium, SeverityLow:
		return sev, nil
	}
	return "", fmt.Errorf("severity %q: want critical, high, medium or low", s)
}

// AtLeast reports whether s meets threshold. An unknown severity
// meets every threshold.
func (s Severity) AtLeast(threshold Severity) bool {
	return s == SeverityUnknown || severityRank[s] >= severityRank[threshold]
}

// Decide is the promotion gate. A revision that deploys no image passes. A
// finding at or above threshold in trusted evidence, with no trusted VEX clearing
// it and no signed, unexpired exception, fails: a fail beats an unknown.
// Otherwise any image with no trusted SBOM, no trusted fresh scan or an
// unreadable read is unknown and waits for a person.
func Decide(e Evidence, threshold Severity, o Options, ex []Exception) GateDecision {
	if e.NoImage {
		return GateDecision{Result: ResultPass, Message: "the revision deploys no image"}
	}
	vs := views(e)
	if ids := blocking(vs, threshold, o, ex); len(ids) > 0 {
		shown := ids[:min(len(ids), maxGateIDs)]
		return GateDecision{Result: ResultFail, Code: CodeVulnerabilityBlocksPromotion, IDs: shown,
			Message: fmt.Sprintf("%d vulnerabilities at or above %s: %s", len(ids), threshold, strings.Join(shown, ", "))}
	}
	if e.Err != "" {
		return unknown(ReasonEvidenceUnreadable, "evidence could not be read: "+e.Err)
	}
	for _, v := range vs {
		if why := v.gateUnknown(o); why != "" {
			return unknown(why, fmt.Sprintf("image %s: %s", orUnknown(v.digest), why))
		}
	}
	return GateDecision{Result: ResultPass, Message: fmt.Sprintf("no vulnerability at or above %s in the scans of %d images", threshold, len(vs))}
}

// blocking lists, sorted, the ids of uncovered findings at or above threshold.
func blocking(vs []imageView, threshold Severity, o Options, ex []Exception) []string {
	seen := map[string]bool{}
	var ids []string
	for _, v := range vs {
		if v.scan == nil {
			continue
		}
		for _, f := range v.scan.Findings {
			all := append([]string{f.ID}, f.Aliases...)
			if !f.Severity.AtLeast(threshold) || clears(v.cover(all)) || excepted(ex, all, o.Now) || seen[f.ID] {
				continue
			}
			seen[f.ID] = true
			ids = append(ids, f.ID)
		}
	}
	sort.Strings(ids)
	return ids
}

// gateUnknown is why the gate cannot clear this image, "" when it can: it
// needs a trusted fresh scan and a trusted SBOM.
func (v imageView) gateUnknown(o Options) string {
	if why := v.scanUnknown(o); why != "" {
		return why
	}
	if len(v.inv) == 0 {
		return v.invReason
	}
	return ""
}

// unknown is the decision for a reason, with its catalog code: no SBOM, no
// scan and an unreadable read share VulnerabilityUnknown because the fix is
// the same.
func unknown(why, msg string) GateDecision {
	code := CodeVulnerabilityUnknown
	switch why {
	case ReasonScanTooOld:
		code = CodeScanTooOld
	case ReasonEvidenceUnsigned:
		code = CodeEvidenceUnsigned
	}
	return GateDecision{Result: ResultUnknown, Code: code, Reason: why, Message: msg}
}

func orUnknown(digest string) string {
	return firstOf(digest, "(unknown digest)")
}
