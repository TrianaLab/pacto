package main

import (
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// The demo dataset integrity validator (round 13: R13-02, R13-08, R13-09,
// R13-11, R13-12). Every fixture the address can open (boot.js: the story,
// ?state=long, ?state=large, ?state=empty, ?org=, ?cluster=observe) is booted
// through bootDemo, the very boot the tab runs, and read through the handler
// the dashboard reads. A violation is a fact of the demo data two surfaces
// would tell differently; the fix belongs in the data (bundles, sources,
// boot.js), never here.

// fixtureBound is how long one fixture may take to boot to a settled state on
// the host: the tab answers from wasm, several times slower, so a host boot
// past it is a tab that keeps the reader waiting.
const fixtureBound = 60 * time.Second

// demoFixture is one state the address opens: in, as boot.js hands it over.
type demoFixture struct {
	name string
	in   bootInput
}

// demoFixtures are every fixture boot.js opens, from the same switches
// (boot.js FIXTURES: long and large are scales).
func demoFixtures() []demoFixture {
	in := func(f func(*bootInput)) bootInput {
		b := bootInput{Bundles: os.DirFS("bundles"), Partners: os.DirFS("partners"), Story: os.DirFS("story")}
		if f != nil {
			f(&b)
		}
		return b
	}
	return []demoFixture{
		{"default", in(nil)},
		{"long", in(func(b *bootInput) { b.Scale, b.State = "services:40,names:120", "long" })},
		{"large", in(func(b *bootInput) { b.Scale, b.State = "1000", "large" })},
		{"org-large", in(func(b *bootInput) { b.Org = "large" })},
		{"cluster-observe", in(func(b *bootInput) { b.Cluster = "observe" })},
	}
}

// bootFixture boots f as the tab does, its timers held (a settled state: what
// the first paint reads), and fails past fixtureBound.
func bootFixture(t *testing.T, f demoFixture) *demoBoot {
	t.Helper()
	f.in.After = func(time.Duration, func()) {}
	f.in.Dispatch = func(string) {}
	f.in.Report = func(s string) { t.Error(s) }
	t.Cleanup(func() { scale = nil })
	start := time.Now()
	b, err := bootDemo(f.in)
	if err != nil {
		t.Fatalf("%s: the engine did not boot: %v", f.name, err)
	}
	if took := time.Since(start); took > fixtureBound {
		t.Errorf("%s: the boot took %s, past %s", f.name, took, fixtureBound)
	}
	return b
}

func TestDemoDatasetIntegrity(t *testing.T) {
	for _, f := range demoFixtures() {
		t.Run(f.name, func(t *testing.T) {
			b := bootFixture(t, f)
			get := func(path string, out any) { t.Helper(); getJSON(t, b.Handler, path, out) }
			q := b.Folder.cur.Load()
			t.Run("TeamsHaveOneName", func(t *testing.T) { integrityTeamNames(t, get) })
			t.Run("TeamsHaveAPerson", func(t *testing.T) { integrityTeamPeople(t, get) })
			t.Run("ServicesHaveOneOwner", func(t *testing.T) { integrityOneOwner(t, q) })
			t.Run("VendorsAreNoTeam", func(t *testing.T) { integrityVendors(t, get) })
			t.Run("ClustersCountTheirPlacements", func(t *testing.T) { integrityClusters(t, get, q) })
			if f.in.State == "long" {
				integrityLong(t, get)
			}
		})
	}
}

// owningTeams are the team owners that answer for a service today, by label.
func owningTeams(t *testing.T, get func(string, any)) []fleet.EntityRef {
	t.Helper()
	var owners struct {
		Entities []struct {
			fleet.EntityRef
			Services int `json:"services"`
		} `json:"entities"`
	}
	get("/api/fleet/entities?kinds=owner&limit=500", &owners)
	var out []fleet.EntityRef
	for _, o := range owners.Entities {
		if o.Services > 0 && strings.HasPrefix(o.Key, string(contract.OwnerKindTeam)+":") {
			out = append(out, o.EntityRef)
		}
	}
	if len(out) == 0 {
		t.Fatal("the demo lists no owning team")
	}
	return out
}

// teamStem is a team name with the spellings that name the same team taken
// off (team/x, team-x, x-team, case): two owning teams with one stem are one
// team under two names (R13-08).
func teamStem(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	n = strings.TrimPrefix(strings.TrimPrefix(n, "team/"), "team-")
	return strings.TrimSuffix(n, "-team")
}

// integrityTeamNames: every owning team has one canonical name.
func integrityTeamNames(t *testing.T, get func(string, any)) {
	byStem := map[string][]string{}
	for _, o := range owningTeams(t, get) {
		byStem[teamStem(o.Label)] = append(byStem[teamStem(o.Label)], o.Label)
	}
	for stem, names := range byStem {
		if len(names) > 1 {
			t.Errorf("team %s goes by %d names: %v", stem, len(names), names)
		}
	}
}

// integrityTeamPeople: every owning team's page lists a person who may act
// for it: a DRI or an owner-policy signer, never only a mailbox.
func integrityTeamPeople(t *testing.T, get func(string, any)) {
	for _, o := range owningTeams(t, get) {
		var team struct {
			Members []struct {
				Role    string   `json:"role"`
				Sources []string `json:"sources"`
			} `json:"members"`
		}
		get("/api/fleet/team?owner="+url.QueryEscape(o.Key), &team)
		person := slices.ContainsFunc(team.Members, func(m struct {
			Role    string   `json:"role"`
			Sources []string `json:"sources"`
		}) bool {
			return m.Role == "dri" || slices.Contains(m.Sources, "owner-policy")
		})
		if !person {
			t.Errorf("team %s lists no person who can act for it (members %v)", o.Label, team.Members)
		}
	}
}

// integrityOneOwner: no service has two owners: every revision of it that
// runs names the team its newest revision names (an older owner is a
// handover, never a dispute).
func integrityOneOwner(t *testing.T, q *fleet.Query) {
	for _, l := range q.Snapshot().Limitations {
		if l.Code == fleet.LimitationOwnerConflict {
			t.Errorf("%s", l.Message)
		}
	}
}

// integrityVendors: an outside system's vendor is never listed as a team of
// the organization that owns a service.
func integrityVendors(t *testing.T, get func(string, any)) {
	for _, o := range owningTeams(t, get) {
		if strings.HasPrefix(o.Label, "external/") {
			t.Errorf("owner %s is a vendor, not a team of the organization", o.Label)
		}
	}
}

// integrityClusters: a cluster's "Services that run here" (cluster.services,
// scoped by the cluster's id: a name is display only) counts the services
// placed on it and the services its page lists.
func integrityClusters(t *testing.T, get func(string, any), q *fleet.Query) {
	snap := q.Snapshot()
	placed := map[string]map[string]bool{}
	for _, tg := range snap.Targets {
		if tg.Cluster == "" || tg.ServiceKey == "" {
			continue
		}
		if placed[tg.Cluster] == nil {
			placed[tg.Cluster] = map[string]bool{}
		}
		placed[tg.Cluster][string(tg.ServiceKey)] = true
	}
	// a workload no contract describes runs there too (an inferred service)
	for k, s := range snap.Services {
		if s.Inferred() && s.Workload != nil && s.Workload.Cluster != "" {
			if placed[s.Workload.Cluster] == nil {
				placed[s.Workload.Cluster] = map[string]bool{}
			}
			placed[s.Workload.Cluster][string(k)] = true
		}
	}
	for _, c := range snap.Clusters {
		f := served(t, get, "cluster.services", url.Values{"object": {c.ID}})
		var page struct {
			Total int `json:"total"`
		}
		get("/api/fleet/entities?kinds=service&limit=1&cluster="+url.QueryEscape(c.ID), &page)
		if want := len(placed[c.ID]); f.Total != want || page.Total != want {
			t.Errorf("cluster %s: cluster.services counts %d, its page lists %d, %d services are placed on it", c.Name, f.Total, page.Total, want)
		}
	}
}

// integrityLong: the long-names fixture shows names at the schema's 63 characters.
func integrityLong(t *testing.T, get func(string, any)) {
	var svcs struct {
		Entities []fleet.EntityRef `json:"entities"`
	}
	get("/api/fleet/entities?kinds=service&limit=500", &svcs)
	if !slices.ContainsFunc(svcs.Entities, func(e fleet.EntityRef) bool { return len(e.Key) >= 60 }) {
		t.Error("?state=long lists no service with a long name")
	}
}
