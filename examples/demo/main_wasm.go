//go:build js && wasm

package main

import (
	"embed"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall/js"
	"time"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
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

func main() {
	reportPanic = func(msg string) { js.Global().Get("console").Call("error", msg) }
	consoleError := func(msg string) { js.Global().Get("console").Call("error", msg) }
	// when this browser first opened the demo, kept by boot.js (engine.js hands it over as __pactoStart)
	demoStart = startOf(js.Global().Get("__pactoStart").String(), demoStart)
	param := func(k string) string { return js.Global().Get(k).String() }
	sub := func(fsys fs.FS, dir string) fs.FS {
		root, err := fs.Sub(fsys, dir)
		if err != nil {
			panic(err)
		}
		return root
	}
	scaleParam := param("__pactoScale")
	restoreGC := holdGC(len(parseScale(scaleParam)) == 0)
	// The tab's engine (boot.go): the same boot the dataset integrity test loads for every fixture.
	b, err := bootDemo(bootInput{
		Bundles: sub(embeddedBundles, "bundles"), Partners: sub(embeddedPartners, "partners"), Story: sub(embeddedStory, "story"),
		Scale: scaleParam, Org: param("__pactoOrg"), Cluster: param("__pactoCluster"), StoryStart: param("__pactoStoryStart"),
		After:    func(d time.Duration, f func()) { time.AfterFunc(d, f) },
		Dispatch: dispatch,
		Report:   consoleError,
	})
	if err != nil {
		panic(err)
	}
	handler = b.Handler
	d, world := b.Delivery, b.World
	js.Global().Set("__pactoStory", js.FuncOf(storyFunc(world)))
	// A person's request from Offerings: the adapter creates what it asked for a few seconds later (source_request_ready.go).
	b.Tab.onRequest = b.Folder.readyLater
	// A person's preview from the canvas: its vcluster and every box read ready a few seconds later (source_preview.go).
	b.Tab.onPreview = b.Folder.previewLater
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

	js.Global().Set("__pactoServe", js.FuncOf(serve))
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
// (story false) keeps the collector, under engineMemoryLimit: its live heap
// outgrows the story's limit, and its garbage, collected late, outgrew the
// tab's memory (R13-12).
func holdGC(story bool) (restore func()) {
	if !story {
		was := debug.SetMemoryLimit(engineMemoryLimit)
		return func() { debug.SetMemoryLimit(was) }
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

// replayingFunc is __pactoReplaying(on): boot.js brackets its replay of the
// browser's writes with it, and the promoter steps at once in between.
func replayingFunc(d *demoDelivery) func(js.Value, []js.Value) any {
	return func(_ js.Value, args []js.Value) any {
		d.Replaying(len(args) > 0 && args[0].Bool())
		return nil
	}
}
