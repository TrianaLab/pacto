package facts

import (
	"cmp"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// The one permission result per person and object (convergence round 2,
// frontend-data item 20, RC02, R11-16): what the caller may do with what one
// team owns, decided here once for every surface (the dashboard's Act, its
// rows, its toasts, the CLI and MCP), never in a client. person.actions and
// person.refused answer one Stage's operations; person.may answers every
// other object by its owning team and the verb asked.

// Caller is who reads: how the dashboard identifies people (local, shared,
// open or none), whether the caller is an agent and the teams they are on.
type Caller struct {
	Mode  string
	Agent bool
	// Teams are the caller's teams, each once, by the owner key the fleet keys it by (team:commerce-team when a contract
	// names it so): the person scope of todo.own.*, and every permission reads each in contract.TeamName's one form (RC38).
	Teams []string
	// User is the caller's identity, as a draft names its author: withdraw is the author's (R12-10, RC02).
	User string `json:",omitempty"`
}

// OnTeam reports whether the caller is on team (a name or an owner key, in any spelling): the one comparison every reader
// of Teams makes (RC38), so a permission and a scope of the caller's own teams never disagree on team:commerce-team.
func (c Caller) OnTeam(team string) bool {
	return slices.ContainsFunc(c.Teams, func(t string) bool { return contract.SameTeam(t, team) })
}

// draftVerbs are the verbs a draft can carry: the owning team reviews it and publishes it.
var draftVerbs = map[string]bool{"publish": true, "edit": true, "own": true, "declare": true, "create": true, "grant": true, "remove": true}

func init() {
	// object: <owner>|<verb>; owner "" is an object Pacto reads no owner of. @<ref>|<verb> names the object instead of its
	// owner (R13-01, RC85): the owner is ObjectOwner's, so no page computes it, and an object nobody owns reads unowned
	// (claimable), never noowner. One row, query-encoded: allowed (true or
	// false), ask (draft, access-request, contact or ""), who (the team that may act) and why (change, view, propose,
	// agent, noowner, request): the reason a page words.
	defs["person.may"] = Def{Unit: "answer", Scopes: []string{sObject}, AnyObject: true, rows: live(personMay), person: true, fleet: OwnFigure}
	liveKeys["person.may"] = true
}

// personMay answers object <owner>|<verb>, or <owner>|<verb>|<op>|<phase>|<by> for an operation on an object in a state
// (convergence round 4, item 13, RC02): then the row also says why the operation does not apply to that state at all
// (na, Applies), which hides it for everyone before any permission is asked.
func personMay(in Input, s Scope) ([]string, bool, error) {
	parts := strings.SplitN(s.Object, "|", 5)
	owner, verb := parts[0], ""
	if len(parts) > 1 {
		verb = parts[1]
	}
	if in.Live == nil || in.Live.Caller == nil {
		return nil, false, nil
	}
	var m May
	if verb == "withdraw" {
		// withdraw is answered by who proposed the draft (by, the fifth part) and by the target's owner (MayWithdraw)
		// <author>|withdraw (a confirm whose plan names the author as its owner) names no target
		author, target, known := owner, May{}, true
		if len(parts) == 5 || strings.HasPrefix(owner, "@") {
			author = ""
			if len(parts) == 5 {
				author = parts[4]
			}
			target, known = mayOn(in, owner, "remove")
		}
		if !known && AgentActor(author) {
			return nil, false, nil
		}
		m = MayWithdraw(*in.Live.Caller, author, target)
	} else {
		var known bool
		if m, known = mayOn(in, owner, verb); !known {
			return nil, false, nil
		}
	}
	if len(parts) == 5 {
		m.NA = Applies(parts[2], parts[3], parts[4])
	}
	return []string{m.Encode()}, true, nil
}

// mayOn is MayOf on owner, or MayOfObject on the object an @<ref> owner names (R13-01): known is false while Pacto cannot
// tell who owns that object.
func mayOn(in Input, owner, verb string) (May, bool) {
	ref, ok := strings.CutPrefix(owner, "@")
	if !ok {
		return MayOf(*in.Live.Caller, owner, verb), true
	}
	o := ObjectOwner(in.Q, in.Live.Caller, ref)
	if !o.Known {
		return May{}, false
	}
	return MayOfObject(*in.Live.Caller, o, verb), true
}

// AgentActor reports whether actor, as a draft names its author, is an agent: agent:<name> (an unsigned draft, or one an
// agent identity signed) or a Kubernetes service account.
func AgentActor(actor string) bool {
	return strings.HasPrefix(actor, "agent:") || strings.HasPrefix(actor, "system:serviceaccount:")
}

// MayWithdraw is the one author rule for withdrawing a draft (R12-10, extended): its author withdraws it, whichever team
// owns what it changes (MayOf, verb withdraw); a draft an agent proposed is person-gated, so the person accountable for its
// target, one who may remove what the target's owner owns (target, MayOf with verb remove on that owner), may also withdraw
// it, and one who may not is told that team.
func MayWithdraw(c Caller, author string, target May) May {
	m := mayWithdraw(c, author)
	if m.Allowed || m.Why != "author" || !AgentActor(author) {
		return m
	}
	if target.Allowed && target.Why == "change" {
		return May{Allowed: true, Who: target.Who, Why: "change"}
	}
	return May{Who: target.Who, Why: "agentdraft"}
}

// Applies is why op does not apply to an object whose state word is phase and that by proposed ("pacto" for a change Pacto
// proposed itself), or "" when it applies: a cluster already available takes no approval, a decided change no decision and
// a change Pacto proposed no withdrawal. op is an operation id or a confirm action's prefix (approve:<ns>/<name>).
func Applies(op, phase, by string) string {
	p := strings.ToLower(phase)
	decided := func() string {
		switch p {
		case "approved", "rejected", "running", "succeeded", "failed", "done", "cancelled", "withdrawn":
			return "It is " + p + " already, so there is nothing left to decide."
		}
		return ""
	}
	notYours := func() string {
		if by == "pacto" {
			return "Pacto proposed this change itself, so there is no request of yours to withdraw."
		}
		return ""
	}
	prefix, _, _ := strings.Cut(op, ":")
	switch {
	case op == "fleetClusterApprove":
		switch p {
		case "available", "joined", "ready", "connected":
			return "The cluster is " + p + " already, so there is nothing to approve."
		}
	case op == "deliveryCancel" || prefix == "withdraw" && strings.Contains(op, ":"):
		return cmp.Or(notYours(), decided())
	case op == "deliveryDecide" || strings.Contains(op, ":") && (prefix == "approve" || prefix == "hold" || prefix == "reject"):
		return decided()
	}
	return ""
}

// May is one permission result.
type May struct {
	Allowed  bool
	Ask, Who string
	// Why is the reason's kind: change, view, propose, agent, noowner, request, author (withdraw: who proposed it may) or
	// agentdraft (withdraw of a draft an agent proposed: the team that owns its target may).
	Why string
	// NA is why the operation asked does not apply to its object's state ("" when it applies, or none was asked).
	NA string
}

// Encode is m as a query-encoded row.
func (m May) Encode() string {
	v := url.Values{"allowed": {strconv.FormatBool(m.Allowed)}, "ask": {m.Ask}, "who": {m.Who}, "why": {m.Why}}
	if m.NA != "" {
		v.Set("na", m.NA)
	}
	return v.Encode()
}

// claimVerbs are what a person on a team may do to an object nobody owns: claim it (own, declare) and publish or edit
// it, which names their team its owner. Deciding, operating and removing it wait for an owner.
var claimVerbs = map[string]bool{"own": true, "declare": true, "publish": true, "edit": true, "create": true}

// MayOfObject is MayOf on an object whose ownership Pacto read (o.Known): an object nobody owns is claimable (R13-01:
// "unowned", never "noowner", which says Pacto could not read the owner at all).
func MayOfObject(c Caller, o Ownership, verb string) May {
	if verb == "withdraw" { // withdraw is its author's, never a team's (a person is no team)
		return mayWithdraw(c, o.Author)
	}
	if len(o.Teams) > 0 {
		return MayOf(c, strings.Join(o.Teams, ","), verb)
	}
	shared := c.Mode == "shared"
	switch {
	case verb == "local" || !shared && !c.Agent:
		return May{Allowed: true, Why: "change"}
	case shared && !c.Agent && len(c.Teams) == 0:
		return May{Ask: "access-request", Why: "view"}
	case c.Agent:
		return May{Ask: "draft", Why: "agent"}
	case claimVerbs[verb]:
		return May{Allowed: true, Why: "change"}
	}
	return May{Why: "unowned"}
}

// mayNoOwner is what c may do with an object whose owner Pacto does not read.
func mayNoOwner(c Caller, owner, verb string, shared, viewOnly bool) May {
	switch {
	case viewOnly:
		return May{Ask: "access-request", Why: "view"}
	// R12-01: an object nobody owns is claimed by a person on a team (own, with no owner yet), never refused for having none
	case owner == "" && verb == "own" && shared && !c.Agent:
		return May{Allowed: true, Why: "change"}
	case shared || c.Agent:
		return May{Why: "noowner"}
	}
	return May{Allowed: true, Why: "change"}
}

// mayOfAny answers a decision asked of several teams (a,b): a person of any of them may decide it; anyone else is
// answered as for the first.
func mayOfAny(c Caller, teams []string, verb string) May {
	for _, t := range teams {
		if m := MayOf(c, t, verb); m.Allowed {
			return m
		}
	}
	return MayOf(c, teams[0], verb)
}

// MayOf is what c may do with verb on what owner owns: the one rule. A local
// dashboard acts as the one person running it, who changes everything; on a
// shared one a person changes what their teams own, a person on another team
// proposes a draft (or asks for an operation), a person on no team reads
// only, and an agent proposes; an object whose owner Pacto does not read is
// offered to nobody on a shared dashboard.
func MayOf(c Caller, owner, verb string) May {
	if teams := strings.Split(owner, ","); len(teams) > 1 {
		return mayOfAny(c, teams, verb)
	}
	who := contract.TeamName(owner)
	if verb == "local" {
		return May{Allowed: true, Why: "change"}
	}
	shared := c.Mode == "shared"
	viewOnly := shared && !c.Agent && len(c.Teams) == 0
	if owner == "" || owner == "\x00" {
		return mayNoOwner(c, owner, verb, shared, viewOnly)
	}
	if !c.Agent && (!shared || c.OnTeam(who)) {
		return May{Allowed: true, Who: who, Why: "change"}
	}
	if viewOnly {
		return May{Ask: "access-request", Who: who, Why: "view"}
	}
	return mayPropose(c, who, verb)
}

// mayPropose is what c, who does not own what who's team owns, may do with
// verb: a person requests an operation, and anyone proposes a draft or is
// told whom to contact.
func mayPropose(c Caller, who, verb string) May {
	why := "propose"
	if c.Agent {
		why = "agent"
	}
	switch {
	case verb == "request" && !c.Agent:
		return May{Allowed: true, Who: who, Why: "request"}
	case draftVerbs[verb]:
		return May{Ask: "draft", Who: who, Why: why}
	}
	return May{Ask: "contact", Who: who, Why: why}
}

// mayWithdraw is withdraw on a draft author proposed (R12-10, RC02): the author withdraws their own draft, whichever team
// owns what it changes; anyone else on a shared dashboard may not, and is told who proposed it. A local dashboard is the
// one person running it.
func mayWithdraw(c Caller, author string) May {
	shared := c.Mode == "shared"
	switch {
	case !shared:
		return May{Allowed: true, Why: "change"}
	case author != "" && strings.EqualFold(author, c.User):
		return May{Allowed: true, Why: "change"}
	case !c.Agent && len(c.Teams) == 0:
		return May{Ask: "access-request", Why: "view"}
	}
	return May{Who: author, Why: "author"}
}
