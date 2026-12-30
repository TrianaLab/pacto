package ci

// Note is one line a plan or a row carries beside its gate: what it says,
// what that means for the change and what to do about it. Its text, which
// Notes, the table footer and the comment print, is all three.
type Note struct {
	Says  string `json:"says"`
	Means string `json:"means"`
	Do    string `json:"do"`
}

// String is "<says>: <means>; <do>".
func (n Note) String() string { return n.Says + ": " + n.Means + "; " + n.Do }

// AddNote adds ns to the row: their text to Notes, each to NoteDetail. It is
// the one way a row gains a note, so every note says what to do.
func (r *Row) AddNote(ns ...Note) {
	for _, n := range ns {
		r.Notes, r.NoteDetail = append(r.Notes, n.String()), append(r.NoteDetail, n)
	}
}

// EditNotes applies edit to every note of the row; one that edit reports
// false for is dropped.
func (r *Row) EditNotes(edit func(n *Note) bool) {
	kept := r.NoteDetail[:0]
	r.Notes = nil
	for _, n := range r.NoteDetail {
		if edit(&n) {
			kept, r.Notes = append(kept, n), append(r.Notes, n.String())
		}
	}
	r.NoteDetail = kept
}

// AddNote adds ns to the plan: their text to Notes, each to NoteDetail. It
// is the one way a plan gains a note.
func (p *Plan) AddNote(ns ...Note) {
	for _, n := range ns {
		p.Notes, p.NoteDetail = append(p.Notes, n.String()), append(p.NoteDetail, n)
	}
}

// redactNotes passes every field of ns through Redact.
func redactNotes(ns []Note) {
	for i := range ns {
		ns[i].Says, ns[i].Means, ns[i].Do = Redact(ns[i].Says), Redact(ns[i].Means), Redact(ns[i].Do)
	}
}
