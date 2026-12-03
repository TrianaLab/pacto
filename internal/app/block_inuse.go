package app

import (
	"context"
	"path"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// blockUses is who uses the block r names in the caller's fleet view (the
// declare request's fleet, else the fleet the block's registry publishes),
// as fleet.BlockUses answers it; a source's uses come from sourceUses.
func (s *Service) blockUses(ctx context.Context, kind block.Kind, r block.Ref) ([]block.Use, error) {
	if kind == block.KindSource {
		return s.sourceUses(ctx, r)
	}
	snap := BlockCallerOf(ctx).Declare.Fleet
	if snap == nil {
		var err error
		if snap, err = s.Fleet(ctx, FleetOptions{Discover: []string{path.Dir(r.Repo)}}); err != nil {
			return nil, err
		}
	}
	return fleet.BlockUses(snap, kind, r)
}
