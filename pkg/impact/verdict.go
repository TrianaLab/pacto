package impact

import (
	"cmp"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// The verdicts of one consumer (see [AffectedConsumer.Verdict]).
const (
	VerdictBreaks     = "breaks"
	VerdictCompatible = "compatible"
	VerdictUnknown    = "unknown"
)

// Verdict is the one judgement of what the change does to c, which pacto
// impact, pacto ci, the PR comment, MCP, delivery and the dashboard all
// read: breaks when c requires a guarantee the new revision does not meet,
// its range excludes the new version or an event breaks it; compatible when
// its range accepts the new version; else unknown.
func (c AffectedConsumer) Verdict() string {
	return verdict(len(c.Unmet) > 0, c.CompatibilityVerdict, c.Effect)
}

// RangeExcludes reports whether c's range or configuration reference
// excludes the new version.
func (c AffectedConsumer) RangeExcludes() bool {
	return c.CompatibilityVerdict == CompatibilityIncompatible
}

// verdict is [AffectedConsumer.Verdict] over its three facts, so a product
// consumer is judged by the same rule.
func verdict(unmet bool, compatibility, effect string) string {
	switch {
	case unmet, compatibility == CompatibilityIncompatible, effect == EffectBreaks:
		return VerdictBreaks
	case compatibility == CompatibilityCompatible:
		return VerdictCompatible
	}
	return VerdictUnknown
}

// Why says in plain words why c's verdict is what it is: the range it
// declares and the version it excludes, the guarantees the new version does
// not meet, else its note. newVersion is the changed service's new version.
func (c AffectedConsumer) Why(newVersion string) string {
	var why []string
	switch {
	case c.rangeOf() != CompatibilityIncompatible:
	case excludes(c.Compatibility, newVersion):
		why = append(why, "declares "+c.Compatibility+", which excludes "+newVersion)
	case c.Note != "":
		why = append(why, c.Note) // a configuration reference the new schema rejects says so in its note
	}
	for _, m := range c.Unmet {
		why = append(why, m.String())
	}
	if len(why) == 0 {
		return c.Note
	}
	return strings.Join(why, "; ")
}

// excludes reports whether the semver range rng excludes version; false
// when either does not parse.
func excludes(rng, version string) bool {
	cs, err := semver.NewConstraint(rng)
	if err != nil {
		return false
	}
	v, err := semver.Parse(version, semver.Lenient)
	return err == nil && !cs.Check(v)
}

// declaredBreaks are the consumers a BREAKING change breaks by declaration
// alone (see [Result.breaksDeclared]), in answer order.
func (r *Result) declaredBreaks() []AffectedConsumer {
	var out []AffectedConsumer
	for _, c := range r.Consumers {
		if r.breaksDeclared(c) {
			out = append(out, c)
		}
	}
	return out
}

// breaksDeclared reports whether a BREAKING change breaks c by declaration
// alone (D1): c declares the dependency (neither inferred nor only
// observed), no acceptance it may have signed is unread or counted, and
// its range or configuration reference excludes the new version or it
// requires a guarantee the new revision does not meet, whether or not it
// is seen running.
func (r *Result) breaksDeclared(c AffectedConsumer) bool {
	declared := c.Provenance == fleet.ProvenanceDeclared || c.Provenance == fleet.ProvenanceDeclaredObserved
	if r.Classification != "BREAKING" || !declared || c.Break != nil && (c.Break.State == BreakAccepted || c.Break.unread) {
		return false
	}
	return c.rangeOf() == CompatibilityIncompatible || len(c.Unmet) > 0
}

// holds reports whether c holds the gate: it makes the change release
// blocking ([Result.blocks]) or the change breaks it by declaration
// ([Result.breaksDeclared]). The gate, BlockingServices and the product
// answer's per-consumer Blocking flag all read it.
func (r *Result) holds(c AffectedConsumer) bool {
	return r.blocks(c) || r.breaksDeclared(c)
}

// declaredGate is the reason a BREAKING change is blocked by consumers that
// declare a dependency it breaks but are not seen running, naming each
// consumer and its owner; "" when there is none.
func (r *Result) declaredGate() string {
	var parts []string
	for _, c := range r.declaredBreaks() {
		if len(c.Targets) > 0 {
			continue // a running one is named by blockingGate
		}
		parts = append(parts, c.Service+" ("+ownerLabel(c)+") "+cmp.Or(c.Why(r.NewVersion), "does not accept "+r.NewVersion)+"; not seen running")
	}
	if len(parts) == 0 {
		return ""
	}
	return "the change is BREAKING and " + strings.Join(parts, "; ")
}

// ownerLabel is c's owner as a reader names it.
func ownerLabel(c AffectedConsumer) string {
	if c.Owner == "" {
		return "no owner declared"
	}
	return c.Owner
}
