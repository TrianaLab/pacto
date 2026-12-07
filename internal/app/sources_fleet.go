package app

import (
	"context"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/internal/fleetsrc"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// sourceKindDataSources is the kind of the fleet source whose rows are the
// data source instances an installation's registry holds.
const sourceKindDataSources = "data-sources"

// installedSources are the fleet sources the data source blocks under each
// --discover registry declare: one advisory source whose rows are the
// instances, an existing applier overlap an ApplierOverlap limitation on
// both rows, and one OpenCost source per cost instance. A registry with no
// pacto-sources adds nothing; an unreadable one is an advisory source that
// says so, never an empty list.
//
// ponytail: a registry cost source is read with no token (its secretKeyRef
// needs the operator to mount it) and its host is not checked against
// sources.allowedHosts here (the planner checked it before publishing);
// mount the Secret and read the settings when an OpenCost behind auth or a
// tenant with push rights to pacto-sources matters.
func (s *Service) installedSources(ctx context.Context, opts FleetOptions) []fleet.Source {
	var out []fleet.Source
	for i, registry := range opts.Discover {
		id := sourceID(sourceKindDataSources, i, len(opts.Discover))
		repo := path.Join(registry, sourcesRepo)
		all, _, err := s.sourceInstances(ctx, repo)
		at := s.env().now()
		col := &fleet.Collection{Advisory: true}
		switch {
		case err != nil:
			col.State = &fleet.SourceState{Status: fleet.SourceUnavailable, ObservedAt: &at,
				Error: &fleet.SourceError{Code: "SOURCES_UNREAD", Message: "the data sources in " + repo + " could not be read"}}
		case len(all) == 0:
			continue
		default:
			col.Providers = instanceRows(all, repo, at)
			out = append(out, s.costSources(all, opts.OpenCost)...)
			out = append(out, s.childSources(ctx, all, opts.Detected)...)
		}
		out = append(out, fleet.NewMemorySource(id, sourceKindDataSources, col))
	}
	return out
}

// ApplierSources reads the data source instances under each registry's
// pacto-sources (the --discover registries the fleet reads them from), for
// the applier overlaps a delivery status row names; nil with no registry.
func (s *Service) ApplierSources(registries []string) func(context.Context) ([]block.Source, error) {
	if len(registries) == 0 {
		return nil
	}
	return func(ctx context.Context) ([]block.Source, error) {
		var out []block.Source
		for _, registry := range registries {
			all, _, err := s.sourceInstances(ctx, path.Join(registry, sourcesRepo))
			if err != nil {
				return nil, err
			}
			out = append(out, all...)
		}
		return out, nil
	}
}

// instanceRows are one provider row per instance, as of at.
func instanceRows(all []block.Source, repo string, at time.Time) []fleet.Provider {
	rows := make([]fleet.Provider, len(all))
	for i, src := range all {
		rows[i] = fleet.Provider{ID: "source:" + src.Name, Name: src.Type(), Status: fleet.SourceAvailable, AsOf: &at,
			Evidence: "data source " + src.Name + " in " + repo + " at " + src.Digest, UsedFor: []string{"data-source"}}
	}
	overlaps := block.Overlaps(all)
	for i := range rows {
		for _, r := range overlaps[all[i].Name] {
			rows[i].Status = fleet.SourcePartial
			rows[i].Limitations = append(rows[i].Limitations, fleet.Limitation{Code: string(r.Code), Message: r.Message})
		}
	}
	return rows
}

// costSources are the OpenCost sources of the cost instances in all. A
// --opencost source of the same name wins, and a URL the fleet would refuse
// is left out (its row still lists it).
func (s *Service) costSources(all []block.Source, flags []fleetsrc.OpenCostSpec) []fleet.Source {
	var out []fleet.Source
	for _, src := range all {
		url, _ := src.Doc["url"].(string)
		currency, _ := src.Doc["currency"].(string)
		if src.Type() != "cost" || fleetsrc.CheckSourceURL("opencost", url) != nil ||
			slices.ContainsFunc(flags, func(f fleetsrc.OpenCostSpec) bool { return f.Name == src.Name }) {
			continue
		}
		out = append(out, fleetsrc.NewOpenCostSource(fleetsrc.OpenCostSpec{Name: src.Name, URL: url, Currency: currency}, nil, s.env().now))
	}
	return out
}

// federationTokenEnv prefixes the env var that holds the fleet-read token a
// child installation minted for this parent: PACTO_FEDERATION_TOKEN_<NAME>,
// the instance name upper-cased with dashes as underscores. Never a flag or
// a registry value, so the token stays out of argv and the registry.
const federationTokenEnv = "PACTO_FEDERATION_TOKEN_"

// childSources are the child installation sources of the pacto-installation
// instances in all, each read on behalf of this installation's identity (its
// detection's snapshot key, none when it advertises none). A URL the fleet
// would refuse is left out (its row still lists it).
//
// ponytail: the token comes from the env of the process (the operator
// mounts the instance's secretKeyRef there); read the Secret directly when a
// dashboard serves several parents.
func (s *Service) childSources(ctx context.Context, all []block.Source, detected string) []fleet.Source {
	var path []string
	if cfg := s.InstallationConfig(detected); cfg != nil {
		if d, _ := cfg(ctx); d != nil && d.Identity != "" {
			path = []string{d.Identity}
		}
	}
	var out []fleet.Source
	for _, src := range all {
		url, _ := src.Doc["url"].(string)
		if src.Type() != fleet.SourceKindInstallation || fleetsrc.CheckSourceURL(fleet.SourceKindInstallation, url) != nil {
			continue
		}
		env := federationTokenEnv + strings.ToUpper(strings.ReplaceAll(src.Name, "-", "_"))
		out = append(out, fleetsrc.NewInstallationSource(fleetsrc.InstallationSpec{Name: src.Name, URL: url, Token: os.Getenv(env)}, path, nil, s.env().now))
	}
	return out
}
