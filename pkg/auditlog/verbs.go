package auditlog

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// Meaning is what one action (io.pacto.action) a writer records means to
// the Audit log: the kind of action its volume strip stacks it under
// (Group), the verbs a person asks about it by ("who approved", Did), what a
// row reads it as, in the past tense (Words; empty reads as written), what
// an operation of it is called (Noun: "Restart"; empty for an action no
// operation runs), what a person asks for to run one (Ask: "Back up now";
// empty is its Noun) and the kinds of record it makes (Is: IsOperation,
// IsOutsidePlan). The dashboard reads it mirrored (pkg/dashboard
// TestActionsMirror, frontend/src/lib/generated/actions.json), never a table
// of its own.
type Meaning struct {
	Group string
	Verbs []string
	Words string
	Noun  string
	Ask   string
	Is    []string
}

// The kinds of record an action makes (Meaning.Is).
const (
	// IsOperation: a day-2 operation on what runs (a restart, a freeze, a
	// backup), its own record, never a promotion
	IsOperation = "operation"
	// IsOutsidePlan: a change written straight to the cluster, not through a
	// published plan (deliveryrecord.OutsidePlanAnnotations)
	IsOutsidePlan = "outsidePlan"
)

// Actions is the Audit log's one vocabulary of actions, keyed by the
// spellings the writers record: a delivery record's operation type
// (deliveryrecord.IndexAnnotations), an approval's decision
// (deliveryrecord.ApprovalAnnotations), an outside-plan record's outcome
// (delivery.OutsidePlan.Action), the evidence the registry index reads
// (ociindex), the CLI's records and the browser demo's past tense. The
// strip (Group), the did filter (Did) and every row's words (Words) read it
// and nothing else; written_test.go fails on a spelling no writer records
// and on an action a writer records that it does not name. An action it
// does not name (a record older than its writer's spelling) is GroupOther,
// answers no verb and reads as written.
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
	"promote":        {Group: GroupApproved, Verbs: []string{"promoted", "deployed", "decided"}, Words: "promoted", Noun: "Promotion", Ask: "Promote"},
	"promoted":       {Group: GroupApproved, Verbs: []string{"promoted", "deployed", "decided"}},
	"provision":      {Group: GroupApproved, Words: "provisioned"},
	"restart":        {Group: GroupOperation, Words: "restarted", Noun: "Restart", Is: op},
	"resume":         {Group: GroupOperation, Words: "unfroze", Noun: "Unfreeze", Is: op},
	"unfreeze":       {Group: GroupOperation, Verbs: []string{"unfroze"}, Words: "unfroze", Noun: "Unfreeze", Is: op},
	"scale-override": {Group: GroupOperation, Words: "scaled", Noun: "Scale", Is: op},
	"rotate-secret":  {Group: GroupOperation, Words: "rotated the secret of", Noun: "Secret rotation", Ask: "Rotate secret", Is: op},
	"backup":         {Group: GroupOperation, Words: "backed up", Noun: "Backup", Ask: "Back up now", Is: op},
	"restore":        {Group: GroupOperation, Words: "restored", Noun: "Restore", Is: op},

	"pause":    {Group: GroupOperation, Words: "froze", Noun: "Freeze", Is: op},
	"freeze":   {Group: GroupOperation, Verbs: []string{"froze"}, Words: "froze", Noun: "Freeze", Is: op},
	"rollback": {Group: GroupWaiting, Words: "rolled back", Noun: "Roll back"},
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
	"break-glass":      {Group: GroupWaiting, Words: "took emergency access to", Noun: "Emergency access"},
	"unplanned-change": {Group: GroupWaiting, Words: "recorded an unplanned change to"},

	"outsidePlanAttempted":   {Group: GroupWaiting, Words: "tried a change", Is: outside},
	"outsidePlanApplied":     {Group: GroupWaiting, Words: "changed", Is: outside},
	"outsidePlanNotRecorded": {Group: GroupWaiting, Words: "made changes Pacto could not record on", Is: outside},
	"outsidePlanDelayed":     {Group: GroupWaiting, Words: "made changes not yet recorded on", Is: outside},

	"evidenceAccepted": {Group: GroupPublished, Words: "recorded evidence for"},
	"source":           {Group: GroupPublished, Words: "published the source"},

	"approved a backup of":   {Group: GroupApproved},
	"approved a restore of":  {Group: GroupApproved},
	"rejected a backup of":   {Group: GroupRefused},
	"rejected a restore of":  {Group: GroupRefused},
	"asked for a backup of":  {Group: GroupOther},
	"asked for a restore of": {Group: GroupOther},
	"asked for a change to":  {Group: GroupOther},
	"saved a draft of":       {Group: GroupOther},
	"withdrew the draft":     {Group: GroupOther},
	"withdrew the draft of":  {Group: GroupOther},
	"withdrawn":              {Group: GroupOther, Words: "withdrew"},
	"claimed":                {Group: GroupOther},

	// what a delivery record a writer names no action for is indexed under:
	// its kind (deliveryrecord.KindAction)
	"approval":         {Group: GroupApproved, Words: "recorded a decision on"},
	"intent":           {Group: GroupOther, Words: "recorded the intent to change"},
	"pin":              {Group: GroupOther, Words: "pinned the signer of"},
	"join":             {Group: GroupOther, Words: "joined"},
	"groupMapping":     {Group: GroupOther, Words: "mapped the groups of"},
	"refusal":          {Group: GroupRefused, Words: "refused an apply to"},
	"publishRefusal":   {Group: GroupRefused, Words: "refused a publish of"},
	"ladder":           {Group: GroupOther, Words: "recorded the ladder of"},
	"request":          {Group: GroupOther, Words: "asked for a change to"},
	"outcome":          {Group: GroupOther, Words: "recorded the outcome of"},
	"provisionIntent":  {Group: GroupOther, Words: "asked to provision"},
	"provisionRefusal": {Group: GroupRefused, Words: "refused to provision"},
	"outsidePlan":      {Group: GroupWaiting, Words: "changed outside a plan"},
	"retired":          {Group: GroupOther},
	"removed":          {Group: GroupOther},
}

var op, outside = []string{IsOperation}, []string{IsOutsidePlan}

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

// AcceptedWords is what an approval accepted (Event.Accepted, gate/check each), in the words a row reads after its
// object: "accepting the unknown of the vulnerability check gate (pacto.vulnerabilities)", each gate by its one label
// (delivery.StepGateLabel); "" when it accepted none.
func AcceptedWords(accepted []string) string {
	if len(accepted) == 0 {
		return ""
	}
	return "accepting the " + words.Plural(len(accepted), "unknown", "unknowns") + " " + checksSaid(accepted)
}

// ApprovedPastWords is what an approval approved past (Event.ApprovedPast, gate/check each), in AcceptedWords' form:
// "approving past the failure of the progressive rollout gate (pacto.errorbudget)"; "" when it approved past none.
func ApprovedPastWords(past []string) string {
	if len(past) == 0 {
		return ""
	}
	return "approving past the " + words.Plural(len(past), "failure", "failures") + " " + checksSaid(past)
}

// GatesWords are the gates an approval names as signed (Event.Gates, gate/check=Result each), one line per gate as the
// decision page lists them: each step gate once, by its one label (delivery.StepGateLabel, so two checks filed under one
// gate never read as two gates of one name), with the worst result of its checks and, when one of them is named by a
// person (a gate block, a provider), each named check's own: "The verification gate: Fail (smoke Fail)". A built-in
// pacto.* id is never said (W9 cold approver). A pre-gate every promote runs and no step draws (no gate: pacto.published,
// pacto.applier) is no gate a person decides on, so it is left out. action is the event's: a decision's record is
// itself the Approval gate's result, so it closes the list. nil for none.
func GatesWords(gates []string, action string) []string {
	type row struct {
		label, worst string
		named        []string
	}
	var rows []*row
	by := map[string]*row{}
	for _, g := range gates {
		name, result, _ := strings.Cut(g, "=")
		gate, check, filed := strings.Cut(name, "/")
		if !filed || gate == "" {
			continue
		}
		label := delivery.StepGateLabel(gate)
		r := by[label]
		if r == nil {
			r = &row{label: label, worst: result}
			by[label] = r
			rows = append(rows, r)
		}
		r.worst = string(delivery.Worst([]delivery.Verdict{{Result: delivery.Result(r.worst)}, {Result: delivery.Result(result)}}))
		if !strings.HasPrefix(check, "pacto.") {
			r.named = append(r.named, check+" "+result)
		}
	}
	rank := func(label string) int { // the step's own order (delivery.StepGateOrder), by label: a group reads as its first gate
		i := slices.IndexFunc(delivery.StepGateOrder, func(t string) bool { return delivery.StepGateLabel(t) == label })
		return cmp.Or(i+1, len(delivery.StepGateOrder)+1)
	}
	slices.SortStableFunc(rows, func(a, b *row) int { return cmp.Compare(rank(a.label), rank(b.label)) })
	var out []string
	for _, r := range rows {
		said := "The" + strings.TrimPrefix(r.label, "the") + ": " + r.worst
		if len(r.named) > 0 {
			said += " (" + strings.Join(r.named, ", ") + ")"
		}
		out = append(out, said)
	}
	if len(out) > 0 && decisionActions[action] {
		out = append(out, "The"+strings.TrimPrefix(delivery.StepGateLabel(delivery.StepGatePerson), "the")+": this record is the decision")
	}
	return out
}

// decisionActions are the actions of a person's decision on a change: its record is the Approval gate's result.
var decisionActions = map[string]bool{"approve": true, "approved": true, "reject": true, "rejected": true, "accept-unknown": true, "approval": true}

// checksSaid is gate/check names joined as a row reads them: "of <what>" each (delivery.UnknownSaid), a check no step
// gate files as itself.
func checksSaid(accepted []string) string {
	parts := make([]string, len(accepted))
	for i, a := range accepted {
		gate, check, ok := strings.Cut(a, "/")
		if !ok {
			parts[i] = a // a check no step gate files
			continue
		}
		parts[i] = "of " + delivery.UnknownSaid(delivery.UnknownCheck{Gate: gate, Check: check})
	}
	list := parts[0]
	if n := len(parts); n > 1 {
		list = strings.Join(parts[:n-1], ", ") + " and " + parts[n-1]
	}
	return list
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
