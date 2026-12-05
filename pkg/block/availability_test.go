package block

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/refusal"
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
// is ArgumentInvalid; a map not read is a note, never a pass; a path with
// no ladder or no bundle is not judged.
func TestBundledOfferingUnavailableOnLadder(t *testing.T) {
	refused, notes := LadderBundles("data", []string{"postgresql", "bucket"}, dataLadder, nil)
	if len(refused) != 1 || refused[0].Code != refusal.OfferingNotAccepted || refused[0].Path != "environments.data-staging" ||
		!strings.Contains(refused[0].Message, "postgresql is not available in data-staging") || notes != nil {
		t.Fatalf("%+v %+v", refused, notes)
	}
	if refused, _ := LadderBundles("web", []string{"bucket"}, dataLadder, nil); len(refused) != 1 || refused[0].Code != refusal.ArgumentInvalid {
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
