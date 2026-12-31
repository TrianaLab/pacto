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
	// object, when named, keeps one interface category, family and origin: <category>|<family>|<origin> (any may be
	// empty; origin is starter or own, Offerings' Source filter)
	for k, d := range map[string]Def{
		"offerings.declared":    {Unit: "offering", Scopes: obj, AnyObject: true, rows: count(offeringsDeclared)},
		"offerings.requestable": {Unit: "offering", Scopes: obj, AnyObject: true, rows: count(offeringsRequestable)},
		"offerings.unavailable": {Unit: "offering", Scopes: obj, AnyObject: true, rows: count(offeringsUnavailable)},
		"offerings.found":       {Unit: "offering", Scopes: obj, AnyObject: true, rows: notProposed(offeringsFound)},
		// Offerings' Not available to you fold: the declared offerings you may not add, then what Pacto found running
		"offerings.notAvailable": {Unit: "offering", Scopes: obj, AnyObject: true, rows: offeringsNotAvailable},
		// every offering the catalog lists by kind: offerings.requestable, then offerings.notAvailable, so the
		// count sentence's total is the sum of its parts (R13-02: 18 + 12 read against offerings.declared's 25)
		"offerings.all":      {Unit: "offering", Scopes: obj, AnyObject: true, rows: offeringsAll},
		"offering.consumers": {Unit: "service", Scopes: obj, rows: count(offeringConsumers)},
		// the golden paths the platform declares, and the services created from one (object: its name)
		"catalog.golden":  {Unit: "golden path", rows: count(goldenPaths)},
		"golden.services": {Unit: "service", Scopes: obj, rows: count(goldenServices)},
	} {
		defs[k] = d
	}
}

// offeringFilter is the offering rows of s's interface category, family and origin.
func offeringFilter(s Scope) fleet.EntityFilter {
	cat, rest, _ := strings.Cut(s.Object, "|")
	fam, origin, _ := strings.Cut(rest, "|")
	return fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Category: cat, Family: fam, Origin: origin}
}

func offeringsDeclared(q *fleet.Query, s Scope) ([]string, error) {
	f := offeringFilter(s)
	f.Declaration = fleet.DeclarationDeclared
	return entityKeys(q, f)
}

// offeringsRequestable is the declared offerings the reader may add to a
// service: the consumable ones a service may add (fleet.AddableToService:
// an environment offering is named by an environment, never added).
func offeringsRequestable(q *fleet.Query, s Scope) ([]string, error) {
	f := offeringFilter(s)
	f.Consumable, f.ForServices = true, true // an environment offering is no offering a service adds
	req, err := entityKeys(q, f)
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
	f.Declaration = fleet.DeclarationInferred
	keys, err := entityKeys(q, f)
	accepted := q.InferredAccepted()
	return slices.DeleteFunc(keys, accepted), err
}

// notProposed is f with the offerings a pending draft proposes left out (convergence round 4, item 9, RC37): a found
// offering already proposed waits for review, so it is counted nowhere as still to bring in, and The catalog's Bring in
// and the create flow's line read this one answer. With no drafts read, nothing is left out.
func notProposed(f func(q *fleet.Query, s Scope) ([]string, error)) func(Input, Scope) ([]string, *float64, bool, error) {
	return func(in Input, s Scope) ([]string, *float64, bool, error) {
		rows, err := f(in.Q, s)
		if err != nil || in.Live == nil || in.Live.Drafts == nil {
			return rows, nil, err == nil, err
		}
		ds, err := in.Live.Drafts()
		if err != nil {
			return nil, nil, false, err
		}
		proposed := map[string]bool{}
		for _, d := range ds {
			if d.Kind == "offering" && d.Name != "" {
				proposed[d.Name] = true
			}
		}
		return slices.DeleteFunc(rows, func(k string) bool { return proposed[k] }), nil, true, nil
	}
}

// offeringsNotAvailable is offerings.unavailable then offerings.found (less
// what a pending draft proposes, as offerings.found serves it): every
// offering the reader cannot add, as the Not available to you fold lists them.
func offeringsNotAvailable(in Input, s Scope) ([]string, *float64, bool, error) {
	un, err := offeringsUnavailable(in.Q, s)
	if err != nil {
		return nil, nil, false, err
	}
	found, _, known, err := notProposed(offeringsFound)(in, s)
	return append(un, found...), nil, known, err
}

// offeringsAll is offerings.requestable then offerings.notAvailable: the
// three kinds, disjoint, so the total is their sum.
func offeringsAll(in Input, s Scope) ([]string, *float64, bool, error) {
	req, err := offeringsRequestable(in.Q, s)
	if err != nil {
		return nil, nil, false, err
	}
	na, _, known, err := offeringsNotAvailable(in, s)
	return append(req, na...), nil, known, err
}

// offeringConsumers is every service with a declared, resolved use of a
// provider of the offering (object: its name), as its consumers list holds them.
func offeringConsumers(q *fleet.Query, s Scope) ([]string, error) {
	return entityKeys(q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindService}, Consumes: s.Object})
}

// goldenPaths is every declared golden path in view.
func goldenPaths(q *fleet.Query, _ Scope) ([]string, error) {
	return entityKeys(q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindService}, Template: fleet.TemplateOnly, Declaration: fleet.DeclarationDeclared})
}

// goldenServices is every service in view whose declared origin resolves to
// the golden path object names, by its name or its service key as every
// service lookup resolves one (a golden path of another domain, the starter
// catalog's, has a key of its own): the rows its page lists as created from it.
func goldenServices(q *fleet.Query, s Scope) ([]string, error) {
	key := fleet.NewServiceKey(s.Object)
	if svc, err := q.LookupService(s.Object); err == nil {
		key = svc.Key
	}
	return entityKeys(q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindService}, Template: fleet.TemplateExclude, CreatedFrom: string(key)})
}
