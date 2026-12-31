package authn

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/netguard"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// launchCookie holds the local mode's per-launch token.
const launchCookie = "pacto-launch"

// Dashboard is the dashboard's request policy in one of two modes.
//
// Local: bound to loopback with no OIDC, the process acts as the kubeconfig
// user, like `pacto delivery`. Decisions are never served (any local process
// could otherwise approve as that user). Delivery reads and every
// state-changing request need the per-launch token printed in the URL
// `pacto dashboard` opens, kept in an HttpOnly cookie, from a loopback Host;
// a state-changing request also needs the CSRF header and, when it sends
// one, a same-origin Origin.
//
// Shared: people sign in, with OIDC or by pasting a Kubernetes bearer token
// (TokenLogin), before the dashboard answers anything about the fleet. Every
// path needs a session but a short public list (see publicPath): the static
// UI, /health, /api/session and /auth/*, so the page can load, show its
// sign-in screen and sign the person in. Every mutating request that carries
// the session cookie must come with the session's CSRF header and a
// same-origin Origin.
//
// A server-side reader (a Backstage backend, or a parent installation on
// the federation route with its fleet-read token) may instead send a
// Kubernetes bearer token on each GET under /api/backstage/ or to
// /api/fleet/federation (AcceptBearer): it reads as the person the token names,
// with no session, cookie or CSRF, and never writes.
//
// Open: shared with no sign-in configured. Nobody is identified, so it serves
// no delivery data and no actions.
//
// Local and open mode check no credential on a fleet read, so a page whose
// name an attacker rebinds to the dashboard's address could read it through a
// visitor's browser: both answer only on a Host the page cannot own (see
// hostAllowed). Shared mode needs a session the page never holds.
type Dashboard struct {
	oidc *OIDC
	// hosts are the names beyond the built-in ones an open dashboard answers on.
	hosts      []string
	tokens     *TokenLogin
	open       bool
	launch     string
	launchCSRF string
	// bearerReview checks the per-request bearer token of a server-side
	// reader on /api/backstage/*; nil refuses every bearer read.
	bearerReview TokenReview
	// signer runs the signing login; nil serves no /auth/sign.
	signer *Signer
	// static reports whether a path is a file of the served UI; nil: none is.
	static func(path string) bool
	// limit counts refused credentials per client address: the token form,
	// the OIDC callback, a bearer read and every route outside sign-in that
	// takes a bearer (Limit), the ones that ask the cluster or the identity
	// provider. /auth/login only redirects.
	limit signInLimit
}

// NewOpen is a shared dashboard without sign-in, answering on the names
// hostAllowed lets through plus hosts (the names an Ingress or HTTPRoute
// serves it on).
func NewOpen(hosts ...string) *Dashboard { return &Dashboard{open: true, hosts: hosts} }

// Login reports whether people sign in with OIDC.
func (d *Dashboard) Login() bool { return d.oidc != nil }

// TokenLogin reports whether people may sign in with a pasted token.
func (d *Dashboard) TokenLogin() bool { return d.tokens != nil }

// SignsIn reports whether people sign in at all: shared mode.
func (d *Dashboard) SignsIn() bool { return d.oidc != nil || d.tokens != nil }

// NewLocal is local mode with a fresh per-launch token.
func NewLocal() *Dashboard { return &Dashboard{launch: random(32), launchCSRF: random(32)} }

// NewShared is shared mode, signing people in through o, t or both (either
// may be nil, not both).
func NewShared(o *OIDC, t *TokenLogin) *Dashboard { return &Dashboard{oidc: o, tokens: t} }

// AcceptBearer lets server-side readers (a Backstage backend) send a
// Kubernetes bearer token on each GET under /api/backstage/, checked with
// review and narrowed by the caller's RBAC like any signed-in person. It
// returns d.
func (d *Dashboard) AcceptBearer(review TokenReview) *Dashboard {
	d.bearerReview = review
	return d
}

// WithSigner serves the signing login of s under /auth/sign; nil serves
// none. It returns d.
func (d *Dashboard) WithSigner(s *Signer) *Dashboard {
	d.signer = s
	return d
}

// WithStatic names the files of the UI the dashboard serves, which shared
// mode answers without a session. It returns d.
func (d *Dashboard) WithStatic(static func(path string) bool) *Dashboard {
	d.static = static
	return d
}

// Local reports whether this is local mode.
func (d *Dashboard) Local() bool { return !d.SignsIn() && !d.open }

// LaunchURL is the address to open in local mode: it hands the browser the
// per-launch token once, and the dashboard moves it into a cookie.
func (d *Dashboard) LaunchURL(base string) string { return base + "/?token=" + d.launch }

// Routes serves /auth/*: in shared mode the OIDC sign-in, the signing login,
// the token sign-in and logout, which ends either kind of session; nothing in local mode.
func (d *Dashboard) Routes() http.Handler {
	mux := http.NewServeMux()
	if d.oidc != nil {
		mux.HandleFunc("GET /auth/login", d.oidc.Login)
		mux.Handle("GET /auth/callback", d.limit.wrap("dashboard refused a sign-in", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			d.endToken(r) // an identity provider sign-in replaces a token session
			d.oidc.Callback(w, r)
		})))
	}
	if d.signer != nil {
		mux.HandleFunc("GET /auth/sign", d.signer.Start)
		mux.HandleFunc("GET /auth/sign/callback", d.signer.Callback)
	}
	if d.tokens != nil {
		mux.Handle("POST /auth/token", d.limit.wrap("dashboard refused a sign-in", http.HandlerFunc(d.tokens.Login)))
	}
	if d.SignsIn() {
		mux.HandleFunc("POST /auth/logout", func(w http.ResponseWriter, r *http.Request) {
			d.endToken(r)
			if d.oidc != nil {
				d.oidc.Logout(w, r)
				return
			}
			http.SetCookie(w, sessionCookie("", -1))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("{}\n"))
		})
	}
	return mux
}

func (d *Dashboard) endToken(r *http.Request) {
	if d.tokens != nil {
		d.tokens.end(r)
	}
}

// State is what a request's caller looks like to the dashboard.
type State struct {
	// SignedIn is a live OIDC session (shared) or the launch cookie (local).
	SignedIn bool
	// CSRF is the token to send in CSRFHeader; empty when not signed in.
	CSRF string
	// Token is the bearer for the caller's own cluster requests (shared only);
	// empty for a sign-in link session, so its requests carry no credential.
	Token string
	// Person is who the cluster says the caller is: what the API server
	// answered for the session's token, or for the kubeconfig in local mode.
	// Only an OIDC session the API server cannot be asked about is named
	// with the claim mapping.
	Person Person
	// Method is how the caller signed in: "oidc" or "token" (shared only).
	Method string
	// AuthTime is when the caller last logged in at the identity provider,
	// as Unix seconds or RFC 3339, when known.
	AuthTime string
	// UID and Extra are what the TokenReview named for a sign-in link
	// session, which holds no Token. Set for link sessions only.
	UID   string
	Extra map[string][]string
}

type stateKey struct{}

// StateFrom returns the State the middleware put on the request context.
func StateFrom(ctx context.Context) State {
	s, _ := ctx.Value(stateKey{}).(State)
	return s
}

func isMutating(m string) bool {
	return m == http.MethodPost || m == http.MethodPut || m == http.MethodPatch || m == http.MethodDelete
}

// hostAllowed reports whether a Host header names something a DNS rebinding
// page cannot own: this machine, an IP address, a single-label or
// cluster-internal name (.svc, .cluster.local) or one of extra. A rebinding
// page's Host is always the public name it was loaded from.
func hostAllowed(host string, extra []string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	switch {
	case netguard.IsLoopback(host), net.ParseIP(strings.Trim(host, "[]")) != nil, !strings.Contains(host, "."),
		strings.HasSuffix(host, ".svc"), strings.HasSuffix(host, ".cluster.local"):
		return true
	}
	return slices.ContainsFunc(extra, func(e string) bool { return strings.EqualFold(strings.TrimSuffix(e, "."), host) })
}

func sameOrigin(r *http.Request) bool {
	u, err := url.Parse(r.Header.Get("Origin"))
	return err == nil && u.Host != "" && u.Host == r.Host
}

func equal(a, b string) bool { return a != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// Middleware resolves the caller and refuses what the mode does not allow.
// The dashboard server sets the framing and content policy headers.
func (d *Dashboard) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		st, ok := State{}, true
		switch {
		case d.open && !hostAllowed(r.Host, d.hosts):
			Refused(r.Context(), r, "open dashboard refused a request", "reason", "host not allowed", "host", r.Host)
			http.Error(w, "this dashboard answers only on the names it serves: add "+r.Host+" to --allowed-hosts", http.StatusForbidden)
			ok = false
		case d.Local() && !netguard.IsLoopback(r.Host):
			Refused(r.Context(), r, "local dashboard refused a request", "reason", "not a loopback host", "host", r.Host)
			http.Error(w, "a local dashboard answers only on a loopback address", http.StatusForbidden)
			ok = false
		case d.Local():
			st, ok = d.local(w, r)
		case d.SignsIn():
			st, ok = d.shared(w, r)
		}
		if ok {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), stateKey{}, st)))
		}
	})
}

// delivery reports whether a path is a delivery or session endpoint, the ones
// that act or read as the caller.
func delivery(path string) bool {
	return strings.HasPrefix(path, "/api/delivery/") || path == "/api/session"
}

// federationPath is the route a parent installation reads this one at
// with the fleet-read token this installation minted for it.
const federationPath = "/api/fleet/federation"

// BearerPaths are the paths a server-side reader sends a bearer to: one
// ending in / takes every path under it.
var BearerPaths = []string{"/api/backstage/", federationPath}

// bearerPath reports whether a path takes a bearer reader: one of
// BearerPaths, and already clean, so no ".." walks it to another route
// before the router cleans it.
func bearerPath(p string) bool {
	return path.Clean(p) == p && slices.ContainsFunc(BearerPaths, func(b string) bool {
		return p == b || strings.HasSuffix(b, "/") && strings.HasPrefix(p, b)
	})
}

func (d *Dashboard) local(w http.ResponseWriter, r *http.Request) (State, bool) {
	if r.Method == http.MethodGet && r.URL.Query().Get("token") != "" {
		if !equal(r.URL.Query().Get("token"), d.launch) {
			Refused(r.Context(), r, "local dashboard refused a launch token", "reason", "not the token printed at start")
			http.Error(w, "this is not the token this dashboard printed when it started", http.StatusForbidden)
			return State{}, false
		}
		// Secure but on plain HTTP: the Host is loopback (Middleware), the one
		// place a browser would otherwise drop the cookie and the token never
		// leaves the machine.
		http.SetCookie(w, &http.Cookie{Name: launchCookie, Value: d.launch, Path: "/", HttpOnly: true,
			Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
		q := r.URL.Query()
		q.Del("token")
		loc := r.URL.Path
		if len(q) > 0 {
			loc += "?" + q.Encode()
		}
		http.Redirect(w, r, loc, http.StatusSeeOther)
		return State{}, false
	}
	var st State
	if c, err := r.Cookie(launchCookie); err == nil && equal(c.Value, d.launch) {
		st = State{SignedIn: true, CSRF: d.launchCSRF}
	}
	if !delivery(r.URL.Path) && !isMutating(r.Method) {
		return st, true
	}
	if why := d.refuseLocal(r, st); why != "" {
		Refused(r.Context(), r, "local dashboard refused a request", "reason", why)
		http.Error(w, why, http.StatusForbidden)
		return State{}, false
	}
	return st, true
}

// refuseLocal says why a local dashboard refuses a delivery or
// state-changing request, or "".
func (d *Dashboard) refuseLocal(r *http.Request, st State) string {
	switch {
	case !st.SignedIn && r.URL.Path != "/api/session":
		// Reads too: they go to the cluster as the kubeconfig user, which only
		// whoever saw the launch token may borrow. /api/session stays open so
		// the UI can tell it is signed out.
		return "this request needs the dashboard's launch token; open the URL pacto dashboard printed"
	case isMutating(r.Method) && (!st.SignedIn || !equal(r.Header.Get(CSRFHeader), d.launchCSRF)):
		return "this action needs the dashboard's launch token and the " + CSRFHeader + " header; open the URL pacto dashboard printed"
	case isMutating(r.Method) && r.Header.Get("Origin") != "" && !sameOrigin(r):
		return "cross-origin request forbidden"
	}
	return ""
}

// publicPath reports whether shared mode answers p to a signed-out caller. It
// denies by default: only /health, /api/session (the page has to know it is
// signed out), /auth/* (sign-in, callback, token form, logout), / and the
// files of the UI hold no fleet data. A path that is not already clean is
// never public, so no ".." walks from a public prefix to another route.
func (d *Dashboard) publicPath(p string) bool {
	if path.Clean(p) != p {
		return false
	}
	switch {
	case p == "/", p == "/health", p == "/api/session", strings.HasPrefix(p, "/auth/"):
		return true
	}
	return d.static != nil && d.static(p)
}

// refuseShared says why a shared dashboard refuses a request, or "". With a
// session cookie the browser holds rights: a mutating request must prove it
// comes from this dashboard's own page.
func refuseShared(r *http.Request, st State, hasCookie bool) string {
	if !hasCookie || !isMutating(r.Method) || (!strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/auth/logout") {
		return ""
	}
	switch {
	case r.Header.Get("Origin") == "" || !sameOrigin(r):
		return "a signed-in request must come from the dashboard's own origin"
	case st.SignedIn && !equal(r.Header.Get(CSRFHeader), st.CSRF):
		return "missing or wrong " + CSRFHeader + " header"
	}
	return ""
}

// sessionState is the request's live session: an OIDC one, else a token one.
func (d *Dashboard) sessionState(r *http.Request) State {
	if d.oidc != nil {
		if s := d.oidc.Session(r); s != nil {
			return State{SignedIn: true, CSRF: s.CSRF, Token: s.IDToken(), Person: s.Person(), Method: "oidc", AuthTime: s.AuthTime()}
		}
	}
	if d.tokens != nil {
		if s, ok := d.tokens.session(r); ok {
			st := State{SignedIn: true, CSRF: s.csrf, Person: s.person, Method: "token", AuthTime: s.authTime}
			if s.bearer {
				st.Token = s.token
			} else { // a link session: its token is no credential, so nothing ever sends it
				st.UID, st.Extra = s.uid, s.extra
			}
			return st
		}
	}
	return State{}
}

// writeRefusal401 answers r as 401 in the dashboard's refusal shape (status,
// code, detail, plus cli: the next step), so every view reads the same
// refusal.
func writeRefusal401(w http.ResponseWriter, r *refusal.Refusal) {
	b, _ := json.Marshal(struct {
		Status int          `json:"status"`
		Code   refusal.Code `json:"code"`
		Detail string       `json:"detail"`
		CLI    string       `json:"cli"`
	}{http.StatusUnauthorized, r.Code, r.Message, r.CLI}) // ponytail: a struct of strings always marshals
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write(append(b, '\n'))
}

// loginRequired is the LoginRequired refusal every signed-out view reads.
func loginRequired(w http.ResponseWriter) {
	writeRefusal401(w, refusal.New(refusal.LoginRequired, "session", "sign in to use this dashboard"))
}

// bearer answers a server-side reader's bearer token on a bearer path. handled
// is false when the request is no bearer read, and the session rules apply.
func (d *Dashboard) bearer(w http.ResponseWriter, r *http.Request) (st State, ok, handled bool) {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	token = strings.TrimSpace(token)
	if !bearerPath(r.URL.Path) || !strings.EqualFold(scheme, "Bearer") || token == "" { // the scheme is case-insensitive (RFC 9110)
		return State{}, false, false
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "a bearer reader only reads", http.StatusMethodNotAllowed)
		return State{}, false, true
	}
	if d.bearerReview == nil {
		writeRefusal401(w, refusal.New(refusal.BearerRefused, "Authorization", "this dashboard checks no bearer tokens: bearer readers need token sign-in and a cluster to check tokens against"))
		return State{}, false, true
	}
	addr, ok := d.limit.admit(w, r, "dashboard refused a bearer reader")
	if !ok {
		return State{}, false, true
	}
	rv, err := d.bearerReview(r.Context(), token)
	if err != nil || rv.Person.User == "" { // the refused credential keeps its token spent
		// The same cause token sign-in names (a missing tokenreviews grant
		// included), never the token itself.
		ref := refusal.New(refusal.BearerRefused, "Authorization", refuseReviewed(rv, err, false).String())
		var tr *TokenRefusal
		if errors.As(err, &tr) {
			ref = refusal.New(tr.Code, "Authorization", tr.Message).WithCLI(tr.CLI)
		}
		Refused(r.Context(), r, "dashboard refused a bearer reader", "reason", string(ref.Code)+": "+ref.Message)
		writeRefusal401(w, ref)
		return State{}, false, true
	}
	d.limit.give(addr)
	st = State{SignedIn: true, Person: rv.Person, Method: "bearer"}
	if rv.Bearer { // a link (audience) review leaves Token empty: that token is no credential and never reaches the apiserver
		st.Token = token
	}
	return st, true, true
}

func (d *Dashboard) shared(w http.ResponseWriter, r *http.Request) (State, bool) {
	if st, ok, handled := d.bearer(w, r); handled {
		return st, ok
	}
	_, hasCookie := r.Cookie(SessionCookie)
	st := d.sessionState(r)
	if !st.SignedIn && !d.publicPath(r.URL.Path) {
		loginRequired(w)
		return State{}, false
	}
	if why := refuseShared(r, st, hasCookie == nil); why != "" {
		Refused(r.Context(), r, "dashboard refused a signed-in request", "reason", why, "origin", r.Header.Get("Origin"))
		http.Error(w, why, http.StatusForbidden)
		return State{}, false
	}
	return st, true
}
