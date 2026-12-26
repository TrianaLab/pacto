package block

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// dataLadder is a platform map whose data ladder offers postgresql in dev
// and production but not in data-staging, and bucket everywhere.
var dataLadder = Availability{"data": {
	{Name: "dev", Offerings: []string{"postgresql", "bucket"}},
	{Name: "data-staging", Offerings: []string{"bucket"}},
	{Name: "production", Offerings: []string{"postgresql", "bucket"}},
}}

// TestBundledOfferingUnavailableOnLadder (DM-09): a golden path bundling
// an offering an environment of its ladder does not offer is
// OfferingNotAccepted at environments.<env>; a ladder the map does not hold
// is NotFound, naming the map's ladders and a next step that fixes the
// golden path or the map, never the caller's argument; a map not read is a note, never a pass; a path with
// no ladder or no bundle is not judged.
func TestBundledOfferingUnavailableOnLadder(t *testing.T) {
	refused, notes := LadderBundles("data", []string{"postgresql", "bucket"}, dataLadder, nil)
	if len(refused) != 1 || refused[0].Code != refusal.OfferingNotAccepted || refused[0].Path != "environments.data-staging" ||
		!strings.Contains(refused[0].Message, "postgresql is not available in data-staging") || notes != nil {
		t.Fatalf("%+v %+v", refused, notes)
	}
	if refused, _ := LadderBundles("web", []string{"bucket"}, dataLadder, nil); len(refused) != 1 || refused[0].Code != refusal.NotFound ||
		!strings.Contains(refused[0].Message, "(it holds data)") || !strings.Contains(refused[0].MCP, "kind ladder") || !strings.Contains(refused[0].CLI, "--set ladders.web.path") {
		t.Fatalf("%+v", refused)
	}
	if refused, _ := LadderBundles("web", []string{"bucket"}, Availability{}, nil); len(refused) != 1 || !strings.Contains(refused[0].Message, "(it holds none)") {
		t.Fatalf("%+v", refused)
	}
}

// TestLadderBundlesUnknown: a map not read is a note, never a pass, and a
// path with no ladder or no bundle is not judged.
func TestLadderBundlesUnknown(t *testing.T) {
	refused, notes := LadderBundles("data", []string{"bucket"}, nil, errors.New("no map"))
	if refused != nil || len(notes) != 1 || notes[0].Code != refusal.AvailabilityUnchecked || notes[0].Path != "service.template.ladder" || notes[0].Next == "" {
		t.Fatalf("%+v %+v", refused, notes)
	}
	for _, in := range [][2]any{{"", []string{"bucket"}}, {"data", []string(nil)}} {
		if r, n := LadderBundles(in[0].(string), in[1].([]string), nil, errors.New("x")); r != nil || n != nil {
			t.Fatal(in, r, n)
		}
	}
}

// TestProducersKeyedByEnvironment (DM-11): producers keyed by environment
// over the platform map: an environment the offering is available in that
// no producer names is OfferingWithoutProducer at producers.<env>, a map
// not read leaves the plan to a person, and an observed producer makes the
// offering everywhere, so no person is asked.
func TestProducersKeyedByEnvironment(t *testing.T) {
	cnpg, rds := pinned("reg.io/acme/cnpg"), pinned("reg.io/acme/rds")
	reg := (&fakeRegistry{}).add(Block{Ref: cnpg}).add(Block{Ref: rds})
	keyed := map[string][]byte{ProducersFile: []byte("producers: {dev: " + cnpg.String() + ", production: " + rds.String() + "}\n")}
	plan := func(files map[string][]byte, av Availability, err error) (Plan, error) {
		k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: &fakePlanner{files: files}}, Registry: reg,
			Availability: func(context.Context) (Availability, error) { return av, err }})
		return k.PlanChange(t.Context(), Change{Kind: KindOffering, Name: "postgresql"})
	}
	if _, err := plan(keyed, dataLadder, nil); err != nil {
		t.Fatal(err)
	}
	dataLadder["data"][1].Offerings = append(dataLadder["data"][1].Offerings, "postgresql")
	defer func() { dataLadder["data"][1].Offerings = []string{"bucket"} }()
	p, err := plan(keyed, dataLadder, nil)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.OfferingWithoutProducer || r.Path != "producers.data-staging" || len(p.Refusals) != 1 {
		t.Fatalf("%+v %v", p.Refusals, err)
	}
	p, err = plan(keyed, nil, errors.New("no map"))
	if err != nil || len(p.Notes) != 1 || p.Notes[0].Code != refusal.AvailabilityUnchecked || !slices.Contains(p.NeedsPerson, refusal.AvailabilityUnchecked) ||
		!strings.Contains(p.Notes[0].Message, "no map") {
		t.Fatalf("%+v %v", p, err)
	}
	if p, err := plan(observed, nil, errors.New("no map")); err != nil || slices.Contains(p.NeedsPerson, refusal.AvailabilityUnchecked) {
		t.Fatal(p, err)
	}
}

// TestPlatformMapAvailability: the platform map's ladders answer their
// environments in path order with what each offers; an environment that
// lists no offerings, or that the map does not hold, is unlisted, which a
// golden path's bundles read as a note and an offering's producers as a
// map not read, never as "offers none".
func TestPlatformMapAvailability(t *testing.T) {
	m := platformMap
	m.Ladders = append(m.Ladders, MapLadder{Name: "ghost", Path: []string{"nowhere"}})
	av := m.Availability()
	web := av["web"]
	if len(web) != 3 || !web[0].Unlisted || web[1].Name != "staging" || !slices.Equal(web[2].Offerings, []string{"postgresql", "redis"}) || !av["ghost"][0].Unlisted {
		t.Fatalf("%+v", av)
	}
	refused, notes := LadderBundles("web", []string{"postgresql"}, av, nil)
	if len(refused) != 1 || refused[0].Path != "environments.staging" || len(notes) != 1 || notes[0].Code != refusal.AvailabilityUnchecked || notes[0].Path != "environments.dev" {
		t.Fatalf("%+v %+v", refused, notes)
	}
	k := NewKernel(Options{Availability: func(context.Context) (Availability, error) { return av, nil }})
	if _, err := k.availability(t.Context(), "postgresql"); err == nil || !strings.Contains(err.Error(), "lists no offerings for nowhere") {
		t.Fatal(err)
	}
	listed := PlatformMap{Environments: []MapEnvironment{{Name: "dev", Offerings: []string{"postgresql"}}}, Ladders: []MapLadder{{Name: "web", Path: []string{"dev"}}}}
	k = NewKernel(Options{Availability: func(context.Context) (Availability, error) { return listed.Availability(), nil }})
	if envs, err := k.availability(t.Context(), "postgresql"); err != nil || !slices.Equal(envs, []string{"dev"}) {
		t.Fatal(envs, err)
	}
}

// TestAvailabilityReadsTheFactsMap: what each environment offers has one
// source per plan. A kernel whose facts hold the platform map judges
// availability from that map, never "no reader is configured" beside it;
// a reader answers only when the facts hold no map.
func TestAvailabilityReadsTheFactsMap(t *testing.T) {
	listed := PlatformMap{Environments: []MapEnvironment{{Name: "dev", Offerings: []string{"postgresql"}}}, Ladders: []MapLadder{{Name: "web", Path: []string{"dev"}}}}
	k := NewKernel(Options{Facts: func(context.Context) Facts { return Facts{Map: &listed} },
		Availability: func(context.Context) (Availability, error) { return nil, errors.New("a second read") }})
	if envs, err := k.availability(t.Context(), "postgresql"); err != nil || !slices.Equal(envs, []string{"dev"}) {
		t.Fatal(envs, err)
	}
	k = NewKernel(Options{Facts: func(context.Context) Facts { return Facts{Map: &listed} }})
	if envs, err := k.availability(t.Context(), "postgresql"); err != nil || !slices.Equal(envs, []string{"dev"}) {
		t.Fatal(envs, err)
	}
}
