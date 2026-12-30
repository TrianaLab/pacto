package cli

import (
	"context"
	"crypto"
	"encoding/json"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/memberlink"
)

// publicHost is the name the Oracle recipe's default path serves the
// dashboard on: anyone on the internet reaches it.
const publicHost = "1-2-3-4.sslip.io"

// rawRoutes are the paths served beside the OpenAPI document: the raw mux
// routes (TestRawRoutesAreWalked holds this list to pkg/dashboard's mux
// registrations), huma's own document and schema routes, /metrics and paths
// no route serves. Path parameters name the fleet's one service, web, so a
// public data route answers it and never hides behind a 404.
var rawRoutes = []string{"/api/services", "/api/services/web", "/api/block/web", "/api/backstage/entities", "/badge/web/match.svg",
	"/openapi.json", "/openapi.yaml", "/docs", "/schemas/Health.json", "/metrics", "/assets/", "/licenses/", "/no-such-page", "/index.html/.."}

// publicWorld serves the dashboard as the chart runs it in solo (shared mode,
// token sign-in, /mcp, the member hub and /llms.txt) over q, and returns its
// URL and the routes outside sign-in.
func publicWorld(t *testing.T, q *fleet.Query) (string, map[string]dashboard.OutsideRoute) {
	t.Helper()
	w := newDashMCPWorld(t, nil)
	w.fleet = q
	outside, err := w.build(t)
	expect(t, err == nil, "dashboard mcp: %v", err)
	hub, err := memberlink.NewHub(memberlink.HubOptions{Host: publicHost,
		Approved: func(context.Context, string) (crypto.PublicKey, string, bool) { return nil, "", false }})
	expect(t, err == nil, "hub: %v", err)
	maps.Copy(outside, (&memberHub{hub: hub}).outside())
	opts := dashboard.Options{UI: dashboard.EmbeddedUI(), Fleet: func(context.Context) (*fleet.Query, error) { return q, nil }}
	w.id.options(&opts)
	opts.Outside = withAgentContext(outside)
	return serveDashboard(t, opts), opts.Outside
}

// publicGet sends method to path on base as an internet caller does: the
// public Host, through the TLS proxy, with no cookie and the given bearer.
func publicGet(t *testing.T, base, method, path, bearer string) (int, string, string) {
	t.Helper()
	r, err := http.NewRequest(method, base+path, strings.NewReader("{}"))
	expect(t, err == nil, "%s %s: %v", method, path, err)
	r.Host = publicHost
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		r.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(r)
	expect(t, err == nil, "%s %s: %v", method, path, err)
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Location"), string(body)
}

// holdsNoData reports whether an answer holds no data: a refusal, a method or
// path nobody serves, or a redirect inside the dashboard (to sign-in, or the
// router's own move to the clean path, which the walk reaches by itself).
func holdsNoData(code int, location string) bool {
	switch code {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusMethodNotAllowed:
		return true
	}
	return code >= 300 && code < 400 && strings.HasPrefix(location, "/") && !strings.HasPrefix(location, "//")
}

// TestPublicListenerAnswersNoDataWithoutAuth: on the public listener, every
// route the dashboard serves (each OpenAPI path and method, each raw route,
// each route outside sign-in) answers a caller with no cookie and no bearer
// with a refusal, unless it is one of the public paths or a Public outside
// document, which must read the same over an empty fleet and a full one.
// Every Bearer outside route refuses a bad bearer with 401.
func TestPublicListenerAnswersNoDataWithoutAuth(t *testing.T) {
	base, outside := publicWorld(t, viewFleet(t))
	emptyBase, _ := publicWorld(t, fleet.NewQuery(&fleet.FleetSnapshot{}))

	public := map[string]bool{"/": true, "/health": true, "/api/session": true}
	expect(t, fs.WalkDir(dashboard.EmbeddedUI(), ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			public["/"+p] = true
		}
		return err
	}) == nil, "walk the UI")

	type route struct{ method, path string }
	var routes []route
	raw, err := dashboard.ExportOpenAPI()
	expect(t, err == nil, "openapi: %v", err)
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	expect(t, json.Unmarshal(raw, &doc) == nil, "parse openapi")
	param := regexp.MustCompile(`\{[^}]+\}`)
	for p, ops := range doc.Paths {
		for m := range ops {
			routes = append(routes, route{strings.ToUpper(m), param.ReplaceAllString(p, "web")})
		}
	}
	expect(t, len(routes) > 100, "the document lists %d operations; the walk no longer reaches them", len(routes))
	for _, p := range rawRoutes {
		routes = append(routes, route{http.MethodGet, p}, route{http.MethodPost, p})
	}
	for p := range public {
		routes = append(routes, route{http.MethodPost, p})
	}

	for _, r := range routes {
		code, loc, body := publicGet(t, base, r.method, r.path, "")
		if public[r.path] || strings.HasPrefix(r.path, "/auth/") || holdsNoData(code, loc) {
			continue
		}
		t.Errorf("%s %s answers a caller with no credential on %s: %d %.120q", r.method, r.path, publicHost, code, body)
	}

	// The UI's own files are what a signed-out browser loads first: the server
	// hands the guard the files it serves, so one answers with no credential.
	for p := range public {
		if strings.HasPrefix(p, "/assets/") {
			code, _, _ := publicGet(t, base, http.MethodGet, p, "")
			expect(t, code == http.StatusOK, "GET %s, a file of the UI, answers a signed-out caller %d", p, code)
			break
		}
	}

	var bearers int
	for pattern, o := range outside {
		method, path, ok := strings.Cut(pattern, " ")
		if !ok {
			method, path = http.MethodGet, pattern
		}
		switch o.Access {
		case dashboard.Public:
			code, _, body := publicGet(t, base, method, path, "")
			emptyCode, _, emptyBody := publicGet(t, emptyBase, method, path, "")
			expect(t, code == emptyCode && body == emptyBody, "Public %s reads the fleet: %d %.120q, over an empty fleet %d %.120q", pattern, code, body, emptyCode, emptyBody)
		case dashboard.Bearer:
			bearers++
			for _, m := range []string{http.MethodGet, http.MethodPost} {
				for _, bearer := range []string{"", "not-a-token"} {
					code, _, body := publicGet(t, base, m, path, bearer)
					expect(t, code == http.StatusUnauthorized, "Bearer %s %s with bearer %q: %d %.120q", m, pattern, bearer, code, body)
				}
			}
		default:
			t.Errorf("%s claims no access", pattern)
		}
	}
	expect(t, bearers == 2 && len(outside) == 5, "the outside routes: %v", slices.Collect(maps.Keys(outside)))
}

// TestPublicListenerPinsHTTPS: every answer on the public listener tells the
// browser to stay on HTTPS, refusals and the sign-in page included.
func TestPublicListenerPinsHTTPS(t *testing.T) {
	base, _ := publicWorld(t, viewFleet(t))
	for _, p := range []string{"/", "/api/fleet/services", "/auth/token", "/mcp"} {
		r, _ := http.NewRequest(http.MethodGet, base+p, nil)
		r.Host = publicHost
		r.Header.Set("X-Forwarded-Proto", "https")
		resp, err := http.DefaultClient.Do(r)
		expect(t, err == nil, "GET %s: %v", p, err)
		_ = resp.Body.Close()
		expect(t, resp.Header.Get("Strict-Transport-Security") != "", "GET %s: no Strict-Transport-Security", p)
	}
}

// TestChartPublicExposureFixtureIsTheRecipes: the chart test that pins the
// public exposure (tests/public_exposure_test.yaml) renders the public.yaml
// the Oracle recipe's default path writes, so the two never drift.
func TestChartPublicExposureFixtureIsTheRecipes(t *testing.T) {
	var heredoc string
	for _, s := range oraclePlan(t, nil).Steps {
		if _, rest, ok := strings.Cut(s.Command, `cat > "$S/public.yaml" <<EOF`+"\n"); ok {
			heredoc, _, _ = strings.Cut(rest, "\nEOF")
		}
	}
	expect(t, heredoc != "", "the default path writes no public.yaml")
	fixture, err := os.ReadFile("../../integrations/kubernetes/charts/pacto-operator/tests/values/public-sslip.yaml")
	expect(t, err == nil, "fixture: %v", err)
	var want, got any
	expect(t, yaml.Unmarshal([]byte(strings.ReplaceAll(heredoc, "$HOST", publicHost)), &want) == nil, "recipe public.yaml: %s", heredoc)
	expect(t, yaml.Unmarshal(fixture, &got) == nil, "fixture yaml")
	expect(t, reflect.DeepEqual(want, got), "the chart fixture differs from the recipe's public.yaml:\nrecipe %v\nfixture %v", want, got)
}

// TestRawRoutesAreWalked: every pattern pkg/dashboard registers on its raw
// mux is a path the public-listener walk sends (rawRoutes), so a new raw
// route joins the walk or fails here. / and /auth/ are the public paths.
func TestRawRoutesAreWalked(t *testing.T) {
	files, err := filepath.Glob("../../pkg/dashboard/*.go")
	expect(t, err == nil && len(files) > 0, "pkg/dashboard sources: %v", err)
	pattern := regexp.MustCompile(`\.Handle(?:Func)?\("(?:[A-Z]+ )?([^"]+)"`)
	quotedParam := regexp.MustCompile(`\\\{[^}]+\\\}`) // a {param} after regexp.QuoteMeta
	var seen int
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		expect(t, err == nil, "%s: %v", f, err)
		for _, m := range pattern.FindAllStringSubmatch(string(src), -1) {
			seen++
			if m[1] == "/" || m[1] == "/auth/" {
				continue
			}
			// A {param} matches one segment and a trailing / any rest, as the mux does.
			expr := `^` + quotedParam.ReplaceAllString(regexp.QuoteMeta(m[1]), `[^/]+`)
			if !strings.HasSuffix(m[1], "/") {
				expr += `$`
			}
			re := regexp.MustCompile(expr)
			if !slices.ContainsFunc(rawRoutes, re.MatchString) {
				t.Errorf("%s registers %q, which the public-listener walk (rawRoutes) never sends", f, m[1])
			}
		}
	}
	expect(t, seen > 5, "found %d raw routes in pkg/dashboard; the pattern no longer reads them", seen)
}
