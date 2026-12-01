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

// TestProducersKeyedByEnvironment (DM-11): producers name the environments
// they make the offering in; an environment the offering is available in
// that no producer names is OfferingWithoutProducer at producers.<env>, an
// environment two producers name does not read, a producer naming none
// makes the offering everywhere and the map is then never read, and a map
// not read leaves the plan to a person.
func TestProducersKeyedByEnvironment(t *testing.T) {
	keyed := map[string][]byte{ProducersFile: []byte("producers:\n  - name: cnpg\n    observed: cnpg\n    environments: [dev]\n" +
		"  - name: rds\n    observed: rds\n    environments: [production]\n")}
	reads := 0
	plan := func(files map[string][]byte, av Availability, err error) (Plan, error) {
		k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: &fakePlanner{files: files}},
			Availability: func(context.Context) (Availability, error) { reads++; return av, err }})
		return k.PlanChange(t.Context(), Change{Kind: KindOffering, Name: "postgresql"})
	}
	p, err := plan(keyed, dataLadder, nil)
	if err != nil {
		t.Fatal(err)
	}
	dataLadder["data"][1].Offerings = append(dataLadder["data"][1].Offerings, "postgresql")
	defer func() { dataLadder["data"][1].Offerings = []string{"bucket"} }()
	p, err = plan(keyed, dataLadder, nil)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.OfferingWithoutProducer || r.Path != "producers.data-staging" || len(p.Refusals) != 1 {
		t.Fatalf("%+v %v", p.Refusals, err)
	}
	p, err = plan(keyed, nil, errors.New("no map"))
	if err != nil || len(p.Notes) != 1 || p.Notes[0].Code != refusal.AvailabilityUnchecked || !slices.Contains(p.NeedsPerson, refusal.AvailabilityUnchecked) {
		t.Fatalf("%+v %v", p, err)
	}
	reads = 0
	if _, err := plan(observed, nil, errors.New("no map")); err != nil || reads != 0 {
		t.Fatal(err, reads)
	}
}

// TestProducersKeyedReadAndUnknown: an environment two producers name does
// not read, no producer judges nothing, and a kernel with no reader of the
// platform map leaves the plan to a person.
func TestProducersKeyedReadAndUnknown(t *testing.T) {
	keyed := map[string][]byte{ProducersFile: []byte("producers:\n  - name: cnpg\n    observed: cnpg\n    environments: [dev]\n")}
	if _, err := ReadProducers([]byte("producers:\n  - {name: a, observed: a, environments: [dev]}\n  - {name: b, observed: b, environments: [dev]}\n")); err == nil ||
		!strings.Contains(err.Error(), "environment dev, which producer a already makes") {
		t.Fatal(err)
	}
	if r, n := ProducersCover("postgresql", nil, nil); r != nil || n != nil {
		t.Fatal(r, n)
	}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: &fakePlanner{files: keyed}}})
	if p, err := k.PlanChange(t.Context(), Change{Kind: KindOffering, Name: "postgresql"}); err != nil || len(p.Notes) != 1 {
		t.Fatal(p, err)
	}
}
