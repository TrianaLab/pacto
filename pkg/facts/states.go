package facts

// The server's state words (convergence round 2: domain state comes from the
// server). What a state word of a record Pacto serves means for the
// dashboard (an operation's Held, a gate result's accepted, a data box's
// Ready) is decided here once: its tone (ok, warn, err, wait, partial), the
// word it reads as and the flags it carries (held, done, ready...). The
// dashboard reads this table (pkg/dashboard TestStatesMirror writes its copy,
// frontend/src/lib/generated/states.json) and never compares a record's state
// word itself. A value not listed means nothing; "" is a record that names no
// value and "*" any value not listed.

// Meaning is what one state word means.
type Meaning struct {
	Tone string   `json:"tone,omitempty"`
	Word string   `json:"word,omitempty"`
	Is   []string `json:"is,omitempty"`
}

// m is a meaning with flags is.
func m(tone, word string, is ...string) Meaning { return Meaning{Tone: tone, Word: word, Is: is} }

// States is every served state word by record field, then value.
var States = map[string]map[string]Meaning{
	// a data box's request and run, by its provider's phase
	"provisioning.phase": {
		"Ready": m("ok", "", "ready"), "Problem": m("err", "", "problem"), "Failed": m("err", "", "problem", "failed"),
		"Provisioning": m("wait", "", "moving"), "Requested": m("wait", "", "moving"), "Deleting": m("wait", "", "moving"),
		"Creating": m("wait", ""), "unreported": m("wait", "", "unreported"),
	},
	"backupRun.status": {"succeeded": m("ok", "", "succeeded")},
	// a delivery operation: its phase while it runs and its outcome once it concludes
	"operation.phase": {"Held": m("", "", "held"), "Concluded": m("", "", "concluded")},
	"operation.outcome": {
		"": m("", "moving"), "Succeeded": m("ok", "done", "done"), "Cancelled": m("", "failed", "withdrawn"), "*": m("err", "failed"),
	},
	// a gate of a step evaluation, a plan's verdict and a gate on the platform map
	"gate.result": {
		"pass": m("ok", "", "passed", "pass"), "accepted": m("ok", "", "passed"), "fail": m("err", "", "failed"),
		"waiting": m("", "", "waiting"), "notrun": m("", "unknown", "notrun"),
		// a check the Stage does not run: its evidence is not observable here, never a pass and never a failure (drawn hollow)
		"nothere": m("", "none", "nothere"),
	},
	"verdict.result": {"Pass": m("ok", "✓ passed", "passes"), "Fail": m("err", "✕ failed", "fails"), "Unknown": m("", "? unknown")},
	"gate.state":     {"holding": m("", "", "holding"), "unknown": m("", "", "unknown")},
	// a gate on a ladder step as a checklist row's state (clear passes, holding fails)
	"ladderGate.state": {"clear": m("", "pass"), "holding": m("", "fail"), "*": m("", "unknown"), "": m("", "unknown")},
	// a Stage and a change moving on a ladder
	"stage.state":        {"paused": m("", "", "holds"), "frozen": m("", "", "holds")},
	"moving.state":       {"waiting": m("", "", "waiting")},
	"history.outcome":    {"Superseded": m("", "", "superseded")},
	"publishStep.status": {"published": m("ok", "", "published")},
	// the sources Pacto reads, the registries of the Audit log, a repository's CI plan
	"source.status":  {"available": m("ok", "", "available"), "partial": m("partial", ""), "stale": m("partial", "", "stale")},
	"registry.state": {"read": m("ok", "", "read"), "unknown": m("", "", "unknown")},
	"ciPlan.state":   {"clear": m("ok", ""), "blocked": m("err", "")},
	// a producer's state on one member cluster (a source's producers)
	"producerCluster.state": {"missing": m("", "", "missing")},
	// clusters, services, their compliance, conformance and vulnerabilities
	"cluster.state":     {"approved": m("ok", "", "joined"), "removed": m("", "", "removed")},
	"service.state":     {"err": m("err", "", "problem"), "warn": m("warn", "", "problem"), "inferred": m("", "", "inferred")},
	"compliance.status": {"NonCompliant": m("err", "", "drifts"), "Warning": m("warn", "", "drifts")},
	"envCheck.status":   {"pass": m("ok", ""), "fail": m("err", ""), "unverified": m("warn", ""), "skip": m("unknown", "")},
	"conformance.state": {"conformant": m("ok", "", "passes"), "notConformant": m("err", "", "fails")},
	"security.status":   {"scanned": m("ok", "", "scanned"), "unknown": m("", "", "unknown")},
	"affected.status": {
		"notFound": m("", "", "notfound"), "unknown": m("", "", "unknown"), "notAffected": m("ok", "", "vex"),
		"underInvestigation": m("warn", "", "investigating", "open"), "affected": m("err", "", "open", "affected"),
	},
	// a preview's boxes
	"previewBox.state": {"ready": m("ok", "", "ready"), "failed": m("err", "", "failed")},
	// who reads: how the dashboard identifies people, and how a declaration is signed
	"session.mode": {"shared": m("", "", "shared")},
	"signing.mode": {"fresh-login": m("", "", "signs")},
	// a vulnerability scan: one that answered is fine, any other state (too old, failed, none) warns
	"scan.status": {"scanned": m("ok", ""), "*": m("warn", ""), "": m("warn", "")},
	// a data source as the inferred view reads it: one that answered observed it, any other inferred it
	"seen.status": {"available": m("ok", ""), "*": m("inferred", ""), "": m("inferred", "")},
	// a data source's tone on its cards: available is fine, unavailable or unread is unknown, partial or stale warns
	"sourceTone.status": {"available": m("ok", ""), "unavailable": m("unknown", ""), "": m("unknown", ""), "*": m("warn", "")},
	// a producer on one member cluster, and its health word
	"member.state": {
		"installed": m("ok", "installed"), "missing": m("warn", "missing, needed"), "*": m("unknown", "not read"), "": m("unknown", "not read"),
	},
	"memberHealth.state": {"installed": m("", "healthy"), "missing": m("", "missing, needed"), "*": m("", "not read"), "": m("", "not read")},
	// an event's signature verdict: whether its signer is a trusted publisher, and how the chain and the record card read it
	"signer.verdict": {
		"verified": m("ok", "yes", "named", "signedOk"), "untrusted": m("warn", "no: this signer is not in the trusted publishers (Settings)", "named", "untrusted", "bad"),
		"unsigned": m("warn", "not applicable", "none", "unsigned"), "invalid": m("err", "Unknown", "bad"), "*": m("", "Unknown"), "": m("", "Unknown"),
	},
	"chain.badge": {
		"verified": m("ok", "verified", "tag", "signedOk"), "unsigned": m("warn", "unsigned: no signature referrer", "tag"),
		"invalid":   m("err", "broken link: the signature does not match the content", "break"),
		"untrusted": m("warn", "signed by a signer that is not a trusted publisher", "break"),
	},
	// a contract's provenance signature
	"signature.status": {"verified": m("ok", ""), "unverified": m("err", "")},
	// an environment's values check on the contract page
	"envValues.status": {"ok": m("", "valid"), "err": m("", "", "findings"), "warn": m("", "unverified"), "*": m("", "skipped"), "": m("", "skipped")},
	// an acceptance record counts when verified or counted; an accepted break only when counted
	"acceptance.state":    {"counted": m("ok", ""), "verified": m("ok", ""), "*": m("err", ""), "": m("err", "")},
	"acceptedBreak.state": {"counted": m("ok", ""), "*": m("err", ""), "": m("err", "")},
	// a validation stage of a contract check
	"checkStage.status": {"pass": m("ok", "passed"), "skip": m("unknown", "skipped"), "*": m("err", "failed"), "": m("err", "failed")},
	// a compared change's classification as its chip's tone
	"change.classification": {"BREAKING": m("del", ""), "POTENTIAL_BREAKING": m("warn", "")},
	// a temporary environment's readiness when its phase names no word ("" unread)
	"preview.ready": {"true": m("", "ready"), "false": m("", "starting"), "": m("", "state unknown")},
	// one of Pacto's own Stages: verified, or not verified yet
	"pactoStage.verified": {"true": m("ok", "verified"), "false": m("unknown", "not verified yet")},
	// a claim's provider version against the range the service accepts (Dep.rangeStatus)
	"range.status": {"in-range": m("", "", "inside"), "out-of-range": m("", "", "outside")},
	// a promotion History lists, by its outcome
	"promotion.outcome": {"verified": m("ok", "", "verified")},
}
