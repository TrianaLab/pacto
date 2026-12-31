package facts

import (
	"fmt"
)

// Person-scoped facts (RC02): a fact whose rows are what the caller is asked to do (their To do, the drafts they may
// publish, the Stages waiting for them, the actions they may take on a Stage) lists them through Def.asks, each row
// carrying the act it asks: the owner of what it acts on, read off the record the row is built from (a decision's Stage,
// a finding's service or entity, a draft's block, a preview's requester), and the verb. Compute drops every row MayOf
// refuses, so a view-only person is never handed a row that invites an act they cannot take, and no code reads an act
// back out of a row's text.

// Asked is one row of a fact whose rows ask an act of their reader, with that act: the owner MayOfObject decides it by
// and the verb.
type Asked struct {
	Row   string
	Owner Ownership
	Verb  string
}

// list is d's rows over s: its own lister's, or, for a fact whose rows ask an act, the rows MayOf lets the caller do
// (Asks, the one read of what they ask); unknown (none) when nobody is identified. A key that names both or neither is an
// error, never a silent answer.
func (d Def) list(in Input, s Scope) ([]string, *float64, bool, error) {
	if (d.rows == nil) == (d.asks == nil) {
		return nil, nil, false, fmt.Errorf("a fact lists rows or the acts its rows ask, exactly one of them")
	}
	if d.rows != nil {
		return d.rows(in, s)
	}
	asked, _, known, err := d.Asks(in, s)
	if err != nil || !known {
		return nil, nil, false, err
	}
	var rows []string
	for _, a := range asked {
		if MayOfObject(*in.Live.Caller, a.Owner, a.Verb).Allowed {
			rows = append(rows, a.Row)
		}
	}
	return rows, nil, true, nil
}

// Asks is every row d's lister asks of its reader over s, each with its act, before MayOf keeps any: asks is false for
// a fact whose rows ask nothing, and known is false when nobody is identified (none is asked of nobody) or the records are
// unread. list keeps the rows MayOf allows from this one read, and a property test reads it to hold Compute to MayOf row
// by row.
func (d Def) Asks(in Input, s Scope) (rows []Asked, asks, known bool, err error) {
	if d.asks == nil {
		return nil, false, false, nil
	}
	if in.Live == nil || in.Live.Caller == nil {
		return nil, true, false, nil
	}
	rows, known, err = d.asks(in, s)
	return rows, true, known, err
}

// asking is a's rows, the acts left out: the same records read as an observation (decisions.waiting, drafts.pending).
func asking(a func(Input, Scope) ([]Asked, bool, error)) func(Input, Scope) ([]string, *float64, bool, error) {
	return live(rowsOf(a))
}

// rowsOf is a's rows, the acts left out.
func rowsOf(a func(Input, Scope) ([]Asked, bool, error)) func(Input, Scope) ([]string, bool, error) {
	return func(in Input, s Scope) ([]string, bool, error) {
		asked, known, err := a(in, s)
		var rows []string
		for _, x := range asked {
			rows = append(rows, x.Row)
		}
		return rows, known, err
	}
}

// ask is row asking verb of its reader on the object ref names (ObjectOwner's reference), its owner read once here.
func ask(in Input, row, ref, verb string) Asked {
	var c *Caller
	if in.Live != nil {
		c = in.Live.Caller
	}
	return Asked{Row: row, Owner: ObjectOwner(in.Q, c, ref), Verb: verb}
}

// draftAsk is a draft row asking its block's owner to publish it.
func draftAsk(in Input, d Draft) Asked {
	return ask(in, d.ID+" "+d.Kind+" "+d.Name, d.Kind+":"+d.Name, "publish")
}

// decisionAsk is a decision row asking the teams it is asked of to decide it, else its Stage's owner.
func decisionAsk(in Input, d Decision) Asked {
	if len(d.Asked) > 0 {
		return Asked{Row: decisionRow(d), Owner: Ownership{Teams: d.Asked, Known: true}, Verb: "decide"}
	}
	return ask(in, decisionRow(d), "stage:"+d.Service+"/"+d.Environment, "decide")
}

// previewAsk is a preview row asking its requester (withdraw is the author's, MayOfObject) to try it, then publish or
// discard it.
func previewAsk(row, requester string) Asked {
	return Asked{Row: row, Owner: Ownership{Author: requester, Known: true}, Verb: "withdraw"}
}
