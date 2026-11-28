package app

import (
	"cmp"
	"context"
	"errors"
	"path"
	"slices"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// blockUses is who uses the block r names in the caller's fleet view (the
// declare request's fleet, else the fleet the block's registry publishes):
// the consumers of an offering's providers, or of a service, keeping, when
// r names a version to retire, those whose range accepts it and no other
// version. A consumer the view hides is counted, never named, and so is a
// provider of the offering it hides. A fleet read in part for any other
// reason is an error: who uses the block is then unknown.
func (s *Service) blockUses(ctx context.Context, kind block.Kind, r block.Ref) ([]block.Use, error) {
	snap := blockCaller(ctx).Declare.Fleet
	if snap == nil {
		var err error
		if snap, err = s.Fleet(ctx, FleetOptions{Discover: []string{path.Dir(r.Repo)}}); err != nil {
			return nil, err
		}
	}
	if gap := readGap(snap); gap != "" {
		return nil, errors.New("the fleet was read in part (" + gap + ")")
	}
	q, name := fleet.NewQuery(snap), path.Base(r.Repo)
	providers, hidden := []fleet.ServiceKey{fleet.NewServiceKeyDomain(contract.OCIDomain(r.Repo), name)}, 0
	if kind == block.KindOffering {
		providers, hidden = nil, q.HiddenProviders(name)
		for _, svc := range snap.Services {
			if svc.Offering == name {
				providers = append(providers, svc.Key)
			}
		}
	}
	var out []block.Use
	for _, n := range consumersOf(q, snap, providers, kind == block.KindService && r.Version != "", r.Version) {
		out = append(out, block.Use{Service: n})
	}
	for range hidden + q.HiddenDependentsOf(providers) {
		out = append(out, block.Use{Hidden: true})
	}
	return out, nil
}

// consumersOf is the consumers of providers by name, sorted; with
// retiring set only those whose range accepts version and no other.
func consumersOf(q *fleet.Query, snap *fleet.FleetSnapshot, providers []fleet.ServiceKey, retiring bool, version string) []string {
	var names []string
	for _, p := range providers {
		uses, _ := q.UsesOf(p)
		for _, u := range uses {
			if (!retiring || onlyVersion(u.Compatibility, version, versionsOf(snap, p))) && !slices.Contains(names, u.Consumer.Label) {
				names = append(names, u.Consumer.Label)
			}
		}
	}
	slices.Sort(names)
	return names
}

// readGap is why snap may miss a use, "" when it is complete or misses only
// what the caller's permissions hide, which blockUses counts.
func readGap(snap *fleet.FleetSnapshot) string {
	if snap.Completeness == fleet.CompletenessComplete {
		return ""
	}
	for _, l := range snap.Limitations {
		if l.Code != fleet.LimitationHiddenByPermissions {
			return l.Message
		}
	}
	if len(snap.Limitations) > 0 {
		return ""
	}
	return string(cmp.Or(snap.Completeness, "unknown"))
}

// versionsOf is every version of provider the fleet holds.
func versionsOf(snap *fleet.FleetSnapshot, provider fleet.ServiceKey) []string {
	var out []string
	for _, rev := range snap.Revisions {
		if rev.ServiceKey == provider {
			out = append(out, rev.Version)
		}
	}
	return out
}

// onlyVersion says a consumer's range may accept version and accepts no
// other version of all: a range Pacto cannot read for version counts, since
// unknown is never "accepts another".
func onlyVersion(rng, version string, all []string) bool {
	if fleet.CheckRange(rng, version) == fleet.RangeUnsatisfied {
		return false
	}
	return !slices.ContainsFunc(all, func(v string) bool { return v != version && fleet.CheckRange(rng, v) == fleet.RangeSatisfied })
}
