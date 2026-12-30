package vuln

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/words"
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

// MaxGateIDs caps the vulnerability ids a failing decision, and a decision's advisory warning, names.
const MaxGateIDs = 16

// GateDecision is the promotion gate's judgement of one revision. Code is the
// refusal catalog code of a fail or an unknown; Reason is the unknown reason.
type GateDecision struct {
	Result  string   `json:"result"`
	Code    string   `json:"code,omitempty"`
	IDs     []string `json:"ids,omitempty"`
	Reason  string   `json:"reason,omitempty"`
	Message string   `json:"message"`
	// ScannedAt is, on a pass, the time of the oldest scan the pass rests on.
	ScannedAt time.Time `json:"scannedAt,omitzero"`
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
		shown := ids[:min(len(ids), MaxGateIDs)]
		return GateDecision{Result: ResultFail, Code: CodeVulnerabilityBlocksPromotion, IDs: shown,
			Message: fmt.Sprintf("%s at or above %s: %s", words.Count(len(ids), "vulnerability", "vulnerabilities"), threshold, strings.Join(shown, ", "))}
	}
	if e.Err != "" {
		return unknown(e.errReason(), "evidence could not be read: "+e.Err)
	}
	var oldest time.Time
	for _, v := range vs {
		if why := v.gateUnknown(o); why != "" {
			return unknown(why, fmt.Sprintf("image %s: %s", orUnknown(v.digest), why))
		}
		if oldest.IsZero() || v.scanTime.Before(oldest) {
			oldest = v.scanTime
		}
	}
	msg := fmt.Sprintf("no vulnerability at or above %s in the scans of %s", threshold, words.Count(len(vs), "image", "images"))
	// R17-02: a pass that rests on an exception says so, never "no vulnerability" beside a page that lists it affected
	if ids := findingsAtLeast(vs, threshold, o, ex, true); len(ids) > 0 {
		shown := ids[:min(len(ids), MaxGateIDs)]
		msg = fmt.Sprintf("passes by exception: %s at or above %s, each covered by a signed exception in force (%s)", words.Count(len(ids), "vulnerability", "vulnerabilities"), threshold, strings.Join(shown, ", "))
	}
	return GateDecision{Result: ResultPass, ScannedAt: oldest, Message: msg}
}

// blocking lists, sorted, the ids of uncovered findings at or above threshold.
func blocking(vs []imageView, threshold Severity, o Options, ex []Exception) []string {
	return findingsAtLeast(vs, threshold, o, ex, false)
}

// findingsAtLeast lists, sorted, the ids of the findings at or above threshold no VEX clears: those no exception covers,
// or, with byException, those one does.
func findingsAtLeast(vs []imageView, threshold Severity, o Options, ex []Exception, byException bool) []string {
	seen := map[string]bool{}
	var ids []string
	for _, v := range vs {
		if v.scan == nil {
			continue
		}
		for _, f := range v.scan.Findings {
			all := append([]string{f.ID}, f.Aliases...)
			if !f.Severity.AtLeast(threshold) || clears(v.cover(all)) || excepted(ex, all, o.Now) != byException || seen[f.ID] {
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
