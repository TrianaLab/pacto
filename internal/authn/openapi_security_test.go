package authn

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/dashboard"
)

// apiDoc is the part of the dashboard's API document the guard test reads.
type apiDoc struct {
	Components struct {
		SecuritySchemes map[string]struct{ Type, In, Name string } `json:"securitySchemes"`
	} `json:"components"`
	Paths map[string]map[string]struct {
		Security []map[string][]string `json:"security"`
	} `json:"paths"`
}

// requires reports whether one alternative of security names every scheme.
func requires(security []map[string][]string, schemes ...string) bool {
	return slices.ContainsFunc(security, func(r map[string][]string) bool {
		return !slices.ContainsFunc(schemes, func(s string) bool { _, ok := r[s]; return !ok })
	})
}

// guardCall sends one request through a middleware and returns its status.
type guardCall struct {
	h      http.Handler
	method string
	url    string
}

func (g guardCall) send(cookie *http.Cookie, csrf, origin string) int {
	r := httptest.NewRequest(g.method, g.url, nil)
	if cookie != nil {
		r.AddCookie(cookie)
	}
	if csrf != "" {
		r.Header.Set(CSRFHeader, csrf)
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	return serve(g.h, r).Code
}

// TestOpenAPIDeclaresWhatTheGuardChecks: the dashboard's API document
// declares the credentials this middleware checks, by the names it reads, on
// every state-changing route, with no alternative that needs none, and the
// middleware refuses each such route without them: a shared dashboard without
// a session (401) and with one but without a same-origin Origin or the CSRF
// header (403); a local dashboard without the launch token, without the CSRF
// header, from a cross origin or on a name that is not loopback (403).
func TestOpenAPIDeclaresWhatTheGuardChecks(t *testing.T) {
	raw, err := dashboard.ExportOpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	var doc apiDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{dashboard.SecuritySession: SessionCookie, dashboard.SecurityLaunch: launchCookie, dashboard.SecurityCSRF: CSRFHeader} {
		if s := doc.Components.SecuritySchemes[name]; s.Type != "apiKey" || s.Name != want {
			t.Errorf("security scheme %q = %+v, want the guard's %q", name, s, want)
		}
	}

	f := newIdP(t)
	o := newTestOIDC(t, f)
	shared := NewShared(o, nil).Middleware(echo(&State{}))
	c := cookieNamed(t, login(t, o, f, ""), SessionCookie)
	csrf := o.sessions[c.Value].CSRF
	local, launch := launched(t)
	localH := local.Middleware(echo(&State{}))
	param := regexp.MustCompile(`\{[^}]+\}`)
	const dash = "https://dash.example"

	var mutating int
	for path, ops := range doc.Paths {
		for method, op := range ops {
			m := strings.ToUpper(method)
			if !isMutating(m) {
				continue
			}
			mutating++
			at := m + " " + path
			if !requires(op.Security, dashboard.SecuritySession, dashboard.SecurityCSRF) {
				t.Errorf("%s declares no session with its CSRF token: %v", at, op.Security)
			}
			g := guardCall{shared, m, dash + param.ReplaceAllString(path, "x")}
			got := []int{g.send(nil, "", ""), g.send(c, csrf, ""), g.send(c, csrf, "https://evil.example"), g.send(c, "", dash), g.send(c, csrf, dash)}
			if want := []int{401, 403, 403, 403, http.StatusTeapot}; !slices.Equal(got, want) {
				t.Errorf("shared %s: no session, no origin, cross origin, no csrf, all = %v, want %v", at, got, want)
			}
			l := guardCall{localH, m, "http://127.0.0.1:3000" + param.ReplaceAllString(path, "x")}
			rebound := guardCall{localH, m, "http://evil.example:3000" + param.ReplaceAllString(path, "x")}
			got = []int{l.send(nil, local.launchCSRF, ""), l.send(launch, "", ""), l.send(launch, local.launchCSRF, "https://evil.example"),
				rebound.send(launch, local.launchCSRF, ""), l.send(launch, local.launchCSRF, "http://127.0.0.1:3000")}
			if want := []int{403, 403, 403, 403, http.StatusTeapot}; !slices.Equal(got, want) || !requires(op.Security, dashboard.SecurityLaunch, dashboard.SecurityCSRF) {
				t.Errorf("local %s: no launch token, no csrf, cross origin, rebound host, all = %v, want %v; declared %v", at, got, want, op.Security)
			}
			if slices.ContainsFunc(op.Security, func(r map[string][]string) bool { return len(r) == 0 }) {
				t.Errorf("%s declares an alternative that needs no credentials: %v", at, op.Security)
			}
		}
	}
	if mutating < 5 {
		t.Fatalf("the document lists %d state-changing routes; the walk no longer reaches them", mutating)
	}
}
