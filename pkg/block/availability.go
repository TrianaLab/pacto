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
	// Unlisted says the platform map lists no offerings for the
	// environment, so what it offers is unknown, never "none".
	Unlisted bool
}

// Availability is m's offerings per environment of each ladder, in the
// ladder's path order; an environment the map does not hold, or that
// lists no offerings, is Unlisted.
func (m PlatformMap) Availability() Availability {
	av := Availability{}
	for _, l := range m.Ladders {
		envs := make([]LadderEnvironment, 0, len(l.Path))
		for _, name := range l.Path {
			e := m.environment(name)
			if e == nil || e.Offerings == nil {
				envs = append(envs, LadderEnvironment{Name: name, Unlisted: true})
				continue
			}
			envs = append(envs, LadderEnvironment{Name: name, Offerings: slices.Clone(e.Offerings)})
		}
		av[l.Name] = envs
	}
	return av
}

// unlisted is the first environment of av that lists no offerings, ""
// when every one does.
func (av Availability) unlisted() string {
	for _, ladder := range sortedLadders(av) {
		for _, e := range av[ladder] {
			if e.Unlisted {
				return e.Name
			}
		}
	}
	return ""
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
	var notes []Note
	for _, e := range envs {
		if e.Unlisted {
			notes = append(notes, unlistedNote("environments."+e.Name, e.Name))
			continue
		}
		for _, b := range bundles {
			if !slices.Contains(e.Offerings, b) {
				out = append(out, *refusal.New(refusal.OfferingNotAccepted, "environments."+e.Name,
					b+" is not available in "+e.Name+", an environment of the "+ladder+" ladder: make it available there, or drop it from the golden path"))
			}
		}
	}
	return out, notes
}

// unlistedNote is the note of a rule over environment env, which the
// platform map lists no offerings for: unknown, never a pass.
func unlistedNote(path, env string) Note {
	e, _ := refusal.Lookup(refusal.AvailabilityUnchecked)
	return Note{Code: refusal.AvailabilityUnchecked, Path: path, Message: "the platform map lists no offerings for " + env + ", so what it offers is unknown", Next: e.Next}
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
