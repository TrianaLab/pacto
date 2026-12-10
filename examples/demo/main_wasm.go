//go:build js && wasm

package main

import (
	"context"
	"embed"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall/js"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/impact"
	"github.com/trianalab/pacto/v4/pkg/runrecord/stats"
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

// handler is the in-memory dashboard router (the same Huma operations the real
// `pacto dashboard` server serves), driven per request from JavaScript.
var handler http.Handler

// version is the Pacto version this demo was built from. Injected at build time
// via -ldflags "-X main.version=..." (see the Makefile) and surfaced through
// /health so the dashboard navbar shows it, exactly like the real server.
var version = "dev"

func main() {
	reportPanic = func(msg string) { js.Global().Get("console").Call("error", msg) }
	root, err := fs.Sub(embeddedBundles, "bundles")
	if err != nil {
		panic(err)
	}
	src, err := NewEmbedSource(root)
	if err != nil {
		panic(err)
	}
	partnersRoot, err := fs.Sub(embeddedPartners, "partners")
	if err != nil {
		panic(err)
	}
	partners, err := NewEmbedSource(partnersRoot)
	if err != nil {
		panic(err)
	}

	// nil UI fs: the static host serves the UI, and every answer comes from the
	// fleet snapshot built below out of the embedded contracts — no OCI, no server.
	opts := dashboard.Options{Version: version, Badges: demoBadges, Portal: &demoPortal} // version is surfaced via /health → shown in the navbar

	// Wire the operational graph (fleet) and impact provider from the embedded
	// bundles + deterministic targets, so the Operational Graph and Impact pages
	// prove the full product story in the browser with no server and no OCI.
	var snap *fleet.FleetSnapshot
	var byRef map[string]*contract.Bundle
	var cur atomic.Pointer[fleet.Query] // a claim signed in the tab refolds it
	// ?scale= grows the story's collections (source_scale.go).
	scale = parseScale(js.Global().Get("__pactoScale").String())
	snap, byRef, err = buildDemoFleet(src, partners)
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
		if opts.Stats, err = demoStats(time.Now(), &coverage); err != nil {
			panic(err)
		}
		// The Audit log: a seeded history of the services it shows.
		opts.Audit, opts.AuditCheck = demoAudit(time.Now(), auditServices(q), auditVersions(q), append(orgAudit(q), scale.auditObjects(scaledServices(q))...)...)
		// The observed capability is derived from the snapshot's observed edges;
		// the demo carries them, so no flag is needed.
	}

	// The payments story's delivery, simulated in the tab (source_delivery.go).
	// The promoter's steps are spaced out so a reader sees a change run,
	// verify and conclude.
	// After each step the views are asked to read again (pacto:refresh), so
	// the change page moves with the promoter instead of at the next poll.
	refresh := func() { dispatch("pacto:refresh") }
	d, err := newDemoDelivery(time.Now, func(f func()) {
		time.AfterFunc(1500*time.Millisecond, guarded("the delivery promoter", func() { f(); refresh() }))
	})
	if err != nil {
		panic(err)
	}
	// The organization's Stages, their week and a promoter that keeps moving them (source_delivery_org.go).
	// Nobody on the page asked for those moves, so they ask for pacto:moved, which the page reads only while Live is on.
	d.orgDelivery(time.Now()).live(9*time.Second, func() { dispatch("pacto:moved") })
	d.flagship(src, time.Now()) // payments-service's Stages (source_delivery_org.go), before ?org= reshapes them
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
	d.adoption()              // a declared gate and an OCI switch waiting for a person (source_adoption.go)
	// ?cluster=observe (engine.js hands it over as __pactoCluster) opens the
	// second demo cluster, which runs profile observe: no delivery, and the
	// Overview's First value card.
	cluster := js.Global().Get("__pactoCluster").String()
	d.wireFor(cluster, &opts)
	// Declare an inferred service from its page (source_declare.go): nobody
	// signs in the demo, so Save draft keeps a draft-<n> in the tab.
	// A claim of an external system is signed with the simulated sign-in and
	// refolds the narrative fleet with every claimed revision of the tab.
	declarer := newDemoDeclarer(func(r *http.Request) string { return d.State(r).User })
	declarer.claimed = refold(src, partners, byRef, &cur, refresh)
	declarer.seedDrafts()
	opts.Declare = declarer
	// Plan and publish building blocks from Build (source_offering.go) over
	// an in-tab registry of two producers, one missing on eu-prod where
	// postgresql's prod needs it (source_producers.go): the offering kind
	// plans in the tab; a publish is refused, nobody signs.
	opts.Blocks = demoBlockKernel(byRef, cur.Load)
	writer := demoBlockWriter{opts.Blocks, func(r *http.Request) string { return d.State(r).User }}
	opts.BlockWrites = writer
	opts.Drafts = newDemoDrafts(writer)
	opts.AcceptPlan = demoAcceptPlan // plans only: nothing is proposed to accept in the demo
	// Create a service from the golden path's page (source_create_service.go):
	// nobody signs, so Save draft keeps a draft-<n> in the tab.
	opts.CreateService = newDemoCreator(func(r *http.Request) string { return d.State(r).User })
	// The production cluster is a hub with two members and one pending cluster.
	opts.ClusterJoins = func(context.Context) (delivery.ClusterJoinList, error) { return demoClusterJoins(), nil }
	// Its Argo CD and Cluster API know three candidate clusters; the Argo CD
	// group hands out the generated ApplicationSet.
	opts.ClusterInstall = demoClusterInstall
	if opts.InstallationConfig, err = demoInstallationConfig(cluster); err != nil {
		panic(err)
	}
	js.Global().Set("__pactoDeliveryKey", d.KeyHint())
	js.Global().Set("__pactoPactifyPlan", pactifyPlan)
	// __pactoPersona(name, fresh) switches who the tab acts as: pay-agent,
	// alice or carol; fresh is a simulated sign-in made now.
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
	// The garbage of the build is collected before the page is told the engine is ready: wasm runs one thread, so a
	// collection the first reads set off stalls every answer of the first paint with it (half a second at 3000 services).
	runtime.GC()
	if cb := js.Global().Get("__pactoOnReady"); cb.Type() == js.TypeFunction {
		cb.Invoke()
	}

	select {} // keep the Go runtime alive so __pactoServe stays callable
}

// refold rebuilds the narrative fleet with the tab's claimed revisions and
// swaps it in: every view reads it from the next request on. A generated
// fleet (no byRef) is left as it is.
func refold(src, partners *EmbedSource, byRef map[string]*contract.Bundle, cur *atomic.Pointer[fleet.Query], refresh func()) func([]fleet.RawRevision) error {
	if byRef == nil {
		return nil
	}
	return func(claims []fleet.RawRevision) error {
		s, refs, err := buildDemoFleet(src, partners, claims...)
		if err != nil {
			return err
		}
		maps.Copy(byRef, refs)
		cur.Store(fleet.NewQuery(s))
		refresh()
		return nil
	}
}

// serve answers a single API request in memory. JS calls it as
// __pactoServe(method, path, body?, headers?) and receives { status, body,
// contentType }. The headers are not read here: the simulated sign-in is the
// tab's current persona.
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
	handler.ServeHTTP(rec, req)

	res := rec.Result()
	out, _ := io.ReadAll(res.Body)
	return map[string]any{
		"status":      res.StatusCode,
		"body":        string(out),
		"contentType": res.Header.Get("Content-Type"),
	}
}

// demoImpactProvider returns the impact provider the demo wires into the
// dashboard. It analyzes against the snapshot the dashboard hands it, the SAME
// published snapshot the Operational Graph serves (so snapshotIds match, section 2.2), resolving the two revisions from the
// in-memory ref index. Observed edges are folded into that snapshot by
// buildDemoFleet, so include-observed is a real capability driven by the SAME
// pipeline the Operational Graph uses (surfacing a shadow consumer), not a placebo
// and not a second, divergent source of observed data.
func demoImpactProvider(byRef map[string]*contract.Bundle) func(context.Context, *fleet.FleetSnapshot, string, string, bool) (*impact.Result, error) {
	return func(ctx context.Context, snap *fleet.FleetSnapshot, oldRef, newRef string, includeObserved bool) (*impact.Result, error) {
		oldB, newB := byRef[oldRef], byRef[newRef]
		if oldB == nil || newB == nil {
			return nil, fmt.Errorf("unknown revision reference (old=%q new=%q)", oldRef, newRef)
		}
		// An inferred contract is read like the CLI reads it: by its location.
		inferred, _ := contract.InferredRef(newRef)
		return impact.Analyze(ctx, oldB.Contract, newB.Contract, oldB.FS, newB.FS, snap, impact.Options{
			IncludeObserved:  includeObserved,
			InferredProvider: inferred,
		}), nil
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
