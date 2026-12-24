package facts

import (
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// The catalog's figures (round 13, lane facts): the offerings the platform
// declares, those the reader may add and those it may not, what Pacto found
// running that nobody declared, and who uses one offering. Build's catalog,
// Offerings, the service picker and an offering's page read these, never a
// count of the rows one page of the catalog holds.

func init() {
	obj := []string{sObject}
	// object, when named, keeps one interface category and family: <category>|<family> (either may be empty)
	for k, d := range map[string]Def{
		"offerings.declared":    {Unit: "offering", Scopes: obj, AnyObject: true, rows: count(offeringsDeclared)},
		"offerings.requestable": {Unit: "offering", Scopes: obj, AnyObject: true, rows: count(offeringsRequestable)},
		"offerings.unavailable": {Unit: "offering", Scopes: obj, AnyObject: true, rows: count(offeringsUnavailable)},
		"offerings.found":       {Unit: "offering", Scopes: obj, AnyObject: true, rows: count(offeringsFound)},
		"offering.consumers":    {Unit: "service", Scopes: obj, rows: count(offeringConsumers)},
	} {
		defs[k] = d
	}
}

// offeringFilter is the offering rows of s's interface category and family.
func offeringFilter(s Scope) fleet.EntityFilter {
	cat, fam, _ := strings.Cut(s.Object, "|")
	return fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Category: cat, Family: fam}
}

func offeringsDeclared(q *fleet.Query, s Scope) ([]string, error) {
	f := offeringFilter(s)
	f.Declaration = fleet.DeclarationDeclared
	return q.EntityKeys(f)
}

// offeringsRequestable is the declared offerings the reader may add to a
// service: the consumable ones (an installation offers them here).
func offeringsRequestable(q *fleet.Query, s Scope) ([]string, error) {
	f := offeringFilter(s)
	f.Consumable = true
	req, err := q.EntityKeys(f)
	if err != nil {
		return nil, err
	}
	all, err := offeringsDeclared(q, s)
	decl := set(all)
	return slices.DeleteFunc(req, func(k string) bool { return !decl[k] }), err
}

// offeringsUnavailable is the declared offerings the reader may not add:
// offerings.declared less offerings.requestable, so the two parts sum.
func offeringsUnavailable(q *fleet.Query, s Scope) ([]string, error) {
	all, err := offeringsDeclared(q, s)
	if err != nil {
		return nil, err
	}
	req, err := offeringsRequestable(q, s)
	if err != nil {
		return nil, err
	}
	can := set(req)
	return slices.DeleteFunc(all, func(k string) bool { return can[k] }), nil
}

// offeringsFound is the offerings Pacto found running that no person
// accepted yet (one a person accepted is the declared offering, counted
// once there).
func offeringsFound(q *fleet.Query, s Scope) ([]string, error) {
	f := offeringFilter(s)
	f.Declaration, f.Limit = fleet.DeclarationInferred, fleet.MaxEntityLimit
	l, err := q.Entities(f)
	if err != nil {
		return nil, err
	}
	var rows []string
	for off := 0; ; {
		for _, e := range l.Entities {
			if e.InferredOffering == nil || e.InferredOffering.AcceptedAs == nil {
				rows = append(rows, e.Key)
			}
		}
		off += len(l.Entities)
		if len(l.Entities) == 0 || off >= l.Total {
			return rows, nil
		}
		f.Offset = off
		if l, err = q.Entities(f); err != nil {
			return nil, err
		}
	}
}

// offeringConsumers is every service with a declared, resolved use of a
// provider of the offering (object: its name), as its consumers list holds them.
func offeringConsumers(q *fleet.Query, s Scope) ([]string, error) {
	return q.EntityKeys(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindService}, Consumes: s.Object})
}
