package block

import (
	"cmp"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/refusal"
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
		// The golden path's own field, not the caller's argument: its
		// owner or the map's owner fixes it.
		return []refusal.Refusal{*refusal.New(refusal.NotFound, "service.template.ladder", "the golden path names ladder "+ladder+
			", which the platform map does not hold (it holds "+cmp.Or(strings.Join(sortedLadders(av), ", "), "none")+
			"), so whether its environments offer what the golden path bundles cannot be checked: a person adds ladder "+ladder+
			" to the platform map, or publishes the golden path naming one of the map's ladders, and the create is planned again").
			WithCLI("pacto block plan ladder/<map> --set ladders." + ladder + ".path=<environments>, or publish the golden path with a template.ladder the map holds").
			WithMCP("pacto_block_plan with kind ladder (edit ladders." + ladder + ".path), a draft a person publishes")}, nil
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
					"The offering "+b+" is not available in "+e.Name+", an environment of the "+ladder+" ladder: make it available there, or drop it from the golden path"))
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

// availableNowhere is the note of an offering's plan when the path to
// production lists the offerings of some environment and none lists the
// offering (OfferingAvailableNowhere): no team can claim it yet. nil for
// another kind or a removal, when an environment offers it, or when no
// environment lists its offerings (unknown, never "nowhere").
func availableNowhere(c Change, name string, m *PlatformMap) *Note {
	if c.Kind != KindOffering || removes(c) || m == nil || len(c.AvailableIn) > 0 {
		return nil
	}
	listed := false
	for _, e := range m.Environments {
		if e.Offerings == nil {
			continue
		}
		if slices.Contains(e.Offerings, name) {
			return nil
		}
		listed = true
	}
	if !listed {
		return nil
	}
	e, _ := refusal.Lookup(refusal.OfferingAvailableNowhere)
	return &Note{Code: refusal.OfferingAvailableNowhere, Path: "environments", Message: "no environment of the path to production offers " + name + " yet, so no team can claim it", Next: e.Next}
}
