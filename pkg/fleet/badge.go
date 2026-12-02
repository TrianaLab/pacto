package fleet

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

// The badge metrics a service owner may opt in to.
const (
	BadgeCIPlan       = "ci-plan"
	BadgeCompleteness = "completeness"
	BadgeMatch        = "match"
)

// The tones of a badge value. Unknown is never the ok tone.
const (
	BadgeToneOK      = "ok"
	BadgeToneErr     = "err"
	BadgeToneNeutral = "neutral"
	BadgeToneUnknown = "unknown"
)

// The words of a badge verdict.
const (
	badgeChecked = "checked"
	badgeBlocked = "blocked"
	badgeUnknown = "unknown"
)

// BadgeValue is what one badge says: Text the metric it names, Word the
// value, Tone its colour and Reason the value in words.
type BadgeValue struct {
	Word, Tone, Text, Reason string
}

// badgeText is the label each metric's badge shows.
var badgeText = map[string]string{BadgeCIPlan: "ci plan", BadgeCompleteness: "completeness", BadgeMatch: "match"}

// Badge is the badge metric says for the service name resolves to in q's
// view, and false when there is none to show: an unknown metric, a missing,
// hidden or ambiguous name, an inferred service, a golden path or a service
// optedIn refuses. optedIn is asked with the service's sole owner key, only
// when that owner is declared or attested (an inferred owner never opts a
// service in), and the service key.
func (q *Query) Badge(name, metric string, optedIn func(ownerKey, service string) bool) (BadgeValue, bool) {
	text, ok := badgeText[metric]
	if !ok {
		return BadgeValue{}, false
	}
	s, err := q.resolveService(name)
	if err != nil || s.Inferred() || s.Template {
		return BadgeValue{}, false
	}
	ownerKey := ""
	if s.OwnerProvenance == OwnerProvenanceDeclared || s.OwnerProvenance == OwnerProvenanceAttested {
		claims := q.ownerClaimsOf(s)
		ownerKey = claims.soleKey()
	}
	if !optedIn(ownerKey, string(s.Key)) {
		return BadgeValue{}, false
	}
	var v BadgeValue
	switch metric {
	case BadgeCIPlan:
		v = q.ciPlanBadge(s)
	case BadgeCompleteness:
		v = completenessBadgeOf(s.Name, q.serviceCompleteness(s))
	default:
		v = matchBadgeOf(s.Name, q.matchOf(slices.Values([]ServiceKey{s.Key})))
	}
	v.Text = text
	return v, true
}

func unknownBadge(reason string) BadgeValue {
	return BadgeValue{Word: badgeUnknown, Tone: BadgeToneUnknown, Reason: reason}
}

// pullRequestRef reports whether ref is a pull or merge request's, which
// must never flip a README badge.
func pullRequestRef(ref string) bool {
	return strings.HasPrefix(ref, "refs/pull/") || strings.HasPrefix(ref, "refs/merge-requests/")
}

// ciPlanBadge is the newest plan on a branch or tag of s that joined by the
// repository it names to a repository a verified CI publish of s attests.
// Anything else is unknown: run records are unsigned statistics.
func (q *Query) ciPlanBadge(s *ServiceRecord) BadgeValue {
	repos := map[string]bool{}
	for _, rk := range s.Revisions {
		if rev := q.snap.Revisions[rk]; rev != nil && attestedRepository(rev) != "" {
			repos[foldRepositoryKey(attestedRepository(rev))] = true
		}
	}
	if len(repos) == 0 {
		return unknownBadge("no verified CI publish of " + s.Name + " names its repository")
	}
	if q.runs == nil {
		return unknownBadge("no stats repository is read, so no CI run record of " + s.Name + " is known")
	}
	var best *CIPlan
	for _, key := range slices.Sorted(maps.Keys(repos)) {
		for _, p := range q.joined().byRepo[key] {
			if p.Service == s.Name && p.JoinedBy == JoinedByRepository && p.Ref != "" && !pullRequestRef(p.Ref) {
				if best == nil || p.At.After(*best.At) {
					best = &p
				}
				break
			}
		}
	}
	if best == nil {
		return unknownBadge("no CI run record of " + s.Name + " on a branch or tag names its verified repository")
	}
	return planBadgeOf(*best)
}

// planBadgeOf is the badge of the plan p: checked when clear, blocked when
// blocked and unknown for any other state.
func planBadgeOf(p CIPlan) BadgeValue {
	why := "last plan on " + p.Ref + " at " + p.At.UTC().Format("2006-01-02 15:04") + " UTC, from unsigned CI run records"
	switch p.State {
	case PlanClear:
		return BadgeValue{Word: badgeChecked, Tone: BadgeToneOK, Reason: why}
	case PlanBlocked:
		return BadgeValue{Word: badgeBlocked, Tone: BadgeToneErr, Reason: why}
	}
	return unknownBadge(why + ": " + p.State)
}

// completenessBadgeOf is the badge of c, the contract completeness of
// service name: checked at 100% with complete sources, the percentage in the
// neutral tone below it and unknown when no section can be judged or a
// source is partial.
func completenessBadgeOf(name string, c *ServiceCompleteness) BadgeValue {
	switch {
	case c.Percent == nil:
		return unknownBadge("no contract section of " + name + " can be judged")
	case c.Completeness != CompletenessComplete:
		return unknownBadge("a source Pacto reads is partial, so the contract completeness of " + name + " is unknown")
	case *c.Percent == 100:
		return BadgeValue{Word: badgeChecked, Tone: BadgeToneOK, Reason: "every applicable contract section of " + name + " is declared"}
	}
	pct := strconv.Itoa(*c.Percent) + "%"
	return BadgeValue{Word: pct, Tone: BadgeToneNeutral, Reason: pct + " of the applicable contract sections of " + name + " are declared"}
}

// matchBadgeOf is the badge of t, the match of service name and its
// dependencies: checked when all match with complete sources, blocked on a
// confirmed difference and unknown otherwise.
func matchBadgeOf(name string, t MatchTally) BadgeValue {
	sv, dp := t.Services, t.Dependencies
	switch {
	case t.Completeness != CompletenessComplete:
		return unknownBadge("a source Pacto reads is partial, so whether " + name + " runs as declared is unknown")
	case sv.ExpectedOnly+sv.ObservedOnly+dp.ExpectedOnly+dp.ObservedOnly > 0:
		return BadgeValue{Word: badgeBlocked, Tone: BadgeToneErr, Reason: "declared and observed differ for " + name + " or its dependencies"}
	case sv.Insufficient+dp.Insufficient > 0:
		return unknownBadge("Pacto cannot observe whether " + name + " or its dependencies run as declared")
	}
	return BadgeValue{Word: badgeChecked, Tone: BadgeToneOK, Reason: name + " and its dependencies run as declared"}
}
