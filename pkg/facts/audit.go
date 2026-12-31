package facts

import "github.com/trianalab/pacto/v5/pkg/auditlog"

// AuditEvent is one Audit log event a fact counts: its id
// (<registry>/<repository>@<digest>) and its kind of action
// (auditlog.Group).
type AuditEvent struct {
	ID, Group string
}

// The Audit log's figures: the events its filters select (the page's heading
// and its export count) and those of each kind of action (the strip's legend,
// audit.events.<group>, one key per auditlog.Groups). object is the filters,
// as GET /api/audit's query string (registry, kind, action, actor, object,
// verdict, environment, since, until, match, scope and teams), so a figure is
// taken over exactly the filters the page reads. The parts share the whole's
// object, so the whole and its parts go in one request and are counted from
// one read of the log (facts_live memoBy): they add up to it at every moment.
func init() {
	obj := []string{sObject}
	defs["audit.events"] = Def{Unit: "event", Scopes: obj, AnyObject: true, rows: live(auditEvents)}
	liveKeys["audit.events"] = true
	for _, g := range auditlog.Groups {
		defs["audit.events."+g] = Def{Unit: "event", Scopes: obj, AnyObject: true, rows: live(auditGroup(g))}
		liveKeys["audit.events."+g] = true
	}
}

// auditGroupKeys are the legend's parts, one key per auditlog.Groups: the
// relation audit.events=sum reads the same list the keys are made from, so a
// group added to the log is a part of the sum at once.
func auditGroupKeys() []string {
	out := make([]string, 0, len(auditlog.Groups))
	for _, g := range auditlog.Groups {
		out = append(out, "audit.events."+g)
	}
	return out
}

// auditRows is the ids of the events filters select whose group keep admits;
// unknown when Pacto reads no Audit log or no registry it reads answered.
func auditRows(in Input, filters string, keep func(string) bool) ([]string, bool, error) {
	if in.Live == nil || in.Live.AuditEvents == nil {
		return nil, false, nil
	}
	events, known, err := in.Live.AuditEvents(filters)
	if err != nil || !known {
		return nil, false, err
	}
	rows := []string{}
	for _, e := range events {
		if keep(e.Group) {
			rows = append(rows, e.ID)
		}
	}
	return rows, true, nil
}

func auditEvents(in Input, s Scope) ([]string, bool, error) {
	return auditRows(in, s.Object, func(string) bool { return true })
}

func auditGroup(group string) func(Input, Scope) ([]string, bool, error) {
	return func(in Input, s Scope) ([]string, bool, error) {
		return auditRows(in, s.Object, func(g string) bool { return g == group })
	}
}
