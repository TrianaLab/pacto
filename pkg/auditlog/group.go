package auditlog

// The kinds of action the Audit log's volume strip stacks and its legend
// counts, one group per event (Group).
const (
	GroupPublished = "pub"     // published, signed, imported or evidence
	GroupApproved  = "ok"      // approved, promoted or provisioned
	GroupOperation = "op"      // restarted, scaled, frozen, backed up or restored (R11-08: never counted with the decisions)
	GroupWaiting   = "warn"    // waiting, emergency access or changed without a plan
	GroupRefused   = "err"     // refused
	GroupOther     = "neutral" // retired, deleted and every other action
)

// Groups is every kind of action, in the strip's stacking and legend order:
// each event is in exactly one, so their counts add up to the log's.
var Groups = []string{GroupPublished, GroupApproved, GroupOperation, GroupWaiting, GroupRefused, GroupOther}

// groups is a day's action counts by Group, most first.
func groups(actions map[string]int) []Count {
	by := map[string]int{}
	for a, n := range actions {
		by[Group(a)] += n
	}
	return facet(by, nil)
}
