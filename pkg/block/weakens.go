package block

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// weakRule is how one gate or safety field loosens, matched on the end of
// its dotted path: loosens says whether going from one value to the other
// lowers the bar, and why names what a person loses.
type weakRule struct {
	suffix  string
	loosens func(from, to string) bool
	why     string
}

// severities is the vulnerability threshold order, lowest bar first: a
// higher threshold refuses fewer findings.
var severities = []string{"low", "medium", "high", "critical"}

func severityRank(s string) int { return slices.Index(severities, strings.ToLower(s)) }

func longer(from, to string) bool {
	a, errA := time.ParseDuration(from)
	b, errB := time.ParseDuration(to)
	return errA == nil && errB == nil && b > a
}

func lower(from, to string) bool {
	a, errA := strconv.ParseFloat(from, 64)
	b, errB := strconv.ParseFloat(to, 64)
	return errA == nil && errB == nil && b < a
}

func onToOff(from, to string) bool { return from == "true" && to != "true" }
func offToOn(from, to string) bool { return from != "true" && to == "true" }

// WeakRules is every gate and safety field whose change can loosen what
// Pacto holds: the one table FieldChangesOf reads, iterated by its test.
var WeakRules = []weakRule{
	{"minSeverity", func(f, t string) bool { return severityRank(f) >= 0 && severityRank(t) > severityRank(f) }, "refuses fewer vulnerabilities"},
	{"severityThreshold", func(f, t string) bool { return severityRank(f) >= 0 && severityRank(t) > severityRank(f) }, "refuses fewer vulnerabilities"},
	{"maxScanAge", longer, "accepts older scans"},
	{"scanMaxAge", longer, "accepts older scans"},
	{"errorBudget.min", lower, "lets a change ship with less error budget left"},
	{"declaredConsumersOnly", offToOn, "ships a breaking change no contract consumes without a person"},
	{"approval.always", onToOff, "stops holding every promote for a person"},
	{"verify.window", longer, "waits longer before an unknown check holds for a person"},
}

// Weakens is how changing the field at key from one value to another (in
// plain text, "" when absent) loosens a gate or safety setting, "" when it
// loosens nothing. Removing a gate's field drops what it held.
func Weakens(key, from, to string) string {
	for _, r := range WeakRules {
		if key == r.suffix || strings.HasSuffix(key, "."+r.suffix) {
			if r.loosens(from, to) {
				return "weakens the gate: " + r.why + " (" + from + " -> " + to + ")"
			}
			return ""
		}
	}
	if to == "" && from != "" && strings.Contains("."+key, ".gates.") {
		return "weakens the gate: removes " + key + " (was " + from + ")"
	}
	return ""
}
