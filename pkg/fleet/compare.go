package fleet

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/pkg/diff"
)

// RevisionCompare is the engine diff from revision A to revision B of one
// service, each change attributed to the revision between them that
// introduced it.
type RevisionCompare struct {
	Service            EntityRef       `json:"service"`
	A                  HistoryRef      `json:"a"`
	B                  HistoryRef      `json:"b"`
	Classification     string          `json:"classification" enum:"NON_BREAKING,POTENTIAL_BREAKING,BREAKING" doc:"The worst change from A to B"`
	Changes            []CompareChange `json:"changes" doc:"Every change from A to B, by category; a change made and undone between them is not one"`
	Steps              int             `json:"steps" doc:"The adjacent revisions walked from A to B to attribute the changes"`
	Completeness       string          `json:"completeness" enum:"complete,partial"`
	CompletenessReason string          `json:"completenessReason,omitempty"`
	Meta               ProductMeta     `json:"meta"`
}

// CompareChange is one change from A to B.
type CompareChange struct {
	Category       string      `json:"category" enum:"operations,configuration,dependencies,guarantees,lifecycle,state,workload,environments,policies,other"`
	Path           string      `json:"path"`
	Type           string      `json:"type" enum:"added,removed,modified"`
	Classification string      `json:"classification" enum:"NON_BREAKING,POTENTIAL_BREAKING,BREAKING"`
	Reason         string      `json:"reason,omitempty"`
	From           string      `json:"from,omitempty"`
	To             string      `json:"to,omitempty"`
	IntroducedBy   *HistoryRef `json:"introducedBy,omitempty" doc:"The revision that made the change, against the readable revision before it; absent when no step compared shows it (unknown)"`
}

// compareCategories maps a diff path's leading segment to its category.
var compareCategories = map[string]string{
	"openapi": "operations", "grpc": "operations", "asyncapi": "operations", "mcp": "operations", "interfaces": "operations",
	"configurations": "configuration", "dependencies": "dependencies", "state": "state", "workload": "workload",
	"environments": "environments", "policies": "policies",
}

// compareCategory is the category of a diff path.
func compareCategory(path string) string {
	switch {
	case strings.HasPrefix(path, "interfaces.guarantees"):
		return "guarantees"
	case strings.HasPrefix(path, "interfaces.lifecycle"), strings.HasPrefix(path, "service.lifecycle"):
		return "lifecycle"
	}
	head, _, _ := strings.Cut(path, ".")
	head, _, _ = strings.Cut(head, "[")
	if c, ok := compareCategories[head]; ok {
		return c
	}
	return "other"
}

// Compare is the diff from revision a to revision b of service. a and b
// are anchors (running:<env>, latest, last-breaking, first), versions,
// revision keys or digest prefixes.
func (q *Query) Compare(service, a, b string) (*RevisionCompare, error) {
	s, err := q.resolveService(service)
	if err != nil {
		return nil, err
	}
	h := q.historyOf(s)
	ia, err := h.resolve(a)
	if err != nil {
		return nil, err
	}
	ib, err := h.resolve(b)
	if err != nil {
		return nil, err
	}
	ra, rb := h.recs[ia], h.recs[ib]
	out := &RevisionCompare{Service: serviceEntityRef(s), A: h.steps[ia].HistoryRef, B: h.steps[ib].HistoryRef, Changes: []CompareChange{}, Meta: q.productMeta()}
	out.Classification = diff.NonBreaking.String()
	if ra.Contract == nil || rb.Contract == nil {
		out.Completeness, out.CompletenessReason = string(CompletenessPartial), "the contract of A or B could not be read; nothing is compared"
		return out, nil
	}
	res := diff.Compare(context.Background(), ra.Contract, rb.Contract, ra.BundleFS(), rb.BundleFS())
	out.Classification = res.Classification.String()
	path, gaps := h.walk(ia, ib)
	out.Steps = len(path)
	for _, c := range res.Changes {
		out.Changes = append(out.Changes, CompareChange{Category: compareCategory(c.Path), Path: c.Path, Type: c.Type.String(),
			Classification: c.Classification.String(), Reason: c.Reason, From: valueString(c.OldValue), To: valueString(c.NewValue),
			IntroducedBy: introducedBy(path, c.Path)})
	}
	out.Completeness, out.CompletenessReason = historyCompleteness(q.revisionsPartial(s), out.Steps, historyBreaks{gaps: gaps})
	return out, nil
}

// compareStep is one adjacent pair walked from A to B: the revision it
// reaches and the pair's diff in version order.
type compareStep struct {
	to  HistoryRef
	res *diff.Result
}

// walk is the adjacent pairs from index a to index b and the revisions
// between them that could not be compared. Walking back from a newer A
// reads each pair's forward diff: attribution reads only the paths, which
// a pair changes in both directions.
func (h *historyRun) walk(a, b int) ([]compareStep, int) {
	var out []compareStep
	gaps := 0
	step := 1
	if b < a {
		step = -1
	}
	for i := a; i != b; i += step {
		res := h.results[max(i, i+step)]
		if res == nil {
			gaps++
			continue
		}
		out = append(out, compareStep{to: h.steps[i+step].HistoryRef, res: res})
	}
	return out, gaps
}

// introducedBy is the last revision walked whose step changes path.
func introducedBy(path []compareStep, p string) *HistoryRef {
	for i := len(path) - 1; i >= 0; i-- {
		if slices.ContainsFunc(path[i].res.Changes, func(c diff.Change) bool { return c.Path == p }) {
			return &path[i].to
		}
	}
	return nil
}

// resolve is the index of the revision spec names.
func (h *historyRun) resolve(spec string) (int, error) {
	if i := h.anchor(spec); i >= 0 {
		return i, nil
	}
	digest := strings.TrimPrefix(spec, "sha256:")
	var hits []int
	for i, r := range h.recs {
		if r.Version == spec || string(r.Key) == spec || len(digest) >= 7 && strings.HasPrefix(strings.TrimPrefix(r.Digest, "sha256:"), digest) {
			hits = append(hits, i)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		return 0, &NotFoundError{Kind: "revision", ID: spec}
	}
	keys := make([]string, len(hits))
	for k, i := range hits {
		keys[k] = string(h.recs[i].Key)
	}
	return 0, &AmbiguousError{Kind: "revision", ID: spec, Matches: keys}
}

// anchor is the index a named anchor resolves to, -1 when spec names none
// the history has.
func (h *historyRun) anchor(spec string) int {
	var key RevisionKey
	switch a := historyAnchors(h.steps, time.Time{}); {
	case spec == "latest" && a.Latest != nil:
		key = a.Latest.Key
	case spec == "first" && a.First != nil:
		key = a.First.Key
	case spec == "last-breaking" && a.LastBreaking != nil:
		key = a.LastBreaking.Key
	case strings.HasPrefix(spec, "running:"):
		key = h.newestRunning(strings.TrimPrefix(spec, "running:"))
	}
	return slices.IndexFunc(h.steps, func(st HistoryStep) bool { return key != "" && st.Key == key })
}

// newestRunning is the newest revision targets run in env.
func (h *historyRun) newestRunning(env string) RevisionKey {
	var key RevisionKey
	for i, st := range h.steps {
		if slices.ContainsFunc(h.running, func(r HistoryRunning) bool { return r.Environment == env && r.Key == st.Key }) {
			key = h.steps[i].Key
		}
	}
	return key
}
