package cli

import (
	"context"
	"crypto"
	"fmt"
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

	"github.com/trianalab/pacto/v5/internal/authn"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/memberlink"
	"github.com/trianalab/pacto/v5/tests/acceptance/live/publicwalk"
)

// publicHost is the name the Oracle recipe's default path serves the
// dashboard on: anyone on the internet reaches it.
const publicHost = "1-2-3-4.sslip.io"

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
	return publicSend(t, base, method, path, bearer, "{}", "")
}

// publicSend is publicGet with a body and, unless from is empty, from a
// client address (the hop the cluster's proxy appends to X-Forwarded-For) on
// the dashboard's own page (its Origin).
func publicSend(t *testing.T, base, method, path, bearer, body, from string) (int, string, string) {
	t.Helper()
	r, err := http.NewRequest(method, base+path, strings.NewReader(body))
	expect(t, err == nil, "%s %s: %v", method, path, err)
	r.Host = publicHost
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		r.Header.Set("Authorization", "Bearer "+bearer)
	}
	if from != "" {
		r.Header.Set("X-Forwarded-For", from)
		r.Header.Set("Origin", "https://"+publicHost)
	}
	resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(r)
	expect(t, err == nil, "%s %s: %v", method, path, err)
	defer func() { _ = resp.Body.Close() }()
	answer, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Location"), string(answer)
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

	public := publicPaths(t)
	routes, err := publicwalk.Walk()
	expect(t, err == nil, "openapi: %v", err)
	expect(t, len(routes) > 100, "the walk sends %d routes; it no longer reaches the document", len(routes))
	for p := range public {
		routes = append(routes, publicwalk.Route{Method: http.MethodPost, Path: p})
	}

	for _, r := range routes {
		code, loc, body := publicGet(t, base, r.Method, r.Path, "")
		if public[r.Path] || strings.HasPrefix(r.Path, "/auth/") || publicwalk.HoldsNoData(code, loc) {
			continue
		}
		t.Errorf("%s %s answers a caller with no credential on %s: %d %.120q", r.Method, r.Path, publicHost, code, body)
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

	bearers := 0
	for pattern, o := range outside {
		bearers += checkOutsideRoute(t, base, emptyBase, pattern, o.Access)
	}
	expect(t, bearers == 2 && len(outside) == 5, "the outside routes: %v", slices.Collect(maps.Keys(outside)))
}

// TestPublicListenerLimitsEveryCredentialCheck: on the public listener,
// every route that checks a credential (each Bearer outside route, each
// bearer reader path and the token sign-in) answers a flood of bad
// credentials from one address with 429 within the limiter's burst and one,
// each route from its own address. The routes come from the listener's own
// outside set and authn.BearerPaths, so a new one joins the flood.
func TestPublicListenerLimitsEveryCredentialCheck(t *testing.T) {
	base, outside := publicWorld(t, viewFleet(t))
	type check struct{ method, path, body string }
	checks := []check{{http.MethodPost, "/auth/token", `{"token":"not-a-token"}`}}
	for _, p := range authn.BearerPaths {
		if strings.HasSuffix(p, "/") {
			p += "x"
		}
		checks = append(checks, check{http.MethodGet, p, "{}"})
	}
	bearers := 0
	for pattern, o := range outside {
		if o.Access != dashboard.Bearer {
			continue
		}
		bearers++
		method, path, ok := strings.Cut(pattern, " ")
		if !ok {
			method, path = http.MethodGet, pattern
		}
		checks = append(checks, check{method, path, "{}"})
		if !ok {
			checks = append(checks, check{http.MethodPost, path, "{}"})
		}
	}
	expect(t, bearers > 0, "the routes that check a credential: %v", checks)
	for i, c := range checks {
		from := fmt.Sprintf("198.51.100.%d", 100+i)
		limited := false
		var last string
		for range 6 { // the burst and one
			code, _, body := publicSend(t, base, c.method, c.path, "not-a-token", c.body, from)
			if limited = code == http.StatusTooManyRequests; limited {
				break
			}
			last = fmt.Sprintf("%d %.120q", code, body)
		}
		if !limited {
			t.Errorf("%s %s answers a flood of bad credentials from one address without 429: last %s", c.method, c.path, last)
		}
	}
}

// publicPaths is every path a signed-out caller may reach: /, the
// signed-out paths and each file of the UI.
func publicPaths(t *testing.T) map[string]bool {
	t.Helper()
	public := map[string]bool{"/": true}
	for _, p := range publicwalk.SignedOutPaths {
		public[p] = true
	}
	expect(t, fs.WalkDir(dashboard.EmbeddedUI(), ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			public["/"+p] = true
		}
		return err
	}) == nil, "walk the UI")
	return public
}

// checkOutsideRoute holds one route outside sign-in to its access: a
// Public one reads the same over an empty fleet and a full one, a Bearer
// one refuses a missing or bad bearer with 401. It returns 1 for a Bearer
// route.
func checkOutsideRoute(t *testing.T, base, emptyBase, pattern string, access dashboard.OutsideAccess) int {
	t.Helper()
	method, path, ok := strings.Cut(pattern, " ")
	if !ok {
		method, path = http.MethodGet, pattern
	}
	switch access {
	case dashboard.Public:
		code, _, body := publicGet(t, base, method, path, "")
		emptyCode, _, emptyBody := publicGet(t, emptyBase, method, path, "")
		expect(t, code == emptyCode && body == emptyBody, "Public %s reads the fleet: %d %.120q, over an empty fleet %d %.120q", pattern, code, body, emptyCode, emptyBody)
	case dashboard.Bearer:
		for i, m := range []string{http.MethodGet, http.MethodPost} {
			for j, bearer := range []string{"", "not-a-token"} {
				// each from its own address: the limiter answers 429 once one has its burst refused
				code, _, body := publicSend(t, base, m, path, bearer, "{}", fmt.Sprintf("198.51.100.%d", 10+2*i+j))
				expect(t, code == http.StatusUnauthorized, "Bearer %s %s with bearer %q: %d %.120q", m, pattern, bearer, code, body)
			}
		}
		return 1
	}
	return 0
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
// mux is a path the public-listener walk sends (publicwalk.RawRoutes), so a new raw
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
			if !slices.ContainsFunc(publicwalk.RawRoutes, re.MatchString) {
				t.Errorf("%s registers %q, which the public-listener walk (publicwalk.RawRoutes) never sends", f, m[1])
			}
		}
	}
	expect(t, seen > 5, "found %d raw routes in pkg/dashboard; the pattern no longer reads them", seen)
}
