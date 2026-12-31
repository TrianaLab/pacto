package app

import (
	"context"
	"errors"
	"path"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
)

// blockUses is who uses the block r names in the caller's fleet view (the
// declare request's fleet, else the fleet the block's registry publishes),
// as fleet.BlockUses answers it for an offering, a service and a golden
// path; a source's uses come from sourceUses and a cluster member's from
// memberUses (the environments placed on it and the placements that
// target it).
func (s *Service) blockUses(ctx context.Context, kind block.Kind, r block.Ref) ([]block.Use, error) {
	switch kind {
	case block.KindSource:
		return s.sourceUses(ctx, r)
	case block.KindPlacement:
		return s.placementUses(ctx, r)
	case block.KindLadder:
		return s.ladderUses(ctx, r)
	case block.KindStage:
		return s.stageUses(ctx, r)
	case block.KindClusterMember:
		placements, err := s.memberPlacements(ctx, r)
		if err != nil {
			return nil, err
		}
		members, read := s.producerMembers(ctx)
		return memberUses(members, read, r, placements)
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

// ladderUses is who follows the ladder r names under the platform map the
// caller read (PlatformMap.LadderOf over each service's newest contract in
// the caller's fleet view), or any ladder of it when r names the map
// itself. A service whose contract was not read, or one a label rule
// over labels Pacto does not read leaves unplaced, may follow it, so it
// counts; so does a service the caller cannot see, counted, never named.
// Asked for a next map (withLadderNext, the map a ladder plan proposes),
// it is only the followers next takes off the ladder
// (fleet.LadderBindingsLost): a rename keeps every binding it moves.
func (s *Service) ladderUses(ctx context.Context, r block.Ref) ([]block.Use, error) {
	m := BlockCallerOf(ctx).Map
	if m == nil {
		return nil, errors.New("the platform map was not read")
	}
	snap, err := s.useSnapshot(ctx, r.Repo)
	if err != nil {
		return nil, err
	}
	if next, ok := ctx.Value(ladderNextKey{}).(*block.PlatformMap); ok && next != nil {
		return fleet.LadderBindingsLost(*m, *next, snap, path.Base(r.Repo)), nil
	}
	return fleet.LadderFollowers(*m, snap, path.Base(r.Repo)), nil
}

type ladderNextKey struct{}

// withLadderNext is ctx asking a ladder's uses for the followers next
// takes off it.
func withLadderNext(ctx context.Context, next *block.PlatformMap) context.Context {
	return context.WithValue(ctx, ladderNextKey{}, next)
}

// fleetBlockUses is blockUses for the kinds the fleet answers: an offering,
// a service and a golden path. Read in part, the uses the view shows come
// with the gap (fleet.BlockUses).
func (s *Service) fleetBlockUses(ctx context.Context, kind block.Kind, r block.Ref) ([]block.Use, error) {
	snap, err := s.useView(ctx, r.Repo)
	if err != nil {
		return nil, err
	}
	return fleet.BlockUses(snap, kind, r)
}

// useSnapshot is the caller's fleet view the uses of a block in repo are
// read from (useView); a view read in part is an error, never fewer uses.
func (s *Service) useSnapshot(ctx context.Context, repo string) (*fleet.FleetSnapshot, error) {
	snap, err := s.useView(ctx, repo)
	if err != nil {
		return nil, err
	}
	if gap := fleet.ReadGap(snap); gap != "" {
		return nil, errors.New("the fleet was read in part (" + gap + ")")
	}
	return snap, nil
}

// useView is the caller's own fleet view, else the fleet of repo's registry
// path: the registry's services, from its organization index, are who
// consumes an offering or a service; its listing alone holds only
// offerings and golden paths.
func (s *Service) useView(ctx context.Context, repo string) (*fleet.FleetSnapshot, error) {
	if snap := BlockCallerOf(ctx).Declare.Fleet; snap != nil {
		return snap, nil
	}
	dir := path.Dir(repo)
	return s.Fleet(ctx, FleetOptions{ReadIndex: oci.InstallationRepository(dir, oci.IndexRepository), Discover: []string{dir}})
}

// blockRuns is the environments the service published at repo runs in,
// as the caller's fleet view reports its targets, each once and sorted;
// none when the view cannot be read or reports no environment for it, so
// the kernel judges no route against it.
func (s *Service) blockRuns(ctx context.Context, repo string) []string {
	snap, err := s.useView(ctx, repo)
	if err != nil {
		return nil
	}
	return runsIn(snap, path.Base(repo))
}

// blockSignedHead is the digest of the newest signature-verified revision of
// the service published at repo in the caller's fleet view, the one
// delivery reads (fleet.Query.SignedRevision), and whether Pacto read a
// signature verdict for any of its revisions; "" and false when the view
// cannot be read.
func (s *Service) blockSignedHead(ctx context.Context, repo string) (string, bool) {
	snap, err := s.useView(ctx, repo)
	if err != nil {
		return "", false
	}
	rev, judged := fleet.NewQuery(snap).SignedRevision(path.Dir(repo), path.Base(repo))
	if rev == nil {
		return "", judged
	}
	return rev.Digest, true
}

// runsIn is the environments snap's targets of service run in.
func runsIn(snap *fleet.FleetSnapshot, service string) []string {
	var out []string
	for _, t := range snap.Targets {
		if t.Service == service && t.Environment != "" && !slices.Contains(out, t.Environment) {
			out = append(out, t.Environment)
		}
	}
	slices.Sort(out)
	return out
}
