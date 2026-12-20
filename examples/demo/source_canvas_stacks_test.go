package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestDemoStackRooms: dev runs the story's two services and team bookings'
// ten, staging the story's two and eight of bookings', and, with
// ?scale=room:56, qa bookings' ten beside 56 of the organization's
// services (#452 Lane M).
func TestDemoStackRooms(t *testing.T) {
	scale = demoScale{"room": 56}
	t.Cleanup(func() { scale = nil })
	_, h := demoServer(t)
	var out struct {
		Environments []struct{ Environment, Service string } `json:"environments"`
	}
	if code := call(t, h, "GET", "/api/delivery/environments?limit=200", "", &out); code != 200 {
		t.Fatalf("environments: %d", code)
	}
	rooms := map[string][]string{}
	for _, r := range out.Environments {
		rooms[r.Environment] = append(rooms[r.Environment], r.Service)
	}
	for env, n := range map[string]int{"dev": 12, "staging": 10, stackBigEnv: 66} {
		if len(rooms[env]) != n || !slices.Contains(rooms[env], stackGateway) || !slices.Contains(rooms[env], "bookings-api") {
			t.Errorf("%s runs %d services %v, want %d with %s and bookings-api", env, len(rooms[env]), rooms[env], n, stackGateway)
		}
	}
	if slices.Contains(rooms["staging"], "availability-sync") || !slices.Contains(rooms[stackBigEnv], "payments-reconciler") {
		t.Errorf("staging %v, qa %v", rooms["staging"], rooms[stackBigEnv])
	}
}

// TestDemoStackClaims: the gateway claims the gateway offering and runs no
// workload; each routed service names it as the gateway of its route; a
// database claims PostgreSQL 17.2.0 with its backup policy attached, but for
// bookings-reports'.
func TestDemoStackClaims(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	newest := map[string]*fleet.ContractRevision{}
	for _, r := range q.Snapshot().Revisions {
		if r.Contract != nil && r.Contract.Service.Owner.Team == stackTeam {
			newest[r.Contract.Service.Name] = r
		}
	}
	if len(newest) != len(bookingsStack) {
		t.Fatalf("revisions of %d stack services, want %d", len(newest), len(bookingsStack))
	}
	stackGatewayClaims(t, newest[stackGateway].Contract)
	routes := stackRoutes(t, newest)
	if routes != 6 {
		t.Errorf("%d routes through %s, want 6", routes, stackGateway)
	}
	for svc, policy := range map[string]bool{"bookings-api": true, "bookings-inventory": true, "bookings-reports": false} {
		v, err := q.Backups(t.Context(), fleet.BackupsQuery{Service: svc, Configuration: "database"}, nil, demoNow())
		if err != nil || (v.Policy != nil) != policy || len(v.Restore) == 0 {
			t.Errorf("%s backups = %+v (%v), want a policy %v", svc, v, err, policy)
		}
	}
}

// stackGatewayClaims: the gateway runs no workload, claims the gateway
// offering and the certificate its https listener serves, and its one
// wildcard listener is its base domain (r5 B4).
func stackGatewayClaims(t *testing.T, gw *contract.Contract) {
	t.Helper()
	if gw.Workload != "" || len(gw.Configurations) != 2 || !strings.Contains(gw.Configurations[0].Ref, "/offerings/gateway@") || !strings.Contains(gw.Configurations[1].Ref, "/offerings/certificate@") {
		t.Errorf("gateway = workload %v, configurations %+v", gw.Workload, gw.Configurations)
	}
	if ls, _ := gw.Configurations[0].Values["listeners"].([]any); len(ls) != 1 || ls[0].(map[string]any)["hostname"] != "*."+stackDomain {
		t.Errorf("gateway listeners = %v, want one serving *.%s", gw.Configurations[0].Values["listeners"], stackDomain)
	}
}

// stackRoutes counts the route configurations of the stack's services,
// each of which must route through the shared gateway.
func stackRoutes(t *testing.T, newest map[string]*fleet.ContractRevision) int {
	routes := 0
	for _, s := range bookingsStack {
		for _, c := range newest[s.name].Contract.Configurations {
			if !strings.Contains(c.Ref, "-route@") {
				continue
			}
			routes++
			if c.Values["gateway"] != stackGateway {
				t.Errorf("%s %s routes through %v", s.name, c.Name, c.Values["gateway"])
			}
			// r5 B4: each public address is under the gateway's base domain, never a host with no domain
			if c.Values["host"] != s.name+"."+stackDomain {
				t.Errorf("%s %s answers at %v", s.name, c.Name, c.Values["host"])
			}
		}
	}
	return routes
}

// TestDemoGatewayOffering: the starter gateway and grpc-route are offerings
// of the demo, and the attach pairs (GET /api/block/attachments) put a
// certificate and a DNS record on the gateway.
func TestDemoGatewayOffering(t *testing.T) {
	h := createDemo(t)
	var ents struct {
		Entities []struct{ Label string } `json:"entities"`
	}
	if code := call(t, h, "GET", "/api/fleet/entities?kinds=offering&limit=500", "", &ents); code != 200 {
		t.Fatalf("entities: %d", code)
	}
	var names []string
	for _, e := range ents.Entities {
		names = append(names, e.Label)
	}
	for _, n := range []string{"gateway", "grpc-route", "http-route"} {
		if !slices.Contains(names, n) {
			t.Errorf("offerings %v, want %s", names, n)
		}
	}
	pairs := fleet.NewQuery(demoFleet(t)).Attachments()
	for _, a := range []string{"certificate", "dns-record"} {
		if !slices.ContainsFunc(pairs, func(p fleet.AttachPair) bool { return p.Attachable == a && p.Target == "gateway" }) {
			t.Errorf("no %s on gateway in %+v", a, pairs)
		}
	}
}

// TestDemoDataStagesPlanBackupAndRestore: subscriptions runs 1.0.0 on its
// production Stage, so a restore of its database to a point in time holds
// for a person (it replaces what runs in namespace subscriptions) and a
// back up now plans; bookings-api's database names no backup bucket, so it
// keeps no write-ahead log and the gate refuses a point in time from the
// same recovery record its data page reads (cold test 11 B3).
func TestDemoDataStagesPlanBackupAndRestore(t *testing.T) {
	d, err := newDemoDelivery(time.Now, func(func()) {})
	if err != nil {
		t.Fatal(err)
	}
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	src := bundlesFS(t)
	_, byRef, err := buildDemoFleet(src, partners)
	if err != nil {
		t.Fatal(err)
	}
	d.dataStages(src, byRef)
	d.persona = story.Dana.Name
	at := time.Now().Add(-6 * time.Hour).UTC().Format(time.RFC3339)
	for _, st := range [][2]string{{backupsNamespace, backupsService}, {"dev", "bookings-api"}} {
		p, err := d.Plan(t.Context(), delivery.Request{Namespace: st[0], Stage: st[1], Type: delivery.TypeRestore,
			Restore: &delivery.RestoreParams{Configuration: "database", PointInTime: at}})
		if st[1] == "bookings-api" {
			if err != nil || p.Predicted != delivery.PredictRejected || !strings.Contains(fmt.Sprint(p.Verdicts), "no backup yet, and point-in-time restore needs a backup bucket") {
				t.Errorf("%s restore: %s %+v %v", st[1], p.Predicted, p.Verdicts, err)
			}
		} else if err != nil || p.Predicted != delivery.PredictHeld || !verdictCode(p.Plan, refusal.DestructiveNeedsPerson) {
			t.Errorf("%s restore: %s %+v %v", st[1], p.Predicted, p.Verdicts, err)
		}
		p, err = d.Plan(t.Context(), delivery.Request{Namespace: st[0], Stage: st[1], Type: delivery.TypeBackup,
			Restore: &delivery.RestoreParams{Configuration: "database"}})
		if err != nil || p.Predicted == delivery.PredictRejected || p.Provision == nil {
			t.Errorf("%s backup: %s %+v %v", st[1], p.Predicted, p.Verdicts, err)
		}
	}
}

// verdictCode reports whether a verdict of p names code.
func verdictCode(p delivery.Plan, code refusal.Code) bool {
	for _, v := range p.Verdicts {
		if strings.Contains(v.Citation["code"], string(code)) {
			return true
		}
	}
	return false
}

// TestStackGatewayHasAHead: a route names the shared gateway by its
// repository, so the fleet answers the head of a repository it holds: its
// newest release, never a preview's prerelease, and nothing for another
// repository.
func TestStackGatewayHasAHead(t *testing.T) {
	b := func(v string) *contract.Bundle {
		return &contract.Bundle{Contract: &contract.Contract{Service: contract.Service{Name: "gw", Version: v}}}
	}
	g := embedBlocks{
		"oci://demo.pacto.local/gw@sha256:a": b("1.0.0"), "oci://demo.pacto.local/gw@sha256:b": b("1.1.0"),
		"oci://demo.pacto.local/gw@sha256:c": b("1.2.0-preview.ab"), "oci://demo.pacto.local/other@sha256:d": b("9.0.0"),
	}
	if d, _ := g.Head(context.Background(), "demo.pacto.local/gw"); d != "sha256:b" {
		t.Fatalf("head %q, want the newest release sha256:b", d)
	}
	if d, _ := g.Head(context.Background(), "demo.pacto.local/none"); d != "" {
		t.Fatalf("head of nothing %q", d)
	}
}

// TestStackRunsWhereItsStagesAre: the kernel judges a route against the
// environments a service has Stages in, the ones the builder reads.
func TestStackRunsWhereItsStagesAre(t *testing.T) {
	d, err := newDemoDelivery(time.Now, nil)
	if err != nil {
		t.Fatal(err)
	}
	tab := &tabPublished{runs: d.runsIn}
	if got := tab.runsOf(t.Context(), demoRegistry+stackGateway); !slices.Equal(got, []string{"dev", "staging", "test", "prod"}) {
		t.Errorf("%s runs in %v", stackGateway, got)
	}
	if got := tab.runsOf(t.Context(), demoRegistry+"availability-sync"); !slices.Equal(got, []string{"dev"}) {
		t.Errorf("availability-sync runs in %v", got)
	}
	if (*tabPublished)(nil).runsOf(t.Context(), "x") != nil {
		t.Error("a nil tab knows where something runs")
	}
}
