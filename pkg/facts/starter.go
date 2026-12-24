package facts

import (
	"slices"

	"github.com/trianalab/pacto/v5/catalog/starter"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

func init() {
	defs["starter.groups"] = Def{Unit: "group", rows: count(starterGroups)}
	defs["starter.offerings"] = Def{Unit: "offering", Scopes: []string{sObject}, rows: count(starterOfferings)}
}

// starterOffers is the offerings of the starter catalog, by group key (other:
// those no group names), each group in its order.
func starterOffers() map[string][]string {
	named, by := map[string]string{}, map[string][]string{}
	for _, g := range starter.Groups {
		for _, n := range g.Names {
			named[n] = g.Key
		}
	}
	offers := map[string]bool{}
	for _, e := range starter.Entries() {
		if e.Kind == "offering" {
			offers[e.Name] = true
			if named[e.Name] == "" {
				by["other"] = append(by["other"], e.Name)
			}
		}
	}
	for _, g := range starter.Groups {
		for _, n := range g.Names {
			if offers[n] {
				by[g.Key] = append(by[g.Key], n)
			}
		}
	}
	return by
}

// starterGroups is each group of starter offerings that holds one, as
// "<key> <label>", Other last.
func starterGroups(*fleet.Query, Scope) ([]string, error) {
	by := starterOffers()
	var rows []string
	for _, g := range append(slices.Clone(starter.Groups), starter.Group{Key: "other", Label: "Other"}) {
		if len(by[g.Key]) > 0 {
			rows = append(rows, g.Key+" "+g.Label)
		}
	}
	return rows, nil
}

// starterOfferings is the starter offerings of one group (object: its key).
func starterOfferings(_ *fleet.Query, s Scope) ([]string, error) {
	return starterOffers()[s.Object], nil
}
