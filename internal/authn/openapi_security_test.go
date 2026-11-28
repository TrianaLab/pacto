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

// TestOpenAPIDeclaresWhatTheGuardChecks: the dashboard's API document
// declares the credentials this middleware checks, by the names it reads, on
// every state-changing route, and the middleware refuses each such route
// without them: a shared dashboard without a session (401) and with one but
// without a same-origin Origin or the CSRF header (403); a local dashboard's
// delivery routes without the launch token (403).
func TestOpenAPIDeclaresWhatTheGuardChecks(t *testing.T) {
	raw, err := dashboard.ExportOpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Components struct {
			SecuritySchemes map[string]struct{ Type, In, Name string } `json:"securitySchemes"`
		} `json:"components"`
		Paths map[string]map[string]struct {
			Security []map[string][]string `json:"security"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	schemes := doc.Components.SecuritySchemes
	for name, want := range map[string]string{dashboard.SecuritySession: SessionCookie, dashboard.SecurityLaunch: launchCookie, dashboard.SecurityCSRF: CSRFHeader} {
		if schemes[name].Type != "apiKey" || schemes[name].Name != want {
			t.Errorf("security scheme %q = %+v, want the guard's %q", name, schemes[name], want)
		}
	}

	f := newIdP(t)
	o := newTestOIDC(t, f)
	shared := NewShared(o, nil).Middleware(echo(&State{}))
	c := cookieNamed(t, login(t, o, f, ""), SessionCookie)
	sess := o.sessions[c.Value]
	local, launch := launched(t)
	localH := local.Middleware(echo(&State{}))
	param := regexp.MustCompile(`\{[^}]+\}`)

	var mutating int
	for path, ops := range doc.Paths {
		for method, op := range ops {
			m := strings.ToUpper(method)
			if !isMutating(m) {
				continue
			}
			mutating++
			delivery := strings.HasPrefix(path, "/api/delivery/")
			if len(op.Security) == 0 || !slices.ContainsFunc(op.Security, func(r map[string][]string) bool {
				_, s := r[dashboard.SecuritySession]
				_, x := r[dashboard.SecurityCSRF]
				return s && x
			}) {
				t.Errorf("%s %s declares no session with its CSRF token: %v", m, path, op.Security)
			}
			url := param.ReplaceAllString(path, "x")
			send := func(h http.Handler, host string, cookie *http.Cookie, csrf, origin string) int {
				r := httptest.NewRequest(m, host+url, nil)
				if cookie != nil {
					r.AddCookie(cookie)
				}
				if csrf != "" {
					r.Header.Set(CSRFHeader, csrf)
				}
				if origin != "" {
					r.Header.Set("Origin", origin)
				}
				return serve(h, r).Code
			}
			const dash = "https://dash.example"
			for name, got := range map[string]int{
				"no session":   send(shared, dash, nil, "", ""),
				"no origin":    send(shared, dash, c, sess.CSRF, ""),
				"cross origin": send(shared, dash, c, sess.CSRF, "https://evil.example"),
				"no csrf":      send(shared, dash, c, "", dash),
			} {
				want := http.StatusForbidden
				if name == "no session" {
					want = http.StatusUnauthorized
				}
				if got != want {
					t.Errorf("shared %s %s, %s: %d, want %d", m, path, name, got, want)
				}
			}
			if got := send(shared, dash, c, sess.CSRF, dash); got != http.StatusTeapot {
				t.Errorf("shared %s %s with session, CSRF and origin: %d, want through", m, path, got)
			}
			if !delivery {
				continue
			}
			const loop = "http://127.0.0.1:3000"
			if got := send(localH, loop, nil, local.launchCSRF, ""); got != http.StatusForbidden {
				t.Errorf("local %s %s without the launch token: %d", m, path, got)
			}
			if got := send(localH, loop, launch, "", ""); got != http.StatusForbidden {
				t.Errorf("local %s %s without CSRF: %d", m, path, got)
			}
			if !slices.ContainsFunc(op.Security, func(r map[string][]string) bool { _, ok := r[dashboard.SecurityLaunch]; return ok }) {
				t.Errorf("%s %s declares no launch token", m, path)
			}
		}
	}
	if mutating < 5 {
		t.Fatalf("the document lists %d state-changing routes; the walk no longer reaches them", mutating)
	}
}
