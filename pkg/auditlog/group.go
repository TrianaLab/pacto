package auditlog

import "strings"

// The kinds of action the Audit log's volume strip stacks and its legend
// counts, one group per event (Group).
const (
	GroupPublished = "pub"     // published, signed, imported or evidence
	GroupApproved  = "ok"      // approved, promoted or provisioned
	GroupWaiting   = "warn"    // waiting, emergency access or changed without a plan
	GroupRefused   = "err"     // refused
	GroupOther     = "neutral" // retired, deleted and every other action
)

// Groups is every kind of action, in the strip's stacking and legend order:
// each event is in exactly one, so their counts add up to the log's.
var Groups = []string{GroupPublished, GroupApproved, GroupWaiting, GroupRefused, GroupOther}

// actionGroups is the group of each action (io.pacto.action) the registry
// index writes, by its id or its words.
var actionGroups = map[string]string{
	"published": GroupPublished, "signed": GroupPublished, "imported": GroupPublished, "evidence recorded": GroupPublished,
	"proposed": GroupPublished, "exported": GroupPublished, "SBOM attached": GroupPublished, "scan attached": GroupPublished,
	"VEX statement recorded": GroupPublished, "sbomAttached": GroupPublished, "scanAttached": GroupPublished, "vexAttached": GroupPublished,
	"approved": GroupApproved, "promoted": GroupApproved, "provisioned": GroupApproved, "gate verdict": GroupApproved,
	"operated": GroupApproved, "exception approved": GroupApproved, "restarted": GroupApproved, "unfroze": GroupApproved,
	"scaled": GroupApproved, "rotated the secret of": GroupApproved, "backed up": GroupApproved, "restored": GroupApproved,
	"provision": GroupApproved, "promote": GroupApproved, "approve": GroupApproved, "accept-unknown": GroupApproved,
	"froze": GroupWaiting, "rolled back": GroupWaiting, "waiting": GroupWaiting, "changed without a plan": GroupWaiting,
	"break-glass requested": GroupWaiting, "break-glass approved": GroupWaiting, "held": GroupWaiting, "rollback": GroupWaiting,
	"refused": GroupRefused, "reject": GroupRefused,
}

// dayTwoGroups is the group of each day-2 operation type, named by its last
// path segment (delivery.TypeRestart's restart).
var dayTwoGroups = map[string]string{
	"restart": GroupApproved, "resume": GroupApproved, "unfreeze": GroupApproved, "scale-override": GroupApproved,
	"rotate-secret": GroupApproved, "backup": GroupApproved, "restore": GroupApproved, "pause": GroupWaiting, "freeze": GroupWaiting,
}

// Group is the kind of action an event's action is: the one grouping the
// strip's bars (Bucket.Groups) and its legend (facts audit.events.<group>) count.
func Group(action string) string {
	if g, ok := actionGroups[action]; ok {
		return g
	}
	if g, ok := dayTwoGroups[action[strings.LastIndex(action, "/")+1:]]; ok {
		return g
	}
	return GroupOther
}

// groups is a day's action counts by Group, most first.
func groups(actions map[string]int) []Count {
	by := map[string]int{}
	for a, n := range actions {
		by[Group(a)] += n
	}
	return facet(by, nil)
}
