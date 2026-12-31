// Package publicwalk is the public-listener walk: every route a signed-out
// internet caller can send to the dashboard. The class test sends it to a
// dashboard in a test (internal/cli TestPublicListenerAnswersNoDataWithoutAuth)
// and the live-cloud scanner to the real public host, so both judge one list.
package publicwalk

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/dashboard"
)

// RawRoutes are the paths served beside the OpenAPI document: the raw
// mux routes, huma's own document and schema routes, /metrics and paths no
// route serves. Path parameters name one service, web, so a public data
// route answers it and never hides behind a 404. The public-listener class
// test holds this list to the mux registrations.
var RawRoutes = []string{"/api/services", "/api/services/web", "/api/block/web", "/api/backstage/entities", "/badge/web/match.svg",
	"/openapi.json", "/openapi.yaml", "/docs", "/schemas/Health.json", "/metrics", "/assets/", "/licenses/", "/no-such-page", "/index.html/.."}

// SignedOutPaths are the API paths a signed-out caller is answered on:
// the health check and the session the page reads to know it is signed out.
var SignedOutPaths = []string{"/health", "/api/session"}

// Route is one method and path a caller can send.
type Route struct{ Method, Path string }

// Walk is every route the public-listener walk sends: each OpenAPI
// operation, its path parameters set to web, and GET and POST on each of
// RawRoutes. The class test sends it to a dashboard in a test and the
// live-cloud scan to the real public host.
func Walk() ([]Route, error) {
	raw, err := dashboard.ExportOpenAPI()
	if err != nil {
		return nil, err
	}
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	param := regexp.MustCompile(`\{[^}]+\}`)
	var routes []Route
	for p, ops := range doc.Paths {
		for m := range ops {
			routes = append(routes, Route{strings.ToUpper(m), param.ReplaceAllString(p, "web")})
		}
	}
	for _, p := range RawRoutes {
		routes = append(routes, Route{http.MethodGet, p}, Route{http.MethodPost, p})
	}
	return routes, nil
}

// HoldsNoData reports whether an answer holds no data: a refusal, a method
// or path nobody serves, or a redirect inside the dashboard (to sign-in, or
// the router's own move to the clean path, which the walk reaches by
// itself).
func HoldsNoData(code int, location string) bool {
	switch code {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusMethodNotAllowed:
		return true
	}
	return code >= 300 && code < 400 && strings.HasPrefix(location, "/") && !strings.HasPrefix(location, "//")
}
