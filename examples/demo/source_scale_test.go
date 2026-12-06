package main

import (
	"maps"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

func TestParseScaleLevelsAndPairs(t *testing.T) {
	for _, p := range []string{"", "1", "0", "-3", "x", "bogus:9", "services:0"} {
		if got := parseScale(p); len(got) != 0 {
			t.Errorf("parseScale(%q) = %v, want the story as it is", p, got)
		}
	}
	ten := parseScale("10")
	if ten["services"] != 800 || ten["ladders"] != 40 || ten["envs"] != 30 || ten["names"] != 0 {
		t.Errorf("x10 = %v", ten)
	}
	k := parseScale("1000")
	if !maps.EqualFunc(k, scaleCaps, func(a, b int) bool { return a == b }) {
		t.Errorf("x1000 = %v, want every cap %v", k, scaleCaps)
	}
	if got := parseScale("services:7,ladders:999,unknown:3"); len(got) != 2 || got["services"] != 7 || got["ladders"] != 40 {
		t.Errorf("pairs = %v", got)
	}
}

func TestScaleLaddersAreDistinctChains(t *testing.T) {
	s := demoScale{"ladders": 40, "envs": 30}
	st := s.ladders()
	if len(st) != 120 {
		t.Fatalf("40 ladders of 3 Stages: %d Stages", len(st))
	}
	seen := map[string]bool{}
	for i := 0; i < len(st); i += 3 {
		a, b := st[i].Spec.Environment, st[i+1].Spec.Environment
		if a == b || seen[a+">"+b] {
			t.Errorf("ladder %d repeats %s>%s", i/3, a, b)
		}
		seen[a+">"+b] = true
		if up := st[i+1].Spec.Candidates.UpstreamStage; up == nil || up.Namespace != a {
			t.Errorf("ladder %d: %s does not read %s", i/3, b, a)
		}
	}
	// with the fewest environments the pairs still never repeat until they run out
	few := demoScale{"ladders": 6, "envs": 3}.ladders()
	pairs := map[string]bool{}
	for i := 0; i < len(few); i += 3 {
		pairs[few[i].Spec.Environment+">"+few[i+1].Spec.Environment] = true
	}
	if len(pairs) != 6 {
		t.Errorf("3 environments give 6 ordered pairs, got %d", len(pairs))
	}
}

func TestScaleSourcesDraftsMembers(t *testing.T) {
	s := demoScale{"services": 40, "sources": 4, "drafts": 5, "members": 6, "names": 120}
	if got := len(s.sources()); got != 5 {
		t.Errorf("the generated fleet and 4 data sources: %d sources", got)
	}
	if got := len(s.drafts("k")); got != 2 {
		t.Errorf("5 drafts, 3 of them the story's: %d added", got)
	}
	if got := len(s.members()); got != 3 {
		t.Errorf("6 members, 3 of them the story's: %d added", got)
	}
	if p := longPrefix(107); len(p) != 107 {
		t.Errorf("longPrefix(107) has %d characters", len(p))
	}
	if got := len(demoScale{"audit": 100}.auditObjects([]string{"a", "b", "c", "d", "e", "f"})); got != 5 {
		t.Errorf("100 events over twenty each: %d objects", got)
	}
}

func TestScaleGrowsTheStoryFleet(t *testing.T) {
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	plain, _, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	scale = demoScale{"services": 40, "sources": 2}
	t.Cleanup(func() { scale = nil })
	grown, _, err := buildDemoFleet(bundlesFS(t), partners)
	if err != nil {
		t.Fatal(err)
	}
	pq, gq := fleet.NewQuery(plain), fleet.NewQuery(grown)
	if got := len(scaledServices(gq)); got < 30 {
		t.Errorf("the generated fleet adds %d declared services beside the story", got)
	}
	if !slices.Equal(auditServices(pq), auditServices(gq)) {
		t.Error("the Audit log's story objects moved with ?scale=")
	}
	if got, want := len(grown.Sources), len(plain.Sources)+3; got != want {
		t.Errorf("%d sources, want %d", got, want)
	}
}

// Delivery draws the profile's chains beside the story's, to the server's bound.
func TestScaleLaddersReachDelivery(t *testing.T) {
	count := func(s demoScale) int {
		d, err := newDemoDelivery(time.Now, nil)
		if err != nil {
			t.Fatal(err)
		}
		d.useScale(s)
		var opts dashboard.Options
		d.wire(&opts)
		var out struct {
			Ladders []dashboard.DeliveryLadder `json:"ladders"`
		}
		if code := call(t, demoHandler(opts), "GET", "/api/delivery/environments?limit=1", "", &out); code != 200 {
			t.Fatalf("environments: %d", code)
		}
		return len(out.Ladders)
	}
	if plain, grown := count(nil), count(demoScale{"ladders": 4, "envs": 6}); grown <= plain {
		t.Errorf("4 more chains: %d ladders, the story alone %d", grown, plain)
	}
}
