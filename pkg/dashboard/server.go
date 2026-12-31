// Package dashboard serves the Pacto dashboard: a REST API and web UI over the
// operational graph (pkg/fleet), plus the contract-view model that renders a
// single bundle as service details, a dependency graph and a compliance verdict.
//
// Ingestion is NOT this package's job. Every live host builds its fleet snapshot
// with pkg/fleet and hands it over via [Options].Fleet; the dashboard
// only reads what it is given. The contract-view half is also consumed offline by
// pkg/doc, which renders a static export with no server at all.
package dashboard

import (
	"cmp"
	"context"
	"crypto/tls"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/trianalab/pacto/v5/pkg/auditlog"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/logging"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/runrecord/stats"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// ContentSecurityPolicy is sent with every answer. The page holds sessions and
// the Approve button and renders Markdown from any registry, so it backs the
// sanitiser: no inline or foreign script, no plugins, no <base> rewrite, forms
// post only here and nothing may frame the page (the Approve button must not
// be clickjacked). Inline styles stay allowed because Svelte and Mermaid set
// them; the sanitiser refuses them in Markdown. Remote images are refused too,
// so a doc cannot track who reads it.
const ContentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data:; font-src 'self' data:; connect-src 'self'; object-src 'none'; " +
	"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// securityHeaders sets the headers every answer carries, signed in or not.
// An answer that reached the browser over HTTPS also keeps it on HTTPS for a
// year; one over plain HTTP (a local dashboard) never pins the scheme.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", ContentSecurityPolicy)
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		if requestIsHTTPS(r.TLS, r.Header.Get) {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// requestIsHTTPS reports whether a request reached the dashboard over HTTPS:
// on a TLS connection, or through a proxy that terminated TLS and says so in
// X-Forwarded-Proto. It is the package's one read of that header.
func requestIsHTTPS(conn *tls.ConnectionState, header func(string) string) bool {
	return conn != nil || header("X-Forwarded-Proto") == "https"
}

// OutsideAccess is what lets a caller through a route mounted before sign-in.
type OutsideAccess int

const (
	// Bearer: the handler refuses a request without its own credential. It
	// starts at 1 so a route that names no access claims none, and the
	// server refuses to mount it.
	Bearer OutsideAccess = iota + 1
	// Public: the handler serves a document built from no fleet read, the
	// same to everyone.
	Public
)

// OutsideRoute is a handler mounted before sign-in and the claim it makes
// about who it answers.
type OutsideRoute struct {
	Handler http.Handler
	Access  OutsideAccess
}

// UIFile reports whether a path names a file of ui, the paths the identity
// layer may serve without a session. A directory or a path that is not clean
// is never a file.
func UIFile(ui fs.FS) func(path string) bool {
	return func(p string) bool {
		name, ok := strings.CutPrefix(p, "/")
		if ui == nil || !ok || !fs.ValidPath(name) {
			return false
		}
		info, err := fs.Stat(ui, name)
		return err == nil && !info.IsDir()
	}
}

// Options configures a [Server]. Every field is optional.
type Options struct {
	// UI is the filesystem holding the web UI assets; nil serves no UI.
	UI fs.FS
	// Host and Port are where [Server.Serve] listens. An empty host is 127.0.0.1.
	// When Port is set, the address also becomes the server URL in the OpenAPI
	// document.
	Host string
	Port int
	// Version is the Pacto version exposed by /health.
	Version string
	// CORSOrigin allows an explicit cross-origin client to call the API. When
	// empty the API is same-origin only and cross-origin mutating requests are
	// rejected.
	CORSOrigin string
	// Logger is injected into every request context, so handlers log through it
	// rather than the process default. Nil is slog.Default().
	Logger *slog.Logger
	// Fleet enables the read-only operational-graph endpoints. When nil, none of
	// the /api/fleet/* endpoints are registered.
	Fleet func(ctx context.Context) (*fleet.Query, error)
	// Published returns the snapshot already published, or nil, without
	// building one. Capabilities, the nav and delivery read it, so a slow
	// first build never holds them up. Nil falls back to Fleet, for hosts
	// whose snapshot is always at hand, like the WASM demo.
	Published func() *fleet.Query
	// View narrows a fleet query to what the request's caller may see. Every
	// fleet answer, impact included, goes through it once per snapshot read.
	// Nil shows everyone everything, as a local or sign-in-free host does.
	View func(ctx context.Context, q *fleet.Query) (*fleet.Query, error)
	// Impact enables the read-only /api/fleet/impact endpoint, analysing over
	// snap, the snapshot the caller sees (nil on a host without Fleet). When
	// nil, the endpoint is not registered.
	Impact func(ctx context.Context, snap *fleet.FleetSnapshot, old, new string, includeObserved bool) (*impact.Result, error)
	// AcceptPlan plans accepting every range the current revision rev of
	// service svc proposes, as an accept edit would, or accepting the
	// acceptance draft fromDraft (a pacto-accept-draft-<n> tag) when it is
	// set, and returns the plan and the command; it never signs and never
	// writes. The route resolves svc in the viewer's snapshot first. Nil does
	// not register /api/fleet/accept.
	AcceptPlan func(ctx context.Context, svc fleet.ServiceKey, rev *fleet.ContractRevision, fromDraft string) (AcceptPlanAnswer, error)
	// Declare plans and carries out declaring an inferred service for the
	// person behind a request. Nil registers neither /api/fleet/declare nor
	// /api/fleet/declare/accept; a declarer that cannot write registers only
	// the plan.
	Declare Declarer
	// AgentPrompt builds the shared agent prompt name for args (the MCP
	// prompt of the same name); nil does not register /api/agent-prompt.
	AgentPrompt func(name string, args map[string]string) (string, error)
	// Recipes reads the signed recipe blocks pacto bootstrap runs, which
	// GET /api/door recommends from; nil does not register /api/door.
	Recipes func(ctx context.Context) ([]block.Block, error)
	// Blocks is the kernel the block routes (/api/block/*) call; nil
	// registers none.
	Blocks *block.Kernel
	// BlockRegistry is the installation's registry, under which a viewer
	// reads the blocks of the catalog kinds as the listing shows them
	// (block.Kernel.Visible); "" reads only those of the viewer's view.
	BlockRegistry string
	// BlockWrites registers POST /api/block/plan and /api/block/publish
	// beside the reads; nil registers neither.
	BlockWrites BlockWriter
	// Drafts, with Blocks, registers the pending agent drafts routes
	// (/api/block/drafts): list and withdraw, and publish with BlockWrites.
	Drafts BlockDrafts
	// CreateService plans and carries out creating a service from a declared
	// golden path for the person behind a request. Nil registers neither
	// POST /api/fleet/services nor /api/fleet/services/accept; a creator that
	// cannot write registers only the plan.
	CreateService ServiceCreator
	// PortalCreateURL is where a configured developer portal creates a
	// service (Backstage's scaffolder root); empty without one. The Create
	// service panel offers it first.
	PortalCreateURL string
	// Changed returns a channel the host closes when it publishes the next
	// snapshot (fleet.Manager.Changed). With Fleet it serves
	// /api/live/stream; nil serves none and clients poll.
	Changed func() <-chan struct{}
	// Refresh rebuilds the fleet snapshot for /api/refresh. When nil — as in the
	// offline WASM demo, whose snapshot is baked in — refresh is a successful no-op.
	Refresh func(ctx context.Context) error
	// Delivery serves /api/delivery/* as the caller: it returns the delivery
	// API bound to the request's own identity, or a *DeliveryError saying why
	// there is none. Nil on hosts without a cluster: no delivery routes.
	Delivery func(*http.Request) (DeliveryAPI, error)
	// Adoptions lists the declared adoptions the request's reader may list
	// in namespace ("" for every one), each kind and namespace they may not
	// list named. Nil answers an unknown, empty list.
	Adoptions func(r *http.Request, namespace string) (*delivery.AdoptionList, error)
	// DeliveryInstalled reports whether the cluster serves the delivery API
	// group; an error means the cluster could not be asked. Nil means it does.
	DeliveryInstalled func(context.Context) (bool, error)
	// DeliveryCheckedAt, when set, is when DeliveryInstalled last asked the
	// cluster: it caches its answer, so the request time would overclaim.
	DeliveryCheckedAt func() time.Time
	// DeliveryNamespace, when set, is the only namespace delivery reads and
	// acts in, as the fleet views are scoped to it.
	DeliveryNamespace string
	// SelfNamespace, when set, is the namespace Pacto itself runs in: the
	// Delivery map folds the Stages there apart as Pacto's own services.
	SelfNamespace string
	// DeliveryRemotes, when set, are the dashboard's own cluster and the
	// other clusters a request reads delivery from (inbox, environments and
	// history); nil reads only the dashboard's own.
	DeliveryRemotes func(*http.Request) (fleet.Cluster, []RemoteDelivery)
	// Auth is the identity layer: sign-in, sessions and request guards.
	Auth *Auth
	// OwnerPolicy reads the installation's owner policy, which names the
	// signers that count as each team's members, or says why there is none.
	// Nil: this host reads no owner policy.
	OwnerPolicy func(context.Context) (*delivery.OwnerPolicy, string)
	// InstallationConfig reads what the operator was configured with, for
	// capabilities.installation; nil reads none.
	InstallationConfig func(context.Context) (*fleet.InstallationDeclared, fleet.SourceState)
	// MiraURL, when set, turns Mira citations into links and lets a service page open the service in Mira.
	MiraURL string
	// Portal, when set, is the organization's portal every entity page links
	// to; CheckPortal refuses a template the frontend could not fill.
	Portal *Portal
	// Stats reads the run records of the stats repository the Metrics page
	// totals: those of services, or every record when services is nil. A
	// restricted viewer's read names only the services in their view, so
	// hidden records never use the bounds or fail the read. The host bounds
	// and caches the read; nil serves no stats routes and capabilities.stats
	// is false.
	Stats func(ctx context.Context, services []string) (stats.RecordSet, error)
	// StatsRegistry is the stats repository Stats reads, shown on the page.
	StatsRegistry string
	// Audit reads the Audit log over the registry index the host keeps
	// current. Nil serves no /api/audit routes and capabilities.auditLog is
	// false.
	Audit *auditlog.Reader
	// AuditCheck re-reads one Audit log event from its registry for Verify
	// again; nil serves no /api/audit/verify.
	AuditCheck auditlog.Checker
	// Badges are the owners and services whose badges /badge/ serves: entries
	// team:<name>, dri:<name> or service:<name> (see [ParseBadgeOptIn]). Empty
	// serves no badge route.
	Badges []string
	// ClusterJoins lists the member clusters of this hub as the request's
	// reader may see them; it also counts the pending ones in
	// capabilities.installation. Nil serves no /api/fleet/clusters.
	ClusterJoins func(ctx context.Context) (delivery.ClusterJoinList, error)
	// ClusterInstall generates the member install for the engine from
	// (argocd or flux) as YAML, never with a hub URL; it is served only
	// with ClusterJoins and only to a reader that list lets approve
	// clusterjoins. delivery.ErrNoChartVersion is a 422 naming the CLI flag,
	// a HubReadError a 502 and any other error a 422.
	ClusterInstall func(ctx context.Context, from string) ([]byte, error)
	// OperationAccess reviews a signed-in viewer's access to list operations
	// in the Stage namespaces the operation records name and says which they
	// may see, and the clusters they were reviewed in: a record of another
	// cluster is hidden and counted. Nil on a restricted host hides every
	// operation record.
	OperationAccess func(ctx context.Context, namespaces []string) (stats.OperationAccess, error)
	// Now is the server's clock: the stats window and its buckets, and when
	// a preview starts or an extend moves its end; nil is time.Now.
	Now func() time.Time
	// Outside are handlers mounted before sign-in, by path pattern. Each one
	// claims its access: Public serves a document built from no fleet read,
	// Bearer refuses a request without its credential. The session guard never
	// runs for them; CORS and the security headers still do.
	Outside map[string]OutsideRoute
	// MCPServed and MCPSource say whether the host serves MCP beside the
	// dashboard, and where, for capabilities.installation.mcp. An empty
	// source keeps the default text.
	MCPServed bool
	MCPSource string
}

// Server serves the dashboard web UI and REST API.
type Server struct {
	opts       Options
	listenAddr string // server URL for the OpenAPI spec, empty when no port is set

	// people are the names of the people who signed in, by username.
	peopleMu sync.Mutex
	people   map[string]string

	// feed remembers the changes between the snapshots the server read.
	feed *feedRing
	// liveStreams counts the open /api/live/stream answers, and liveByCaller
	// each caller's (liveMu guards it).
	liveStreams  atomic.Int32
	liveMu       sync.Mutex
	liveByCaller map[string]int
}

// APIConfig returns the Huma configuration for the dashboard API.
func APIConfig() huma.Config {
	return huma.Config{
		OpenAPI: &huma.OpenAPI{
			OpenAPI: "3.1.0",
			Info: &huma.Info{
				Title:   "Pacto Dashboard API",
				Version: "1.0.0",
				Description: "REST API for the Pacto service contract dashboard. " +
					"Serves the operational graph of a service fleet, plus the " +
					"contract-view endpoints the offline static export answers.",
			},
			// A custom schema registry namespaces pkg/fleet types so their short
			// Go names (e.g. GraphNode) do not collide with dashboard types of
			// the same name in the shared OpenAPI component registry. Non-fleet
			// types keep their default names, so existing schemas are unchanged.
			Components: &huma.Components{
				Schemas:         huma.NewMapRegistry("#/components/schemas/", fleetSchemaNamer),
				SecuritySchemes: securitySchemes(),
			},
		},
		OpenAPIPath:   "/openapi",
		DocsPath:      "/docs",
		SchemasPath:   "/schemas",
		Formats:       huma.DefaultFormats,
		DefaultFormat: "application/json",
	}
}

// unqualifiedSchemaPkgs are the packages whose types own the bare component
// names. pkg/contractview is here because its DTOs ARE the dashboard's published
// contract-view schemas: they were declared in pkg/dashboard until the rendering
// half moved to its own leaf, they are still aliased back from here, and the
// generated TypeScript SDK is built from those exact component names. Qualifying
// them would rename every schema in the published document.
var unqualifiedSchemaPkgs = []string{"/pkg/dashboard", "/pkg/contractview", "/pkg/dashboard/productview"}

// fleetSchemaNamer disambiguates OpenAPI component names. The fleet and impact
// endpoints pull engine types (contract, finding, readiness, lock, fleet, diff,
// impact) into the shared schema registry, and their short Go names can collide
// with dashboard DTOs of the same name (e.g. contract.Service vs dashboard.Service,
// or diff.Change vs dashboard.DiffChange). The dashboard's own types — including
// the contract-view DTOs it re-exports — keep their canonical names; every other
// package's types are qualified by their package. The qualifier is joined with a
// "." — a character no Go identifier can contain — so a package-qualified name can
// never coincide with a bare dashboard name, and no two distinct types can ever
// map to one component name.
func fleetSchemaNamer(t reflect.Type, hint string) string {
	name := huma.DefaultSchemaNamer(t, hint)
	// Body types arrive as pointers (e.g. *impact.Result), whose PkgPath is empty;
	// dereference to the named element so the qualifier is derived from the real
	// package — otherwise two distinct *pkg.Result bodies both fall back to the
	// bare "Result" and collide.
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	pkg := t.PkgPath()
	if pkg == "" || slices.ContainsFunc(unqualifiedSchemaPkgs, func(p string) bool { return strings.HasSuffix(pkg, p) }) {
		return name
	}
	base := pkg[strings.LastIndex(pkg, "/")+1:]
	return strings.ToUpper(base[:1]) + base[1:] + "." + name
}

// NewServer creates a dashboard server configured by opts.
func NewServer(opts Options) *Server {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	s := &Server{}
	if opts.Port != 0 {
		host := opts.Host
		if host == "" || host == "0.0.0.0" {
			host = "localhost"
		}
		s.listenAddr = fmt.Sprintf("http://%s:%d", host, opts.Port)
	}
	if opts.Host == "" {
		opts.Host = "127.0.0.1"
	}
	s.opts = opts
	s.feed = &feedRing{started: s.now()}
	return s
}

// APIHandler serves the API alone, without the UI, the auth routes or CORS:
// an in-process caller (the MCP delivery read tools) runs a route through it.
func (s *Server) APIHandler() http.Handler {
	mux := http.NewServeMux()
	s.registerAPI(mux)
	return withRequest(mux)
}

// Serve listens on the configured host and port and blocks until ctx is cancelled.
func (s *Server) Serve(ctx context.Context) error {
	ln, err := net.Listen("tcp", net.JoinHostPort(s.opts.Host, strconv.Itoa(s.opts.Port)))
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	return s.ServeOnListener(ctx, ln)
}

// holdCaller names the caller of a write for the undo window and says
// whether they are signed in: everyone is one caller without an identity
// layer, and an open dashboard signs nobody in, so it holds nothing.
func (s *Server) holdCaller(r *http.Request) (string, bool) {
	a := s.opts.Auth
	if a == nil || a.State == nil {
		return "", true
	}
	st := a.State(r)
	return cmp.Or(st.User, "local"), st.SignedIn
}

// reauth is the identity layer's middleware a held write runs through again
// when its window ends, so it runs as the caller is signed in then; nil
// without an identity layer.
func (s *Server) reauth() func(http.Handler) http.Handler {
	if a := s.opts.Auth; a != nil {
		return a.Middleware
	}
	return nil
}

// checkOutside refuses an Outside route that claims no access, and a Bearer
// one the identity layer does not limit: every credential check on the
// listener goes through the one per-address limiter.
func (s *Server) checkOutside() error {
	for pattern, o := range s.opts.Outside {
		switch {
		case o.Access != Bearer && o.Access != Public:
			return fmt.Errorf("outside route %s claims no access: name Bearer or Public", pattern)
		case o.Access == Bearer && (s.opts.Auth == nil || s.opts.Auth.Limit == nil):
			return fmt.Errorf("outside route %s takes a bearer, and the identity layer limits no refused credentials (Auth.Limit)", pattern)
		}
	}
	return nil
}

// ServeOnListener starts the HTTP server on an existing listener.
func (s *Server) ServeOnListener(ctx context.Context, ln net.Listener) error {
	if err := s.checkOutside(); err != nil {
		_ = ln.Close()
		return err
	}
	mux := http.NewServeMux()

	s.registerAPI(mux)
	// Holding sits inside the identity layer: a held write runs later as the caller it was signed in as
	handler := holding(withRequest(mux), s.holdCaller, s.reauth())
	if a := s.opts.Auth; a != nil {
		if a.Static != nil {
			a.Static(UIFile(s.opts.UI))
		}
		mux.Handle("/auth/", a.Routes)
		handler = a.Middleware(handler)
	}

	// Static UI — served on the raw mux, not through Huma.
	mux.Handle("/", http.FileServer(http.FS(s.opts.UI)))
	if len(s.opts.Outside) > 0 {
		top := http.NewServeMux()
		for pattern, o := range s.opts.Outside {
			h := o.Handler
			if o.Access == Bearer {
				h = s.opts.Auth.Limit(h)
			}
			top.Handle(pattern, h)
		}
		top.Handle("/", handler)
		handler = top
	}

	// Every request derives from baseCtx, so Ctrl+C can actively cancel slow
	// in-flight handlers instead of Shutdown blocking on them until the deadline.
	baseCtx, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()

	srv := &http.Server{
		Handler:           securityHeaders(s.corsMiddleware(handler)),
		BaseContext:       func(net.Listener) context.Context { return baseCtx },
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
		// WriteTimeout is intentionally unset: the static handler streams the
		// multi-MB embedded UI bundle, which can be slow on throttled links.
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ln)
	}()

	select {
	case <-ctx.Done():
		// Cancel in-flight request contexts so slow handlers abort at once, then
		// drain with a short bounded timeout. Ctrl+C is a clean, user-initiated
		// stop, so a drain timeout is not an error to surface.
		cancelBase()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		return nil
	case err := <-errCh:
		return err
	}
}

// registerAPI registers all Huma operations on the given mux.
func (s *Server) registerAPI(mux *http.ServeMux) {
	cfg := APIConfig()
	if s.listenAddr != "" {
		cfg.Servers = []*huma.Server{{URL: s.listenAddr}}
	}
	cfg.Transformers = append(cfg.Transformers, s.servedErrors)
	api := humago.New(mux, cfg)
	// Every caller but the person running a local dashboard reads a call's
	// error in fixed words in every reason and note (refusal.Cause, sec-c p12
	// F4): a signed-in viewer of a shared dashboard is remote too.
	api.UseMiddleware(func(ctx huma.Context, next func(huma.Context)) {
		if s.remoteCaller(ctx.Context()) {
			ctx = huma.WithContext(ctx, refusal.Remote(ctx.Context()))
		}
		next(ctx)
	})
	s.RegisterOperations(api)
	s.RegisterRawRoutes(mux)
}

// RegisterOperations registers every operation a LIVE dashboard host serves.
// The contract-view operations are deliberately absent: they are answered only by
// the offline static export, which reads an embedded route table instead of a
// server, so declaring them here would promise a route no host can honour. They
// are still part of the API document — see [registerOfflineOperations].
func (s *Server) RegisterOperations(api huma.API) {
	// every operation reads the server's one clock through its context (nowOf)
	api.UseMiddleware(func(ctx huma.Context, next func(huma.Context)) {
		next(huma.WithContext(ctx, s.withClock(ctx.Context())))
	})
	huma.Register(api, huma.Operation{
		OperationID: "health",
		Method:      http.MethodGet,
		Path:        "/health",
		Summary:     "Health check",
		Description: "Returns service health status.",
		Tags:        []string{"Health"},
	}, s.health)

	huma.Register(api, huma.Operation{
		OperationID: "metrics",
		Method:      http.MethodGet,
		Path:        "/metrics",
		Summary:     "Basic metrics",
		Description: "Returns basic service metrics.",
		Tags:        []string{"Health"},
	}, s.metrics)

	huma.Register(api, huma.Operation{
		OperationID: "get-sources",
		Method:      http.MethodGet,
		Path:        "/api/sources",
		Summary:     "Get detected sources",
		Description: "Returns the list of data sources backing the published snapshot and their status.",
		Tags:        []string{"Sources"},
	}, s.getSources)

	huma.Register(api, huma.Operation{
		OperationID: "refresh",
		Method:      http.MethodPost,
		Path:        "/api/refresh",
		Summary:     "Force refresh all sources",
		Description: "Rebuilds the fleet snapshot from every configured source.",
		Tags:        []string{"Sources"},
	}, s.refresh)

	s.registerCapabilitiesOperation(api)
	s.registerFleetOperations(api)
	if s.opts.Fleet != nil {
		s.registerFactsOperation(api)
	}
	s.registerProductOperations(api)
	s.registerAuthOperations(api)
	s.registerMeOperations(api)
	s.registerTeamOperations(api)
	s.registerFeedOperations(api)
	s.registerHistoryOperations(api)
	s.registerDeliveryOperations(api)
	s.registerAdoptionOperations(api)
	s.registerStatsOperations(api)
	s.registerAuditOperations(api)
	s.registerClusterOperations(api)
	s.registerBlockOperations(api)
	s.registerAgentPromptOperation(api)
	s.registerDoorOperation(api)
	s.registerAgentToolsOperation(api)
	s.registerConnectOperation(api)
	s.registerFieldCheck(api)
	s.registerVersionOrder(api)
	s.registerFieldRules(api)
	s.registerRefusalWords(api)
	s.registerLiveOperation(api)
	// A live host registers only the refusal components of what it serves;
	// TestOpenAPIRefusalEnumIsCatalog holds the full export to all of them.
	_ = publishRefusalCatalog(api)
	declareSecurity(api)
}

// ExportOpenAPI builds the Huma API with every operation registered — the live
// ones and the offline-only contract-view ones — and returns the serialized
// OpenAPI 3.1 specification. This can be called without starting a server.
func ExportOpenAPI() ([]byte, error) {
	mux := http.NewServeMux()
	api := humago.New(mux, APIConfig())

	// Register with stub providers — we only need the schema, not runtime behavior.
	// The stubs make the fleet and product operations register so the exported spec
	// is the complete API contract (the handlers are never invoked here).
	s := &Server{}
	s.stubProvidersForSchemaExport()
	s.RegisterOperations(api)
	registerOfflineOperations(api)

	return api.OpenAPI().MarshalJSON()
}

// ── Health / Metrics types ───────────────────────────────────────────

type healthOutput struct {
	Body struct {
		Status  string `json:"status" example:"ok" doc:"Health status"`
		Version string `json:"version,omitempty" example:"1.2.3" doc:"Pacto version"`
		Docs    string `json:"docs,omitempty" example:"1.2.3" doc:"The docs release every docs link opens (pacto.run/<docs>/): the version when it is a release, else latest"`
	}
}

type metricsOutput struct {
	Body struct {
		ServiceCount int `json:"serviceCount" doc:"Number of known services, inferred services included"`
		SourceCount  int `json:"sourceCount" doc:"Number of active data sources"`
	}
}

type getSourcesOutput struct {
	Body struct {
		Sources     []SourceInfo `json:"sources" doc:"Data sources backing the published snapshot, then one row per provider that reads calls leaving the cluster (egress set) or managed resources (resources set)"`
		Discovering bool         `json:"discovering" doc:"True while the first snapshot is still being built"`
	}
}

type refreshOutput struct {
	Body struct {
		Status string `json:"status" example:"ok" doc:"Refresh result"`
	}
}

// ── Huma operation handlers ─────────────────────────────────────────

func (s *Server) health(_ context.Context, _ *struct{}) (*healthOutput, error) {
	out := &healthOutput{}
	out.Body.Status = "ok"
	out.Body.Version = s.opts.Version
	out.Body.Docs = docsRelease(s.opts.Version)
	return out, nil
}

// docsRelease is the docs release a build's docs links open (R15-fields): mike
// publishes every release at /<MAJOR.MINOR.PATCH>/, so a release version opens
// its own docs and any other build (a prerelease, a dev build, none) latest.
func docsRelease(version string) string {
	v, err := semver.Parse(strings.TrimPrefix(version, "v"), semver.Strict)
	if err != nil || v.Prerelease() != "" || v.Metadata() != "" {
		return "latest"
	}
	return v.String()
}

// publishedQuery returns the currently published fleet query as the caller
// sees it, or nil when no fleet provider is wired, no snapshot has been built
// yet or the caller's permissions could not be checked.
func (s *Server) publishedQuery(ctx context.Context) *fleet.Query {
	if s.opts.Fleet == nil {
		return nil
	}
	q := (*fleet.Query)(nil)
	if s.opts.Published != nil {
		q = s.opts.Published()
	} else if fq, err := s.opts.Fleet(ctx); err == nil {
		q = fq
	}
	s.feed.observe(q, s.now())
	// A caller whose permissions cannot be checked sees no snapshot, not all of it.
	q, _ = s.view(ctx, q)
	return q
}

// fleetQuery is the fleet query as the request's caller sees it: the one
// place every fleet answer is narrowed. Any failure is the 503 every fleet
// endpoint answers with.
func (s *Server) fleetQuery(ctx context.Context) (*fleet.Query, error) {
	_, q, err := s.fleetQueries(ctx)
	return q, err
}

// bodyOf is a huma input or output whose body is T: a fleet read's answer, a
// plan's request and answer (the OpenAPI schema is T's; the wrapper has no
// name there).
type bodyOf[T any] struct{ Body T }

// fleetGet is the handler of a read of the viewer's fleet query: it opens the
// query (a failure is the 503 every fleet endpoint answers with), then
// answers what read returns from it.
func fleetGet[I, T any](s *Server, read func(context.Context, *fleet.Query, *I) (T, error)) func(context.Context, *I) (*bodyOf[T], error) {
	return func(ctx context.Context, in *I) (*bodyOf[T], error) {
		q, err := s.fleetQuery(ctx)
		if err != nil {
			return nil, err
		}
		b, err := read(ctx, q, in)
		if err != nil {
			return nil, err
		}
		return &bodyOf[T]{Body: b}, nil
	}
}

// registerPlanAccept registers a writer's plan route and, when it can write,
// its accept route (the declarer's, the service creator's). Each first finds
// the target its body names (target checks the caller's identity and answers
// a hidden target as a missing one), then plans or carries out the reviewed
// plan as the request's caller.
func registerPlanAccept[T, PI, PA, AI, AA any](api huma.API, target func(context.Context, string) (T, error),
	planOp huma.Operation, planKey func(*PI) string, plan func(*http.Request, T, PI) (*PA, error),
	canWrite bool, acceptOp huma.Operation, acceptKey func(*AI) string, accept func(*http.Request, T, AI) (*AA, error)) {
	huma.Register(api, planOp, writeStep(target, planKey, plan))
	if canWrite {
		huma.Register(api, acceptOp, writeStep(target, acceptKey, accept))
	}
}

// writeStep is one route of registerPlanAccept: the target, then the step.
func writeStep[T, I, A any](target func(context.Context, string) (T, error), key func(*I) string, step func(*http.Request, T, I) (*A, error)) func(context.Context, *bodyOf[I]) (*bodyOf[A], error) {
	return func(ctx context.Context, in *bodyOf[I]) (*bodyOf[A], error) {
		t, err := target(ctx, key(&in.Body))
		if err != nil {
			return nil, err
		}
		ans, err := step(requestFrom(ctx), t, in.Body)
		if err != nil {
			return nil, err
		}
		return &bodyOf[A]{Body: *ans}, nil
	}
}

// fleetQueries are the published snapshot and the viewer's view of it.
func (s *Server) fleetQueries(ctx context.Context) (full, viewer *fleet.Query, err error) {
	full, err = s.opts.Fleet(ctx)
	if err == nil {
		s.feed.observe(full, s.now())
		viewer, err = s.view(ctx, full)
	}
	if err != nil {
		return nil, nil, huma.Error503ServiceUnavailable("fleet snapshot unavailable", err)
	}
	return full, viewer, nil
}

func (s *Server) view(ctx context.Context, q *fleet.Query) (*fleet.Query, error) {
	if s.opts.View == nil || q == nil {
		return q, nil
	}
	return s.opts.View(ctx, q)
}

func (s *Server) metrics(ctx context.Context, _ *struct{}) (*metricsOutput, error) {
	out := &metricsOutput{}
	q := s.publishedQuery(ctx)
	out.Body.SourceCount = len(sourcesFromFleet(q))
	if q != nil {
		out.Body.ServiceCount = len(q.SnapshotForSerialization().Services)
	}
	return out, nil
}

// getSources reports the per-kind source pills the nav renders, then one row
// per provider that reads egress or managed resources (flagged egress or
// resources; the nav skips those). The
// pills are derived from the published snapshot's own source states, so they
// describe what the data the user is looking at actually came from.
func (s *Server) getSources(ctx context.Context, _ *struct{}) (*getSourcesOutput, error) {
	out := &getSourcesOutput{}
	q := s.publishedQuery(ctx)
	// Provider rows follow the data sources, read from the same viewed q: the
	// endpoint is polled while discovering, so it never views twice.
	out.Body.Sources = append(sourcesFromFleet(q), providerSources(q)...)
	// A wired provider with nothing published yet is the honest "still discovering"
	// state; no provider at all is simply a host with no sources.
	out.Body.Discovering = s.opts.Fleet != nil && q == nil
	return out, nil
}

func (s *Server) refresh(ctx context.Context, _ *struct{}) (*refreshOutput, error) {
	if s.opts.Refresh != nil {
		if err := s.opts.Refresh(ctx); err != nil {
			return nil, huma.Error502BadGateway(refusal.Cause(ctx, err))
		}
	}
	out := &refreshOutput{}
	out.Body.Status = "ok"
	return out, nil
}

// corsMiddleware handles CORS and protects mutating endpoints from
// browser-driven cross-origin (CSRF/SSRF) requests. The dashboard UI is served
// same-origin, so by default no Access-Control-Allow-Origin is emitted and
// cross-origin mutating requests are rejected. An explicit cross-origin client
// can be allowed via SetCORSOrigin.
func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if s.opts.CORSOrigin != "" && origin == s.opts.CORSOrigin {
			w.Header().Set("Access-Control-Allow-Origin", s.opts.CORSOrigin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		// Reject cross-origin mutating requests (the CSRF surface on /api/refresh
		// and the POST fleet endpoints). Same-origin requests and non-browser
		// clients (no Origin header) are allowed.
		if isMutatingMethod(r.Method) && !s.originAllowed(r) {
			http.Error(w, "cross-origin request forbidden", http.StatusForbidden)
			return
		}
		// Carry the command-configured logger on the request context so handlers
		// log through it (not the process default) via logging.LoggerFromContext.
		next.ServeHTTP(w, r.WithContext(logging.WithLogger(r.Context(), s.opts.Logger)))
	})
}

// originAllowed reports whether r may perform a mutating request: true for
// same-origin requests, the explicitly allowed cross-origin, or clients that
// send no Origin header (e.g. curl, the CLI).
func (s *Server) originAllowed(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	if s.opts.CORSOrigin != "" && origin == s.opts.CORSOrigin {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host == r.Host
}

func isMutatingMethod(m string) bool {
	switch m {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}
