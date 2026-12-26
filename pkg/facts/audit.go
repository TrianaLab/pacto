package facts

import "strings"

// AuditEvent is one Audit log event a fact counts: its id
// (<registry>/<repository>@<digest>) and its kind of action
// (auditlog.Group).
type AuditEvent struct {
	ID, Group string
}

// The Audit log's figures: the events its filters select (the page's heading
// and its export count) and those of one kind of action (the strip's legend).
// object is the filters, as GET /api/audit's query string (registry, kind,
// action, actor, object, verdict, environment, since, until, match, scope and
// teams), so a figure is taken over exactly the filters the page reads; for
// audit.group it is <group>|<filters>.
func init() {
	obj := []string{sObject}
	defs["audit.events"] = Def{Unit: "event", Scopes: obj, AnyObject: true, rows: live(auditEvents)}
	defs["audit.group"] = Def{Unit: "event", Scopes: obj, rows: live(auditGroup)}
	liveKeys["audit.events"], liveKeys["audit.group"] = true, true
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

func auditGroup(in Input, s Scope) ([]string, bool, error) {
	group, filters, _ := strings.Cut(s.Object, "|")
	return auditRows(in, filters, func(g string) bool { return g == group })
}
