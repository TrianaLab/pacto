package cli

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/authn"
	pactomcp "github.com/trianalab/pacto/v5/internal/mcp"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/facts"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

type deliveryAPIKey struct{}

// inProcessDashboard is the options of the dashboard a CLI or MCP read runs
// in process (mcpDeliveryReads, mcpFactsLive): the fleet the fleet tools
// answer from, narrowed by the same view, delivery listed in narrowed, the
// caller's delivery API carried by the request's context and the other
// clusters read as that caller.
func inProcessDashboard(id *dashboardIdentity, fm *pactomcp.FleetMode, narrowed string) dashboard.Options {
	opts := dashboard.Options{DeliveryNamespace: narrowed, Delivery: func(r *http.Request) (dashboard.DeliveryAPI, error) {
		return r.Context().Value(deliveryAPIKey{}).(dashboard.DeliveryAPI), nil
	}}
	opts.DeliveryInstalled = id.installedProbe()
	if opts.DeliveryInstalled != nil {
		opts.DeliveryCheckedAt = id.deliveryCheckedAt
	}
	if fm != nil {
		opts.Fleet = fm.Src
		if v := fm.Opts.View; v != nil {
			opts.View = func(ctx context.Context, q *fleet.Query) (*fleet.Query, error) {
				return v(ctx, auth.TokenInfoFromContext(ctx), q)
			}
		}
	}
	if id.entries != nil || id.members != nil {
		// Each caller reads the other clusters as themselves: the person the
		// apiserver reviewed for the request, never this process; without a
		// viewer, the kubeconfig user each context names.
		opts.DeliveryRemotes = func(r *http.Request) (fleet.Cluster, []dashboard.RemoteDelivery) {
			p, reviewed := personFrom(r.Context())
			if id.viewer != nil && !reviewed {
				return fleet.Cluster{}, nil
			}
			return id.remotesFor(r.Context(), p)
		}
	}
	return opts
}

// mcpDeliveryReads runs the dashboard's delivery read routes in process, so
// an agent reads exactly what a person reads on the dashboard. One dashboard
// server per process answers from the fleet the fleet tools answer from,
// narrowed by the same view, and lists delivery in narrowed (see
// [deliveryNarrowing], empty for cluster-wide) as the dashboard does. The returned
// function binds one caller: act is their delivery client and who keys their
// cached Stage namespaces.
func mcpDeliveryReads(id *dashboardIdentity, fm *pactomcp.FleetMode, narrowed string) func(act *app.Delivery, who string) pactomcp.DeliveryReads {
	opts := inProcessDashboard(id, fm, narrowed)
	h := dashboard.NewServer(opts).APIHandler()
	return func(act *app.Delivery, who string) pactomcp.DeliveryReads {
		api := newDashDelivery(id, act, who)
		return func(ctx context.Context, route string, q url.Values) (json.RawMessage, error) {
			if err := checkView(ctx, opts); err != nil {
				return nil, err
			}
			r, _ := http.NewRequestWithContext(context.WithValue(ctx, deliveryAPIKey{}, dashboard.DeliveryAPI(api)), http.MethodGet,
				"/api/delivery/"+route+"?"+q.Encode(), nil) // a constant method and a relative URL never fail
			rec := &bodyRecorder{header: http.Header{}, code: http.StatusOK}
			h.ServeHTTP(rec, r)
			if rec.code >= 300 {
				return nil, routeError(rec)
			}
			return rec.Bytes(), nil
		}
	}
}

// mcpFactsLive is the facts.Live the dashboard's GET /api/facts reads
// (dashboard.Server.FactsLive), over the in-process dashboard the delivery
// reads run and what with adds to it (the Audit log, the drafts and blocks
// stores): `pacto fleet facts` and pacto_fleet_facts answer every live key
// (stages, decisions, drafts, To do, referrers, touched) from the very
// readers the dashboard answers them from. The returned function binds one
// caller: act is their delivery client and who keys their cached Stage
// namespaces. shared (the shared /mcp and the remote server) reads the
// caller as a shared dashboard does, so person.may applies its team and
// view-only rules; otherwise (stdio and the CLI) as a local dashboard.
func mcpFactsLive(id *dashboardIdentity, fm *pactomcp.FleetMode, narrowed string, shared bool, with func(*dashboard.Options)) func(act *app.Delivery, who string) func(context.Context, *fleet.Query) *facts.Live {
	opts := inProcessDashboard(id, fm, narrowed)
	if fm != nil {
		opts.Audit = fm.Opts.Audit
	}
	// the caller as the dashboard names them: the person the apiserver reviewed for the request (the shared /mcp and
	// the remote server), else this process's own user (stdio and the CLI), as a local dashboard does
	opts.Auth = &dashboard.Auth{Local: !shared, TokenLogin: shared, State: func(r *http.Request) dashboard.AuthState {
		p, ok := personFrom(r.Context())
		if !ok {
			return dashboard.AuthState{}
		}
		return dashboard.AuthState{SignedIn: true, User: p.User, Groups: p.Groups, Method: "token"}
	}}
	if with != nil {
		with(&opts)
	}
	srv := dashboard.NewServer(opts)
	return func(act *app.Delivery, who string) func(context.Context, *fleet.Query) *facts.Live {
		api := dashboard.DeliveryAPI(newDashDelivery(id, act, who))
		return func(ctx context.Context, q *fleet.Query) *facts.Live {
			return srv.FactsLive(context.WithValue(ctx, deliveryAPIKey{}, api), q)
		}
	}
}

// mcpAffectedGates is what the vulnerability gates judge a fleet affected
// answer by, read by the dashboard's own reader (dashboard.Server.
// AffectedGates) in process, as the caller act names (R15-fields): pacto
// fleet affected and pacto_fleet_affected judge by the Stages the
// dashboard's /api/fleet/affected judges by.
func mcpAffectedGates(id *dashboardIdentity, fm *pactomcp.FleetMode, narrowed string) func(act *app.Delivery, who string) pactomcp.AffectedGatesReader {
	srv := dashboard.NewServer(inProcessDashboard(id, fm, narrowed))
	return func(act *app.Delivery, who string) pactomcp.AffectedGatesReader {
		api := dashboard.DeliveryAPI(newDashDelivery(id, act, who))
		return func(ctx context.Context) delivery.AffectedGates {
			return srv.AffectedGates(context.WithValue(ctx, deliveryAPIKey{}, api))
		}
	}
}

// installedProbe asks discovery whether the cluster serves delivery; nil,
// which counts as served, when there is no cluster to ask.
func (id *dashboardIdentity) installedProbe() func(context.Context) (bool, error) {
	if id.cluster == nil {
		return nil
	}
	return id.deliveryInstalled
}

// installedAt is when installedProbe last asked, nil with no probe.
func (id *dashboardIdentity) installedAt() func() time.Time {
	if id.cluster == nil {
		return nil
	}
	return id.deliveryCheckedAt
}

// checkView fails a read whose caller the view cannot narrow for: the
// dashboard routes would read a failed view as no snapshot and show inbox
// items of services whose owner it then cannot tell.
func checkView(ctx context.Context, opts dashboard.Options) error {
	if opts.View == nil {
		return nil
	}
	q, err := opts.Fleet(ctx)
	if err == nil {
		_, err = opts.View(ctx, q)
	}
	return err
}

// routeError is the refusal a route answered with, as the dashboard's
// DeliveryError. A validation failure keeps each field it names, as the
// dashboard's client sees them.
func routeError(rec *bodyRecorder) error {
	var b struct {
		Code   string `json:"code"`
		Path   string `json:"path"`
		Title  string `json:"title"`
		Detail string `json:"detail"`
		Errors []struct {
			Location string `json:"location"`
			Message  string `json:"message"`
		} `json:"errors"`
	}
	_ = json.Unmarshal(rec.Bytes(), &b) // a body that is not JSON still has a status
	detail := b.Detail
	for _, e := range b.Errors {
		detail += "; " + e.Location + ": " + e.Message
	}
	path := b.Path
	if path == "" && len(b.Errors) > 0 {
		path = b.Errors[0].Location
	}
	// A query parameter is the tool's argument of the same name.
	path = cmp.Or(strings.TrimPrefix(path, "query."), dashboard.RequestPath)
	switch code, ok := refusal.Parse(b.Code); {
	case ok:
		return dashboard.RefuseAt(rec.code, code, path, detail)
	case b.Code == "" && rec.code < http.StatusInternalServerError:
		// huma refused the request before the route ran.
		return dashboard.RefuseAt(rec.code, refusal.ArgumentInvalid, path, cmp.Or(detail, b.Title, http.StatusText(rec.code)))
	case b.Code == "":
		// The route failed with no code: what it did is unknown, never a code made of the title.
		why := cmp.Or(b.Title, http.StatusText(rec.code))
		if detail != "" {
			why += ": " + detail
		}
		return dashboard.RefuseAt(rec.code, refusal.CallFailed, path, why)
	}
	return dashboard.FromRefusal(rec.code, refusal.Uncatalogued(b.Code, refusal.FamilyCall, path, detail))
}

// bodyRecorder keeps an in-process route's status and body.
type bodyRecorder struct {
	bytes.Buffer
	header http.Header
	code   int
}

func (r *bodyRecorder) Header() http.Header { return r.header }

func (r *bodyRecorder) WriteHeader(code int) { r.code = code }

// remoteCallerKey keys a reviewed caller's cached answers: stable for one
// identity and never empty, so two callers never share an entry. The JSON
// encoding keeps a user with a newline from colliding with another user's
// groups.
func remoteCallerKey(p authn.Person) string {
	b, _ := json.Marshal([]any{p.User, slices.Sorted(slices.Values(p.Groups))}) // strings always marshal
	sum := sha256.Sum256(b)
	return string(sum[:])
}
