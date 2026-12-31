package auditlog

import (
	"slices"
	"testing"
)

func TestGroupNamesEveryActionsKind(t *testing.T) {
	for a, want := range map[string]string{
		"published": GroupPublished, "sbomAttached": GroupPublished, "approved": GroupApproved, "promote": GroupApproved,
		"provision": GroupApproved, "restart": GroupOperation, "restore": GroupOperation, "pause": GroupOperation,
		"held": GroupWaiting, "rollback": GroupWaiting, "break-glass": GroupWaiting, "refused": GroupRefused, "rejected": GroupRefused,
		"retired": GroupOther, "": GroupOther, "x/held": GroupOther, "outsidePlanApplied": GroupWaiting,
	} {
		if got := Group(a); got != want {
			t.Errorf("Group(%q) = %q, want %q", a, got, want)
		}
	}
}

// TestEveryOperationCountsInItsOwnGroup (R11-08, RC33): every action an operation record carries (Meaning.Is op) counts in
// the operation group, never with the decisions (approved, promoted or provisioned) or the warnings; emergency access
// stays a warning.
func TestEveryOperationCountsInItsOwnGroup(t *testing.T) {
	n := 0
	for a, m := range Actions {
		if slices.Contains(m.Is, IsOperation) && m.Group != GroupOperation {
			t.Errorf("operation %q counts in %q, want %q", a, m.Group, GroupOperation)
		}
		if m.Group == GroupOperation {
			n++
		}
	}
	if n == 0 || Group("break-glass") != GroupWaiting || !slices.Contains(Groups, GroupOperation) {
		t.Fatalf("operations %d, break-glass %q, groups %v", n, Group("break-glass"), Groups)
	}
}

func TestWordsReadsTheVocabularyElseTheAction(t *testing.T) {
	for a, want := range map[string]string{"": "stored", "sbomAttached": "SBOM attached", "approved": "approved", "asked for a restore of": "asked for a restore of"} {
		if got := Words(a); got != want {
			t.Errorf("Words(%q) = %q, want %q", a, got, want)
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
	// Refs names the same events in the same order, with the same page
	refs, rp := rd.Refs(Filter{Limit: 1, Cursor: "ignored"}, nil)
	if len(refs) != len(every) || rp.Total != p.Total {
		t.Fatalf("refs %d of total %d, every %d of %d", len(refs), rp.Total, len(every), p.Total)
	}
	for i, e := range every {
		if r := refs[i]; r != (EventRef{Time: e.Time, Registry: e.Registry, Repository: e.Repository, Digest: e.Digest, Action: e.Action}) {
			t.Fatalf("ref %d = %+v, event %+v", i, r, e)
		}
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
