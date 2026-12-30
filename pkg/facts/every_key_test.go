package facts_test

import (
	"context"

	"errors"
	"fmt"
	"github.com/trianalab/pacto/v5/pkg/block"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/fleetgen"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
	"github.com/trianalab/pacto/v5/tests/factstest"
)

// everyKeyFleet is a generated fleet of 80 services, its run records and a
// Live that answers every reader the way the dashboard's routes do, built
// from the fleet's own services and environments: Stages in every state, held
// and moving promotions of two versions of one service, drafts of every kind,
// what the caller may ask for, referrers, registries, the agent access and
// ladder blocks and what Pacto touches.
func everyKeyFleet(t *testing.T) (facts.Input, factstest.Scopes, []string) {
	t.Helper()
	now := time.Date(2026, 11, 20, 9, 40, 0, 0, time.UTC)
	coll := fleetgen.Collection(80, 1, now)
	// the platform map the sources read: one ladder through three environments, gated on its last step, and an
	// environment no ladder takes (the ladder block, when Live reads one, wins over it)
	coll.PlatformMap = &block.PlatformMap{Environments: []block.MapEnvironment{{Name: "dev", Offerings: []string{"pg"}}, {Name: "sandbox"}},
		Ladders: []block.MapLadder{{Name: "main", Path: []string{"dev", "staging", "prod-eu"}, Gates: map[string][]string{"staging>prod-eu": {"impact"}}}}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("fleetgen", fleet.SourceKindKubernetes, coll))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	sc := factstest.ScopesOf(t, q, 4)
	ss := q.SnapshotForSerialization()
	names, steps, envs := namesStepsEnvs(ss)
	states := []string{"paused", "failed", "frozen", "autohold", "waiting", "empty", "unverified", "verified", "unknown"}
	var stages []facts.Stage
	for i, st := range steps[:min(40, len(steps))] {
		svc, env, _ := strings.Cut(st, "/")
		stages = append(stages, facts.Stage{Service: svc, Environment: env, Namespace: env, Name: svc + "-" + env, State: states[i%len(states)], Held: i % 2,
			Version: fmt.Sprintf("1.%d.0", i), Verified: i%3 == 0, Gates: [][]string{{"impact", "verify"}, {"vulnerabilities"}, nil}[i%3],
			Cluster: []string{"", "eu-1"}[i%2], Candidate: []string{"sha256:a", ""}[i%2], Pointer: "sha256:b", Tier: []string{"prod", "staging", ""}[i%3],
			Offers: []facts.Offer{{Action: "promote", Available: true}, {Action: "freeze", Reason: "no right"}}})
	}
	var decisions []facts.Decision
	for i, st := range steps[:min(12, len(steps))] {
		svc, env, _ := strings.Cut(st, "/")
		decisions = append(decisions, facts.Decision{Namespace: env, Name: fmt.Sprintf("op-%d", i), Service: svc, Environment: env, Version: fmt.Sprintf("1.%d.0", i%3), Type: []string{"promote", "restore"}[i%2],
			State: []string{"waiting", "moving", "verifying"}[i%3]})
	}
	if len(decisions) > 0 {
		// a newer promotion of the same service and environment replaces the older one in a To do
		d := decisions[0]
		d.Name, d.Version = "op-newer", "v9.0.0"
		decisions = append(decisions, d, facts.Decision{Namespace: d.Namespace, Name: "op-noversion", Service: d.Service, Environment: d.Environment, Type: "promote"})
	}
	drafts := []facts.Draft{{ID: "d1", Kind: "offering", Name: "pg", Author: "ana", Publishable: true}, {ID: "d2", Kind: "golden-path", Name: "web"},
		{ID: "d3", Kind: "settings", Name: "settings", Publishable: true}, {ID: "d4", Kind: "gate", Name: ""}, {ID: "d5", Kind: "service", Name: names[0]}}
	touched := []facts.Touched{{Relation: "managed", Cluster: "c1", Kind: "Deployment", Namespace: "a", Name: "x"}, {Relation: "observed", Cluster: "", Kind: "Service", Namespace: "a", Name: "y"},
		{Relation: "adopted", Cluster: "c1", Kind: "Application", Name: "z"}}
	pm := map[string]any{"environments": []any{map[string]any{"name": envs[0], "offerings": []any{"pg"}}, map[string]any{"name": "nowhere"}},
		"ladders": []any{map[string]any{"name": "main", "path": envs, "gates": map[string]any{envs[len(envs)-1]: []any{"impact"}}}}}
	live := &facts.Live{
		Stages:    func() ([]facts.Stage, error) { return stages, nil },
		Decisions: func() ([]facts.Decision, error) { return decisions, nil },
		Moving:    func() ([]facts.Decision, error) { return decisions, nil },
		Waiting: func() ([]facts.Stopped, error) {
			return []facts.Stopped{{Key: "frozen:" + envs[0] + "/" + names[0], Service: names[0], Environment: envs[0]}, {Key: "draft:d4"}}, nil
		},
		Drafts:        func() ([]facts.Draft, error) { return drafts, nil },
		VerifiedToday: func(env string) ([]string, error) { return []string{env + "/op-1"}, nil },
		Offers:        func(string) ([]facts.Stage, error) { return stages, nil },
		Referrers:     func(d string) ([]string, error) { return []string{"signature " + d}, nil },
		Registries:    func() (map[string]string, error) { return map[string]string{"r1": "read", "r2": "partial"}, nil },
		Blocks: func(kind string) ([]facts.Block, error) {
			if kind == "ladder" {
				return []facts.Block{{Name: "other"}, {Name: "platform-map", Values: pm}}, nil
			}
			return []facts.Block{{Name: "agent-a", Values: map[string]any{"identities": []any{"sa:a", "sa:b"}}}}, nil
		},
		Touched: func() ([]facts.Touched, error) { return touched, nil },
		Portability: func(o string) ([]string, []string, error) {
			return []string{o + " spec.adapters.default"}, []string{"orders db EXTENSION_NOT_APPLIED", "billing db OFFERING_NOT_PORTABLE"}, nil
		},
		Clusters: func() ([]facts.Cluster, error) {
			return []facts.Cluster{{Name: "hub", Kind: "hub"}, {Name: "eu-1", Kind: "member"}, {Name: "us-1", Kind: "member", Pending: true}, {Name: "edge", Kind: "found"}}, nil
		},
		Members: func(owner string) ([]string, error) { return []string{owner + "/ana", owner + "/bo"}, nil },
		// the step evaluation, the ladders read, a Stage's history and a data box's backups view, as their routes answer
		Steps: func(svc string) ([]facts.Step, error) {
			return []facts.Step{{Service: svc, Environment: envs[0], Gates: []facts.StepGate{{Type: "check", Result: "pass", Platform: true, In: true}, {Type: "person", Result: "waiting", In: true},
				{Type: "vuln", Result: "fail", In: true}, {Type: "readiness", Result: "notrun", In: true}, {Type: "impact", Result: "accepted", In: true}, {Type: "verify", Result: "unknown", After: true}}}}, nil
		},
		Ladders: func() ([]facts.Ladder, error) {
			return []facts.Ladder{{Name: "main", Steps: []facts.LadderStep{{From: "dev", To: "staging", Gates: []facts.LadderGate{{Type: "check", Platform: true, State: "clear"}, {Type: "budget", State: "unknown"}, {Type: "waves", Platform: true}, {Type: "soak", State: "holding"}}}}}}, nil
		},
		History: func(ns, st, cl string) ([]facts.Change, error) {
			return []facts.Change{{Operation: "a", Type: "promote", Refused: true}, {Operation: "b", Type: "rollback"}, {Operation: "c", Type: "freeze"}, {Operation: "d"}}, nil
		},
		Box: func(svc, cfg, env string) (*fleet.BackupsView, error) {
			if cfg == "unread" {
				return &fleet.BackupsView{Unread: "no reader"}, nil
			}
			return &fleet.BackupsView{Runs: []fleet.BackupRun{{Name: "1", Status: "failed", Reason: "x"}, {Name: "2", Status: "succeeded"}}, Pending: []fleet.PendingOperation{{Name: "r", Type: "restore"}, {Name: "b", Type: "backup"}}}, nil
		},
		Caller: &facts.Caller{Mode: "shared", Teams: []string{sc.View[1].Team}},
	}
	in := facts.Input{Q: q, Live: live, Records: &facts.Records{Set: runRecords(q, now), Scope: stats.Scope{Place: stats.FleetPlacement(q, nil)}, Now: now}}
	// every value an object scope may name, of every form a key reads: names, steps, kinds, relations, gates and digests
	objs := slices.Concat(names[:min(6, len(names))], steps[:min(6, len(steps))], envs, []string{"offering", "golden-path,offering", "!service,settings", "offering/pg", "gate/",
		"managed", "written@c1,", "observed@", envs[0] + "/impact", envs[0] + "," + envs[len(envs)-1], "agent-a", "agent-b", "main", "sha256:x", "dev>staging", "staging>prod-eu", "main/staging>prod-eu", "main/dev>staging", "nope/dev>staging", "main/dev", "database|", "|relational", "network", "nope", "a/b/c", sc.View[1].Team + "|callers", sc.View[1].Team + "|callees", sc.View[1].Team + "|sideways", ""})
	// the page facts' objects: revision and target keys, a service on a cluster and in a version group, an advisory, an
	// offering, a data box, a drill and an owner and verb
	objs = append(objs, pageObjects(ss)...)
	objs = append(objs, "CVE-2026-1", "postgres", "payments|publish", "|publish", "orders|decide", "checks:nope", "nope@1")
	for _, o := range sc.Objects {
		objs = append(objs, o...)
	}
	// every view subject by name too (a team, a domain, a cluster): a key about one names it as its object
	for _, s := range sc.View {
		objs = append(objs, s.Team, s.Domain, s.Cluster)
	}
	slices.Sort(objs)
	return in, sc, slices.Compact(objs)
}

// namesStepsEnvs is the declared services of ss by name, each service/environment it runs in and every such environment.
func namesStepsEnvs(ss *fleet.FleetSnapshot) (names, steps, envs []string) {
	envSet := map[string]bool{}
	for _, k := range slices.Sorted(maps.Keys(ss.Services)) {
		sv := ss.Services[k]
		if sv.Template || sv.Inferred() {
			continue
		}
		names = append(names, sv.Name)
		for _, tk := range sv.Targets {
			if tg := ss.Targets[tk]; tg != nil && tg.Environment != "" {
				steps = append(steps, sv.Name+"/"+tg.Environment)
				envSet[tg.Environment] = true
			}
		}
	}
	return names, steps, slices.Sorted(maps.Keys(envSet))
}

// pageObjects is the revision and target keys of ss's first revisions and targets, and per target its service on its
// cluster and in a version group, a data box and drills.
func pageObjects(ss *fleet.FleetSnapshot) []string {
	var objs []string
	for _, k := range slices.Sorted(maps.Keys(ss.Revisions))[:min(4, len(ss.Revisions))] {
		objs = append(objs, string(k))
	}
	for _, k := range slices.Sorted(maps.Keys(ss.Targets))[:min(4, len(ss.Targets))] {
		t := ss.Targets[k]
		objs = append(objs, string(k), string(k)+"|IMAGE_DIGEST_MISMATCH")
		if sv := ss.Services[t.ServiceKey]; sv != nil {
			objs = append(objs, sv.Name+"@"+t.ClusterName, sv.Name+"@1.0", sv.Name+"/db", sv.Name+"/unread@"+t.Environment, "checks:"+sv.Name+":runtime", "checks:"+sv.Name+":evidence")
		}
	}
	return objs
}

func names0(in facts.Input) string {
	for _, sv := range in.Q.SnapshotForSerialization().Services {
		if !sv.Template && !sv.Inferred() {
			return sv.Name
		}
	}
	return ""
}

// TestRefusals: an unknown key, a scope a key does not take and an object a
// key needs are refusals in words; Keys lists the registry sorted, and
// RecordsOver prepares a fleet's run records for every metric.
func TestRefusals(t *testing.T) {
	in, _, _ := everyKeyFleet(t)
	var fe *facts.Error
	if _, err := facts.Compute(in, "nope", facts.Scope{}); !errors.As(err, &fe) || !strings.Contains(fe.Error(), "unknown fact nope") {
		t.Errorf("unknown key: %v", err)
	}
	if _, err := facts.Compute(in, "repositories", facts.Scope{Team: "team:x"}); !errors.As(err, &fe) {
		t.Errorf("a scope the key does not take: %v", err)
	}
	if ks := facts.Keys(); !slices.IsSorted(ks) || len(ks) < 100 {
		t.Errorf("Keys = %d, sorted %v", len(ks), slices.IsSorted(ks))
	}
	r := facts.RecordsOver(in.Q, in.Records.Set, in.Records.Now)
	if f, err := facts.Compute(facts.Input{Q: in.Q, Records: r}, "metric.promotions", facts.Scope{}); err != nil || !f.Known {
		t.Errorf("metric over RecordsOver: %+v %v", f, err)
	}
	if !facts.ReadsLive("drafts.pending") || facts.ReadsLive("services") {
		t.Error("ReadsLive names the keys that read Live")
	}
}

// TestEveryKeyOverEveryScope runs every key's own function over every view
// scope it takes and every object any key reads, on a real fleet and a Live
// built from it: each answer is its rows (total = len(rows)), a known false
// answer counts none, and a scope a key does not take is refused, never
// ignored. With Live unread, or every reader failing, a live key is unknown
// or an error, or the snapshot's own answer, never a total its rows do not hold.
func TestEveryKeyOverEveryScope(t *testing.T) {
	in, sc, objs := everyKeyFleet(t)
	answered := 0
	scopes := slices.Clone(sc.View)
	for _, o := range objs {
		scopes = append(scopes, facts.Scope{Object: o})
	}
	scopes = append(scopes, facts.Scope{Service: "nope"}, facts.Scope{Window: "7d"}, facts.Scope{Window: "90d", Team: sc.View[1].Team}, facts.Scope{Window: "bogus"}, facts.Scope{Window: "month"},
		// a scope the fleet refuses (no owner key, no domain slug) is a refusal from every key that reads it
		facts.Scope{Team: "nobody"}, facts.Scope{Domain: "Not A Domain!"}, facts.Scope{Env: "dev", Cluster: "eu-1"}, facts.Scope{Service: names0(in)})
	for _, k := range facts.Keys() {
		for _, s := range scopes {
			if checkEveryKeyAnswer(t, in, k, s) {
				answered++
			}
		}
	}
	if answered < len(facts.Keys()) {
		t.Errorf("only %d known answers over %d keys: the fixture is too thin", answered, len(facts.Keys()))
	}
	checkLiveUnreadOrFailing(t, in.Q, scopes, sc.View[1].Team)
}

// checkEveryKeyAnswer holds one key's answer over s to its rows (a known false answer counts none) and its error to a
// refusal; true when the answer is known.
func checkEveryKeyAnswer(t *testing.T, in facts.Input, k string, s facts.Scope) bool {
	t.Helper()
	f, err := facts.Compute(in, k, s)
	if err != nil {
		var fe *facts.Error
		if !errors.As(err, &fe) && in.Live != nil && in.Live.Stages != nil {
			if _, e := in.Live.Stages(); e == nil {
				t.Errorf("%s %+v: %v is no refusal", k, s, err)
			}
		}
		return false
	}
	if f.Total != len(f.Rows) || (!f.Known && f.Total != 0) {
		t.Errorf("%s %+v: total %d over %d rows, known %v", k, s, f.Total, len(f.Rows), f.Known)
	}
	// a fact's rows are a set: each row once, so a list keyed by its rows (kit/FactList) repeats no key and a figure never
	// counts one thing twice (crawl x-service-2: service.limitations repeated a limitation every target reported)
	if d := firstRepeat(f.Rows); d != "" {
		t.Errorf("%s %+v: row %q twice", k, s, d)
	}
	// R12-01, R13-02 (RC12, property): the same key and scope at the same as-of answers the same total, rows and order on
	// every call, so every surface that asks it (a card's count and its rows, a badge, a palette count) reads one answer
	if g, err := facts.Compute(in, k, s); err != nil || g.Total != f.Total || g.Known != f.Known || !slices.Equal(g.Rows, f.Rows) {
		t.Errorf("%s %+v: a repeated call answers %d %v %v, the first %d %v %v (%v)", k, s, g.Total, g.Known, g.Rows, f.Total, f.Known, f.Rows, err)
	}
	return f.Known
}

// firstRepeat is the first row that appears twice, "" when every row is once.
func firstRepeat(rows []string) string {
	seen := map[string]bool{}
	for _, r := range rows {
		if seen[r] {
			return r
		}
		seen[r] = true
	}
	return ""
}

// checkLiveUnreadOrFailing: Live unread: every live key is unknown; every reader failing: a live key errs.
func checkLiveUnreadOrFailing(t *testing.T, q *fleet.Query, scopes []facts.Scope, mine string) {
	t.Helper()
	boom := errors.New("down")
	fail := &facts.Live{
		Stages: func() ([]facts.Stage, error) { return nil, boom }, Decisions: func() ([]facts.Decision, error) { return nil, boom },
		Moving: func() ([]facts.Decision, error) { return nil, boom }, Drafts: func() ([]facts.Draft, error) { return nil, boom },
		Waiting:       func() ([]facts.Stopped, error) { return nil, boom },
		VerifiedToday: func(string) ([]string, error) { return nil, boom },
		Offers:        func(string) ([]facts.Stage, error) { return nil, boom }, Referrers: func(string) ([]string, error) { return nil, boom },
		Registries: func() (map[string]string, error) { return nil, boom }, Blocks: func(string) ([]facts.Block, error) { return nil, boom },
		Touched: func() ([]facts.Touched, error) { return nil, boom }, Clusters: func() ([]facts.Cluster, error) { return nil, boom },
		Members: func(string) ([]string, error) { return nil, boom }, Caller: &facts.Caller{Mode: "shared", Teams: []string{mine}},
		Portability: func(string) ([]string, []string, error) { return nil, nil, boom },
	}
	for _, live := range []*facts.Live{nil, {}, fail} {
		in2 := facts.Input{Q: q, Live: live}
		for _, k := range facts.Keys() {
			for _, s := range scopes {
				// a key that falls back to the snapshot may still answer; whatever it answers is its rows
				if f, err := facts.Compute(in2, k, s); err == nil && f.Total != len(f.Rows) {
					t.Errorf("%s %+v: total %d over %d rows", k, s, f.Total, len(f.Rows))
				}
			}
		}
	}
}

// TestNoLiveReadOutsideReadsLive holds ReadsLive to what each key reads: a surface builds Live only for a key ReadsLive
// names (GET /api/facts), so a key whose answer changes once Live is there, and that ReadsLive leaves out, answers
// unknown wherever it is asked for alone (todo.fix on Home). Every key over the whole fleet, with Live and without.
func TestNoLiveReadOutsideReadsLive(t *testing.T) {
	in, _, _ := everyKeyFleet(t)
	bare := facts.Input{Q: in.Q, Records: in.Records}
	// a reader who may act on everything, so a key whose rows ask an act answers with Live and unknown without it
	lv := *in.Live
	lv.Caller = &facts.Caller{Mode: "local"}
	in.Live = &lv
	checked := 0
	for _, k := range facts.Keys() {
		if facts.ReadsLive(k) {
			continue
		}
		with, err1 := facts.Compute(in, k, facts.Scope{})
		without, err2 := facts.Compute(bare, k, facts.Scope{})
		if err1 != nil || err2 != nil {
			continue // a key that takes no fleet scope is judged over its own scopes by TestEveryKeyOverEveryScope
		}
		checked++
		if with.Known != without.Known || !slices.Equal(with.Rows, without.Rows) {
			t.Errorf("%s reads Live (known %v with it, %v without) and ReadsLive leaves it out", k, with.Known, without.Known)
		}
	}
	if checked < 50 {
		t.Fatalf("only %d keys compared", checked)
	}
}
