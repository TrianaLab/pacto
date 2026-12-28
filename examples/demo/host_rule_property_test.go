package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// hostAsker is the service the property plans a route for: a published
// service that declares no environment, so each plan asks for its host in
// exactly the environment the request adds.
const hostAsker = "host-asker"

// TestEveryClusterServesAHostOnce (R15-hosts): a gateway on one cluster
// serves a host once, and environments share clusters. Over the demo fleet
// and the scale fixture, for every cluster: a route of a service running
// there in one environment holds a host on that cluster; the tab's block
// plan of another service asking for that host in any environment that runs
// on the cluster is refused HostHeld, naming the holder and its
// environment, and in an environment that runs on none of the holder's
// clusters it plans. The plan is the one the dashboard's field check runs
// (POST /api/block/plan, demoServicePlanner), judged by the provision gate's
// own rule (delivery.ContractHostRefusal).
func TestEveryClusterServesAHostOnce(t *testing.T) {
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	asker := fstest.MapFS{contractFile: {Data: []byte("pactoVersion: \"" + contract.Current() + "\"\nservice:\n  name: " + hostAsker + "\n  version: 1.0.0\n  owner:\n    team: team-web\nworkload: service\n")}}
	b, doc, h := offeringBundle(asker)
	claim := fleet.RawRevision{Bundle: b, Document: doc, RequestedRef: requestedRef(demoRegistry, hostAsker, "1.0.0"), ResolvedRef: demoRegistry + hostAsker + "@" + h, Digest: h}
	for _, fx := range []struct {
		name  string
		scale demoScale
	}{{"demo", nil}, {"scale", demoScale{"services": 80, "clusters": 3}}} {
		t.Run(fx.name, func(t *testing.T) {
			was := scale
			t.Cleanup(func() { scale = was })
			scale = fx.scale
			snap, byRef, err := buildDemoFleet(bundlesFS(t), partners, claim)
			if err != nil {
				t.Fatal(err)
			}
			route := httpRouteRef(t, byRef)
			envClusters, svcClusters, targets := clustersOf(snap)
			holders := hostHolders(snap, targets, svcClusters)
			if len(holders) < 2 {
				t.Fatalf("the fixture places routes on %d clusters, want every cluster it runs on (%d)", len(holders), len(envClusters))
			}
			placeHeldRoutes(snap, holders)
			q := fleet.NewQuery(snap)
			p := demoServicePlanner{q: func() *fleet.Query { return q }, byRef: byRef}
			refused, free := askHeldHosts(t, p, route, holders, envClusters)
			if refused == 0 || free == 0 {
				t.Fatalf("refused %d, free %d: the property must see both a shared cluster and another one", refused, free)
			}
		})
	}
}

// httpRouteRef is the ref of the fixture's http-route offering.
func httpRouteRef(t *testing.T, byRef map[string]*contract.Bundle) string {
	t.Helper()
	route := ""
	for ref := range byRef {
		if strings.HasPrefix(ref, catalogRegistry+"offerings/http-route@") {
			route = ref
		}
	}
	if route == "" {
		t.Fatal("the fixture holds no http-route offering")
	}
	return route
}

// clustersOf is where each environment runs, each service's clusters per
// environment (keyed service NUL environment) and the targets placed on a
// cluster in an environment, sorted by key.
func clustersOf(snap *fleet.FleetSnapshot) (envClusters, svcClusters map[string]map[string]bool, targets []*fleet.TargetRecord) {
	envClusters, svcClusters = map[string]map[string]bool{}, map[string]map[string]bool{}
	add := func(m map[string]map[string]bool, k, cl string) {
		if m[k] == nil {
			m[k] = map[string]bool{}
		}
		m[k][cl] = true
	}
	for _, tg := range snap.Targets {
		if tg.Cluster != "" && tg.Environment != "" {
			add(envClusters, tg.Environment, tg.Cluster)
			add(svcClusters, string(tg.ServiceKey)+"\x00"+tg.Environment, tg.Cluster)
			targets = append(targets, tg)
		}
	}
	slices.SortFunc(targets, func(a, b *fleet.TargetRecord) int { return strings.Compare(string(a.Key), string(b.Key)) })
	return envClusters, svcClusters, targets
}

// hostHolders is one holder per cluster: a service that runs in one
// environment on that cluster only, so its report is placed there.
func hostHolders(snap *fleet.FleetSnapshot, targets []*fleet.TargetRecord, svcClusters map[string]map[string]bool) map[string]*fleet.TargetRecord {
	holders := map[string]*fleet.TargetRecord{}
	for _, tg := range targets {
		if holders[tg.Cluster] == nil && len(svcClusters[string(tg.ServiceKey)+"\x00"+tg.Environment]) == 1 && snap.Services[tg.ServiceKey] != nil {
			holders[tg.Cluster] = tg
		}
	}
	return holders
}

// routeHostOf is the host the holder tg's route holds.
func routeHostOf(tg *fleet.TargetRecord) string {
	return tg.Service + "-" + tg.Environment + ".apps.example.io"
}

// placeHeldRoutes gives each holder an observed route on its cluster, in a
// revision of its own that holds its host.
func placeHeldRoutes(snap *fleet.FleetSnapshot, holders map[string]*fleet.TargetRecord) {
	for i, cl := range slices.Sorted(maps.Keys(holders)) {
		tg, digest := holders[cl], fmt.Sprintf("sha256:%064x", i+1) // a revision of its own per holder
		snap.Provisioning = append(snap.Provisioning, fleet.ProvisioningRecord{ServiceKey: tg.ServiceKey, Service: tg.Service, Digest: digest,
			Kind: "configuration", Name: "edge-route", Environment: tg.Environment, Provider: "http-route", Outcome: string(evidence.Observed),
			ObservedAt: snap.GeneratedAt, Verified: true, ExternalRef: fleet.ManagedObjectRef("HTTPRoute", tg.Scope, tg.Service+"-edge-route")})
		snap.Revisions[fleet.RevisionKey(string(tg.ServiceKey)+"@"+digest)] = &fleet.ContractRevision{ServiceKey: tg.ServiceKey, Service: tg.Service, Digest: digest,
			Contract: &contract.Contract{Service: contract.Service{Name: tg.Service}, Configurations: []contract.Configuration{{Name: "edge-route", Values: map[string]any{"host": routeHostOf(tg)}}}}}
	}
}

// askHeldHosts plans, for each holder's host and every environment, a route
// of hostAsker asking for it: refused HostHeld naming the holder on a
// cluster the holder runs on (HostHeld), planned elsewhere. It returns how many plans
// each way it saw.
func askHeldHosts(t *testing.T, p demoServicePlanner, route string, holders map[string]*fleet.TargetRecord, envClusters map[string]map[string]bool) (refused, free int) {
	t.Helper()
	ask := func(host, env string) error {
		_, err := p.Plan(t.Context(), block.Change{Kind: block.KindService, Name: hostAsker, Edit: &block.Edit{Set: map[string]any{
			"add_configuration_refs": []any{map[string]any{"name": "web", "ref": route, "required": true,
				"values": map[string]any{"host": host, "visibility": "public", "gateway": stackGateway, "interface": "api"}}},
			"add_environments": []any{map[string]any{"name": env}}}}})
		return err
	}
	for cl, tg := range holders {
		for env, cls := range envClusters {
			err := ask(routeHostOf(tg), env)
			r, isRefusal := refusal.As(err)
			switch {
			case cls[cl]:
				refused++
				want := "is held by " + tg.Service + " in " + tg.Environment
				if !isRefusal || r.Code != refusal.HostHeld || r.Path != "configurations.web.values.host" || !strings.Contains(r.Message, want) {
					t.Errorf("cluster %s: %s in %s asks for %s held by %s in %s: got %v, want HostHeld %q", cl, hostAsker, env, routeHostOf(tg), tg.Service, tg.Environment, err, want)
				}
			case isRefusal && r.Code == refusal.HostHeld:
				t.Errorf("cluster %s: %s in %s, on none of %s's clusters, is refused: %v", cl, hostAsker, env, tg.Service, err)
			default:
				free++
			}
		}
	}
	return refused, free
}

// TestADraftsOwnPreviewNeverHoldsItsHost (R16-10, RC105): a temporary
// environment's claims belong to the draft it tries. Over the demo fleet and
// the scale fixture, for generated previews of hostAsker, each placed on a
// cluster of every environment, whose route holds a host there: the tab's
// block plan of hostAsker asking for that host in the environment plans,
// while a host another service holds on that cluster is still refused
// HostHeld, naming the holder.
func TestADraftsOwnPreviewNeverHoldsItsHost(t *testing.T) {
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	asker := fstest.MapFS{contractFile: {Data: []byte("pactoVersion: \"" + contract.Current() + "\"\nservice:\n  name: " + hostAsker + "\n  version: 1.0.0\n  owner:\n    team: team-web\nworkload: service\n")}}
	b, doc, h := offeringBundle(asker)
	claim := fleet.RawRevision{Bundle: b, Document: doc, RequestedRef: requestedRef(demoRegistry, hostAsker, "1.0.0"), ResolvedRef: demoRegistry + hostAsker + "@" + h, Digest: h}
	for _, fx := range []struct {
		name  string
		scale demoScale
	}{{"demo", nil}, {"scale", demoScale{"services": 80, "clusters": 3}}} {
		t.Run(fx.name, func(t *testing.T) {
			was := scale
			t.Cleanup(func() { scale = was })
			scale = fx.scale
			snap, byRef, err := buildDemoFleet(bundlesFS(t), partners, claim)
			if err != nil {
				t.Fatal(err)
			}
			route := httpRouteRef(t, byRef)
			envClusters, svcClusters, targets := clustersOf(snap)
			holders := hostHolders(snap, targets, svcClusters)
			placeHeldRoutes(snap, holders)
			mine := askerKey(t, snap)
			var cases []previewCase
			for i, env := range slices.Sorted(maps.Keys(envClusters)) {
				for j, cl := range slices.Sorted(maps.Keys(envClusters[env])) {
					id := block.PreviewID(nil, fmt.Sprintf("cs-%d-%d", i, j))
					cases = append(cases, placePreview(snap, mine, id, env, cl, i*100+j))
				}
			}
			q := fleet.NewQuery(snap)
			p := demoServicePlanner{q: func() *fleet.Query { return q }, byRef: byRef}
			blocked := 0
			for _, pc := range cases {
				if _, err := askHost(t, p, route, pc.host, pc.env); err != nil {
					t.Errorf("%s's own preview %s on %s holds %s: its plan in %s is refused: %v", hostAsker, pc.preview, pc.cluster, pc.host, pc.env, err)
				}
				if tg := holders[pc.cluster]; tg != nil {
					_, err := askHost(t, p, route, routeHostOf(tg), pc.env)
					if r, ok := refusal.As(err); !ok || r.Code != refusal.HostHeld || !strings.Contains(r.Message, "is held by "+tg.Service) {
						t.Errorf("%s in %s asks for %s, held by %s on %s: got %v, want HostHeld", hostAsker, pc.env, routeHostOf(tg), tg.Service, pc.cluster, err)
					}
					blocked++
				}
			}
			if len(cases) == 0 || blocked == 0 {
				t.Fatalf("%d previews, %d other claims checked: the property must see both", len(cases), blocked)
			}
		})
	}
}

// previewCase is one generated preview of hostAsker: its environment, the
// cluster it runs on, the host its route holds and the environment the
// draft asks for that host in.
type previewCase struct{ preview, cluster, host, env string }

// askerKey is hostAsker's service key in snap.
func askerKey(t *testing.T, snap *fleet.FleetSnapshot) fleet.ServiceKey {
	t.Helper()
	for k, s := range snap.Services {
		if s.Name == hostAsker {
			return k
		}
	}
	t.Fatal("the fixture holds no " + hostAsker)
	return ""
}

// placePreview runs hostAsker's preview id on cluster cl: its route,
// observed holding a host of its own in a revision of its own (n), reported
// by a source of cl (the snapshot places a report by its source).
func placePreview(snap *fleet.FleetSnapshot, key fleet.ServiceKey, id, env, cl string, n int) previewCase {
	pe, digest := block.PreviewEnvironment(id), fmt.Sprintf("sha256:%064x", 1000+n)
	host := hostAsker + ".apps.example.io" // the host the draft asks for, which its preview serves too
	src := ""
	for _, c := range snap.Clusters {
		if c.ID == cl && len(c.Sources) > 0 {
			src = c.Sources[0]
		}
	}
	snap.Provisioning = append(snap.Provisioning, fleet.ProvisioningRecord{ServiceKey: key, Service: hostAsker, Digest: digest,
		Kind: "configuration", Name: "web", Environment: pe, Provider: "http-route", Outcome: string(evidence.Observed), Source: src,
		ObservedAt: snap.GeneratedAt, Verified: true, ExternalRef: fleet.ManagedObjectRef("HTTPRoute", pe+"-"+hostAsker, hostAsker+"-web")})
	snap.Revisions[fleet.RevisionKey(string(key)+"@"+digest)] = &fleet.ContractRevision{ServiceKey: key, Service: hostAsker, Digest: digest,
		Contract: &contract.Contract{Service: contract.Service{Name: hostAsker}, Configurations: []contract.Configuration{{Name: "web", Values: map[string]any{"host": host}}}}}
	return previewCase{preview: pe, cluster: cl, host: host, env: env}
}

// askHost plans a route of hostAsker asking for host in env.
func askHost(t *testing.T, p demoServicePlanner, route, host, env string) (any, error) {
	return p.Plan(t.Context(), block.Change{Kind: block.KindService, Name: hostAsker, Edit: &block.Edit{Set: map[string]any{
		"add_configuration_refs": []any{map[string]any{"name": "web", "ref": route, "required": true,
			"values": map[string]any{"host": host, "visibility": "public", "gateway": stackGateway, "interface": "api"}}},
		"add_environments": []any{map[string]any{"name": env}}}}})
}
