//go:build js && wasm

package main

import (
	"context"
	"embed"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall/js"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/runrecord"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
)

// embeddedBundles holds the demo contracts baked into the wasm binary at build
// time. They live in ./bundles, embedded directly (no copy step).
//
//go:embed bundles
var embeddedBundles embed.FS

// embeddedPartners holds a SECOND domain's contracts. They are kept out of
// ./bundles deliberately: one of them is another "platform-app-config", and the
// legacy name-keyed source cannot hold two services with the same name. Only the
// operational graph, which identifies a service by domain AND name, can — which
// is the whole reason this domain exists in the demo.
//
//go:embed partners
var embeddedPartners embed.FS

// embeddedStory holds the agent's bundles the story publishes or proposes
// (source_story.go). They stay out of ./bundles, since nothing published
// them before the story does.
//
//go:embed story
var embeddedStory embed.FS

// handler is the in-memory dashboard router (the same Huma operations the real
// `pacto dashboard` server serves), driven per request from JavaScript.
var handler http.Handler

// version is the Pacto version this demo was built from. Injected at build time
// via -ldflags "-X main.version=..." (see the Makefile) and surfaced through
// /health so the dashboard navbar shows it, exactly like the real server.
var version = "dev"

// mustEmbedSource reads the bundles under dir of fsys, or panics.
func mustEmbedSource(fsys fs.FS, dir string) *EmbedSource {
	root, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err)
	}
	src, err := NewEmbedSource(root)
	if err != nil {
		panic(err)
	}
	return src
}

func main() {
	reportPanic = func(msg string) { js.Global().Get("console").Call("error", msg) }
	// when this browser first opened the demo, kept by boot.js (engine.js hands it over as __pactoStart)
	demoStart = startOf(js.Global().Get("__pactoStart").String(), demoStart)
	src := mustEmbedSource(embeddedBundles, "bundles")
	partners := mustEmbedSource(embeddedPartners, "partners")

	// nil UI fs: the static host serves the UI, and every answer comes from the
	// fleet snapshot built below out of the embedded contracts — no OCI, no server.
	// Now: a write's stamps read the time it was made, the same when boot.js replays it (writeNow)
	opts := dashboard.Options{Version: version, Badges: demoBadges, Portal: &demoPortal, Now: writeNow} // version is surfaced via /health → shown in the navbar

	// Wire the operational graph (fleet) and impact provider from the embedded
	// bundles + deterministic targets, so the Operational Graph and Impact pages
	// prove the full product story in the browser with no server and no OCI.
	var cur atomic.Pointer[fleet.Query] // a claim signed in the tab, or the story's publish, refolds it
	var audit *demoAuditStore
	// ?scale= grows the story's collections (source_scale.go).
	scale = parseScale(js.Global().Get("__pactoScale").String())
	restoreGC := holdGC(len(scale) == 0)
	snap, byRef, err := buildDemoFleet(src, partners)
	if err != nil {
		panic(err)
	} else {
		q := fleet.NewQuery(snap)
		// What the first paint reads is precomputed with the snapshot, as the
		// dashboard does when it publishes one.
		q.Precompute()
		cur.Store(q)
		opts.Fleet = func(context.Context) (*fleet.Query, error) { return cur.Load(), nil }
		opts.Impact = demoImpactProvider(byRef)
		// The Metrics page's run records, generated once at load so a session's
		// numbers hold still; the newest coverage point is the query the
		// Overview reads.
		coverage := stats.CoverageOf(q)
		grown, err := scale.runRecords(demoStart, scaledServices(q)) // ?scale= reaches the run records too (R4-12)
		if err != nil {
			panic(err)
		}
		if opts.Stats, err = demoStats(demoStart, &coverage, grown...); err != nil { // fixed instants: two loads list the same times (R4-14)
			panic(err)
		}
		// The Audit log: a seeded history of the services it shows, which
		// the story's requests append to.
		audit = newDemoAudit(demoStart, auditServices(q), auditVersions(q), append(orgAudit(q), scale.auditObjects(scaledServices(q))...)...)
		// every promotion the run records hold is in the Audit log too, with its approval (round 3 W10)
		if set, err := opts.Stats(context.Background(), nil); err == nil {
			recs := make([]runrecord.Record, 0, len(set.Entries))
			for _, e := range set.Entries {
				recs = append(recs, e.Record)
			}
			if err := audit.promotions(recs, []string{story.Alice.User, story.Carol.User}); err != nil {
				panic(err)
			}
		}
		// Metrics read the Audit log's promotions too, after the run records' own went into it (R4-10, RC13)
		opts.Stats = withAuditPromotions(opts.Stats, audit.reader, audit.generation)
		opts.Audit, opts.AuditCheck = audit.reader, audit.check
		// The observed capability is derived from the snapshot's observed edges;
		// the demo carries them, so no flag is needed.
	}

	// The payments story's delivery, simulated in the tab (source_delivery.go).
	// The promoter's steps are spaced out so a reader sees a change run,
	// verify and conclude.
	// After each step the views are asked to read again (pacto:refresh), so
	// the change page moves with the promoter instead of at the next poll.
	refresh := func() { dispatch("pacto:refresh") }
	// The seeded delivery is built at the kept start (atWrite), never at this load's clock: a held promotion's "Waiting
	// since", an approval and the replay's History read the same instants on every load (R4-14, RC34).
	var d *demoDelivery
	atWrite(demoStart.UnixMilli(), func() {
		if d, err = newDemoDelivery(writeNow, func(f func()) {
			time.AfterFunc(1500*time.Millisecond, guarded("the delivery promoter", func() { f(); refresh() }))
		}); err != nil {
			panic(err)
		}
		// The organization's Stages, their week and a promoter that keeps moving them (source_delivery_org.go).
		// Nobody on the page asked for those moves, so they ask for pacto:moved, which the page reads only while Live is on.
		d.orgDelivery(demoStart).live(9*time.Second, func() { dispatch("pacto:moved") })
		d.flagship(src, demoStart) // payments-service's Stages (source_delivery_org.go), before ?org= reshapes them
		// ?org=large or flat picks Delivery's organization profile (source_delivery_org.go).
		d.useOrg(js.Global().Get("__pactoOrg").String())
		d.useScale(scale)
		// search-indexer keeps moving region by region (source_delivery_rollout.go).
		// Its steps ask for pacto:moved, which the page reads only while Live is on.
		d.rollout(func(f func()) {
			time.AfterFunc(1500*time.Millisecond, guarded("the search-indexer rollout", func() {
				f()
				dispatch("pacto:moved")
			}))
		})
		d.provisioning(src, snap) // gift-cards' provisioning (source_provisioning.go)
		d.dataStages(src, byRef)  // the Stages a backup and a restore plan on (source_canvas_stacks.go)
		d.adoption()              // a declared gate and an OCI switch waiting for a person (source_adoption.go)
		d.expiredDecision()       // a promotion nobody decided in time, the decision page after it stopped waiting (source_expired.go)
	})
	// From here on, every operation a person or an agent asks for leaves a record in the Audit log (B5); the seeded
	// history above already holds what happened before the tab loaded.
	d.recorded = audit.operation
	// ?cluster=observe (engine.js hands it over as __pactoCluster) opens the
	// second demo cluster, which runs profile observe: no delivery, and the
	// Overview's First value card.
	cluster := js.Global().Get("__pactoCluster").String()
	d.wireFor(cluster, &opts)
	d.joinRuns(&opts)
	opts.OwnerPolicy = demoOwnerPolicy
	// Declare an inferred service from its page (source_declare.go): nobody
	// signs in the demo, so Save draft keeps a draft-<n> in the tab.
	// A claim of an external system is signed with the simulated sign-in and
	// refolds the narrative fleet with every claimed revision of the tab.
	declarer := newDemoDeclarer(func(r *http.Request) string { return d.State(r).User })
	declarer.seedDrafts()
	opts.Declare = declarer
	// The agent's world (source_story.go) over the narrative fleet: its
	// requests run at boot, or, in the demo story, once the reader leaves it
	// (__pactoStory(k)), so the story's first chapter waits on none of them.
	folder := &demoFolder{src: src, partners: partners, byRef: byRef, cur: &cur, refresh: refresh}
	var world *storyWorld
	atWrite(demoStart.UnixMilli(), func() { world = wireStory(folder, audit, d, declarer) }) // the story's records at the kept start
	js.Global().Set("__pactoStory", js.FuncOf(storyFunc(world)))
	// Plan and publish building blocks from Build (source_offering.go) over
	// an in-tab registry of two producers, one missing on eu-prod where
	// postgresql's prod needs it (source_producers.go): the offering kind
	// plans in the tab; a publish is refused, nobody signs.
	// A person's publish of the platform map or a gate block is kept in the tab and the promoter turns the map into
	// Stages (applyMap, source_delivery_map.go), so every page after it reads the new map.
	// A person's Fix of a dependency's range, or a request from the builder, is the service's next revision: the Audit
	// log records the publish and the promoter carries it up the service's Stages as each Stage's policy says (the demo
	// story, chapters 2 and 3; cold test 3 B2).
	tab := newTab(folder, world, d, func(err error) {
		js.Global().Get("console").Call("error", "the tab did not record the publish: "+err.Error())
	})
	// A person's request from Offerings: the adapter creates what it asked for a few seconds later (source_request_ready.go).
	tab.onRequest = folder.readyLater
	// A person's preview from the canvas: its vcluster and every box read ready a few seconds later (source_preview.go).
	tab.onPreview = folder.previewLater
	folder.replaying = d.isReplaying
	opts.Blocks = demoTabKernel(byRef, cur.Load, tab)
	writer := demoBlockWriter{opts.Blocks, func(r *http.Request) string { return d.State(r).User }, func(r *http.Request) []string { return d.State(r).Groups }, tab}
	opts.BlockWrites = writer
	opts.Drafts = newDemoDrafts(writer)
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
	if opts.InstallationConfig, err = demoInstallationConfig(cluster); err != nil {
		panic(err)
	}
	js.Global().Set("__pactoDeliveryKey", d.KeyHint())
	// __pactoPersona(name, fresh) switches who the tab acts as: pay-agent,
	// alice, sam, lena, carol, pat or the story's alice; fresh is a simulated sign-in made now.
	// __pactoReplaying(on) tells the promoter boot.js replays the browser's writes: it steps at once meanwhile.
	js.Global().Set("__pactoReplaying", js.FuncOf(replayingFunc(d)))
	js.Global().Set("__pactoPersona", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) < 1 {
			return "name a persona"
		}
		if err := d.SetPersona(args[0].String(), len(args) > 1 && args[1].Truthy()); err != nil {
			return err.Error()
		}
		return ""
	}))

	handler = demoHandler(opts)

	js.Global().Set("__pactoServe", js.FuncOf(serve))
	// A grown fleet (?scale=) builds the snapshot's derived answers (the session, the map with its attention, the
	// overview and the offering list, which Precompute leaves to its first read) before the page is told the engine
	// is ready: wasm answers one read at a time, so building them on the first reads holds the first paint behind
	// them. The story's fleet builds them in milliseconds on first read.
	if len(scale) > 0 {
		for _, p := range []string{"/api/me", "/api/delivery/inflight", "/api/fleet/map?groupBy=domain", "/api/fleet/overview", "/api/fleet/entities?kinds=offering"} {
			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, p, nil))
		}
	}
	// The garbage of the build is collected before the page is told the engine is ready: wasm runs one thread, so a
	// collection the first reads set off stalls every answer of the first paint with it (half a second at 3000 services).
	restoreGC()
	runtime.GC()
	if cb := js.Global().Get("__pactoOnReady"); cb.Type() == js.TypeFunction {
		cb.Invoke()
	}

	select {} // keep the Go runtime alive so __pactoServe stays callable
}

// holdGC holds the garbage collector for the story's boot and returns what
// restores it. The story's boot allocates about 280 MB for a 9 MB live heap,
// and wasm collects on the one thread the boot runs on: the collector waits
// until the build is done (or the heap reaches 128 MiB). A grown fleet
// (story false) keeps the collector: its live heap outgrows the limit.
func holdGC(story bool) (restore func()) {
	if !story {
		return func() {}
	}
	gcPercent, memLimit := debug.SetGCPercent(-1), debug.SetMemoryLimit(128<<20)
	return func() {
		debug.SetGCPercent(gcPercent)
		debug.SetMemoryLimit(memLimit)
	}
}

// readyLater is the adapter's turn after a person's request c published
// rev: for a service with no Stage, demoReadyAfter later it reports what the
// request added Ready and the tab refolds; a service with Stages turns Ready
// in each environment as the promoter delivers it there.
func (f *demoFolder) readyLater(rev fleet.RawRevision, c block.Change) {
	if f.ask(rev, c) { // a service with Stages: Ready follows delivery (readyIn), never the publish
		return
	}
	go func() {
		time.Sleep(demoReadyAfter)
		f.ready = requestTurn(f.ready, requestReady(f.cur.Load(), rev, c, time.Now().UTC()))
		if err := f.fold(); err != nil {
			js.Global().Get("console").Call("error", "the request's resources did not fold: "+err.Error())
		}
	}()
}

// previewLater is the adapter's turn after a person published preview
// revision rev (previewTurn): demoReadyAfter later it reports the preview's
// environment and each configuration Ready and the tab refolds, its cluster
// joined; a discard retires the environment at once; an extend keeps it
// ready, its turn run before the publish answers (previewKept).
func (f *demoFolder) previewLater(rev fleet.RawRevision) {
	turn := func() {
		f.ready = previewTurn(f.ready, rev, demoNow())
		if err := f.fold(); err != nil {
			js.Global().Get("console").Call("error", "the preview did not fold: "+err.Error())
		}
	}
	if previewKept(f.ready, rev) {
		turn()
		return
	}
	wait := previewWait(rev, f.replayed())
	go func() {
		time.Sleep(wait)
		turn()
	}()
}

// wireStory is the story's world over the narrative fleet folder: a claim
// and a story publish refold it together. A boot runs all three requests
// unless the page opens the demo story (engine.js hands its ?story=k over as
// __pactoStoryStart), so every link into the dashboard shows the whole
// world. A generated fleet (no ref index) has no story: nil.
func wireStory(folder *demoFolder, audit *demoAuditStore, d *demoDelivery, declarer *demoDeclarer) *storyWorld {
	if folder.byRef == nil {
		return nil
	}
	declarer.claimed = folder.claimed
	storyRoot, err := fs.Sub(embeddedStory, "story")
	if err != nil {
		panic(err)
	}
	inputs, err := NewEmbedSource(storyRoot)
	if err != nil {
		panic(err)
	}
	world := newStoryWorld(demoStart, folder.src, inputs, folder, audit, d)
	declarer.wrote = world.wrote // every accept leaves its one Audit log record (R10-09)
	if err := world.Run(storyStart(js.Global().Get("__pactoStoryStart").String())); err != nil {
		panic(err)
	}
	return world
}

// storyFunc is __pactoStory(k): it runs the agent's requests up to k and
// answers "" or what failed.
func storyFunc(world *storyWorld) func(js.Value, []js.Value) any {
	return func(_ js.Value, args []js.Value) any {
		switch {
		case world == nil:
			return "the story runs over the narrative fleet only"
		case len(args) < 1:
			return "name how far the story goes"
		}
		if err := world.Run(args[0].Int()); err != nil {
			return err.Error()
		}
		return ""
	}
}

// serve answers a single API request in memory. JS calls it as
// __pactoServe(method, path, body?, headers?) and receives { status, body,
// contentType }. Of the headers only x-pacto-at, the time the write was made
// (atWrite), x-pacto-name, the name its operation got first (writeName), and
// x-pacto-hold, a write the Undo window holds, are read: the simulated sign-in
// is the tab's current persona.
func serve(_ js.Value, args []js.Value) any {
	method := args[0].String()
	path := args[1].String()

	var body io.Reader
	if len(args) > 2 && args[2].Type() == js.TypeString {
		body = strings.NewReader(args[2].String())
	}

	req := httptest.NewRequest(method, path, body)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	// x-pacto-at: when the person made the write (boot.js), the time its stamps read, the same when it is replayed
	var at int64
	if len(args) > 3 && args[3].Type() == js.TypeObject {
		at, _ = strconv.ParseInt(args[3].Get("x-pacto-at").String(), 10, 64)
		// x-pacto-hold: a write the Undo window holds (dashboard.Holding); its window counts from x-pacto-at
		if h := args[3].Get("x-pacto-hold"); h.Type() == js.TypeString {
			req.Header.Set("X-Pacto-Hold", h.String())
			req.Header.Set("X-Pacto-At", strconv.FormatInt(at, 10))
		}
		// x-pacto-name: on a replay, the name the operation this write proposed got the first time
		if n := args[3].Get("x-pacto-name"); n.Type() == js.TypeString {
			writeName = n.String()
			defer func() { writeName = "" }()
		}
	}
	atWrite(heldAt(at, req.Header.Get("X-Pacto-Hold") != ""), func() { handler.ServeHTTP(rec, req) })

	res := rec.Result()
	out, _ := io.ReadAll(res.Body)
	return map[string]any{
		"status":      res.StatusCode,
		"body":        string(out),
		"contentType": res.Header.Get("Content-Type"),
	}
}

// dispatch fires event on the page's window; not in the Node smoke, which has
// no dispatchEvent.
func dispatch(event string) {
	if g := js.Global(); g.Get("dispatchEvent").Type() == js.TypeFunction {
		g.Call("dispatchEvent", g.Get("Event").New(event))
	}
}

// live runs tick every period, calling moved after each so the views that draw the moves read again.
// Only the browser demo ticks, so it lives here, beside its one caller.
func (w *orgWorld) live(period time.Duration, moved func()) {
	time.AfterFunc(period, func() {
		guarded("the organization's promoter", func() {
			w.tick(time.Now())
			moved()
		})()
		w.live(period, moved)
	})
}

// replayingFunc is __pactoReplaying(on): boot.js brackets its replay of the
// browser's writes with it, and the promoter steps at once in between.
func replayingFunc(d *demoDelivery) func(js.Value, []js.Value) any {
	return func(_ js.Value, args []js.Value) any {
		d.Replaying(len(args) > 0 && args[0].Bool())
		return nil
	}
}

// joinRuns joins what the tab's promoter concludes to the run records opts
// reads (runrecord.FromOperation).
func (d *demoDelivery) joinRuns(opts *dashboard.Options) {
	if opts.Stats != nil {
		opts.Stats = d.runs.over(opts.Stats)
	}
}
