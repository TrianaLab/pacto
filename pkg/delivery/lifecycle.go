package delivery

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// Login freshness is off unless the promoter runs with --auth-freshness:
// then it ignores an approval given more than that long after its author's
// login, and every client asks for a new login once one is older than
// DecisionFreshnessFor, leaving a margin under it. Off, a person decides with
// the session they have.

// DecisionFreshnessFor is how old a login a client lets a person decide with,
// for the login freshness a Stage publishes in status.authFreshness: two
// thirds of it, so a login a person approves with is still fresh when the
// promoter counts it. Zero when the Stage publishes none: no login is too old.
func DecisionFreshnessFor(published string) time.Duration {
	return PublishedFreshness(published) * 2 / 3
}

// PublishedFreshness is the promoter's login freshness as a Stage publishes
// it in status.authFreshness; zero (off) when empty, zero or unreadable.
func PublishedFreshness(published string) time.Duration {
	d, err := time.ParseDuration(published)
	if err != nil || d <= 0 {
		return 0
	}
	return d
}

// ParseAuthTime reads a login time as the apiserver reports it in
// userInfo.extra["delivery.pacto.trianalab.io/auth-time"]: Unix seconds (what structured
// authentication maps from auth_time) or RFC 3339.
func ParseAuthTime(v string) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t, true
	}
	secs, err := strconv.ParseInt(v, 10, 64)
	return time.Unix(secs, 0), err == nil
}

// ApprovalRefusal says why the promoter does not count approval a, created
// at created, on the operation (spec, status and uid), as a code a client
// can show (OwnChange, CannotUpdateWorkload, NotYourTeam, NoOwnerTeam and so
// on) and the reason; both empty when it counts. The promoter asks it before
// it takes an Approval and writes the reason it passed one over to the
// operation; the CLI and the dashboard ask it before they create one, and
// refuse with the reason.
//
// It counts only on a held operation, for its uid and intent, from a person
// who neither asked for the change nor is whoever the asker acts for, who
// may update the Stage's workload (access, a SubjectAccessReview answered),
// in a team the question was routed to (floor.owners), no earlier than the
// operation was last held and, when freshness is not zero, within freshness
// of that person's login. Its decision answers the question asked: once the
// version shipped only an accept or a reject, and a change that needs an
// approval is not cleared by an accepted unknown. It names exactly the
// unknowns it accepts (AcceptsRefusal).
func ApprovalRefusal(spec OperationSpec, st OperationStatus, uid string, a ApprovalSpec, created time.Time, p ClassPolicy, freshness time.Duration, access WorkloadAccess) (code refusal.Code, why string) {
	if code, why = approvalAnswers(spec, st, uid, a); code == "" {
		code, why = approverMay(spec, st, a, created, p, freshness, access)
	}
	if code == "" {
		code, why = AcceptsRefusal(st, a)
	}
	return code, why
}

// ApprovalRefusalAsking is ApprovalRefusal that asks the workload access only
// for an approval every other check lets through, and returns the access it
// asked (zero when it asked none). An approval refused anyway costs no review,
// so a pile of approvals that cannot count never loads the apiserver. Where
// several checks fail, the reason names one that needs no review.
func ApprovalRefusalAsking(spec OperationSpec, st OperationStatus, uid string, a ApprovalSpec, created time.Time, p ClassPolicy, freshness time.Duration, ask func() WorkloadAccess) (code refusal.Code, why string, access WorkloadAccess) {
	if code, why = ApprovalRefusal(spec, st, uid, a, created, p, freshness, WorkloadAccess{Allowed: true}); code != "" {
		return code, why, WorkloadAccess{}
	}
	access = ask()
	code, why = ApprovalRefusal(spec, st, uid, a, created, p, freshness, access)
	return code, why, access
}

// AnsweredTeams is approved plus every team of plan's owners approval a
// answers: what one approval answers of a question asked of several teams.
// An approver a declared approval gate lists is answered only by that person
// or a member of that team, whatever TeamNarrowing says, and one approval
// answers at most one of them, so its count needs as many people.
func AnsweredTeams(p ClassPolicy, plan *Plan, a ApprovalSpec, approved []string) []string {
	out := slices.Clone(approved)
	declared, one := DeclaredApprovers(plan), false
	for _, t := range planOwners(plan) {
		switch {
		case slices.Contains(out, t):
		case !slices.Contains(declared, t):
			if p.InTeams(a.Groups, []string{t}) {
				out = append(out, t)
			}
		case !one && p.namesApprover(a, t):
			out, one = append(out, t), true
		}
	}
	return out
}

// planOwners are the teams plan's question is asked of, nil for none.
func planOwners(plan *Plan) []string {
	if plan == nil {
		return nil
	}
	return plan.Floor.Owners
}

// DeclaredApprovers are the approvers plan's declared approval gates list
// (teams, people or roles), nil for none.
func DeclaredApprovers(plan *Plan) []string {
	if plan == nil {
		return nil
	}
	var out []string
	for _, v := range plan.Verdicts {
		if v.Citation["type"] == "approval" {
			out = append(out, slices.DeleteFunc(strings.Split(v.Citation["approvers"], "\n"), func(s string) bool { return s == "" })...)
		}
	}
	return out
}

// namesApprover reports whether a's author is the approver t a declared
// approval gate lists: the person t, or a member of the team t names (a
// team:<name> is the team name), by the one group rule InTeams reads too
// (contract.GroupNamesTeam).
func (p ClassPolicy) namesApprover(a ApprovalSpec, t string) bool {
	if samePerson(a.By, t) {
		return true
	}
	team := t
	if tm, ok := contract.TeamOfKey(t); ok {
		team = tm
	}
	return slices.ContainsFunc(a.Groups, func(g string) bool { return contract.GroupNamesTeam(g, p.TeamGroupPrefix, team) })
}

// mayAnswer reports whether a's author may answer the question plan asks of
// owners: an approver a declared approval gate lists, or a member of one of
// the other owner teams (InTeams).
func (p ClassPolicy) mayAnswer(plan *Plan, owners []string, a ApprovalSpec) bool {
	declared := DeclaredApprovers(plan)
	if slices.ContainsFunc(declared, func(t string) bool { return p.namesApprover(a, t) }) {
		return true
	}
	rest := slices.DeleteFunc(slices.Clone(owners), func(t string) bool { return slices.Contains(declared, t) })
	return (len(declared) == 0 || len(rest) > 0) && p.InTeams(a.Groups, rest)
}

// TeamsWaiting are the teams of owners that approved does not name: a change
// that breaks consumers of several teams waits for every one of them, so one
// team's approval never ships a change that breaks another team's consumer.
func TeamsWaiting(owners, approved []string) []string {
	return slices.DeleteFunc(slices.Clone(owners), func(t string) bool { return slices.Contains(approved, t) })
}

// approvalAnswers says why a does not answer the question op asks now.
func approvalAnswers(spec OperationSpec, st OperationStatus, uid string, a ApprovalSpec) (refusal.Code, string) {
	floor := Decision("")
	if st.Plan != nil {
		floor = st.Plan.Floor.Decision
	}
	switch {
	case st.Phase != PhaseHeld:
		return refusal.NotHeld, "the operation is not waiting for a decision"
	case a.OperationUID != uid || a.IntentDigest != spec.IntentDigest:
		return refusal.OtherIntent, "it answers another operation or an older intent"
	case !slices.Contains(Decisions, a.Decision):
		return refusal.NotADecision, fmt.Sprintf("%q is not a decision", a.Decision)
	case st.Applied && a.Decision == Approve:
		return refusal.AlreadyShipped, "the version already shipped, so only accept-unknown or reject answers the question now"
	case !st.Applied && a.Decision == AcceptUnknown && floor == Approve:
		return refusal.NeedsApproval, "this change needs an approval, not an accepted unknown"
	}
	return "", ""
}

// AdmitPrincipal says why an operation of class may not be raised as
// spec names its principal, as a catalog code and the reason (both empty
// when it may): an agent names the person it acts for, never
// itself, a service account, a system user or the promoter. The name is asserted, never
// verified; requiring it stops that person approving the change (OwnChange).
// Only proposals are checked: a plan is a preview and names nobody.
func AdmitPrincipal(spec OperationSpec, class ActorClass, p ClassPolicy) (refusal.Code, refusal.Text) {
	switch {
	case class != ClassAgent:
		return "", refusal.Text{}
	case !named(spec):
		return refusal.NoPrincipal, refusal.Sentence("an agent must name the person it acts for (onBehalfOf); that person may not approve this change")
	case samePerson(spec.OnBehalfOf.User, spec.Actor.User):
		return refusal.SelfPrincipal, refusal.Sentence("an agent cannot act on behalf of itself; name the person who asked for this change")
	case strings.HasPrefix(strings.TrimSpace(spec.OnBehalfOf.User), "system:") || samePerson(spec.OnBehalfOf.User, p.ControllerUser):
		return refusal.NotAPerson, refusal.Sentence("the onBehalfOf field names a service account, a system user or the promoter; name the person who asked for this change")
	}
	return "", refusal.Text{}
}

// named says whether spec names a principal.
func named(spec OperationSpec) bool {
	return spec.OnBehalfOf != nil && refusal.PersonNamed(spec.OnBehalfOf.User) // a placeholder names nobody (R10-30)
}

// samePerson compares two user names the way a person reads them. The
// on-behalf-of name is asserted text, so " Dana@Example.com" still names
// dana@example.com, and an authenticator's username prefix does not tell
// one person from another: "oidc:dana@example.com" is dana@example.com
// signed in through another client. The rules that keep the asker from
// deciding fail closed. An empty name is nobody, so it matches no one.
func samePerson(a, b string) bool {
	a, b = strings.ToLower(strings.TrimSpace(a)), strings.ToLower(strings.TrimSpace(b))
	return a != "" && (a == b || unprefixed(a) == unprefixed(b) && unprefixed(a) != "")
}

// unprefixed is name without the "<prefix>:" an authenticator puts before
// the claim it reads (oidc:, github:), when there is one.
func unprefixed(name string) string {
	prefix, rest, ok := strings.Cut(name, ":")
	if !ok || prefix == "" || strings.ContainsAny(prefix, "@/") {
		return name
	}
	return rest
}

// AskedBy reports whether user asked for the change spec describes: its
// actor, or the person an agent named it acts for, under any spelling of
// their name. That person never decides it.
func AskedBy(spec OperationSpec, user string) bool {
	return samePerson(user, spec.Actor.User) || spec.OnBehalfOf != nil && samePerson(user, spec.OnBehalfOf.User)
}

// askerMay says why a may not decide op for who asked for it: the person
// who asked never decides, and an agent's change that names nobody it acts
// for (admitted before that was required) has nobody who may.
func askerMay(spec OperationSpec, st OperationStatus, a ApprovalSpec) (refusal.Code, string) {
	switch {
	case st.ActorClass == ClassAgent && !named(spec):
		return refusal.NoPrincipal, "an agent raised this change without naming the person it acts for, so nobody may approve it; propose it again with onBehalfOf"
	case AskedBy(spec, a.By):
		return refusal.OwnChange, a.By + " asked for this change, so someone else must decide it"
	}
	return "", ""
}

// approverMay says why whoever gave a may not decide op.
func approverMay(spec OperationSpec, st OperationStatus, a ApprovalSpec, created time.Time, p ClassPolicy, freshness time.Duration, access WorkloadAccess) (refusal.Code, string) {
	var owners []string
	if st.Plan != nil {
		owners = st.Plan.Floor.Owners
	}
	held, _ := time.Parse(time.RFC3339, st.Times.Held)
	login, ok := ParseAuthTime(a.AuthTime)
	age := created.Sub(login)
	if code, why := askerMay(spec, st, a); code != "" {
		return code, why
	}
	if code, why := personMay(a, p, access); code != "" {
		return code, why
	}
	switch {
	case len(owners) == 0 && p.RequireOwnerTeam:
		return refusal.NoOwnerTeam, "no team is declared for this service, so nobody may answer and only break-glass can override; declare service.owner"
	case !p.mayAnswer(st.Plan, owners, a):
		return refusal.NotYourTeam, fmt.Sprintf("%s is not in a team this question is asked of (%s)", a.By, strings.Join(owners, ", "))
	case created.Before(held):
		return refusal.AskedAgain, "it was given before the question was last asked"
	case freshness > 0 && (!ok || age < -time.Minute || age > freshness):
		return refusal.FreshLoginRequired, fmt.Sprintf("%s's login was not within %s of the decision; sign in again", a.By, freshness)
	}
	return "", ""
}

// personMay says why the author of a may not decide: only a person who may
// update the Stage's workload does, and a review nobody could ask never says
// yes.
func personMay(a ApprovalSpec, p ClassPolicy, access WorkloadAccess) (refusal.Code, string) {
	id := Identity{User: a.By, Groups: a.Groups}
	switch {
	case !p.IsHuman(id):
		// A break-glass group makes no agent a person: name what does.
		q := p
		q.BreakGlassGroups = nil
		_, source := q.ClassifyBy(id)
		return refusal.AgentsMayNotApprove, "agents cannot approve: " + a.By + " is " + sourcePhrase(source)
	case access.Unverified != "":
		return refusal.ApproverUnverified, "Pacto could not ask whether " + a.By + " may " + access.Phrase() + ": " + access.Unverified
	case !access.Allowed:
		return refusal.CannotUpdateWorkload, a.By + " cannot " + access.Phrase() + ", and only people who may update the workload decide its changes"
	}
	return "", ""
}

// sourcePhrase names how an identity was classified as an agent, in a
// sentence.
func sourcePhrase(s ClassSource) string {
	switch s {
	case ClassByController:
		return "the promoter"
	case ClassByServiceAccount:
		return "a service account"
	case ClassByAgentGroup:
		return "in an agent group"
	case ClassByOutsideHumanGroups:
		return "outside the human groups"
	case ClassBySignerURI:
		return "a signer whose certificate names a workload or an address outside the approvers' domain"
	}
	return "a system user"
}

// Caps on the Stage's digest memories.
// ponytail: bounded caches, ceiling 10 verified and 50 failed digests per Stage;
// derive both from history once records exist (M5).
const (
	MaxVerified      = 10
	MaxFailedDigests = 50
	MaxPublished     = 50
	MaxOffered       = 50
	MaxRolledBack    = 50
	// MaxAcknowledged is how many upstream stand-ins a Stage remembers a
	// person acknowledged.
	MaxAcknowledged = 50
	// MaxConcluded is how many conclusions a Stage remembers: a retry of
	// a failed status write comes long before that many more conclude.
	MaxConcluded = 20
)

// CitedOp is what rollback admission needs to know about the operation a
// rollback undoes.
type CitedOp struct {
	UID     string
	Type    string
	Applied bool
	Pointer PointerChange
}

// AdmitRollback checks a rollback is bound to the operation it undoes: from is
// that operation's after and the Stage's pointer, to is its before and never a
// failed digest. Only a person or break-glass undoes a rollback or an override
// with one: for anyone else that is a promote. An agent rolling back a frozen
// Stage must cite a Fail verdict.
// It returns the refusal reason, or "" when the rollback is admissible.
func AdmitRollback(spec OperationSpec, status StageStatus, cited *CitedOp, class ActorClass) (refusal.Code, refusal.Text) {
	switch {
	case cited == nil:
		return refusal.UnboundRollback, refusal.Sentence("the field params.undoes names no operation on this Stage")
	case !cited.Applied:
		return refusal.UnboundRollback, refusal.Sentence("the cited operation never moved the pointer")
	case spec.Params.From != cited.Pointer.After || spec.Params.From != status.Pointer:
		return refusal.UnboundRollback, refusal.Sentence("the field from must be the cited operation's after and the Stage's pointer")
	case spec.Params.To != cited.Pointer.Before:
		return refusal.UnboundRollback, refusal.Sentence("the field to must be the cited operation's before; anything else is a promote")
	case spec.Params.To == "":
		return refusal.UnboundRollback, refusal.Sentence("the cited operation started from an empty Stage, so there is nothing to roll back to")
	case !mayUndo(cited.Type, class):
		return refusal.UnboundRollback, refusal.Sentence("undoing a rollback or override is a promote; propose it")
	case slices.Contains(status.FailedDigests, spec.Params.To):
		return refusal.FailedDigest, refusal.Sentence("a rollback may never target a failed digest")
	case status.Frozen && class == ClassAgent && (spec.Cause == nil || spec.Cause.Verdict == nil || spec.Cause.Verdict.Result != Fail):
		return refusal.StageFrozen, refusal.Sentence("an agent rollback on a frozen Stage needs a Fail verdict as its cause")
	}
	return "", refusal.Text{}
}

// mayUndo reports whether class may roll back an operation of type typ. A
// rollback has no pre-gates, so undoing a person's rollback or an override
// would ship again the version they removed with nobody asked: only a person
// or break-glass undoes anything but a promote.
func mayUndo(typ string, class ActorClass) bool {
	return typ == TypePromote || class == ClassHuman || class == ClassBreakGlass
}

// SetsAutoHold reports whether concluding this operation should put an
// auto-hold on the Stage: a rollback a person or agent chose, or a promote of a
// digest the Stage already verified, older or newer. Either way automation
// must not undo the choice. A person's promote of a digest the Stage has not
// verified clears it.
func SetsAutoHold(spec OperationSpec, class ActorClass, status StageStatus) bool {
	if class == ClassController {
		return false
	}
	switch spec.Type {
	case TypeRollback:
		return true
	case TypePromote:
		return slices.Contains(status.Verified, spec.Params.To)
	}
	return false
}

// AddDigest appends d to list once, keeping the newest max entries.
func AddDigest(list []string, d string, max int) []string {
	list = slices.DeleteFunc(slices.Clone(list), func(x string) bool { return x == d })
	list = append(list, d)
	if len(list) > max {
		list = list[len(list)-max:]
	}
	return list
}

// RemoveDigest removes d from list.
func RemoveDigest(list []string, d string) []string {
	return slices.DeleteFunc(slices.Clone(list), func(x string) bool { return x == d })
}

// NewestCandidate picks the version auto-promotion would ship. From an
// OCIRepository it is the digest of its current artifact revision, unless this
// Stage already verified it (a tag moved back to an old digest is not a new
// version, and automation never ships an old one) or it is not in Published;
// from an upstream Stage it is
// the newest digest that Stage offers (it passed pacto.published there and
// verified) that failed neither there nor here. It returns ""
// when there is nothing new: the Stage already runs it or it failed here.
func NewestCandidate(status StageStatus, ociRevision string, upstream *StageStatus) string {
	cand := ""
	if upstream != nil {
		for _, d := range slices.Backward(upstream.Verified) {
			if slices.Contains(upstream.Offered, d) && !slices.Contains(upstream.FailedDigests, d) && !slices.Contains(status.FailedDigests, d) {
				cand = d
				break
			}
		}
	} else if cand = RevisionDigest(ociRevision); slices.Contains(status.Verified, cand) || !slices.Contains(status.Published, cand) {
		return "" // already shipped, or never verified as published
	}
	if cand == status.Pointer || slices.Contains(status.FailedDigests, cand) {
		return ""
	}
	return cand
}

// VerifyWindow is the Stage's verify window, defaulting to DefaultVerifyWindow.
func VerifyWindow(spec StageSpec) time.Duration {
	return durationOr(spec.Gates.Verify.Window, DefaultVerifyWindow)
}

// RecheckInterval is how often the Stage's verify gates run again on a shipped
// version, defaulting to DefaultRecheck.
func RecheckInterval(spec StageSpec) time.Duration {
	return durationOr(spec.Gates.Verify.Recheck, DefaultRecheck)
}

// SetCondition puts c in conds in place of the condition of its type, keeping
// that one's transition time while the status is the same, and says whether
// anything changed. It never edits conds.
func SetCondition(conds []Condition, c Condition, now time.Time) ([]Condition, bool) {
	c.LastTransitionTime = now.UTC().Format(time.RFC3339)
	for i, x := range conds {
		if x.Type != c.Type {
			continue
		}
		if x.Status == c.Status {
			c.LastTransitionTime = x.LastTransitionTime
		}
		if x == c {
			return conds, false
		}
		out := slices.Clone(conds)
		out[i] = c
		return out, true
	}
	return append(slices.Clone(conds), c), true
}

// passedPublished reports whether pacto.published passed: a version a person
// accepted on an unknown published verdict is never offered downstream.
func passedPublished(vs []Verdict) bool {
	return slices.ContainsFunc(vs, func(v Verdict) bool {
		return v.Gate == GatePublished && v.Result == Pass
	})
}

// Conclusion is how an operation ended, as ApplyEffects needs it.
type Conclusion struct {
	Outcome      Outcome
	Verification Verification
	// Reason is "Code: message".
	Reason string
	// Freeze says the conclusion itself freezes the Stage, for Reason.
	Freeze bool
	// At is when the operation concluded: a verified one stamps
	// StageStatus.VerifiedAt with it.
	At time.Time
}

// ApplyEffects updates a Stage's memories for the operation name (uid, spec,
// status) that concluded as c: what verified, failed, is offered downstream,
// auto-hold and freezes. The promoter applies it in the compare-and-swap that
// concludes, and the WASM demo applies the same rules.
func ApplyEffects(s *StageStatus, name, uid string, spec OperationSpec, st OperationStatus, c Conclusion) {
	to := spec.Params.To
	if st.Applied {
		switch {
		case SetsAutoHold(spec, st.ActorClass, *s):
			s.AutoHold = true
		case spec.Type == TypePromote && st.ActorClass == ClassHuman:
			s.AutoHold = false
		}
	}
	switch c.Outcome {
	case Succeeded:
		succeeded(s, name, spec, st, c)
	case Rejected:
		// A refused automatic rollback must not leave the failed version
		// running unwatched: a person decides.
		if spec.Type == TypeRollback && st.ActorClass == ClassController {
			c.Freeze, c.Reason = true, "the automatic rollback was refused: "+c.Reason
		}
	case Failed:
		s.FailedDigests = AddDigest(s.FailedDigests, to, MaxFailedDigests)
		s.Verified = RemoveDigest(s.Verified, to)
		c = failed(s, uid, spec, st, c)
	}
	if c.Freeze {
		s.Frozen, s.FrozenReason = true, name+": "+c.Reason
	}
}

func succeeded(s *StageStatus, name string, spec OperationSpec, st OperationStatus, c Conclusion) {
	if c.Verification == Verified {
		s.Verified = AddDigest(s.Verified, spec.Params.To, MaxVerified)
		if !c.At.IsZero() {
			s.VerifiedAt = c.At.UTC().Format(time.RFC3339)
		}
		if spec.Type == TypePromote && passedPublished(st.Verdicts) {
			s.Offered = AddDigest(s.Offered, spec.Params.To, MaxOffered)
		}
	}
	switch {
	case spec.Type == TypeAutonomy:
		changeLevel(s, spec)
	case spec.Type == TypeUnfreeze:
		s.Frozen, s.FrozenReason, s.AutoHold = false, "", false
	case spec.Type == TypePause:
		s.PausedReason = name + ": " + cmp.Or(spec.Reason, "paused")
	case spec.Type == TypeResume:
		s.PausedReason = ""
	case spec.Type == TypeAcknowledge:
		s.UpstreamAcknowledged = AddDigest(s.UpstreamAcknowledged, spec.Params.Record, MaxAcknowledged)
	case spec.Type == TypeFreeze && !s.Frozen:
		// A freeze a failed re-check raised finds the Stage frozen already,
		// with that check's reason, which it keeps.
		// R6-05 (RC10): the reason names the person who froze it, never only the operation
		s.Frozen, s.FrozenReason = true, name+": frozen"+byActor(spec)+": "+spec.Reason
	}
}

// byActor is " by <user>" for the person an operation was asked by, "" when it names none.
func byActor(spec OperationSpec) string {
	if spec.Actor.User == "" {
		return ""
	}
	return " by " + spec.Actor.User
}

// failed is how a failed operation ends on the Stage: its one automatic
// rollback counted, or a freeze when nothing can be rolled back to.
func failed(s *StageStatus, uid string, spec OperationSpec, st OperationStatus, c Conclusion) Conclusion {
	switch {
	case spec.Type != TypePromote:
		c.Freeze, c.Reason = true, "a "+spec.Type+" failed: "+c.Reason
	case st.Pointer.Before == "":
		c.Freeze, c.Reason = true, "the first version failed, so there is nothing to roll back to"
	case slices.Contains(s.FailedDigests, st.Pointer.Before):
		c.Freeze, c.Reason = true, "the version before it failed here too, so there is nothing safe to roll back to"
	default:
		s.RolledBack = AddDigest(s.RolledBack, uid, MaxRolledBack)
	}
	return c
}

// changeLevel moves the Stage to the level an autonomy operation names. Leaving
// observe adopts what GitOps' source reports as the pointer: Pacto must know
// what runs before it owns the pointer, and a promote from an empty pointer
// would compare the new version with itself.
func changeLevel(s *StageStatus, spec OperationSpec) {
	if Level(spec.Params.From) == LevelObserve && s.ObservedRevision != nil {
		s.Pointer = s.ObservedRevision.Digest
	}
	// Evidence is earned on a level: a change restarts the count. Concluded
	// restarts at this operation's entry (ProposeLevel); the shadow
	// window restarts when the Stage observes again.
	s.Level, s.Proposal = Level(spec.Params.To), nil
	if s.Level == LevelObserve {
		// GitOps owns the pointer again, so the old one is cleared: kept, it
		// would read as an edit outside Pacto once the applyRef is labelled
		// to leave observe (witness).
		s.Shadow, s.Pointer = nil, ""
	}
}

// LevelRefusal says why an autonomy operation may not move the Stage now, or
// "": the level moved since it was planned, or it leaves observe with no
// observed digest to adopt or while an operation holds the pointer. The promoter checks it in the compare-and-swap
// that concludes the operation.
func LevelRefusal(spec OperationSpec, stage StageSpec, st StageStatus) string {
	switch cur := CurrentLevel(stage, st); {
	case Level(spec.Params.From) != cur:
		return "LevelMoved: from is " + spec.Params.From + " but the Stage is on " + string(cur)
	case cur == LevelObserve &&
		(st.ObservedRevision == nil || !isDigest(st.ObservedRevision.Digest)):
		return "NoObservedDigest: GitOps' source reports no digest, so there is no pointer to adopt"
	case cur == LevelObserve && st.Locks[FacetPointer] != "":
		return "PointerBusy: operation " + st.Locks[FacetPointer] + " holds the pointer, so it cannot be adopted now"
	}
	return ""
}

// DecisionNoteRefusal refuses a rejection whose note says no reason, by the
// one reason rule (validation.ReasonRefusal): a rejection is recorded with
// why. Every surface that writes a decision asks it before it writes; the
// promoter counts the decisions already recorded as they are.
func DecisionNoteRefusal(decision Decision, note string) *refusal.Refusal {
	if decision != Reject {
		return nil
	}
	return validation.ReasonRefusal("note", "why you reject it", note)
}
