package fleet

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func mustCompare(t *testing.T, q *Query, a, b string) *RevisionCompare {
	t.Helper()
	c, err := q.Compare("svc", a, b)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// compareText is each change as "<category> <path> <type> <introduced by>".
func compareText(c *RevisionCompare) []string {
	var out []string
	for _, ch := range c.Changes {
		by := "unknown"
		if ch.IntroducedBy != nil {
			by = ch.IntroducedBy.Version
		}
		out = append(out, strings.Join([]string{ch.Category, ch.Path, ch.Type, ch.From + "->" + ch.To, by}, " "))
	}
	return out
}

func TestCompareAttributesIntroducingRevision(t *testing.T) {
	revs := []hrev{{v: "1.0.0", domain: "a"}, {v: "1.0.1", domain: "b"}, {v: "1.0.2", domain: "b", name: "x"}, {v: "1.0.3", domain: "b", name: "x"}}
	c := mustCompare(t, histQuery(revs, nil), "first", "latest")
	want := []string{
		"other service.name modified svc->x 1.0.2",
		"other service.version modified 1.0.0->1.0.3 1.0.3",
		"other service.domain modified a->b 1.0.1",
	}
	if got := compareText(c); !slices.Equal(got, want) {
		t.Errorf("changes:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if c.Classification != "BREAKING" || c.Steps != 3 || c.A.Version != "1.0.0" || c.B.Version != "1.0.3" || c.Service.Key != "svc" {
		t.Errorf("compare %+v", c)
	}
	// Walking back from a newer A: each change is the revision that sets B's value.
	back := mustCompare(t, histQuery(revs, nil), "1.0.3", "1.0.0")
	if got := compareText(back); !slices.Contains(got, "other service.domain modified b->a 1.0.0") || !slices.Contains(got, "other service.name modified x->svc 1.0.1") {
		t.Errorf("back %v", got)
	}
}

func TestCompareAcrossUnreadRevision(t *testing.T) {
	revs := []hrev{{v: "1.0.0", domain: "a"}, {v: "1.0.1", domain: "b", unread: true}, {v: "1.0.2", domain: "b", name: "x"}, {v: "1.0.3", domain: "b", name: "x"}}
	// Across an unread revision the change is unknown and the answer partial.
	c := mustCompare(t, histQuery(revs, nil), "first", "latest")
	if got := compareText(c); !slices.Contains(got, "other service.domain modified a->b unknown") || c.Completeness != string(CompletenessPartial) ||
		!strings.Contains(c.CompletenessReason, "could not be read") || c.Steps != 1 {
		t.Errorf("gap %v %+v", got, c)
	}
	// A or B unread: nothing is compared.
	c = mustCompare(t, histQuery(revs, nil), "1.0.1", "latest")
	if len(c.Changes) != 0 || c.Completeness != string(CompletenessPartial) || c.Classification != "NON_BREAKING" {
		t.Errorf("unread side %+v", c)
	}
}

func TestCompareNonAdjacentAggregates(t *testing.T) {
	revs := []hrev{{v: "1.0.0", domain: "a"}, {v: "1.0.1", domain: "b"}, {v: "1.0.2", domain: "a", env: "dev"}}
	c := mustCompare(t, histQuery(revs, nil), "1.0.0", "1.0.2")
	want := []string{
		"other service.version modified 1.0.0->1.0.2 1.0.2",
		"environments environments added ->dev 1.0.2",
	}
	if got := compareText(c); !slices.Equal(got, want) {
		t.Errorf("changes:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for path, want := range map[string]string{
		"openapi.paths[/a]": "operations", "grpc.rpcs[x]": "operations", "asyncapi.channels": "operations", "mcp.tools[t]": "operations",
		"interfaces[api].port": "operations", "interfaces.guarantees.weakened": "guarantees", "interfaces.lifecycle.sunset": "lifecycle",
		"service.lifecycle": "lifecycle", "configurations[default].schema": "configuration", "dependencies[pay].compatibility": "dependencies",
		"state.type": "state", "workload": "workload", "environments.file": "environments", "policies.ref": "policies", "service.owner.team": "other",
	} {
		if got := compareCategory(path); got != want {
			t.Errorf("%s: %s, want %s", path, got, want)
		}
	}
}

func TestCompareRunningVsLatest(t *testing.T) {
	revs := []hrev{{v: "1.0.0"}, {v: "1.0.1", name: "b"}, {v: "1.0.2", name: "b", domain: "d"}, {v: "2.0.0", name: "c"}}
	q := histQuery(revs, map[string]string{"prod": "1.0.1", "dev": "1.0.2"})
	c := mustCompare(t, q, "running:prod", "latest")
	if c.A.Version != "1.0.1" || c.B.Version != "1.0.2" || c.Steps != 1 {
		t.Errorf("running vs latest %+v %+v", c.A, c.B) // 2.0.0 is held, so latest is 1.0.2
	}
	c = mustCompare(t, q, "running:dev", "2.0.0")
	if c.Classification != "BREAKING" {
		t.Errorf("held %s", c.Classification)
	}
	if c := mustCompare(t, q, "first", "last-breaking"); c.B.Version != "1.0.1" {
		t.Errorf("last breaking %+v", c.B)
	}
	if c := mustCompare(t, q, "svc@1.0.0", "sha256:d000001"); c.A.Version != "1.0.0" || c.B.Version != "1.0.1" {
		t.Errorf("key and digest %+v %+v", c.A, c.B)
	}
	for _, bad := range []struct{ a, b string }{{"running:staging", "latest"}, {"first", "9.9.9"}} {
		if _, err := q.Compare("svc", bad.a, bad.b); !errors.As(err, new(*NotFoundError)) {
			t.Errorf("%s..%s: %v", bad.a, bad.b, err)
		}
	}
	if _, err := q.Compare("svc", "d0000", "latest"); !errors.As(err, new(*NotFoundError)) {
		t.Errorf("short digest: %v", err)
	}
	if _, err := q.Compare("nope", "first", "latest"); !errors.As(err, new(*NotFoundError)) {
		t.Errorf("unknown service: %v", err)
	}
	// Two revisions of one version are ambiguous by version.
	twin := histQuery([]hrev{{v: "1.0.0"}}, nil)
	k := RevisionKey("svc@other")
	r := *twin.snap.Revisions["svc@1.0.0"]
	r.Key = k
	twin.snap.Revisions[k] = &r
	twin.snap.Services["svc"].Revisions = append(twin.snap.Services["svc"].Revisions, k)
	if _, err := twin.Compare("svc", "1.0.0", "latest"); !errors.As(err, new(*AmbiguousError)) {
		t.Errorf("twin: %v", err)
	}
	// No history: no anchor.
	if _, err := histQuery(nil, nil).Compare("svc", "latest", "first"); !errors.As(err, new(*NotFoundError)) {
		t.Errorf("empty: %v", err)
	}
}
