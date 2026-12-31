package fleet

import "testing"

// TestNewestInUseLeavesPreviewsOut: a revision a preview published never
// stands for the service while it has another (the preview runs in its own
// environment, so its additions stay off the live page); with nothing else
// it does, in use first.
func TestNewestInUseLeavesPreviewsOut(t *testing.T) {
	rel := &ContractRevision{Key: "r1", Version: "1.8.0"}
	pv := &ContractRevision{Key: "r2", Version: "1.9.0-preview.ab12"}
	pv2 := &ContractRevision{Key: "r3", Version: "1.9.0-preview.ab12.1"}
	for name, c := range map[string]struct {
		active, all []*ContractRevision
		want        *ContractRevision
	}{
		"preview in use, release known": {[]*ContractRevision{pv}, []*ContractRevision{rel, pv}, rel},
		"release in use":                {[]*ContractRevision{rel, pv}, []*ContractRevision{rel, pv}, rel},
		"only previews, one in use":     {[]*ContractRevision{pv}, []*ContractRevision{pv, pv2}, pv},
		"only previews, none in use":    {nil, []*ContractRevision{pv, pv2}, pv2},
		"none":                          {nil, nil, nil},
	} {
		if got := newestInUse(c.active, c.all); got != c.want {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
}

// TestPreviewRevisionsStayOutOfTheVersionLists (cold test 3 B4): a revision
// a preview published, its discard above all, is a try in its own
// environment, so a service's version history, its change history and the
// revision list Changes reads (Next, Older, the impact's default target)
// name only its real versions.
func TestPreviewRevisionsStayOutOfTheVersionLists(t *testing.T) {
	q := histQuery([]hrev{{v: "1.8.0"}, {v: "1.9.0"}, {v: "1.10.0-preview.b599"}, {v: "1.10.0-preview.b599.1"}, {v: "1.10.0-preview.b599.1.discarded"}}, nil)
	w := mustHistory(t, q, HistoryQuery{})
	if w.Revisions != 2 {
		t.Errorf("history counts %d revisions, want the 2 real ones: %v", w.Revisions, stepText(w))
	}
	l, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindRevision}, Service: "svc"})
	if err != nil {
		t.Fatal(err)
	}
	var vs []string
	for _, e := range l.Entities {
		vs = append(vs, e.Version)
	}
	if len(vs) != 2 {
		t.Errorf("the revision list names %v, want 1.8.0 and 1.9.0 only", vs)
	}
}
