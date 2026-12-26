package auditlog

import (
	"slices"
	"testing"
)

func TestGroupNamesEveryActionsKind(t *testing.T) {
	for a, want := range map[string]string{
		"published": GroupPublished, "sbomAttached": GroupPublished, "approved": GroupApproved, "promote": GroupApproved,
		"provision": GroupApproved, "io.pacto.dev/restart": GroupApproved, "restore": GroupApproved, "pause": GroupWaiting,
		"held": GroupWaiting, "rollback": GroupWaiting, "break-glass requested": GroupWaiting, "refused": GroupRefused,
		"retired": GroupOther, "": GroupOther, "x/held": GroupOther, "outsidePlanApplied": GroupOther,
	} {
		if got := Group(a); got != want {
			t.Errorf("Group(%q) = %q, want %q", a, got, want)
		}
	}
}

// Every lists exactly the events Total counts, newest first, past every page;
// each day's groups add up to its count.
func TestEveryListsTheEventsTotalCounts(t *testing.T) {
	rd := fixture(t)
	every, p := rd.Every(Filter{Limit: 1, Cursor: "ignored"}, nil)
	if len(every) != p.Total || p.Total != 7 || len(p.Events) != 0 {
		t.Fatalf("every %d events, total %d, page %d", len(every), p.Total, len(p.Events))
	}
	if !slices.IsSortedFunc(every, compare) {
		t.Fatalf("every is not newest first: %v", objects(every))
	}
	pub, _ := rd.Every(Filter{Actions: []string{"published"}}, nil)
	if len(pub) != 4 {
		t.Fatalf("published = %v", objects(pub))
	}
	for _, b := range p.Buckets {
		n := 0
		for _, g := range b.Groups {
			n += g.Count
		}
		if n != b.Count {
			t.Fatalf("bucket %v groups %+v do not add up to %d", b.Day, b.Groups, b.Count)
		}
	}
	if g := p.Buckets[len(p.Buckets)-1].Groups; count(g, GroupApproved) != 2 || count(g, GroupPublished) != 1 {
		t.Fatalf("the newest day's groups = %+v", g)
	}
}
