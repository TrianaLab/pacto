package fleet

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

var histT0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// hrev is one revision of the history fixture: its version, what its
// contract changes and how it was read.
type hrev struct {
	v string
	// name and domain are the contract's (a name change breaks); env is an
	// environment it declares (removing one may break); unread drops the
	// contract.
	name, domain, env string
	unread, noFS      bool
	undated           bool
	unseen, signer    string
}

// histQuery is a query over one service "svc" whose revisions are revs,
// one a day from histT0, and whose targets run run (environment to
// version).
func histQuery(revs []hrev, run map[string]string) *Query {
	snap := &FleetSnapshot{Revisions: map[RevisionKey]*ContractRevision{}, Services: map[ServiceKey]*ServiceRecord{}, Targets: map[TargetKey]*TargetRecord{}}
	svc := &ServiceRecord{Key: "svc", Name: "svc"}
	byVersion := map[string]RevisionKey{}
	for i, h := range revs {
		k := RevisionKey("svc@" + h.v)
		r := &ContractRevision{Key: k, Service: "svc", ServiceKey: "svc", Version: h.v, Digest: fmt.Sprintf("sha256:d%06d%057d", i, 0), guaranteesUnseen: h.unseen}
		if !h.unread {
			r.Contract = &contract.Contract{Service: contract.Service{Name: cmp.Or(h.name, "svc"), Version: h.v, Domain: h.domain}}
			if h.env != "" {
				r.Contract.Environments = []contract.Environment{{Name: h.env}}
			}
		}
		if !h.noFS {
			r.bundle = &contract.Bundle{FS: fstest.MapFS{}}
		}
		if !h.undated {
			at := histT0.Add(time.Duration(i) * 24 * time.Hour)
			r.FetchedAt = &at
		}
		if h.signer != "" {
			r.Provenance = &BundleProvenance{Signers: []VerifiedSigner{{Subject: h.signer}}}
		}
		snap.Revisions[k] = r
		svc.Revisions = append(svc.Revisions, k)
		byVersion[h.v] = k
	}
	for env, v := range run {
		tk := TargetKey("t-" + env)
		snap.Targets[tk] = &TargetRecord{Key: tk, ServiceKey: "svc", ContractRevision: byVersion[v], Environment: env}
		svc.Targets = append(svc.Targets, tk)
	}
	snap.Services["svc"] = svc
	return NewQuery(snap)
}

func mustHistory(t *testing.T, q *Query, hq HistoryQuery) *HistoryWindow {
	t.Helper()
	hq.Service = "svc"
	w, err := q.History(hq)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// stepText is each step of each group as "<version> <class>[ +<folded> ..<through>]".
func stepText(w *HistoryWindow) []string {
	var out []string
	for _, g := range w.Groups {
		for _, st := range g.Steps {
			s := g.Label + ":" + st.Version + " " + st.Class
			if st.Folded > 0 {
				s += fmt.Sprintf(" +%d ..%s", st.Folded, st.Through.Version)
			}
			out = append(out, s)
		}
	}
	return out
}

func patches(major, minor, n int) []hrev {
	out := make([]hrev, n)
	for i := range out {
		out[i] = hrev{v: fmt.Sprintf("%d.%d.%d", major, minor, i)}
	}
	return out
}

func TestHistoryBinsAtMost160(t *testing.T) {
	revs := patches(1, 0, 400)
	revs[5].unseen, revs[6].unseen = "not seen", "not seen" // one bin: one unknown mark
	revs[200].name = "renamed"
	revs = append(revs, hrev{v: "1.0.400", undated: true})
	w := mustHistory(t, histQuery(revs, nil), HistoryQuery{})
	if len(w.Bins) != MaxHistoryBins || w.Undated != 1 || w.Revisions != 401 {
		t.Fatalf("bins %d undated %d revisions %d", len(w.Bins), w.Undated, w.Revisions)
	}
	total, breaking, unknown := 0, 0, 0
	for _, b := range w.Bins {
		total, breaking, unknown = total+b.Revisions, breaking+b.Breaking, unknown+b.Unknown
		if !b.End.After(b.Start) {
			t.Errorf("empty bin %+v", b)
		}
	}
	if total != 400 || breaking != 2 || unknown != 2 {
		t.Errorf("binned %d breaking %d unknown %d", total, breaking, unknown)
	}
	var marks []string
	for _, m := range w.Marks {
		marks = append(marks, m.Version+" "+m.Class)
	}
	if !slices.Equal(marks, []string{"1.0.5 unknown", "1.0.200 breaking", "1.0.201 breaking"}) {
		t.Errorf("marks %v", marks)
	}
	// Fewer revisions than bins: one bin each; nothing dated: no bins.
	if w := mustHistory(t, histQuery(patches(1, 0, 3), nil), HistoryQuery{}); len(w.Bins) != 3 {
		t.Errorf("bins %d", len(w.Bins))
	}
	if w := mustHistory(t, histQuery([]hrev{{v: "1.0.0", undated: true}}, nil), HistoryQuery{}); len(w.Bins) != 0 || w.Undated != 1 {
		t.Errorf("undated %+v", w)
	}
}

func TestHistoryFoldsCompatiblePatchRuns(t *testing.T) {
	revs := append(patches(1, 0, 5), patches(1, 1, 4)...)
	revs[1].env = "dev" // 1.0.2 removes it, a potential break: a run ends
	revs = append(revs, hrev{v: "2.0.0", name: "renamed"}, hrev{v: "v-next", name: "renamed"})
	w := mustHistory(t, histQuery(revs, map[string]string{"prod": "1.1.1"}), HistoryQuery{})
	want := []string{
		"v-next:v-next compatible",
		"2.0:2.0.0 held",
		"1.1:1.1.2 compatible +2 ..1.1.3",
		"1.1:1.1.1 compatible", // running: never folded
		"1.1:1.1.0 compatible",
		"1.0:1.0.3 compatible +2 ..1.0.4",
		"1.0:1.0.2 potential",
		"1.0:1.0.1 compatible",
		"1.0:1.0.0 initial",
	}
	if got := stepText(w); !slices.Equal(got, want) {
		t.Errorf("steps:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if w.Groups[2].Steps[0].Through.Key != "svc@1.1.3" || w.Groups[2].Steps[0].Key != "svc@1.1.2" {
		t.Errorf("fold %+v", w.Groups[2].Steps[0])
	}
	var ticks []string
	for _, tk := range w.Ticks {
		ticks = append(ticks, tk.Version)
	}
	if !slices.Equal(ticks, []string{"1.0.0", "2.0.0", "v-next"}) {
		t.Errorf("ticks %v", ticks)
	}
}

func TestHistoryAnchors(t *testing.T) {
	revs := []hrev{{v: "1.0.0"}, {v: "1.0.1", name: "b"}, {v: "1.0.2", name: "b"}, {v: "1.0.3", name: "b"}}
	q := histQuery(revs, map[string]string{"prod": "1.0.1", "dev": "1.0.2", "": "1.0.2"})
	w := mustHistory(t, q, HistoryQuery{Visit: histT0.Add(36 * time.Hour)})
	a := w.Anchors
	if a.First.Version != "1.0.0" || a.Latest.Version != "1.0.3" || a.LastBreaking.Version != "1.0.1" || a.SinceVisit.Version != "1.0.2" {
		t.Errorf("anchors %+v %+v %+v %+v", a.First, a.Latest, a.LastBreaking, a.SinceVisit)
	}
	var running []string
	for _, r := range w.Running {
		running = append(running, r.Environment+"="+r.Version)
	}
	if !slices.Equal(running, []string{"=1.0.2", "dev=1.0.2", "prod=1.0.1"}) {
		t.Errorf("running %v", running)
	}
	if w := mustHistory(t, q, HistoryQuery{}); w.Anchors.SinceVisit != nil {
		t.Errorf("no visit, anchor %+v", w.Anchors.SinceVisit)
	}
	empty := histQuery(nil, nil)
	if w := mustHistory(t, empty, HistoryQuery{}); w.Anchors.First != nil || len(w.Groups) != 0 || w.NextCursor != "" {
		t.Errorf("empty %+v", w)
	}
	if _, err := q.History(HistoryQuery{Service: "nope"}); !errors.As(err, new(*NotFoundError)) {
		t.Errorf("unknown service: %v", err)
	}
}

func TestHistoryJumpByDigestPrefix(t *testing.T) {
	var revs []hrev
	for m := 1; m <= 30; m++ {
		revs = append(revs, hrev{v: fmt.Sprintf("1.%d.0", m)})
	}
	revs[3].signer = "alice@acme"
	revs[25].signer = "alice@acme"
	q := histQuery(revs, nil)
	w := mustHistory(t, q, HistoryQuery{})
	if len(w.Groups) != HistoryPageGroups || w.NextCursor != "20" || w.Groups[0].Label != "1.30" {
		t.Fatalf("page %d %q %s", len(w.Groups), w.NextCursor, w.Groups[0].Label)
	}
	for _, c := range []struct{ jump, version, first string }{
		{"sha256:d000002", "1.3.0", "1.10"}, // digest prefix with the algorithm
		{"d000002", "1.3.0", "1.10"},
		{"1.29.0", "1.29.0", "1.30"},
		{"alice@acme", "1.26.0", "1.30"}, // the newest the signer signed
		{"2026-01-05", "1.5.0", "1.10"},  // the first read on that day
	} {
		w := mustHistory(t, q, HistoryQuery{Jump: c.jump})
		if w.Jumped == nil || w.Jumped.Version != c.version || w.Groups[0].Label != c.first {
			t.Errorf("jump %s: %+v first %s", c.jump, w.Jumped, w.Groups[0].Label)
		}
	}
	for _, bad := range []string{"d00", "9.9.9", "2030-01-01"} {
		if _, err := q.History(HistoryQuery{Service: "svc", Jump: bad}); !errors.As(err, new(*InvalidQueryError)) {
			t.Errorf("jump %s: %v", bad, err)
		}
	}
}

func TestHistoryPages(t *testing.T) {
	var revs []hrev
	for m := 1; m <= 30; m++ {
		revs = append(revs, hrev{v: fmt.Sprintf("1.%d.0", m)})
	}
	q := histQuery(revs, nil)
	w := mustHistory(t, q, HistoryQuery{Cursor: "20"})
	if len(w.Groups) != 10 || w.NextCursor != "" {
		t.Errorf("second page %d %q", len(w.Groups), w.NextCursor)
	}
	if w := mustHistory(t, q, HistoryQuery{Cursor: "99"}); len(w.Groups) != 0 {
		t.Errorf("past the end %d", len(w.Groups))
	}
	for _, bad := range []string{"x", "-1"} {
		if _, err := q.History(HistoryQuery{Service: "svc", Cursor: bad}); !errors.As(err, new(*InvalidQueryError)) {
			t.Errorf("cursor %s: %v", bad, err)
		}
	}
}

func TestHistoryFiltersBreakingSignerDates(t *testing.T) {
	revs := []hrev{{v: "1.0.0", signer: "ci"}, {v: "1.0.1", name: "b"}, {v: "1.0.2", name: "b", signer: "ci"},
		{v: "1.0.3", name: "b", noFS: true}, {v: "1.0.4", name: "b", unseen: "guarantees not seen"},
		{v: "1.0.5", unread: true}, {v: "1.0.6", name: "b"}, {v: "1.0.7", name: "b", undated: true}}
	q := histQuery(revs, nil)
	versions := func(hq HistoryQuery) []string {
		var out []string
		for _, g := range mustHistory(t, q, hq).Groups {
			for _, st := range g.Steps {
				out = append(out, st.Version+" "+st.Class)
			}
		}
		return out
	}
	if got := versions(HistoryQuery{Breaking: true}); !slices.Equal(got, []string{"1.0.6 unknown", "1.0.5 unknown", "1.0.4 unknown", "1.0.3 unknown", "1.0.1 breaking"}) {
		t.Errorf("breaking %v", got)
	}
	if got := versions(HistoryQuery{Signer: "ci"}); !slices.Equal(got, []string{"1.0.2 compatible", "1.0.0 initial"}) {
		t.Errorf("signer %v", got)
	}
	if got := versions(HistoryQuery{Since: histT0.Add(24 * time.Hour), Until: histT0.Add(48 * time.Hour)}); !slices.Equal(got, []string{"1.0.2 compatible", "1.0.1 breaking"}) {
		t.Errorf("dates %v", got)
	}
	if got := versions(HistoryQuery{Since: histT0.Add(144 * time.Hour)}); !slices.Equal(got, []string{"1.0.6 unknown"}) {
		t.Errorf("since %v", got)
	}
	if got := versions(HistoryQuery{From: "1.0.6", To: "1.0.7"}); !slices.Equal(got, []string{"1.0.7 compatible", "1.0.6 unknown"}) {
		t.Errorf("window %v", got)
	}
	w := mustHistory(t, q, HistoryQuery{From: "1.0.6"})
	if w.Matching != 2 || w.Revisions != 8 || w.Completeness != string(CompletenessPartial) || !strings.Contains(w.CompletenessReason, "1 revision(s) could not be read") {
		t.Errorf("window %+v", w)
	}
}

func TestHistoryHeldIsNotPublished(t *testing.T) {
	revs := []hrev{{v: "1.0.0"}, {v: "1.0.1", name: "b"}, {v: "1.0.2", name: "b"}, {v: "2.0.0", name: "c"}, {v: "2.0.1", name: "c"}}
	w := mustHistory(t, histQuery(revs, map[string]string{"prod": "1.0.2"}), HistoryQuery{})
	if got := stepText(w); !slices.Equal(got, []string{"2.0:2.0.1 compatible", "2.0:2.0.0 held", "1.0:1.0.2 compatible", "1.0:1.0.1 breaking", "1.0:1.0.0 initial"}) {
		t.Errorf("steps %v", got)
	}
	held := w.Groups[0].Steps[1]
	if !strings.HasPrefix(held.Reason, "breaks the revision targets run, and no target runs it: ") {
		t.Errorf("reason %q", held.Reason)
	}
	if w.Anchors.LastBreaking.Version != "1.0.1" || w.Anchors.Latest.Version != "2.0.1" {
		t.Errorf("anchors %+v %+v", w.Anchors.LastBreaking, w.Anchors.Latest)
	}
	var classes []string
	for _, m := range w.Marks {
		classes = append(classes, m.Version+" "+m.Class)
	}
	if !slices.Equal(classes, []string{"1.0.1 breaking", "2.0.0 held"}) {
		t.Errorf("marks %v", classes)
	}
	held2 := 0
	for _, b := range w.Bins {
		held2 += b.Held
	}
	if held2 != 1 {
		t.Errorf("held in bins %d", held2)
	}
	// The newest is held: latest is the newest not held. Nothing running: nothing held.
	revs = revs[:4]
	if w := mustHistory(t, histQuery(revs, map[string]string{"prod": "1.0.2"}), HistoryQuery{}); w.Anchors.Latest.Version != "1.0.2" {
		t.Errorf("latest %+v", w.Anchors.Latest)
	}
	if w := mustHistory(t, histQuery(revs, nil), HistoryQuery{}); w.Groups[0].Steps[0].Class != HistoryBreaking {
		t.Errorf("no target: %+v", w.Groups[0].Steps[0])
	}
}

func TestHistoryMemoizedPerQuery(t *testing.T) {
	q := histQuery(patches(1, 0, 3), nil)
	s := q.snap.Services["svc"]
	first := q.historyOf(s)
	if q.historyOf(s) != first {
		t.Error("history built twice")
	}
}

// TestHistoryStepsAndGroupLabel: the steps the history facts count are every
// revision step of a known service, an unknown service is an error, and a
// step's group is its major.minor.
func TestHistoryStepsAndGroupLabel(t *testing.T) {
	q := histQuery(patches(1, 0, 3), nil)
	if st, err := q.HistorySteps("svc"); err != nil || len(st) != 3 {
		t.Errorf("steps = %d, %v", len(st), err)
	}
	if _, err := q.HistorySteps("nobody"); err == nil {
		t.Error("an unknown service has steps")
	}
	if HistoryGroupLabel("1.2.3") != "1.2" {
		t.Errorf("group of 1.2.3 = %q", HistoryGroupLabel("1.2.3"))
	}
}
