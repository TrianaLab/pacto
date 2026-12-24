package main

import (
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/validation"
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
	// x1000 is every cap but room, which only a named pair grows (R6-07)
	k, caps := parseScale("1000"), maps.Clone(scaleCaps)
	delete(caps, "room")
	if !maps.EqualFunc(k, caps, func(a, b int) bool { return a == b }) {
		t.Errorf("x1000 = %v, want every cap %v", k, caps)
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
	if len(pairs) != 3 {
		t.Errorf("3 environments give 3 pairs, each in one order, got %d", len(pairs))
	}
	// R11-02 (RC13): no two ladders promote one pair in opposite orders: a cycle leaves prod with no depth, so Metrics lost
	// prod's promotions at scale
	for p := range seen {
		a, b, _ := strings.Cut(p, ">")
		if seen[b+">"+a] {
			t.Errorf("ladders promote %s and %s both ways: a cycle", a, b)
		}
	}
}

// A refold reuses the profile's sources rather than generating the fleet
// again; another profile makes its own.
func TestScaleSourcesMadeOncePerProfile(t *testing.T) {
	s := demoScale{"services": 40, "sources": 1}
	a, b := s.sources(), s.sources()
	if len(a) == 0 || a[0] != b[0] {
		t.Fatal("a second build of the same profile generated its fleet again")
	}
	if c := (demoScale{"services": 41, "sources": 1}).sources(); c[0] == a[0] {
		t.Fatal("another profile read the first profile's fleet")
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

// ?scale= grows offerings, golden paths, targets, findings and VEX directly,
// each a valid contract, to the count asked.
func TestScaleCatalogContractsValidate(t *testing.T) {
	if (demoScale{"services": 40}).catalog() != nil {
		t.Error("a profile that asks for no catalog item adds no source")
	}
	s := demoScale{"offerings": 4, "goldenPaths": 3, "targets": 10, "findings": 25, "vex": 9, "names": 120}
	col := s.catalog()
	if got := catalogCounts(t, col); got != [5]int{4, 3, 10, 25, 9} {
		t.Errorf("offerings, golden paths, targets, findings, vex: %v", got)
	}
	if got := len(demoScale{"findings": 3}.catalog().Targets); got != 1 {
		t.Errorf("findings with no targets asked land on one target: %d", got)
	}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{Now: demoNow}, fleet.NewMemorySource(scaleCatalogSource, fleet.SourceKindKubernetes, col))
	if err != nil {
		t.Fatal(err)
	}
	if got := len(snap.Targets); got != 10 {
		t.Errorf("the snapshot reads %d of the 10 targets", got)
	}
}

// catalogCounts validates every contract of col and counts its offerings,
// golden paths, targets, findings and VEX statements.
func catalogCounts(t *testing.T, col *fleet.Collection) [5]int {
	t.Helper()
	var n [5]int
	for _, r := range col.Revisions {
		yml, err := r.Bundle.Raw()
		if err != nil {
			t.Fatal(err)
		}
		if res := validation.Validate(r.Bundle.Contract, yml, r.Bundle.FS); !res.IsValid() {
			t.Fatalf("%s: %+v", r.Bundle.Contract.Service.Name, res.Errors)
		}
		if name := r.Bundle.Contract.Service.Name; len(name) != 63 {
			t.Errorf("long names on: %q has %d characters", name, len(name))
		}
		n[0] += b2i(r.Bundle.Contract.Service.Offering != "")
		n[1] += b2i(r.Bundle.Contract.Service.Template != nil)
		if r.Evidence != nil {
			n[4] += len(r.Evidence.Images[0].VEX[0].Value.Statements)
		}
	}
	n[2] = len(col.Targets)
	for _, tg := range col.Targets {
		n[3] += len(tg.Findings)
	}
	return n
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ?scale= grows a real fan-in (#600 M15r): every fanin caller depends on
// scale-fan-in-hub, and the fleet resolves each dependency to it, so the
// browser stress run draws a hub whose callers grow with the level.
func TestScaleFanIn(t *testing.T) {
	if got := parseScale("100")["fanin"]; got != 400 {
		t.Errorf("x100 asks %d fan-in callers, want the cap 400", got)
	}
	col := demoScale{"fanin": 6}.catalog()
	for _, r := range col.Revisions {
		yml, err := r.Bundle.Raw()
		if err != nil {
			t.Fatal(err)
		}
		if res := validation.Validate(r.Bundle.Contract, yml, r.Bundle.FS); !res.IsValid() {
			t.Fatalf("%s: %+v", r.Bundle.Contract.Service.Name, res.Errors)
		}
	}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{Now: demoNow}, fleet.NewMemorySource(scaleCatalogSource, fleet.SourceKindKubernetes, col))
	if err != nil {
		t.Fatal(err)
	}
	callers := 0
	for _, r := range snap.Relationships {
		if r.To == scaleFanInHub && r.RangeStatus == fleet.RangeSatisfied {
			callers++
		}
	}
	if callers != 6 {
		t.Errorf("%d callers resolve to %s in range, want 6", callers, scaleFanInHub)
	}
}

// R6-07 (RC23): a scale level keeps the default fleet's structure: the same rooms (no environment off every ladder), the
// ladders' environments only beside the story's; a room grows only when ?scale=room:N names it
func TestScaleLevelKeepsDefaultStructure(t *testing.T) {
	was := scale
	defer func() { scale = was }()
	scale = demoScale{}
	base := stackEnvironments()
	for _, lvl := range []string{"10", "100", "1000"} {
		scale = parseScale(lvl)
		if _, ok := scale["room"]; ok {
			t.Fatalf("level %s grows the room", lvl)
		}
		got := stackEnvironments()
		if len(got) != len(base) {
			t.Fatalf("level %s: %d rooms, the default fleet has %d", lvl, len(got), len(base))
		}
	}
	if scale = parseScale("room:56"); len(stackEnvironments()) != len(base)+1 {
		t.Fatal("room:56 named no extra room")
	}
}
