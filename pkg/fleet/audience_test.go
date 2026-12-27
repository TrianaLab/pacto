package fleet_test

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// peopleQuery is three services: app owned by team-a with alice as DRI and
// bob as email contact, lib owned by team-b and solo owned by alice alone.
func peopleQuery(t *testing.T) *fleet.Query {
	t.Helper()
	rev := func(name string, o contract.Owner, d string) fleet.RawRevision {
		digest := "sha256:" + strings.Repeat(d, 64)
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.0",
			Service: contract.Service{Name: name, Version: "1.0.0", Owner: o}}, RawYAML: []byte(name), FS: fstest.MapFS{}},
			ResolvedRef: "oci://x/" + name + "@" + digest, Digest: digest}
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{}, fleet.NewMemorySource("local", "local", &fleet.Collection{
		Revisions: []fleet.RawRevision{
			rev("app", contract.Owner{Team: "team-a", DRI: "alice", Contacts: []contract.OwnerContact{{Type: "email", Value: "Bob@x.io"}}}, "a"),
			rev("lib", contract.Owner{Team: "team-b"}, "b"),
			rev("solo", contract.Owner{DRI: "alice@x.io"}, "c"),
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	return fleet.NewQuery(snap)
}

// TestMemberships: a person belongs to a team as its DRI, as an email
// contact or by a session group equal to its name, and to nothing else.
func TestMemberships(t *testing.T) {
	q := peopleQuery(t)
	for _, c := range []struct {
		p      fleet.Person
		groups []string
		want   []fleet.Membership
	}{
		{fleet.Person{Login: "alice", Email: "alice@x.io"}, nil, []fleet.Membership{
			{OwnerKey: "dri:alice@x.io", Why: []string{fleet.WhyContractDRI}}, {OwnerKey: "team:team-a", Why: []string{fleet.WhyContractDRI}}}},
		{fleet.Person{Email: "bob@x.io"}, []string{"team-b", "system:authenticated"}, []fleet.Membership{
			{OwnerKey: "team:team-a", Why: []string{fleet.WhyContractContact}}, {OwnerKey: "team:team-b", Why: []string{fleet.WhySessionGroup}}}},
		{fleet.Person{}, nil, []fleet.Membership{}},
	} {
		if got := q.Memberships(c.p, func(t string) bool { return slices.Contains(c.groups, t) }); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Memberships(%+v, %v) = %+v, want %+v", c.p, c.groups, got, c.want)
		}
	}
}

func entityKeys(t *testing.T, q *fleet.Query, f fleet.EntityFilter) []string {
	t.Helper()
	l, err := q.Entities(f)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range l.Entities {
		out = append(out, e.Label)
	}
	slices.Sort(out)
	return out
}

// TestAudienceEntities: a person keeps the services that name them, owner
// keys the services those owners claim, and the owners named.
func TestAudienceEntities(t *testing.T) {
	q := peopleQuery(t)
	svc := []fleet.EntityKind{fleet.KindService}
	me := &fleet.Audience{Person: &fleet.Person{Login: "alice", Email: "alice@x.io"}, OwnerKeys: []string{"team:team-a"}}
	if got := entityKeys(t, q, fleet.EntityFilter{Kinds: svc, Audience: me}); !reflect.DeepEqual(got, []string{"app", "solo"}) {
		t.Errorf("me services = %v", got)
	}
	teams := &fleet.Audience{OwnerKeys: []string{"team:team-b", ""}}
	if got := entityKeys(t, q, fleet.EntityFilter{Kinds: svc, Audience: teams}); !reflect.DeepEqual(got, []string{"lib"}) {
		t.Errorf("teams services = %v", got)
	}
	if got := entityKeys(t, q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOwner}, Audience: me}); !reflect.DeepEqual(got, []string{"team-a"}) {
		t.Errorf("me owners = %v", got)
	}
	if got := entityKeys(t, q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindRevision}, Audience: teams}); len(got) != 1 {
		t.Errorf("teams revisions = %v", got)
	}
	if got := entityKeys(t, q, fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindSource}, Audience: teams}); len(got) != 0 {
		t.Errorf("a source belongs to no audience: %v", got)
	}
}

// TestAudienceScaleReads: over a generated fleet, an owner-key audience
// keeps exactly the estate the ownerKey filter keeps on every read, the
// domains of those services, their targets and the external systems they
// consume, and the map and its pages draw only them.
func TestAudienceScaleReads(t *testing.T) {
	q := scaleQuery(t, 400)
	owners, _ := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOwner}, Limit: 1})
	key := owners.Entities[0].Key
	a := &fleet.Audience{OwnerKeys: []string{key}}
	svc := []fleet.EntityKind{fleet.KindService}
	byKey, _ := q.Entities(fleet.EntityFilter{Kinds: svc, OwnerKey: key, Limit: 1000})
	byAud, _ := q.Entities(fleet.EntityFilter{Kinds: svc, Audience: a, Limit: 1000})
	if byAud.Total == 0 || byAud.Total != byKey.Total {
		t.Fatalf("audience %d services, ownerKey %d", byAud.Total, byKey.Total)
	}
	in := map[string]bool{}
	for _, e := range byAud.Entities {
		in[e.Key] = true
	}
	tgts, _ := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindTarget}, Audience: a, Limit: 1000})
	for _, e := range tgts.Entities {
		if !in[e.ParentService] {
			t.Errorf("target %s of %s is outside the audience", e.Key, e.ParentService)
		}
		in[e.Key] = true
	}
	doms, _ := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindDomain}, Audience: a})
	domsKey, _ := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindDomain}, OwnerKey: key})
	if doms.Total == 0 || doms.Total != domsKey.Total {
		t.Errorf("domains %d, ownerKey %d", doms.Total, domsKey.Total)
	}
	att, _ := q.Attention(fleet.AttentionFilter{Audience: a})
	attKey, _ := q.Attention(fleet.AttentionFilter{OwnerKey: key})
	if att.Total != attKey.Total {
		t.Errorf("attention %d, ownerKey %d", att.Total, attKey.Total)
	}
	audienceMaps(t, q, a, in, byAud.Total, tgts.Total)
}

// audienceMaps checks every grouping of the map drawn for a: its services
// and targets are the audience's, it draws fewer external systems than the
// fleet, and every node of every page is in (services and targets).
func audienceMaps(t *testing.T, q *fleet.Query, a *fleet.Audience, in map[string]bool, services, targets int) {
	t.Helper()
	for _, by := range []string{fleet.MapGroupByDomain, fleet.MapGroupByTeam, fleet.MapGroupByEnvironment} {
		m, err := q.Map(fleet.MapQuery{GroupBy: by, Audience: a})
		full, _ := q.Map(fleet.MapQuery{GroupBy: by})
		if err != nil || m.Totals.Services != services || m.Totals.Targets != targets || m.Totals.Externals >= full.Totals.Externals {
			t.Fatalf("%s map totals %+v (full %+v), %v", by, m.Totals, full.Totals, err)
		}
		for _, g := range m.Groups {
			p, err := q.MapNodes(fleet.MapNodesQuery{GroupBy: by, Group: g.Key, Audience: a})
			if err != nil {
				t.Fatalf("%s %s: %v", by, g.Key, err)
			}
			for _, n := range p.Nodes {
				if !n.External && !in[n.Key] {
					t.Errorf("%s node %s is outside the audience", by, n.Key)
				}
			}
		}
	}
}

// TestOwnerDeclarations: the declarations of an owner key are the current
// claims that name it, with their DRI and contacts; an empty or unknown key
// has none.
func TestOwnerDeclarations(t *testing.T) {
	q := peopleQuery(t)
	got := q.OwnerDeclarations("team:team-a")
	if len(got) != 1 || got[0].Service != "app" || got[0].Owner.DRI != "alice" || len(got[0].Owner.Contacts) != 1 {
		t.Errorf("team-a: %+v", got)
	}
	if d := q.OwnerDeclarations("dri:alice@x.io"); len(d) != 1 || d[0].Service != "solo" {
		t.Errorf("dri: %+v", d)
	}
	if len(q.OwnerDeclarations("")) != 0 || len(q.OwnerDeclarations("team:nobody")) != 0 {
		t.Error("an empty or unknown key has declarations")
	}
}
