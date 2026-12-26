package facts

import (
	"cmp"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// The one permission result per person and object (convergence round 2,
// frontend-data item 20, RC02, R11-16): what the caller may do with what one
// team owns, decided here once for every surface (the dashboard's Act, its
// rows, its toasts, the CLI and MCP), never in a client. person.actions and
// person.refused answer one Stage's operations; person.may answers every
// other object by its owning team and the verb asked.

// Caller is who reads: how the dashboard identifies people (local, shared,
// open or none), whether the caller is an agent and the teams they are on
// (no team- prefix).
type Caller struct {
	Mode  string
	Agent bool
	Teams []string
	// User is the caller's identity, as a draft names its author: withdraw is the author's (R12-10, RC02).
	User string `json:",omitempty"`
}

// draftVerbs are the verbs a draft can carry: the owning team reviews it and publishes it.
var draftVerbs = map[string]bool{"publish": true, "edit": true, "own": true, "declare": true, "create": true, "grant": true, "remove": true}

func init() {
	// object: <owner>|<verb>; owner "" is an object Pacto reads no owner of. @<ref>|<verb> names the object instead of its
	// owner (R13-01, RC85): the owner is ObjectOwner's, so no page computes it, and an object nobody owns reads unowned
	// (claimable), never noowner. One row, query-encoded: allowed (true or
	// false), ask (draft, access-request, contact or ""), who (the team that may act) and why (change, view, propose,
	// agent, noowner, request): the reason a page words.
	defs["person.may"] = Def{Unit: "answer", Scopes: []string{sObject}, AnyObject: true, rows: live(personMay)}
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
	// withdraw is answered by who proposed the draft (by, the fifth part), never by the team that owns its object (R12-10)
	if verb == "withdraw" && len(parts) == 5 && parts[4] != "" {
		owner = parts[4]
	} else if verb == "withdraw" && strings.HasPrefix(owner, "@") {
		owner = "" // an object named with no author: whoever proposed it is not read
	}
	var m May
	if ref, ok := strings.CutPrefix(owner, "@"); ok {
		o := ObjectOwner(in.Q, in.Live.Caller, ref)
		if !o.Known {
			return nil, false, nil
		}
		m = MayOfObject(*in.Live.Caller, o, verb)
	} else {
		m = MayOf(*in.Live.Caller, owner, verb)
	}
	if len(parts) == 5 {
		m.NA = Applies(parts[2], parts[3], parts[4])
	}
	return []string{m.Encode()}, true, nil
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
	// Why is the reason's kind: change, view, propose, agent, noowner, request or author (withdraw: who proposed it may).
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
		if m := MayOf(c, strings.TrimSpace(t), verb); m.Allowed {
			return m
		}
	}
	return MayOf(c, strings.TrimSpace(teams[0]), verb)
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
	who := TeamName(owner)
	if verb == "local" {
		return May{Allowed: true, Why: "change"}
	}
	shared := c.Mode == "shared"
	viewOnly := shared && !c.Agent && len(c.Teams) == 0
	if verb == "withdraw" {
		return mayWithdraw(c, owner, shared, viewOnly)
	}
	if owner == "" || owner == "\x00" {
		return mayNoOwner(c, owner, verb, shared, viewOnly)
	}
	if !c.Agent && (!shared || slices.ContainsFunc(c.Teams, func(t string) bool { return TeamName(t) == who })) {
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
func mayWithdraw(c Caller, author string, shared, viewOnly bool) May {
	switch {
	case !shared:
		return May{Allowed: true, Why: "change"}
	case author != "" && strings.EqualFold(author, c.User):
		return May{Allowed: true, Why: "change"}
	case viewOnly:
		return May{Ask: "access-request", Why: "view"}
	}
	return May{Who: author, Why: "author"}
}
