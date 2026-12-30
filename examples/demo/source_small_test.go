package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/catalog/starter"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
)

// TestDemoSmallFleet: the small fleet holds two services of one team, each
// created from a starter golden path; every gate's approvers are that team,
// so no separate approvers stand in its way; every claim names a starter
// interface the starter ladder serves, in each environment, with a starter
// offering the fleet holds at its catalog version.
func TestDemoSmallFleet(t *testing.T) {
	snap, byRef, err := buildSmallFleet()
	if err != nil {
		t.Fatal(err)
	}
	team := smallTeam()
	if team == "" {
		t.Fatal("the starter approval gate names no team")
	}
	offerings := map[string]string{} // starter offering name to catalog version
	for _, e := range starter.Entries() {
		if e.Kind == catalogpack.KindOffering {
			offerings[e.Name] = e.Version
		}
	}
	held := map[string]bool{}
	teams := map[string]bool{}
	var services []*contract.Contract
	for _, r := range snap.Revisions {
		c := r.Contract
		switch {
		case c == nil:
		case c.Service.Offering != "":
			held[c.Service.Name+"@"+c.Service.Version] = true
		case strings.HasPrefix(r.RequestedRef, demoRegistry): // the team's own registry
			services = append(services, c)
			teams[c.Service.Owner.Team] = true
		}
	}
	if len(services) != 2 || len(teams) != 1 || !teams[team] {
		t.Fatalf("%d services of teams %v, want 2 of team %s", len(services), teams, team)
	}
	gates, err := smallGates()
	if err != nil {
		t.Fatal(err)
	}
	for name, g := range gates {
		approvers, _ := g["approvers"].([]any)
		for _, a := range approvers {
			if a != "team:"+team {
				t.Errorf("gate %s: approver %v is not team %s", name, a, team)
			}
		}
	}
	ladder, err := smallLadder()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range services {
		if c.Service.Origin == nil || !strings.Contains(c.Service.Origin.Ref, catalogRegistry+"golden-paths/") {
			t.Errorf("%s: origin %+v is no starter golden path", c.Service.Name, c.Service.Origin)
		}
		for _, cfg := range c.Configurations {
			b := byRef[cfg.Ref] // pinned by the digest the import gave it
			if b == nil || b.Contract.Interface == nil {
				t.Errorf("%s %s: %s is no starter interface", c.Service.Name, cfg.Name, cfg.Ref)
				continue
			}
			for _, env := range ladder.Environments {
				o := env.Interfaces[b.Contract.Service.Name]
				if v := offerings[o]; v == "" || !held[o+"@"+v] || !slices.Contains(env.Offerings, o) {
					t.Errorf("%s %s in %s: interface %s resolves to %q, no starter offering the fleet holds", c.Service.Name, cfg.Name, env.Name, b.Contract.Service.Name, o)
				}
			}
		}
	}
}
