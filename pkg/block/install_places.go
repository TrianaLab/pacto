package block

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/producer"
)

// ClaimPlace is where one claim on an offering a producer makes renders:
// the consumer and environment that claim it and, for a workload offering,
// the member the environment is placed on.
type ClaimPlace struct {
	Offering    string `json:"offering"`
	Service     string `json:"service" doc:"The consuming service"`
	Environment string `json:"environment,omitempty" doc:"The environment the claim is made in; absent when the consumer declares none"`
	RendersOn   string `json:"rendersOn" enum:"workload,control-plane" doc:"workload renders on the member the environment is placed on, control-plane on the hub"`
	Cluster     string `json:"cluster,omitempty" doc:"For a workload offering, the member the environment is placed on; absent for control-plane, or when the placements or the environment are not read"`
}

// producerEnvironments are the environments the offerings name repo's
// producer in (DM-11), sorted; an offering that names it for every
// environment adds none.
func producerEnvironments(offerings []Block, repo string) []string {
	var out []string
	for _, o := range offerings {
		for _, q := range o.Requires {
			if q.Kind == RequirementProducer && q.Ref != "" && ParseRef(q.Ref).Repo == repo {
				out = append(out, q.Environments...)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// placedSuggestions (DM-33) are the members placements puts the
// environments envs on that do not hold the producer, or whose inventory
// was not read, sorted: who to install it on next.
func placedSuggestions(d producer.Doc, src string, installed map[string][]InstalledProducer, envs []string, placements map[string][]string) []string {
	var out []string
	for _, env := range envs {
		for _, m := range placements[env] {
			if memberState(d, src, installed, m) != InstallInstalled {
				out = append(out, m)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// claimPlaces is where each claim on offerings renders, from who uses each
// one (uses) and the members placements puts each environment on (nil when
// unread). A use the caller may not see is never named. why says what was
// not read, "" when all of it was.
func claimPlaces(ctx context.Context, uses func(context.Context, Kind, Ref) ([]Use, error), offerings []Block, placements map[string][]string) (out []ClaimPlace, why []string) {
	if uses == nil {
		return nil, nil // ponytail: a kernel with no fleet reader names no claim; every surface sets one
	}
	for _, o := range offerings {
		got, err := uses(ctx, KindOffering, o.Ref)
		var part *PartialUses
		switch {
		case errors.As(err, &part):
			got = part.Uses
			why = append(why, "the claims on "+o.Name+": "+part.Reason)
		case err != nil:
			why = append(why, "the claims on "+o.Name+": "+err.Error())
			continue
		}
		on := producer.RendersOnWorkload
		if b, err := producer.ParseBinding(o.Files[ProducersFile]); err == nil && b.RendersOn != "" {
			on = b.RendersOn
		}
		for _, u := range got {
			if u.Hidden || u.Service == "" {
				continue
			}
			c := ClaimPlace{Offering: o.Name, Service: u.Service, Environment: u.Environment, RendersOn: on}
			members := placements[u.Environment]
			if on != producer.RendersOnWorkload || len(members) == 0 {
				out = append(out, c)
				continue
			}
			for _, m := range members {
				c.Cluster = m
				out = append(out, c)
			}
		}
	}
	slices.SortFunc(out, func(a, b ClaimPlace) int {
		return cmp.Or(cmp.Compare(a.Offering, b.Offering), cmp.Compare(a.Service, b.Service), cmp.Compare(a.Environment, b.Environment), cmp.Compare(a.Cluster, b.Cluster))
	})
	return out, why
}
