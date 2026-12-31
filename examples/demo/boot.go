package main

import (
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"runtime/debug"
	"time"

	"sync/atomic"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

// version is the Pacto version this demo was built from. Injected at build time
// via -ldflags "-X main.version=..." (see the Makefile) and surfaced through
// /health so the dashboard navbar shows it, exactly like the real server.
var version = "dev"

// engineMemoryLimit is the soft memory limit the tab's engine boots a grown
// fleet (?scale=) under: the collector runs harder as the heap nears it, so
// the boot's garbage never outgrows the tab (R13-12). TestScaleBootMemory
// holds the scale fixture's boot to it.
const engineMemoryLimit = 1 << 30

// settledMemoryLimit is the soft memory limit every engine keeps once booted: above what the grown fleet takes from the
// system at x1000 (about 600 MiB live, 1.15 GiB with the runtime's own), so the collector runs when the heap doubles,
// and at 3/8 of the 32-bit engine's 4 GiB. Under engineMemoryLimit the booted x1000 engine sat past its own limit: the
// collector marked the whole fleet after every 100 to 200 MiB a read allocated and returned memory to the system between
// reads, half of every Metrics and Audit read (R16-12).
const settledMemoryLimit = 3 << 29

// holdGC holds the garbage collector for the story's boot and returns what settles it for the engine's life. The
// story's boot allocates about 280 MB for a 9 MB live heap, and wasm collects on the one thread the boot runs on: the
// collector waits until the build is done (or the heap reaches 128 MiB). A grown fleet (story false) keeps the
// collector, under engineMemoryLimit: its live heap outgrows the story's limit, and its garbage, collected late,
// outgrew the tab's memory (R13-12). After the boot every engine keeps settledMemoryLimit (R16-12, RC23): never none,
// as the default collector lets a heap grow to twice what it keeps without a bound, and never engineMemoryLimit, which
// the booted x1000 fleet already fills.
func holdGC(story bool) (settle func()) {
	settled := func() { debug.SetMemoryLimit(settledMemoryLimit) }
	if !story {
		debug.SetMemoryLimit(engineMemoryLimit)
		return settled
	}
	gcPercent := debug.SetGCPercent(-1)
	debug.SetMemoryLimit(128 << 20)
	return func() {
		debug.SetGCPercent(gcPercent)
		settled()
	}
}

// bootInput is what the tab's boot reads: the embedded bundles, the address's
// switches (engine.js hands them over) and how the engine reaches the page. The
// wasm main fills it from the browser; the dataset integrity test
// (integrity_test.go) fills it for every fixture, so both load one demo.
type bootInput struct {
	Bundles, Partners, Story fs.FS
	// Scale is ?scale= (source_scale.go); State is ?state= (boot.js demoState): "empty" boots no fleet.
	// Fleet is ?fleet=: "small" boots the small fleet (source_small.go) in place of the enterprise world.
	Scale, State, Org, Cluster, StoryStart, Fleet string
	// After schedules f after d (time.AfterFunc in the tab); Dispatch fires a page event; Report writes the console.
	After    func(time.Duration, func())
	Dispatch func(string)
	Report   func(string)
}

// demoBoot is the booted engine: the handler every request goes through and
// the parts the page's hooks (__pactoStory, __pactoPersona, ...) drive.
type demoBoot struct {
	Handler  http.Handler
	Delivery *demoDelivery
	World    *storyWorld
	Folder   *demoFolder
	Tab      *tabPublished
}

// bootDemo builds the tab's engine from in, exactly as the page loads it.
func bootDemo(in bootInput) (*demoBoot, error) {
	src, err := subSource(in.Bundles, ".")
	if err != nil {
		return nil, err
	}
	partners, err := subSource(in.Partners, ".")
	if err != nil {
		return nil, err
	}

	// nil UI fs: the static host serves the UI, and every answer comes from the
	// fleet snapshot built below out of the embedded contracts — no OCI, no server.
	// Now: a write's stamps read the time it was made, the same when boot.js replays it (writeNow)
	opts := dashboard.Options{Version: version, Badges: demoBadges, Portal: &demoPortal, Now: writeNow} // version is surfaced via /health → shown in the navbar

	// Wire the operational graph (fleet) and impact provider from the embedded
	// bundles + deterministic targets, so the Operational Graph and Impact pages
	// prove the full product story in the browser with no server and no OCI.
	var cur atomic.Pointer[fleet.Query] // a claim signed in the tab, or the story's publish, refolds it
	// ?scale= grows the story's collections (source_scale.go).
	scale = parseScale(in.Scale)
	small := in.Fleet == smallFleetParam // ?fleet=small: the small team's fleet, with none of the enterprise world's delivery or story
	smallWorld = small                   // and its own published declarations: the starter gates and ladder (source_small.go)
	snap, byRef, err := buildDemoFleet(src, partners)
	if small {
		snap, byRef, err = buildSmallFleet()
	}
	if err != nil {
		return nil, err
	}
	q := fleet.NewQuery(snap)
	cur.Store(q)
	opts.Fleet = func(context.Context) (*fleet.Query, error) { return cur.Load(), nil }
	opts.Impact = demoImpactProvider(byRef)
	// The Metrics page's run records, generated once at load so a session's
	// numbers hold still; the newest coverage point is the query the
	// Overview reads.
	coverage := stats.CoverageOf(q)
	grown, err := scale.runRecords(demoStart, scale.chains(q)) // ?scale= reaches the run records too (R4-12)
	if err != nil {
		return nil, err
	}
	if opts.Stats, err = demoStats(demoStart, &coverage, grown...); err != nil { // fixed instants: two loads list the same times (R4-14)
		return nil, err
	}
	audit, err := seedAudit(q, &opts)
	if err != nil {
		return nil, err
	}

	// The payments story's delivery, simulated in the tab (source_delivery.go).
	// The promoter's steps are spaced out so a reader sees a change run,
	// verify and conclude.
	// After each step the views are asked to read again (pacto:refresh), so
	// the change page moves with the promoter instead of at the next poll.
	refresh := func() { in.Dispatch("pacto:refresh") }
	// The seeded delivery is built at the kept start (atWrite), never at this load's clock: a held promotion's "Waiting
	// since", an approval and the replay's History read the same instants on every load (R4-14, RC34).
	var d *demoDelivery
	atWrite(demoStart.UnixMilli(), func() {
		if d, err = newDemoDelivery(writeNow, func(f func()) {
			in.After(1500*time.Millisecond, guarded("the delivery promoter", func() { f(); refresh() }))
		}); err != nil {
			return
		}
		if small {
			return
		}
		// The organization's Stages, their week and a promoter that keeps moving them (source_delivery_org.go).
		// Nobody on the page asked for those moves, so they ask for pacto:moved, which the page reads only while Live is on.
		d.orgDelivery(demoStart).live(9*time.Second, in.After, func() { in.Dispatch("pacto:moved") })
		d.flagship(src, demoStart) // payments-service's Stages (source_delivery_org.go), before ?org= reshapes them
		// ?org=large or flat picks Delivery's organization profile (source_delivery_org.go).
		d.useOrg(in.Org)
		d.useScale(scale)
		// search-indexer keeps moving region by region (source_delivery_rollout.go).
		// Its steps ask for pacto:moved, which the page reads only while Live is on.
		d.rollout(func(f func()) {
			in.After(1500*time.Millisecond, guarded("the search-indexer rollout", func() {
				f()
				in.Dispatch("pacto:moved")
			}))
		})
		d.provisioning(src, snap) // gift-cards' provisioning (source_provisioning.go)
		d.dataStages(src, byRef)  // the Stages a backup and a restore plan on (source_canvas_stacks.go)
		d.adoption()              // a declared gate and an OCI switch waiting for a person (source_adoption.go)
		d.expiredDecision()       // a promotion nobody decided in time, the decision page after it stopped waiting (source_expired.go)
	})
	if err != nil {
		return nil, err
	}
	// From here on, every operation a person or an agent asks for leaves a record in the Audit log (B5); the seeded
	// history above already holds what happened before the tab loaded.
	d.recorded = audit.operation
	// and every operation it concludes writes its run record, which Metrics read (emitRun)
	d.mu.Lock()
	d.emitting = true
	d.mu.Unlock()
	opts.Stats = d.withRuns(opts.Stats)
	// ?cluster=observe opens the second demo cluster, which runs profile observe: no delivery, and the Overview's
	// First value card.
	if small {
		d.wireObserve(&opts) // its two services run no Stage yet
	} else {
		d.wireFor(in.Cluster, &opts)
	}
	opts.OwnerPolicy = demoOwnerPolicy
	// Declare an inferred service from its page (source_declare.go): nobody
	// signs in the demo, so Save draft keeps a draft-<n> in the tab.
	// A claim of an external system is signed with the simulated sign-in and
	// refolds the narrative fleet with every claimed revision of the tab.
	declarer := newDemoDeclarer(func(r *http.Request) string { return d.State(r).User })
	if !small {
		declarer.seedDrafts() // the enterprise world's legacy-billing drafts
	}
	declarer.bundle = func(ref string) *contract.Bundle { return byRef[ref] } // every fold adds its revisions (demoFolder.fold)
	opts.Declare = declarer
	// The agent's world (source_story.go) over the narrative fleet: its
	// requests run at boot, or, in the demo story, once the reader leaves it
	// (__pactoStory(k)), so the story's first chapter waits on none of them.
	folder := &demoFolder{src: src, partners: partners, byRef: byRef, cur: &cur, refresh: refresh}
	var world *storyWorld
	if !small {
		atWrite(demoStart.UnixMilli(), func() { world, err = wireStory(folder, in.Story, in.StoryStart, audit, d, declarer) }) // the story's records at the kept start
	}
	if err != nil {
		return nil, err
	}
	// What the first paint reads is precomputed with the snapshot the tab
	// serves, as the dashboard does when it publishes one: after the story's
	// one fold, never on a snapshot that fold replaces (R13-12).
	cur.Load().Precompute()
	// Plan and publish building blocks from Build (source_offering.go) over
	// an in-tab registry of two producers, one missing on eu-prod where
	// postgresql's prod needs it (source_producers.go): the offering kind
	// plans in the tab; a publish is refused, nobody signs.
	// A person's publish of the platform map or a gate block is kept in the tab and the promoter turns the map into
	// Stages (applyMap, source_delivery_map.go), so every page after it reads the new map.
	// A person's Fix of a dependency's range, or a request from the builder, is the service's next revision: the Audit
	// log records the publish and the promoter carries it up the service's Stages as each Stage's policy says (the demo
	// story, chapters 2 and 3; cold test 3 B2).
	tab := newTab(folder, world, d, func(err error) { in.Report("the tab did not record the publish: " + err.Error()) })
	tab.onFound = declarer.acceptFound // an offering offered from what Pacto found is declared, as the declarer accepts one
	folder.replaying = d.isReplaying
	opts.Blocks = demoTabKernel(byRef, cur.Load, tab)
	writer := demoBlockWriter{opts.Blocks, func(r *http.Request) string { return d.State(r).User }, func(r *http.Request) []string { return d.State(r).Groups }, tab}
	opts.BlockWrites = writer
	drafts := &demoDrafts{tab: writer.tab} // the small fleet's team has no draft waiting: every seeded one is the enterprise world's
	if !small {
		drafts = newDemoDrafts(writer)
		drafts.seedAccess(writer, byRef)       // refunds asks obs-platform for access (source_obs_stacks.go)
		drafts.seedRequest(writer, cur.Load()) // pay-agent asks to add cache to payments-api (source_drafts.go)
	}
	opts.Drafts = drafts
	// a person's ask is planned under the registry the writer plans in, so it records the revision it changes (cold test 12 B4, B5)
	opts.BlockRegistry = demoDeclareRegistry
	opts.AcceptPlan = demoAcceptPlan // plans only: nothing is proposed to accept in the demo
	// Create a service from the golden path's page (source_create_service.go):
	// nobody signs, so Save draft keeps a draft-<n> in the tab.
	creator := newDemoCreator(func(r *http.Request) string { return d.State(r).User })
	creator.tab = tab // what a person signs folds into the fleet, as every publish does
	opts.CreateService = creator
	// The production cluster is a hub with two members and one pending cluster.
	opts.ClusterJoins = func(context.Context) (delivery.ClusterJoinList, error) { return demoClusterJoins(), nil }
	// Its Argo CD and Cluster API know three candidate clusters; the Argo CD
	// group hands out the generated ApplicationSet.
	opts.ClusterInstall = demoClusterInstall
	if opts.InstallationConfig, err = demoInstallationConfig(in.Cluster); err != nil {
		return nil, err
	}
	h := demoHandler(opts)
	// A grown fleet (?scale=) builds the snapshot's derived answers (the session, the map with its attention, the
	// overview and the offering list, which Precompute leaves to its first read) before the page is told the engine
	// is ready: wasm answers one read at a time, so building them on the first reads holds the first paint behind
	// them. The story's fleet builds them in milliseconds on first read.
	if len(scale) > 0 {
		for _, p := range []string{"/api/me", "/api/delivery/inflight", "/api/fleet/map?groupBy=domain", "/api/fleet/overview", "/api/fleet/entities?kinds=offering"} {
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, p, nil))
		}
	}
	return &demoBoot{Handler: h, Delivery: d, World: world, Folder: folder, Tab: tab}, nil
}

// seedAudit is the Audit log: a seeded history of the services q shows, which
// the story's requests append to, and every promotion the run records hold;
// Metrics read its promotions too.
func seedAudit(q *fleet.Query, opts *dashboard.Options) (*demoAuditStore, error) {
	audit := newDemoAudit(demoStart, auditServices(q), auditVersions(q), append(orgAudit(q), scale.auditObjects(scaledServices(q))...)...)
	// every promotion the run records hold is in the Audit log too, with its approval (round 3 W10)
	if set, err := opts.Stats(context.Background(), nil); err == nil {
		recs := make([]runrecord.Record, 0, len(set.Entries))
		for _, e := range set.Entries {
			recs = append(recs, e.Record)
		}
		if err := audit.promotions(recs, []string{story.Alice.User, story.Carol.User}, auditDigestVersions(q)); err != nil {
			return nil, err
		}
	}
	// Metrics read the Audit log's promotions too, after the run records' own went into it (R4-10, RC13)
	opts.Stats = withAuditPromotions(opts.Stats, audit.reader, audit.generation)
	opts.Audit, opts.AuditCheck = audit.reader, audit.check
	return audit, nil
}

// subSource reads the bundles under dir of fsys.
func subSource(fsys fs.FS, dir string) (*EmbedSource, error) {
	root, err := fs.Sub(fsys, dir)
	if err != nil {
		return nil, err
	}
	return NewEmbedSource(root)
}

// wireStory is the story's world over the narrative fleet folder: a claim
// and a story publish refold it together. A boot runs all three requests
// unless the page opens the demo story (engine.js hands its ?story=k over as
// start), so every link into the dashboard shows the whole world. A
// generated fleet (no ref index) has no story: nil.
func wireStory(folder *demoFolder, storyFS fs.FS, start string, audit *demoAuditStore, d *demoDelivery, declarer *demoDeclarer) (*storyWorld, error) {
	if folder.byRef == nil {
		return nil, nil
	}
	declarer.claimed = folder.claimed
	inputs, err := subSource(storyFS, ".")
	if err != nil {
		return nil, err
	}
	world := newStoryWorld(demoStart, folder.src, inputs, folder, audit, d)
	declarer.wrote = world.wrote // every accept leaves its one Audit log record (R10-09)
	if err := folder.batch(func() error { return world.Run(storyStart(start)) }); err != nil {
		return nil, err
	}
	return world, nil
}

// orgNow is the organization promoter's clock: the tab's (time.Now, pinned to the demo epoch by engine.js); a test pins it.
var orgNow = time.Now

// live runs tick every period on after, calling moved after each so the views that draw the moves read again.
func (w *orgWorld) live(period time.Duration, after func(time.Duration, func()), moved func()) {
	after(period, func() {
		guarded("the organization's promoter", func() {
			w.tick(orgNow())
			moved()
		})()
		w.live(period, after, moved)
	})
}
