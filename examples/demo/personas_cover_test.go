package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// teamKeyOf is the one team key (data/api/identity.ts teamKey): team-x, team/x, x-team and x are one team.
var teamAffix = regexp.MustCompile(`^team[-/:\s]+|[-/\s]+team$`)

func teamKeyOf(t string) string {
	return teamAffix.ReplaceAllString(strings.ToLower(strings.TrimSpace(t)), "")
}

// narrative is the services the demo's story and its audit routes act on (Home, Delivery, the decision pages and the
// Stages the Switch person menu is for). ponytail: a named list, not every Stage of the 18-domain organization, whose
// teams are background and have no person on the menu; widen it when a route acts on another team's Stage.
var narrative = []string{"payments-service", "payments-webhooks", "pay-agent", "orders-service", "billing-cycles", "subscriptions", "fee-calculator", "notification-worker"}

// TestEveryStageOwnerHasAPersona is R12-11 (RC38): every team that owns a service of the demo's narrative has a person on
// the Switch person menu that person.may lets act for it, so no Stage (orders-service, owned by commerce) is one nobody
// in the demo can operate.
func TestEveryStageOwnerHasAPersona(t *testing.T) {
	snap := fleet.NewQuery(demoFleet(t)).SnapshotForSerialization()
	people := []story.Persona{story.Alice, story.Sam, story.Lena, story.Carol, story.Pat}
	found := 0
	for _, x := range snap.Services {
		if x.Template || !slices.Contains(narrative, x.Name) {
			continue
		}
		rev := fleet.NewestRevision(snap, x, nil)
		if rev == nil || rev.Contract == nil || rev.Contract.Service.Owner.Team == "" {
			continue
		}
		found++
		owner := teamKeyOf(rev.Contract.Service.Owner.Team)
		if !slices.ContainsFunc(people, func(p story.Persona) bool {
			var teams []string
			for _, g := range p.Groups {
				teams = append(teams, teamKeyOf(strings.TrimPrefix(g, "team-")))
			}
			return facts.MayOf(facts.Caller{Mode: "shared", Teams: teams, User: p.User}, owner, "operate").Allowed
		}) {
			t.Errorf("%s is owned by team %s and no persona may act for it", x.Name, owner)
		}
	}
	if found < 4 {
		t.Fatalf("the demo's narrative names %d owned services, want its payments, orders and billing ones", found)
	}
}

// TestEveryObjectOwnerReadsOnce is R13-01 and R13-08 (RC85, RC38) on the demo's own fleet: asked by the object (person.may
// @service:<name>, facts.ObjectOwner), every narrative service is one a persona may publish and operate with the teams the
// session gives them (team- prefix only stripped, as factCaller does: commerce-team and team/commerce are one team on the
// server, never per page).
func TestEveryObjectOwnerReadsOnce(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	people := []story.Persona{story.Alice, story.Sam, story.Lena, story.Carol, story.Pat}
	callerOf := func(p story.Persona) facts.Caller {
		c := facts.Caller{Mode: "shared", User: p.User}
		for _, g := range p.Groups {
			c.Teams = append(c.Teams, strings.TrimPrefix(g, "team-"))
		}
		return c
	}
	for _, n := range narrative {
		o := facts.ObjectOwner(q, nil, "service:"+n)
		if !o.Known || len(o.Teams) == 0 {
			t.Errorf("%s: owner %+v, want its team", n, o)
			continue
		}
		for _, verb := range []string{"publish", "operate"} {
			if !slices.ContainsFunc(people, func(p story.Persona) bool { return facts.MayOfObject(callerOf(p), o, verb).Allowed }) {
				t.Errorf("%s (team %v): no persona may %s it", n, o.Teams, verb)
			}
		}
	}
}

// TestEveryOfferingOwnerHasAPersona is R14-07 (RC38): every team that owns an offering of the demo (objectstore's storage,
// postgresql's infra-data, the platform-* teams) has a person on the Switch person menu whom person.may lets publish and
// operate it, read by the object as every page reads it; an offering nobody owns is claimable, never locked.
func TestEveryOfferingOwnerHasAPersona(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	snap := q.SnapshotForSerialization()
	people := []story.Persona{story.Alice, story.Sam, story.Lena, story.Carol, story.Pat}
	callerOf := func(p story.Persona) facts.Caller {
		c := facts.Caller{Mode: "shared", User: p.User}
		for _, g := range p.Groups {
			c.Teams = append(c.Teams, strings.TrimPrefix(g, "team-"))
		}
		return c
	}
	found := 0
	for _, x := range snap.Services {
		rev := fleet.NewestRevision(snap, x, nil)
		if rev == nil || rev.Contract == nil || rev.Contract.Service.Offering == "" || rev.Contract.Service.Owner.Team == "" {
			continue
		}
		found++
		o := facts.ObjectOwner(q, nil, "service:"+x.Name)
		for _, verb := range []string{"publish", "operate"} {
			if !slices.ContainsFunc(people, func(p story.Persona) bool { return facts.MayOfObject(callerOf(p), o, verb).Allowed }) {
				t.Errorf("offering %s (team %s): no persona may %s it", x.Name, rev.Contract.Service.Owner.Team, verb)
			}
		}
	}
	if found == 0 {
		t.Fatal("the demo declares no owned offering")
	}
}
