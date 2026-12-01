package block

import (
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// Availability is the platform map's offerings per environment: for each
// ladder, its environments in order, each with the offerings it offers.
type Availability map[string][]LadderEnvironment

// LadderEnvironment is one environment of a ladder and the offerings
// available in it.
type LadderEnvironment struct {
	Name      string
	Offerings []string
}

// availabilityNote is the note of a rule that needs the platform map when
// none was read: unknown, never a pass.
func availabilityNote(path string, err error) Note {
	e, _ := refusal.Lookup(refusal.AvailabilityUnchecked)
	return Note{Code: refusal.AvailabilityUnchecked, Path: path, Message: "the platform map was not read (" + err.Error() + ")", Next: e.Next}
}

// LadderBundles (DM-09) refuses each offering a golden path bundles that
// an environment of the ladder it assigns does not offer, with
// OfferingNotAccepted at environments.<env>. A ladder the map does not hold
// is ArgumentInvalid; a map that could not be read (err) is a note.
func LadderBundles(ladder string, bundles []string, av Availability, err error) ([]refusal.Refusal, []Note) {
	if ladder == "" || len(bundles) == 0 {
		return nil, nil
	}
	if err != nil {
		return nil, []Note{availabilityNote("service.template.ladder", err)}
	}
	envs, ok := av[ladder]
	if !ok {
		return []refusal.Refusal{*refusal.New(refusal.ArgumentInvalid, "service.template.ladder", "the platform map holds no ladder "+ladder)}, nil
	}
	var out []refusal.Refusal
	for _, e := range envs {
		for _, b := range bundles {
			if !slices.Contains(e.Offerings, b) {
				out = append(out, *refusal.New(refusal.OfferingNotAccepted, "environments."+e.Name,
					b+" is not available in "+e.Name+", an environment of the "+ladder+" ladder: make it available there, or drop it from the golden path"))
			}
		}
	}
	return out, nil
}

// sortedLadders is av's ladder names, sorted.
func sortedLadders(av Availability) []string {
	names := make([]string, 0, len(av))
	for n := range av {
		names = append(names, n)
	}
	slices.SortFunc(names, strings.Compare)
	return names
}
