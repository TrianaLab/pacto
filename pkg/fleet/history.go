package fleet

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Masterminds/semver/v3"

	"github.com/trianalab/pacto/v5/pkg/diff"
	pactosemver "github.com/trianalab/pacto/v5/pkg/semver"
)

// MaxHistoryBins bounds HistoryWindow.Bins.
const MaxHistoryBins = 160

// HistoryPageGroups is the version groups one history page holds.
const HistoryPageGroups = 20

// The classes of a revision in a history, against the readable revision
// before it in version order.
const (
	HistoryInitial    = "initial"
	HistoryCompatible = "compatible"
	HistoryPotential  = "potential"
	HistoryBreaking   = "breaking"
	HistoryUnknown    = "unknown"
	HistoryHeld       = "held"
)

// HistoryQuery is one window over a service's revisions.
type HistoryQuery struct {
	Service string
	// From and To bound the steps by version, inclusive; empty is open.
	From, To string
	// Breaking keeps only the steps that are not compatible.
	Breaking bool
	// Signer keeps only the revisions a verified signature of this subject signed.
	Signer string
	// Since and Until keep only the revisions a source read in that span.
	Since, Until time.Time
	// Visit is when the reader last looked; it sets the since-visit anchor.
	Visit time.Time
	// Jump moves the page to a version, a digest prefix, the newest revision
	// a signer signed or the first revision read on a date (YYYY-MM-DD).
	Jump string
	// Cursor is the NextCursor of the previous page.
	Cursor string
}

// HistoryWindow is a service's revision history in one bounded answer: the
// whole span as density bins, ticks and marks, the running versions, the
// anchors and one page of steps grouped by major and minor.
type HistoryWindow struct {
	Service            EntityRef        `json:"service"`
	Revisions          int              `json:"revisions" doc:"Every revision of the service this view holds"`
	Matching           int              `json:"matching" doc:"The revisions the window and filters keep"`
	Undated            int              `json:"undated,omitempty" doc:"Revisions no source says when it read; they sit in no bin"`
	Bins               []HistoryBin     `json:"bins" doc:"The span from the first to the last revision read, in at most 160 equal bins"`
	Ticks              []HistoryRef     `json:"ticks" doc:"The first revision of each major"`
	Marks              []HistoryMark    `json:"marks" doc:"Every breaking and held revision; unknown and potential ones at most one per bin"`
	Running            []HistoryRunning `json:"running" doc:"The revision targets run, per environment; empty when no target this view holds runs one"`
	Anchors            HistoryAnchors   `json:"anchors"`
	Groups             []HistoryGroup   `json:"groups" doc:"One page of the kept steps, newest group first, at most 20 groups"`
	Jumped             *HistoryRef      `json:"jumped,omitempty" doc:"The revision the jump found; the page holds it"`
	NextCursor         string           `json:"nextCursor,omitempty"`
	Completeness       string           `json:"completeness" enum:"complete,partial"`
	CompletenessReason string           `json:"completenessReason,omitempty"`
	Meta               ProductMeta      `json:"meta"`
}

// HistoryRef names one revision of the history.
type HistoryRef struct {
	Key     RevisionKey `json:"key"`
	Version string      `json:"version,omitempty"`
	At      *time.Time  `json:"at,omitempty" doc:"When a source read it; Pacto records no publish time"`
}

// HistoryBin is one span of time of the history strip.
type HistoryBin struct {
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`
	Revisions int       `json:"revisions"`
	Breaking  int       `json:"breaking,omitempty"`
	Unknown   int       `json:"unknown,omitempty" doc:"Unknown and potential revisions"`
	Held      int       `json:"held,omitempty"`
}

// HistoryMark is one revision the strip marks.
type HistoryMark struct {
	HistoryRef
	Class  string `json:"class" enum:"breaking,held,unknown,potential"`
	Reason string `json:"reason,omitempty"`
}

// HistoryRunning is one revision targets run in one environment.
type HistoryRunning struct {
	HistoryRef
	Environment string `json:"environment,omitempty" doc:"Empty when no source names the targets' environment"`
	Targets     int    `json:"targets"`
}

// HistoryAnchors are the revisions a reader jumps to by name.
type HistoryAnchors struct {
	Latest       *HistoryRef `json:"latest,omitempty" doc:"The newest revision that is not held"`
	First        *HistoryRef `json:"first,omitempty"`
	LastBreaking *HistoryRef `json:"lastBreaking,omitempty" doc:"The newest breaking revision that is not held"`
	SinceVisit   *HistoryRef `json:"sinceVisit,omitempty" doc:"With lastVisit: the first revision read after it"`
}

// HistoryGroup is the kept steps of one major and minor.
type HistoryGroup struct {
	Label string        `json:"label" doc:"major.minor, or the version when it is not semver"`
	Steps []HistoryStep `json:"steps" doc:"Newest first; a run of compatible patches is one folded step"`
}

// HistoryStep is one revision, or a folded run of compatible ones.
type HistoryStep struct {
	HistoryRef
	Digest  string      `json:"digest,omitempty"`
	Signers []string    `json:"signers,omitempty" doc:"The subjects whose signature verified"`
	Class   string      `json:"class" enum:"initial,compatible,potential,breaking,unknown,held" doc:"Against the readable revision before it: initial has none; unknown could not be compared; held breaks what targets run and no target runs it"`
	Reason  string      `json:"reason,omitempty"`
	Folded  int         `json:"folded,omitempty" doc:"A folded run: how many compatible revisions it holds, from this one to through"`
	Through *HistoryRef `json:"through,omitempty" doc:"A folded run: its newest revision"`
}

// historyRun is a service's revisions in version order with each one's
// class and its diff from the readable revision before it, computed once
// per query.
type historyRun struct {
	recs    []*ContractRevision
	steps   []HistoryStep
	results []*diff.Result // results[i] is recs[i-1] to recs[i], nil when not compared
	gaps    int
	running []HistoryRunning
}

// historyKey keys a service's historyRun in Query.members.
type historyKey ServiceKey

// historyOf is s's historyRun, built once per query.
func (q *Query) historyOf(s *ServiceRecord) *historyRun {
	v, _ := q.members.LoadOrStore(historyKey(s.Key), sync.OnceValue(func() *historyRun { return q.buildHistory(s) }))
	return v.(func() *historyRun)()
}

func (q *Query) buildHistory(s *ServiceRecord) *historyRun {
	h := &historyRun{recs: q.revisionRecords(serviceRevisions(q.snap, s))}
	sortChrono(h.recs)
	h.steps = make([]HistoryStep, len(h.recs))
	h.results = make([]*diff.Result, len(h.recs))
	var prev *ContractRevision
	for i, r := range h.recs {
		h.steps[i] = historyStep(r)
		h.steps[i].Class, h.steps[i].Reason, h.results[i] = classify(prev, r, i > 0)
		prev = r
		if r.Contract == nil {
			h.gaps++
			prev = nil
		}
	}
	h.running = q.runningOf(s, h.recs)
	h.markHeld()
	return h
}

// historyStep is r's step before it is classified.
func historyStep(r *ContractRevision) HistoryStep {
	st := HistoryStep{HistoryRef: HistoryRef{Key: r.Key, Version: r.Version, At: r.FetchedAt}, Digest: r.Digest}
	if r.Provenance != nil {
		for _, sg := range r.Provenance.Signers {
			st.Signers = append(st.Signers, sg.Subject)
		}
	}
	return st
}

// classify is r's class against prev, the readable revision before it (nil
// when there is none; after says one came before it that could not be read),
// and the diff it read. A confirmed break wins over what could not be seen.
func classify(prev, r *ContractRevision, after bool) (string, string, *diff.Result) {
	switch {
	case r.Contract == nil:
		return HistoryUnknown, "the contract could not be read", nil
	case prev == nil && after:
		return HistoryUnknown, "the revision before it could not be read", nil
	case prev == nil:
		return HistoryInitial, "", nil
	}
	res := diff.Compare(context.Background(), prev.Contract, r.Contract, prev.BundleFS(), r.BundleFS())
	switch {
	case res.Classification == diff.Breaking:
		return HistoryBreaking, firstReason(res, diff.Breaking), res
	case r.GuaranteesUnseen() != "":
		return HistoryUnknown, r.GuaranteesUnseen(), res
	case prev.BundleFS() == nil || r.BundleFS() == nil:
		return HistoryUnknown, "the interface documents of one of the two revisions are not held", res
	case res.Classification == diff.PotentialBreaking:
		return HistoryPotential, firstReason(res, diff.PotentialBreaking), res
	}
	return HistoryCompatible, "", res
}

// firstReason is the reason of the first change of class c.
func firstReason(res *diff.Result, c diff.Classification) string {
	i := slices.IndexFunc(res.Changes, func(ch diff.Change) bool { return ch.Classification == c })
	return res.Changes[i].Reason
}

// runningOf is each revision of recs the targets of s run, per environment.
func (q *Query) runningOf(s *ServiceRecord, recs []*ContractRevision) []HistoryRunning {
	held := map[RevisionKey]*ContractRevision{}
	for _, r := range recs {
		held[r.Key] = r
	}
	count := map[[2]string]int{}
	for _, tk := range s.Targets {
		if t := q.snap.Targets[tk]; t != nil && held[t.ContractRevision] != nil {
			count[[2]string{t.Environment, string(t.ContractRevision)}]++
		}
	}
	out := make([]HistoryRunning, 0, len(count))
	for k, n := range count {
		r := held[RevisionKey(k[1])]
		out = append(out, HistoryRunning{HistoryRef: HistoryRef{Key: r.Key, Version: r.Version, At: r.FetchedAt}, Environment: k[0], Targets: n})
	}
	slices.SortFunc(out, func(a, b HistoryRunning) int {
		return cmp.Or(NaturalCompare(a.Environment, b.Environment), strings.Compare(string(a.Key), string(b.Key)))
	})
	return out
}

// markHeld marks held each breaking revision newer than the newest one a
// target runs: it breaks what runs and no target runs it. With no running
// revision nothing is held: what would hold it is unknown.
func (h *historyRun) markHeld() {
	newest := -1
	for i, r := range h.recs {
		if slices.ContainsFunc(h.running, func(x HistoryRunning) bool { return x.Key == r.Key }) {
			newest = i
		}
	}
	if newest < 0 {
		return
	}
	for i := newest + 1; i < len(h.steps); i++ {
		if h.steps[i].Class == HistoryBreaking {
			h.steps[i].Class = HistoryHeld
			h.steps[i].Reason = "breaks the revision targets run, and no target runs it: " + h.steps[i].Reason
		}
	}
}

// History is one window over a service's revision history.
func (q *Query) History(hq HistoryQuery) (*HistoryWindow, error) {
	s, err := q.resolveService(hq.Service)
	if err != nil {
		return nil, err
	}
	offset, err := historyCursor(hq.Cursor)
	if err != nil {
		return nil, err
	}
	h := q.historyOf(s)
	w := &HistoryWindow{Service: serviceEntityRef(s), Revisions: len(h.recs), Running: h.running, Meta: q.productMeta()}
	w.Bins, w.Marks, w.Undated = historyBins(h.steps)
	w.Ticks = historyTicks(h.steps)
	w.Anchors = historyAnchors(h.steps, hq.Visit)
	kept := slices.DeleteFunc(slices.Clone(h.steps), func(st HistoryStep) bool { return !hq.keeps(st) })
	w.Matching = len(kept)
	jumped, err := jumpTo(kept, hq.Jump)
	if err != nil {
		return nil, err
	}
	groups := historyGroups(kept, anchored(w, jumped))
	if jumped != nil {
		w.Jumped = &jumped.HistoryRef
		offset = pageGroupOf(groups, jumped.Key) / HistoryPageGroups * HistoryPageGroups
	}
	w.Groups, w.NextCursor = historyPage(groups, offset)
	w.Completeness, w.CompletenessReason = historyCompleteness(q.revisionsPartial(s), len(h.recs)-h.gaps, historyBreaks{gaps: h.gaps})
	return w, nil
}

// HistorySteps is every revision step of a service's history in version
// order, unfolded and unfiltered: the rows the page facts count (pkg/facts
// history.*), so a strip's and a group's figures are the server's.
func (q *Query) HistorySteps(service string) ([]HistoryStep, error) {
	s, err := q.resolveService(service)
	if err != nil {
		return nil, err
	}
	return slices.Clone(q.historyOf(s).steps), nil
}

// HistoryGroupLabel is the version group (major.minor) a history step of
// version v is listed under.
func HistoryGroupLabel(v string) string { return versionGroup(v) }

func historyCursor(c string) (int, error) {
	if c == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(c)
	if err != nil || n < 0 {
		return 0, &InvalidQueryError{Field: "cursor", Value: c, Reason: "pass the nextCursor of a previous page"}
	}
	return n, nil
}

// keeps reports whether st passes the window and filters of hq.
func (hq HistoryQuery) keeps(st HistoryStep) bool {
	switch {
	case hq.Breaking && (st.Class == HistoryCompatible || st.Class == HistoryInitial):
		return false
	case hq.Signer != "" && !slices.Contains(st.Signers, hq.Signer):
		return false
	case hq.From != "" && pactosemver.Compare(st.Version, hq.From) < 0, hq.To != "" && pactosemver.Compare(st.Version, hq.To) > 0:
		return false
	}
	return inSpan(st.At, hq.Since, hq.Until)
}

// inSpan reports whether at is within [since, until]; an undated revision
// is in no span.
func inSpan(at *time.Time, since, until time.Time) bool {
	if since.IsZero() && until.IsZero() {
		return true
	}
	return at != nil && !at.Before(since) && (until.IsZero() || !at.After(until))
}

// historyBins splits the span of the dated steps into at most
// MaxHistoryBins equal bins and marks every breaking and held step and the
// first unknown or potential step of each bin.
func historyBins(steps []HistoryStep) ([]HistoryBin, []HistoryMark, int) {
	var dated []time.Time
	for _, st := range steps {
		if st.At != nil {
			dated = append(dated, *st.At)
		}
	}
	if len(dated) == 0 {
		return []HistoryBin{}, []HistoryMark{}, len(steps)
	}
	first, last := slices.MinFunc(dated, time.Time.Compare), slices.MaxFunc(dated, time.Time.Compare)
	bins := make([]HistoryBin, min(MaxHistoryBins, len(dated)))
	width := last.Sub(first)/time.Duration(len(bins)) + 1
	for i := range bins {
		bins[i].Start = first.Add(time.Duration(i) * width)
		bins[i].End = bins[i].Start.Add(width)
	}
	marks := []HistoryMark{}
	thinned := make([]bool, len(bins))
	for _, st := range steps {
		if st.At == nil {
			continue
		}
		i := int(st.At.Sub(first) / width)
		bins[i].Revisions++
		if m, ok := binMark(&bins[i], st, thinned[i]); ok {
			thinned[i] = thinned[i] || m.Class == HistoryUnknown || m.Class == HistoryPotential
			marks = append(marks, m)
		}
	}
	return bins, marks, len(steps) - len(dated)
}

// binMark counts st in b and is its mark, if the strip draws one: unknown
// and potential only when the bin has none yet (thinned).
func binMark(b *HistoryBin, st HistoryStep, thinned bool) (HistoryMark, bool) {
	m := HistoryMark{HistoryRef: st.HistoryRef, Class: st.Class, Reason: st.Reason}
	switch st.Class {
	case HistoryBreaking:
		b.Breaking++
		return m, true
	case HistoryHeld:
		b.Held++
		return m, true
	case HistoryUnknown, HistoryPotential:
		b.Unknown++
		return m, !thinned
	}
	return m, false
}

// historyTicks is the first revision of each major.
func historyTicks(steps []HistoryStep) []HistoryRef {
	out := []HistoryRef{}
	seen := map[string]bool{}
	for _, st := range steps {
		if m := majorOf(st.Version); !seen[m] {
			seen[m] = true
			out = append(out, st.HistoryRef)
		}
	}
	return out
}

// majorOf is a version's major, or the version when it is not semver.
func majorOf(v string) string {
	if sv, err := semver.NewVersion(v); err == nil {
		return strconv.FormatUint(sv.Major(), 10)
	}
	return v
}

// versionGroup is a version's major.minor, or the version when it is not semver.
func versionGroup(v string) string {
	if sv, err := semver.NewVersion(v); err == nil {
		return strconv.FormatUint(sv.Major(), 10) + "." + strconv.FormatUint(sv.Minor(), 10)
	}
	return v
}

// historyAnchors are the first, the latest and the last breaking revision,
// none of them held, and the first read after visit.
func historyAnchors(steps []HistoryStep, visit time.Time) HistoryAnchors {
	var a HistoryAnchors
	if len(steps) == 0 {
		return a
	}
	a.First = &steps[0].HistoryRef
	for i := range steps {
		st := &steps[i]
		if st.Class != HistoryHeld {
			a.Latest = &st.HistoryRef
		}
		if st.Class == HistoryBreaking {
			a.LastBreaking = &st.HistoryRef
		}
		if !visit.IsZero() && a.SinceVisit == nil && st.At != nil && st.At.After(visit) {
			a.SinceVisit = &st.HistoryRef
		}
	}
	return a
}

// jumpTo is the kept step a jump names: a version, a digest prefix, the
// newest step a signer signed or the first step read on a date.
func jumpTo(kept []HistoryStep, jump string) (*HistoryStep, error) {
	if jump == "" {
		return nil, nil
	}
	digest := strings.TrimPrefix(jump, "sha256:")
	day, dayErr := time.Parse(time.DateOnly, jump)
	i := slices.IndexFunc(kept, func(st HistoryStep) bool {
		return st.Version == jump || len(digest) >= 7 && strings.HasPrefix(strings.TrimPrefix(st.Digest, "sha256:"), digest)
	})
	for k := len(kept) - 1; i < 0 && k >= 0; k-- {
		if slices.Contains(kept[k].Signers, jump) {
			i = k
		}
	}
	if i < 0 && dayErr == nil {
		i = slices.IndexFunc(kept, func(st HistoryStep) bool { return st.At != nil && !st.At.Before(day) })
	}
	if i < 0 {
		return nil, &InvalidQueryError{Field: "jump", Value: jump, Reason: "no kept revision has this version, digest prefix, signer or date"}
	}
	return &kept[i], nil
}

// anchored is the revisions a page never folds: the anchors, the running
// revisions and the jump's.
func anchored(w *HistoryWindow, jumped *HistoryStep) map[RevisionKey]bool {
	out := map[RevisionKey]bool{}
	for _, a := range []*HistoryRef{w.Anchors.First, w.Anchors.Latest, w.Anchors.LastBreaking, w.Anchors.SinceVisit} {
		if a != nil {
			out[a.Key] = true
		}
	}
	for _, r := range w.Running {
		out[r.Key] = true
	}
	if jumped != nil {
		out[jumped.Key] = true
	}
	return out
}

// historyGroups groups kept (oldest first) by major and minor, newest group
// and step first, folding each run of compatible steps no anchor names into
// one step.
func historyGroups(kept []HistoryStep, anchor map[RevisionKey]bool) []HistoryGroup {
	foldable := func(st HistoryStep) bool { return st.Class == HistoryCompatible && !anchor[st.Key] }
	var out []HistoryGroup
	for i := len(kept) - 1; i >= 0; i-- {
		st := kept[i]
		label := versionGroup(st.Version)
		if len(out) == 0 || out[len(out)-1].Label != label {
			out = append(out, HistoryGroup{Label: label})
		}
		g := &out[len(out)-1]
		if n := len(g.Steps); n > 0 && foldable(st) && foldable(g.Steps[n-1]) {
			foldStep(&g.Steps[n-1], st)
			continue
		}
		g.Steps = append(g.Steps, st)
	}
	return out
}

// foldStep folds older, the compatible step before it, into last's run.
func foldStep(last *HistoryStep, older HistoryStep) {
	if last.Folded == 0 {
		through := last.HistoryRef
		last.Through, last.Folded = &through, 1
	}
	last.HistoryRef, last.Digest, last.Signers = older.HistoryRef, older.Digest, older.Signers
	last.Folded++
}

// pageGroupOf is the index of the group holding the step of key.
func pageGroupOf(groups []HistoryGroup, key RevisionKey) int {
	return slices.IndexFunc(groups, func(g HistoryGroup) bool {
		return slices.ContainsFunc(g.Steps, func(st HistoryStep) bool { return st.Key == key })
	})
}

// historyPage is the groups from offset, at most HistoryPageGroups, and the
// cursor of the next page.
func historyPage(groups []HistoryGroup, offset int) ([]HistoryGroup, string) {
	page := groups[min(offset, len(groups)):min(offset+HistoryPageGroups, len(groups))]
	if offset+HistoryPageGroups < len(groups) {
		return page, strconv.Itoa(offset + HistoryPageGroups)
	}
	return page, ""
}
