package app

import (
	"context"
	"errors"
	"path"
	"slices"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// blockUses is who uses the block r names in the caller's fleet view (the
// declare request's fleet, else the fleet the block's registry publishes),
// as fleet.BlockUses answers it for an offering, a service and a golden
// path; a source's uses come from sourceUses and a cluster member's from
// memberUses (the environments placed on it).
func (s *Service) blockUses(ctx context.Context, kind block.Kind, r block.Ref) ([]block.Use, error) {
	switch kind {
	case block.KindSource:
		return s.sourceUses(ctx, r)
	case block.KindPlacement:
		return s.placementUses(ctx, r)
	case block.KindClusterMember:
		members, read := s.producerMembers(ctx)
		return memberUses(members, read, r)
	}
	return s.fleetBlockUses(ctx, kind, r)
}

// placementUses is what keeps the placement r names: the platform map the
// caller read still listing the environment it places, at
// environments.<env>, so an environment leaves the map before where it runs
// does. An unread map or placement is never "not in use"; a name no
// placement was published under places nothing.
func (s *Service) placementUses(ctx context.Context, r block.Ref) ([]block.Use, error) {
	m := BlockCallerOf(ctx).Map
	if m == nil {
		return nil, errors.New("the platform map was not read")
	}
	doc, _, err := s.readDeclaration(ctx, placementStore(path.Dir(r.Repo), path.Base(r.Repo)), "")
	if err != nil {
		return nil, err
	}
	env, _ := doc["environment"].(string)
	if env != "" && slices.ContainsFunc(m.Environments, func(e block.MapEnvironment) bool { return e.Name == env }) {
		return []block.Use{{Environment: env, Place: "environments." + env}}, nil
	}
	return nil, nil
}

// fleetBlockUses is blockUses for the kinds the fleet answers: an offering,
// a service and a golden path.
func (s *Service) fleetBlockUses(ctx context.Context, kind block.Kind, r block.Ref) ([]block.Use, error) {
	snap := BlockCallerOf(ctx).Declare.Fleet
	if snap == nil {
		var err error
		if snap, err = s.Fleet(ctx, FleetOptions{Discover: []string{path.Dir(r.Repo)}}); err != nil {
			return nil, err
		}
	}
	return fleet.BlockUses(snap, kind, r)
}
