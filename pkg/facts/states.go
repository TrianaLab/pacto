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
	},
	"verdict.result": {"Pass": m("ok", "✓ passed"), "Fail": m("err", "✕ failed"), "Unknown": m("", "? unknown")},
	"gate.state":     {"holding": m("", "", "holding"), "unknown": m("", "", "unknown")},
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
}
