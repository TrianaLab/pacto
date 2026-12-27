package auditlog

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/ociindex"
)

// Meaning is what one action (io.pacto.action) a writer records means to
// the Audit log: the kind of action its volume strip stacks it under
// (Group), the verbs a person asks about it by ("who approved", Did) and
// what a row reads it as, in the past tense (Words; empty reads as written).
type Meaning struct {
	Group string
	Verbs []string
	Words string
}

// Actions is the Audit log's one vocabulary of actions, keyed by the
// spellings the writers record: a delivery record's operation type
// (deliveryrecord.IndexAnnotations), an approval's decision
// (deliveryrecord.ApprovalAnnotations), an outside-plan record's outcome
// (delivery.OutsidePlan.Action), the evidence the registry index reads
// (ociindex), the CLI's records and the browser demo's past tense. The
// strip (Group), the did filter (Did) and every row's words (Words) read it
// and nothing else; written_test.go fails on a spelling no writer records.
// An action it does not name is GroupOther, answers no verb and reads as
// written.
var Actions = map[string]Meaning{
	"published":         {Group: GroupPublished, Verbs: []string{"published"}},
	"proposed":          {Group: GroupPublished, Verbs: []string{"published"}},
	"imported":          {Group: GroupPublished, Verbs: []string{"published"}},
	"signed":            {Group: GroupPublished, Verbs: []string{"signed"}},
	"evidence recorded": {Group: GroupPublished},
	"exported":          {Group: GroupPublished},
	"sbomAttached":      {Group: GroupPublished, Words: "SBOM attached"},
	"scanAttached":      {Group: GroupPublished, Words: "scan attached"},
	"vexAttached":       {Group: GroupPublished, Words: "VEX statement recorded"},

	"approve":        {Group: GroupApproved, Verbs: []string{"approved"}, Words: "approved"},
	"approved":       {Group: GroupApproved, Verbs: []string{"approved", "decided"}},
	"accept-unknown": {Group: GroupApproved, Words: "accepted the unknowns of"},
	"promote":        {Group: GroupApproved, Verbs: []string{"promoted", "deployed", "decided"}, Words: "promoted"},
	"promoted":       {Group: GroupApproved, Verbs: []string{"promoted", "deployed", "decided"}},
	"provision":      {Group: GroupApproved, Words: "provisioned"},
	"restart":        {Group: GroupApproved, Words: "restarted"},
	"resume":         {Group: GroupApproved, Words: "unfroze"},
	"unfreeze":       {Group: GroupApproved, Verbs: []string{"unfroze"}, Words: "unfroze"},
	"scale-override": {Group: GroupApproved, Words: "scaled"},
	"rotate-secret":  {Group: GroupApproved, Words: "rotated the secret of"},
	"backup":         {Group: GroupApproved, Words: "backed up"},
	"restore":        {Group: GroupApproved, Words: "restored"},

	"pause":    {Group: GroupWaiting, Words: "froze"},
	"freeze":   {Group: GroupWaiting, Verbs: []string{"froze"}, Words: "froze"},
	"rollback": {Group: GroupWaiting, Words: "rolled back"},
	"held":     {Group: GroupWaiting, Words: "waiting"},

	"reject":   {Group: GroupRefused, Verbs: []string{"rejected"}, Words: "rejected"},
	"rejected": {Group: GroupRefused, Verbs: []string{"rejected", "decided"}},
	"refused":  {Group: GroupRefused, Verbs: []string{"rejected", "decided"}},

	"requested": {Group: GroupOther, Verbs: []string{"decided"}},

	"delete-data":      {Group: GroupOther, Verbs: []string{"deleted"}, Words: "deleted the data of"},
	"autonomy":         {Group: GroupOther, Words: "set who approves"},
	"autonomy-ramp":    {Group: GroupOther, Words: "raised who approves"},
	"trust":            {Group: GroupOther, Words: "approved a new signer for"},
	"override":         {Group: GroupOther, Words: "overrode a gate for"},
	"acknowledge":      {Group: GroupOther, Words: "acknowledged"},
	"adopt":            {Group: GroupOther, Words: "adopted"},
	"release":          {Group: GroupOther, Words: "released"},
	"break-glass":      {Group: GroupWaiting, Words: "took emergency access to"},
	"unplanned-change": {Group: GroupWaiting, Words: "recorded an unplanned change to"},

	"outsidePlanAttempted":   {Group: GroupWaiting, Words: "tried a change"},
	"outsidePlanApplied":     {Group: GroupWaiting, Words: "changed"},
	"outsidePlanNotRecorded": {Group: GroupWaiting, Words: "made changes Pacto could not record on"},
	"outsidePlanDelayed":     {Group: GroupWaiting, Words: "made changes not yet recorded on"},
}

// Words is what a row reads action as: its Meaning's words, else the action
// as written; an event that names none was stored.
func Words(action string) string {
	if action == "" {
		return "stored"
	}
	if w := Actions[action].Words; w != "" {
		return w
	}
	return action
}

// Group is the kind of action an event's action is: the one grouping the
// strip's bars (Bucket.Groups) and its legend (facts audit.events.<group>)
// count.
func Group(action string) string {
	if m, ok := Actions[action]; ok {
		return m.Group
	}
	return GroupOther
}

// Verbs is every verb the Audit log answers, each with the kinds an event
// that names no action is found by (a pushed bundle names none): the did
// filter reads it (Filter.Verbs) and the dashboard serves its names as that
// filter's values. The actions a verb finds are the ones whose Meaning names
// it. A verb that names any change (changed, edited) is no verb: it leaves
// the log open.
var Verbs = map[string][]string{
	"approved": nil,
	// decided: every decision about a change on its way through the
	// ladders (requested, approved, rejected, refused, promoted), never a
	// day-2 operation: Delivery's History reads it
	"decided":   nil,
	"rejected":  nil,
	"promoted":  nil,
	"deployed":  nil,
	"froze":     nil,
	"unfroze":   nil,
	"deleted":   nil,
	"published": {"application/vnd.pacto.bundle.", "application/vnd.pacto.block."},
	"signed":    {"application/vnd.dev.sigstore."},
}

// Did reports whether e is one of the events verb names; an unknown verb
// names none.
func Did(verb string, e *ociindex.Entry) bool {
	kinds, ok := Verbs[verb]
	if !ok {
		return false
	}
	if e.Action != "" {
		return slices.Contains(Actions[e.Action].Verbs, verb)
	}
	return slices.ContainsFunc(kinds, func(k string) bool { return strings.HasPrefix(e.Kind, k) })
}

// CheckVerbs refuses a verb the Audit log does not answer, naming the ones it
// does: every surface that takes verbs (the dashboard's did, pacto fleet audit
// --did, pacto_fleet_audit did) asks it.
func CheckVerbs(verbs []string) error {
	for _, v := range verbs {
		if _, ok := Verbs[v]; !ok {
			return fmt.Errorf("the Audit log answers no verb %q: use %s", v, VerbNames())
		}
	}
	return nil
}

// VerbNames is every verb the Audit log answers, sorted and comma-joined, as
// the surfaces that take them name them.
func VerbNames() string { return strings.Join(slices.Sorted(maps.Keys(Verbs)), ", ") }
