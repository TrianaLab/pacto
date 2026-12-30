package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// The rooms Build > Canvas draws (#452 Lane M): team bookings' stack runs
// in dev and, all but its two newest services, in staging; its shared
// gateway also runs in test and prod, where the organization's services run. With ?scale=room:n
// qa runs it beside n deployed services of the organization (all
// 56 at n=56), the room where a person focuses one service among many; it
// stays behind ?scale because the Delivery read pages 25 services, and 66
// would push the story's own off its first page. edge-gateway is the shared
// gateway, made from the starter shared-gateway golden path (its origin): it
// runs no workload and claims the gateway offering, with the certificate its
// https listener serves. The observability stacks pass it as their golden
// path's gateway variable (source_obs_stacks.go). The services routed through
// it name it as the gateway of their http-route or grpc-route claims; each
// database claims PostgreSQL 17.2.0 with a backup configuration at its
// backup input, but for bookings-reports', which has none. Built in memory
// and never published; their Stages run no version yet.
const (
	stackGateway = "edge-gateway"
	stackTeam    = "team-bookings"
	stackBigEnv  = "qa"
	stackDomain  = "apps.example.io" // the gateway's base domain: its wildcard listener, each route's host under it
)

// stackService is one service of the bookings stack: the interface it
// routes through the gateway (http, grpc or none), the services it calls and
// the data it claims. db is "backup" for a database with a nightly backup,
// "bare" for one without.
type stackService struct {
	name, summary, route, db string
	calls                    []string
	cache, queue             bool
}

// bookingsStack is the stack, the gateway first; staging runs all but the
// last two.
var bookingsStack = []stackService{
	{name: stackGateway, summary: "The shared gateway the bookings routes attach to"},
	{name: "bookings-api", summary: "Creates, changes and cancels bookings", route: "http", db: "backup", cache: true,
		calls: []string{"bookings-pricing", "bookings-inventory"}},
	{name: "bookings-pricing", summary: "Quotes the price of a stay", route: "grpc", cache: true},
	{name: "bookings-inventory", summary: "Holds and releases rooms", route: "grpc", db: "backup", queue: true},
	{name: "guest-profiles", summary: "Keeps each guest's profile and preferences", route: "http", db: "backup"},
	{name: "bookings-search", summary: "Finds rooms free on given dates", route: "http", cache: true, calls: []string{"bookings-inventory"}},
	{name: "bookings-checkout", summary: "Takes the payment of a booking", route: "http", db: "backup", queue: true,
		calls: []string{"bookings-api", "guest-profiles", "bookings-pricing"}},
	{name: "confirmation-mailer", summary: "Mails the confirmation of each booking", queue: true, calls: []string{"guest-profiles"}},
	{name: "bookings-reports", summary: "Reports occupancy and revenue", db: "bare", calls: []string{"bookings-api"}},
	{name: "availability-sync", summary: "Syncs room availability with partner channels", queue: true, cache: true,
		calls: []string{"bookings-inventory"}},
}

// stackRoom is one room and the services it runs.
type stackRoom struct {
	env   string
	names []string
}

// stackEnvironments are the rooms and the services each runs.
func stackEnvironments() []stackRoom {
	var names []string
	for _, s := range bookingsStack {
		names = append(names, s.name)
	}
	// the shared gateway also runs where the organization's services do, so a route through it answers there
	rooms := []stackRoom{{"dev", names}, {"staging", names[:len(names)-2]}, {"test", names[:1]}, {"prod", names[:1]}}
	if scale["room"] == 0 {
		return rooms
	}
	big := append([]string(nil), names...)
	for _, s := range orgServices() {
		if s.Deployed() && s.Name != rampService && len(big) < len(names)+scale["room"] { // receipts keeps the Stages of its raise alone
			big = append(big, s.Name)
		}
	}
	return append(rooms, stackRoom{stackBigEnv, big})
}

// stackRevisions are the stack's 1.0.0 revisions, each claim pinned by the
// digest of the offering byRef holds (postgresql: src's 17.2.0).
func stackRevisions(src *EmbedSource, byRef map[string]*contract.Bundle) []fleet.RawRevision {
	refs := map[string]string{"postgresql": "oci://ghcr.io/trianalab/pacto/postgresql:17.2.0@" + demoDigest(src, "postgresql", "17.2.0")}
	for ref := range byRef {
		for _, o := range []string{"backup", "cache", "queue", "gateway", "http-route", "grpc-route", "certificate"} {
			if strings.HasPrefix(ref, catalogRegistry+"offerings/"+o+"@") {
				refs[o] = ref
			}
		}
	}
	at := demoNow().Add(-48 * time.Hour)
	origin := sharedGatewayOrigin(byRef)
	var out []fleet.RawRevision
	for _, s := range bookingsStack {
		b, doc, h := offeringBundle(s.files(refs, origin))
		out = append(out, fleet.RawRevision{Bundle: b, Document: doc, RequestedRef: requestedRef(demoRegistry, s.name, "1.0.0"),
			ResolvedRef: demoRegistry + s.name + "@" + h, Digest: h, FetchedAt: &at})
	}
	return out
}

// sharedGatewayOrigin is the service.origin the gateway records: the starter
// shared-gateway golden path byRef holds, at its catalog version and digest;
// "" when byRef holds none.
func sharedGatewayOrigin(byRef map[string]*contract.Bundle) string {
	repo := catalogRegistry + "golden-paths/shared-gateway"
	for ref, b := range byRef {
		if digest, ok := strings.CutPrefix(ref, repo+"@"); ok && b.Contract != nil {
			return fmt.Sprintf("  origin:\n    ref: %s:%s\n    digest: %s\n", repo, b.Contract.Service.Version, digest)
		}
	}
	return ""
}

// files is s's bundle: its contract and the interface it serves; the
// gateway records origin, the golden path it was made from.
func (s stackService) files(refs map[string]string, origin string) fstest.MapFS {
	var b strings.Builder
	fmt.Fprintf(&b, "pactoVersion: \"%s\"\nservice:\n  name: %s\n  version: 1.0.0\n  summary: %s\n  owner:\n    team: %s\n", contract.Current(), s.name, s.summary, stackTeam)
	if s.name == stackGateway {
		b.WriteString(origin)
	}
	fsys := fstest.MapFS{}
	switch s.route {
	case "http":
		b.WriteString("interfaces:\n  - {name: api, type: openapi, ref: interfaces/api.yaml, port: 8080}\n")
		fsys["interfaces/api.yaml"] = &fstest.MapFile{Data: []byte("openapi: \"3.0.0\"\ninfo: {title: " + s.name + "-api, version: \"1.0.0\"}\npaths: {}\n")}
	case "grpc":
		b.WriteString("interfaces:\n  - {name: api, type: grpc, ref: interfaces/api.proto, port: 9090}\n")
		fsys["interfaces/api.proto"] = &fstest.MapFile{Data: []byte("syntax = \"proto3\";\n")}
	}
	if len(s.calls) > 0 {
		b.WriteString("dependencies:\n")
		for _, c := range s.calls {
			fmt.Fprintf(&b, "  - {name: %s, ref: %s%s, required: true, compatibility: \"^1.0.0\"}\n", c, demoRegistry, c)
		}
	}
	if s.name != stackGateway {
		b.WriteString("workload: service\n")
	}
	b.WriteString("configurations:\n")
	claim := func(name, offering, values string) {
		fmt.Fprintf(&b, "  - name: %s\n    ref: %s\n    configuration: provisioning\n    required: true\n    values: {%s}\n", name, refs[offering], values)
	}
	switch {
	case s.name == stackGateway:
		// a public gateway serves its certificate, so a public route through it plans (the starter shared-gateway's shape);
		// its wildcard listener is its base domain, the one each route's public address goes under
		claim("gateway", "gateway", "class: public, listeners: [{protocol: https, port: 443, hostname: '*."+stackDomain+"'}], tls: {certificate: gateway-tls}")
		claim("gateway-tls", "certificate", "host: bookings.apps.example.io, issuer: letsencrypt-prod")
	case s.route != "":
		route := s.route + "-route"
		claim(route+"-"+stackGateway+"-api", route, fmt.Sprintf("host: %s.%s, visibility: public, gateway: %s, interface: api", s.name, stackDomain, stackGateway))
	}
	switch s.db {
	case "backup":
		claim("database", "postgresql", "class: small, version: \"17\", backup: database-backup")
		claim("database-backup", "backup", "method: databaseNative, schedule: \"0 2 * * *\", retentionDays: 14, storageLocation: default")
	case "bare":
		claim("database", "postgresql", "class: small, version: \"17\"")
	}
	if s.cache {
		claim("cache", "cache", "memoryMiB: 256, evictionPolicy: allkeys-lru")
	}
	if s.queue {
		claim("events", "queue", "retentionHours: 168")
	}
	fsys["pacto.yaml"] = &fstest.MapFile{Data: []byte(b.String())}
	return fsys
}

// stackStages adds a Stage for each service in each room: each takes
// versions from the registry and ships on its own, in the namespace named
// after its environment, as every Stage here does. None takes versions from
// another, so no ladder moves.
func (d *demoDelivery) stackStages() {
	for _, r := range stackEnvironments() {
		for _, svc := range r.names {
			d.stages = append(d.stages, d.registryStage(svc, r.env, r.env))
		}
	}
}

// registryStage is svc's Stage in env, in namespace ns, taking versions
// from the registry.
func (d *demoDelivery) registryStage(svc, env, ns string) *delivery.StageObject {
	s := newStage(svc, env)
	s.Metadata.Namespace, s.Metadata.UID = ns, "stage-"+ns+"-"+svc
	s.Spec.Candidates = delivery.Candidates{Registry: &delivery.RegistryCandidates{}}
	s.Status.Stream = delivery.Stream{ID: clusterID + "/" + ns + "/" + svc, Anchor: "registry.example/bookings/records@sha256:" + svc + ns, RegistryMode: "native"}
	s.Status.Conditions = []delivery.Condition{{Type: delivery.ConditionRecordStoreReady, Status: "True"}, ready}
	s.Status.Applier = adoptedApplier(s, d.clock())
	d.streams[stageKey(ns, svc)] = &stream{}
	d.judge(s, stamp(d.clock())) // the watch judges what it publishes (source_delivery_trust.go)
	return s
}

// refResolver resolves a configuration ref to the bundle byRef holds at it,
// else to src's of the same name and version.
type refResolver struct {
	src   *EmbedSource
	byRef map[string]*contract.Bundle
}

// ResolveBundle reads ref as a registry would (cold test 10 B4): byRef keys
// each bundle by repository and digest, so a ref the builder pins as
// <repo>:<version>@<digest> resolves by its digest, and one that names only
// a tag resolves to the bundle of that repository at that version.
func (r refResolver) ResolveBundle(ctx context.Context, ref string) (*contract.Bundle, error) {
	if b := r.byRef[ref]; b != nil {
		return b, nil
	}
	repo, tag, digest := contract.SplitOCIRef(ref)
	if b := r.byRef[repo+"@"+digest]; digest != "" && b != nil {
		return b, nil
	}
	for k, b := range r.byRef {
		if strings.HasPrefix(k, repo+"@") && tag != "" && b.Contract != nil && b.Contract.Service.Version == tag {
			return b, nil
		}
	}
	if r.src == nil {
		return nil, errors.New(ref + " is no bundle the tab holds")
	}
	return r.src.ResolveBundle(ctx, ref)
}

// dataStages makes the services whose databases keep a backup run a
// revision Describe reads, so a person's Back up now and Restore plan on
// their Stages: subscriptions (source_backups.go) gets a Stage in
// production, in its own namespace, and every Stage of the bookings stack
// runs its 1.0.0. byRef is the fleet's bundles, which the claims pin.
func (d *demoDelivery) dataStages(src *EmbedSource, byRef map[string]*contract.Bundle) {
	d.mu.Lock()
	defer d.mu.Unlock()
	defer d.changed()
	if d.locked == nil {
		d.locked = map[string]delivery.Revision{}
	}
	d.refs = refResolver{src, byRef}
	run := func(st *delivery.StageObject, r fleet.RawRevision) {
		refs, _ := validation.ResolveConfigRefs(context.Background(), r.Bundle.Contract, r.Bundle.FS, validation.ConfigRefOptions{Resolver: d.refs})
		d.locked[r.Digest] = delivery.Revision{Digest: r.Digest, ContractRef: r.ResolvedRef, Bundle: r.Bundle, ConfigRefs: refs}
		since := d.now().Add(-48 * time.Hour) // a seeded database has run since its revision was fetched
		if r.FetchedAt != nil {
			since = *r.FetchedAt
		}
		d.delivered(st, r.Digest, since)
		d.startLogs(st, d.locked[r.Digest], stamp(since))
		d.judge(st, stamp(d.clock()))
	}
	subs, _ := demoBackupsRevision(src, byRef)
	st := d.registryStage(backupsService, "production", backupsNamespace)
	d.stages = append(d.stages, st)
	run(st, subs)
	revs := map[string]fleet.RawRevision{}
	for _, r := range stackRevisions(src, byRef) {
		revs[r.Bundle.Contract.Service.Name] = r
	}
	for _, room := range stackEnvironments() {
		for _, svc := range room.names {
			if r, ok := revs[svc]; ok {
				if st := d.stage(room.env, svc); st != nil {
					run(st, r)
				}
			}
		}
	}
}
