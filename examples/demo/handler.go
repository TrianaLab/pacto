package main

import (
	"fmt"
	"log"
	"net/http"
	"runtime/debug"

	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
)

// demoMCPSource is installation.mcp's source in the demo: it serves no MCP
// endpoint, and says where an installed Pacto does.
const demoMCPSource = "This demo runs in your browser and serves no MCP endpoint. An installed Pacto serves it at /mcp."

// demoBadges opts the payments team's services and orders-service in to
// badges, as a dashboard.badges entry would: orders-service's repository shows
// its badges in the README (its owner is disputed, so it is opted in by name).
var demoBadges = []string{"team:payments", "service:orders-service"}

// demoHandler is the demo's in-memory API: every huma operation plus the raw
// routes, as a live dashboard serves them.
func demoHandler(opts dashboard.Options) http.Handler {
	_, h := demoDashboard(opts)
	return h
}

// demoDashboard is demoHandler and the dashboard server it serves: a test reads
// the server's live fact readers (FactsLive) beside its handler.
func demoDashboard(opts dashboard.Options) (*dashboard.Server, http.Handler) {
	if opts.MCPSource == "" {
		opts.MCPSource = demoMCPSource
	}
	mux := http.NewServeMux()
	srv := dashboard.NewServer(opts)
	srv.RegisterOperations(humago.New(mux, dashboard.APIConfig()))
	srv.RegisterRawRoutes(mux)
	return srv, recovering(dashboard.Holding(previewAppURLs(mux)))
}

// reportPanic tells the reader's console that the engine failed; the tab sets
// it to console.error, where the browser suites look.
var reportPanic = func(msg string) { log.Print(msg) }

// recovering answers 500 for a request whose handler panics and reports it, as
// net/http does on a real server. In the tab nothing else would: the panic
// would end the Go program, and every later request would fail with "Go
// program has already exited".
func recovering(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				reportPanic(fmt.Sprintf("pacto engine: %s %s panicked: %v\n%s", r.Method, r.URL.RequestURI(), v, debug.Stack()))
				http.Error(w, "the engine failed to answer this request", http.StatusInternalServerError)
			}
		}()
		h.ServeHTTP(w, r)
	})
}

// guarded runs f and reports a panic instead of ending the program: the
// timers that move the tab's delivery run outside any request.
func guarded(name string, f func()) func() {
	return func() {
		defer func() {
			if v := recover(); v != nil {
				reportPanic(fmt.Sprintf("pacto engine: %s panicked: %v\n%s", name, v, debug.Stack()))
			}
		}()
		f()
	}
}
