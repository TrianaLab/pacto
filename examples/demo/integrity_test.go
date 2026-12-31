package main

import (
	"cmp"
	"maps"
	"net/url"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// The demo dataset integrity validator (round 13: R13-02, R13-08, R13-09,
// R13-11, R13-12). Every fixture the address can open (boot.js: the story,
// ?state=long, ?state=large, ?state=empty, ?org=, ?cluster=observe, ?fleet=small) is booted
// through bootDemo, the very boot the tab runs, and read through the handler
// the dashboard reads. A violation is a fact of the demo data two surfaces
// would tell differently; the fix belongs in the data (bundles, sources,
// boot.js), never here.

// fixtureBound is how much work one fixture may take to boot to a settled
// state on the host: the tab answers from wasm, several times slower, so a
// host boot past it is a tab that keeps the reader waiting. It is the boot's
// CPU time, never its wall time, which a runner shared by other jobs inflates;
// no test of this package runs in parallel, so the process's CPU time over
// the boot is the boot's own work (its collector's included, as the tab's).
// It is the product's time only without the race detector, which multiplies
// it (the large fleet's boot: about 10 s of work, 2 min under -race), so
// TestDemoBootBudget holds it in make test-fleet-budgets, never under -race,
// as every timed budget is held (pkg/fleet TestBuildBudget).
const fixtureBound = 60 * time.Second

// cpuTime is the CPU time this process has spent so far, user and system.
func cpuTime(t *testing.T) time.Duration {
	t.Helper()
	var r syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &r); err != nil {
		t.Fatalf("read the process CPU time: %v", err)
	}
	return time.Duration(r.Utime.Nano() + r.Stime.Nano())
}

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
		{"long", in(func(b *bootInput) { b.Scale, b.State = "services:40,names:120,offerings:3", "long" })},
		{"large", in(func(b *bootInput) { b.Scale, b.State = "1000", "large" })},
		{"org-large", in(func(b *bootInput) { b.Org = "large" })},
		{"cluster-observe", in(func(b *bootInput) { b.Cluster = "observe" })},
		{"fleet-small", in(func(b *bootInput) { b.Fleet = smallFleetParam })},
	}
}

// bootFixture boots f as the tab does, its timers held (a settled state: what
// the first paint reads), and, without the race detector, fails when its CPU
// time passes fixtureBound.
func bootFixture(t *testing.T, f demoFixture) *demoBoot {
	t.Helper()
	f.in.After = func(time.Duration, func()) {}
	f.in.Dispatch = func(string) {}
	f.in.Report = func(s string) { t.Error(s) }
	t.Cleanup(func() { scale, smallWorld = nil, false })
	start, wall := cpuTime(t), time.Now()
	b, err := bootDemo(f.in)
	if err != nil {
		t.Fatalf("%s: the engine did not boot: %v", f.name, err)
	}
	if took := cpuTime(t) - start; !raceEnabled && took > fixtureBound {
		t.Errorf("%s: the boot took %s of CPU time (%s on the clock), past %s", f.name, took, time.Since(wall).Round(time.Millisecond), fixtureBound)
	}
	return b
}

// TestDemoBootBudget boots every fixture within fixtureBound (bootFixture).
func TestDemoBootBudget(t *testing.T) {
	if raceEnabled {
		t.Skip("a boot's time is the product's only without the race detector: make test-fleet-budgets holds it")
	}
	for _, f := range demoFixtures() {
		t.Run(f.name, func(t *testing.T) { bootFixture(t, f) })
	}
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
			t.Run("ExternalsHaveOneCallerList", func(t *testing.T) { integrityExternalCallers(t, get, q) })
			t.Run("CallersOpenAPage", func(t *testing.T) { integrityCallerPages(t, get, q) })
			t.Run("OfferingKindsSumToTheTotal", func(t *testing.T) { integrityOfferingKinds(t, get) })
			t.Run("SourcesAreOneCount", func(t *testing.T) { integritySources(t, get) })
			t.Run("RegistryIsOneIndex", func(t *testing.T) { integrityRegistry(t, get, q) })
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
func teamStem(name string) string { return contract.TeamName(name) }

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

// integrityClusters: a cluster's "Services that run here" (services,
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
		f := served(t, get, "services", url.Values{"cluster": {c.ID}})
		var page struct {
			Total int `json:"total"`
		}
		get("/api/fleet/entities?kinds=service&limit=1&cluster="+url.QueryEscape(c.ID), &page)
		if want := len(placed[c.ID]); f.Total != want || page.Total != want {
			t.Errorf("cluster %s: services counts %d, its page lists %d, %d services are placed on it", c.Name, f.Total, page.Total, want)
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

// integrityExternalCallers: every external system has one caller list (R13-09):
// its page, the external.callers fact and the "Is called by" of every contract
// that stands for it (an alias, its vendor's or claimer's contract) name the
// same services, and a declared dependent of such a contract is among them.
func integrityExternalCallers(t *testing.T, get func(string, any), q *fleet.Query) {
	snap := q.Snapshot()
	for _, k := range slices.Sorted(maps.Keys(snap.Externals)) {
		var page struct {
			External struct {
				Consumers []struct {
					Service fleet.EntityRef `json:"service"`
				} `json:"consumers"`
			} `json:"external"`
		}
		get("/api/fleet/entities/external?key="+url.QueryEscape(string(k)), &page)
		var onPage []string
		for _, c := range page.External.Consumers {
			onPage = append(onPage, c.Service.Label)
		}
		slices.Sort(onPage)
		var fact []string
		for _, r := range served(t, get, "external.callers", url.Values{"object": {string(k)}}).Rows {
			v, _ := url.ParseQuery(r)
			fact = append(fact, v.Get("name"))
		}
		slices.Sort(fact)
		if !slices.Equal(onPage, fact) {
			t.Errorf("external %s: its page lists %v, external.callers %v", k, onPage, fact)
		}
		for _, s := range snap.Services {
			if !standsForExternal(snap, snap.Externals[k], s) {
				continue
			}
			var callers []string
			for _, r := range served(t, get, "service.callers", url.Values{"object": {s.Name}}).Rows {
				if v, _ := url.ParseQuery(r); v.Get("route") == "" {
					callers = append(callers, v.Get("name"))
				}
			}
			slices.Sort(callers)
			if !slices.Equal(slices.DeleteFunc(slices.Clone(fact), func(n string) bool { return n == s.Name }), callers) {
				t.Errorf("external %s: its contract %s is called by %v, the external by %v", k, s.Name, callers, fact)
			}
		}
	}
}

// integrityCallerPages: every caller service.callers serves (but a route
// through a gateway, named by its configuration) is a service its page finds,
// by the key the row carries, else its name: an inferred workload's label
// (shop/Deployment/legacy-billing) names no service (crawl r10, x-service-2).
func integrityCallerPages(t *testing.T, get func(string, any), q *fleet.Query) {
	for _, s := range q.Snapshot().Services {
		for _, r := range served(t, get, "service.callers", url.Values{"object": {string(s.Key)}}).Rows {
			v, _ := url.ParseQuery(r)
			if at := cmp.Or(v.Get("key"), v.Get("name")); at != "" {
				if _, err := q.GetService(at); err != nil {
					t.Errorf("%s: caller %q opens no service page (%v)", s.Key, at, err)
				}
			}
		}
	}
}

// standsForExternal says, from the data alone, whether s is a contract of the
// outside system rec: named by its identity or a catalog alias (never the
// platform's own offering, interface or golden path), or with any
// revision (an older one too) owned by external/<identity or alias>.
func standsForExternal(snap *fleet.FleetSnapshot, rec *fleet.ExternalRecord, s *fleet.ServiceRecord) bool {
	if s.Inferred() {
		return false
	}
	ids := append([]string{string(rec.Key)}, rec.Aliases...)
	if slices.Contains(ids, s.Name) && s.Offering == "" && s.Canonical == "" && !s.Template {
		return true
	}
	return slices.ContainsFunc(s.Revisions, func(rk fleet.RevisionKey) bool {
		r := snap.Revisions[rk]
		if r == nil || r.Contract == nil {
			return false
		}
		id, ok := contract.ExternalVendorID(r.Contract.Service.Owner.Team)
		return ok && slices.Contains(ids, id)
	})
}

// integrityOfferingKinds: the catalog's kinds (what you can add, the declared
// ones you cannot, what Pacto found running) are disjoint, the Not available
// to you fold is the last two, and the total the count sentence states is
// their sum (R13-02: 18 + 12 read against a total of 25).
func integrityOfferingKinds(t *testing.T, get func(string, any)) {
	f := func(k string) facts.Fact { return served(t, get, k, nil) }
	req, un, found, na, all := f("offerings.requestable"), f("offerings.unavailable"), f("offerings.found"), f("offerings.notAvailable"), f("offerings.all")
	seen := map[string]string{}
	for _, kind := range []facts.Fact{req, un, found} {
		for _, r := range kind.Rows {
			if k, dup := seen[r]; dup {
				t.Errorf("offering %s is counted as %s and as %s", r, k, kind.Key)
			}
			seen[r] = kind.Key
		}
	}
	if na.Total != un.Total+found.Total {
		t.Errorf("Not available to you counts %d, its parts %d declared + %d found", na.Total, un.Total, found.Total)
	}
	if all.Total != req.Total+na.Total || all.Total != len(seen) {
		t.Errorf("the catalog says %d offerings, its kinds sum to %d + %d (%d distinct)", all.Total, req.Total, na.Total, len(seen))
	}
}

// integritySources: the data sources are one count (R13-02: 94 vs 47): the
// served sources.fleet and sources.connected are the overview's sourceCounts
// (Home's tally and the sidebar) over every source, never the bounded
// least-healthy page of them, each source once.
func integritySources(t *testing.T, get func(string, any)) {
	var ov struct {
		Meta struct {
			SourceCounts fleet.SourceCounts `json:"sourceCounts"`
		} `json:"meta"`
	}
	get("/api/fleet/overview", &ov)
	all, up := served(t, get, "sources.fleet", nil), served(t, get, "sources.connected", nil)
	if sc := ov.Meta.SourceCounts; all.Total != sc.Total || up.Total != sc.Available {
		t.Errorf("sources.fleet %d (connected %d), the overview's sourceCounts %d (available %d)", all.Total, up.Total, sc.Total, sc.Available)
	}
	if d := len(slices.Compact(slices.Sorted(slices.Values(all.Rows)))); d != all.Total {
		t.Errorf("sources.fleet counts %d sources under %d ids", all.Total, d)
	}
}

// integrityRegistry: declare, the builder's Add list and the route panel read
// one registry (R13-11): the services the registry index lists (GET
// /api/block/list kind service, every page) are the services the fleet holds
// a published revision of (what the route panel and a service page read),
// and the served registry.held (what declare and the Add list read) names
// the listed revision of each, a shared gateway included.
func integrityRegistry(t *testing.T, get func(string, any), q *fleet.Query) {
	listed := registryListedServices(get)
	snap := q.Snapshot()
	published := publishedServices(snap)
	for n := range published {
		if listed[n] == "" {
			t.Errorf("the fleet holds a published revision of %s, the registry index lists none", n)
		}
	}
	for n := range listed {
		if !published[n] {
			t.Errorf("the registry index lists %s, the fleet holds no published revision of it", n)
		}
	}
	for _, n := range slices.Sorted(maps.Keys(registryAskedServices(snap))) {
		var want []string
		if ref := listed[n]; ref != "" {
			want = []string{ref}
		}
		if h := served(t, get, "registry.held", url.Values{"object": {n}}); !h.Known || !slices.Equal(h.Rows, want) {
			t.Errorf("registry.held of %s is %v (known %v), the registry index lists %v", n, h.Rows, h.Known, want)
		}
	}
}

// registryListedServices reads every page of the registry index (GET /api/block/list kind service) into service name ->
// listed ref, the first listing of a name winning.
func registryListedServices(get func(string, any)) map[string]string {
	listed := map[string]string{}
	for cur := ""; ; {
		var page struct {
			Blocks []struct {
				Name string `json:"name"`
				Ref  string `json:"ref"`
			} `json:"blocks"`
			Next string `json:"nextCursor"`
		}
		get("/api/block/list?kind=service&pageSize=500&cursor="+url.QueryEscape(cur), &page)
		for _, b := range page.Blocks {
			if _, dup := listed[b.Name]; !dup {
				listed[b.Name] = b.Ref
			}
		}
		if cur = page.Next; cur == "" {
			return listed
		}
	}
}

// publishedServices names the services the fleet holds a published revision of: read from the registry (a resolved
// reference), never a preview's, of a contract that publishes as a service block (no offering, golden path, interface or
// adapter).
func publishedServices(snap *fleet.FleetSnapshot) map[string]bool {
	published := map[string]bool{}
	for _, r := range snap.Revisions {
		if _, pv := block.PreviewOf(r.Version); r.Contract == nil || r.ResolvedRef == "" || pv {
			continue
		}
		if block.FromBundle(block.Ref{}, r.Contract, nil).Kind == block.KindService {
			published[r.Contract.Service.Name] = true
		}
	}
	return published
}

// registryAskedServices names what the three surfaces ask registry.held about: every service a declared dependency calls
// (declare) and every shared gateway, a service that serves the gateway offering (the Add list and the route panel).
func registryAskedServices(snap *fleet.FleetSnapshot) map[string]bool {
	asked := map[string]bool{}
	for _, r := range snap.Relationships {
		if s := snap.Services[r.ToService]; s != nil && r.Provenance == fleet.ProvenanceDeclared && r.Type == fleet.RelationshipDependency {
			asked[s.Name] = true
		}
	}
	for _, s := range snap.Services {
		if r := newestRevision(snap, s); r != nil && r.Contract != nil && slices.ContainsFunc(r.Contract.Configurations, func(c contract.Configuration) bool { return strings.Contains(c.Ref, "/gateway") }) {
			asked[s.Name] = true
		}
	}
	return asked
}

// newestRevision is the newest revision of s by version order, nil for none.
func newestRevision(snap *fleet.FleetSnapshot, s *fleet.ServiceRecord) *fleet.ContractRevision {
	var out *fleet.ContractRevision
	for _, rk := range s.Revisions {
		if r := snap.Revisions[rk]; r != nil && (out == nil || fleet.LessRevisionChrono(out, r)) {
			out = r
		}
	}
	return out
}
